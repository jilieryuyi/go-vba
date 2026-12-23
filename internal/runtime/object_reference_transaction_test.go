package runtime

import (
	"errors"
	"reflect"
	"testing"
)

// Source: object_reference_transaction_array_default_alias_test.go
type arrayDefaultAliasState struct {
	retains int
	releases []int
}

type arrayDefaultAliasLease struct {
	state *arrayDefaultAliasState
	id int
}

func (lease *arrayDefaultAliasLease) Close() error {
	lease.state.releases = append(lease.state.releases, lease.id)
	return nil
}

type arrayDefaultAliasOwner struct{ state *arrayDefaultAliasState }

func (owner *arrayDefaultAliasOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &arrayDefaultAliasLease{state: owner.state, id: owner.state.retains}, nil
}

func TestCloneOwnedObjectReferencesRetainsArrayDefaultAndElementsSeparately(t *testing.T) {
	state := &arrayDefaultAliasState{}
	owner := &arrayDefaultAliasOwner{state: state}
	source, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, ObjectValue(owner))
	if err != nil {
		t.Fatalf("ArrayWithBounds: %v", err)
	}

	cloned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	// The declared element default and each allocated element are distinct
	// ownership positions, even though all contain the same Host object.
	if state.retains != 4 {
		t.Fatalf("RetainObjectReference calls = %d, want default + three elements (4)", state.retains)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	// Clone acquires the default first, then elements from low to high;
	// teardown releases elements high to low, then the default.
	want := []int{4, 3, 2, 1}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("release order = %v, want reverse acquisition order %v", state.releases, want)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("idempotent CloseOwnedObjectReferences: %v", err)
	}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("repeated close changed releases = %v, want %v", state.releases, want)
	}
}

type arrayDefaultAliasPanicState struct {
	attempts map[int]int
	order    []int
}

type arrayDefaultAliasPanicLease struct {
	state *arrayDefaultAliasPanicState
	id    int
}

func (lease *arrayDefaultAliasPanicLease) Close() error {
	lease.state.attempts[lease.id]++
	lease.state.order = append(lease.state.order, lease.id)
	if lease.id == 1 && lease.state.attempts[lease.id] == 1 {
		panic("injected allocated array default Release panic")
	}
	return nil
}

type arrayDefaultAliasPanicOwner struct {
	state *arrayDefaultAliasPanicState
	next  int
}

func (owner *arrayDefaultAliasPanicOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.next++
	return &arrayDefaultAliasPanicLease{state: owner.state, id: owner.next}, nil
}

func TestCloseOwnedObjectReferencesRetriesAllocatedArrayDefaultAfterElementCleanup(t *testing.T) {
	state := &arrayDefaultAliasPanicState{attempts: make(map[int]int)}
	owner := &arrayDefaultAliasPanicOwner{state: state}
	source, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, ObjectValue(owner))
	if err != nil {
		t.Fatalf("ArrayWithBounds: %v", err)
	}
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(owned)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate allocated array default Release panic")
	}
	if want := []int{4, 3, 2, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order before retry = %v, want %v", state.order, want)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry allocated array default cleanup: %v", err)
	}
	want := []int{4, 3, 2, 1, 1}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order across retry = %v, want %v", state.order, want)
	}
	for id := 2; id <= 4; id++ {
		if state.attempts[id] != 1 {
			t.Errorf("element lease %d Release attempts = %d, want 1", id, state.attempts[id])
		}
	}
	if state.attempts[1] != 2 {
		t.Fatalf("default lease Release attempts = %d, want 2", state.attempts[1])
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent allocated array cleanup: %v", err)
	}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("idempotent close changed release order = %v, want %v", state.order, want)
	}
}

// Source: object_reference_transaction_host_identity_test.go
type ordinaryHostIdentityObject struct {
	name string
}

