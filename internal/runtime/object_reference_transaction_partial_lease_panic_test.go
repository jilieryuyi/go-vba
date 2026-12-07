package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type partialLeaseThenPanicState struct {
	order []string
	calls map[string]int
}

type partialLeaseThenPanicLease struct {
	state *partialLeaseThenPanicState
	name string
	failFirst bool
}

func (lease *partialLeaseThenPanicLease) Close() error {
	lease.state.calls[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.failFirst && lease.state.calls[lease.name] == 1 {
		return errors.New("injected rollback Release failure: " + lease.name)
	}
	return nil
}

type partialLeaseThenPanicOwner struct {
	lease ObjectReferenceLease
	retainErr error
	panicValue any
}

func (owner *partialLeaseThenPanicOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if owner.panicValue != nil {
		panic(owner.panicValue)
	}
	return owner.lease, owner.retainErr
}

func TestCloneOwnedObjectReferencesRetainsPartialLeaseBeforeLaterRetainPanic(t *testing.T) {
	state := &partialLeaseThenPanicState{calls: make(map[string]int)}
	alpha := &partialLeaseThenPanicLease{state: state, name: "Alpha", failFirst: true}
	beta := &partialLeaseThenPanicLease{state: state, name: "Beta", failFirst: true}
	retainCause := errors.New("later RetainObjectReference panic")
	source := UserDefinedValueWithIdentity("PartialLeasePanic", "partial-lease-panic-v1", map[string]Variant{
		"Alpha": ObjectValue(&partialLeaseThenPanicOwner{lease: alpha}),
		"Beta": ObjectValue(&partialLeaseThenPanicOwner{
			lease: beta,
			retainErr: errors.New("Beta returned a lease and an error"),
		}),
		"Gamma": ObjectValue(&partialLeaseThenPanicOwner{panicValue: retainCause}),
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(source)
	}()
	if recovered == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate the later retain panic")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error", recovered, recovered)
	}
	if !errors.Is(panicErr, retainCause) {
		t.Fatalf("panic error %v does not preserve original retain panic", panicErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) {
		t.Fatalf("panic error %v does not expose pending rollback cleanup", panicErr)
	}
	if got, want := state.order, []string{"Beta", "Alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("initial rollback order = %v, want %v", got, want)
	}
	if state.calls["Beta"] != 1 || state.calls["Alpha"] != 1 {
		t.Fatalf("initial rollback calls = %#v, want one attempt for both acquired leases", state.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry partial-lease rollback: %v", err)
	}
	if got, want := state.order, []string{"Beta", "Alpha", "Beta", "Alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("release order after retry = %v, want %v", got, want)
	}
	if state.calls["Beta"] != 2 || state.calls["Alpha"] != 2 {
		t.Fatalf("release calls after retry = %#v, want Alpha=2 Beta=2", state.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if state.calls["Beta"] != 2 || state.calls["Alpha"] != 2 {
		t.Fatalf("release calls after idempotent retry = %#v, want no additional releases", state.calls)
	}
}
