package runtime

import (
	"fmt"
	"sync"
	"reflect"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCellWriteRejectedValueCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/closed", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Write succeeded on a closed cell") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(cell.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected clone was not released exactly once") }

	wrapper.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if wrapper.closed != 2 { t.Fatal("successful cleanup was repeated") }
}

func TestAutomationOwnedReferenceCellTypeRejectedValueCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/type", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Write accepted a mismatched VARTYPE") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(cell.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected clone was not released exactly once") }

	wrapper.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionRejectedStageCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/stage", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Stage accepted a mismatched VARTYPE") }
	if len(tx.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(tx.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected staged clone was not released exactly once") }

	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchPartialConstructionFailureRetainsCleanup(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/partial-left", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	right, err := NewAutomationOwnedReferenceCell("com/batch/partial-right", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil {
		t.Fatal(err)
	}

	source := &automationOwnedObjectFixture{failClose: true}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left:  {VARTYPE: AutomationVTUnknown, Value: source},
		right: {VARTYPE: AutomationVTI4, Value: "invalid int32"},
	})
	if err == nil {
		t.Fatal("StageBatch accepted a batch with an invalid later member")
	}
	if len(tx.staged) != 0 {
		t.Fatalf("staged entries after failed batch = %d, want 0", len(tx.staged))
	}
	if len(tx.pending) != 1 {
		t.Fatalf("retained cleanup owners = %d, want 1", len(tx.pending))
	}
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 {
		t.Fatal("partially constructed owner was not released exactly once")
	}

	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if wrapper.closed != 2 {
		t.Fatalf("partial owner Release attempts = %d, want 2", wrapper.closed)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(tx.pending))
	}

	for _, item := range []struct {
		cell *AutomationOwnedReferenceCell
		want int32
	}{{left, 1}, {right, 2}} {
		value, _, readErr := item.cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if value.Value != item.want {
			t.Fatalf("cell %q changed after rejected StageBatch: got %v, want %d", item.cell.Identity(), value.Value, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := left.Close(); err != nil {
		t.Fatal(err)
	}
	if err := right.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestAutomationOwnedReferenceStageBatchAfterRollbackRetainsRejectedCleanup(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/after-rollback-left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/after-rollback-right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }

	leftSource := &automationOwnedObjectFixture{failClose: true}
	rightSource := &automationOwnedObjectFixture{failClose: true}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTUnknown, Value: leftSource},
		right: {VARTYPE: AutomationVTUnknown, Value: rightSource},
	})
	if err == nil { t.Fatal("StageBatch succeeded after Rollback") }
	if len(tx.staged) != 0 { t.Fatalf("staged entries = %d, want 0", len(tx.staged)) }
	if len(tx.pending) != 2 { t.Fatalf("pending cleanup owners = %d, want 2", len(tx.pending)) }
	leftWrapper, rightWrapper := leftSource.lastClone, rightSource.lastClone
	if leftWrapper == nil || rightWrapper == nil || leftWrapper.closed != 1 || rightWrapper.closed != 1 {
		t.Fatal("rejected batch candidates were not each released once")
	}

	leftWrapper.failClose = false
	rightWrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if leftWrapper.closed != 2 || rightWrapper.closed != 2 { t.Fatalf("release attempts = (%d, %d), want (2, 2)", leftWrapper.closed, rightWrapper.closed) }
	if len(tx.pending) != 0 { t.Fatalf("pending cleanup after retry = %d, want 0", len(tx.pending)) }
	for _, item := range []struct{ cell *AutomationOwnedReferenceCell; want int32 }{{left, 1}, {right, 2}} {
		value, _, readErr := item.cell.Read()
		if readErr != nil { t.Fatal(readErr) }
		if value.Value != item.want { t.Fatalf("cell %q = %v, want %d", item.cell.Identity(), value.Value, item.want) }
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchEmptyRespectsTerminalState(t *testing.T) {
	for _, terminal := range []struct {
		name string
		finish func(*AutomationOwnedReferenceTransaction) error
	}{
		{name: "rollback", finish: (*AutomationOwnedReferenceTransaction).Rollback},
		{name: "commit", finish: (*AutomationOwnedReferenceTransaction).Commit},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			cell, err := NewAutomationOwnedReferenceCell("com/batch/empty/"+terminal.name, AutomationValue{
				VARTYPE: AutomationVTI4, Value: int32(7),
			})
			if err != nil { t.Fatal(err) }
			tx, err := BeginAutomationOwnedReferenceTransaction(cell)
			if err != nil { t.Fatal(err) }
			if err := terminal.finish(tx); err != nil { t.Fatalf("%s: %v", terminal.name, err) }
			if err := tx.StageBatch(nil); err == nil {
				t.Fatal("empty StageBatch succeeded after transaction became terminal")
			}
			if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{}); err == nil {
				t.Fatal("explicit empty StageBatch succeeded after transaction became terminal")
			}
			value, _, err := cell.Read()
			if err != nil { t.Fatal(err) }
			if value.Value != int32(7) { t.Fatalf("cell value = %v, want 7", value.Value) }
			if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
			if err := cell.Close(); err != nil { t.Fatal(err) }
		})
	}
}


