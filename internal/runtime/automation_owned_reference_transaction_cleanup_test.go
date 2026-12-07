package runtime

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var err error
	var startOnce sync.Once
	var reenterOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	lateValue := AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			lateMu.Lock()
			lateReleaseCount++
			lateMu.Unlock()
			return nil
		}},
	}
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			reenterOnce.Do(func() {
				<-release
				stageResult <- tx.Stage(cell, lateValue)
			})
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}

	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case err := <-rollbackDone:
		if err == nil {
			t.Fatal("Rollback succeeded after Commit had already published the transaction")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback blocked behind Commit's external Release callback")
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- tx.RetryCleanup() }()
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("concurrent RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup blocked behind Commit's active Release callback")
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("LifecycleStatus during Commit cleanup = (%v, %v), want (committed, false)", state, complete)
	}

	close(release)
	select {
	case err := <-commitDone:
		if err != nil {
			t.Fatalf("Commit: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after Release callback was unblocked")
	}
	if err := <-stageResult; err == nil {
		t.Fatal("reentrant Stage after Commit unexpectedly succeeded")
	}

	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("LifecycleStatus after reentrant Stage = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup for reentrant rejected Stage: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("final LifecycleStatus = (%v, %v), want (committed, true)", state, complete)
	}

	lateMu.Lock()
	defer lateMu.Unlock()
	if lateReleaseCount != 1 {
		t.Fatalf("late owner's Release count = %d, want 1", lateReleaseCount)
	}
}


