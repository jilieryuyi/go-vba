package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCommitWaitsForEveryConcurrentStageBatch(t *testing.T) {
	gateA := &rollbackStageCloneGate{}
	gateB := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("com/concurrent-stage-batch/a", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateA},
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/concurrent-stage-batch/b", AutomationValue{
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

	close(releaseA)
	select {
	case err := <-batchA:
		if err != nil {
			t.Fatalf("first StageBatch: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first StageBatch did not finish after releasing its clone")
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while the second StageBatch was still cloning")
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle with one StageBatch active = (%s, %v), want (active, false)", state, cleanupComplete)
	}

	close(releaseB)
	select {
	case err := <-batchB:
		if err != nil {
			t.Fatalf("second StageBatch: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish after releasing its clone")
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after all StageBatch operations completed: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("lifecycle after Commit = (%s, %v), want (committed, true)", state, cleanupComplete)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}
