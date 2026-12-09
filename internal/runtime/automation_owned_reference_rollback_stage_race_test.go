package runtime

import (
	"sync"
	"testing"
	"time"
)

type rollbackStageCloneGate struct {
	mu sync.Mutex
	block bool
	started chan struct{}
	release chan struct{}
	releases int
}

type rollbackStageCloneObject struct {
	gate *rollbackStageCloneGate
}

func (o *rollbackStageCloneObject) CloneAutomationObjectReference() (Object, error) {
	o.gate.mu.Lock()
	block, started, release := o.gate.block, o.gate.started, o.gate.release
	o.gate.mu.Unlock()
	if block {
		close(started)
		<-release
	}
	return &rollbackStageCloneObject{gate:o.gate}, nil
}

func (o *rollbackStageCloneObject) Close() error {
	o.gate.mu.Lock()
	o.gate.releases++
	o.gate.mu.Unlock()
	return nil
}

func TestAutomationOwnedReferenceRollbackRejectsInFlightStageAndReleasesCandidate(t *testing.T) {
	gate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/rollback-stage-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate:gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()

	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.Stage(cell, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate:gate},
		})
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("Stage candidate clone did not reach barrier")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback while Stage clone is in flight: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || cleanupComplete {
		t.Fatalf("lifecycle while Stage remains in flight = (%s, %v), want (rolled_back, false)", state, cleanupComplete)
	}
	gate.mu.Lock()
	releasesAfterRollback := gate.releases
	gate.mu.Unlock()
	close(release)
	select {
	case err := <-stageDone:
		if err == nil { t.Fatal("in-flight Stage should be rejected after Rollback") }
	case <-time.After(2*time.Second):
		t.Fatal("Stage did not finish after clone barrier was released")
	}

	gate.mu.Lock()
	releases := gate.releases
	gate.mu.Unlock()
	if releases != releasesAfterRollback+1 {
		t.Fatalf("Release count after rejected Stage = %d, want Rollback baseline %d plus one candidate", releases, releasesAfterRollback)
	}
	tx.mu.Lock()
	pending, staged, snapshots := len(tx.pending), len(tx.staged), len(tx.snapshots)
	tx.mu.Unlock()
	if pending != 0 || staged != 0 || snapshots != 0 {
		t.Fatalf("transaction state after race = pending:%d staged:%d snapshots:%d, want all zero", pending, staged, snapshots)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("lifecycle after in-flight Stage drains = (%s, %v), want (rolled_back, true)", state, cleanupComplete)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}
