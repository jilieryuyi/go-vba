package runtime

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAutomationOwnedReferenceStageBatchCloneFailureUsesUnifiedLIFOCleanup(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	earlierClone := &partialAutomationCloneRetryObject{name: "EarlierStageCandidate", state: state}
	partialClone := &partialAutomationCloneRetryObject{
		name: "PartialStageCandidate",
		state: state,
		failCloseOnce: true,
	}
	providerErr := errors.New("StageBatch provider clone failed")
	earlierSource := &partialAutomationCloneRetryObject{
		name: "EarlierStageSource",
		state: state,
		returnClone: earlierClone,
	}
	partialSource := &partialAutomationCloneRetryObject{
		name: "PartialStageSource",
		state: state,
		returnClone: partialClone,
		returnErr: providerErr,
	}

	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/order/a", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/order/b", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTUnknown, Value: earlierSource},
		cellB: {VARTYPE: AutomationVTDispatch, Value: partialSource},
	})
	if err == nil {
		t.Fatal("StageBatch succeeded despite provider Clone failure")
	}
	if !errors.Is(err, providerErr) {
		t.Fatalf("StageBatch error %v does not preserve provider failure", err)
	}
	if !strings.Contains(err.Error(), "injected partial clone Close failure") {
		t.Fatalf("StageBatch error %v does not preserve partial clone cleanup failure", err)
	}

	// The partial clone is acquired after the earlier successful candidate.
	// Its first Close attempt happens inside CloneOwnedAutomationValue; the
	// transaction's unified drain must retry that scope before releasing the
	// earlier candidate owner.
	want := []string{"PartialStageCandidate", "PartialStageCandidate", "EarlierStageCandidate"}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("cleanup order = %v, want %v", state.order, want)
	}
	if state.calls["PartialStageCandidate"] != 2 || state.calls["EarlierStageCandidate"] != 1 {
		t.Fatalf("cleanup calls = %#v, want partial=2 earlier=1", state.calls)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending owners=%d clone scopes=%d, want both empty after immediate retry", len(tx.pending), len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback after failed StageBatch: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}
