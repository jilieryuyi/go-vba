package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type siblingFailureRollbackState struct {
	order []string
	calls map[string]int
}

type siblingFailureRollbackLease struct {
	state       *siblingFailureRollbackState
	name        string
	returnError bool
	panicOnce   bool
	panicValue  error
}

func (lease *siblingFailureRollbackLease) Close() error {
	lease.state.calls[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.panicOnce && lease.state.calls[lease.name] == 1 {
		panic(lease.panicValue)
	}
	if lease.returnError && lease.state.calls[lease.name] == 1 {
		return errors.New("injected sibling rollback Release error: " + lease.name)
	}
	return nil
}

type siblingFailureRollbackOwner struct {
	lease      ObjectReferenceLease
	panicValue any
}

func (owner *siblingFailureRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if owner.panicValue != nil {
		panic(owner.panicValue)
	}
	return owner.lease, nil
}

func TestCloneOwnedObjectReferencesRollsBackSiblingBranchesWithMixedReleaseFailures(t *testing.T) {
	state := &siblingFailureRollbackState{calls: make(map[string]int)}
	alpha := &siblingFailureRollbackLease{
		state: state, name: "Alpha", returnError: true,
	}
	beta := &siblingFailureRollbackLease{
		state: state, name: "Beta", returnError: true,
	}
	gammaReleasePanic := errors.New("Gamma rollback Release panic")
	gamma := &siblingFailureRollbackLease{
		state: state, name: "Gamma", panicOnce: true, panicValue: gammaReleasePanic,
	}
	retainPanic := errors.New("Omega Retain panic in second sibling branch")

	firstRecord := UserDefinedValueWithIdentity("FirstSibling", "sibling-failure:First", map[string]Variant{
		"Beta": ObjectValue(&siblingFailureRollbackOwner{lease: beta}),
	})
	secondRecord := UserDefinedValueWithIdentity("SecondSibling", "sibling-failure:Second", map[string]Variant{
		"Gamma": ObjectValue(&siblingFailureRollbackOwner{lease: gamma}),
		"Omega": ObjectValue(&siblingFailureRollbackOwner{panicValue: retainPanic}),
	})
	source := UserDefinedValueWithIdentity("SiblingFailureOuter", "sibling-failure:Outer", map[string]Variant{
		"Alpha":  ObjectValue(&siblingFailureRollbackOwner{lease: alpha}),
		"Records": Array([]Variant{firstRecord, secondRecord}),
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(source)
	}()
	if recovered == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate the second sibling Retain panic")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error", recovered, recovered)
	}
	if !errors.Is(panicErr, retainPanic) {
		t.Fatalf("panic error %v does not preserve the original Retain panic", panicErr)
	}
	if !errors.Is(panicErr, gammaReleasePanic) {
		t.Fatalf("panic error %v does not preserve the sibling Release panic", panicErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) {
		t.Fatalf("panic error %v does not expose pending rollback cleanup", panicErr)
	}

	wantInitial := []string{"Gamma", "Beta", "Alpha"}
	if !reflect.DeepEqual(state.order, wantInitial) {
		t.Fatalf("initial sibling rollback order = %v, want %v", state.order, wantInitial)
	}
	for _, name := range []string{"Gamma", "Beta", "Alpha"} {
		if state.calls[name] != 1 {
			t.Fatalf("initial rollback calls = %#v, want one attempt for %s", state.calls, name)
		}
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry mixed sibling rollback cleanup: %v", err)
	}
	wantAfterRetry := []string{"Gamma", "Beta", "Alpha", "Gamma", "Beta", "Alpha"}
	if !reflect.DeepEqual(state.order, wantAfterRetry) {
		t.Fatalf("sibling rollback order after retry = %v, want %v", state.order, wantAfterRetry)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent mixed sibling rollback retry: %v", err)
	}
	if !reflect.DeepEqual(state.order, wantAfterRetry) {
		t.Fatalf("idempotent retry changed sibling release order = %v, want %v", state.order, wantAfterRetry)
	}
}