func TestCloneOwnedObjectReferencesPreservesOrdinaryHostIdentityWithoutLease(t *testing.T) {
	object := &ordinaryHostIdentityObject{name: "worksheet"}
	source := UserDefinedValueWithIdentity("HostRecord", "host:HostRecord:v1", map[string]Variant{
		"Direct": ObjectValue(object),
		"Nested": Array([]Variant{
			ObjectValue(object),
			UserDefinedValueWithIdentity("NestedRecord", "host:NestedRecord:v1", map[string]Variant{
				"Again": ObjectValue(object),
			}),
		}),
	})

	cloned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	direct, err := cloned.Field("Direct")
	if err != nil {
		t.Fatal(err)
	}
	directObject, err := direct.Object()
	if err != nil {
		t.Fatal(err)
	}
	if directObject != object {
		t.Fatalf("direct Host object identity = %p, want original %p", directObject, object)
	}
	nested, err := cloned.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	first, err := nested.Element(0)
	if err != nil {
		t.Fatal(err)
	}
	firstObject, err := first.Object()
	if err != nil {
		t.Fatal(err)
	}
	if firstObject != object {
		t.Fatalf("nested array Host object identity = %p, want original %p", firstObject, object)
	}
	record, err := nested.Element(1)
	if err != nil {
		t.Fatal(err)
	}
	again, err := record.Field("Again")
	if err != nil {
		t.Fatal(err)
	}
	againObject, err := again.Object()
	if err != nil {
		t.Fatal(err)
	}
	if againObject != object {
		t.Fatalf("nested UDT Host object identity = %p, want original %p", againObject, object)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	if directObject != object || object.name != "worksheet" {
		t.Fatal("closing the owned-reference clone changed the ordinary Host object")
	}
}

// Source: object_reference_transaction_mixed_host_native_test.go
type mixedHostNativeState struct {
	retains    int
	closeCalls map[int]int
	closeOrder []int
	hostCloses int
}

type mixedHostNativeLease struct {
	state *mixedHostNativeState
	id    int
}

func (lease *mixedHostNativeLease) Close() error {
	lease.state.closeCalls[lease.id]++
	lease.state.closeOrder = append(lease.state.closeOrder, lease.id)
	if lease.id == 2 && lease.state.closeCalls[lease.id] == 1 {
		return errors.New("injected mixed graph Release failure")
	}
	return nil
}

type mixedHostNativeOwner struct {
	state *mixedHostNativeState
	failAt int
}

func (owner *mixedHostNativeOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	id := owner.state.retains
	lease := &mixedHostNativeLease{state: owner.state, id: id}
	if id == owner.failAt {
		return lease, errors.New("injected mixed graph Retain failure")
	}
	return lease, nil
}

type mixedOrdinaryHostObject struct {
	state *mixedHostNativeState
}

func (object *mixedOrdinaryHostObject) Close() error {
	object.state.hostCloses++
	return nil
}

func TestCloneOwnedObjectReferencesMixedHostAndNativeGraphRollback(t *testing.T) {
	state := &mixedHostNativeState{closeCalls: make(map[int]int)}
	hostObject := &mixedOrdinaryHostObject{state: state}
	nativeOwner := &mixedHostNativeOwner{state: state, failAt: 2}

	// Field names establish deterministic acquisition order: Host is an
	// ordinary identity-preserving object; NativeA acquires a lease; NativeB
	// returns a partial lease and an error. Rollback must touch native leases
	// only and retain the failed cleanup obligation for retry.
	source := UserDefinedValueWithIdentity("MixedRecord", "mixed:MixedRecord:v1", map[string]Variant{
		"NativeB": ObjectValue(nativeOwner),
		"Host":    ObjectValue(hostObject),
		"NativeA": ObjectValue(nativeOwner),
	})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want partial native Retain failure")
	}
	if state.retains != 2 {
		t.Fatalf("native Retain calls = %d, want 2", state.retains)
	}
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("native rollback order = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls during rollback = %d, want 0", state.hostCloses)
	}

	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry native cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("native release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls after retry = %d, want 0", state.hostCloses)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("native lease close calls after retry = %#v, want lease 1 once and partial lease 2 twice", state.closeCalls)
	}
}


