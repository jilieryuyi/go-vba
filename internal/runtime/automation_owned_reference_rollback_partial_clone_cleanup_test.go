package runtime

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type rollbackInflightPartialCloneReference struct {
	*partialAutomationCloneRetryObject
	failAttempts int
	closeCalls int
}

func (reference *rollbackInflightPartialCloneReference) Close() error {
	reference.closeCalls++
	reference.state.calls[reference.name]++
	reference.state.order = append(reference.state.order, reference.name)
	if reference.closeCalls <= reference.failAttempts {
		return errors.New("injected rollback partial clone release failure")
	}
	return nil
}

type rollbackInflightPartialCloneSource struct {
	*partialAutomationCloneRetryObject
	started chan struct{}
	release <-chan struct{}
	partial *rollbackInflightPartialCloneReference
	cause error
}

func (source *rollbackInflightPartialCloneSource) CloneAutomationObjectReference() (Object, error) {
	close(source.started)
	<-source.release
	return source.partial, source.cause
}

func TestAutomationOwnedReferenceRollbackRetainsInflightPartialCloneCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("rollback-inflight-partial-clone", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(7),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &rollbackInflightPartialCloneReference{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "RollbackPartialClone",
			state: state,
		},
		failAttempts: 2,
	}
	providerErr := errors.New("provider returned partial clone during rollback")
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	source := &rollbackInflightPartialCloneSource{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "RollbackPartialSource",
			state: state,
		},
		started: started,
		release: release,
		partial: partial,
		cause: providerErr,
	}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("provider Clone did not reach the in-flight barrier")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback with Clone in flight: %v", err)
	}
	stateAfterRollback, completeAfterRollback := tx.LifecycleStatus()
	if stateAfterRollback != AutomationOwnedReferenceTransactionRolledBack || completeAfterRollback {
		t.Fatalf("lifecycle after Rollback = (%s, %v), want (rolled_back, false)", stateAfterRollback, completeAfterRollback)
	}

	unblock()
	select {
	case stageErr := <-stageDone:
		if !errors.Is(stageErr, providerErr) {
			t.Fatalf("StageBatch error = %v, want provider error", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after provider Clone was released")
	}

	if partial.closeCalls != 2 {
		t.Fatalf("partial clone Release attempts before explicit retry = %d, want 2", partial.closeCalls)
	}
	tx.mu.Lock()
	pendingCloneCleanup := len(tx.pendingCloneCleanup)
	pendingOwners := len(tx.pending)
	tx.mu.Unlock()
	if pendingCloneCleanup != 1 || pendingOwners != 0 {
		t.Fatalf("pending after failed rollback cleanup = owners:%d clone scopes:%d, want 0 and 1", pendingOwners, pendingCloneCleanup)
	}
	stateAfterStage, completeAfterStage := tx.LifecycleStatus()
	if stateAfterStage != AutomationOwnedReferenceTransactionRolledBack || completeAfterStage {
		t.Fatalf("lifecycle after rejected StageBatch = (%s, %v), want (rolled_back, false)", stateAfterStage, completeAfterStage)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after in-flight partial clone: %v", err)
	}
	if partial.closeCalls != 3 {
		t.Fatalf("partial clone Release attempts after retry = %d, want 3", partial.closeCalls)
	}
	stateFinal, completeFinal := tx.LifecycleStatus()
	if stateFinal != AutomationOwnedReferenceTransactionRolledBack || !completeFinal {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled_back, true)", stateFinal, completeFinal)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close cell: %v", err)
	}
}


func TestAutomationOwnedReferenceCommitRetainsInflightPartialCloneCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("commit-inflight-partial-clone", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(9),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &rollbackInflightPartialCloneReference{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "CommitPartialClone",
			state: state,
		},
		failAttempts: 3,
	}
	providerErr := errors.New("provider returned partial clone during commit")
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	source := &rollbackInflightPartialCloneSource{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "CommitPartialSource",
			state: state,
		},
		started: started,
		release: release,
		partial: partial,
		cause: providerErr,
	}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("provider Clone did not reach the in-flight barrier")
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while StageBatch Clone was in flight")
	}
	stateBeforeRelease, completeBeforeRelease := tx.LifecycleStatus()
	if stateBeforeRelease != AutomationOwnedReferenceTransactionActive || completeBeforeRelease {
		t.Fatalf("lifecycle after rejected Commit = (%s, %v), want (active, false)", stateBeforeRelease, completeBeforeRelease)
	}

	unblock()
	select {
	case stageErr := <-stageDone:
		if !errors.Is(stageErr, providerErr) {
			t.Fatalf("StageBatch error = %v, want provider error", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after provider Clone was released")
	}
	if partial.closeCalls != 2 {
		t.Fatalf("partial clone Release attempts before Commit = %d, want 2", partial.closeCalls)
	}

	commitErr := tx.Commit()
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) {
		t.Fatalf("Commit error = %v, want committed-with-cleanup error", commitErr)
	}
	stateAfterCommit, completeAfterCommit := tx.LifecycleStatus()
	if stateAfterCommit != AutomationOwnedReferenceTransactionCommitted || completeAfterCommit {
		t.Fatalf("lifecycle after Commit = (%s, %v), want (committed, false)", stateAfterCommit, completeAfterCommit)
	}
	if partial.closeCalls != 3 {
		t.Fatalf("partial clone Release attempts after Commit = %d, want 3", partial.closeCalls)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after committed cleanup failure: %v", err)
	}
	if partial.closeCalls != 4 {
		t.Fatalf("partial clone Release attempts after retry = %d, want 4", partial.closeCalls)
	}
	stateFinal, completeFinal := tx.LifecycleStatus()
	if stateFinal != AutomationOwnedReferenceTransactionCommitted || !completeFinal {
		t.Fatalf("final lifecycle = (%s, %v), want (committed, true)", stateFinal, completeFinal)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close cell: %v", err)
	}
}
