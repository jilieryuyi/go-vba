package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCommitRejectsInFlightStage(t *testing.T) {
	gate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/commit-inflight-stage", AutomationValue{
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

	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.Stage(cell, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Stage candidate clone did not reach barrier")
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while Stage was still cloning")
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle after rejected Commit = (%s, %v), want (active, false)", state, cleanupComplete)
	}

	close(release)
	select {
	case err := <-stageDone:
		if err != nil {
			t.Fatalf("Stage after barrier release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stage did not finish after clone barrier was released")
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after Stage completed: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("lifecycle after successful Commit = (%s, %v), want (committed, true)", state, cleanupComplete)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