func TestCloneOwnedObjectReferencesMixedHostAndNativeArrayRollback(t *testing.T) {
	state := &mixedHostNativeState{closeCalls: make(map[int]int)}
	hostObject := &mixedOrdinaryHostObject{state: state}
	nativeOwner := &mixedHostNativeOwner{state: state, failAt: 2}

	// Exercise the same ownership boundary through an array container: ordinary
	// Host values preserve identity, while native values acquire independent
	// leases. The second native occurrence returns a partial lease and fails.
	source := Array([]Variant{
		ObjectValue(nativeOwner),
		ObjectValue(hostObject),
		ObjectValue(nativeOwner),
	})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want partial native Retain failure")
	}
	if state.retains != 2 {
		t.Fatalf("native Retain calls = %d, want 2", state.retains)
	}
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("array rollback order = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls during array rollback = %d, want 0", state.hostCloses)
	}

	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry array native cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("array release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls after array retry = %d, want 0", state.hostCloses)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("array native lease close calls after retry = %#v, want lease 1 once and partial lease 2 twice", state.closeCalls)
	}
}

// Source: object_reference_transaction_multi_branch_rollback_test.go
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

// Source: object_reference_transaction_nested_arrays_rollback_test.go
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

// Source: object_reference_transaction_nested_rollback_test.go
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

// Source: object_reference_transaction_nested_udt_test.go
type nestedUDTRollbackState struct {
	retains    int
	closeCalls map[int]int
	closeOrder []int
}

type nestedUDTRollbackLease struct {
	state *nestedUDTRollbackState
	id    int
}

func (lease *nestedUDTRollbackLease) Close() error {
	lease.state.closeCalls[lease.id]++
	lease.state.closeOrder = append(lease.state.closeOrder, lease.id)
	if lease.id == 2 && lease.state.closeCalls[lease.id] == 1 {
		return errors.New("injected nested UDT rollback Release failure")
	}
	return nil
}

type nestedUDTRollbackOwner struct {
	state *nestedUDTRollbackState
}

func (owner *nestedUDTRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	id := owner.state.retains
	lease := &nestedUDTRollbackLease{state: owner.state, id: id}
	if id == 2 {
		return lease, errors.New("injected nested UDT retain failure")
	}
	return lease, nil
}

func TestCloneOwnedObjectReferencesRollsBackDuplicateUDTFieldsInReverseAcquisitionOrder(t *testing.T) {
	state := &nestedUDTRollbackState{closeCalls: make(map[int]int)}
	owner := &nestedUDTRollbackOwner{state: state}

	// The UDT constructor preserves the same Host object in two declared
	// fields. The clone path must visit fields in stable ascending-name order,
	// independent of Go map iteration order.
	record := UserDefinedValueWithIdentity("TRecord", "module:TRecord", map[string]Variant{
		"B": ObjectValue(owner),
		"A": ObjectValue(owner),
	})
	source := Array([]Variant{record})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want nested UDT retain failure")
	}
	if state.retains != 2 {
		t.Fatalf("retain calls = %d, want 2", state.retains)
	}
	// A is acquired first, B returns a partial lease and fails. Rollback must
	// release B and then A, exactly reversing the acquisition sequence.
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("rollback release order = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 1 {
		t.Fatalf("rollback close calls = %#v, want one close per acquired lease", state.closeCalls)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry pending cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("close calls after retry = %#v, want A once and B twice", state.closeCalls)
	}
}

// Source: object_reference_transaction_partial_clone_retry_test.go
type partialAutomationCloneObject struct {
	closeCalls int
	failFirst bool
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

// Source: object_reference_transaction_partial_lease_panic_test.go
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

// Source: object_reference_transaction_partial_retain_test.go
type partialRetainRollbackState struct {
	retainCalls   int
	retainErrorAt int
	failAt        int
	closeCalls    map[int]int
	closeOrder    []int
}

type partialRetainRollbackLease struct {
	state *partialRetainRollbackState
	id    int
}

func (lease *partialRetainRollbackLease) Close() error {
	lease.state.closeCalls[lease.id]++
	lease.state.closeOrder = append(lease.state.closeOrder, lease.id)
	if lease.id == lease.state.failAt && lease.state.closeCalls[lease.id] == 1 {
		return errors.New("injected partial-retain Release failure")
	}
	return nil
}

type partialRetainRollbackOwner struct {
	state *partialRetainRollbackState
}

func (owner *partialRetainRollbackOwner) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	return owner.RetainObjectReference()
}

