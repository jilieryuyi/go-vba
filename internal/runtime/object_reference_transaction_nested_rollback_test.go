package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type nestedTransactionRollbackState struct {
	order []string
	calls map[string]int
}

type nestedTransactionRollbackLease struct {
	state *nestedTransactionRollbackState
	name  string
	fail  bool
}

func (lease *nestedTransactionRollbackLease) Close() error {
	lease.state.calls[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.fail && lease.state.calls[lease.name] == 1 {
		return errors.New("injected nested rollback release failure: " + lease.name)
	}
	return nil
}

type nestedTransactionRollbackOwner struct {
	lease      ObjectReferenceLease
	retainErr  error
	panicValue any
}

func (owner *nestedTransactionRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if owner.panicValue != nil {
		panic(owner.panicValue)
	}
	return owner.lease, owner.retainErr
}

func TestCloneOwnedObjectReferencesRollsBackNestedArrayUDTInReverseAcquisitionOrder(t *testing.T) {
	state := &nestedTransactionRollbackState{calls: make(map[string]int)}
	alpha := &nestedTransactionRollbackLease{state: state, name: "Alpha", fail: true}
	beta := &nestedTransactionRollbackLease{state: state, name: "Beta", fail: true}
	retainPanic := errors.New("nested Gamma retain panic")

	inner := UserDefinedValueWithIdentity("InnerRollback", "nested-rollback:Inner", map[string]Variant{
		"Beta": ObjectValue(&nestedTransactionRollbackOwner{
			lease: beta,
			retainErr: errors.New("Beta returned a lease and an error"),
		}),
		"Gamma": ObjectValue(&nestedTransactionRollbackOwner{panicValue: retainPanic}),
	})
	nestedArray := Array([]Variant{inner})
	source := UserDefinedValueWithIdentity("OuterRollback", "nested-rollback:Outer", map[string]Variant{
		"Alpha":  ObjectValue(&nestedTransactionRollbackOwner{lease: alpha}),
		"Records": nestedArray,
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
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) {
		t.Fatalf("panic error %v does not expose pending rollback cleanup", panicErr)
	}

	if got, want := state.order, []string{"Beta", "Alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("initial nested rollback order = %v, want %v", got, want)
	}
	if state.calls["Beta"] != 1 || state.calls["Alpha"] != 1 {
		t.Fatalf("initial rollback calls = %#v, want one attempt for each acquired lease", state.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry nested rollback cleanup: %v", err)
	}
	if got, want := state.order, []string{"Beta", "Alpha", "Beta", "Alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("nested rollback order after retry = %v, want %v", got, want)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent nested rollback retry: %v", err)
	}
	if got, want := state.order, []string{"Beta", "Alpha", "Beta", "Alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("idempotent retry changed release order = %v, want %v", got, want)
	}
}
