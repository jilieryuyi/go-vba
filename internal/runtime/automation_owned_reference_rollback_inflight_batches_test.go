package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceRollbackDuringConcurrentStageBatches(t *testing.T) {
	gateA := &rollbackStageCloneGate{}
	gateB := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("com/rollback-concurrent-stage-batch/a", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateA},
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/rollback-concurrent-stage-batch/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateB},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	configureGate := func(gate *rollbackStageCloneGate) (<-chan struct{}, chan struct{}) {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		gate.block = true
		gate.started = make(chan struct{})
		gate.release = make(chan struct{})
		return gate.started, gate.release
	}
	startedA, releaseA := configureGate(gateA)
	startedB, releaseB := configureGate(gateB)

	batchA := make(chan error, 1)
	batchB := make(chan error, 1)
	go func() {
		batchA <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateA}},
		})
	}()
	go func() {
		batchB <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateB}},
		})
	}()

	waitStarted := func(started <-chan struct{}, label string) {
		t.Helper()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s candidate clone did not reach barrier", label)
		}
	}
	waitStarted(startedA, "first")
	waitStarted(startedB, "second")

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback with StageBatch clones in flight: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || cleanupComplete {
		t.Fatalf("lifecycle immediately after Rollback = (%s, %v), want (rolled back, false)", state, cleanupComplete)
	}

	close(releaseA)
	close(releaseB)
	for label, done := range map[string]<-chan error{"first": batchA, "second": batchB} {
		select {
		case err := <-done:
			if err == nil {
				t.Fatalf("%s StageBatch succeeded after transaction Rollback", label)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s StageBatch did not finish after Rollback", label)
		}
	}

	complete, err := tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("RetryCleanupStatus after in-flight batches drained: %v", err)
	}
	if !complete {
		t.Fatal("cleanup remained incomplete after both rejected batches finished")
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled back, true)", state, cleanupComplete)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}
