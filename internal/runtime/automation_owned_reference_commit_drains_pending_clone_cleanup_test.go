package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type commitPendingCloneCleanupObject struct {
	name string
	events *[]string
	clone Object
	cloneErr error
	closeCalls int
	failCloseCalls int
}

func (object *commitPendingCloneCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return object.clone, object.cloneErr
}

func (object *commitPendingCloneCleanupObject) Close() error {
	object.closeCalls++
	if object.events != nil {
		*object.events = append(*object.events, object.name)
	}
	if object.closeCalls <= object.failCloseCalls {
		return errors.New("injected pending clone cleanup failure")
	}
	return nil
}

func TestAutomationOwnedReferenceCommitDrainsPendingCloneCleanupBeforeOlderOwners(t *testing.T) {
	var events []string
	providerErr := errors.New("partial clone provider failure")
	earlierCandidate := &commitPendingCloneCleanupObject{name: "earlier-batch-candidate", events: &events}
	partialClone := &commitPendingCloneCleanupObject{
		name: "partial-clone",
		events: &events,
		failCloseCalls: 2,
	}
	earlierSource := &commitPendingCloneCleanupObject{
		name: "earlier-source",
		clone: earlierCandidate,
	}
	partialSource := &commitPendingCloneCleanupObject{
		name: "partial-source",
		clone: partialClone,
		cloneErr: providerErr,
	}
	oldStagedOwner := &commitPendingCloneCleanupObject{name: "older-staged-owner", events: &events}
	oldStagedSource := &commitPendingCloneCleanupObject{name: "older-staged-source", clone: oldStagedOwner}
	// Give the begin-time snapshots observable Release callbacks. Their
	// acquisition precedes the staged owner and the later partial Clone scope.
	snapshotA := &commitPendingCloneCleanupObject{name: "snapshot-A", events: &events}
	snapshotB := &commitPendingCloneCleanupObject{name: "snapshot-B", events: &events}
	cellOwnerA := &commitPendingCloneCleanupObject{clone: snapshotA}
	cellOwnerB := &commitPendingCloneCleanupObject{clone: snapshotB}
	initialSourceA := &commitPendingCloneCleanupObject{clone: cellOwnerA}
	initialSourceB := &commitPendingCloneCleanupObject{clone: cellOwnerB}

	cellA, err := NewAutomationOwnedReferenceCell("commit/pending-cleanup/a", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: initialSourceA,
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("commit/pending-cleanup/b", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: initialSourceB,
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: oldStagedSource}); err != nil {
		t.Fatal(err)
	}

	stageErr := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTUnknown, Value: earlierSource},
		cellB: {VARTYPE: AutomationVTDispatch, Value: partialSource},
	})
	if stageErr == nil || !errors.Is(stageErr, providerErr) {
		t.Fatalf("StageBatch error = %v, want provider clone failure", stageErr)
	}
	if !reflect.DeepEqual(events, []string{"partial-clone", "partial-clone", "earlier-batch-candidate"}) {
		t.Fatalf("StageBatch cleanup events = %v, want partial retry attempts then earlier candidate", events)
	}
	if len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup scopes = %d, want 1 after two failed releases", len(tx.pendingCloneCleanup))
	}

	events = nil
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit should finish retained cleanup successfully: %v", err)
	}
	want := []string{"partial-clone", "older-staged-owner", "snapshot-B", "snapshot-A"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("Commit cleanup events = %v, want %v (newer clone obligation first)", events, want)
	}
	if partialClone.closeCalls != 3 {
		t.Fatalf("partial clone Close calls = %d, want 3", partialClone.closeCalls)
	}
	if len(tx.pendingCloneCleanup) != 0 || len(tx.pending) != 0 {
		t.Fatalf("pending cleanup after Commit = clone:%d owners:%d, want both empty", len(tx.pendingCloneCleanup), len(tx.pending))
	}
	if state, complete := tx.LifecycleStatus(); state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("LifecycleStatus = (%s, %t), want committed and cleanup complete", state, complete)
	}
	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB} {
		if err := cell.Close(); err != nil { t.Fatal(err) }
	}
}
