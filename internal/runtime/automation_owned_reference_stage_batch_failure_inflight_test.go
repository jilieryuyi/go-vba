package runtime

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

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

	close(release)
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