func TestAutomationOwnedReferenceStageBatchConcurrentRollbackRejectsLateBatch(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/batch/rollback-race", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(7),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	cloneStarted := make(chan struct{})
	allowClone := make(chan struct{})
	source := &snapshotReentrantOwnedObject{clone: func() (Object, error) {
		close(cloneStarted)
		<-allowClone
		return &snapshotReentrantOwnedObject{}, nil
	}}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-cloneStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not enter the candidate Clone callback")
	}

	// Rollback must not wait for user/COM Clone code: StageBatch has not
	// acquired tx.mu yet and therefore cannot block the terminal transition.
	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case err := <-rollbackDone:
		if err != nil { t.Fatalf("Rollback during candidate clone: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback deadlocked behind StageBatch Clone callback")
	}

	close(allowClone)
	select {
	case err := <-stageDone:
		if err == nil { t.Fatal("StageBatch succeeded after concurrent Rollback") }
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after Clone callback was released")
	}

	if len(tx.staged) != 0 { t.Fatalf("staged entries after concurrent Rollback = %d, want 0", len(tx.staged)) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after successful rejected-candidate cleanup = %d, want 0", len(tx.pending)) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(7) || version != 0 {
		t.Fatalf("cell after concurrent Rollback = (%#x, %#v), version %d; want VT_I4 7, version 0", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchConcurrentCommitRejectsLateBatch(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/batch/commit-race", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(11),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	cloneStarted := make(chan struct{})
	allowClone := make(chan struct{})
	source := &snapshotReentrantOwnedObject{clone: func() (Object, error) {
		close(cloneStarted)
		<-allowClone
		return &snapshotReentrantOwnedObject{}, nil
	}}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-cloneStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not enter the candidate Clone callback")
	}

	// Commit an empty transaction while candidate cloning is outside tx.mu.
	// The late batch must not resurrect state after the transaction closes.
	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case err := <-commitDone:
		if err != nil { t.Fatalf("Commit during candidate clone: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Commit deadlocked behind StageBatch Clone callback")
	}

	close(allowClone)
	select {
	case err := <-stageDone:
		if err == nil { t.Fatal("StageBatch succeeded after concurrent Commit") }
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after Clone callback was released")
	}

	if len(tx.staged) != 0 { t.Fatalf("staged entries after concurrent Commit = %d, want 0", len(tx.staged)) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after successful rejected-candidate cleanup = %d, want 0", len(tx.pending)) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(11) || version != 0 {
		t.Fatalf("cell after concurrent Commit = (%#x, %#v), version %d; want VT_I4 11, version 0", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageConcurrentTerminalRejectsLateCandidate(t *testing.T) {
	for _, terminal := range []struct {
		name string
		finish func(*AutomationOwnedReferenceTransaction) error
	}{
		{name: "commit", finish: (*AutomationOwnedReferenceTransaction).Commit},
		{name: "rollback", finish: (*AutomationOwnedReferenceTransaction).Rollback},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			cell, err := NewAutomationOwnedReferenceCell("com/stage/terminal-race/"+terminal.name, AutomationValue{
				VARTYPE: AutomationVTI4, Value: int32(19),
			})
			if err != nil { t.Fatal(err) }
			tx, err := BeginAutomationOwnedReferenceTransaction(cell)
			if err != nil { t.Fatal(err) }

			cloneStarted := make(chan struct{})
			allowClone := make(chan struct{})
			source := &snapshotReentrantOwnedObject{clone: func() (Object, error) {
				close(cloneStarted)
				<-allowClone
				return &snapshotReentrantOwnedObject{}, nil
			}}
			stageDone := make(chan error, 1)
			go func() {
				stageDone <- tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
			}()
			select {
			case <-cloneStarted:
			case <-time.After(2 * time.Second):
				t.Fatal("Stage did not enter candidate Clone callback")
			}

			terminalDone := make(chan error, 1)
			go func() { terminalDone <- terminal.finish(tx) }()
			select {
			case err := <-terminalDone:
				if err != nil { t.Fatalf("%s during candidate clone: %v", terminal.name, err) }
			case <-time.After(2 * time.Second):
				t.Fatalf("%s deadlocked behind Stage Clone callback", terminal.name)
			}

			close(allowClone)
			select {
			case err := <-stageDone:
				if err == nil { t.Fatalf("Stage succeeded after concurrent %s", terminal.name) }
			case <-time.After(2 * time.Second):
				t.Fatal("Stage did not finish after Clone callback was released")
			}
			if len(tx.staged) != 0 { t.Fatalf("staged entries = %d, want 0", len(tx.staged)) }
			if len(tx.pending) != 0 { t.Fatalf("pending owners = %d, want 0", len(tx.pending)) }

			value, version, err := cell.Read()
			if err != nil { t.Fatal(err) }
			if value.VARTYPE != AutomationVTI4 || value.Value != int32(19) || version != 0 {
				t.Fatalf("cell = (%#x, %#v), version %d; want VT_I4 19, version 0", value.VARTYPE, value.Value, version)
			}
			if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
			if err := cell.Close(); err != nil { t.Fatal(err) }
		})
	}
}


func TestAutomationOwnedReferenceCommitAndRollbackHaveSingleWinner(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/terminal-winner", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(19),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(29)}); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan struct {
		name string
		err error
	}, 2)
	go func() { <-start; results <- struct{name string; err error}{"commit", tx.Commit()} }()
	go func() { <-start; results <- struct{name string; err error}{"rollback", tx.Rollback()} }()
	close(start)

	var commitWon, rollbackWon bool
	for i := 0; i < 2; i++ {
		select {
		case result := <-results:
			if result.err == nil {
				switch result.name {
				case "commit": commitWon = true
				case "rollback": rollbackWon = true
				}
			} else if !strings.Contains(result.err.Error(), "transaction is closed") {
				t.Fatalf("%s returned unexpected error: %v", result.name, result.err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("terminal operation did not finish")
		}
	}
	if commitWon == rollbackWon {
		t.Fatalf("terminal winners: Commit=%v Rollback=%v; want exactly one winner", commitWon, rollbackWon)
	}

	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	want := int32(19)
	wantVersion := uint64(0)
	if commitWon { want, wantVersion = 29, 1 }
	if value.VARTYPE != AutomationVTI4 || value.Value != want || version != wantVersion {
		t.Fatalf("cell after terminal race = (%#x, %#v), version %d; want VT_I4 %d, version %d", value.VARTYPE, value.Value, version, want, wantVersion)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after terminal race: %v", err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRetryCleanupReleaseCanReenterTransaction(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-reentrant", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	var callbackCalls int
	var callbackErr error
	source := &reentrantAutomationOwnedValueObject{failFirst: true}
	source.onClose = func() error {
		callbackCalls++
		if callbackCalls == 1 { return nil }
		callbackErr = tx.RetryCleanup()
		return callbackErr
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err == nil {
		t.Fatal("Stage accepted a value with the wrong declared type")
	}
	if len(tx.pending) != 1 { t.Fatalf("pending owners = %d, want 1", len(tx.pending)) }
	if callbackCalls != 1 { t.Fatalf("initial Release calls = %d, want 1", callbackCalls) }

	done := make(chan error, 1)
	go func() { done <- tx.RetryCleanup() }()
	select {
	case err := <-done:
		if err != nil { t.Fatalf("RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup deadlocked when Release re-entered transaction")
	}
	if callbackErr != nil { t.Fatalf("reentrant RetryCleanup: %v", callbackErr) }
	if callbackCalls != 2 { t.Fatalf("Release calls = %d, want 2", callbackCalls) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after retry = %d, want 0", len(tx.pending)) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceConcurrentRetryCleanupDoesNotDoubleRelease(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-concurrent", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	entered := make(chan struct{})
	resume := make(chan struct{})
	var callbackCalls int
	source := &reentrantAutomationOwnedValueObject{onClose: func() error {
		callbackCalls++
		if callbackCalls == 1 { return nil }
		close(entered)
		<-resume
		return nil
	}}
	// The first failed Release creates the pending cleanup obligation.
	source.failFirst = true
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err == nil {
		t.Fatal("Stage accepted a value with the wrong declared type")
	}
	if callbackCalls != 1 { t.Fatalf("initial Release calls = %d, want 1", callbackCalls) }

	// Let the retry callback block after the owner has been detached from
	// pending. A concurrent retry must return without invoking Release again.
	source.failFirst = false
	firstDone := make(chan error, 1)
	go func() { firstDone <- tx.RetryCleanup() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not enter Release callback")
	}
	secondDone := make(chan error, 1)
	go func() { secondDone <- tx.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil { t.Fatalf("concurrent RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent RetryCleanup blocked behind external Release callback")
	}
	if callbackCalls != 2 { t.Fatalf("Release calls during concurrent retry = %d, want 2", callbackCalls) }
	close(resume)
	select {
	case err := <-firstDone:
		if err != nil { t.Fatalf("first RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish")
	}
	if callbackCalls != 2 { t.Fatalf("Release calls after retry = %d, want 2", callbackCalls) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after cleanup = %d, want 0", len(tx.pending)) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionRetryCleanupRetainsPanickingOwner(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-panic", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	panicCause := errors.New("native Release panic")
	attempts := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		attempts++
		if attempts == 1 { panic(panicCause) }
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	tx.pending = append(tx.pending, owner)

	err = tx.RetryCleanup()
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first RetryCleanup error = %v, want cleanup panic classification", err)
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("first RetryCleanup error = %v, want original panic cause", err)
	}
	if len(tx.pending) != 1 || tx.pending[0] != owner {
		t.Fatalf("pending after panic = %#v, want original owner retained", tx.pending)
	}
	if resource.isDone() { t.Fatal("resource marked done after Release panic") }
	if attempts != 1 { t.Fatalf("Release attempts = %d, want 1", attempts) }

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after panic: %v", err) }
	if len(tx.pending) != 0 { t.Fatalf("pending after successful retry = %d, want 0", len(tx.pending)) }
	if !resource.isDone() { t.Fatal("resource not discharged after successful retry") }
	if attempts != 2 { t.Fatalf("Release attempts after retry = %d, want 2", attempts) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRetryCleanupContinuesAndPreservesFailureOrder(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-multiple-failures", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	ordinaryErr := errors.New("transient native Release error")
	panicErr := errors.New("native Release panic")
	var events []string
	attempts := map[string]int{}
	makeOwner := func(name string, failure string) (*AutomationOwnedValue, *AutomationResource) {
		scope := &AutomationResourceScope{}
		resource, ownErr := scope.Own(func() error {
			attempts[name]++
			events = append(events, name)
			switch failure {
			case "error":
				if attempts[name] == 1 { return ordinaryErr }
			case "panic":
				if attempts[name] == 1 { panic(panicErr) }
			}
			return nil
		})
		if ownErr != nil { t.Fatalf("own %s: %v", name, ownErr) }
		return &AutomationOwnedValue{
			value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
			cleanup: scope,
			resources: []*AutomationResource{resource},
		}, resource
	}

	// Pending is in acquisition order. RetryCleanup must release in reverse
	// order: D, C, B, A. Failures must not prevent later owners from running.
	a, resourceA := makeOwner("A", "")
	b, resourceB := makeOwner("B", "error")
	c, resourceC := makeOwner("C", "panic")
	d, resourceD := makeOwner("D", "")
	tx.pending = []*AutomationOwnedValue{a, b, c, d}

	err = tx.RetryCleanup()
	if !errors.Is(err, ordinaryErr) { t.Fatalf("first RetryCleanup error = %v, want ordinary Release error", err) }
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) { t.Fatalf("first RetryCleanup error = %v, want panic classification", err) }
	if !errors.Is(err, panicErr) { t.Fatalf("first RetryCleanup error = %v, want original panic cause", err) }
	wantFirst := []string{"D", "C", "B", "A"}
	if !reflect.DeepEqual(events, wantFirst) { t.Fatalf("first cleanup order = %v, want %v", events, wantFirst) }
	if len(tx.pending) != 2 || tx.pending[0] != b || tx.pending[1] != c {
		t.Fatalf("pending failure order = %#v, want [B C] so next reverse pass is [C B]", tx.pending)
	}
	if !resourceA.isDone() || !resourceD.isDone() { t.Fatal("successful owners were not discharged") }
	if resourceB.isDone() || resourceC.isDone() { t.Fatal("failed owners were marked done") }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("second RetryCleanup: %v", err) }
	wantSecond := []string{"C", "B"}
	if !reflect.DeepEqual(events, wantSecond) { t.Fatalf("retry cleanup order = %v, want %v", events, wantSecond) }
	if len(tx.pending) != 0 { t.Fatalf("pending after successful retry = %d, want 0", len(tx.pending)) }
	if attempts["A"] != 1 || attempts["D"] != 1 || attempts["B"] != 2 || attempts["C"] != 2 {
		t.Fatalf("cleanup attempts = %#v, want A=1 B=2 C=2 D=1", attempts)
	}
	if !resourceA.isDone() || !resourceB.isDone() || !resourceC.isDone() || !resourceD.isDone() {
		t.Fatal("not all resources were discharged after retry")
	}
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRetryCleanupPreservesReentrantPendingOwner(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-reentrant-pending", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	ordinaryErr := errors.New("existing pending owner transient failure")
	var events []string
	var nestedStageErr error
	outerScope := &AutomationResourceScope{}
	outerResource, err := outerScope.Own(func() error {
		events = append(events, "B")
		// This callback runs while RetryCleanup has detached its current batch.
		// The rejected Stage adds a new failed cleanup obligation to tx.pending.
		nestedStageErr = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
			failFirst: true,
			onClose: func() error { events = append(events, "N"); return nil },
		}})
		return nil
	})
	if err != nil { t.Fatal(err) }
	oldAttempts := 0
	oldScope := &AutomationResourceScope{}
	oldResource, err := oldScope.Own(func() error {
		oldAttempts++
		events = append(events, "A")
		if oldAttempts == 1 { return ordinaryErr }
		return nil
	})
	if err != nil { t.Fatal(err) }

	oldOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4)}, cleanup: oldScope, resources: []*AutomationResource{oldResource}}
	outerOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(5)}, cleanup: outerScope, resources: []*AutomationResource{outerResource}}
	// Initial acquisition order A then B. First pass visits B then A.
	tx.pending = []*AutomationOwnedValue{oldOwner, outerOwner}

	if err := tx.RetryCleanup(); !errors.Is(err, ordinaryErr) { t.Fatalf("first RetryCleanup error = %v, want existing owner's transient error", err) }
	if nestedStageErr == nil { t.Fatal("reentrant Stage should report its incompatible VARTYPE and failed cleanup") }
	if !reflect.DeepEqual(events, []string{"B", "N", "A"}) { t.Fatalf("first pass events = %v, want [B N A]", events) }
	if len(tx.pending) != 2 || tx.pending[0] != oldOwner { t.Fatalf("pending after reentrant Stage = %#v, want existing failure followed by new owner", tx.pending) }
	queued := tx.pending[1]
	if queued == oldOwner || queued == outerOwner { t.Fatal("newly queued owner missing or active outer owner was re-queued") }
	if !outerResource.isDone() { t.Fatal("outer cleanup did not complete") }
	if oldResource.isDone() { t.Fatal("existing failed resource was marked done") }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("retry reentrant pending owners: %v", err) }
	if !reflect.DeepEqual(events, []string{"N", "A"}) { t.Fatalf("second pass events = %v, want [N A]", events) }
	if len(tx.pending) != 0 { t.Fatalf("pending after second retry = %d, want 0", len(tx.pending)) }
	if oldAttempts != 2 { t.Fatalf("existing owner cleanup attempts = %d, want 2", oldAttempts) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-concurrent-reentrant-pending", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	ordinaryErr := errors.New("detached owner transient failure")
	reentrantQueued := make(chan struct{})
	resumeFirst := make(chan struct{})
	var eventMu sync.Mutex
	var events []string
	addEvent := func(name string) { eventMu.Lock(); events = append(events, name); eventMu.Unlock() }
	var nestedStageErr error
	outerScope := &AutomationResourceScope{}
	outerResource, err := outerScope.Own(func() error {
		addEvent("B")
		nestedStageErr = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
			failFirst: true,
			onClose: func() error { addEvent("N"); return nil },
		}})
		close(reentrantQueued)
		<-resumeFirst
		return nil
	})
	if err != nil { t.Fatal(err) }

	oldAttempts := 0
	oldScope := &AutomationResourceScope{}
	oldResource, err := oldScope.Own(func() error {
		oldAttempts++
		addEvent("A")
		if oldAttempts == 1 { return ordinaryErr }
		return nil
	})
	if err != nil { t.Fatal(err) }
	oldOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4)}, cleanup: oldScope, resources: []*AutomationResource{oldResource}}
	outerOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(5)}, cleanup: outerScope, resources: []*AutomationResource{outerResource}}
	tx.pending = []*AutomationOwnedValue{oldOwner, outerOwner}

	firstDone := make(chan error, 1)
	go func() { firstDone <- tx.RetryCleanup() }()
	select {
	case <-reentrantQueued:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not queue reentrant cleanup owner")
	}
	if nestedStageErr == nil { t.Fatal("reentrant Stage should report failed cleanup for incompatible value") }
	if len(tx.pending) != 1 { t.Fatalf("pending while first callback is blocked = %d, want newly queued owner only", len(tx.pending)) }
	newOwner := tx.pending[0]

	secondDone := make(chan error, 1)
	go func() { secondDone <- tx.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil { t.Fatalf("concurrent RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent RetryCleanup blocked behind first pass external callback")
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after concurrent retry = %d, want 0", len(tx.pending)) }
	if !reflect.DeepEqual(events, []string{"B", "N"}) { t.Fatalf("events before releasing first callback = %v, want [B N]", events) }

	close(resumeFirst)
	select {
	case err := <-firstDone:
		if !errors.Is(err, ordinaryErr) { t.Fatalf("first RetryCleanup error = %v, want detached owner's transient failure", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish after callback resumed")
	}
	if len(tx.pending) != 1 || tx.pending[0] != oldOwner { t.Fatalf("pending after first pass merge = %#v, want only original failed owner", tx.pending) }
	if newOwner == oldOwner { t.Fatal("reentrant owner aliases detached owner") }
	if !reflect.DeepEqual(events, []string{"B", "N", "A"}) { t.Fatalf("events after first pass = %v, want [B N A]", events) }

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("final RetryCleanup: %v", err) }
	if len(tx.pending) != 0 { t.Fatalf("pending after final retry = %d, want 0", len(tx.pending)) }
	if oldAttempts != 2 { t.Fatalf("detached owner cleanup attempts = %d, want 2", oldAttempts) }
	if !reflect.DeepEqual(events, []string{"B", "N", "A", "A"}) { t.Fatalf("final cleanup events = %v, want [B N A A]", events) }
	if !outerResource.isDone() || !oldResource.isDone() { t.Fatal("resources remain undisposed after retries") }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRollbackRetainsReentrantRejectedStageCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/rollback-reentrant-stage", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	var events []string
	reentered := false
	var nestedStageErr error
	outer := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			events = append(events, "O")
			if reentered { return nil }
			reentered = true
			nestedStageErr = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
				failFirst: true,
				onClose: func() error { events = append(events, "N"); return nil },
			}})
			return nil
		},
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: outer}); err != nil {
		t.Fatalf("Stage initial value: %v", err)
	}

	if err := tx.Rollback(); err == nil { t.Fatal("Rollback should report outer Release failure") }
	if nestedStageErr == nil { t.Fatal("Stage re-entered after terminal transition should report rejection and cleanup failure") }
	if !reflect.DeepEqual(events, []string{"O", "N"}) { t.Fatalf("terminal cleanup events = %v, want [O N]", events) }
	if len(tx.pending) != 2 { t.Fatalf("pending after Rollback = %d, want outer and reentrant owners", len(tx.pending)) }
	if tx.pending[0] == tx.pending[1] { t.Fatal("pending cleanup owners unexpectedly alias") }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after Rollback: %v", err) }
	if !reflect.DeepEqual(events, []string{"N", "O"}) { t.Fatalf("retry events = %v, want [N O] in reverse acquisition order", events) }
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }
	if err := tx.Rollback(); err == nil { t.Fatal("second Rollback should continue rejecting terminal transaction") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchRetainsNestedCloneRollbackCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/nested-clone", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	first := &automationOwnedObjectFixture{failClose: true}
	second := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: second},
		},
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{cell: value}); err == nil {
		t.Fatal("StageBatch succeeded despite a later nested clone failure")
	}
	wrapper := first.lastClone
	if wrapper == nil || wrapper.closed != 1 {
		t.Fatal("earlier nested clone was not rolled back exactly once")
	}
	if len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("retained nested clone cleanup scopes = %d, want 1", len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }

	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 {
		t.Fatalf("nested clone Release attempts = %d, want 2", wrapper.closed)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending nested clone cleanup scopes = %d, want 0", len(tx.pendingCloneCleanup))
	}
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCommitRetainsReentrantRejectedStageCleanup(t *testing.T) {
	var events []string
	reentered := false
	var nestedStageErr error
	var tx *AutomationOwnedReferenceTransaction
	var cellForReentrantCommit *AutomationOwnedReferenceCell
	var err error
	original := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			events = append(events, "O")
			if !reentered {
				reentered = true
				nestedStageErr = tx.Stage(cellForReentrantCommit, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
					failFirst: true,
					onClose: func() error { events = append(events, "N"); return nil },
				}})
			}
			return nil
		},
	}
	cellForReentrantCommit, err = NewAutomationOwnedReferenceCell("com/transaction/commit-reentrant-stage", AutomationValue{VARTYPE: AutomationVTUnknown, Value: original})
	if err != nil { t.Fatal(err) }
	defer func() { _ = cellForReentrantCommit.Close() }()
	tx, err = BeginAutomationOwnedReferenceTransaction(cellForReentrantCommit)
	if err != nil { t.Fatal(err) }

	replacement := &reentrantAutomationOwnedValueObject{}
	if err := tx.Stage(cellForReentrantCommit, AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}
	var commitCleanupErr *AutomationOwnedReferenceCommitCleanupError
	err = tx.Commit()
	if !errors.As(err, &commitCleanupErr) {
		t.Fatalf("Commit error = %v, want committed-with-cleanup-failure", err)
	}
	if nestedStageErr == nil {
		t.Fatal("Release callback re-entering Stage after Commit should receive terminal-state rejection")
	}
	if !reflect.DeepEqual(events, []string{"O", "N", "O"}) {
		t.Fatalf("Commit cleanup events = %v, want [O N O]", events)
	}
	if len(tx.pending) != 3 {
		t.Fatalf("pending after Commit = %d, want snapshot, original cell owner, and rejected candidate", len(tx.pending))
	}
	if len(tx.staged) != 0 || len(tx.snapshots) != 0 {
		t.Fatalf("terminal transaction retained private state: staged=%d snapshots=%d", len(tx.staged), len(tx.snapshots))
	}

	// Publication is final even though old-owner cleanup failed.
	published, version, readErr := cellForReentrantCommit.Read()
	if readErr != nil { t.Fatalf("Read committed cell: %v", readErr) }
	if published.VARTYPE != AutomationVTUnknown || published.Value == nil {
		t.Fatalf("published value = %#v, want non-nil replacement object", published)
	}
	if err := CloseOwnedAutomationValue(published); err != nil { t.Fatalf("close read snapshot: %v", err) }
	if version != 1 { t.Fatalf("committed version = %d, want 1", version) }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after Commit: %v", err) }
	if !reflect.DeepEqual(events, []string{"N", "O", "O"}) {
		t.Fatalf("retry events = %v, want rejected candidate then both superseded owners in reverse acquisition order", events)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }
	if err := cellForReentrantCommit.Close(); err != nil { t.Fatalf("close committed cell: %v", err) }
}