func (owner *partialRetainRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retainCalls++
	id := owner.state.retainCalls
	lease := &partialRetainRollbackLease{state: owner.state, id: id}
	if id == owner.state.retainErrorAt {
		// A lease returned together with an error is still an acquired
		// resource and must participate in transaction rollback.
		return lease, errors.New("injected retain failure after partial acquisition")
	}
	return lease, nil
}

func TestCloneOwnedObjectReferencesRollsBackPartialRetainAndPreservesFailedRelease(t *testing.T) {
	state := &partialRetainRollbackState{retainErrorAt: 2, failAt: 2, closeCalls: make(map[int]int)}
	owner := &partialRetainRollbackOwner{state: state}
	source := Array([]Variant{ObjectValue(owner), ObjectValue(owner)})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want partial retain failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if state.retainCalls != 2 {
		t.Fatalf("retain calls = %d, want 2", state.retainCalls)
	}
	// Rollback walks acquisitions backward. The second (partially acquired)
	// lease fails to release; the first lease must still be released.
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("rollback release order = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 1 {
		t.Fatalf("rollback close calls = %#v, want one attempt per lease", state.closeCalls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry pending rollback cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("close calls after retry = %#v, want lease 1 once and lease 2 twice", state.closeCalls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent pending cleanup retry: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("idempotent retry changed release order = %v, want %v", state.closeOrder, want)
	}
}

func TestCloneOwnedObjectReferencesForTracksPartialRetainUntilRollbackRetry(t *testing.T) {
	state := &partialRetainRollbackState{retainErrorAt: 1, failAt: 1, closeCalls: make(map[int]int)}
	owner := &partialRetainRollbackOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	_, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferencesFor succeeded; want partial retain failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner token status after failed rollback = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if state.retainCalls != 1 || state.closeCalls[1] != 1 {
		t.Fatalf("retain/close calls = %d/%d, want 1/1", state.retainCalls, state.closeCalls[1])
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry partial retain rollback: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("owner token status after rollback retry = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closeCalls[1] != 2 {
		t.Fatalf("Host Close attempts after retry = %d, want 2", state.closeCalls[1])
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent pending rollback retry: %v", err)
	}
	if state.closeCalls[1] != 2 {
		t.Fatalf("Host Close attempts after idempotent retry = %d, want 2", state.closeCalls[1])
	}
}

// Source: object_reference_transaction_partial_rollback_panic_test.go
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

// Source: object_reference_transaction_repeated_alias_test.go
type repeatedAliasState struct {
	retains int
	releases []int
}

type repeatedAliasLease struct {
	state *repeatedAliasState
	id int
}

func (lease *repeatedAliasLease) Close() error {
	lease.state.releases = append(lease.state.releases, lease.id)
	return nil
}

type repeatedAliasOwner struct{ state *repeatedAliasState }

func (owner *repeatedAliasOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &repeatedAliasLease{state: owner.state, id: owner.state.retains}, nil
}

func TestCloneOwnedObjectReferencesRetainsRepeatedArrayAliasesIndependently(t *testing.T) {
	state := &repeatedAliasState{}
	owner := &repeatedAliasOwner{state: state}
	source := Array([]Variant{
		ObjectValue(owner),
		Array([]Variant{
			ObjectValue(owner),
			ObjectValue(owner),
		}),
		ObjectValue(owner),
	})

	cloned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	if state.retains != 4 {
		t.Fatalf("RetainObjectReference calls = %d, want one independent lease per occurrence (4)", state.retains)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	want := []int{4, 3, 2, 1}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("release order = %v, want reverse acquisition order %v", state.releases, want)
	}

	// Closing the same snapshot again must not release any occurrence twice.
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("idempotent CloseOwnedObjectReferences: %v", err)
	}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("repeated close changed releases = %v, want %v", state.releases, want)
	}
}

// Source: object_reference_transaction_retain_panic_test.go
type retainPanicRollbackLease struct {
	calls    int
	panicNil bool
}

func (l *retainPanicRollbackLease) Close() error {
	l.calls++
	if l.calls == 1 {
		if l.panicNil {
			panic(nil)
		}
		panic(errors.New("injected rollback release panic after retain panic"))
	}
	return nil
}

type retainPanicRollbackOwner struct {
	lease ObjectReferenceLease
	panicValue any
	panicNil   bool
}

func (o *retainPanicRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if o.panicNil {
		panic(nil)
	}
	if o.panicValue != nil {
		panic(o.panicValue)
	}
	return o.lease, nil
}

func TestCloneOwnedObjectReferencesPreservesRetainPanicAndRollbackCleanup(t *testing.T) {
	retainPanic := errors.New("injected RetainObjectReference panic")
	lease := &retainPanicRollbackLease{}
	source := UserDefinedValueWithIdentity("RetainPanicRecord", "retain-panic-rollback-v1", map[string]Variant{
		"Alpha": ObjectValue(&retainPanicRollbackOwner{lease: lease}),
		"Beta":  ObjectValue(&retainPanicRollbackOwner{panicValue: retainPanic}),
	})

	var recoveredValue any
	func() {
		defer func() {
			recoveredValue = recover()
		}()
		_, _ = CloneOwnedObjectReferences(source)
	}()
	if recoveredValue == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate RetainObjectReference panic")
	}
	recoveredErr, ok := recoveredValue.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error preserving original panic", recoveredValue, recoveredValue)
	}
	if !errors.Is(recoveredErr, retainPanic) {
		t.Fatalf("recovered panic %v does not preserve original Retain panic", recoveredErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(recoveredErr, &pending) {
		t.Fatalf("recovered panic %v does not expose pending rollback cleanup", recoveredErr)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls = %d, want one panicking attempt", lease.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry rollback cleanup retained from panic path: %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent rollback retry: %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after idempotent retry = %d, want 2", lease.calls)
	}
}

