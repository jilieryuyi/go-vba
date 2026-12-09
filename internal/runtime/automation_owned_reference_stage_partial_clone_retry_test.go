package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceStageRetainsAndRetriesPartialCloneCleanup(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	providerErr := errors.New("Stage provider returned a partial clone")
	partialClone := &partialAutomationCloneRetryObject{
		name: "StagePartialClone",
		state: state,
		failCloseOnce: true,
	}
	source := &partialAutomationCloneRetryObject{
		name: "StageSource",
		state: state,
		returnClone: partialClone,
		returnErr: providerErr,
	}
	cell, err := NewAutomationOwnedReferenceCell("stage/partial-clone/retry", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	stageErr := tx.Stage(cell, AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: source,
	})
	if stageErr == nil || !errors.Is(stageErr, providerErr) {
		t.Fatalf("Stage error = %v, want provider partial-clone error", stageErr)
	}
	if !reflect.DeepEqual(state.order, []string{"StagePartialClone", "StagePartialClone"}) {
		t.Fatalf("partial clone cleanup order = %v, want immediate failure then transaction retry", state.order)
	}
	if state.calls["StagePartialClone"] != 2 {
		t.Fatalf("partial clone Release attempts = %d, want 2", state.calls["StagePartialClone"])
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup scopes = %d, want 0 after successful retry", len(tx.pendingCloneCleanup))
	}
	if len(tx.staged) != 0 {
		t.Fatalf("staged owners = %d, want 0 after failed Stage", len(tx.staged))
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback after failed Stage: %v", err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("cell Close: %v", err)
	}
}
