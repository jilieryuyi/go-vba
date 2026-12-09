package runtime

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func registerStageBatchGateRelease(t *testing.T, release chan struct{}) func() {
	t.Helper()
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	return unblock
}

func TestAutomationOwnedReferenceFailedStageBatchDoesNotCompleteWhileAnotherBatchIsInFlight(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	providerErr := errors.New("first StageBatch clone failed")
	partialClone := &partialAutomationCloneRetryObject{
		name: "FailedBatchPartialClone",
		state: state,
		failCloseOnce: true,
	}
	failingSource := &partialAutomationCloneRetryObject{
		name: "FailedBatchSource",
		state: state,
		returnClone: partialClone,
		returnErr: providerErr,
	}

	gate := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-failure/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-failure/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()
	unblock := registerStageBatchGateRelease(t, release)

	failedBatchDone := make(chan error, 1)
	blockedBatchDone := make(chan error, 1)
	go func() {
		failedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: failingSource},
		})
	}()
	go func() {
		blockedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch clone did not reach barrier")
	}

	select {
	case stageErr := <-failedBatchDone:
		if stageErr == nil || !errors.Is(stageErr, providerErr) {
			t.Fatalf("failed StageBatch error = %v, want provider clone error", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failing StageBatch did not finish while the other batch remained blocked")
	}

	if !reflect.DeepEqual(state.order, []string{"FailedBatchPartialClone", "FailedBatchPartialClone"}) {
		t.Fatalf("partial clone cleanup order = %v, want immediate attempt followed by transaction retry", state.order)
	}
	if state.calls["FailedBatchPartialClone"] != 2 {
		t.Fatalf("partial clone Release attempts = %d, want 2", state.calls["FailedBatchPartialClone"])
	}

	status, cleanupComplete := tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle while second StageBatch remains in flight = (%s, %v), want (active, false)", status, cleanupComplete)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while the second StageBatch remained in flight")
	}

	unblock()
	select {
	case stageErr := <-blockedBatchDone:
		if stageErr != nil {
			t.Fatalf("second StageBatch after releasing clone: %v", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish after releasing clone")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback after one failed and one successful StageBatch: %v", err)
	}
	status, cleanupComplete = tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled back, true)", status, cleanupComplete)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight(t *testing.T) {
	providerErr := errors.New("first StageBatch provider failed after partial allocation")
	partial := &stagePartialClonePanicObject{panicOnce: true}
	failingSource := &stagePartialClonePanicProvider{partial: partial, cause: providerErr}

	gate := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-panic/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-panic/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()
	unblock := registerStageBatchGateRelease(t, release)

	failedBatchDone := make(chan error, 1)
	blockedBatchDone := make(chan error, 1)
	go func() {
		failedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: failingSource},
		})
	}()
	go func() {
		blockedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("peer StageBatch clone did not reach barrier")
	}
	select {
	case stageErr := <-failedBatchDone:
		if !errors.Is(stageErr, providerErr) || !errors.Is(stageErr, ErrAutomationResourceCleanupPanicked) {
			t.Fatalf("failed StageBatch error = %v, want provider failure and classified cleanup panic", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failing StageBatch did not finish while peer batch remained blocked")
	}

	if partial.calls != 1 {
		t.Fatalf("partial clone cleanup calls before retry = %d, want 1", partial.calls)
	}
	tx.mu.Lock()
	pendingCloneCleanup := len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if pendingCloneCleanup != 1 {
		t.Fatalf("pending partial-clone cleanup scopes = %d, want 1 after panic", pendingCloneCleanup)
	}
	status, cleanupComplete := tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle while peer batch is in flight = (%s, %v), want (active, false)", status, cleanupComplete)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while peer StageBatch remained in flight")
	}

	unblock()
	select {
	case stageErr := <-blockedBatchDone:
		if stageErr != nil { t.Fatalf("peer StageBatch: %v", stageErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("peer StageBatch did not finish after release")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback should retry retained partial-clone cleanup: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("partial clone cleanup calls after Rollback = %d, want 2", partial.calls)
	}
	tx.mu.Lock()
	pendingOwners, pendingCloneCleanup := len(tx.pending), len(tx.pendingCloneCleanup)
	pendingOrder, pendingCloneOrder := len(tx.pendingOrder), len(tx.pendingCloneOrder)
	inFlightCloneCleanup := len(tx.inFlightCloneCleanup)
	tx.mu.Unlock()
	if pendingOwners != 0 || pendingCloneCleanup != 0 || pendingOrder != 0 ||
		pendingCloneOrder != 0 || inFlightCloneCleanup != 0 {
		t.Fatalf("transaction cleanup residue after Rollback: pending=%d cloneCleanup=%d ownerOrder=%d cloneOrder=%d cloneInFlight=%d",
			pendingOwners, pendingCloneCleanup, pendingOrder, pendingCloneOrder, inFlightCloneCleanup)
	}
	status, cleanupComplete = tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled back, true)", status, cleanupComplete)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}


type stageBatchBlockingReleaseSource struct {
	started chan struct{}
	release chan struct{}
}

func (source *stageBatchBlockingReleaseSource) CloneAutomationObjectReference() (Object, error) {
	return &stageBatchBlockingReleaseObject{started: source.started, release: source.release}, nil
}
func (source *stageBatchBlockingReleaseSource) Close() error { return nil }

type stageBatchBlockingReleaseObject struct {
	started chan struct{}
	release chan struct{}
	once sync.Once
}

func (object *stageBatchBlockingReleaseObject) CloneAutomationObjectReference() (Object, error) {
	return &stageBatchBlockingReleaseObject{started: object.started, release: object.release}, nil
}
func (object *stageBatchBlockingReleaseObject) Close() error {
	object.once.Do(func() {
		close(object.started)
		<-object.release
	})
	return nil
}

func TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := registerStageBatchGateRelease(t, release)
	blockingSource := &stageBatchBlockingReleaseSource{started: started, release: release}
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/reentrant-cleanup/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/reentrant-cleanup/b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: blockingSource}); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}

	replacementDone := make(chan error, 1)
	go func() {
		replacementDone <- tx.Stage(cellA, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &partialAutomationCloneRetryObject{name: "replacement", state: &partialAutomationCloneRetryState{calls: make(map[string]int)}},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("replaced staged owner's Release did not enter blocking callback")
	}

	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &partialAutomationCloneRetryObject{name: "concurrent-partial-clone", state: state, failCloseOnce: true}
	providerErr := errors.New("concurrent StageBatch clone failed")
	failingSource := &partialAutomationCloneRetryObject{
		name: "concurrent-failing-source", state: state, returnClone: partial, returnErr: providerErr,
	}
	stageErr := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellB: {VARTYPE: AutomationVTUnknown, Value: failingSource},
	})
	if !errors.Is(stageErr, providerErr) {
		t.Fatalf("concurrent failed StageBatch error = %v, want provider error", stageErr)
	}
	if state.calls["concurrent-partial-clone"] != 1 {
		t.Fatalf("partial clone initial cleanup attempts = %d, want 1", state.calls["concurrent-partial-clone"])
	}
	tx.mu.Lock()
	pendingCloneCleanup := len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if pendingCloneCleanup != 1 {
		t.Fatalf("queued clone cleanup while peer cleanup pass is active = %d, want 1", pendingCloneCleanup)
	}

	unblock()
	select {
	case err := <-replacementDone:
		if err != nil { t.Fatalf("replacement Stage: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("replacement Stage did not finish after releasing callback")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback should drain clone cleanup queued during peer pass: %v", err)
	}
	if state.calls["concurrent-partial-clone"] != 2 {
		t.Fatalf("partial clone cleanup attempts after Rollback = %d, want 2", state.calls["concurrent-partial-clone"])
	}
	tx.mu.Lock()
	pendingCloneCleanup = len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if pendingCloneCleanup != 0 {
		t.Fatalf("pending clone cleanup after Rollback = %d, want 0", pendingCloneCleanup)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}
