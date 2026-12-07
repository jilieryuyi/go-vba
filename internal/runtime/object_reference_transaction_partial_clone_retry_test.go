package runtime

import (
	"errors"
	"testing"
)

type partialAutomationCloneObject struct {
	closeCalls int
	failFirst bool
}

func (object *partialAutomationCloneObject) CloneAutomationObjectReference() (Object, error) {
	return nil, errors.New("unexpected clone on returned clone")
}

func (object *partialAutomationCloneObject) Close() error {
	object.closeCalls++
	if object.failFirst && object.closeCalls == 1 {
		return errors.New("injected partial clone Release failure")
	}
	return nil
}

type partialAutomationCloneSource struct {
	clone Object
	cloneErr error
}

func (source *partialAutomationCloneSource) CloneAutomationObjectReference() (Object, error) {
	return source.clone, source.cloneErr
}

func TestCloneOwnedObjectReferencesRetainsPartialAutomationCloneForRetry(t *testing.T) {
	cloneErr := errors.New("provider returned partial clone")
	partial := &partialAutomationCloneObject{failFirst: true}
	source := UserDefinedValueWithIdentity("PartialAutomationClone", "partial-automation-clone-v1", map[string]Variant{
		"Object": ObjectValue(&partialAutomationCloneSource{clone: partial, cloneErr: cloneErr}),
	})

	_, err := CloneOwnedObjectReferences(source)
	if !errors.Is(err, cloneErr) {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want original clone error", err)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want PendingObjectReferenceCleanup", err)
	}
	if partial.closeCalls != 1 {
		t.Fatalf("partial clone Close calls = %d, want initial rollback attempt", partial.closeCalls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry partial clone cleanup: %v", err)
	}
	if partial.closeCalls != 2 {
		t.Fatalf("partial clone Close calls after retry = %d, want 2", partial.closeCalls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent partial clone retry: %v", err)
	}
	if partial.closeCalls != 2 {
		t.Fatalf("partial clone Close calls after idempotent retry = %d, want 2", partial.closeCalls)
	}
}