func TestAutomationOwnedReferenceRetryCleanupStatusReportsConcurrentPass(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-status-concurrent", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	entered := make(chan struct{})
	resume := make(chan struct{})
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		close(entered)
		<-resume
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	tx.pending = append(tx.pending, owner)

	type retryResult struct {
		complete bool
		err error
	}
	firstDone := make(chan retryResult, 1)
	go func() {
		complete, retryErr := tx.RetryCleanupStatus()
		firstDone <- retryResult{complete: complete, err: retryErr}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanupStatus did not enter Release callback")
	}

	complete, retryErr := tx.RetryCleanupStatus()
	if retryErr != nil { t.Fatalf("concurrent RetryCleanupStatus error: %v", retryErr) }
	if complete { t.Fatal("concurrent RetryCleanupStatus reported complete while another pass was active") }

	close(resume)
	select {
	case result := <-firstDone:
		if result.err != nil { t.Fatalf("first RetryCleanupStatus: %v", result.err) }
		if !result.complete { t.Fatal("first RetryCleanupStatus reported incomplete after draining all work") }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanupStatus did not finish after Release callback resumed")
	}
	if len(tx.pending) != 0 { t.Fatalf("pending owners after completed pass = %d, want 0", len(tx.pending)) }
	if !resource.isDone() { t.Fatal("resource was not discharged after completed pass") }
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceRetryCleanupStatusReportsReentrantWork(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-status-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	var nestedCalls int
	nestedScope := &AutomationResourceScope{}
	nestedResource, err := nestedScope.Own(func() error {
		nestedCalls++
		return nil
	})
	if err != nil { t.Fatal(err) }
	nestedOwner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)},
		cleanup: nestedScope,
		resources: []*AutomationResource{nestedResource},
	}

	var outerCalls int
	outerScope := &AutomationResourceScope{}
	outerResource, err := outerScope.Own(func() error {
		outerCalls++
		if outerCalls == 1 {
			// The active retry owns cleanupMu. This nested batch must be
			// queued, not run concurrently or lost.
			return tx.closeOwners([]*AutomationOwnedValue{nestedOwner})
		}
		return nil
	})
	if err != nil { t.Fatal(err) }
	outerOwner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: outerScope,
		resources: []*AutomationResource{outerResource},
	}
	tx.pending = append(tx.pending, outerOwner)

	complete, err := tx.RetryCleanupStatus()
	if err != nil { t.Fatalf("first RetryCleanupStatus: %v", err) }
	if complete { t.Fatal("first RetryCleanupStatus reported complete despite reentrant cleanup work") }
	if len(tx.pending) != 1 || tx.pending[0] != nestedOwner {
		t.Fatalf("pending after reentrant cleanup = %#v, want nested owner", tx.pending)
	}
	if !outerResource.isDone() { t.Fatal("outer resource was not discharged") }
	if nestedResource.isDone() { t.Fatal("reentrant resource was cleaned during the active pass") }

	complete, err = tx.RetryCleanupStatus()
	if err != nil { t.Fatalf("second RetryCleanupStatus: %v", err) }
	if !complete { t.Fatal("second RetryCleanupStatus did not report complete after draining reentrant work") }
	if len(tx.pending) != 0 { t.Fatalf("pending after second pass = %d, want 0", len(tx.pending)) }
	if !nestedResource.isDone() { t.Fatal("reentrant resource was not discharged") }
	if outerCalls != 1 || nestedCalls != 1 {
		t.Fatalf("Release calls outer=%d nested=%d, want 1 each", outerCalls, nestedCalls)
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellRetryCleanupCanReenterSameCell(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/cell/retry-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }

	callbackDone := make(chan struct{})
	var nestedErr error
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		nestedErr = cell.RetryCleanup()
		close(callbackDone)
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	cell.mu.Lock()
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case <-callbackDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Release callback deadlocked while re-entering cell RetryCleanup")
	}
	select {
	case retryErr := <-retryDone:
		if retryErr != nil { t.Fatalf("outer RetryCleanup: %v", retryErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("outer RetryCleanup did not finish after reentrant callback returned")
	}
	if nestedErr != nil { t.Fatalf("reentrant RetryCleanup: %v", nestedErr) }
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after cleanup = %d, want 0", pending) }
	if !resource.isDone() { t.Fatal("resource was not discharged") }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellCloseDrainsReentrantCloseWork(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/cell/close-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }

	callbackCalls := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		callbackCalls++
		if callbackCalls == 1 {
			return cell.Close()
		}
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	cell.mu.Lock()
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()

	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	cell.mu.Lock()
	closed := cell.closed
	current := cell.owner
	pending := len(cell.pending)
	pendingScopes := len(cell.pendingCleanup)
	cell.mu.Unlock()
	if !closed { t.Fatal("reentrant Close did not close the cell") }
	if current != nil { t.Fatal("reentrant Close left the current owner attached") }
	if pending != 0 || pendingScopes != 0 {
		t.Fatalf("cleanup obligations remain: owners=%d scopes=%d", pending, pendingScopes)
	}
	if callbackCalls != 1 { t.Fatalf("release callback calls = %d, want 1", callbackCalls) }
	if !resource.isDone() { t.Fatal("reentrant resource was not discharged") }
	if err := cell.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
}


func TestAutomationOwnedReferenceCellWriteCanReenterDuringRelease(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/cell/write-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }

	var writeErr error
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		writeErr = cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(9)})
		return writeErr
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	cell.mu.Lock()
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case retryErr := <-retryDone:
		if retryErr != nil { t.Fatalf("RetryCleanup: %v", retryErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("Release callback deadlocked while re-entering cell Write")
	}
	if writeErr != nil { t.Fatalf("reentrant Write: %v", writeErr) }
	value, version, err := cell.Read()
	if err != nil { t.Fatalf("Read after reentrant Write: %v", err) }
	if got := value.Value.(int32); got != 9 { t.Fatalf("cell value = %d, want 9", got) }
	if version != 2 { t.Fatalf("cell version = %d, want 2", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatalf("close read snapshot: %v", err) }
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after cleanup = %d, want 0", pending) }
	if !resource.isDone() { t.Fatal("reentrant Release resource was not discharged") }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellsCrossCloseReentryCompletes(t *testing.T) {
	cellA, err := NewAutomationOwnedReferenceCell("com/cell/cross-a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("com/cell/cross-b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }

	callsA, callsB := 0, 0
	scopeA := &AutomationResourceScope{}
	resourceA, err := scopeA.Own(func() error {
		callsA++
		return cellB.Close()
	})
	if err != nil { t.Fatal(err) }
	scopeB := &AutomationResourceScope{}
	resourceB, err := scopeB.Own(func() error {
		callsB++
		return cellA.Close()
	})
	if err != nil { t.Fatal(err) }
	ownerA := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)},
		cleanup: scopeA,
		resources: []*AutomationResource{resourceA},
	}
	ownerB := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4)},
		cleanup: scopeB,
		resources: []*AutomationResource{resourceB},
	}
	cellA.mu.Lock()
	cellA.pending = append(cellA.pending, ownerA)
	cellA.mu.Unlock()
	cellB.mu.Lock()
	cellB.pending = append(cellB.pending, ownerB)
	cellB.mu.Unlock()

	done := make(chan error, 1)
	go func() { done <- cellA.RetryCleanup() }()
	select {
	case retryErr := <-done:
		if retryErr != nil { t.Fatalf("cell A RetryCleanup: %v", retryErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("cross-cell Release callbacks deadlocked")
	}
	for name, cell := range map[string]*AutomationOwnedReferenceCell{"A": cellA, "B": cellB} {
		cell.mu.Lock()
		closed := cell.closed
		current := cell.owner
		pending := len(cell.pending)
		scopes := len(cell.pendingCleanup)
		cell.mu.Unlock()
		if !closed || current != nil || pending != 0 || scopes != 0 {
			t.Fatalf("cell %s state: closed=%v owner=%v pending=%d scopes=%d", name, closed, current != nil, pending, scopes)
		}
	}
	if callsA != 1 || callsB != 1 { t.Fatalf("Release callbacks A=%d B=%d, want 1 each", callsA, callsB) }
	if !resourceA.isDone() || !resourceB.isDone() { t.Fatal("cross-cell resources were not discharged") }
	if err := cellA.Close(); err != nil { t.Fatalf("idempotent close A: %v", err) }
	if err := cellB.Close(); err != nil { t.Fatalf("idempotent close B: %v", err) }
}


func TestAutomationOwnedValueCloseWaitsForLastSnapshotAndRetriesRelease(t *testing.T) {
	calls := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		calls++
		if calls == 1 { return fmt.Errorf("transient Release failure") }
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	first, err := owner.beginSnapshot()
	if err != nil { t.Fatalf("first beginSnapshot: %v", err) }
	second, err := owner.beginSnapshot()
	if err != nil { t.Fatalf("second beginSnapshot: %v", err) }
	if err := owner.Close(); err != nil { t.Fatalf("Close with active snapshots: %v", err) }
	if calls != 0 { t.Fatalf("Release calls before snapshots finish = %d, want 0", calls) }
	if err := owner.finishSnapshot(); err != nil { t.Fatalf("finish first snapshot: %v", err) }
	if calls != 0 { t.Fatalf("Release calls before last snapshot = %d, want 0", calls) }
	if err := owner.finishSnapshot(); err == nil { t.Fatal("last finishSnapshot succeeded despite injected Release failure") }
	if calls != 1 { t.Fatalf("Release calls after last snapshot = %d, want 1", calls) }
	owner.mu.Lock()
	pending := len(owner.pendingCleanup)
	active := owner.activeSnapshots
	closed := owner.closed
	owner.mu.Unlock()
	if pending != 1 || active != 0 || !closed { t.Fatalf("owner state after failed final release: pending=%d active=%d closed=%v", pending, active, closed) }
	if resource.isDone() { t.Fatal("resource unexpectedly marked done after failed Release") }
	if err := owner.RetryPendingCleanup(); err != nil { t.Fatalf("RetryPendingCleanup: %v", err) }
	if calls != 2 { t.Fatalf("Release calls after retry = %d, want 2", calls) }
	if !resource.isDone() { t.Fatal("resource was not discharged by retry") }
	owner.mu.Lock()
	pending = len(owner.pendingCleanup)
	owner.mu.Unlock()
	if pending != 0 { t.Fatalf("pending cleanup after retry = %d, want 0", pending) }
	if err := CloseOwnedAutomationValue(first); err != nil { t.Fatalf("close first snapshot value: %v", err) }
	if err := CloseOwnedAutomationValue(second); err != nil { t.Fatalf("close second snapshot value: %v", err) }
}


func TestAutomationOwnedReferenceCellReadSnapshotSurvivesConcurrentWrite(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-write-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }

	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter the object clone callback")
	}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		close(allowClone)
		t.Fatalf("Write while Read snapshot is pinned: %v", err)
	}
	if object.closeCalls != 0 { close(allowClone); t.Fatalf("old owner released before snapshot completed: calls=%d", object.closeCalls) }
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after clone callback resumed")
	}
	if read.err != nil { t.Fatalf("Read: %v", read.err) }
	if read.version != 1 { t.Fatalf("Read version = %d, want original version 1", read.version) }
	if read.value.VARTYPE != AutomationVTUnknown { t.Fatalf("snapshot VARTYPE = %#x, want VT_UNKNOWN", read.value.VARTYPE) }
	if object.closeCalls != 1 { t.Fatalf("old owner Release calls after snapshot completion = %d, want 1", object.closeCalls) }
	if err := CloseOwnedAutomationValue(read.value); err != nil { t.Fatalf("close read snapshot: %v", err) }
	current, version, err := cell.Read()
	if err != nil { t.Fatalf("Read replacement: %v", err) }
	if got := current.Value.(int32); got != 42 { t.Fatalf("replacement value = %d, want 42", got) }
	if version != 2 { t.Fatalf("replacement version = %d, want 2", version) }
	if err := CloseOwnedAutomationValue(current); err != nil { t.Fatalf("close replacement snapshot: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
}


func TestAutomationOwnedReferenceCellReadSnapshotSurvivesConcurrentClose(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-close-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter the object clone callback")
	}
	if err := cell.Close(); err != nil { close(allowClone); t.Fatalf("Close while Read snapshot is pinned: %v", err) }
	if object.closeCalls != 0 { close(allowClone); t.Fatalf("owner released before snapshot completed: calls=%d", object.closeCalls) }
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after concurrent Close")
	}
	if read.err != nil { t.Fatalf("Read after concurrent Close: %v", read.err) }
	if read.version != 1 { t.Fatalf("Read version = %d, want 1", read.version) }
	if object.closeCalls != 1 { t.Fatalf("owner Release calls after final snapshot: %d, want 1", object.closeCalls) }
	if err := CloseOwnedAutomationValue(read.value); err != nil { t.Fatalf("close detached read snapshot: %v", err) }
	if _, _, err := cell.Read(); err == nil { t.Fatal("Read unexpectedly succeeded after Cell.Close") }
}


