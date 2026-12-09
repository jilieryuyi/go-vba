package runtime

import (
	"errors"
	"testing"
)

type stagePartialClonePanicProvider struct {
	partial Object
	cause error
}

func (provider *stagePartialClonePanicProvider) CloneAutomationObjectReference() (Object, error) {
	return provider.partial, provider.cause
}

func (provider *stagePartialClonePanicProvider) Close() error { return nil }

type stagePartialClonePanicObject struct {
	calls int
	panicOnce bool
}

func (object *stagePartialClonePanicObject) CloneAutomationObjectReference() (Object, error) {
	return nil, errors.New("unexpected nested clone")
}

func (object *stagePartialClonePanicObject) Close() error {
	object.calls++
	if object.panicOnce && object.calls == 1 {
		panic(errors.New("partial clone Release panicked"))
	}
	return nil
}

func TestAutomationOwnedReferenceStageRetainsPartialCloneCleanupPanic(t *testing.T) {
	providerErr := errors.New("Stage provider failed after partial allocation")
	partial := &stagePartialClonePanicObject{panicOnce: true}
	source := &stagePartialClonePanicProvider{partial: partial, cause: providerErr}
	cell, err := NewAutomationOwnedReferenceCell("stage/partial-clone/panic", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(7),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	stageErr := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if !errors.Is(stageErr, providerErr) {
		t.Fatalf("Stage error = %v, want provider error", stageErr)
	}
	if !errors.Is(stageErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("Stage error = %v, want classified cleanup panic", stageErr)
	}
	if partial.calls != 1 {
		t.Fatalf("partial Close attempts after Stage = %d, want 1", partial.calls)
	}
	if len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup scopes = %d, want 1 after panic", len(tx.pendingCloneCleanup))
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Stage panic: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("partial Close attempts after retry = %d, want 2", partial.calls)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup scopes after retry = %d, want 0", len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}