func TestAutomationOwnedReferenceTransactionReentrantStageReleaseFailureIsRetryable(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var err error
	var startOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	lateOwner := &closeDuringRetryReference{onClose: func() error {
		lateMu.Lock()
		defer lateMu.Unlock()
		lateReleaseCount++
		if lateReleaseCount == 1 {
			return errors.New("injected late Release failure")
		}
		return nil
	}}
	lateValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: lateOwner}
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			<-release
			stageResult <- tx.Stage(cell, lateValue)
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}
	close(release)
	select {
	case err := <-commitDone:
		if err != nil {
			t.Fatalf("Commit: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after callback release")
	}
	if err := <-stageResult; err == nil {
		t.Fatal("Stage after Commit unexpectedly succeeded")
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status before retry = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err == nil {
		t.Fatal("first RetryCleanup succeeded; want injected Release failure")
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status after failed retry = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("second RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("final status = (%v, %v), want (committed, true)", state, complete)
	}
	lateMu.Lock()
	defer lateMu.Unlock()
	if lateReleaseCount != 2 {
		t.Fatalf("late owner Release count = %d, want 2 (failed attempt + successful retry)", lateReleaseCount)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchReleasesReplacedOwnersInReverseCellOrder(t *testing.T) {
	var mu sync.Mutex
	var releases []string
	makeValue := func(label string) AutomationValue {
		return AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &closeDuringRetryReference{onClose: func() error {
				mu.Lock()
				releases = append(releases, label)
				mu.Unlock()
				return nil
			}},
		}
	}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch/a", makeValue("source-a"))
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch/b", makeValue("source-b"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("staged-a"),
		cellB: makeValue("staged-b"),
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}
	mu.Lock()
	releases = nil
	mu.Unlock()

	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("replacement-a"),
		cellB: makeValue("replacement-b"),
	}); err != nil {
		t.Fatalf("replacement StageBatch: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), releases...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "staged-b" || got[1] != "staged-a" {
		t.Fatalf("replaced staged Release order = %v, want [staged-b staged-a]", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchValidationFailureIsAtomic(t *testing.T) {
	var mu sync.Mutex
	var cleanupOrder []string
	makeValue := func(label string) AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
			onClose: func() error {
				mu.Lock()
				cleanupOrder = append(cleanupOrder, label)
				mu.Unlock()
				return nil
			},
		}}
	}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-atomic/a", makeValue("source-a"))
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-atomic/b", makeValue("source-b"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("original-a"),
		cellB: makeValue("original-b"),
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}
	tx.mu.Lock()
	originalA, originalB := tx.staged[cellA], tx.staged[cellB]
	tx.mu.Unlock()
	mu.Lock()
	cleanupOrder = nil
	mu.Unlock()

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("candidate-a"),
		cellB: {VARTYPE: AutomationVTI4, Value: int32(7)},
	})
	if err == nil {
		t.Fatal("StageBatch with incompatible declared type unexpectedly succeeded")
	}
	tx.mu.Lock()
	unchanged := tx.staged[cellA] == originalA && tx.staged[cellB] == originalB
	tx.mu.Unlock()
	if !unchanged {
		t.Fatal("failed StageBatch partially replaced the existing staged set")
	}
	mu.Lock()
	got := append([]string(nil), cleanupOrder...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "candidate-a" {
		t.Fatalf("candidate cleanup order = %v, want [candidate-a]", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchCleanupCallbackCanReenterStageBatch(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var mu sync.Mutex
	var releases []string
	record := func(label string) {
		mu.Lock()
		releases = append(releases, label)
		mu.Unlock()
	}
	var reenterOnce sync.Once
	var reentrantErr error
	makeValue := func(label string, onRelease func()) AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
			onClose: func() error {
				record(label)
				if onRelease != nil {
					onRelease()
				}
				return nil
			},
		}}
	}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-reentrant/a", makeValue("source-a", nil))
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-reentrant/b", makeValue("source-b", nil))
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	reentrantA := makeValue("reentrant-a", nil)
	reentrantB := makeValue("reentrant-b", nil)
	initialA := makeValue("initial-a", nil)
	initialB := makeValue("initial-b", func() {
		reenterOnce.Do(func() {
			reentrantErr = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
				cellA: reentrantA,
				cellB: reentrantB,
			})
		})
	})
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: initialA,
		cellB: initialB,
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}

	outerA := makeValue("outer-a", nil)
	outerB := makeValue("outer-b", nil)
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: outerA,
		cellB: outerB,
	}); err != nil {
		t.Fatalf("outer replacement StageBatch: %v", err)
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant StageBatch: %v", reentrantErr)
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status with queued reentrant cleanup = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup of reentrant batch's replaced owners: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), releases...)
	mu.Unlock()
	wantTail := []string{"initial-b", "initial-a", "outer-b", "outer-a"}
	if len(got) < len(wantTail) {
		t.Fatalf("Release sequence = %v, missing reentrant batch cleanup", got)
	}
	for i, want := range wantTail {
		if got[len(got)-len(wantTail)+i] != want {
			t.Fatalf("Release sequence = %v, want final cleanup suffix %v", got, wantTail)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}

func TestAutomationOwnedReferenceTransactionStageBatchReleaseFailureIsRetryable(t *testing.T) {
	var mu sync.Mutex
	failedReleaseCount := 0
	makeFailingValue := func() AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
			onClose: func() error {
				mu.Lock()
				defer mu.Unlock()
				failedReleaseCount++
				if failedReleaseCount == 1 {
					return errors.New("injected StageBatch cleanup failure")
				}
				return nil
			},
		}}
	}
	makeValue := func() AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{}}
	}
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-retry", makeValue())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, makeFailingValue()); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{cell: makeValue()})
	var stageCleanupErr *AutomationOwnedReferenceStageCleanupError
	if !errors.As(err, &stageCleanupErr) {
		t.Fatalf("StageBatch error = %v, want AutomationOwnedReferenceStageCleanupError", err)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after failed old-owner Release = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after cleanup retry = (%v, %v), want (active, false) because transaction remains open", state, complete)
	}
	mu.Lock()
	got := failedReleaseCount
	mu.Unlock()
	if got != 2 {
		t.Fatalf("old staged owner Release count = %d, want 2", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}
}


type stageBatchNestedCloneErrorReference struct {
	closeDuringRetryReference
	onCleanup func() error
}

func (reference *stageBatchNestedCloneErrorReference) CloneAutomationObjectReference() (Object, error) {
	var cleanup AutomationResourceScope
	if _, err := cleanup.Own(reference.onCleanup); err != nil {
		return nil, err
	}
	initialErr := cleanup.Close()
	return nil, &AutomationCloneError{
		Cause: errors.Join(errors.New("injected nested clone failure"), initialErr),
		Cleanup: &cleanup,
	}
}

func TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup(t *testing.T) {
	var mu sync.Mutex
	ownerReleaseAttempts := 0
	rollbackReleaseAttempts := 0
	var cleanupOrder []string
	ownerValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			defer mu.Unlock()
			ownerReleaseAttempts++
			cleanupOrder = append(cleanupOrder, "candidate-owner")
			if ownerReleaseAttempts == 1 {
				return errors.New("injected staged candidate cleanup failure")
			}
			return nil
		},
	}}
	rollbackValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			defer mu.Unlock()
			rollbackReleaseAttempts++
			cleanupOrder = append(cleanupOrder, "clone-scope")
			if rollbackReleaseAttempts == 1 {
				return errors.New("injected nested clone rollback Release failure")
			}
			return nil
		},
	}}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/mixed-cleanup/a", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/mixed-cleanup/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: ownerValue,
		cellB: rollbackValue,
	})
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("StageBatch error = %v, want nested AutomationCloneError", err)
	}
	mu.Lock()
	ownerAfterStage, rollbackAfterStage := ownerReleaseAttempts, rollbackReleaseAttempts
	mu.Unlock()
	if ownerAfterStage != 1 || rollbackAfterStage != 1 {
		t.Fatalf("first cleanup attempts = owner:%d rollback:%d, want 1 each", ownerAfterStage, rollbackAfterStage)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup mixed clone rollback and candidate owner: %v", err)
	}
	mu.Lock()
	ownerFinal, rollbackFinal := ownerReleaseAttempts, rollbackReleaseAttempts
	mu.Unlock()
	if ownerFinal != 2 || rollbackFinal != 2 {
		t.Fatalf("final cleanup attempts = owner:%d rollback:%d, want 2 each (one failure + one retry)", ownerFinal, rollbackFinal)
	}
	mu.Lock()
	gotCleanupOrder := append([]string(nil), cleanupOrder...)
	mu.Unlock()
	wantCleanupOrder := []string{"clone-scope", "candidate-owner", "clone-scope", "candidate-owner"}
	if len(gotCleanupOrder) != len(wantCleanupOrder) {
		t.Fatalf("mixed cleanup order = %v, want %v", gotCleanupOrder, wantCleanupOrder)
	}
	for i, want := range wantCleanupOrder {
		if gotCleanupOrder[i] != want {
			t.Fatalf("mixed cleanup order = %v, want %v", gotCleanupOrder, wantCleanupOrder)
		}
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after retry = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchCloneRollbackPanicIsRetryable(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	var order []string
	cleanupPanic := errors.New("injected clone rollback panic")
	cloneFailure := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			defer mu.Unlock()
			attempts++
			order = append(order, "clone-scope")
			if attempts == 1 {
				panic(cleanupPanic)
			}
			return nil
		},
	}}
	candidate := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			order = append(order, "candidate-owner")
			mu.Unlock()
			return nil
		},
	}}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/clone-panic/a", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/clone-panic/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: candidate,
		cellB: cloneFailure,
	})
	if err == nil {
		t.Fatal("StageBatch unexpectedly succeeded after nested clone failure")
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("StageBatch error = %v, want cleanup panic classification", err)
	}
	if !errors.Is(err, cleanupPanic) {
		t.Fatalf("StageBatch error = %v, want original cleanup panic cause", err)
	}
	var cleanupPanicErr *AutomationResourceCleanupPanicError
	if !errors.As(err, &cleanupPanicErr) || cleanupPanicErr.Value != cleanupPanic {
		t.Fatalf("StageBatch error does not retain typed cleanup panic payload: %#v", cleanupPanicErr)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status with pending clone rollback = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after clone rollback panic: %v", err)
	}
	mu.Lock()
	gotAttempts := attempts
	gotOrder := append([]string(nil), order...)
	mu.Unlock()
	if gotAttempts != 2 {
		t.Fatalf("clone rollback cleanup attempts = %d, want 2", gotAttempts)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after clone cleanup retry = (%v, %v), want (active, false) while transaction remains open", state, complete)
	}
	wantOrder := []string{"clone-scope", "candidate-owner", "clone-scope"}
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("cleanup order = %v, want %v", gotOrder, wantOrder)
	}
	for i, want := range wantOrder {
		if gotOrder[i] != want {
			t.Fatalf("cleanup order = %v, want %v", gotOrder, wantOrder)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchRetainsMultipleCleanupPanics(t *testing.T) {
	var mu sync.Mutex
	cloneAttempts := 0
	ownerAttempts := 0
	var cleanupOrder []string
	clonePanic := errors.New("injected clone rollback panic")
	ownerPanic := errors.New("injected candidate owner cleanup panic")

	cloneFailure := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			defer mu.Unlock()
			cloneAttempts++
			cleanupOrder = append(cleanupOrder, "clone-scope")
			if cloneAttempts == 1 {
				panic(clonePanic)
			}
			return nil
		},
	}}
	candidate := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			defer mu.Unlock()
			ownerAttempts++
			cleanupOrder = append(cleanupOrder, "candidate-owner")
			if ownerAttempts == 1 {
				panic(ownerPanic)
			}
			return nil
		},
	}}

	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/multiple-panics/a", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/multiple-panics/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: candidate,
		cellB: cloneFailure,
	})
	if err == nil {
		t.Fatal("StageBatch unexpectedly succeeded after nested clone failure")
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("StageBatch error = %v, want cleanup panic classification", err)
	}
	if !errors.Is(err, clonePanic) {
		t.Fatalf("StageBatch error = %v, want clone rollback panic cause", err)
	}
	if !errors.Is(err, ownerPanic) {
		t.Fatalf("StageBatch error = %v, want candidate owner panic cause", err)
	}

	mu.Lock()
	gotAttempts := []int{cloneAttempts, ownerAttempts}
	gotOrder := append([]string(nil), cleanupOrder...)
	mu.Unlock()
	if gotAttempts[0] != 1 || gotAttempts[1] != 1 {
		t.Fatalf("initial cleanup attempts = clone:%d owner:%d, want 1 each", gotAttempts[0], gotAttempts[1])
	}
	wantFirstOrder := []string{"clone-scope", "candidate-owner"}
	if !reflect.DeepEqual(gotOrder, wantFirstOrder) {
		t.Fatalf("initial cleanup order = %v, want %v", gotOrder, wantFirstOrder)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after independent cleanup panics: %v", err)
	}
	mu.Lock()
	gotAttempts = []int{cloneAttempts, ownerAttempts}
	gotOrder = append([]string(nil), cleanupOrder...)
	mu.Unlock()
	if gotAttempts[0] != 2 || gotAttempts[1] != 2 {
		t.Fatalf("final cleanup attempts = clone:%d owner:%d, want 2 each", gotAttempts[0], gotAttempts[1])
	}
	wantOrder := []string{"clone-scope", "candidate-owner", "clone-scope", "candidate-owner"}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("cleanup order across retry = %v, want %v", gotOrder, wantOrder)
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after cleanup retry = (%v, %v), want (active, false) while transaction remains open", state, complete)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchCleanupPanicReentryQueuesDisplacedOwner(t *testing.T) {
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}
	panicCause := errors.New("injected candidate Release panic after StageBatch re-entry")
	candidateAttempts := 0

	cell, err := NewAutomationOwnedReferenceCell("com/transaction/reentrant-panic/cell", AutomationValue{
		VARTYPE: AutomationVTVariant, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	outsideCell, err := NewAutomationOwnedReferenceCell("com/transaction/reentrant-panic/outside", AutomationValue{
		VARTYPE: AutomationVTVariant, Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	initialStaged := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			record("initial-staged")
			return nil
		},
	}}
	if err := tx.Stage(cell, initialStaged); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}

	// The outer batch targets a cell outside this transaction, so validation
	// rejects it after cloning. Its cleanup callback re-enters StageBatch and
	// replaces the initial staged owner while the outer cleanup lock is held.
	// The displaced owner must be queued, not released recursively.
	reentrantStaged := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			record("reentrant-staged")
			return nil
		},
	}}
	rejectedCandidate := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			candidateAttempts++
			attempt := candidateAttempts
			events = append(events, "rejected-candidate")
			mu.Unlock()
			if attempt == 1 {
				if stageErr := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
					cell: reentrantStaged,
				}); stageErr != nil {
					return stageErr
				}
				panic(panicCause)
			}
			return nil
		},
	}}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		outsideCell: rejectedCandidate,
	})
	if err == nil {
		t.Fatal("StageBatch unexpectedly accepted a cell outside the transaction")
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("StageBatch error = %v, want original reentrant cleanup panic", err)
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("StageBatch error = %v, want cleanup panic classification", err)
	}

	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	if want := []string{"rejected-candidate"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("callbacks during rejected StageBatch = %v, want %v", got, want)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status with queued cleanup = (%v, %v), want (active, false)", state, complete)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after reentrant panic: %v", err)
	}
	mu.Lock()
	got = append([]string(nil), events...)
	gotCandidateAttempts := candidateAttempts
	mu.Unlock()
	if want := []string{"rejected-candidate", "rejected-candidate", "initial-staged"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup callbacks after retry = %v, want %v", got, want)
	}
	if gotCandidateAttempts != 2 {
		t.Fatalf("rejected candidate Release attempts = %d, want 2", gotCandidateAttempts)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after retry = (%v, %v), want (active, false) while reentrant stage remains owned", state, complete)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback reentrant staged value: %v", err)
	}
	mu.Lock()
	got = append([]string(nil), events...)
	mu.Unlock()
	if want := []string{"rejected-candidate", "rejected-candidate", "initial-staged", "reentrant-staged"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("final cleanup callbacks = %v, want %v", got, want)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}
	if err := outsideCell.Close(); err != nil {
		t.Fatalf("Close outside cell: %v", err)
	}
}