func TestAutomationOwnedReferenceCellReadWriteRetainsFinalReleaseFailure(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-write-release-failure", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter clone callback")
	}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(84)}); err != nil {
		close(allowClone)
		t.Fatalf("Write while snapshot pinned: %v", err)
	}
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after clone resumed")
	}
	if read.err == nil { t.Fatal("Read succeeded despite final old-owner Release failure") }
	if object.closeCalls != 1 { t.Fatalf("old owner Release calls = %d, want 1", object.closeCalls) }
	cell.mu.Lock()
	pending := len(cell.pending)
	current := cell.owner
	version := cell.version
	cell.mu.Unlock()
	if pending != 1 { t.Fatalf("pending old owners = %d, want 1", pending) }
	if current == nil || version != 2 { t.Fatalf("current owner=%v version=%d, want current owner and version 2", current != nil, version) }
	if err := CloseOwnedAutomationValue(read.value); err != nil { t.Fatalf("close failed Read snapshot value: %v", err) }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup old owner: %v", err) }
	if object.closeCalls != 2 { t.Fatalf("old owner Release calls after retry = %d, want 2", object.closeCalls) }
	cell.mu.Lock()
	pending = len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after retry = %d, want 0", pending) }
	currentValue, currentVersion, err := cell.Read()
	if err != nil { t.Fatalf("Read current replacement: %v", err) }
	if got := currentValue.Value.(int32); got != 84 { t.Fatalf("current value = %d, want 84", got) }
	if currentVersion != 2 { t.Fatalf("current version = %d, want 2", currentVersion) }
	if err := CloseOwnedAutomationValue(currentValue); err != nil { t.Fatalf("close current snapshot: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellReadCloseRetriesFinalReleaseFailure(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-close-release-failure", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter clone callback")
	}
	if err := cell.Close(); err != nil { close(allowClone); t.Fatalf("Close while snapshot pinned: %v", err) }
	if object.closeCalls != 0 { close(allowClone); t.Fatalf("owner released before final snapshot pin: calls=%d", object.closeCalls) }
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after clone resumed")
	}
	if read.err == nil { t.Fatal("Read succeeded despite final old-owner Release failure") }
	if object.closeCalls != 2 { t.Fatalf("old owner Release attempts = %d, want failed attempt plus immediate retry", object.closeCalls) }
	cell.mu.Lock()
	pending := len(cell.pending)
	closed := cell.closed
	owner := cell.owner
	cell.mu.Unlock()
	if !closed || owner != nil { t.Fatalf("cell closed=%v owner-present=%v, want closed and detached", closed, owner != nil) }
	if pending != 0 { t.Fatalf("pending old owners after automatic retry = %d, want 0", pending) }
	if read.value.VARTYPE != 0 { t.Fatalf("failed Read returned VARTYPE %#x, want zero value", read.value.VARTYPE) }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("idempotent RetryCleanup: %v", err) }
}
