package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type multiBranchRollbackState struct {
	order []string
	calls map[string]int
}

type multiBranchRollbackLease struct {
	state *multiBranchRollbackState
	name  string
}

func (lease *multiBranchRollbackLease) Close() error {
	lease.state.calls[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.state.calls[lease.name] == 1 {
		return errors.New("injected multi-branch rollback failure: " + lease.name)
	}
	return nil
}

type multiBranchRollbackOwner struct {
	lease      ObjectReferenceLease
	panicValue any
}

func (owner *multiBranchRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if owner.panicValue != nil {
		panic(owner.panicValue)
	}
	return owner.lease, nil
}

func TestCloneOwnedObjectReferencesRollsBackAcrossMultipleArrayBranches(t *testing.T) {
	state := &multiBranchRollbackState{calls: make(map[string]int)}
	lease := func(name string) ObjectReferenceLease {
		return &multiBranchRollbackLease{state: state, name: name}
	}
	object := func(name string) Variant {
		return ObjectValue(&multiBranchRollbackOwner{lease: lease(name)})
	}

	firstRecord := UserDefinedValueWithIdentity("FirstRecord", "multi-branch:First", map[string]Variant{
		"Beta": object("Beta"),
	})
	retainPanic := errors.New("second array branch retain panic")
	secondRecord := UserDefinedValueWithIdentity("SecondRecord", "multi-branch:Second", map[string]Variant{
		"Gamma": object("Gamma"),
		"Omega": ObjectValue(&multiBranchRollbackOwner{panicValue: retainPanic}),
	})
	thirdRecord := UserDefinedValueWithIdentity("ThirdRecord", "multi-branch:Third", map[string]Variant{
		"NeverReached": object("NeverReached"),
	})
	records := Array([]Variant{firstRecord, secondRecord, thirdRecord})
	source := UserDefinedValueWithIdentity("MultiBranchOuter", "multi-branch:Outer", map[string]Variant{
		"Alpha": object("Alpha"),
		"Records": records,
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(source)
	}()
	if recovered == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate the second array branch panic")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error", recovered, recovered)
	}
	if !errors.Is(panicErr, retainPanic) {
		t.Fatalf("panic error %v does not preserve the second-branch retain panic", panicErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) {
		t.Fatalf("panic error %v does not expose pending rollback cleanup", panicErr)
	}

	wantInitial := []string{"Gamma", "Beta", "Alpha"}
	if !reflect.DeepEqual(state.order, wantInitial) {
		t.Fatalf("initial rollback order = %v, want %v", state.order, wantInitial)
	}
	if state.calls["Gamma"] != 1 || state.calls["Beta"] != 1 || state.calls["Alpha"] != 1 {
		t.Fatalf("initial rollback calls = %#v, want one attempt for Gamma, Beta, Alpha", state.calls)
	}
	if state.calls["NeverReached"] != 0 {
		t.Fatalf("later array element was unexpectedly visited: %#v", state.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry multi-branch rollback: %v", err)
	}
	wantAfterRetry := []string{"Gamma", "Beta", "Alpha", "Gamma", "Beta", "Alpha"}
	if !reflect.DeepEqual(state.order, wantAfterRetry) {
		t.Fatalf("rollback order after retry = %v, want %v", state.order, wantAfterRetry)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent multi-branch retry: %v", err)
	}
	if !reflect.DeepEqual(state.order, wantAfterRetry) {
		t.Fatalf("idempotent retry changed release order = %v, want %v", state.order, wantAfterRetry)
	}
}