func TestCloneOwnedObjectReferencesRollsBackAfterRetainPanicNil(t *testing.T) {
	lease := &retainPanicRollbackLease{}
	source := Array([]Variant{
		ObjectValue(&retainPanicRollbackOwner{lease: lease}),
		ObjectValue(&retainPanicRollbackOwner{panicNil: true}),
	})

	var recoveredValue any
	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				recoveredValue = recover()
			}
		}()
		_, _ = CloneOwnedObjectReferences(source)
		completed = true
	}()
	if !didPanic {
		t.Fatal("CloneOwnedObjectReferences did not propagate panic(nil)")
	}
	if recoveredValue == nil {
		t.Fatal("panic(nil) plus rollback failure did not preserve pending cleanup error")
	}
	recoveredErr, ok := recoveredValue.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error exposing rollback cleanup", recoveredValue, recoveredValue)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(recoveredErr, &pending) {
		t.Fatalf("recovered panic %v does not expose pending rollback cleanup", recoveredErr)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls after panic(nil) = %d, want 1", lease.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry rollback cleanup after panic(nil): %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
}

func TestCloneOwnedObjectReferencesPreservesNilPanicDuringRollback(t *testing.T) {
	lease := &retainPanicRollbackLease{panicNil: true}
	source := Array([]Variant{
		ObjectValue(&retainPanicRollbackOwner{lease: lease}),
		ObjectValue(&retainPanicRollbackOwner{panicNil: true}),
	})

	var recoveredValue any
	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				recoveredValue = recover()
			}
		}()
		_, _ = CloneOwnedObjectReferences(source)
		completed = true
	}()
	if !didPanic {
		t.Fatal("CloneOwnedObjectReferences did not propagate panic(nil)")
	}
	if recoveredValue == nil {
		t.Fatal("rollback panic(nil) was swallowed instead of preserving pending cleanup")
	}
	recoveredErr, ok := recoveredValue.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want pending cleanup error", recoveredValue, recoveredValue)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(recoveredErr, &pending) {
		t.Fatalf("recovered panic %v does not expose pending cleanup", recoveredErr)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls = %d, want 1", lease.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry cleanup after rollback panic(nil): %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
}

// Source: object_reference_transaction_sibling_mixed_failure_test.go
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