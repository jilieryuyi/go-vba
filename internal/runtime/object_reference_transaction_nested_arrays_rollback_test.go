package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type nestedArraysRollbackState struct {
	order []string
	calls map[string]int
}

type nestedArraysRollbackLease struct {
	state *nestedArraysRollbackState
	name  string
}

func (lease *nestedArraysRollbackLease) Close() error {
	lease.state.calls[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.state.calls[lease.name] == 1 {
		return errors.New("injected nested-arrays rollback failure: " + lease.name)
	}
	return nil
}

type nestedArraysRollbackOwner struct {
	lease      ObjectReferenceLease
	retainErr  error
	panicValue any
}

func (owner *nestedArraysRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if owner.panicValue != nil {
		panic(owner.panicValue)
	}
	return owner.lease, owner.retainErr
}

func TestCloneOwnedObjectReferencesRollsBackAcrossNestedArraysWithPartialLeaseErrorAndPanic(t *testing.T) {
	state := &nestedArraysRollbackState{calls: make(map[string]int)}
	lease := func(name string) ObjectReferenceLease {
		return &nestedArraysRollbackLease{state: state, name: name}
	}
	object := func(name string) Variant {
		return ObjectValue(&nestedArraysRollbackOwner{lease: lease(name)})
	}

	partialLeaseErr := errors.New("Beta returned a lease and an error")
	retainPanic := errors.New("Gamma retain panic inside nested array")
	innerRecord := UserDefinedValueWithIdentity("InnerRecord", "nested-arrays:Inner", map[string]Variant{
		"Beta": ObjectValue(&nestedArraysRollbackOwner{
			lease:     lease("Beta"),
			retainErr: partialLeaseErr,
		}),
		"Gamma": ObjectValue(&nestedArraysRollbackOwner{panicValue: retainPanic}),
	})
	innerArray := Array([]Variant{innerRecord})
	middleArray := Array([]Variant{innerArray})
	laterArray := Array([]Variant{Array([]Variant{object("NeverReached")})})
	source := UserDefinedValueWithIdentity("NestedArraysOuter", "nested-arrays:Outer", map[string]Variant{
		"Alpha": object("Alpha"),
		"Items": Array([]Variant{middleArray, laterArray}),
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(source)
	}()
	if recovered == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate nested retain panic")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error", recovered, recovered)
	}
	if !errors.Is(panicErr, retainPanic) {
		t.Fatalf("panic error %v does not preserve nested retain panic", panicErr)
	}
	if !errors.Is(panicErr, partialLeaseErr) {
		t.Fatalf("panic error %v does not preserve partial lease error", panicErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) {
		t.Fatalf("panic error %v does not expose pending rollback cleanup", panicErr)
	}

	wantInitial := []string{"Beta", "Alpha"}
	if !reflect.DeepEqual(state.order, wantInitial) {
		t.Fatalf("initial nested-array rollback order = %v, want %v", state.order, wantInitial)
	}
	if state.calls["Beta"] != 1 || state.calls["Alpha"] != 1 {
		t.Fatalf("initial rollback calls = %#v, want one attempt for Beta and Alpha", state.calls)
	}
	if state.calls["NeverReached"] != 0 {
		t.Fatalf("later nested array branch was visited after panic: %#v", state.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry nested-array rollback: %v", err)
	}
	wantAfterRetry := []string{"Beta", "Alpha", "Beta", "Alpha"}
	if !reflect.DeepEqual(state.order, wantAfterRetry) {
		t.Fatalf("rollback order after retry = %v, want %v", state.order, wantAfterRetry)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent nested-array rollback retry: %v", err)
	}
	if !reflect.DeepEqual(state.order, wantAfterRetry) {
		t.Fatalf("idempotent retry changed release order = %v, want %v", state.order, wantAfterRetry)
	}
}
