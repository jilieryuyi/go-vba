package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type partialRollbackPanicState struct {
	order []string
	calls map[string]int
}

type partialRollbackPanicLease struct {
	state *partialRollbackPanicState
	name string
	panicOnce bool
}

func (l *partialRollbackPanicLease) Close() error {
	l.state.calls[l.name]++
	l.state.order = append(l.state.order, l.name)
	if l.panicOnce && l.state.calls[l.name] == 1 {
		panic(errors.New("injected rollback Release panic"))
	}
	return nil
}

type partialRollbackPanicOwner struct {
	lease ObjectReferenceLease
	retainErr error
}

func (o *partialRollbackPanicOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return o.lease, o.retainErr
}

func TestCloneOwnedObjectReferencesPreservesPartialRollbackAfterReleasePanic(t *testing.T) {
	state := &partialRollbackPanicState{calls: make(map[string]int)}
	alphaLease := &partialRollbackPanicLease{state: state, name: "Alpha"}
	betaLease := &partialRollbackPanicLease{state: state, name: "Beta", panicOnce: true}
	source := UserDefinedValueWithIdentity("PartialRollback", "partial-rollback-panic-v1", map[string]Variant{
		"Alpha": ObjectValue(&partialRollbackPanicOwner{lease: alphaLease}),
		"Beta": ObjectValue(&partialRollbackPanicOwner{lease: betaLease, retainErr: errors.New("injected Beta retain failure")}),
	})

	_, cloneErr := CloneOwnedObjectReferences(source)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want retain and rollback failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	if got, want := state.order, []string{"Beta", "Alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback release order = %v, want %v", got, want)
	}
	if state.calls["Alpha"] != 1 || state.calls["Beta"] != 1 {
		t.Fatalf("rollback calls = %#v, want one attempt per acquired lease", state.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry pending partial rollback: %v", err)
	}
	if got, want := state.order, []string{"Beta", "Alpha", "Beta"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("release order after retry = %v, want %v", got, want)
	}
	if state.calls["Alpha"] != 1 || state.calls["Beta"] != 2 {
		t.Fatalf("release calls after retry = %#v, want Alpha=1 Beta=2", state.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent pending retry: %v", err)
	}
	if state.calls["Alpha"] != 1 || state.calls["Beta"] != 2 {
		t.Fatalf("release calls after idempotent retry = %#v, want Alpha=1 Beta=2", state.calls)
	}
}
