package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCommitRejectsInFlightStageBatch(t *testing.T) {
	gate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/commit-inflight-stage-batch", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()

	batchDone := make(chan error, 1)
	go func() {
		batchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch candidate clone did not reach barrier")
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while StageBatch was still cloning")
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle after rejected Commit = (%s, %v), want (active, false)", state, cleanupComplete)
	}

	close(release)
	select {
	case err := <-batchDone:
		if err != nil {
			t.Fatalf("StageBatch after barrier release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after clone barrier was released")
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after StageBatch completed: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("lifecycle after successful Commit = (%s, %v), want (committed, true)", state, cleanupComplete)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
