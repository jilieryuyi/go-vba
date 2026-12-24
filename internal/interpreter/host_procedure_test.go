package interpreter

import (
	"context"
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// Source: internal/interpreter/host_procedure_byval_preflight_test.go
// A Host reference attached to ByVal is a contract violation. Rejection must
// happen before identity, lease, or Read callbacks can observe the adapter.
func TestHostProcedureRejectsByValReferenceBeforeAdapterCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValReferencePreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
				Name: "value",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	reference := &leaseAwareHostReference{
		identity: "must-not-be-sampled",
		value: runtime.Long(41),
		events: &events,
	}
	supplied := []HostCallArgument{{Name: "value", Value: runtime.Long(7), Reference: reference}}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostByValReferencePreflight", "Accept", supplied,
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if !reflect.DeepEqual(events, []string{}) {
		t.Fatalf("adapter callbacks ran during ByVal preflight: %#v", events)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.LongKind {
		t.Fatalf("updated arguments = %#v, want unchanged Long value", updated)
	}
	if got, convErr := updated[0].Value.Int64(); convErr != nil || got != 7 {
		t.Fatalf("returned ByVal value = %v, %v; want 7", got, convErr)
	}
	if updated[0].Reference != reference {
		t.Fatal("preflight result unexpectedly replaced the caller's reference")
	}
}

// Typed-nil references must be rejected before invoking optional identity or
// transaction capabilities; interface != nil is not sufficient in Go.
func TestHostProcedureRejectsTypedNilByRefBeforeAdapterCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTypedNilReferencePreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
				Name: "value",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByRef,
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	var typedNil *leaseAwareHostReference
	var reference runtime.ArgumentReference = typedNil
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostTypedNilReferencePreflight", "Accept",
		[]HostCallArgument{{Name: "value", Value: runtime.Long(7), Reference: reference}},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestHostProcedureRejectsParamArrayReferenceBeforeAdapterCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostParamArrayReferencePreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "Accept",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
					Passing: ast.ByVal,
					ParamArray: true,
					IsArray: true,
				}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	reference := &leaseAwareHostReference{
		identity: "paramarray-must-not-be-sampled",
		value: runtime.Long(41),
		events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostParamArrayReferencePreflight", "Accept",
		[]HostCallArgument{{Value: runtime.Long(7), Reference: reference}},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks ran during ParamArray preflight: %#v", events)
	}

	// A typed-nil interface is still a supplied Host reference. It must be
	// rejected by the same preflight without dereferencing the nil pointer.
	var typedNilReference *leaseAwareHostReference
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostParamArrayReferencePreflight", "Accept",
		[]HostCallArgument{{Value: runtime.Long(7), Reference: typedNilReference}},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("typed-nil reference error = %v, want ErrUnsupportedArgument", err)
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks ran for typed-nil ParamArray reference: %#v", events)
	}
}

func TestHostProcedurePreflightsAllArgumentsBeforeSamplingAnyByRefIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMixedArgumentPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "writable",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				},
				{
					Name: "snapshot",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
				},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	validByRef := &leaseAwareHostReference{
		identity: "valid-first-byref",
		value: runtime.Long(11),
		events: &events,
	}
	invalidByVal := &leaseAwareHostReference{
		identity: "invalid-later-byval",
		value: runtime.Long(22),
		events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostMixedArgumentPreflight", "Accept",
		[]HostCallArgument{
			{Name: "writable", Value: runtime.Long(11), Reference: validByRef},
			{Name: "snapshot", Value: runtime.Long(22), Reference: invalidByVal},
		},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if len(events) != 0 {
		t.Fatalf("ByRef identity was sampled before full argument preflight completed: %#v", events)
	}
}

// Source: internal/interpreter/host_procedure_byval_snapshot_test.go
// ByVal receives a value snapshot. Mutating the callee's array must not mutate
// the caller's array backing storage.
func TestHostProcedureByValArrayClonesCallerValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValArraySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Overwrite", ast.SubProcedure, []*ast.Parameter{{
				Name: "values",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
				Dimensions: []*ast.ArrayBound{{}},
			}}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(10))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostByValArraySnapshot", "Overwrite", []HostCallArgument{{
		Value: array,
	}})
	if err != nil {
		t.Fatalf("invoke ByVal procedure: %v", err)
	}
	got, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read caller-owned array: %v", err)
	}
	if number, convErr := got.Int64(); convErr != nil || number != 10 {
		t.Fatalf("caller array element = %v, %v; want 10 (ByVal callee must mutate only its clone)", got, convErr)
	}
}

// ByVal Object copies the variable slot, not the referenced object. Replacing
// the callee's parameter must not replace the caller's slot, while the
// copied slot must continue to refer to the exact same object instance.
func TestHostProcedureByValObjectCopiesSlotAndPreservesObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValObjectSlot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ClearLocal", ast.SubProcedure, []*ast.Parameter{{
				Name: "item",
				Type: &ast.TypeReference{Name: "Object", IsObject: true},
				Passing: ast.ByVal,
			}}, nil, "Set item = Nothing"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	object := &testHostObject{}
	hostValue := runtime.ObjectValue(object)
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostByValObjectSlot", "ClearLocal", []HostCallArgument{{
		Value: hostValue,
	}})
	if err != nil {
		t.Fatalf("invoke ByVal Object procedure: %v", err)
	}
	if hostValue.Kind() != runtime.ObjectKind {
		t.Fatalf("caller value kind = %s, want Object; ByVal replacement must remain local", hostValue.Kind())
	}
	gotObject, err := hostValue.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if gotObject != object {
		t.Fatalf("Host object identity changed: got %p, want %p", gotObject, object)
	}
}


type hostByValObjectLeaseState struct {
	retains int
	releases int
}

type hostByValObjectLease struct {
	state *hostByValObjectLeaseState
}

func (lease *hostByValObjectLease) Close() error {
	lease.state.releases++
	return nil
}

type hostByValOwnedObject struct {
	state *hostByValObjectLeaseState
}

func (object *hostByValOwnedObject) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	object.state.retains++
	return &hostByValObjectLease{state: object.state}, nil
}

// A ByVal Object argument carries object identity but not the caller's
// variable slot. The procedure activation must acquire its own object-reference
// lease and release it when the frame closes, even when the callee rebinds it.
func TestHostProcedureByValObjectRetainsAndReleasesFrameLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValObjectLease",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ClearLocal", ast.SubProcedure, []*ast.Parameter{{
				Name: "item",
				Type: &ast.TypeReference{Name: "Object", IsObject: true},
				Passing: ast.ByVal,
			}}, nil, "Set item = Nothing"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := &hostByValObjectLeaseState{}
	object := &hostByValOwnedObject{state: state}
	hostValue := runtime.ObjectValue(object)
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostByValObjectLease", "ClearLocal", []HostCallArgument{{
		Value: hostValue,
	}})
	if err != nil {
		t.Fatalf("invoke ByVal Object procedure: %v", err)
	}
	if state.retains != 1 || state.releases != 1 {
		t.Fatalf("object reference retains/releases = %d/%d, want 1/1 after activation cleanup", state.retains, state.releases)
	}
	if hostValue.Kind() != runtime.ObjectKind {
		t.Fatalf("caller value kind = %s, want Object", hostValue.Kind())
	}
	got, err := hostValue.Object()
	if err != nil {
		t.Fatalf("read Host object: %v", err)
	}
	if got != object {
		t.Fatalf("Host object identity changed: got %p, want %p", got, object)
	}
	
}


// Object references nested inside a ByVal Variant array need the same
// activation ownership as a scalar Object parameter. This catches shallow
// cleanup that would otherwise omit nested object values.
func TestHostProcedureByValVariantArrayOwnsNestedObjectLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValVariantArrayLease",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
				Name: "items",
				Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				Passing: ast.ByVal,
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := &hostByValObjectLeaseState{}
	object := &hostByValOwnedObject{state: state}
	array := runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostByValVariantArrayLease", "Accept", []HostCallArgument{{
		Value: array,
	}})
	if err != nil {
		t.Fatalf("invoke ByVal Variant-array procedure: %v", err)
	}
	if state.retains != 1 || state.releases != 1 {
		t.Fatalf("nested object reference retains/releases = %d/%d, want 1/1", state.retains, state.releases)
	}
	
}

// Source: internal/interpreter/host_procedure_class_ownership_test.go
// This test uses a real classInstance rather than a synthetic
// ObjectReferenceOwner. A Host ByRef stage owns two snapshots (original and
// current); both must pin the source Context until invocation cleanup drains
// them. Releasing the caller's original Variant must not dispose the object
// while either staged snapshot remains alive.
func TestHostProcedureStagePinsRealClassInstanceUntilCleanup(t *testing.T) {
	source := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "HostByRefPinnedClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mValue",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Value = mValue"),
			},
		},
	}
	if err := source.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := source.Evaluate(parseExpressionForContext("New HostByRefPinnedClass"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("object type = %T, want *classInstance", object)
	}
	// A New expression product holds no reference lease of its own, so the
	// test's "caller" must acquire one explicitly; otherwise the first release
	// of any derived lease would dispose the instance.
	callerLease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain caller reference to original instance: %v", err)
	}

	hostContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	writer := &variable{name: "hostByRefWriter"}
	busySibling := &variable{name: "hostByRefBusySibling"}
	stage := &hostProcedureStage{cells: []*variable{writer, busySibling}}
	if err := stage.initializeOwned(hostContext, value); err != nil {
		t.Fatalf("initialize Host ByRef stage: %v", err)
	}

	secondValue, err := source.Evaluate(parseExpressionForContext("New HostByRefPinnedClass"))
	if err != nil {
		t.Fatalf("construct replacement class: %v", err)
	}
	secondObject, err := secondValue.Object()
	if err != nil {
		t.Fatalf("read replacement class object: %v", err)
	}
	secondInstance, ok := secondObject.(*classInstance)
	if !ok {
		t.Fatalf("replacement object type = %T, want *classInstance", secondObject)
	}
	secondCallerLease, err := secondInstance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain caller reference to replacement instance: %v", err)
	}

	// A busy alias sibling rejects publication. The candidate's temporary
	// Host lease must be released while the original stage remains unchanged.
	busySibling.accessMu.Lock()
	rejectedErr := stage.assignAndPublish(writer, secondValue)
	busySibling.accessMu.Unlock()
	if !errors.Is(rejectedErr, ErrVariableBusy) {
		t.Fatalf("replace with busy alias sibling = %v, want ErrVariableBusy", rejectedErr)
	}
	// A rejected publication must release the candidate lease and leave only
	// the caller's own reference on the replacement instance.
	secondInstance.referenceMu.Lock()
	referencesAfterRejectedCandidate := secondInstance.references
	secondInstance.referenceMu.Unlock()
	if referencesAfterRejectedCandidate != 1 {
		t.Fatalf("replacement references after rejected publication = %d, want 1 (caller lease only)", referencesAfterRejectedCandidate)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 2 {
		t.Fatalf("foreign owners/references after rejected publication = %d/%d, want 1/2", owners, references)
	}
	if err := stage.assignAndPublish(writer, secondValue); err != nil {
		t.Fatalf("replace staged Class instance after retry: %v", err)
	}
	instance.referenceMu.Lock()
	firstReferences := instance.references
	instance.referenceMu.Unlock()
	secondInstance.referenceMu.Lock()
	secondReferences := secondInstance.references
	secondInstance.referenceMu.Unlock()
	if firstReferences != 3 || secondReferences != 2 {
		t.Fatalf("references after replacement = old:%d new:%d, want old caller+two retained snapshots (3), new caller+current snapshot (2)", firstReferences, secondReferences)
	}
	if instance.disposed || secondInstance.disposed {
		t.Fatal("a Class instance was disposed during Host ByRef replacement")
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 3 {
		t.Fatalf("foreign owners/references after replacement = %d/%d, want 1/3", owners, references)
	}

	if err := callerLease.Close(); err != nil {
		t.Fatalf("release caller's original object reference: %v", err)
	}
	if err := secondCallerLease.Close(); err != nil {
		t.Fatalf("release caller's replacement object reference: %v", err)
	}
	instance.referenceMu.Lock()
	firstReferences = instance.references
	instance.referenceMu.Unlock()
	secondInstance.referenceMu.Lock()
	secondReferences = secondInstance.references
	secondInstance.referenceMu.Unlock()
	if firstReferences != 2 || secondReferences != 1 {
		t.Fatalf("references after caller releases = old:%d new:%d, want old:2 new:1", firstReferences, secondReferences)
	}

	closeErr := source.Close()
	var foreignOwnerErr *ForeignClassOwnerReferencesError
	if !errors.As(closeErr, &foreignOwnerErr) {
		t.Fatalf("source Context.Close error = %v, want ForeignClassOwnerReferencesError", closeErr)
	}
	if instance.disposed || secondInstance.disposed {
		t.Fatal("source Context disposed a Class instance while Host ByRef leases remained")
	}

	if err := stage.closeOwned(hostContext); err != nil {
		t.Fatalf("release Host ByRef stage snapshots: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("stage owner status after cleanup = closed:%t outstanding:%d, want closed: true, outstanding: 0", closed, outstanding)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign owner counts after stage cleanup = %d/%d, want 0/0", owners, references)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("retry source Context.Close after Host cleanup: %v", err)
	}
	if !instance.disposed || !secondInstance.disposed {
		t.Fatalf("Class disposal after final Host lease release = old:%t new:%t, want both disposed", instance.disposed, secondInstance.disposed)
	}
}


// classHostArgumentReference models Host-owned object storage. Its owner token
// deliberately outlives one VBA invocation: a successful Host Write must keep
// the committed Class instance alive after the invocation stage is drained.
type classHostArgumentReference struct {
	value    runtime.Variant
	owner    *runtime.ObjectReferenceOwnerToken
	identity string
}

func newClassHostArgumentReference(value runtime.Variant, identity string) (*classHostArgumentReference, error) {
	owner := runtime.NewObjectReferenceOwnerToken()
	owned, err := runtime.CloneOwnedObjectReferencesFor(value, owner)
	if err != nil {
		owner.CloseAdmission()
		return nil, err
	}
	return &classHostArgumentReference{value: owned, owner: owner, identity: identity}, nil
}

func (r *classHostArgumentReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *classHostArgumentReference) Write(value runtime.Variant) error {
	next, err := runtime.CloneOwnedObjectReferencesFor(value, r.owner)
	if err != nil {
		return err
	}
	if err := runtime.CloseOwnedObjectReferences(r.value); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return err
	}
	r.value = next
	return nil
}

func (r *classHostArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *classHostArgumentReference) Close() error {
	if r == nil || r.owner == nil {
		return nil
	}
	r.owner.CloseAdmission()
	if err := runtime.CloseOwnedObjectReferences(r.value); err != nil {
		return err
	}
	r.value = runtime.Empty()
	if closed, outstanding := r.owner.Status(); !closed || outstanding != 0 {
		return fmt.Errorf("Host object owner status after close = closed:%t outstanding:%d", closed, outstanding)
	}
	return nil
}

func TestInvokePublicProcedureWithHostArgumentsRetainsCommittedClassValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"HostClassBefore", "HostClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassCommit",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{
					Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set item = New HostClassAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Host procedure module: %v", err)
	}

	initial, err := ctx.Evaluate(parseExpressionForContext("New HostClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class object: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	hostReference, err := newClassHostArgumentReference(initial, "workbook:sheet1:A1")
	if err != nil {
		t.Fatalf("initialize Host object storage: %v", err)
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostClassCommit",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: hostReference}},
	)
	if err != nil {
		t.Fatalf("invoke Host ByRef Class replacement: %v", err)
	}

	committedObject, err := hostReference.value.Object()
	if err != nil {
		t.Fatalf("read committed Host object: %v", err)
	}
	committedInstance, ok := committedObject.(*classInstance)
	if !ok {
		t.Fatalf("committed Host object type = %T, want *classInstance", committedObject)
	}
	if committedInstance.className() != "HostClassAfter" {
		t.Fatalf("committed Host class = %q, want HostClassAfter", committedInstance.className())
	}
	if !initialInstance.disposed {
		t.Fatal("replaced initial Class remains alive after Host committed the replacement and invocation cleanup")
	}
	if closed, outstanding := hostReference.owner.Status(); closed || outstanding != 1 {
		t.Fatalf("Host storage owner after invocation = closed:%t outstanding:%d, want false/1", closed, outstanding)
	}

	// The invocation stage has already been cleaned up. The remaining owner
	// lease belongs to the Host adapter and must keep the committed object alive.
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while Host storage retained the committed Class")
	}
	if committedInstance.disposed {
		t.Fatal("committed Class was disposed while Host storage still owned it")
	}
	if err := hostReference.Close(); err != nil {
		t.Fatalf("release Host-owned committed Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after Host storage release: %v", err)
	}
	if !committedInstance.disposed {
		t.Fatal("committed Class was not disposed after Host storage released its final lease")
	}
}


// classHostTransactionCoordinator is a minimal transactional Host adapter.
// It keeps staged object references in transaction-local ownership and only
// transfers them into persistent storage after Commit.
type classHostTransactionCoordinator struct {
	storage       *classHostArgumentReference
	beginCalls    int
	beginErr      error
	beginRetainsStorage bool
	commitCalls   int
	rollbackCalls int
	closeCalls    int
	stageErr      error
	stagePanic    any
	commitErr     error
	commitPanic   any
	commitPanicBeforePublication bool
	commitPublishesBeforeError bool
	rollbackErr   error
	rollbackPanic any
	closePanics   []any
	closeErrors   []error
	stagedClass   *classInstance
}

func (c *classHostTransactionCoordinator) Identity() string {
	return "class-host-transaction-coordinator"
}

func (c *classHostTransactionCoordinator) Begin(_ context.Context, _ string, _ []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.beginCalls++
	tx := &classHostTransaction{coordinator: c, owner: runtime.NewObjectReferenceOwnerToken()}
	if c.beginRetainsStorage {
		value, err := c.storage.Read()
		if err != nil {
			return tx, err
		}
		object, err := value.Object()
		if err == nil {
			tx.coordinator.stagedClass, _ = object.(*classInstance)
		}
		tx.staged, err = runtime.CloneOwnedObjectReferencesFor(value, tx.owner)
		if err != nil {
			return tx, err
		}
		tx.hasStaged = true
	}
	return tx, c.beginErr
}

type classHostTransaction struct {
	coordinator *classHostTransactionCoordinator
	owner       *runtime.ObjectReferenceOwnerToken
	staged      runtime.Variant
	hasStaged   bool
	committed   bool
	closeIndex  int
}

func (tx *classHostTransaction) Read(_ context.Context, _ runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return tx.coordinator.storage.Read()
}

func (tx *classHostTransaction) Stage(_ context.Context, _ runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	if object, objectErr := value.Object(); objectErr == nil {
		if instance, ok := object.(*classInstance); ok {
			tx.coordinator.stagedClass = instance
		}
	}
	next, err := runtime.CloneOwnedObjectReferencesFor(value, tx.owner)
	if err != nil {
		return err
	}
	if tx.hasStaged {
		if err := runtime.CloseOwnedObjectReferences(tx.staged); err != nil {
			_ = runtime.CloseOwnedObjectReferences(next)
			return err
		}
	}
	tx.staged, tx.hasStaged = next, true
	if tx.coordinator.stagePanic != nil {
		panic(tx.coordinator.stagePanic)
	}
	return tx.coordinator.stageErr
}

func (tx *classHostTransaction) Commit(context.Context) error {
	if !tx.hasStaged {
		return errors.New("transaction has no staged Class value")
	}
	tx.coordinator.commitCalls++
	if tx.coordinator.commitErr != nil && !tx.coordinator.commitPublishesBeforeError {
		return tx.coordinator.commitErr
	}
	if tx.coordinator.commitPanicBeforePublication {
		panic(tx.coordinator.commitPanic)
	}
	if err := tx.coordinator.storage.Write(tx.staged); err != nil {
		return err
	}
	tx.committed = true
	if tx.coordinator.commitPanic != nil {
		panic(tx.coordinator.commitPanic)
	}
	return tx.coordinator.commitErr
}

func (tx *classHostTransaction) Rollback(context.Context) error {
	tx.coordinator.rollbackCalls++
	if tx.coordinator.rollbackPanic != nil {
		panic(tx.coordinator.rollbackPanic)
	}
	if tx.coordinator.rollbackErr != nil {
		return tx.coordinator.rollbackErr
	}
	if tx.hasStaged {
		if err := runtime.CloseOwnedObjectReferences(tx.staged); err != nil {
			return err
		}
		tx.staged, tx.hasStaged = runtime.Empty(), false
	}
	return nil
}

func (tx *classHostTransaction) Close() error {
	tx.coordinator.closeCalls++
	tx.owner.CloseAdmission()
	if tx.closeIndex < len(tx.coordinator.closePanics) {
		panicValue := tx.coordinator.closePanics[tx.closeIndex]
		tx.closeIndex++
		if panicValue != nil {
			panic(panicValue)
		}
	}
	if tx.closeIndex < len(tx.coordinator.closeErrors) {
		err := tx.coordinator.closeErrors[tx.closeIndex]
		tx.closeIndex++
		if err != nil {
			return err
		}
	}
	if tx.hasStaged {
		if err := runtime.CloseOwnedObjectReferences(tx.staged); err != nil {
			return err
		}
		tx.staged, tx.hasStaged = runtime.Empty(), false
	}
	if closed, outstanding := tx.owner.Status(); !closed || outstanding != 0 {
		return fmt.Errorf("transaction owner after Close = closed:%t outstanding:%d", closed, outstanding)
	}
	return nil
}

type classHostTransactionalReference struct {
	storage     *classHostArgumentReference
	coordinator *classHostTransactionCoordinator
	location    runtime.HostArgumentTransactionLocation
}

func (r *classHostTransactionalReference) Read() (runtime.Variant, error) {
	return r.storage.Read()
}

func (r *classHostTransactionalReference) Write(value runtime.Variant) error {
	return r.storage.Write(value)
}

func (r *classHostTransactionalReference) ArgumentReferenceIdentity() string {
	return r.location.Identity
}

func (r *classHostTransactionalReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: r.coordinator.Identity(),
		DomainIdentity: "workbook-transaction-domain",
		Location: r.location,
	}, nil
}

func TestInvokePublicProcedureWithHostTransactionCommitsClassOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"TxClassBefore", "TxClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransaction",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New TxClassAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register transaction module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New TxClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:B2")
	if err != nil {
		t.Fatalf("initialize transactional Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:B2", Handle: "opaque:B2"},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransaction",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke transactional Class replacement: %v", err)
	}
	object, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read committed transactional Host value: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.className() != "TxClassAfter" {
		t.Fatalf("committed transactional object = %T (%v), want TxClassAfter", object, ok)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if closed, outstanding := storage.owner.Status(); closed || outstanding != 1 {
		t.Fatalf("persistent Host owner after transaction = closed:%t outstanding:%d, want false/1", closed, outstanding)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while transactionally committed Host storage retained a Class")
	}
	if instance.disposed {
		t.Fatal("transactionally committed Class was disposed after transaction Close")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release transactionally committed Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after transaction storage release: %v", err)
	}
	if !instance.disposed {
		t.Fatal("transactionally committed Class was not disposed after Host storage release")
	}
}


func TestInvokePublicProcedureWithHostTransactionRollsBackClassReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"RollbackClassBefore", "RollbackClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransactionRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New RollbackClassAfter\nNoSuchProcedure"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register rollback module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New RollbackClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:C3")
	if err != nil {
		t.Fatalf("initialize rollback Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:C3", Handle: "opaque:C3"},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransactionRollback",
		"ReplaceThenFail",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation unexpectedly succeeded after unknown procedure call")
	}
	object, readErr := storage.value.Object()
	if readErr != nil {
		t.Fatalf("read Host value after rollback: %v", readErr)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.className() != "RollbackClassBefore" {
		t.Fatalf("Host value after rollback = %T (%v), want original RollbackClassBefore", object, ok)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if closed, outstanding := storage.owner.Status(); closed || outstanding != 1 {
		t.Fatalf("persistent Host owner after rollback = closed:%t outstanding:%d, want false/1", closed, outstanding)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while original Host storage still retained its Class")
	}
	if instance.disposed {
		t.Fatal("original Host Class was disposed during rollback")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release original Host Class after rollback: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after rollback storage release: %v", err)
	}
	if !instance.disposed {
		t.Fatal("original Host Class was not disposed after storage release")
	}
}


// A failed Stage may have partially retained an object before returning an
// error. If Rollback and the first Close both fail, the transaction cleanup
// callback must keep that lease alive until EvaluationContext.Close retries it.
func TestHostTransactionRetainsRealClassUntilFailedCleanupRetry(t *testing.T) {
	stageFailure := errors.New("adapter Stage failed after retaining candidate")
	rollbackFailure := errors.New("adapter Rollback could not discard staged Class")
	closeFailure := errors.New("adapter Close could not release transaction")
	closeFailureAgain := errors.New("adapter Close still cannot release transaction")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"RetryClassBefore", "RetryClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransactionCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New RetryClassAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register cleanup retry module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New RetryClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:D4")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:     storage,
		stageErr:    stageFailure,
		rollbackErr: rollbackFailure,
		closeErrors: []error{closeFailure, closeFailureAgain, nil},
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:D4", Handle: "opaque:D4"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransactionCleanupRetry",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	for _, cause := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(invokeErr, cause) {
			t.Fatalf("invocation error %v does not preserve cause %v", invokeErr, cause)
		}
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil {
		t.Fatal("transaction did not capture the staged real Class instance")
	}
	if stagedInstance.className() != "RetryClassAfter" {
		t.Fatalf("staged Class = %q, want RetryClassAfter", stagedInstance.className())
	}
	// CloseAdmission has been called, but the staged object lease remains
	// outstanding until the retained cleanup callback succeeds.
	if stagedInstance.disposed {
		t.Fatal("staged Class disposed before the retained cleanup retry")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}

	if err := storage.Close(); err != nil {
		t.Fatalf("release original Host storage: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Host Class was not released after persistent storage closed")
	}
	if err := ctx.Close(); !errors.Is(err, closeFailureAgain) {
		t.Fatalf("first Context.Close retry error = %v, want second Close failure", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("transaction Close calls after first Context retry = %d, want 2", coordinator.closeCalls)
	}
	if stagedInstance.disposed {
		t.Fatal("staged Class was disposed while second Close retry was still pending")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close retry: %v", err)
	}
	if coordinator.closeCalls != 3 {
		t.Fatalf("transaction Close calls after second Context retry = %d, want 3", coordinator.closeCalls)
	}
	if !stagedInstance.disposed {
		t.Fatal("staged Class was not disposed after successful second Close retry")
	}
	if !ctx.closed {
		t.Fatal("EvaluationContext did not finish closing after transaction cleanup retry")
	}
}


// A definitive Commit failure must not publish the replacement and must not
// be confused with a successful commit. The transaction Close still owns and
// releases its staged Class snapshot.
func TestHostTransactionDefinitiveCommitFailureReleasesStagedClass(t *testing.T) {
	commitFailure := errors.New("adapter rejected Class publication")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CommitFailBefore", "CommitFailAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransactionCommitFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New CommitFailAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Commit-failure module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CommitFailBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:E5")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:   storage,
		commitErr: commitFailure,
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:E5", Handle: "opaque:E5"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransactionCommitFailure",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, commitFailure) {
		t.Fatalf("invocation error = %v, want definitive Commit failure", invokeErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after failed Commit: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "CommitFailBefore" {
		t.Fatalf("Host Class after failed Commit = %T, want original CommitFailBefore", hostObject)
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil || stagedInstance.className() != "CommitFailAfter" {
		t.Fatalf("staged Class after failed Commit = %v, want CommitFailAfter", stagedInstance)
	}
	if !stagedInstance.disposed {
		t.Fatal("staged Class was not released by successful transaction Close after definitive Commit failure")
	}
	if initialInstance.disposed {
		t.Fatal("original Host Class was disposed despite persistent storage retaining it")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release original Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after definitive Commit failure: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Host Class was not disposed after storage release")
	}
}


// An unknown Commit outcome may mean the Host published the new value before
// the transport failed. The interpreter must not Rollback or pretend the old
// value is authoritative; the Host's persistent owner must retain the new
// Class after transaction Close releases its staging lease.
func TestHostTransactionUnknownCommitOutcomeRetainsPublishedClass(t *testing.T) {
	transportFailure := errors.New("transport disconnected after Host publication")
	unknownCommit := errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, transportFailure)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"UnknownCommitBefore", "UnknownCommitAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassUnknownCommit",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New UnknownCommitAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register unknown-Commit module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New UnknownCommitBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:F6")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage: storage,
		commitErr: unknownCommit,
		commitPublishesBeforeError: true,
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:F6", Handle: "opaque:F6"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassUnknownCommit",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, runtime.ErrHostArgumentCommitOutcomeUnknown) || !errors.Is(invokeErr, transportFailure) {
		t.Fatalf("invocation error = %v, want unknown outcome and transport cause", invokeErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	object, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after unknown Commit: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.className() != "UnknownCommitAfter" {
		t.Fatalf("Host Class after unknown Commit = %T, want published UnknownCommitAfter", object)
	}
	if instance.disposed {
		t.Fatal("published Class was disposed when transaction staging owner closed")
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while Host storage still owned the published Class")
	}
	if instance.disposed {
		t.Fatal("published Class was disposed while persistent Host storage retained it")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after resolving unknown Commit ownership: %v", err)
	}
	if !instance.disposed {
		t.Fatal("published Class was not disposed after persistent Host storage released it")
	}
}


// Begin can fail after partially acquiring resources. A returned transaction
// handle must be closed even though VBA execution never starts; if that Close
// fails, the exact handle must survive in the Context cleanup registry.
func TestHostTransactionPartialBeginRetainsRealClassUntilCloseRetry(t *testing.T) {
	beginFailure := errors.New("adapter Begin failed after acquiring Class lease")
	closeFailure := errors.New("partial transaction Close failed")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "PartialBeginClass", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	module := &ast.Module{
		Name: "HostClassPartialBegin",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Noop",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("item = item"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register partial-Begin module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New PartialBeginClass"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	object, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", object)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:G7")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage: storage,
		beginErr: beginFailure,
		beginRetainsStorage: true,
		closeErrors: []error{closeFailure, nil},
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:G7", Handle: "opaque:G7"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassPartialBegin",
		"Noop",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, beginFailure) || !errors.Is(invokeErr, closeFailure) {
		t.Fatalf("invocation error = %v, want partial Begin and Close failures", invokeErr)
	}
	if coordinator.stagedClass != initialInstance {
		t.Fatal("partial Begin did not retain the real Host Class instance")
	}
	if initialInstance.disposed {
		t.Fatal("Class was disposed while partial Begin cleanup remained pending")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("partial Begin lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host storage: %v", err)
	}
	if initialInstance.disposed {
		t.Fatal("Class was disposed before partial transaction cleanup retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retrying partial transaction cleanup: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("partial transaction Close calls after retry = %d, want 2", coordinator.closeCalls)
	}
	if !initialInstance.disposed {
		t.Fatal("Class was not disposed after partial transaction cleanup retry")
	}
}


// A panic after Stage has retained a real Class must be converted into an
// invocation error. The normal rollback path must still release the staged
// owner, while persistent Host storage remains untouched.
func TestHostTransactionStagePanicReleasesRetainedRealClass(t *testing.T) {
	stagePanic := errors.New("adapter Stage panicked after acquiring Class lease")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"StagePanicBefore", "StagePanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassStagePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New StagePanicAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Stage-panic module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New StagePanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:H8")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:    storage,
		stagePanic: stagePanic,
	}
	reference := &classHostTransactionalReference{
		storage:     storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:H8", Handle: "opaque:H8"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassStagePanic",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, stagePanic) {
		t.Fatalf("invocation error = %v, want Stage panic cause", invokeErr)
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil || stagedInstance.className() != "StagePanicAfter" {
		t.Fatalf("staged Class = %v, want StagePanicAfter", stagedInstance)
	}
	if !stagedInstance.disposed {
		t.Fatal("staged Class remained alive after successful Rollback and Close")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read persistent Host value: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "StagePanicBefore" {
		t.Fatalf("Host Class after Stage panic = %T, want original StagePanicBefore", hostObject)
	}
	if initialInstance.disposed {
		t.Fatal("original Host Class was disposed while persistent storage retained it")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after Stage panic: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Host Class was not disposed after storage release")
	}
}


// Rollback and Close panics after a staged real Class has been retained must
// become structured cleanup errors. The retry callback owns the same
// transaction handle and eventually releases the staged Class.
func TestHostTransactionRollbackAndClosePanicsRetainRealClassForRetry(t *testing.T) {
	rollbackPanic := errors.New("adapter Rollback panicked before releasing staged Class")
	closePanic := errors.New("adapter Close panicked before releasing staged Class")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CleanupPanicBefore", "CleanupPanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassCleanupPanics",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New CleanupPanicAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register cleanup-panic module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CleanupPanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:I9")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	// The VBA body must succeed so the interpreter reaches Stage and the real
	// replacement Class is retained; the stage failure then forces Rollback.
	coordinator := &classHostTransactionCoordinator{
		storage:       storage,
		stageErr:      errors.New("adapter Stage rejected the replacement Class"),
		rollbackPanic: rollbackPanic,
		closePanics:   []any{closePanic, nil},
	}
	reference := &classHostTransactionalReference{
		storage:     storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:I9", Handle: "opaque:I9"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassCleanupPanics",
		"ReplaceThenFail",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	for _, cause := range []error{rollbackPanic, closePanic} {
		if !errors.Is(invokeErr, cause) {
			t.Fatalf("invocation error %v does not preserve panic cause %v", invokeErr, cause)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(invokeErr, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", invokeErr)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!outcome.CloseAttempted || outcome.CloseSucceeded {
		t.Fatalf("transaction outcome = %+v, want rollback/close failures", outcome)
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil || stagedInstance.className() != "CleanupPanicAfter" {
		t.Fatalf("staged Class = %v, want CleanupPanicAfter", stagedInstance)
	}
	if stagedInstance.disposed {
		t.Fatal("staged Class was disposed while transaction Close retry remained pending")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read persistent Host value: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "CleanupPanicBefore" {
		t.Fatalf("Host Class after cleanup panics = %T, want original CleanupPanicBefore", hostObject)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retrying panicked transaction Close: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("transaction Close calls after retry = %d, want 2", coordinator.closeCalls)
	}
	if !stagedInstance.disposed || !initialInstance.disposed {
		t.Fatal("Class instances were not disposed after persistent and transaction owners released them")
	}
}


// A Commit panic after the Host has published the replacement is an unknown
// outcome, not a definite failure. The interpreter must avoid Rollback, close
// only the transaction staging owner, and preserve the Host's committed Class.
func TestHostTransactionCommitPanicAfterPublicationRetainsRealClass(t *testing.T) {
	commitPanic := errors.New("adapter Commit panicked after Host publication")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CommitPanicBefore", "CommitPanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassCommitPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New CommitPanicAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Commit-panic module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CommitPanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:J10")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:       storage,
		commitPanic:   commitPanic,
		commitPublishesBeforeError: true,
	}
	reference := &classHostTransactionalReference{
		storage:     storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:J10", Handle: "opaque:J10"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassCommitPanic",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, commitPanic) || !errors.Is(invokeErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invocation error = %v, want unknown Commit outcome and panic cause", invokeErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(invokeErr, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", invokeErr)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown ||
		outcome.RollbackAttempted || !outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("transaction outcome = %+v, want unknown Commit and successful Close without Rollback", outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after Commit panic: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "CommitPanicAfter" {
		t.Fatalf("Host Class after Commit panic = %T, want published CommitPanicAfter", hostObject)
	}
	if hostInstance.disposed {
		t.Fatal("published Class was disposed after transaction staging owner closed")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after Commit panic: %v", err)
	}
	if !hostInstance.disposed || !initialInstance.disposed {
		t.Fatal("Class instances were not disposed after Host storage and Context released ownership")
	}
}


// The retained cleanup callback is itself idempotent: after one retry closes
// the transaction successfully, repeated callback invocations must not call
// adapter Close again or release the staged Class twice.
func TestHostTransactionCloseRetryCallbackIsIdempotent(t *testing.T) {
	closeFailure := errors.New("first adapter Close attempt failed")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "IdempotentCloseClass", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New IdempotentCloseClass"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("Class object type = %T, want *classInstance", object)
	}
	tx := &classHostTransaction{
		coordinator: &classHostTransactionCoordinator{
			closeErrors: []error{closeFailure},
		},
		owner:     runtime.NewObjectReferenceOwnerToken(),
		staged:    runtime.Empty(),
		hasStaged: false,
	}
	tx.staged, err = runtime.CloneOwnedObjectReferencesFor(value, tx.owner)
	if err != nil {
		t.Fatalf("clone Class into transaction owner: %v", err)
	}
	tx.hasStaged = true
	if err := tx.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("first Close error = %v, want injected failure", err)
	}
	if instance.disposed {
		t.Fatal("Class was disposed while first Close failure retained the staged lease")
	}
	scope := &hostArgumentTransactionScope{transaction: tx, closeErr: closeFailure}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed Close did not produce a retained cleanup callback")
	}
	if err := retry(); err != nil {
		t.Fatalf("first cleanup callback invocation: %v", err)
	}
	if !instance.disposed {
		t.Fatal("Class was not disposed after successful retry")
	}
	if err := retry(); err != nil {
		t.Fatalf("second cleanup callback invocation: %v", err)
	}
	if tx.coordinator.closeCalls != 2 {
		t.Fatalf("adapter Close calls = %d, want exactly 2 (initial failure + one successful retry)", tx.coordinator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


// A Commit panic is conservatively outcome-unknown even when this test adapter
// happens to panic before its publication point. The interpreter cannot infer
// that fact from a panic crossing the adapter boundary and must not Rollback.
func TestHostTransactionCommitPanicBeforePublicationIsStillUnknown(t *testing.T) {
	commitPanic := errors.New("adapter Commit panicked before publication")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CommitPanicBefore", "CommitPanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CommitPanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	replacement, err := ctx.Evaluate(parseExpressionForContext("New CommitPanicAfter"))
	if err != nil {
		t.Fatalf("construct replacement Class: %v", err)
	}
	replacementObject, err := replacement.Object()
	if err != nil {
		t.Fatalf("read replacement Class: %v", err)
	}
	replacementInstance, ok := replacementObject.(*classInstance)
	if !ok {
		t.Fatalf("replacement object type = %T, want *classInstance", replacementObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:J11")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage: storage,
		commitPanic: commitPanic,
		commitPanicBeforePublication: true,
	}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	tx.staged, err = runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(replacementInstance), tx.owner)
	if err != nil {
		t.Fatalf("retain replacement in transaction: %v", err)
	}
	tx.hasStaged = true
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}
	if err := scope.commit(); !errors.Is(err, commitPanic) || !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown outcome and panic cause", err)
	}
	finishErr := scope.finish(nil)
	if !errors.Is(finishErr, commitPanic) || !errors.Is(finishErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("finish error = %v, want preserved Commit panic", finishErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(finishErr, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", finishErr)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown ||
		outcome.RollbackAttempted || !outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("transaction outcome = %+v, want unknown Commit and successful Close without Rollback", outcome)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/1", coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after pre-publication panic: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance != initialInstance {
		t.Fatalf("Host Class after pre-publication panic = %T (%v), want original Class", hostObject, hostInstance)
	}
	if initialInstance.disposed {
		t.Fatal("original Host Class was disposed after unknown Commit outcome")
	}
	if !replacementInstance.disposed {
		t.Fatal("unpublished replacement Class was not released by successful transaction Close")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Class was not disposed after Host storage release")
	}
}


// Nested UDT and Array values must retain every Class leaf through Host
// staging, and Rollback must release the complete object graph.
func TestHostTransactionRollbackReleasesNestedArrayUDTClassOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"NestedRollbackA", "NestedRollbackB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	instances := make([]*classInstance, 0, 2)
	for _, name := range []string{"NestedRollbackA", "NestedRollbackB"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		instances = append(instances, instance)
	}
	record := runtime.UserDefinedValueWithIdentity("NestedRecord", "module:NestedRecord", map[string]runtime.Variant{
		"First": runtime.ObjectValue(instances[0]),
		"Items": runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.ObjectValue(instances[1])}),
		}),
	})
	payload := runtime.Array([]runtime.Variant{record})
	storage, err := newClassHostArgumentReference(runtime.Empty(), "workbook:sheet1:J12")
	if err != nil {
		t.Fatalf("initialize empty Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1:J12", Handle: "opaque:J12"}
	if err := tx.Stage(context.Background(), location, payload); err != nil {
		t.Fatalf("Stage nested UDT/Array payload: %v", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed while transaction owns the staged object graph", i)
		}
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("Rollback nested object graph: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after nested Rollback: %v", err)
	}
	for i, instance := range instances {
		if !instance.disposed {
			t.Fatalf("nested Class %d remained alive after Rollback and Close", i)
		}
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("close empty Host storage: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Commit transfers ownership of every nested Class leaf from the transaction
// owner to persistent Host storage; closing the transaction must not dispose
// any leaf still reachable from the committed Host value.
func TestHostTransactionCommitRetainsNestedArrayUDTClassOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"NestedCommitA", "NestedCommitB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	instances := make([]*classInstance, 0, 2)
	for _, name := range []string{"NestedCommitA", "NestedCommitB"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		instances = append(instances, instance)
	}
	record := runtime.UserDefinedValueWithIdentity("NestedCommitRecord", "module:NestedCommitRecord", map[string]runtime.Variant{
		"First": runtime.ObjectValue(instances[0]),
		"Items": runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.ObjectValue(instances[1])}),
		}),
	})
	payload := runtime.Array([]runtime.Variant{record})
	storage, err := newClassHostArgumentReference(runtime.Empty(), "workbook:sheet1:J13")
	if err != nil {
		t.Fatalf("initialize empty Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1:J13", Handle: "opaque:J13"}
	if err := tx.Stage(context.Background(), location, payload); err != nil {
		t.Fatalf("Stage nested UDT/Array payload: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("Commit nested object graph: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after nested Commit: %v", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed although committed Host storage owns it", i)
		}
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release committed Host object graph: %v", err)
	}
	for i, instance := range instances {
		if !instance.disposed {
			t.Fatalf("nested Class %d remained alive after Host storage released the object graph", i)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


// A failed transaction Close must retain its nested Class graph until the
// adapter's Close retry succeeds, without disturbing the Host's committed
// ownership lease.
func TestHostTransactionNestedArrayUDTCommitSurvivesCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"NestedRetryA", "NestedRetryB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	instances := make([]*classInstance, 0, 2)
	for _, name := range []string{"NestedRetryA", "NestedRetryB"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		instances = append(instances, instance)
	}
	record := runtime.UserDefinedValueWithIdentity("NestedRetryRecord", "module:NestedRetryRecord", map[string]runtime.Variant{
		"First": runtime.ObjectValue(instances[0]),
		"Items": runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.ObjectValue(instances[1])}),
		}),
	})
	payload := runtime.Array([]runtime.Variant{record})
	storage, err := newClassHostArgumentReference(runtime.Empty(), "workbook:sheet1:J14")
	if err != nil {
		t.Fatalf("initialize empty Host storage: %v", err)
	}
	closeFailure := errors.New("injected nested graph transaction Close failure")
	coordinator := &classHostTransactionCoordinator{storage: storage, closeErrors: []error{closeFailure}}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1:J14", Handle: "opaque:J14"}
	if err := tx.Stage(context.Background(), location, payload); err != nil {
		t.Fatalf("Stage nested UDT/Array payload: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("Commit nested object graph: %v", err)
	}
	if err := tx.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("first transaction Close = %v, want injected failure", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed after failed transaction Close", i)
		}
	}
	scope := &hostArgumentTransactionScope{transaction: tx, closeErr: closeFailure}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed nested graph Close did not retain a cleanup callback")
	}
	if err := retry(); err != nil {
		t.Fatalf("retry transaction Close: %v", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed after transaction cleanup retry while Host still owns it", i)
		}
	}
	if err := retry(); err != nil {
		t.Fatalf("repeat successful cleanup callback: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("transaction Close calls = %d, want 2", coordinator.closeCalls)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release committed Host object graph: %v", err)
	}
	for i, instance := range instances {
		if !instance.disposed {
			t.Fatalf("nested Class %d remained alive after Host storage release", i)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/host_procedure_error_test.go
func TestHostArgumentWriteErrorExposesPrimaryAndRollbackCauses(t *testing.T) {
	writeCause := errors.New("host write failed")
	rollbackCause := errors.New("host rollback failed")
	writeErr := &HostArgumentWriteError{
		InputIndex: 2,
		Cause: writeCause,
		RollbackErrors: []HostArgumentRollbackError{
			{InputIndex: 2, Err: rollbackCause},
		},
	}

	if !errors.Is(writeErr, writeCause) {
		t.Fatal("errors.Is did not find the primary Host write failure")
	}
	if !errors.Is(writeErr, rollbackCause) {
		t.Fatal("errors.Is did not traverse rollback failures")
	}
	var rollbackErr *HostArgumentRollbackError
	if !errors.As(writeErr, &rollbackErr) {
		t.Fatal("errors.As did not expose a typed rollback failure")
	}
	if rollbackErr.InputIndex != 2 || !errors.Is(rollbackErr, rollbackCause) {
		t.Fatalf("rollback error = %#v; want argument 2 wrapping rollback cause", rollbackErr)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = false with a failed rollback")
	}
}

func TestHostArgumentWriteErrorReportsConsistentStorageWhenRollbackSucceeds(t *testing.T) {
	writeCause := errors.New("host write failed")
	writeErr := &HostArgumentWriteError{
		InputIndex: 1,
		Cause: writeCause,
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = true without rollback failures")
	}
	if !errors.Is(writeErr, writeCause) {
		t.Fatal("errors.Is did not preserve the primary write failure")
	}
}

func TestHostArgumentWriteErrorNilReceiverIsSafe(t *testing.T) {
	var writeErr *HostArgumentWriteError
	if got := writeErr.Error(); got != "<nil>" {
		t.Fatalf("nil Error() = %q, want <nil>", got)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("nil StorageMayBeInconsistent() = true")
	}
	if got := writeErr.Unwrap(); got != nil {
		t.Fatalf("nil Unwrap() = %#v, want nil", got)
	}
}

func TestHostProcedureUsesSharedDeclarationValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostSignatureValidation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Passing: ast.ByVal},
				{Name: "second", Passing: ast.ByVal},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier("HostSignatureValidation")]
	decl := state.procedures[normalizeIdentifier("Accept")]
	// Simulate a malformed/stale declaration entering the Host boundary after
	// registration. The source and Host invocation paths must reject it alike.
	decl.Parameters[1].Name = decl.Parameters[0].Name
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostSignatureValidation", "Accept", nil,
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Host invocation error = %v, want ErrUnsupportedArgument", err)
	}
}


func TestMapExecutionErrorKeepsTransactionPrimaryVBAErrorAheadOfCleanupHostError(t *testing.T) {
	primaryCause := errors.New("VBA procedure evaluation failed")
	cleanupCause := errors.New("Office Close failed")
	primary := &runtime.RuntimeError{
		Number: 728,
		Description: "primary VBA failure",
		Cause: primaryCause,
	}
	cleanup := runtime.NewHostError(91, "cleanup Host failure", "Office.Workbook.Close", "", 0, cleanupCause)
	transactionErr := &HostArgumentTransactionError{
		Outcome: HostArgumentTransactionOutcome{
			PrimaryError: primary,
			RollbackError: cleanup,
		},
	}

	mapped := MapExecutionError(transactionErr)
	if mapped == nil || mapped.Number != 728 || mapped.Description != "primary VBA failure" {
		t.Fatalf("mapped transaction error = %#v; want primary VBA metadata", mapped)
	}
	for _, cause := range []error{primaryCause, cleanupCause, primary, cleanup} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped transaction error lost cause %v", cause)
		}
	}
	var cleanupHost *runtime.HostError
	if !errors.As(mapped, &cleanupHost) || cleanupHost == nil ||
		cleanupHost.Source != "Office.Workbook.Close" {
		t.Fatalf("cleanup HostError should remain discoverable: %#v", cleanupHost)
	}
}

// Source: internal/interpreter/host_procedure_invocation_concurrency_test.go
type blockingHostProcedureReference struct {
	entered chan struct{}
	release chan struct{}
	once sync.Once
}

func (r *blockingHostProcedureReference) Read() (runtime.Variant, error) {
	r.once.Do(func() { close(r.entered) })
	<-r.release
	return runtime.Long(4), nil
}

func (*blockingHostProcedureReference) Write(runtime.Variant) error { return nil }
func (*blockingHostProcedureReference) ArgumentReferenceIdentity() string {
	return "blocking-host-procedure-reference"
}

func TestHostProcedureInvocationAdmissionIsConcurrencySafe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostInvocationAdmission",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	reference := &blockingHostProcedureReference{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	firstDone := make(chan error, 1)
	go func() {
		_, _, err := ctx.InvokePublicProcedureWithHostArguments(
			"HostInvocationAdmission", "Increment",
			[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
		)
		firstDone <- err
	}()
	<-reference.entered

	_, _, secondErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostInvocationAdmission", "Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(secondErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("concurrent invocation error = %v, want ErrHostArgumentInvocationReentrant", secondErr)
	}

	close(reference.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first invocation failed after release: %v", err)
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("invocation admission flag remained set after invocation completed")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after invocation: %v", err)
	}
}


type panicOnceHostProcedureReference struct {
	panicked bool
}

func (r *panicOnceHostProcedureReference) Read() (runtime.Variant, error) {
	if !r.panicked {
		r.panicked = true
		panic("Host ByRef read panic")
	}
	return runtime.Long(9), nil
}

func (*panicOnceHostProcedureReference) Write(runtime.Variant) error { return nil }
func (*panicOnceHostProcedureReference) ArgumentReferenceIdentity() string {
	return "panic-once-host-procedure-reference"
}

func TestHostProcedureInvocationAdmissionIsReleasedAfterHostPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostInvocationPanicAdmission",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	reference := &panicOnceHostProcedureReference{}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("first invocation did not propagate the Host callback panic")
			}
		}()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments(
			"HostInvocationPanicAdmission", "Increment",
			[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
		)
	}()
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation admission remained held after panic unwinding")
	}

	if _, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostInvocationPanicAdmission", "Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	); err != nil {
		t.Fatalf("second invocation after recovered Host panic: %v", err)
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation admission remained held after successful retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after panic and retry: %v", err)
	}
}

// Source: internal/interpreter/host_procedure_repeated_redim_test.go
func TestHostProcedureRepeatedReDimPreserveCommitsFinalArrayMetadataOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRepeatedReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeTwice", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: ReDim Preserve values(-1 To 5): values(5) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "repeated-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayRepeatedReDim", "ResizeTwice", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke procedure with repeated ReDim Preserve: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot and one final commit", storage.reads, storage.writes)
	}

	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 5}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host arguments = %#v, want one array value", updated)
	}
	updatedBounds, updatedBoundsErr := updated[0].Value.ArrayBounds()
	if updatedBoundsErr != nil || !reflect.DeepEqual(updatedBounds, wantBounds) {
		t.Fatalf("updated argument bounds = %#v, %v; want %#v", updatedBounds, updatedBoundsErr, wantBounds)
	}

	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44, 5: 66} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestHostProcedureRepeatedReDimPreserveRollsBackAfterLaterArgumentWriteFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRepeatedReDimRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeTwiceThenTouch", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: ReDim Preserve values(-1 To 5): values(5) = 66: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for index, number := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		if err := value.SetArrayAt([]int64{index}, runtime.Long(int32(number))); err != nil {
			t.Fatalf("initialize element %d: %v", index, err)
		}
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "repeated-redim-rollback-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}
	writeFailure := errors.New("marker write failed after repeated ReDim")
	events := make([]string, 0, 1)
	marker := &transactionalHostScalarReference{
		identity: "repeated-redim-rollback-marker",
		value: runtime.Long(5),
		failAt: map[int]error{1: writeFailure},
		events: &events,
		name: "marker",
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayRepeatedReDimRollback", "ResizeTwiceThenTouch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil {
		t.Fatal("expected later marker write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v; want marker failure at argument 2", writeErr)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("rollback state = %#v; successful compensation must leave storage consistent", writeErr)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("Host array reads/writes = %d/%d, want one snapshot and commit plus rollback", storage.reads, storage.writes)
	}
	if marker.writes != 2 {
		t.Fatalf("marker writes = %d, want the failed write plus one compensating write", marker.writes)
	}
	assertHostArrayRestored(t, storage)
	if !reflect.DeepEqual(storage.metadata, initialMetadata) {
		t.Fatalf("restored Host metadata = %#v, want %#v", storage.metadata, initialMetadata)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker value = %d, want original 5", got)
	}
}


func TestHostProcedureMultiDimensionalReDimPreserveChangesOnlyLastDimension(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayMultiDimensionalReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("GrowLastDimension", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}}},
			}, nil, "ReDim Preserve values(0 To 1, 1 To 4): values(1, 4) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 1, Upper: 2}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{0, 1}, 11},
		{[]int64{0, 2}, 12},
		{[]int64{1, 1}, 21},
		{[]int64{1, 2}, 22},
	} {
		if err := value.SetArrayAt(item.index, runtime.Long(int32(item.value))); err != nil {
			t.Fatalf("initialize element %v: %v", item.index, err)
		}
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-2d-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "multidimensional-redim-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayMultiDimensionalReDim", "GrowLastDimension", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke multidimensional ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 1, Upper: 4}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{0, 1}, 11},
		{[]int64{0, 2}, 12},
		{[]int64{1, 1}, 21},
		{[]int64{1, 2}, 22},
		{[]int64{1, 4}, 66},
	} {
		got, getErr := storage.value.ArrayAt(item.index)
		if getErr != nil {
			t.Fatalf("read element %v: %v", item.index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != item.value {
			t.Fatalf("element %v = %v, %v; want %d", item.index, got, numberErr, item.value)
		}
	}
	if len(updated) != 1 {
		t.Fatalf("updated arguments = %d, want 1", len(updated))
	}
}

func TestHostProcedureMultiDimensionalReDimPreserveRejectsNonFinalDimensionChange(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayInvalidMultiDimensionalReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("GrowFirstDimension", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}}},
			}, nil, "ReDim Preserve values(0 To 2, 1 To 2)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 1, Upper: 2}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1, 2}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-2d-invalid-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "invalid-multidimensional-redim-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayInvalidMultiDimensionalReDim", "GrowFirstDimension", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err == nil {
		t.Fatal("expected ReDim Preserve to reject changing a non-final dimension")
	}
	if storage.reads != 1 || storage.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot and no write", storage.reads, storage.writes)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, initialBounds) {
		t.Fatalf("Host bounds after rejected ReDim = %#v, %v; want %#v", gotBounds, boundsErr, initialBounds)
	}
	if !reflect.DeepEqual(storage.metadata, initialMetadata) {
		t.Fatalf("Host metadata changed after rejected ReDim: got %#v, want %#v", storage.metadata, initialMetadata)
	}
	got, getErr := storage.value.ArrayAt([]int64{1, 2})
	if getErr != nil {
		t.Fatalf("read original element: %v", getErr)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 22 {
		t.Fatalf("original element = %v, %v; want 22", got, numberErr)
	}
}


func TestHostProcedureThreeDimensionalReDimPreserveKeepsNonZeroLowerBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayThreeDimensionalReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("GrowLastDimension", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}, {}}},
			}, nil, "ReDim Preserve values(-1 To 0, 2 To 3, -2 To 1): values(0, 3, 1) = 631"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
		{Lower: -2, Upper: 0},
	}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{-1, 2, -2}, 122},
		{[]int64{0, 3, 0}, 330},
	} {
		if err := value.SetArrayAt(item.index, runtime.Long(int32(item.value))); err != nil {
			t.Fatalf("initialize element %v: %v", item.index, err)
		}
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-3d-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "three-dimensional-redim-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayThreeDimensionalReDim", "GrowLastDimension", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke three-dimensional ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
		{Lower: -2, Upper: 1},
	}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{-1, 2, -2}, 122},
		{[]int64{0, 3, 0}, 330},
		{[]int64{0, 3, 1}, 631},
	} {
		got, getErr := storage.value.ArrayAt(item.index)
		if getErr != nil {
			t.Fatalf("read element %v: %v", item.index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != item.value {
			t.Fatalf("element %v = %v, %v; want %d", item.index, got, numberErr, item.value)
		}
	}
}


func TestHostProcedureReDimPreserveRetainsUDTElementDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayUDTPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			procedure("GrowRecords", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: udtType("Record"), Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 2): values(2).Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("UDT declaration identity is empty")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	value, err := runtime.ArrayWithBounds(initialBounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	first := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(11),
	})
	if err := value.SetArrayAt([]int64{-1}, first); err != nil {
		t.Fatalf("initialize UDT element: %v", err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: defaultValue,
		Bounds: initialBounds,
		ElementTypeIdentity: identity,
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "udt-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayUDTPreserve", "GrowRecords", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke UDT array ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 0, 1: 0, 2: 99} {
		element, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read UDT element %d: %v", index, getErr)
		}
		gotIdentity, identityErr := element.UserDefinedTypeIdentity()
		if identityErr != nil || gotIdentity != identity {
			t.Fatalf("element %d UDT identity = %q, %v; want %q", index, gotIdentity, identityErr, identity)
		}
		field, fieldErr := element.Field("Value")
		if fieldErr != nil {
			t.Fatalf("read UDT field at %d: %v", index, fieldErr)
		}
		got, numberErr := field.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("element %d Value = %d, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestHostProcedureReDimPreserveRetainsEnumElementDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayEnumPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Name: "Mode",
				Access: ast.PublicAccess,
				Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "current", Type: &ast.TypeReference{Name: "Mode"}},
			}},
			procedure("GrowModes", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 2): values(2) = 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	cell, err := ctx.modules["hostarrayenumpreserve"].variables.findVariable("current")
	if err != nil {
		t.Fatal(err)
	}
	enumDefault, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	enumName, identity, ok := enumDefault.EnumType()
	if !ok || !strings.EqualFold(enumName, "Mode") || identity == "" {
		t.Fatalf("Enum declaration metadata = %q, %q, %v", enumName, identity, ok)
	}
	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	value, err := runtime.ArrayWithBounds(initialBounds, enumDefault)
	if err != nil {
		t.Fatal(err)
	}
	first, err := runtime.Long(1).WithEnumType(enumName, identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, first); err != nil {
		t.Fatalf("initialize Enum element: %v", err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: enumDefault,
		Bounds: initialBounds,
		ElementTypeIdentity: identity,
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "enum-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayEnumPreserve", "GrowModes", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke Enum array ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for index, want := range map[int64]int64{-1: 1, 0: 0, 1: 0, 2: 2} {
		element, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Enum element %d: %v", index, getErr)
		}
		gotName, gotIdentity, tagged := element.EnumType()
		if !tagged || !strings.EqualFold(gotName, enumName) || gotIdentity != identity {
			t.Fatalf("element %d Enum identity = %q/%q/%v; want %q", index, gotName, gotIdentity, tagged, identity)
		}
		got, numberErr := element.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("element %d = %d, %v; want %d", index, got, numberErr, want)
		}
	}
}

// Source: internal/interpreter/host_procedure_transaction_alias_test.go
type duplicateStageGuardTransaction struct {
	stageCalls int
}

func (tx *duplicateStageGuardTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (tx *duplicateStageGuardTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	tx.stageCalls++
	return nil
}
func (tx *duplicateStageGuardTransaction) Commit(context.Context) error   { return nil }
func (tx *duplicateStageGuardTransaction) Rollback(context.Context) error { return nil }
func (tx *duplicateStageGuardTransaction) Close() error                   { return nil }

func TestHostArgumentTransactionScopeStagesAliasedLocationOnlyOnce(t *testing.T) {
	tx := &duplicateStageGuardTransaction{}
	location := runtime.HostArgumentTransactionLocation{Identity: "shared-cell", Handle: "opaque"}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{
			0: location,
			1: location,
		},
	}

	if err := scope.stage(0, runtime.Long(10)); err != nil {
		t.Fatalf("first Stage: %v", err)
	}
	if err := scope.stage(1, runtime.Long(20)); err == nil {
		t.Fatal("second Stage through an alias unexpectedly succeeded")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("adapter Stage calls = %d, want exactly one", tx.stageCalls)
	}
	if err := scope.stage(2, runtime.Long(30)); err == nil {
		t.Fatal("Stage for an unmapped argument unexpectedly succeeded")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("adapter Stage calls after invalid argument = %d, want one", tx.stageCalls)
	}
}


type identitySnapshotCoordinator struct {
	identityCalls int
	beginCalls int
	operationCalls int
	operationFingerprint string
}

func (c *identitySnapshotCoordinator) Identity() string {
	c.identityCalls++
	if c.identityCalls > 1 {
		panic("Coordinator.Identity called more than once")
	}
	return "identity-snapshot-coordinator"
}

func (c *identitySnapshotCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.beginCalls++
	return &duplicateStageGuardTransaction{}, nil
}

func (c *identitySnapshotCoordinator) BeginOperation(_ context.Context, _ string, operation runtime.HostArgumentTransactionOperation, _ []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.operationCalls++
	c.operationFingerprint = operation.Fingerprint
	if operation.Fingerprint == "" {
		return nil, errors.New("operation fingerprint is empty")
	}
	return &duplicateStageGuardTransaction{}, nil
}

type identitySnapshotReference struct {
	coordinator *identitySnapshotCoordinator
}

func (*identitySnapshotReference) Read() (runtime.Variant, error) { return runtime.Long(1), nil }
func (*identitySnapshotReference) Write(runtime.Variant) error { return nil }
func (r *identitySnapshotReference) ArgumentReferenceIdentity() string { return "cell-A1" }
func (r *identitySnapshotReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: "identity-snapshot-coordinator",
		DomainIdentity: "workbook",
		Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque-A1"},
	}, nil
}

func TestRecoverableHostTransactionFingerprintReusesPreflightCoordinatorIdentity(t *testing.T) {
	coordinator := &identitySnapshotCoordinator{}
	reference := &identitySnapshotReference{coordinator: coordinator}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	descriptors, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if err != nil {
		t.Fatalf("snapshot transaction descriptors: %v", err)
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("Coordinator.Identity calls after preflight = %d, want 1", coordinator.identityCalls)
	}

	operation := &runtime.HostArgumentTransactionOperation{
		OperationID: "operation-identity-snapshot",
		OperationKind: "vba-procedure-call",
		ModuleName: "module",
		ProcedureName: "procedure",
	}
	scope, err := beginHostArgumentTransaction(nil, context.Background(), descriptors, operation)
	if err != nil {
		t.Fatalf("begin recoverable transaction: %v", err)
	}
	if scope == nil {
		t.Fatal("transaction scope is nil")
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("Coordinator.Identity calls after fingerprint = %d, want cached preflight value (1)", coordinator.identityCalls)
	}
	if coordinator.operationCalls != 1 || coordinator.beginCalls != 0 {
		t.Fatalf("BeginOperation/Begin calls = %d/%d, want 1/0", coordinator.operationCalls, coordinator.beginCalls)
	}
	if coordinator.operationFingerprint == "" {
		t.Fatal("operation fingerprint was not populated in the coordinator's immutable operation snapshot")
	}
	if operation.Fingerprint != "" {
		t.Fatalf("caller-owned operation was mutated with fingerprint %q; want immutable input", operation.Fingerprint)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
}


// Host transaction aliases must remain live when forwarded through multiple
// VBA procedure frames. The coordinator receives one storage location and
// publishes one final value, not an intermediate write per alias or frame.
func TestHostProcedureTransactionPreservesForwardedScalarAliasesAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostForwardedTransactionalAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("IncrementAliases left, right"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RelayAliases",
				Parameters: []*ast.Parameter{
					{Name: "source", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("ForwardAliases source, target"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(5)},
		versions: map[string]uint64{"cell-A1": 7},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostForwardedTransactionalAliases",
		"RelayAliases",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
			{Value: runtime.Empty(), Reference: reference},
		},
	)
	if err != nil {
		t.Fatalf("invoke forwarded transactional aliases: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want 12 after nested alias writes", got)
	}
	if got := coordinator.versions["cell-A1"]; got != 8 {
		t.Fatalf("Host version = %d, want exactly one publication (8)", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("transaction locations = %#v, want one canonical alias location", coordinator.lastLocations)
	}
}


// Distinct adapter wrappers may still represent the same Host storage
// location. Alias publication must be based on the stable location identity,
// not Go pointer identity of the wrapper objects.
func TestHostProcedureTransactionPreservesAliasesAcrossDistinctWrappers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctWrapperAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(5)},
		versions: map[string]uint64{"cell-A1": 7},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	firstReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: location,
	}
	secondReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: location,
	}
	if firstReference == secondReference {
		t.Fatal("test setup must use distinct wrapper objects")
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostDistinctWrapperAliases",
		"IncrementAliases",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: firstReference},
			{Value: runtime.Empty(), Reference: secondReference},
		},
	)
	if err != nil {
		t.Fatalf("invoke distinct-wrapper aliases: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want 12 after aliased writes", got)
	}
	if got := coordinator.versions["cell-A1"]; got != 8 {
		t.Fatalf("Host version = %d, want exactly one publication (8)", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("transaction locations = %#v, want one canonical aliased location", coordinator.lastLocations)
	}
}

type countingLegacyAliasReference struct {
	identity string
	value *runtime.Variant
	readCalls int
	writeCalls int
}

func (r *countingLegacyAliasReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return r.value.Clone(), nil
}

func (r *countingLegacyAliasReference) Write(value runtime.Variant) error {
	r.writeCalls++
	*r.value = value.Clone()
	return nil
}

func (r *countingLegacyAliasReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// Distinct non-transactional wrappers with one stable storage identity must
// share one staged value and publish through exactly one canonical wrapper.
func TestHostProcedureLegacyAliasesAcrossDistinctWrappersReadAndWriteOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLegacyDistinctWrapperAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	sharedValue := runtime.Long(5)
	first := &countingLegacyAliasReference{identity: "shared-cell", value: &sharedValue}
	second := &countingLegacyAliasReference{identity: "shared-cell", value: &sharedValue}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostLegacyDistinctWrapperAliases", "IncrementAliases",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: first},
			{Value: runtime.Empty(), Reference: second},
		},
	)
	if err != nil {
		t.Fatalf("invoke legacy aliases: %v", err)
	}
	if got, _ := first.value.Int64(); got != 12 {
		t.Fatalf("canonical Host value = %d, want 12", got)
	}
	if got, _ := second.value.Int64(); got != 12 {
		t.Fatalf("aliased wrapper observes value = %d, want shared value 12", got)
	}
	if first.readCalls != 1 || second.readCalls != 0 {
		t.Fatalf("Read calls for canonical/alias wrappers = %d/%d, want 1/0", first.readCalls, second.readCalls)
	}
	if first.writeCalls != 1 || second.writeCalls != 0 {
		t.Fatalf("Write calls for canonical/alias wrappers = %d/%d, want 1/0", first.writeCalls, second.writeCalls)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	for i, argument := range updated {
		if got, convErr := argument.Value.Int64(); convErr != nil || got != 12 {
			t.Fatalf("updated argument %d = %v, %v; want shared value 12", i+1, got, convErr)
		}
	}
}

func TestPublishStagedAliasGroupSkipsWriterAlreadyLockedByAssignValue(t *testing.T) {
	writer := &variable{name: "writer", value: runtime.Long(1)}
	sibling := &variable{name: "sibling", value: runtime.Long(1)}
	writer.revisionCounter().Add(1) // assignValue advances the writer before callback publication.
	siblingRevision := sibling.revisionCounter().Load()

	// writeValue is invoked while assignValue owns this lock. Re-entering
	// publishStagedAliasSnapshot for the writer must not TryLock it again.
	writer.accessMu.Lock()
	err := publishStagedAliasGroup([]*variable{writer, sibling}, writer, runtime.Long(9))
	writer.accessMu.Unlock()
	if err != nil {
		t.Fatalf("publish staged alias group while writer lock is held: %v", err)
	}

	if got, convErr := sibling.value.Int64(); convErr != nil || got != 9 {
		t.Fatalf("sibling staged snapshot = %v (%v), want 9", sibling.value, convErr)
	}
	if got := sibling.revisionCounter().Load(); got != siblingRevision+1 {
		t.Fatalf("sibling revision = %d, want %d", got, siblingRevision+1)
	}
	if got := writer.revisionCounter().Load(); got != 1 {
		t.Fatalf("writer revision = %d, want 1 (already advanced by assignValue)", got)
	}
}

func TestPublishStagedAliasGroupDoesNotPartiallyUpdateWhenSiblingIsBusy(t *testing.T) {
	writer := &variable{name: "writer", value: runtime.Long(1)}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	writer.revisionCounter().Add(1) // assignValue already advanced the writer.
	firstRevision := first.revisionCounter().Load()
	secondRevision := second.revisionCounter().Load()

	writer.accessMu.Lock()
	second.accessMu.Lock()
	err := publishStagedAliasGroup([]*variable{writer, first, second}, writer, runtime.Long(9))
	if !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("publish with a busy sibling = %v, want ErrVariableBusy", err)
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first sibling changed before group admission: %d, want 1", got)
	}
	if got := first.revisionCounter().Load(); got != firstRevision {
		t.Fatalf("first sibling revision = %d, want unchanged %d", got, firstRevision)
	}
	second.accessMu.Unlock()
	writer.accessMu.Unlock()

	if err := publishStagedAliasGroup([]*variable{writer, first, second}, writer, runtime.Long(9)); err != nil {
		t.Fatalf("retry group publication: %v", err)
	}
	for name, cell := range map[string]*variable{"first": first, "second": second} {
		if got, _ := cell.value.Int64(); got != 9 {
			t.Errorf("%s sibling value = %d, want 9", name, got)
		}
	}
	if got := first.revisionCounter().Load(); got != firstRevision+1 {
		t.Errorf("first sibling revision = %d, want %d", got, firstRevision+1)
	}
	if got := second.revisionCounter().Load(); got != secondRevision+1 {
		t.Errorf("second sibling revision = %d, want %d", got, secondRevision+1)
	}
	if got := writer.revisionCounter().Load(); got != 1 {
		t.Errorf("writer revision = %d, want 1", got)
	}
}

func TestHostProcedureStageRestoresValueWhenAliasPublicationFails(t *testing.T) {
	writer := &variable{name: "writer", value: runtime.Long(1)}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	stage := &hostProcedureStage{
		value: runtime.Long(1),
		cells: []*variable{writer, first, second},
	}

	writer.accessMu.Lock()
	second.accessMu.Lock()
	err := stage.assignAndPublish(writer, runtime.Long(9))
	if !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("assign with busy sibling = %v, want ErrVariableBusy", err)
	}
	if got, _ := stage.snapshot().Int64(); got != 1 {
		t.Fatalf("staged value after failed publication = %d, want restored value 1", got)
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first alias after failed publication = %d, want unchanged 1", got)
	}
	second.accessMu.Unlock()
	writer.accessMu.Unlock()

	writer.accessMu.Lock()
	err = stage.assignAndPublish(writer, runtime.Long(9))
	writer.accessMu.Unlock()
	if err != nil {
		t.Fatalf("retry assignment after sibling becomes available: %v", err)
	}
	if got, _ := stage.snapshot().Int64(); got != 9 {
		t.Fatalf("staged value after successful publication = %d, want 9", got)
	}
	for name, cell := range map[string]*variable{"first": first, "second": second} {
		if got, _ := cell.value.Int64(); got != 9 {
			t.Errorf("%s alias = %d, want 9", name, got)
		}
	}
}

type hostStageReferenceOwner struct {
	mu sync.Mutex
	active int
	retains int
	releases int
	failNextRelease bool
	failReleases int
}

type hostStageReferenceLease struct {
	owner *hostStageReferenceOwner
	mu sync.Mutex
	closed bool
}

func (o *hostStageReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.RetainObjectReferenceFor(nil)
}

func (o *hostStageReferenceOwner) RetainObjectReferenceFor(*runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	o.mu.Lock()
	o.active++
	o.retains++
	o.mu.Unlock()
	return &hostStageReferenceLease{owner: o}, nil
}

func (l *hostStageReferenceLease) Close() error {
	if l == nil || l.owner == nil { return nil }
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed { return nil }
	l.owner.mu.Lock()
	defer l.owner.mu.Unlock()
	if l.owner.failNextRelease || l.owner.failReleases > 0 {
		l.owner.failNextRelease = false
		if l.owner.failReleases > 0 {
			l.owner.failReleases--
		}
		return errors.New("injected Host stage Release failure")
	}
	l.owner.active--
	l.owner.releases++
	l.closed = true
	return nil
}

func TestHostProcedureStageOwnsNestedObjectReferencesUntilCleanup(t *testing.T) {
	object := &hostStageReferenceOwner{}
	first := runtime.UserDefinedValue("Holder", map[string]runtime.Variant{"Items": runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})})
	writer := &variable{name: "writer"}
	stage := &hostProcedureStage{cells: []*variable{writer}}

	if err := stage.initializeOwned(&EvaluationContext{}, first); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); closed || outstanding != 2 {
		t.Fatalf("owner after initial snapshots = (closed=%v, outstanding=%d), want (false, 2)", closed, outstanding)
	}

	secondObject := &hostStageReferenceOwner{}
	second := runtime.UserDefinedValue("Holder", map[string]runtime.Variant{"Items": runtime.Array([]runtime.Variant{runtime.ObjectValue(secondObject)})})
	if err := stage.assignAndPublish(writer, second); err != nil {
		t.Fatalf("replace staged array: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); closed || outstanding != 3 {
		t.Fatalf("owner after replacement = (closed=%v, outstanding=%d), want (false, 3)", closed, outstanding)
	}

	if err := stage.closeOwned(&EvaluationContext{}); err != nil {
		t.Fatalf("close stage-owned references: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after cleanup = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	for name, object := range map[string]*hostStageReferenceOwner{"original": object, "replacement": secondObject} {
		object.mu.Lock()
		active, releases := object.active, object.releases
		object.mu.Unlock()
		wantReleases := 2
		if name == "replacement" { wantReleases = 1 }
		if active != 0 || releases != wantReleases {
			t.Errorf("%s object leases = (active=%d, releases=%d), want (0, %d)", name, active, releases, wantReleases)
		}
	}
}

func TestHostProcedureStageRetainsFailedObjectReleaseForContextRetry(t *testing.T) {
	object := &hostStageReferenceOwner{failNextRelease: true}
	value := runtime.UserDefinedValue("Holder", map[string]runtime.Variant{"Items": runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})})
	context := &EvaluationContext{}
	stage := &hostProcedureStage{}
	if err := stage.initializeOwned(context, value); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}
	if err := stage.closeOwned(context); err == nil {
		t.Fatal("close stage ownership succeeded, want injected release failure")
	}
	if len(context.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host cleanup count = %d, want 1", len(context.pendingHostLeaseCleanup))
	}
	if _, outstanding := stage.owner.Status(); outstanding != 1 {
		t.Fatalf("owner outstanding after partial cleanup = %d, want 1", outstanding)
	}
	if err := context.pendingHostLeaseCleanup[0].cleanup(); err != nil {
		t.Fatalf("retry pending Host stage cleanup: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after retry = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
}

func TestHostProcedureStageReleasesCandidateWhenAliasPublicationFails(t *testing.T) {
	originalObject := &hostStageReferenceOwner{}
	candidateObject := &hostStageReferenceOwner{}
	original := runtime.ObjectValue(originalObject)
	writer := &variable{name: "writer"}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	stage := &hostProcedureStage{cells: []*variable{writer, first, second}}
	if err := stage.initializeOwned(&EvaluationContext{}, original); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}

	second.accessMu.Lock()
	err := stage.assignAndPublish(writer, runtime.ObjectValue(candidateObject))
	second.accessMu.Unlock()
	if !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("assign with busy sibling = %v, want ErrVariableBusy", err)
	}
	if _, outstanding := stage.owner.Status(); outstanding != 2 {
		t.Fatalf("owner outstanding after rejected candidate = %d, want 2", outstanding)
	}
	candidateObject.mu.Lock()
	candidateActive, candidateReleases := candidateObject.active, candidateObject.releases
	candidateObject.mu.Unlock()
	if candidateActive != 0 || candidateReleases != 1 {
		t.Fatalf("rejected candidate leases = (active=%d, releases=%d), want (0, 1)", candidateActive, candidateReleases)
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first alias after failed publication = %d, want 1", got)
	}
	if err := stage.closeOwned(&EvaluationContext{}); err != nil {
		t.Fatalf("close stage-owned references: %v", err)
	}
	originalObject.mu.Lock()
	originalActive, originalReleases := originalObject.active, originalObject.releases
	originalObject.mu.Unlock()
	if originalActive != 0 || originalReleases != 2 {
		t.Fatalf("original stage leases = (active=%d, releases=%d), want (0, 2)", originalActive, originalReleases)
	}
}


// A candidate rejected by alias publication is still owned by the stage until
// its native Release succeeds. Repeated cleanup failures must move that exact
// obligation to EvaluationContext retry without releasing the original value.
func TestHostProcedureStageRetainsRejectedCandidateUntilReleaseRetry(t *testing.T) {
	originalObject := &hostStageReferenceOwner{}
	candidateObject := &hostStageReferenceOwner{failReleases: 2}
	original := runtime.ObjectValue(originalObject)
	writer := &variable{name: "writer"}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	context := &EvaluationContext{}
	stage := &hostProcedureStage{cells: []*variable{writer, first, second}}
	if err := stage.initializeOwned(context, original); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}

	second.accessMu.Lock()
	err := stage.assignAndPublish(writer, runtime.ObjectValue(candidateObject))
	second.accessMu.Unlock()
	if !errors.Is(err, ErrVariableBusy) || !strings.Contains(err.Error(), "Host ByRef candidate cleanup") {
		t.Fatalf("rejected candidate error = %v, want alias publication and cleanup failures", err)
	}
	if _, outstanding := stage.owner.Status(); outstanding != 3 {
		t.Fatalf("owner outstanding after failed candidate release = %d, want original snapshots plus retained candidate (3)", outstanding)
	}
	candidateObject.mu.Lock()
	candidateActive, candidateReleases := candidateObject.active, candidateObject.releases
	candidateObject.mu.Unlock()
	if candidateActive != 1 || candidateReleases != 0 {
		t.Fatalf("candidate leases after failed release = (active=%d, releases=%d), want (1, 0)", candidateActive, candidateReleases)
	}
	if got, _ := stage.snapshot().Object(); got != originalObject {
		t.Fatal("failed alias publication replaced the canonical staged object")
	}

	if err := stage.closeOwned(context); err == nil {
		t.Fatal("stage cleanup succeeded, want second injected candidate Release failure")
	}
	if len(context.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want one retained candidate cleanup", len(context.pendingHostLeaseCleanup))
	}
	if _, outstanding := stage.owner.Status(); outstanding != 1 {
		t.Fatalf("owner outstanding after partial cleanup = %d, want only candidate lease (1)", outstanding)
	}
	originalObject.mu.Lock()
	originalActive, originalReleases := originalObject.active, originalObject.releases
	originalObject.mu.Unlock()
	if originalActive != 0 || originalReleases != 2 {
		t.Fatalf("original snapshot leases after cleanup = (active=%d, releases=%d), want (0, 2)", originalActive, originalReleases)
	}

	if err := context.pendingHostLeaseCleanup[0].cleanup(); err != nil {
		t.Fatalf("retry rejected candidate cleanup: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after retry = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	candidateObject.mu.Lock()
	candidateActive, candidateReleases = candidateObject.active, candidateObject.releases
	candidateObject.mu.Unlock()
	if candidateActive != 0 || candidateReleases != 1 {
		t.Fatalf("candidate leases after retry = (active=%d, releases=%d), want (0, 1)", candidateActive, candidateReleases)
	}
}


// Successful replacements retire the previous staged snapshots. A failed
// Release in that retired queue must survive teardown and be retried without
// re-releasing snapshots that were already closed in the same cleanup pass.
func TestHostProcedureStageRetriesFailedRetiredValueCleanupAfterSuccessfulReplacements(t *testing.T) {
	originalObject := &hostStageReferenceOwner{}
	firstReplacementObject := &hostStageReferenceOwner{failNextRelease: true}
	secondReplacementObject := &hostStageReferenceOwner{}
	context := &EvaluationContext{}
	writer := &variable{name: "writer"}
	stage := &hostProcedureStage{cells: []*variable{writer}}
	if err := stage.initializeOwned(context, runtime.ObjectValue(originalObject)); err != nil {
		t.Fatalf("initialize original stage: %v", err)
	}

	if err := stage.assignAndPublish(writer, runtime.ObjectValue(firstReplacementObject)); err != nil {
		t.Fatalf("first successful replacement: %v", err)
	}
	if err := stage.assignAndPublish(writer, runtime.ObjectValue(secondReplacementObject)); err != nil {
		t.Fatalf("second successful replacement: %v", err)
	}
	if got, _ := stage.snapshot().Object(); got != secondReplacementObject {
		t.Fatal("latest successful replacement is not the canonical staged value")
	}
	if _, outstanding := stage.owner.Status(); outstanding != 4 {
		t.Fatalf("owner outstanding before teardown = %d, want 4 (two original snapshots and two replacement generations)", outstanding)
	}

	if err := stage.closeOwned(context); err == nil {
		t.Fatal("stage cleanup succeeded, want retired-value Release failure")
	}
	if len(context.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want one retry callback", len(context.pendingHostLeaseCleanup))
	}
	if _, outstanding := stage.owner.Status(); outstanding != 1 {
		t.Fatalf("owner outstanding after partial teardown = %d, want only failed retired lease (1)", outstanding)
	}

	for name, expected := range map[string]struct {
		object *hostStageReferenceOwner
		releases int
	}{
		"original": {object: originalObject, releases: 2},
		"second replacement": {object: secondReplacementObject, releases: 1},
	} {
		expected.object.mu.Lock()
		active, releases := expected.object.active, expected.object.releases
		expected.object.mu.Unlock()
		if active != 0 || releases != expected.releases {
			t.Errorf("%s leases after partial teardown = (active=%d, releases=%d), want (0, %d)", name, active, releases, expected.releases)
		}
	}
	firstReplacementObject.mu.Lock()
	firstActive, firstReleases := firstReplacementObject.active, firstReplacementObject.releases
	firstReplacementObject.mu.Unlock()
	if firstActive != 1 || firstReleases != 0 {
		t.Fatalf("failed retired value leases = (active=%d, releases=%d), want (1, 0)", firstActive, firstReleases)
	}

	if err := context.pendingHostLeaseCleanup[0].cleanup(); err != nil {
		t.Fatalf("retry retired-value cleanup: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after retry = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	firstReplacementObject.mu.Lock()
	firstActive, firstReleases = firstReplacementObject.active, firstReplacementObject.releases
	firstReplacementObject.mu.Unlock()
	if firstActive != 0 || firstReleases != 1 {
		t.Fatalf("retired value leases after retry = (active=%d, releases=%d), want (0, 1)", firstActive, firstReleases)
	}
}


// Transactional Read/ReadArray adapters transfer an owned snapshot to the
// interpreter. Stage initialization must retain its own original/current
// copies and keep the transferred source alive only until stage teardown.
func TestHostProcedureStageClosesTransferredOwnedReadSnapshot(t *testing.T) {
	object := &hostStageReferenceOwner{}
	source, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(object))
	if err != nil {
		t.Fatalf("create transferred owned snapshot: %v", err)
	}
	context := &EvaluationContext{}
	stage := &hostProcedureStage{}
	if err := stage.initializeOwned(context, source); err != nil {
		t.Fatalf("initialize stage from transferred snapshot: %v", err)
	}
	object.mu.Lock()
	active, releases := object.active, object.releases
	object.mu.Unlock()
	if active != 3 || releases != 0 {
		t.Fatalf("leases after stage initialization = (active=%d, releases=%d), want (3, 0): source plus original/current stage copies", active, releases)
	}
	if err := stage.closeOwned(context); err != nil {
		t.Fatalf("close stage and transferred source snapshot: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("stage owner after close = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	object.mu.Lock()
	active, releases = object.active, object.releases
	object.mu.Unlock()
	if active != 0 || releases != 3 {
		t.Fatalf("leases after stage close = (active=%d, releases=%d), want (0, 3)", active, releases)
	}
}

// Source: internal/interpreter/host_procedure_transaction_commit_state_test.go
func TestHostArgumentTransactionCommitClassifiesTerminalOutcome(t *testing.T) {
	definitiveFailure := errors.New("adapter rejected commit")
	unknownFailure := errors.New("transport lost after dispatch")
	tests := []struct {
		name          string
		configure     func(*atomicHostTransactionCoordinator)
		wantState     hostArgumentTransactionState
		wantUnknown   bool
		wantErr       bool
	}{
		{
			name: "committed",
			wantState: hostArgumentTransactionCommitted,
		},
		{
			name: "definitive failure",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.commitErr = definitiveFailure
			},
			wantState: hostArgumentTransactionCommitFailed,
			wantErr: true,
		},
		{
			name: "unknown outcome",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.commitErr = errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, unknownFailure)
			},
			wantState: hostArgumentTransactionCommitOutcomeUnknown,
			wantUnknown: true,
			wantErr: true,
		},
		{
			name: "panic",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.panicCommit = true
			},
			wantState: hostArgumentTransactionCommitOutcomeUnknown,
			wantUnknown: true,
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &atomicHostTransactionCoordinator{}
			if test.configure != nil {
				test.configure(coordinator)
			}
			scope := &hostArgumentTransactionScope{
				ctx: context.Background(),
				transaction: &atomicHostTransaction{owner: coordinator},
				state: hostArgumentTransactionActive,
			}

			err := scope.commit()
			if (err != nil) != test.wantErr {
				t.Fatalf("Commit error = %v, wantErr %t", err, test.wantErr)
			}
			if scope.state != test.wantState {
				t.Fatalf("state after Commit = %d, want %d", scope.state, test.wantState)
			}
			if test.wantUnknown && !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
				t.Fatalf("Commit error = %v, want ErrHostArgumentCommitOutcomeUnknown", err)
			}
			if coordinator.commitCalls != 1 {
				t.Fatalf("adapter Commit calls = %d, want exactly one", coordinator.commitCalls)
			}
			if coordinator.rollbackCalls != 0 {
				t.Fatalf("adapter Rollback calls = %d, want zero after Commit attempt", coordinator.rollbackCalls)
			}
		})
	}
}


func TestHostArgumentTransactionDefinitiveCommitFailureClosesWithoutRollback(t *testing.T) {
	commitFailure := errors.New("adapter rejected publication before mutation")
	coordinator := &atomicHostTransactionCoordinator{commitErr: commitFailure}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, commitFailure) {
		t.Fatalf("Commit error = %v, want original definitive failure", commitErr)
	}
	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || outcome.CommitOutcomeUnknown {
		t.Fatalf("Commit outcome = %#v, want definite terminal failure", outcome)
	}
	if !errors.Is(outcome.CommitError, commitFailure) || !errors.Is(err, commitFailure) {
		t.Fatalf("original Commit failure not preserved: outcome=%v aggregate=%v", outcome.CommitError, err)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil {
		t.Fatalf("Rollback must not follow any Commit attempt: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("Close outcome = %#v, want one successful resource release", outcome)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


// A successful publication followed by a failed resource Close must retain
// only the Close obligation. Retrying cleanup through EvaluationContext must
// never repeat Commit or attempt Rollback.
func TestCommittedTransactionCloseRetryIsRetainedByEvaluationContext(t *testing.T) {
	firstCloseFailure := errors.New("committed transaction Close temporarily failed")
	coordinator := &atomicHostTransactionCoordinator{
		closeErrs: []error{firstCloseFailure, nil},
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state:       hostArgumentTransactionActive,
	}

	if err := scope.commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := scope.finish(nil); !errors.Is(err, firstCloseFailure) {
		t.Fatalf("finish error = %v, want initial Close failure", err)
	}

	cleanup := scope.retryCloseAfterFailure()
	if cleanup == nil {
		t.Fatal("failed Close did not produce a retryable cleanup callback")
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RetainHostArgumentTransactionCleanup(cleanup); err != nil {
		t.Fatalf("retain committed transaction cleanup: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 1 {
		t.Fatalf("pending transaction cleanup tokens = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("EvaluationContext Close retry: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 0 {
		t.Fatalf("pending transaction cleanup tokens after retry = %d, want 0", got)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !ctx.closed {
		t.Fatal("EvaluationContext did not finish Close after transaction cleanup")
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("scope Close outcome after retained retry = succeeded:%v err:%v, want true/nil",
			scope.closeSucceeded, scope.closeErr)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("completed cleanup callback must be idempotent: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("idempotent cleanup callback repeated Host Close: calls=%d, want 2", coordinator.closeCalls)
	}
}


func TestCommittedTransactionCloseRetryTracksLatestFailureUntilSuccess(t *testing.T) {
	firstCloseFailure := errors.New("initial Close failure")
	secondCloseFailure := errors.New("first retry Close failure")
	coordinator := &atomicHostTransactionCoordinator{
		closeErrs: []error{firstCloseFailure, secondCloseFailure, nil},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}
	if err := scope.commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := scope.finish(nil); !errors.Is(err, firstCloseFailure) {
		t.Fatalf("finish error = %v, want initial Close failure", err)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected retry callback")
	}
	if err := retry(); !errors.Is(err, secondCloseFailure) {
		t.Fatalf("first retry error = %v, want second Close failure", err)
	}
	if scope.closeSucceeded || !errors.Is(scope.closeErr, secondCloseFailure) {
		t.Fatalf("scope after failed retry = succeeded:%v err:%v, want false/second failure",
			scope.closeSucceeded, scope.closeErr)
	}
	if err := retry(); err != nil {
		t.Fatalf("second retry should succeed: %v", err)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("scope after successful retry = succeeded:%v err:%v, want true/nil",
			scope.closeSucceeded, scope.closeErr)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed retry callback should be idempotent: %v", err)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 3 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/3",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

// Cancellation observed before Commit is a safe pre-commit abort: Rollback
// must run with a cancellation-independent context, and publication must not
// be attempted.
func TestHostArgumentTransactionCancellationBeforeCommitRollsBack(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	coordinator := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		ctx: ctx,
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, context.Canceled) {
		t.Fatalf("Commit error = %v, want context.Canceled", commitErr)
	}
	if scope.commitAttempted || coordinator.commitCalls != 0 {
		t.Fatalf("Commit attempted after preflight cancellation: attempted=%v calls=%d",
			scope.commitAttempted, coordinator.commitCalls)
	}

	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRolledBack ||
		outcome.CommitAttempted || outcome.CommitSucceeded ||
		!outcome.RollbackAttempted || !outcome.RollbackSucceeded {
		t.Fatalf("transaction outcome = %#v, want successful rollback before Commit", outcome)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("aggregate error = %v, want to preserve cancellation", err)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.rollbackContextErr != nil {
		t.Fatalf("Rollback context error = %v, want uncanceled cleanup context", coordinator.rollbackContextErr)
	}
}

// Source: internal/interpreter/host_procedure_transaction_error_handler_test.go
func newHostTransactionErrorHandlerFixture(t *testing.T, moduleName, body string) (*EvaluationContext, *atomicHostTransactionCoordinator, *atomicHostTransactionReference) {
	t.Helper()
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateWithErrorHandling", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, body),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	return evaluation, coordinator, reference
}

func TestHostTransactionCommitsWhenCalleeHandlesErrorWithResumeNext(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionHandledCalleeError",
		"On Error Resume Next\nvalue = value + 1\nmissingInCallee = 42",
	)

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionHandledCalleeError",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("callee handled its own error; invocation should succeed: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostTransactionRollsBackWhenCalleeErrorPropagatesToCaller(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionPropagatedCalleeError",
		"value = value + 1\nmissingInCallee = 42",
	)

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionPropagatedCalleeError",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("invocation error = %v, want ErrUnknownIdentifier", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10 after rollback", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostCommitFailureIsNotSwallowedByCalleeResumeNext(t *testing.T) {
	commitFailure := errors.New("Host publication rejected after VBA returned")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostCommitFailureOutsideVBAHandler",
		"On Error Resume Next\nvalue = value + 1\nmissingInCallee = 42",
	)
	coordinator.commitErr = commitFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostCommitFailureOutsideVBAHandler",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded although Host Commit failed after VBA returned")
	}
	if !errors.Is(err, commitFailure) {
		t.Fatalf("invocation error %v does not preserve Host Commit failure", err)
	}
	if errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("callee's handled VBA error leaked into invocation result: %v", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || outcome.CommitOutcomeUnknown ||
		!errors.Is(outcome.CommitError, commitFailure) {
		t.Fatalf("Commit outcome = %#v, want definite Commit failure", outcome)
	}
	if outcome.RollbackAttempted {
		t.Fatalf("definite Commit failure after dispatch must not be rolled back automatically: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("Close outcome = %#v, want successful Close", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want unchanged value 10 after rejected Commit", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostCommitFailureIsNotSwallowedAfterGoToResumeNextHandler(t *testing.T) {
	commitFailure := errors.New("Host Commit failed after Resume Next")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostCommitFailureAfterGoToHandler",
		"On Error GoTo Handler\nvalue = value + 1\nmissingInCallee = 42\nGoTo Done\nHandler:\nResume Next\nDone:",
	)
	coordinator.commitErr = commitFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostCommitFailureAfterGoToHandler",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil || !errors.Is(err, commitFailure) {
		t.Fatalf("invocation error = %v, want Host Commit failure", err)
	}
	if errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("handled VBA error escaped the procedure: %v", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitFailed ||
		!transactionErr.Outcome.CommitAttempted || transactionErr.Outcome.RollbackAttempted {
		t.Fatalf("transaction outcome = %#v, want definite post-handler Commit failure", transactionErr.Outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionCommitsAfterCalleeGoToHandlerResumeNext(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionGoToHandlerCommit",
		"On Error GoTo Handler\nvalue = value + 1\nmissingInCallee = 42\nGoTo Done\nHandler:\nResume Next\nDone:",
	)

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionGoToHandlerCommit",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("handled VBA error should allow Host transaction Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionCallerHandlerCommitsAfterNestedCalleeError(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedCalleeErrorPropagation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("FailingCallee", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nmissingInNestedCallee = 42"),
			procedure("MutateWithCallerHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo Handler\n" +
					"FailingCallee value\n" +
					"afterCall = 1\n" +
					"GoTo Done\n" +
					"Handler:\n" +
					"capturedNumber = Err.Number\n" +
					"capturedDescription = Err.Description\n" +
					"Resume Next\n" +
					"Done:"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedCalleeErrorPropagation",
		"MutateWithCallerHandler",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("caller handler should recover nested callee error and allow Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	for name, want := range map[string]int64{"afterCall": 1} {
		value, resolveErr := evaluation.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	number, resolveErr := evaluation.Resolve("capturedNumber")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := number.Int64(); valueErr != nil || got == 0 {
		t.Errorf("capturedNumber = %v, %v; want non-zero VBA error number", number, valueErr)
	}
	description, resolveErr := evaluation.Resolve("capturedDescription")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := description.Text(); valueErr != nil || got == "" {
		t.Errorf("capturedDescription = %q, %v; want non-empty error description", got, valueErr)
	}
}


func TestHostTransactionCallerHandlerReceivesErrorRaisedInsideCalleeHandler(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedHandlerFailurePropagation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CalleeWithFailingHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo Handler\n"+
					"value = value + 1\n"+
					"missingInCallee = 42\n"+
					"GoTo Done\n"+
					"Handler:\n"+
					"missingInsideHandler = 99\n"+
					"Resume Next\n"+
					"Done:"),
			procedure("CallerHandlesHandlerFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo CallerHandler\n"+
					"CalleeWithFailingHandler value\n"+
					"afterCall = 1\n"+
					"GoTo Done\n"+
					"CallerHandler:\n"+
					"capturedNumber = Err.Number\n"+
					"capturedDescription = Err.Description\n"+
					"Resume Next\n"+
					"Done:"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedHandlerFailurePropagation",
		"CallerHandlesHandlerFailure",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("caller handler should recover error raised inside callee's active handler: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	afterCall, resolveErr := evaluation.Resolve("afterCall")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := afterCall.Int64(); valueErr != nil || got != 1 {
		t.Errorf("afterCall = %v, %v; want 1 after caller Resume Next", afterCall, valueErr)
	}
	number, resolveErr := evaluation.Resolve("capturedNumber")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := number.Int64(); valueErr != nil || got == 0 {
		t.Errorf("capturedNumber = %v, %v; want non-zero error number from failed handler", number, valueErr)
	}
	description, resolveErr := evaluation.Resolve("capturedDescription")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := description.Text(); valueErr != nil || got == "" {
		t.Errorf("capturedDescription = %q, %v; want non-empty error description", got, valueErr)
	}
}


func TestHostTransactionRollsBackWhenNestedCalleeHandlerErrorIsUnhandled(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedHandlerFailureUnhandled",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CalleeWithFailingHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo Handler\n"+
					"value = value + 1\n"+
					"missingInCallee = 42\n"+
					"GoTo Done\n"+
					"Handler:\n"+
					"missingInsideHandler = 99\n"+
					"Resume Next\n"+
					"Done:"),
			procedure("CallerWithoutHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "CalleeWithFailingHandler value\nafterCall = 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := evaluation.DeclareVariable("afterCall", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedHandlerFailureUnhandled",
		"CallerWithoutHandler",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded although the callee's active error handler raised an unhandled second error")
	}
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("invocation error = %v, want propagated ErrUnknownIdentifier", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10 after rollback", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	afterCall, resolveErr := evaluation.Resolve("afterCall")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := afterCall.Int64(); valueErr != nil || got != 0 {
		t.Errorf("afterCall = %v, %v; want 0 because caller did not resume", afterCall, valueErr)
	}
}


func TestHostTransactionCommitsAfterResumeRetriesOnlyFailingStatement(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionResumeRetry",
		"On Error GoTo Handler\n"+
			"value = value + 1\n"+
			"quotient = 10 / divisor\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"divisor = 2\n"+
			"Resume\n"+
			"Done:",
	)
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionResumeRetry",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Resume should retry the failing division and allow Host Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11; preceding ByRef mutation must not run twice", got)
	}
	quotient, err := evaluation.Resolve("quotient")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Fatalf("quotient = %v, %v; want 5 after Resume retry", quotient, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("error handler remained active after successful Resume retry")
	}
}


func TestHostTransactionCommitsAfterResumeNextSkipsOnlyFailingStatement(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionResumeNext",
		"On Error GoTo Handler\n"+
			"value = value + 1\n"+
			"quotient = 10 / divisor\n"+
			"afterFailure = 7\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"Resume Next\n"+
			"Done:",
	)
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterFailure": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionResumeNext",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Resume Next should skip the failed division and continue: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11; completed ByRef mutation must not repeat", got)
	}
	after, err := evaluation.Resolve("afterFailure")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("afterFailure = %v, %v; want 7 after Resume Next", after, valueErr)
	}
	quotient, err := evaluation.Resolve("quotient")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := quotient.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("quotient = %v, %v; failed statement must remain unexecuted", quotient, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("error handler remained active after Resume Next")
	}
}

func TestHostTransactionCommitsAfterResumeLabelTransfer(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionResumeLabel",
		"On Error GoTo Handler\n"+
			"value = value + 1\n"+
			"missingInCallee = 42\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"Resume Recovery\n"+
			"Recovery:\n"+
			"recovered = 9\n"+
			"Done:",
	)
	if err := evaluation.DeclareVariable("recovered", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionResumeLabel",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Resume label should transfer control and allow Host Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11 after label recovery", got)
	}
	recovered, err := evaluation.Resolve("recovered")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := recovered.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("recovered = %v, %v; want 9 at Resume label target", recovered, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("error handler remained active after Resume label")
	}
}


func TestHostTransactionNestedCalleeResumeKeepsCallerHandlerAndContinuation(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedCalleeResumeIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CalleeRetriesOwnFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo CalleeFailed\n"+
					"value = value + 1\n"+
					"quotient = 10 / divisor\n"+
					"Exit Sub\n"+
					"CalleeFailed:\n"+
					"divisor = 2\n"+
					"Resume"),
			procedure("CallerKeepsOwnHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo CallerFailed\n"+
					"CalleeRetriesOwnFailure value\n"+
					"afterCall = 1\n"+
					"Err.Raise 723, \"caller.after.callee\", \"caller handler still enabled\"\n"+
					"Exit Sub\n"+
					"CallerFailed:\n"+
					"callerErrorNumber = Err.Number\n"+
					"Resume Next"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"callerErrorNumber": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedCalleeResumeIsolation",
		"CallerKeepsOwnHandler",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("callee Resume and caller's independent handler should complete: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11; callee Resume must not replay caller/callee completed ByRef mutation", got)
	}
	for name, want := range map[string]int64{"afterCall": 1, "callerErrorNumber": 723} {
		value, resolveErr := evaluation.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA floating-point division always yields a Double, so the resumed
	// assignment has to be read as a floating value.
	quotient, quotientErr := evaluation.Resolve("quotient")
	if quotientErr != nil {
		t.Fatalf("resolve quotient: %v", quotientErr)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Errorf("quotient = %v, %v; want 5", quotient, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("callee or caller handler state leaked after nested Resume recovery")
	}
}


func TestHostTransactionNestedCalleeResumeNextAndLabelKeepCallerHandler(t *testing.T) {
	tests := []struct {
		name          string
		calleeBody    string
		wantRecovered int64
	}{
		{
			name: "ResumeNext",
			calleeBody: "On Error GoTo CalleeFailed\n" +
				"value = value + 1\n" +
				"missingInCallee = 42\n" +
				"calleeRecovered = 1\n" +
				"Exit Sub\n" +
				"CalleeFailed:\n" +
				"Resume Next",
			wantRecovered: 1,
		},
		{
			name: "ResumeLabel",
			calleeBody: "On Error GoTo CalleeFailed\n" +
				"value = value + 1\n" +
				"missingInCallee = 42\n" +
				"Exit Sub\n" +
				"CalleeFailed:\n" +
				"Resume Recovery\n" +
				"Recovery:\n" +
				"calleeRecovered = 2",
			wantRecovered: 2,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "HostNestedCallee" + test.name,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("RecoveringCallee", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, test.calleeBody),
					procedure("CallerOwnsIndependentHandler", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil,
						"On Error GoTo CallerFailed\n"+
							"RecoveringCallee value\n"+
							"afterCall = 1\n"+
							"Err.Raise 724, \"caller.after.recovery\", \"caller handler remains enabled\"\n"+
							"Exit Sub\n"+
							"CallerFailed:\n"+
							"callerErrorNumber = Err.Number\n"+
							"Resume Next"),
				},
			}
			if err := evaluation.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			for name, initial := range map[string]runtime.Variant{
				"calleeRecovered": runtime.Long(0),
				"afterCall": runtime.Long(0),
				"callerErrorNumber": runtime.Long(0),
			} {
				if err := evaluation.DeclareVariable(name, initial); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			coordinator := &atomicHostTransactionCoordinator{
				values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
			}
			reference := &atomicHostTransactionReference{
				coordinator: coordinator,
				domain: "workbook-1",
				location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
			}

			_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
				"HostNestedCallee"+test.name,
				"CallerOwnsIndependentHandler",
				[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
			)
			if err != nil {
				t.Fatalf("nested %s recovery and caller handler should complete: %v", test.name, err)
			}
			if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
				t.Errorf("Host value = %d, want 11; nested recovery must not replay ByRef mutation", got)
			}
			for name, want := range map[string]int64{
				"calleeRecovered": test.wantRecovered,
				"afterCall": 1,
				"callerErrorNumber": 724,
			} {
				value, resolveErr := evaluation.Resolve(name)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", name, resolveErr)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
				coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
				t.Errorf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
					coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
			}
			if evaluation.resumeState.handlerActive {
				t.Error("handler-active state leaked after nested recovery")
			}
		})
	}
}


func TestHostTransactionThreeLevelErrorRecoveryRespectsHandlerOwnership(t *testing.T) {
	tests := []struct {
		name                  string
		middleHandlesLeaf     bool
		wantMiddleError       int64
		wantRootError         int64
		wantAfterLeaf         int64
		wantAfterMiddle       int64
	}{
		{
			name:              "MiddleHandlesLeaf",
			middleHandlesLeaf: true,
			wantMiddleError:   725,
			wantRootError:     726,
			wantAfterLeaf:     1,
			wantAfterMiddle:   1,
		},
		{
			name:            "RootHandlesPropagatedLeafError",
			wantRootError:   725,
			wantAfterLeaf:   0,
			// Resume Next in RootFailed resumes after the faulting
			// "MiddleCallsLeaf value" call, so "afterMiddle = 1" still runs.
			wantAfterMiddle: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			middleBody := "value = value + 1\nLeafRaisesError\nafterLeaf = 1"
			if test.middleHandlesLeaf {
				middleBody = "On Error GoTo MiddleFailed\n" + middleBody +
					"\nExit Sub\nMiddleFailed:\nmiddleErrorNumber = Err.Number\nmiddleErrorSource = Err.Source\nmiddleErrorDescription = Err.Description\nResume Next"
			}
			rootBody := "On Error GoTo RootFailed\nMiddleCallsLeaf value\nafterMiddle = 1\n"
			if test.middleHandlesLeaf {
				rootBody += "Err.Raise 726, \"root.after.middle\", \"root handler remains enabled\"\n"
			}
			rootBody += "Exit Sub\nRootFailed:\nrootErrorNumber = Err.Number\nrootErrorSource = Err.Source\nrootErrorDescription = Err.Description\nResume Next"

			module := &ast.Module{
				Name: "HostThreeLevel" + test.name,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("LeafRaisesError", ast.SubProcedure, nil, nil,
						"Err.Raise 725, \"leaf.origin\", \"leaf failure\""),
					procedure("MiddleCallsLeaf", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, middleBody),
					procedure("RootHandlesChain", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, rootBody),
				},
			}
			if err := evaluation.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			for name, initial := range map[string]runtime.Variant{
				"middleErrorNumber": runtime.Long(0),
				"middleErrorSource": runtime.String(""),
				"middleErrorDescription": runtime.String(""),
				"rootErrorNumber": runtime.Long(0),
				"rootErrorSource": runtime.String(""),
				"rootErrorDescription": runtime.String(""),
				"afterLeaf": runtime.Long(0),
				"afterMiddle": runtime.Long(0),
			} {
				if err := evaluation.DeclareVariable(name, initial); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			coordinator := &atomicHostTransactionCoordinator{
				values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
			}
			reference := &atomicHostTransactionReference{
				coordinator: coordinator,
				domain: "workbook-1",
				location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
			}

			_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
				"HostThreeLevel"+test.name,
				"RootHandlesChain",
				[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
			)
			if err != nil {
				t.Fatalf("three-level error recovery should complete: %v", err)
			}
			if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
				t.Errorf("Host ByRef value = %d, want 11; completed Middle mutation must not be replayed", got)
			}
			for name, want := range map[string]int64{
				"middleErrorNumber": test.wantMiddleError,
				"rootErrorNumber": test.wantRootError,
				"afterLeaf": test.wantAfterLeaf,
				"afterMiddle": test.wantAfterMiddle,
			} {
				value, resolveErr := evaluation.Resolve(name)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", name, resolveErr)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
				coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
				t.Errorf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
					coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
			}
			wantMetadata := map[string]string{
				"rootErrorSource": "leaf.origin", "rootErrorDescription": "leaf failure",
			}
			if test.middleHandlesLeaf {
				wantMetadata["middleErrorSource"] = "leaf.origin"
				wantMetadata["middleErrorDescription"] = "leaf failure"
				wantMetadata["rootErrorSource"] = "root.after.middle"
				wantMetadata["rootErrorDescription"] = "root handler remains enabled"
			}
			for name, want := range wantMetadata {
				value, resolveErr := evaluation.Resolve(name)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", name, resolveErr)
				}
				got, valueErr := value.Text()
				if valueErr != nil || got != want {
					t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
				}
			}
			if evaluation.resumeState.handlerActive {
				t.Error("handler-active state leaked after three-level recovery")
			}
		})
	}
}


func TestHostTransactionThreeLevelUnhandledLeafErrorRollsBack(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostThreeLevelUnhandledRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("RollbackLeaf", ast.SubProcedure, nil, nil,
				"Err.Raise 727, \"rollback.leaf\", \"unhandled leaf failure\""),
			procedure("RollbackMiddle", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nRollbackLeaf\nafterLeaf = 1"),
			procedure("RollbackRoot", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "RollbackMiddle value\nafterMiddle = 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterLeaf": runtime.Long(0),
		"afterMiddle": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostThreeLevelUnhandledRollback",
		"RollbackRoot",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("unhandled Leaf error should propagate through Middle and Root")
	}

	mappedError := MapExecutionError(err)
	if mappedError == nil {
		t.Fatal("MapExecutionError returned nil for the unhandled three-level Leaf error")
	}
	if mappedError.Number != 727 || mappedError.Source != "rollback.leaf" ||
		mappedError.Description != "unhandled leaf failure" {
		t.Errorf("mapped Host-facing error = number %d, source %q, description %q; want 727, rollback.leaf, unhandled leaf failure",
			mappedError.Number, mappedError.Source, mappedError.Description)
	}
	if got, valueErr := coordinator.values["cell-A1"].Int64(); valueErr != nil || got != 10 {
		t.Errorf("Host ByRef value after rollback = %d, %v; want original value 10", got, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	for name := range map[string]struct{}{"afterLeaf": {}, "afterMiddle": {}} {
		value, resolveErr := evaluation.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
			t.Errorf("%s = %v, %v; want 0 because execution must stop at the unhandled error", name, value, valueErr)
		}
	}
	if evaluation.resumeState.handlerActive {
		t.Error("handler-active state leaked after unhandled three-level error")
	}
}


func TestHostTransactionCleanupFailuresPreserveOriginalVBARuntimeMetadata(t *testing.T) {
	rollbackCause := errors.New("adapter rollback failed after VBA exception")
	closeCause := errors.New("adapter close failed after VBA exception")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionCleanupPreservesVBAMetadata",
		"value = value + 1\nErr.Raise 728, \"vba.primary.source\", \"primary VBA failure\"",
	)
	coordinator.panicRollbackCause = rollbackCause
	coordinator.panicCloseCause = closeCause

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionCleanupPreservesVBAMetadata",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after VBA exception and transaction cleanup failures")
	}

	mapped := MapExecutionError(err)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil for aggregated transaction failure")
	}
	if mapped.Number != 728 || mapped.Source != "vba.primary.source" ||
		mapped.Description != "primary VBA failure" {
		t.Errorf("mapped primary VBA metadata = (%d, %q, %q); want (728, vba.primary.source, primary VBA failure)",
			mapped.Number, mapped.Source, mapped.Description)
	}

	if !errors.Is(err, rollbackCause) || !errors.Is(err, closeCause) {
		t.Errorf("aggregate error %v lost rollback or Close failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	primary := MapExecutionError(transactionErr.Outcome.PrimaryError)
	if primary == nil || primary.Number != 728 || primary.Source != "vba.primary.source" ||
		primary.Description != "primary VBA failure" {
		t.Errorf("transaction primary error metadata = %#v", primary)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackCause) {
		t.Errorf("transaction rollback outcome = %#v; want failed rollback retaining panic cause", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeCause) || outcome.CommitAttempted {
		t.Errorf("transaction Close/Commit outcome = %#v; want failed Close and no Commit", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Errorf("Host value after rollback = %d, want original value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionReturnedCleanupErrorsPreserveOriginalVBAMetadata(t *testing.T) {
	rollbackFailure := errors.New("adapter returned rollback failure")
	closeFailure := errors.New("adapter returned Close failure")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionReturnedCleanupPreservesVBAMetadata",
		"value = value + 1\nErr.Raise 729, \"vba.returned.cleanup\", \"primary returned-cleanup failure\"",
	)
	coordinator.rollbackErr = rollbackFailure
	coordinator.closeErr = closeFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionReturnedCleanupPreservesVBAMetadata",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after VBA exception and returned cleanup errors")
	}

	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 729 ||
		mapped.Source != "vba.returned.cleanup" ||
		mapped.Description != "primary returned-cleanup failure" {
		t.Errorf("mapped VBA metadata = %#v; want Number=729 and original Source/Description", mapped)
	}
	if !errors.Is(err, rollbackFailure) || !errors.Is(err, closeFailure) {
		t.Errorf("aggregate error %v lost returned Rollback or Close error", err)
	}

	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed || outcome.PrimaryError == nil {
		t.Errorf("transaction outcome = %#v; want primary error and failed rollback", outcome)
	}
	primary := MapExecutionError(outcome.PrimaryError)
	if primary == nil || primary.Number != 729 ||
		primary.Source != "vba.returned.cleanup" ||
		primary.Description != "primary returned-cleanup failure" {
		t.Errorf("structured primary error metadata = %#v", primary)
	}
	if !errors.Is(outcome.RollbackError, rollbackFailure) ||
		!errors.Is(outcome.CloseError, closeFailure) ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || outcome.CommitAttempted {
		t.Errorf("cleanup outcome = %#v; want both returned errors and no Commit", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Errorf("Host value after failed rollback = %d, want unchanged value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionStageFailurePreservesArgumentAndCleanupDiagnostics(t *testing.T) {
	stageFailure := errors.New("adapter rejected staged value")
	rollbackFailure := errors.New("adapter could not discard staged writes")
	closeFailure := errors.New("adapter could not close transaction")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionStageFailureDiagnostics",
		"value = value + 1",
	)
	coordinator.stageErr = stageFailure
	coordinator.rollbackErr = rollbackFailure
	coordinator.closeErr = closeFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionStageFailureDiagnostics",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after Host Stage rejected the ByRef value")
	}
	if !errors.Is(err, stageFailure) || !errors.Is(err, rollbackFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error lost Stage/Rollback/Close causes: %v", err)
	}

	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed {
		t.Errorf("transaction state = %q, want rollback-failed", outcome.State)
	}
	if outcome.PrimaryError == nil {
		t.Fatal("structured primary error is nil")
	}
	if !errors.Is(outcome.PrimaryError, stageFailure) {
		t.Errorf("primary error = %v, want Stage failure", outcome.PrimaryError)
	}
	if !strings.Contains(outcome.PrimaryError.Error(), "argument 1") {
		t.Errorf("primary error %q does not identify failing ByRef argument 1", outcome.PrimaryError)
	}
	if !outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) {
		t.Errorf("Rollback outcome = %#v; want failed rollback with cause", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeFailure) || outcome.CommitAttempted {
		t.Errorf("Close/Commit outcome = %#v; want failed Close and no Commit", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Errorf("Host value = %d, want original value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionSecondByRefStageFailureReportsParameterAndDiscardsEarlierStage(t *testing.T) {
	stageFailure := errors.New("adapter rejected second staged value")
	rollbackFailure := errors.New("adapter rollback failed after partial staging")
	closeFailure := errors.New("adapter close failed after partial staging")
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionSecondStageFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateTwoValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "firstValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "secondValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "firstValue = firstValue + 1\nsecondValue = secondValue + 2"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{
			"cell-A1": runtime.Long(10),
			"cell-B1": runtime.Long(20),
		},
		stageErr: stageFailure,
		stageErrAt: 2,
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	firstReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	secondReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionSecondStageFailure",
		"MutateTwoValues",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: firstReference},
			{Value: runtime.Empty(), Reference: secondReference},
		},
	)
	if err == nil {
		t.Fatal("invocation succeeded after second Host Stage failed")
	}
	for _, cause := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(err, cause) {
			t.Errorf("aggregate error %v lost cause %v", err, cause)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.PrimaryError == nil {
		t.Fatal("structured primary error is nil")
	}
	if !errors.Is(outcome.PrimaryError, stageFailure) {
		t.Errorf("primary error = %v, want second Stage failure", outcome.PrimaryError)
	}
	if !strings.Contains(outcome.PrimaryError.Error(), "argument 2") {
		t.Errorf("primary error %q does not identify failing argument 2", outcome.PrimaryError)
	}
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) ||
		!outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeFailure) || outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want failed Rollback/Close and no Commit", outcome)
	}
	if coordinator.stageCalls != 2 {
		t.Errorf("Stage calls = %d, want 2 (first staged, second rejected)", coordinator.stageCalls)
	}
	for identity, want := range map[string]int64{"cell-A1": 10, "cell-B1": 20} {
		if got, _ := coordinator.values[identity].Int64(); got != want {
			t.Errorf("Host value %s = %d, want %d; staged values must not publish partially", identity, got, want)
		}
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionRollbackClearsPrivateStageMutationBeforeError(t *testing.T) {
	stageFailure := errors.New("adapter mutated staging buffer then rejected argument")
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionPartialStageMutation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateTwoValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "firstValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "secondValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "firstValue = firstValue + 1\nsecondValue = secondValue + 2"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B1": runtime.Long(20)},
		stageErr: stageFailure,
		stageErrAt: 2,
		stageMutateBeforeFailure: true,
	}
	firstReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}}
	secondReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"}}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionPartialStageMutation", "MutateTwoValues", []HostCallArgument{
		{Value: runtime.Empty(), Reference: firstReference},
		{Value: runtime.Empty(), Reference: secondReference},
	})
	if err == nil || !errors.Is(err, stageFailure) {
		t.Fatalf("invocation error = %v, want Stage failure", err)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain the transaction handle for inspection")
	}
	if len(coordinator.lastTransaction.staged) != 0 {
		t.Errorf("private staged values after Rollback = %#v, want empty staging buffer", coordinator.lastTransaction.staged)
	}
	for identity, want := range map[string]int64{"cell-A1": 10, "cell-B1": 20} {
		if got, _ := coordinator.values[identity].Int64(); got != want {
			t.Errorf("published Host value %s = %d, want %d", identity, got, want)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRolledBack ||
		!transactionErr.Outcome.RollbackAttempted || !transactionErr.Outcome.RollbackSucceeded ||
		transactionErr.Outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want successful rollback and no Commit", transactionErr.Outcome)
	}
	if coordinator.stageCalls != 2 || coordinator.rollbackCalls != 1 || coordinator.commitCalls != 0 {
		t.Errorf("Stage/Rollback/Commit calls = %d/%d/%d, want 2/1/0",
			coordinator.stageCalls, coordinator.rollbackCalls, coordinator.commitCalls)
	}
}

func TestHostTransactionLaterStagePanicRollsBackPrivateStageMutations(t *testing.T) {
	panicCause := errors.New("adapter panicked after mutating staging buffer")
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionLaterStagePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateTwoValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "firstValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "secondValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "firstValue = firstValue + 1\nsecondValue = secondValue + 2"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B1": runtime.Long(20)},
		panicStageCause: panicCause,
		stagePanicAt: 2,
		stageMutateBeforeFailure: true,
	}
	firstReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}}
	secondReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"}}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionLaterStagePanic", "MutateTwoValues", []HostCallArgument{
		{Value: runtime.Empty(), Reference: firstReference},
		{Value: runtime.Empty(), Reference: secondReference},
	})
	if err == nil || !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want wrapped Stage panic cause", err)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain the transaction handle for inspection")
	}
	if len(coordinator.lastTransaction.staged) != 0 {
		t.Errorf("private staged values after panic rollback = %#v, want empty staging buffer", coordinator.lastTransaction.staged)
	}
	for identity, want := range map[string]int64{"cell-A1": 10, "cell-B1": 20} {
		if got, _ := coordinator.values[identity].Int64(); got != want {
			t.Errorf("published Host value %s = %d, want %d", identity, got, want)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRolledBack ||
		!transactionErr.Outcome.RollbackAttempted || !transactionErr.Outcome.RollbackSucceeded ||
		transactionErr.Outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want successful rollback and no Commit", transactionErr.Outcome)
	}
	if coordinator.stageCalls != 2 || coordinator.rollbackCalls != 1 || coordinator.commitCalls != 0 {
		t.Errorf("Stage/Rollback/Commit calls = %d/%d/%d, want 2/1/0",
			coordinator.stageCalls, coordinator.rollbackCalls, coordinator.commitCalls)
	}
}

// Source: internal/interpreter/host_procedure_transaction_outcome_test.go
func TestHostArgumentTransactionErrorExposesUnknownCommitAndSuccessfulClose(t *testing.T) {
	commitCause := errors.New("transport lost after commit dispatch")
	coordinator := &atomicHostTransactionCoordinator{
		commitErr: errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, commitCause),
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown-outcome sentinel", commitErr)
	}
	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown {
		t.Fatalf("Commit outcome = %#v; want attempted, unknown, not successful", outcome)
	}
	if !errors.Is(outcome.CommitError, commitCause) || !errors.Is(err, commitCause) {
		t.Fatalf("Commit cause was not preserved: outcome=%v aggregate=%v", outcome.CommitError, err)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil {
		t.Fatalf("Rollback must not be attempted after Commit: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("Close outcome = %#v; want one successful Close", outcome)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter calls Commit/Rollback/Close = %d/%d/%d, want 1/0/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionErrorAggregatesPrimaryRollbackAndCloseFailures(t *testing.T) {
	primary := errors.New("procedure execution failed")
	rollbackFailure := errors.New("adapter rollback failed")
	closeFailure := errors.New("adapter close failed")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(primary)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed || outcome.CommitAttempted {
		t.Fatalf("terminal outcome = %#v; want rollback-failed before Commit", outcome)
	}
	if !outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v; want failed rollback", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(outcome.PrimaryError, primary) ||
		!errors.Is(err, primary) ||
		!errors.Is(err, rollbackFailure) ||
		!errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error lost a cause: %v", err)
	}
	if coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 || coordinator.commitCalls != 0 {
		t.Fatalf("adapter calls Commit/Rollback/Close = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionErrorReportsSuccessfulRollbackAndFailedClose(t *testing.T) {
	primary := errors.New("staging failed")
	closeFailure := errors.New("resource release failed")
	coordinator := &atomicHostTransactionCoordinator{closeErr: closeFailure}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(primary)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRolledBack || !outcome.RollbackAttempted || !outcome.RollbackSucceeded {
		t.Fatalf("Rollback outcome = %#v; want successful rollback", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(err, primary) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error = %v; want primary and Close failures", err)
	}
}

func TestHostArgumentTransactionErrorReportsPartialBeginAndCloseFailure(t *testing.T) {
	beginFailure := errors.New("adapter Begin partially allocated resources")
	closeFailure := errors.New("partial transaction Close failed")
	coordinator := &atomicHostTransactionCoordinator{closeErr: closeFailure}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionBeginFailed,
	}

	err := scope.finish(beginFailure)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateBeginFailed {
		t.Fatalf("state = %q, want %q", outcome.State, HostArgumentTransactionStateBeginFailed)
	}
	if outcome.CommitAttempted || outcome.RollbackAttempted || outcome.RollbackSucceeded {
		t.Fatalf("partial Begin must not Commit or Rollback: %#v", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("partial Begin Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(outcome.PrimaryError, beginFailure) || !errors.Is(err, beginFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error lost Begin or Close failure: %v", err)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter calls Commit/Rollback/Close = %d/%d/%d, want 0/0/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionErrorPreservesRollbackAndClosePanicCauses(t *testing.T) {
	primary := errors.New("VBA execution failed")
	rollbackFailure := errors.New("adapter rollback failed")
	closePanic := errors.New("adapter Close panicked")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		panicCloseCause: closePanic,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(primary)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v, want retained rollback failure", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closePanic) {
		t.Fatalf("Close outcome = %#v, want retained Close panic", outcome)
	}
	for _, cause := range []error{primary, rollbackFailure, closePanic} {
		if !errors.Is(err, cause) {
			t.Fatalf("aggregate error %v does not preserve cause %v", err, cause)
		}
	}
	if coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 ||
		coordinator.commitCalls != 0 {
		t.Fatalf("transaction lifecycle Commit/Rollback/Close = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionCommitPanicPropagatesUnknownOutcomeWithoutRollback(t *testing.T) {
	commitCause := errors.New("adapter panicked after commit dispatch")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionCommitPanicOutcome",
		"value = value + 1",
	)
	coordinator.beforeCommit = func() {
		// Simulate an adapter whose publication point has already been crossed
		// before its transport/callback panics back into the interpreter.
		coordinator.values["cell-A1"] = runtime.Long(11)
		panic(commitCause)
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionCommitPanicOutcome",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after adapter Commit panic")
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want attempted unknown Commit", outcome)
	}
	if !errors.Is(outcome.CommitError, commitCause) || !errors.Is(err, commitCause) {
		t.Fatalf("Commit panic cause was not preserved: outcome=%v aggregate=%v", outcome.CommitError, err)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil {
		t.Fatalf("Rollback must not run after a panicking Commit: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("Close outcome = %#v, want successful Close", outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11 to prove Commit may have published before panic", got)
	}
}


func TestHostTransactionStagePanicRollsBackAndPreservesCauseEndToEnd(t *testing.T) {
	stageCause := errors.New("adapter panicked while staging Host write")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionStagePanic",
		"value = value + 1",
	)
	coordinator.panicStageCause = stageCause

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionStagePanic",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after adapter Stage panic")
	}
	if !errors.Is(err, stageCause) {
		t.Fatalf("invocation error %v does not preserve Stage panic cause", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10 after rollback", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionRollbackAndClosePanicsAggregateAtPublicBoundary(t *testing.T) {
	rollbackCause := errors.New("adapter rollback panicked")
	closeCause := errors.New("adapter close panicked")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionRollbackClosePanics",
		"value = value + 1\nmissingInCallee = 42",
	)
	coordinator.panicRollbackCause = rollbackCause
	coordinator.panicCloseCause = closeCause

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionRollbackClosePanics",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after procedure and cleanup panics")
	}
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("aggregate error %v does not preserve primary VBA error", err)
	}
	if !errors.Is(err, rollbackCause) || !errors.Is(err, closeCause) {
		t.Fatalf("aggregate error %v does not preserve Rollback/Close panic causes", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackCause) {
		t.Fatalf("Rollback outcome = %#v, want failed rollback with original panic", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeCause) {
		t.Fatalf("Close outcome = %#v, want failed Close with original panic", outcome)
	}
	if outcome.CommitAttempted {
		t.Fatalf("Commit must not run after unhandled VBA error: %#v", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestClosePanicRetryPreservesUnknownCommitOutcome(t *testing.T) {
	commitCause := errors.New("transport lost after commit dispatch")
	closePanicCause := errors.New("Close panicked while releasing adapter resources")
	coordinator := &atomicHostTransactionCoordinator{
		commitErr: errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, commitCause),
		panicCloseCause: closePanicCause,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown outcome", commitErr)
	}
	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", err)
	}
	before := transactionErr.Outcome
	if before.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!before.CommitAttempted || before.CommitSucceeded || !before.CommitOutcomeUnknown {
		t.Fatalf("initial transaction outcome = %#v, want commit-outcome-unknown", before)
	}
	if !before.CloseAttempted || before.CloseSucceeded ||
		!errors.Is(before.CloseError, closePanicCause) {
		t.Fatalf("initial Close outcome = %#v, want retained Close panic", before)
	}
	if !errors.Is(err, commitCause) || !errors.Is(err, closePanicCause) {
		t.Fatalf("aggregate error lost Commit or Close cause: %v", err)
	}

	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected Close retry after panic")
	}
	coordinator.panicCloseCause = nil
	if err := retry(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed Close retry should be idempotent: %v", err)
	}
	if scope.state != hostArgumentTransactionCommitOutcomeUnknown ||
		!scope.commitOutcomeUnknown || scope.commitSucceeded ||
		!errors.Is(scope.commitErr, commitCause) {
		t.Fatalf("Close retry changed Commit outcome: state=%d unknown=%v succeeded=%v err=%v",
			scope.state, scope.commitOutcomeUnknown, scope.commitSucceeded, scope.commitErr)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestClosePanicRetryPreservesSuccessfulCommitOutcome(t *testing.T) {
	closePanicCause := errors.New("Close panicked after successful Commit")
	coordinator := &atomicHostTransactionCoordinator{
		panicCloseCause: closePanicCause,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	if err := scope.commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if scope.state != hostArgumentTransactionCommitted || !scope.commitSucceeded ||
		scope.commitOutcomeUnknown || scope.commitErr != nil {
		t.Fatalf("Commit state before Close = state:%d succeeded:%t unknown:%t err:%v; want committed",
			scope.state, scope.commitSucceeded, scope.commitOutcomeUnknown, scope.commitErr)
	}

	err := scope.finish(nil)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	before := transactionErr.Outcome
	if before.State != HostArgumentTransactionStateCommitted ||
		!before.CommitAttempted || !before.CommitSucceeded || before.CommitOutcomeUnknown {
		t.Fatalf("initial transaction outcome = %#v, want successful Commit", before)
	}
	if !before.CloseAttempted || before.CloseSucceeded ||
		!errors.Is(before.CloseError, closePanicCause) {
		t.Fatalf("initial Close outcome = %#v, want retained Close panic", before)
	}
	if before.RollbackAttempted || before.RollbackSucceeded || before.RollbackError != nil {
		t.Fatalf("Rollback must not run after successful Commit: %#v", before)
	}
	if !errors.Is(err, closePanicCause) {
		t.Fatalf("aggregate error lost Close panic cause: %v", err)
	}

	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected Close retry after panic")
	}
	coordinator.panicCloseCause = nil
	if err := retry(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed Close retry should be idempotent: %v", err)
	}
	if scope.state != hostArgumentTransactionCommitted || !scope.commitSucceeded ||
		scope.commitOutcomeUnknown || scope.commitErr != nil {
		t.Fatalf("Close retry changed successful Commit outcome: state=%d succeeded=%t unknown=%t err=%v",
			scope.state, scope.commitSucceeded, scope.commitOutcomeUnknown, scope.commitErr)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

// Source: internal/interpreter/host_procedure_transaction_rollback_state_test.go
func TestHostArgumentTransactionRollbackFailureHasDistinctTerminalState(t *testing.T) {
	adapterFailure := errors.New("adapter rollback failed")
	tests := []struct {
		name      string
		configure func(*atomicHostTransactionCoordinator)
		wantError string
	}{
		{
			name: "returned error",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.rollbackErr = adapterFailure
			},
			wantError: "adapter rollback failed",
		},
		{
			name: "panic",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.panicRollback = true
			},
			wantError: "Rollback panicked",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &atomicHostTransactionCoordinator{}
			test.configure(coordinator)
			scope := &hostArgumentTransactionScope{
				ctx:         context.Background(),
				transaction: &atomicHostTransaction{owner: coordinator},
				state:       hostArgumentTransactionActive,
			}

			err := scope.rollback()
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("Rollback error = %v, want diagnostic containing %q", err, test.wantError)
			}
			if scope.state != hostArgumentTransactionRollbackFailed {
				t.Fatalf("state after failed Rollback = %d, want rollback-failed state %d",
					scope.state, hostArgumentTransactionRollbackFailed)
			}

			// A failed terminal operation must not be retried implicitly.
			secondErr := scope.rollback()
			if secondErr != nil {
				t.Fatalf("second Rollback should be a no-op, got %v", secondErr)
			}
			if coordinator.rollbackCalls != 1 {
				t.Fatalf("adapter Rollback calls = %d, want exactly one", coordinator.rollbackCalls)
			}
		})
	}
}

func TestHostArgumentTransactionSuccessfulRollbackUsesRolledBackState(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state:       hostArgumentTransactionActive,
	}

	if err := scope.rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if scope.state != hostArgumentTransactionRolledBack {
		t.Fatalf("state after successful Rollback = %d, want rolled-back state %d",
			scope.state, hostArgumentTransactionRolledBack)
	}
	if coordinator.rollbackCalls != 1 {
		t.Fatalf("adapter Rollback calls = %d, want 1", coordinator.rollbackCalls)
	}
}


func TestHostArgumentTransactionRollbackFailureRetainsUnknownPrivateStagingState(t *testing.T) {
	rollbackFailure := errors.New("adapter could not discard private staging state")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(11)},
		stagedArrays: map[string]runtime.Variant{"array-A1": runtime.Empty()},
		stagedArrayMetadata: map[string]runtime.ArrayArgumentMetadata{
			"array-A1": {ElementDefault: runtime.Long(0)},
		},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(errors.New("procedure execution failed"))
	if !errors.Is(err, rollbackFailure) {
		t.Fatalf("finish error = %v, want Rollback failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!transactionErr.Outcome.RollbackAttempted || transactionErr.Outcome.RollbackSucceeded ||
		!errors.Is(transactionErr.Outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v; want explicit failed/unknown rollback", transactionErr.Outcome)
	}
	if len(tx.staged) != 1 || len(tx.stagedArrays) != 1 || len(tx.stagedArrayMetadata) != 1 {
		t.Fatalf("adapter private staged state after failed Rollback = scalar:%d array:%d metadata:%d; want retained state",
			len(tx.staged), len(tx.stagedArrays), len(tx.stagedArrayMetadata))
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestCloseRetryDoesNotChangeFailedRollbackOutcomeOrRepeatTerminalOperation(t *testing.T) {
	rollbackFailure := errors.New("rollback could not discard staging")
	firstCloseFailure := errors.New("first Close failed")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
		closeErrs: []error{firstCloseFailure, nil},
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(99)},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(errors.New("execution aborted"))
	if !errors.Is(err, rollbackFailure) || !errors.Is(err, firstCloseFailure) {
		t.Fatalf("finish error = %v; want Rollback and initial Close failures", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	before := transactionErr.Outcome
	if before.State != HostArgumentTransactionStateRollbackFailed ||
		!before.RollbackAttempted || before.RollbackSucceeded ||
		!before.CloseAttempted || before.CloseSucceeded ||
		!errors.Is(before.CloseError, firstCloseFailure) {
		t.Fatalf("initial outcome = %#v; want rollback-failed with pending Close", before)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected retry callback after failed Close")
	}
	if err := retry(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed Close retry must be idempotent: %v", err)
	}
	if scope.state != hostArgumentTransactionRollbackFailed ||
		!errors.Is(scope.rollbackErr, rollbackFailure) {
		t.Fatalf("Close retry changed Rollback outcome: state=%d rollbackErr=%v", scope.state, scope.rollbackErr)
	}
	if !errors.Is(transactionErr.Outcome.CloseError, firstCloseFailure) ||
		transactionErr.Outcome.CloseSucceeded {
		t.Fatalf("published transaction outcome changed after resource retry: %#v", transactionErr.Outcome)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(tx.staged) != 1 {
		t.Fatalf("Close retry altered unresolved adapter staging: %d entries, want 1", len(tx.staged))
	}
}


// Rollback failure is a terminal transaction outcome, but a failed Close is
// still a separately retryable resource obligation owned by EvaluationContext.
func TestRollbackAndCloseFailuresAreRetainedByEvaluationContext(t *testing.T) {
	rollbackFailure := errors.New("rollback could not discard private staging")
	firstCloseFailure := errors.New("transaction Close temporarily unavailable")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
		closeErrs: []error{firstCloseFailure, nil},
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(42)},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}
	primaryFailure := errors.New("procedure execution aborted")
	finishErr := scope.finish(primaryFailure)
	if !errors.Is(finishErr, rollbackFailure) || !errors.Is(finishErr, firstCloseFailure) ||
		!errors.Is(finishErr, primaryFailure) {
		t.Fatalf("finish error = %v; want primary, Rollback, and Close failures", finishErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(finishErr, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", finishErr)
	}
	initial := transactionErr.Outcome
	if initial.State != HostArgumentTransactionStateRollbackFailed ||
		!errors.Is(initial.RollbackError, rollbackFailure) ||
		initial.RollbackSucceeded || !initial.CloseAttempted || initial.CloseSucceeded {
		t.Fatalf("initial transaction outcome = %#v, want failed Rollback and pending Close", initial)
	}
	if len(tx.staged) != 1 {
		t.Fatalf("failed Rollback unexpectedly discarded private staging: %d entries", len(tx.staged))
	}

	cleanup := scope.retryCloseAfterFailure()
	if cleanup == nil {
		t.Fatal("failed Close did not produce retry callback")
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RetainHostArgumentTransactionCleanup(cleanup); err != nil {
		t.Fatalf("retain transaction cleanup: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 1 {
		t.Fatalf("pending transaction cleanup tokens = %d, want 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("EvaluationContext Close should retry only resource Close: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 0 {
		t.Fatalf("pending transaction cleanup tokens after retry = %d, want 0", got)
	}
	if !ctx.closed || !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final context/scope state = closed:%v closeSucceeded:%v closeErr:%v",
			ctx.closed, scope.closeSucceeded, scope.closeErr)
	}
	if scope.state != hostArgumentTransactionRollbackFailed ||
		!errors.Is(scope.rollbackErr, rollbackFailure) {
		t.Fatalf("Close retry changed terminal Rollback outcome: state=%d rollbackErr=%v",
			scope.state, scope.rollbackErr)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(tx.staged) != 1 {
		t.Fatalf("Close retry altered unresolved private staging: %d entries", len(tx.staged))
	}
	if err := cleanup(); err != nil {
		t.Fatalf("completed cleanup callback should be idempotent: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("completed cleanup callback repeated Close: calls=%d, want 2", coordinator.closeCalls)
	}
}


type concurrentTransactionClose struct {
	runtime.HostArgumentTransaction
	calls      atomic.Int32
	entered    chan struct{}
	release    chan struct{}
	panicFirst bool
}

func (tx *concurrentTransactionClose) Close() error {
	call := tx.calls.Add(1)
	switch call {
	case 1:
		if tx.panicFirst {
			panic(errors.New("initial Close panicked"))
		}
		return errors.New("initial Close failed")
	case 2:
		if tx.entered != nil {
			close(tx.entered)
		}
		if tx.release != nil {
			<-tx.release
		}
		return nil
	default:
		return errors.New("duplicate Close attempt")
	}
}

func TestHostArgumentTransactionCloseRetrySerializesConcurrentCallbacks(t *testing.T) {
	tx := &concurrentTransactionClose{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: tx,
		state:       hostArgumentTransactionActive,
	}
	if err := scope.close(); err == nil {
		t.Fatal("initial Close should fail to create a retry obligation")
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed Close did not produce a retry callback")
	}

	results := make(chan error, 2)
	var started sync.WaitGroup
	started.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			started.Done()
			results <- retry()
		}()
	}
	started.Wait()
	<-tx.entered
	close(tx.release)

	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Errorf("concurrent Close retry = %v, want nil", err)
		}
	}
	if got := tx.calls.Load(); got != 2 {
		t.Fatalf("underlying Close calls = %d, want initial attempt plus exactly one retry", got)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final Close state: succeeded=%v err=%v", scope.closeSucceeded, scope.closeErr)
	}
}


func TestHostArgumentTransactionClosePanicCanBeRetriedExactlyOnce(t *testing.T) {
	tx := &concurrentTransactionClose{panicFirst: true}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: tx,
		state:       hostArgumentTransactionActive,
	}
	firstErr := scope.close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "Host transaction Close panicked") {
		t.Fatalf("initial Close error = %v, want panic converted to cleanup error", firstErr)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("panic during Close did not retain a retry callback")
	}
	if err := retry(); err != nil {
		t.Fatalf("retry after Close panic: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed retry should be idempotent: %v", err)
	}
	if got := tx.calls.Load(); got != 2 {
		t.Fatalf("underlying Close calls = %d, want one panic and one successful retry", got)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final Close state: succeeded=%v err=%v", scope.closeSucceeded, scope.closeErr)
	}
}


func TestHostArgumentTransactionRetryCallbackAcquisitionWaitsForInFlightRetry(t *testing.T) {
	tx := &concurrentTransactionClose{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: tx,
		state:       hostArgumentTransactionActive,
	}
	if err := scope.close(); err == nil {
		t.Fatal("initial Close should fail")
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected retry callback")
	}

	retryResult := make(chan error, 1)
	go func() { retryResult <- retry() }()
	<-tx.entered

	acquired := make(chan func() error, 1)
	go func() { acquired <- scope.retryCloseAfterFailure() }()
	close(tx.release)

	if err := <-retryResult; err != nil {
		t.Fatalf("in-flight retry: %v", err)
	}
	if next := <-acquired; next != nil {
		t.Fatal("retry callback was reissued after the in-flight retry completed successfully")
	}
	if got := tx.calls.Load(); got != 2 {
		t.Fatalf("underlying Close calls = %d, want initial failure plus one retry", got)
	}
}

// Source: internal/interpreter/host_procedure_transaction_test.go
type transactionalHostScalarReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
	failAt map[int]error
	panicAt map[int]any
	events *[]string
	name string
}

func (r *transactionalHostScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *transactionalHostScalarReference) Write(value runtime.Variant) error {
	r.writes++
	*r.events = append(*r.events, fmt.Sprintf("%s:%d", r.name, r.writes))
	if err := r.failAt[r.writes]; err != nil {
		return err
	}
	r.value = value.Clone()
	if panicValue, ok := r.panicAt[r.writes]; ok {
		panic(panicValue)
	}
	return nil
}

func (r *transactionalHostScalarReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostProcedureWriteFailureRollsBackInReverseOrderAndAggregatesFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostWriteRollbackOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	writeFailure := errors.New("second commit failed")
	firstRollbackFailure := errors.New("first rollback failed")
	secondRollbackFailure := errors.New("second rollback failed")
	events := make([]string, 0, 4)
	first := &transactionalHostScalarReference{
		identity: "first-location", name: "first", events: &events,
		value: runtime.Long(1),
		failAt: map[int]error{2: firstRollbackFailure},
	}
	second := &transactionalHostScalarReference{
		identity: "second-location", name: "second", events: &events,
		value: runtime.Long(2),
		failAt: map[int]error{1: writeFailure, 2: secondRollbackFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostWriteRollbackOrder", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second Host write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v; want primary failure at argument 2", writeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback failures = %d, want 2: %#v", len(writeErr.RollbackErrors), writeErr.RollbackErrors)
	}
	if !errors.Is(err, firstRollbackFailure) || !errors.Is(err, secondRollbackFailure) {
		t.Fatal("aggregate error chain does not expose both rollback failures")
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed compensating writes must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("Host write order = %#v, want %#v", events, wantEvents)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d; failed rollback should leave committed value 11", got)
	}
	if got, _ := second.value.Int64(); got != 2 {
		t.Fatalf("second Host value = %d; failed write did not mutate storage", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("Host writes first/second = %d/%d, want 2/2", first.writes, second.writes)
	}
}


func newHostArrayRollbackFixture(t *testing.T, moduleName string) (*EvaluationContext, *hostArrayLifecycleTestReference, *transactionalHostScalarReference) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThenTouch", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(33)); err != nil {
		t.Fatal(err)
	}
	arrayRef := &hostArrayLifecycleTestReference{
		identity: "transaction-array-" + moduleName,
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	events := make([]string, 0, 4)
	markerRef := &transactionalHostScalarReference{
		identity: "transaction-marker-" + moduleName,
		value: runtime.Long(5),
		failAt: map[int]error{},
		events: &events,
		name: "marker",
	}
	return ctx, arrayRef, markerRef
}

func assertHostArrayRestored(t *testing.T, reference *hostArrayLifecycleTestReference) {
	t.Helper()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	bounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read restored array bounds: %v", err)
	}
	if !reflect.DeepEqual(bounds, wantBounds) {
		t.Fatalf("restored array bounds = %#v, want %#v", bounds, wantBounds)
	}
	if !reflect.DeepEqual(reference.metadata.Bounds, wantBounds) {
		t.Fatalf("restored metadata bounds = %#v, want %#v", reference.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read restored element %d: %v", index, getErr)
		}
		got, numberErr := value.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("restored element %d = %v, %v; want %d", index, value, numberErr, want)
		}
	}
}

func TestHostProcedureArrayReDimMetadataRollsBackAfterLaterArgumentWriteFailure(t *testing.T) {
	ctx, arrayRef, markerRef := newHostArrayRollbackFixture(t, "HostArrayRollbackAfterLaterFailure")
	markerRef.failAt[1] = errors.New("marker write failed")
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayRollbackAfterLaterFailure", "ResizeThenTouch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayRef},
		{Value: runtime.Empty(), Reference: markerRef},
	})
	if err == nil {
		t.Fatal("expected later scalar Host write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v, want failure at argument 2: %v", writeErr, err)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful rollback reported inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if arrayRef.reads != 1 || arrayRef.writes != 2 {
		t.Fatalf("array reads/writes = %d/%d, want 1/2 (commit and rollback)", arrayRef.reads, arrayRef.writes)
	}
	assertHostArrayRestored(t, arrayRef)
	if got, _ := markerRef.value.Int64(); got != 5 {
		t.Fatalf("marker after failed commit = %d, want original 5", got)
	}
	if markerRef.writes != 2 {
		t.Fatalf("marker writes = %d, want failed write plus compensating write", markerRef.writes)
	}
}

func TestHostProcedureArrayPartialWriteFailureRestoresValueAndMetadata(t *testing.T) {
	ctx, arrayRef, markerRef := newHostArrayRollbackFixture(t, "HostArrayPartialWriteFailure")
	arrayRef.failAfterWrites = map[int]bool{1: true}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayPartialWriteFailure", "ResizeThenTouch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayRef},
		{Value: runtime.Empty(), Reference: markerRef},
	})
	if err == nil {
		t.Fatal("expected Host array write to fail after mutation")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 1 {
		t.Fatalf("write error = %#v, want failure at argument 1: %v", writeErr, err)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful array compensation reported inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if arrayRef.reads != 1 || arrayRef.writes != 2 {
		t.Fatalf("array reads/writes = %d/%d, want 1/2", arrayRef.reads, arrayRef.writes)
	}
	assertHostArrayRestored(t, arrayRef)
	if markerRef.writes != 0 {
		t.Fatalf("later marker was written %d times after first-stage failure; want 0", markerRef.writes)
	}
}


type transactionalHostArrayAliasReference struct {
	storage *hostArrayLifecycleTestReference
	identity string
	arrayIdentity string
	identityCalls int
	metadataCalls int
	readCalls int
	writeCalls int
}

func (r *transactionalHostArrayAliasReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return r.storage.Read()
}

func (r *transactionalHostArrayAliasReference) Write(value runtime.Variant) error {
	r.writeCalls++
	return r.storage.Write(value)
}

func (r *transactionalHostArrayAliasReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func (r *transactionalHostArrayAliasReference) ArrayStorageIdentity() string {
	return r.arrayIdentity
}

func (r *transactionalHostArrayAliasReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.storage.ArrayMetadata()
}

func TestHostProcedureDistinctArrayAliasWrappersReDimAndWriteBackOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayDistinctAliasWrappers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = second(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "distinct-wrapper-array-storage",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	first := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}
	second := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayDistinctAliasWrappers", "ResizeThroughAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke with distinct wrappers for one Host array: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("shared Host array reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls = %d/%d, want 1/1", first.identityCalls, second.identityCalls)
	}
	if first.metadataCalls+second.metadataCalls != 1 {
		t.Fatalf("opt-in metadata calls = %d/%d, want exactly one shared snapshot", first.metadataCalls, second.metadataCalls)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotBounds, wantBounds) || !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host bounds/value metadata = %#v/%#v, want %#v", gotBounds, storage.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 1} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array(%d): %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array(%d) = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
	for i := range updated {
		if updated[i].Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated alias %d kind = %s, want Array", i, updated[i].Value.Kind())
		}
		bounds, boundsErr := updated[i].Value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
			t.Fatalf("updated alias %d bounds = %#v, %v; want %#v", i, bounds, boundsErr, wantBounds)
		}
		value, valueErr := updated[i].Value.ArrayAt([]int64{3})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if number, numberErr := value.Int64(); numberErr != nil || number != 1 {
			t.Fatalf("updated alias %d element 3 = %v, %v; want 1", i, value, numberErr)
		}
	}
}


func TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayDistinctAliasRollbackFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "distinct-wrapper-rollback-storage",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		// The first write mutates the Host value and metadata before returning
		// an error. The compensating write then fails before restoring storage.
		failAfterWrites: map[int]bool{1: true},
		failWrites: map[int]bool{2: true},
	}
	first := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}
	second := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayDistinctAliasRollbackFailure", "ResizeThroughAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected partial Host write and compensating rollback to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 1 {
		t.Fatalf("primary failure input index = %d, want 1", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one failure for shared input 1", writeErr.RollbackErrors)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed compensating write must report potentially inconsistent Host storage")
	}
	if !strings.Contains(err.Error(), "injected Host array write failure after mutation") ||
		!strings.Contains(err.Error(), "injected Host array write failure") {
		t.Fatalf("aggregate error does not expose both write and rollback failures: %v", err)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("physical Host storage reads/writes = %d/%d, want 1/2 (commit + one compensation)", storage.reads, storage.writes)
	}
	if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
		t.Fatalf("wrapper calls first read/write=%d/%d second=%d/%d; want first 1/2 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls = %d/%d, want 1/1", first.identityCalls, second.identityCalls)
	}
	if first.metadataCalls+second.metadataCalls != 1 {
		t.Fatalf("metadata calls = %d/%d, want one shared metadata snapshot", first.metadataCalls, second.metadataCalls)
	}
	// The failed rollback is deliberately non-mutating: the partial commit and
	// its updated metadata remain visible, and the error reports that risk.
	gotBounds, boundsErr := storage.value.ArrayBounds()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) ||
		!reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host bounds after failed rollback = %#v / %#v, %v; want %#v", gotBounds, storage.metadata.Bounds, boundsErr, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read partially committed Host element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host element %d after failed rollback = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackSuccess(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayDistinctAliasRollbackSuccess",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "distinct-wrapper-rollback-success-storage",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "host-long-declaration-v1",
		},
		// The initial commit mutates both the value and every declaration
		// metadata field before failing. The compensating write restores them.
		failAfterWrites: map[int]bool{1: true},
		metadataAfterWrite: map[int]runtime.ArrayArgumentMetadata{
			1: {
				ElementDefault: runtime.Long(99),
				Fixed: true,
				Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 3}},
				ElementTypeIdentity: "mutated-element-type",
				ObjectTypeName: "MutatedObject",
				ObjectTypeIdentity: "mutated-object-identity",
			},
			2: {
				ElementDefault: runtime.Long(0),
				Bounds: bounds,
				ElementTypeIdentity: "host-long-declaration-v1",
			},
		},
	}
	first := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}
	second := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayDistinctAliasRollbackSuccess", "ResizeThroughAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected initial Host write to fail after partial mutation")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 1 {
		t.Fatalf("primary failure input index = %d, want 1", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("rollback errors = %#v, want none after successful compensation", writeErr.RollbackErrors)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("successful compensating write must report consistent Host storage")
	}
	if !strings.Contains(err.Error(), "injected Host array write failure after mutation") {
		t.Fatalf("primary partial-write failure missing from error: %v", err)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("physical Host storage reads/writes = %d/%d, want 1/2", storage.reads, storage.writes)
	}
	if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
		t.Fatalf("wrapper calls first read/write=%d/%d second=%d/%d; want first 1/2 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls = %d/%d, want 1/1", first.identityCalls, second.identityCalls)
	}
	if first.metadataCalls+second.metadataCalls != 1 {
		t.Fatalf("metadata calls = %d/%d, want one shared metadata snapshot", first.metadataCalls, second.metadataCalls)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("restored Host array bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read restored Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("restored Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	wantMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: wantBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("restored Host array metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}

}


func TestHostProcedureSuccessfulReDimPreserveKeepsArrayDeclarationMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayMetadataAfterSuccessfulReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "successful-redim-metadata-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayMetadataAfterSuccessfulReDim", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke procedure with successful ReDim Preserve: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host value bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata after successful ReDim = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host arguments = %#v, want one array value", updated)
	}
	updatedBounds, updatedBoundsErr := updated[0].Value.ArrayBounds()
	if updatedBoundsErr != nil || !reflect.DeepEqual(updatedBounds, wantBounds) {
		t.Fatalf("updated argument bounds = %#v, %v; want %#v", updatedBounds, updatedBoundsErr, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}

	// A second call must be able to preflight the newly written declaration
	// metadata without observing a stale pre-ReDim snapshot.
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayMetadataAfterSuccessfulReDim", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("second invocation with resized Host array metadata: %v", err)
	}
	if storage.reads != 2 || storage.writes != 2 {
		t.Fatalf("Host reads/writes after second invocation = %d/%d, want 2/2", storage.reads, storage.writes)
	}
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata after second invocation = %#v, want %#v", storage.metadata, wantMetadata)
	}
}


func TestHostProcedureTypedArrayAliasesInvokeAndWriteBackOnce(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "HostTypedAlias" + kind,
				Kind: ast.StandardModule,
			}
			var typeRef *ast.TypeReference
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typeRef = &ast.TypeReference{Name: "Mode"}
				body = "second(1) = 2"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typeRef = udtType("Record")
				body = "second(1).Value = 77"
			}
			module.Declarations = append(module.Declarations, procedure("MutateAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typeRef, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typeRef, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			var identity string
			var elementDefault runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typeRef)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
					"Value": runtime.Long(0),
				})
			}
			if identity == "" {
				t.Fatal("typed array declaration identity is empty")
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "Enum" {
				initial, tagErr := runtime.Long(1).WithEnumType("Mode", identity)
				if tagErr != nil {
					t.Fatal(tagErr)
				}
				if err := value.SetArrayAt([]int64{0}, initial); err != nil {
					t.Fatal(err)
				}
			} else {
				initial := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
				if err := value.SetArrayAt([]int64{0}, initial); err != nil {
					t.Fatal(err)
				}
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-" + strings.ToLower(kind),
				value: value,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: elementDefault,
					Bounds: bounds,
					ElementTypeIdentity: identity,
				},
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}

			_, updated, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "MutateAlias", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if err != nil {
				t.Fatalf("invoke aliased %s array parameters: %v", kind, err)
			}
			if storage.reads != 1 || storage.writes != 1 {
				t.Fatalf("physical Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 1 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("wrapper reads/writes first=%d/%d second=%d/%d; want first 1/1 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.metadataCalls+second.metadataCalls != 1 || first.identityCalls != 1 || second.identityCalls != 1 {
				t.Fatalf("metadata/identity sampling = %d; identities=%d/%d, want 1 and 1/1", first.metadataCalls+second.metadataCalls, first.identityCalls, second.identityCalls)
			}
			if len(updated) != 2 {
				t.Fatalf("updated argument count = %d, want 2", len(updated))
			}
			updatedElement, err := updated[0].Value.ArrayAt([]int64{1})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "Enum" {
				name, gotIdentity, tagged := updatedElement.EnumType()
				number, numberErr := updatedElement.Int64()
				if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 2 {
					t.Fatalf("updated Enum element = %v (%q/%q/%v), %v; want Mode identity %q value 2", updatedElement, name, gotIdentity, tagged, numberErr, identity)
				}
			} else {
				name, nameErr := updatedElement.UserDefinedTypeName()
				gotIdentity, identityErr := updatedElement.UserDefinedTypeIdentity()
				field, fieldErr := updatedElement.Field("Value")
				number, numberErr := field.Int64()
				if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 77 {
					t.Fatalf("updated UDT element = %v, identity=%q/%v, field=%v/%v; want Record identity %q Value=77", updatedElement, gotIdentity, identityErr, field, numberErr, identity)
				}
			}
			if !reflect.DeepEqual(storage.metadata.Bounds, bounds) || storage.metadata.ElementTypeIdentity != identity {
				t.Fatalf("Host metadata changed unexpectedly: %#v", storage.metadata)
			}
		})
	}
}

func TestHostProcedureRejectsVariantAndTypedArrayAliasesBeforeRead(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "HostMixedAlias" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var elementDefault runtime.Variant
			var identity string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
			}
			module.Declarations = append(module.Declarations, procedure("RejectMixedAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "untyped", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef, IsArray: true},
				{Name: "typed", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "typed(0) = typed(0)"))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "mixed-alias-" + strings.ToLower(kind),
				value: value,
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: elementDefault, Bounds: bounds, ElementTypeIdentity: identity},
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "RejectMixedAliases", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("mixed Variant/%s aliases error = %v, want ErrUnsupportedArgument", kind, err)
			}
			if storage.reads != 0 || storage.writes != 0 || first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
				t.Fatalf("mixed aliases reached Host storage: physical reads/writes=%d/%d wrappers=%d/%d/%d/%d", storage.reads, storage.writes, first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.metadataCalls+second.metadataCalls != 1 {
				t.Fatalf("metadata samples = %d, want one shared preflight snapshot", first.metadataCalls+second.metadataCalls)
			}
		})
	}
}


func TestHostProcedureTypedArrayAliasRollsBackOnceAfterLaterScalarFailure(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedAliasRollback" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
				body = "second(1) = 2: marker = marker + 1"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
				body = "second(1).Value = 77: marker = marker + 1"
			}
			module.Declarations = append(module.Declarations, procedure("MutateThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			var identity string
			var elementDefault runtime.Variant
			var originalElement runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
				originalElement, err = runtime.Long(1).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
				originalElement = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{0}, originalElement); err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{1}, originalElement); err != nil {
				t.Fatal(err)
			}
			initialMetadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault.Clone(),
				Bounds: append([]runtime.ArrayBound(nil), bounds...),
				ElementTypeIdentity: identity,
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-rollback-" + strings.ToLower(kind),
				value: value,
				metadata: initialMetadata.Clone(),
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			markerFailure := errors.New("typed alias later marker write failed")
			events := make([]string, 0, 2)
			marker := &transactionalHostScalarReference{
				identity: "typed-alias-rollback-marker-" + strings.ToLower(kind),
				value: runtime.Long(5),
				failAt: map[int]error{1: markerFailure},
				events: &events,
				name: "marker",
			}

			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "MutateThenFail", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
				{Value: runtime.Empty(), Reference: marker},
			})
			if err == nil {
				t.Fatal("expected later scalar write failure")
			}
			var writeErr *HostArgumentWriteError
			if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 || !errors.Is(err, markerFailure) {
				t.Fatalf("write error = %#v, want marker failure at input 3: %v", writeErr, err)
			}
			if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
				t.Fatalf("successful alias rollback reported inconsistent storage: %#v", writeErr.RollbackErrors)
			}
			if storage.reads != 1 || storage.writes != 2 {
				t.Fatalf("physical array reads/writes = %d/%d, want 1/2 (one commit and one rollback)", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("alias wrapper calls first=%d/%d second=%d/%d, want first 1/2 second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.metadataCalls+second.metadataCalls != 1 || first.identityCalls != 1 || second.identityCalls != 1 {
				t.Fatalf("metadata/identity calls = %d; identity=%d/%d, want 1 and 1/1", first.metadataCalls+second.metadataCalls, first.identityCalls, second.identityCalls)
			}
			if !reflect.DeepEqual(storage.metadata, initialMetadata) {
				t.Fatalf("array declaration metadata after rollback = %#v, want %#v", storage.metadata, initialMetadata)
			}
			for index := int64(0); index <= 1; index++ {
				got, getErr := storage.value.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				if kind == "Enum" {
					name, gotIdentity, tagged := got.EnumType()
					number, numberErr := got.Int64()
					if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 1 {
						t.Fatalf("restored Enum element %d = %v (%q/%q/%v), %v; want original tagged value", index, got, name, gotIdentity, tagged, numberErr)
					}
				} else {
					name, nameErr := got.UserDefinedTypeName()
					gotIdentity, identityErr := got.UserDefinedTypeIdentity()
					field, fieldErr := got.Field("Value")
					number, numberErr := field.Int64()
					if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 11 {
						t.Fatalf("restored UDT element %d = %v identity=%q/%v field=%v/%v; want original Value=11", index, got, gotIdentity, identityErr, field, numberErr)
					}
				}
			}
			if got, _ := marker.value.Int64(); got != 5 || marker.writes != 2 {
				t.Fatalf("marker after rollback = %d, writes=%d; want original 5 and failed+compensating writes", got, marker.writes)
			}
		})
	}
}


func TestHostProcedureTypedArrayAliasReDimPreserveRollsBackAfterLaterFailure(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedAliasReDimRollback" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
				body = "ReDim Preserve second(-1 To 2): second(2) = 2: marker = marker + 1"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
				body = "ReDim Preserve second(-1 To 2): second(2).Value = 77: marker = marker + 1"
			}
			module.Declarations = append(module.Declarations, procedure("GrowThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			var identity string
			var elementDefault runtime.Variant
			var originalElement runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
				originalElement, err = runtime.Long(1).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
				originalElement = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
			}
			initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
			value, err := runtime.ArrayWithBounds(initialBounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{-1}, originalElement); err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{0}, originalElement); err != nil {
				t.Fatal(err)
			}
			initialMetadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault.Clone(),
				Bounds: append([]runtime.ArrayBound(nil), initialBounds...),
				ElementTypeIdentity: identity,
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-redim-rollback-" + strings.ToLower(kind),
				value: value,
				metadata: initialMetadata.Clone(),
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			markerFailure := errors.New("typed alias ReDim marker write failed")
			events := make([]string, 0, 2)
			marker := &transactionalHostScalarReference{
				identity: "typed-alias-redim-marker-" + strings.ToLower(kind),
				value: runtime.Long(5),
				failAt: map[int]error{1: markerFailure},
				events: &events,
				name: "marker",
			}

			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "GrowThenFail", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
				{Value: runtime.Empty(), Reference: marker},
			})
			if err == nil {
				t.Fatal("expected later scalar write failure after ReDim Preserve")
			}
			var writeErr *HostArgumentWriteError
			if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 || !errors.Is(err, markerFailure) {
				t.Fatalf("write error = %#v, want marker failure at input 3: %v", writeErr, err)
			}
			if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
				t.Fatalf("successful ReDim alias rollback reported inconsistent storage: %#v", writeErr.RollbackErrors)
			}
			if storage.reads != 1 || storage.writes != 2 {
				t.Fatalf("physical array reads/writes = %d/%d, want 1/2", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("alias wrapper calls first=%d/%d second=%d/%d, want first 1/2 second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if !reflect.DeepEqual(storage.metadata, initialMetadata) {
				t.Fatalf("metadata after ReDim rollback = %#v, want %#v", storage.metadata, initialMetadata)
			}
			gotBounds, boundsErr := storage.value.ArrayBounds()
			if boundsErr != nil || !reflect.DeepEqual(gotBounds, initialBounds) {
				t.Fatalf("bounds after ReDim rollback = %#v, %v; want %#v", gotBounds, boundsErr, initialBounds)
			}
			for _, index := range []int64{-1, 0} {
				got, getErr := storage.value.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				if kind == "Enum" {
					name, gotIdentity, tagged := got.EnumType()
					number, numberErr := got.Int64()
					if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 1 {
						t.Fatalf("restored Enum element %d = %v (%q/%q/%v), %v", index, got, name, gotIdentity, tagged, numberErr)
					}
				} else {
					name, nameErr := got.UserDefinedTypeName()
					gotIdentity, identityErr := got.UserDefinedTypeIdentity()
					field, fieldErr := got.Field("Value")
					number, numberErr := field.Int64()
					if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 11 {
						t.Fatalf("restored UDT element %d = %v identity=%q/%v field=%v/%v", index, got, gotIdentity, identityErr, field, numberErr)
					}
				}
			}
			if got, _ := marker.value.Int64(); got != 5 || marker.writes != 2 {
				t.Fatalf("marker after rollback = %d, writes=%d; want original 5 and failed+compensating writes", got, marker.writes)
			}
		})
	}
}


func TestHostProcedureLegacyWritePanicAttemptsCurrentLocationCompensation(t *testing.T) {
	const moduleName = "HostLegacyWritePanicCompensation"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("legacy Host write panicked after mutation")
	events := []string{}
	reference := &transactionalHostScalarReference{
		identity: "legacy-panic-location",
		name: "legacy",
		events: &events,
		value: runtime.Long(7),
		panicAt: map[int]any{1: panicCause},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected legacy Host Write panic to be converted to an error")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("invoke error %T, want *HostArgumentWriteError: %v", err, err)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(err, &panicErr) || !errors.Is(err, panicCause) {
		t.Fatalf("error chain does not preserve legacy Write panic: %v", err)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful best-effort compensation should leave no rollback errors: %#v", writeErr)
	}
	if reference.writes != 2 {
		t.Fatalf("Host Write calls = %d, want failed/panicking write plus compensation", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 7 {
		t.Fatalf("Host value after compensation = %d, want original 7", got)
	}
}


func TestHostProcedureHandledNestedVBARuntimeErrorCommitsFinalByRefValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostHandledNestedError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nErr.Raise 731, \"inner\", \"handled inner failure\""),
			procedure("HandleInnerFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "On Error Resume Next\nMutateThenRaise value\nvalue = value + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 1)
	reference := &transactionalHostScalarReference{
		identity: "handled-nested-error-value",
		name: "value",
		events: &events,
		value: runtime.Long(1),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "HandleInnerFailure", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("outer VBA procedure handled the inner error; Host invocation should succeed: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("Host ByRef value = %d, want 12 (inner mutation plus outer continuation)", got)
	}
	if reference.writes != 1 {
		t.Fatalf("Host write count = %d, want one outer-boundary write", reference.writes)
	}
}

func TestHostProcedureUnhandledNestedVBARuntimeErrorDoesNotWriteBackByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUnhandledNestedError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nErr.Raise 732, \"inner\", \"unhandled inner failure\""),
			procedure("ForwardFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "MutateThenRaise value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 1)
	reference := &transactionalHostScalarReference{
		identity: "unhandled-nested-error-value",
		name: "value",
		events: &events,
		value: runtime.Long(5),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "ForwardFailure", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("unhandled nested VBA error unexpectedly succeeded")
	}
	var writeErr *HostArgumentWriteError
	if errors.As(err, &writeErr) {
		t.Fatalf("VBA execution error was misclassified as Host write-back failure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("Host ByRef value = %d, want original 5 because outer Host call failed", got)
	}
	if reference.writes != 0 {
		t.Fatalf("Host write count = %d, want 0 when outer VBA invocation fails", reference.writes)
	}
}


type reentrantHostArgumentReference struct {
	value runtime.Variant
	onRead func() error
	writes int
}

func (r *reentrantHostArgumentReference) Read() (runtime.Variant, error) {
	if r.onRead != nil {
		if err := r.onRead(); err != nil {
			return runtime.Variant{}, err
		}
	}
	return r.value.Clone(), nil
}

func (r *reentrantHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostArgumentCallbackCannotReenterSameEvaluationContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostReentrancyGuard",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NoOp", ast.SubProcedure, nil, nil, ""),
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	var nestedErr error
	reference := &reentrantHostArgumentReference{value: runtime.Long(4)}
	reference.onRead = func() error {
		_, _, nestedErr = ctx.InvokePublicProcedureWithHostArguments(module.Name, "NoOp", nil)
		return nil
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("outer Host invocation failed: %v", err)
	}
	if !errors.Is(nestedErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("nested Host invocation error = %v, want ErrHostArgumentInvocationReentrant", nestedErr)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("outer Host value = %d, want 5", got)
	}
	if reference.writes != 1 {
		t.Fatalf("outer Host writes = %d, want 1", reference.writes)
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation guard remained active after outer call returned")
	}
}


type panicOnceOnReadHostArgumentReference struct {
	value runtime.Variant
	panicked bool
}

func (r *panicOnceOnReadHostArgumentReference) Read() (runtime.Variant, error) {
	if !r.panicked {
		r.panicked = true
		panic("one-shot Host Read panic")
	}
	return r.value.Clone(), nil
}

func (r *panicOnceOnReadHostArgumentReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	return nil
}

func TestHostInvocationReentrancyGuardResetsAfterHostCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostReentrancyPanicReset",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NoOp", ast.SubProcedure, nil, nil, ""),
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	reference := &panicOnceOnReadHostArgumentReference{value: runtime.Long(8)}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected Host Read callback panic")
			}
		}()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation guard remained active after callback panic")
	}
	if _, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "NoOp", nil); err != nil {
		t.Fatalf("subsequent Host invocation after panic failed: %v", err)
	}
}


func TestHostArgumentLocationRegistryCanonicalizesAliasesPerInvocation(t *testing.T) {
	registry := newHostArgumentLocationRegistry(4)
	first := &transactionalHostScalarReference{identity: "shared-location"}
	second := &transactionalHostScalarReference{identity: "shared-location"}
	unidentifiedA := &transactionalHostScalarReference{}
	unidentifiedB := &transactionalHostScalarReference{}

	firstLocation := registry.register(0, "shared-location", first)
	aliasLocation := registry.register(1, "shared-location", second)
	unidentifiedLocationA := registry.register(2, "", unidentifiedA)
	unidentifiedLocationB := registry.register(3, "", unidentifiedB)

	if firstLocation != aliasLocation {
		t.Fatal("wrappers with the same non-empty identity did not resolve to one canonical location")
	}
	if firstLocation.key != "identity:shared-location" || firstLocation.reference != first {
		t.Fatalf("canonical location = %#v; want first wrapper and stable identity key", firstLocation)
	}
	if !reflect.DeepEqual(firstLocation.inputIndexes, []int{0, 1}) {
		t.Fatalf("canonical location input indexes = %#v, want [0 1]", firstLocation.inputIndexes)
	}
	if unidentifiedLocationA == unidentifiedLocationB {
		t.Fatal("references without an identity must not be assumed to alias")
	}
	if unidentifiedLocationA.key == unidentifiedLocationB.key {
		t.Fatalf("unidentified location keys collided: %q", unidentifiedLocationA.key)
	}
	if registry.forInput(1) != firstLocation || registry.forInput(3) != unidentifiedLocationB {
		t.Fatal("input-to-location lookup did not preserve canonical grouping")
	}
	if len(registry.locations) != 3 {
		t.Fatalf("unique location count = %d, want 3", len(registry.locations))
	}
}

func TestHostArgumentLocationRegistryDoesNotLeakIdentityAcrossInvocations(t *testing.T) {
	firstInvocation := newHostArgumentLocationRegistry(1)
	secondInvocation := newHostArgumentLocationRegistry(1)
	first := &transactionalHostScalarReference{identity: "reused-token"}
	second := &transactionalHostScalarReference{identity: "reused-token"}

	firstLocation := firstInvocation.register(0, "reused-token", first)
	secondLocation := secondInvocation.register(0, "reused-token", second)
	if firstLocation == secondLocation {
		t.Fatal("separate invocations unexpectedly share a location registry entry")
	}
	if firstLocation.reference != first || secondLocation.reference != second {
		t.Fatal("invocation-local canonical references were mixed")
	}
}

type snapshotIdentityReference struct {
	identity string
	calls int
}

func (r *snapshotIdentityReference) Read() (runtime.Variant, error) { return runtime.Long(1), nil }
func (r *snapshotIdentityReference) Write(runtime.Variant) error { return nil }
func (r *snapshotIdentityReference) ArgumentReferenceIdentity() string {
	r.calls++
	return r.identity
}

func TestSnapshotHostArgumentLocationsSamplesEachByRefIdentityOnce(t *testing.T) {
	first := &snapshotIdentityReference{identity: "shared"}
	second := &snapshotIdentityReference{identity: "shared"}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	}
	identities, _, registry, err := snapshotHostArgumentLocations(parameters, supplied, []int{0, 1})
	if err != nil {
		t.Fatalf("snapshot locations: %v", err)
	}
	if identities[0] != "shared" || identities[1] != "shared" {
		t.Fatalf("identities = %#v, want both shared", identities)
	}
	if first.calls != 1 || second.calls != 1 {
		t.Fatalf("identity callback counts = %d/%d, want 1/1", first.calls, second.calls)
	}
	if registry.forInput(0) != registry.forInput(1) {
		t.Fatal("equal stable identities did not resolve to one invocation location")
	}
	if len(registry.locations) != 1 {
		t.Fatalf("unique location count = %d, want 1", len(registry.locations))
	}
}

func TestSnapshotHostArgumentLocationsRejectsNilByRefReference(t *testing.T) {
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	var typedNil *snapshotIdentityReference

	tests := []struct {
		name      string
		reference runtime.ArgumentReference
	}{
		{name: "nil interface"},
		{name: "typed nil pointer", reference: typedNil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, err := snapshotHostArgumentLocations(
				parameters,
				[]HostCallArgument{{Value: runtime.Empty(), Reference: test.reference}},
				[]int{0},
			)
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
			}
		})
	}
}


type atomicHostTransactionReference struct {
	coordinator runtime.HostArgumentTransactionCoordinator
	domain string
	location runtime.HostArgumentTransactionLocation
}

func (r *atomicHostTransactionReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), errors.New("legacy Read must not be used by transactional invocation")
}
func (r *atomicHostTransactionReference) Write(runtime.Variant) error {
	return errors.New("legacy Write must not be used by transactional invocation")
}
func (r *atomicHostTransactionReference) ArgumentReferenceIdentity() string {
	return r.location.Identity
}
func (r *atomicHostTransactionReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: r.coordinator.Identity(),
		DomainIdentity: r.domain,
		Location: r.location,
	}, nil
}

type atomicHostTransactionCoordinator struct {
	commitMu sync.Mutex
	values map[string]runtime.Variant
	versions map[string]uint64
	beforeCommit func()
	arrayValues map[string]runtime.Variant
	arrayMetadata map[string]runtime.ArrayArgumentMetadata
	commitErr error
	beginErr error
	panicBeginAfterAllocation bool
	orphanedBeginResources int
	returnTransactionOnBeginError bool
	panicCommit bool
	panicReadCause error
	panicStageCause error
	panicReadArrayCause error
	panicStageArrayCause error
	panicCommitCause error
	panicRollbackCause error
	panicCloseCause error
	readErr error
	stageErr error
	stageErrAt int
	stageCalls int
	stageArrayCalls int
	stagePanicAt int
	stageMutateBeforeFailure bool
	stageArrayMutateBeforeFailure bool
	lastTransaction *atomicHostTransaction
	rollbackErr error
	rollbackPreserveStagingOnFailure bool
	closeErr error
	closeErrs []error
	readArrayErr error
	stageArrayErr error
	panicReadArray bool
	panicStageArray bool
	panicRollback bool
	panicClose bool
	contextValues []any
	cancelAfterStage context.CancelFunc
	rollbackContextErr error
	beginCalls int
	commitCalls int
	rollbackCalls int
	closeCalls int
	lastLocations []string
	lastHandles []any
	operationCalls int
	lastOperation runtime.HostArgumentTransactionOperation
}

type hostTransactionContextKey struct{}

func (c *atomicHostTransactionCoordinator) Identity() string { return "atomic-host-coordinator" }
func (c *atomicHostTransactionCoordinator) BeginOperation(ctx context.Context, domain string, operation runtime.HostArgumentTransactionOperation, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.operationCalls++
	operation.Metadata = append([]byte(nil), operation.Metadata...)
	c.lastOperation = operation
	return c.Begin(ctx, domain, locations)
}

func (c *atomicHostTransactionCoordinator) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	if domain != "workbook-1" { return nil, fmt.Errorf("unexpected domain %q", domain) }
	c.contextValues = append(c.contextValues, ctx.Value(hostTransactionContextKey{}))
	c.beginCalls++
	if c.versions == nil { c.versions = make(map[string]uint64) }
	staged := make(map[string]runtime.Variant)
	allowed := make(map[string]bool)
	c.lastLocations = c.lastLocations[:0]
	c.lastHandles = c.lastHandles[:0]
	for _, location := range locations {
		allowed[location.Identity] = true
		c.lastLocations = append(c.lastLocations, location.Identity)
		c.lastHandles = append(c.lastHandles, location.Handle)
	}
	snapshotVersions := make(map[string]uint64, len(allowed))
	snapshotValues := make(map[string]runtime.Variant, len(allowed))
	snapshotArrays := make(map[string]runtime.Variant, len(allowed))
	snapshotMetadata := make(map[string]runtime.ArrayArgumentMetadata, len(allowed))
	for identity := range allowed {
		snapshotVersions[identity] = c.versions[identity]
		if value, ok := c.values[identity]; ok { snapshotValues[identity] = value.Clone() }
		if value, ok := c.arrayValues[identity]; ok { snapshotArrays[identity] = value.Clone() }
		if metadata, ok := c.arrayMetadata[identity]; ok { snapshotMetadata[identity] = metadata.Clone() }
	}
	tx := &atomicHostTransaction{owner:c, allowed:allowed, staged:staged, stagedArrays:make(map[string]runtime.Variant), stagedArrayMetadata:make(map[string]runtime.ArrayArgumentMetadata), snapshotVersions:snapshotVersions, snapshotValues:snapshotValues, snapshotArrays:snapshotArrays, snapshotMetadata:snapshotMetadata}
	c.lastTransaction = tx
	if c.panicBeginAfterAllocation {
		// Simulate adapter-owned partial resources whose transaction handle
		// cannot be returned because Begin panics.
		c.orphanedBeginResources++
		panic("Begin panicked after allocating resources")
	}
	if c.beginErr != nil {
		if c.returnTransactionOnBeginError {
			return tx, c.beginErr
		}
		return nil, c.beginErr
	}
	return tx, nil
}

type atomicHostTransaction struct {
	owner *atomicHostTransactionCoordinator
	snapshotVersions map[string]uint64
	snapshotValues map[string]runtime.Variant
	snapshotArrays map[string]runtime.Variant
	snapshotMetadata map[string]runtime.ArrayArgumentMetadata
	allowed map[string]bool
	staged map[string]runtime.Variant
	stagedArrays map[string]runtime.Variant
	stagedArrayMetadata map[string]runtime.ArrayArgumentMetadata
}

func (tx *atomicHostTransaction) Read(ctx context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	tx.owner.contextValues = append(tx.owner.contextValues, ctx.Value(hostTransactionContextKey{}))
	if tx.owner.panicReadCause != nil { panic(tx.owner.panicReadCause) }
	if tx.owner.readErr != nil { return runtime.Variant{}, tx.owner.readErr }
	if !tx.allowed[location.Identity] { return runtime.Variant{}, fmt.Errorf("undeclared location %q", location.Identity) }
	if value, ok := tx.staged[location.Identity]; ok { return value.Clone(), nil }
	if value, ok := tx.snapshotValues[location.Identity]; ok { return value.Clone(), nil }
	return runtime.Variant{}, nil
}
func (tx *atomicHostTransaction) Stage(ctx context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	tx.owner.contextValues = append(tx.owner.contextValues, ctx.Value(hostTransactionContextKey{}))
	tx.owner.stageCalls++
	if !tx.allowed[location.Identity] { return fmt.Errorf("undeclared location %q", location.Identity) }
	failAt := tx.owner.stageErr != nil && (tx.owner.stageErrAt == 0 || tx.owner.stageCalls == tx.owner.stageErrAt)
	panicAt := tx.owner.panicStageCause != nil && (tx.owner.stagePanicAt == 0 || tx.owner.stageCalls == tx.owner.stagePanicAt)
	if tx.owner.stageMutateBeforeFailure && (failAt || panicAt) {
		tx.staged[location.Identity] = value.Clone()
	}
	if panicAt { panic(tx.owner.panicStageCause) }
	if failAt { return tx.owner.stageErr }
	tx.staged[location.Identity] = value.Clone()
	if tx.owner.cancelAfterStage != nil { tx.owner.cancelAfterStage(); tx.owner.cancelAfterStage = nil }
	return nil
}
func (tx *atomicHostTransaction) ReadArray(_ context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, runtime.ArrayArgumentMetadata, error) {
	if tx.owner.panicReadArrayCause != nil { panic(tx.owner.panicReadArrayCause) }
	if tx.owner.panicReadArray { panic("read array exploded") }
	if !tx.allowed[location.Identity] { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("undeclared location %q", location.Identity) }
	if tx.owner.readArrayErr != nil { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, tx.owner.readArrayErr }
	if value, ok := tx.stagedArrays[location.Identity]; ok {
		return value.Clone(), tx.stagedArrayMetadata[location.Identity].Clone(), nil
	}
	value, valueOK := tx.snapshotArrays[location.Identity]
	metadata, metadataOK := tx.snapshotMetadata[location.Identity]
	if !valueOK { value = runtime.Empty() }
	if !metadataOK { metadata = runtime.ArrayArgumentMetadata{} }
	return value.Clone(), metadata.Clone(), nil
}
func (tx *atomicHostTransaction) StageArray(_ context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) error {
	tx.owner.stageArrayCalls++
	if !tx.allowed[location.Identity] { return fmt.Errorf("undeclared location %q", location.Identity) }
	if tx.owner.stageArrayMutateBeforeFailure &&
		(tx.owner.stageArrayErr != nil || tx.owner.panicStageArrayCause != nil || tx.owner.panicStageArray) {
		tx.stagedArrays[location.Identity] = value.Clone()
		tx.stagedArrayMetadata[location.Identity] = metadata.Clone()
	}
	if tx.owner.panicStageArrayCause != nil { panic(tx.owner.panicStageArrayCause) }
	if tx.owner.panicStageArray { panic("stage array exploded") }
	if tx.owner.stageArrayErr != nil { return tx.owner.stageArrayErr }
	tx.stagedArrays[location.Identity] = value.Clone()
	tx.stagedArrayMetadata[location.Identity] = metadata.Clone()
	return nil
}
func (tx *atomicHostTransaction) Commit(ctx context.Context) error {
	tx.owner.commitMu.Lock()
	defer tx.owner.commitMu.Unlock()
	tx.owner.contextValues = append(tx.owner.contextValues, ctx.Value(hostTransactionContextKey{}))
	tx.owner.commitCalls++
	if tx.owner.panicCommitCause != nil { panic(tx.owner.panicCommitCause) }
	if tx.owner.panicCommit { panic("commit exploded") }
	if tx.owner.beforeCommit != nil { tx.owner.beforeCommit(); tx.owner.beforeCommit = nil }
	if err := ctx.Err(); err != nil { return err }
	if tx.owner.commitErr != nil { return tx.owner.commitErr }
	for identity := range tx.allowed {
		if tx.owner.versions[identity] != tx.snapshotVersions[identity] {
			return fmt.Errorf("%w at %q: snapshot version %d, current version %d", runtime.ErrHostArgumentTransactionConflict, identity, tx.snapshotVersions[identity], tx.owner.versions[identity])
		}
	}
	for identity, value := range tx.staged { tx.owner.values[identity] = value.Clone(); tx.owner.versions[identity]++ }
	for identity, value := range tx.stagedArrays { tx.owner.arrayValues[identity] = value.Clone(); tx.owner.arrayMetadata[identity] = tx.stagedArrayMetadata[identity].Clone(); tx.owner.versions[identity]++ }
	return nil
}
func (tx *atomicHostTransaction) Rollback(ctx context.Context) error {
	tx.owner.rollbackCalls++
	if tx.owner.panicRollbackCause != nil { panic(tx.owner.panicRollbackCause) }
	if tx.owner.panicRollback { panic("rollback exploded") }
	tx.owner.rollbackContextErr = ctx.Err()
	if tx.owner.rollbackErr != nil && tx.owner.rollbackPreserveStagingOnFailure {
		return tx.owner.rollbackErr
	}
	tx.staged = make(map[string]runtime.Variant)
	tx.stagedArrays = make(map[string]runtime.Variant)
	tx.stagedArrayMetadata = make(map[string]runtime.ArrayArgumentMetadata)
	return tx.owner.rollbackErr
}
func (tx *atomicHostTransaction) Close() error {
	tx.owner.closeCalls++
	if tx.owner.panicCloseCause != nil { panic(tx.owner.panicCloseCause) }
	if tx.owner.panicClose { panic("close exploded") }
	if tx.owner.closeCalls <= len(tx.owner.closeErrs) {
		return tx.owner.closeErrs[tx.owner.closeCalls-1]
	}
	return tx.owner.closeErr
}

type atomicHostTransactionLeaseReference struct {
	*atomicHostTransactionReference
	acquireCalls int
	releaseCalls int
}

func (r *atomicHostTransactionLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.acquireCalls++
	return func() error {
		r.releaseCalls++
		return nil
	}, nil
}

func TestHostProcedureCoordinatorTransactionDoesNotAcquireDuplicateHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAtomicTransactionOwnsIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionLeaseReference{
		atomicHostTransactionReference: &atomicHostTransactionReference{
			coordinator: coordinator,
			domain: "workbook-1",
			location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
		},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicTransactionOwnsIsolation", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke transaction: %v", err)
	}
	if reference.acquireCalls != 0 || reference.releaseCalls != 0 {
		t.Fatalf("independent lease lifecycle = %d/%d, want 0/0 when coordinator transaction owns isolation", reference.acquireCalls, reference.releaseCalls)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("coordinator lifecycle begin/commit/close = %d/%d/%d, want 1/1/1", coordinator.beginCalls, coordinator.commitCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("committed Host value = %d, want 11", got)
	}
}

func TestAtomicHostTransactionsWithOverlappingLocationsRejectStaleCommit(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	firstRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil { t.Fatal(err) }
	secondRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil { t.Fatal(err) }
	first, second := firstRaw.(*atomicHostTransaction), secondRaw.(*atomicHostTransaction)
	if err := first.Stage(context.Background(), location, runtime.Long(11)); err != nil { t.Fatal(err) }
	if err := second.Stage(context.Background(), location, runtime.Long(12)); err != nil { t.Fatal(err) }
	if err := first.Commit(context.Background()); err != nil { t.Fatalf("first Commit: %v", err) }
	if err := second.Commit(context.Background()); err == nil || !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("second Commit error = %v, want stale snapshot conflict", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("final Host value = %d, want first committed value 11", got)
	}
	if coordinator.versions["cell-A1"] != 2 {
		t.Fatalf("final version = %d, want 2", coordinator.versions["cell-A1"])
	}
}

func TestAtomicHostTransactionsWithDisjointLocationsCanBothCommit(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B2": runtime.Long(20)},
		versions: map[string]uint64{"cell-A1": 1, "cell-B2": 4},
	}
	firstLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	secondLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "opaque:cell-B2"}
	firstRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{firstLocation})
	if err != nil { t.Fatal(err) }
	secondRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{secondLocation})
	if err != nil { t.Fatal(err) }
	first, second := firstRaw.(*atomicHostTransaction), secondRaw.(*atomicHostTransaction)
	if err := first.Stage(context.Background(), firstLocation, runtime.Long(11)); err != nil { t.Fatal(err) }
	if err := second.Stage(context.Background(), secondLocation, runtime.Long(21)); err != nil { t.Fatal(err) }
	if err := first.Commit(context.Background()); err != nil { t.Fatalf("first Commit: %v", err) }
	if err := second.Commit(context.Background()); err != nil { t.Fatalf("second Commit should not conflict on disjoint location: %v", err) }
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 { t.Fatalf("cell-A1 = %d, want 11", got) }
	if got, _ := coordinator.values["cell-B2"].Int64(); got != 21 { t.Fatalf("cell-B2 = %d, want 21", got) }
	if coordinator.versions["cell-A1"] != 2 || coordinator.versions["cell-B2"] != 5 {
		t.Fatalf("versions = A1:%d B2:%d, want A1:2 B2:5", coordinator.versions["cell-A1"], coordinator.versions["cell-B2"])
	}
}

func TestAtomicHostTransactionUsesBeginSnapshotAndReadYourWrites(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil { t.Fatal(err) }
	tx := raw.(*atomicHostTransaction)
	coordinator.values["cell-A1"] = runtime.Long(99)
	coordinator.versions["cell-A1"]++
	got, err := tx.Read(context.Background(), location)
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 10 { t.Fatalf("snapshot Read = %v, want 10", got) }
	if err := tx.Stage(context.Background(), location, runtime.Long(11)); err != nil { t.Fatal(err) }
	got, err = tx.Read(context.Background(), location)
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 11 { t.Fatalf("read-your-writes = %v, want 11", got) }
}

func TestAtomicHostTransactionConflictDoesNotPartiallyPublishScalarAndArray(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"scalar": runtime.Long(1)},
		arrayValues: map[string]runtime.Variant{"array": array.Clone()},
		arrayMetadata: map[string]runtime.ArrayArgumentMetadata{"array": metadata.Clone()},
		versions: map[string]uint64{"scalar": 1, "array": 1},
	}
	locations := []runtime.HostArgumentTransactionLocation{
		{Identity: "scalar", Handle: "scalar-handle"},
		{Identity: "array", Handle: "array-handle"},
	}
	raw, err := coordinator.Begin(context.Background(), "workbook-1", locations)
	if err != nil { t.Fatal(err) }
	tx := raw.(*atomicHostTransaction)
	if err := tx.Stage(context.Background(), locations[0], runtime.Long(2)); err != nil { t.Fatal(err) }
	changedArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 2}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := changedArray.SetArrayAt([]int64{-1}, runtime.Long(88)); err != nil { t.Fatal(err) }
	changedMetadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 2}}}
	if err := tx.StageArray(context.Background(), locations[1], changedArray, changedMetadata); err != nil { t.Fatal(err) }
	coordinator.values["scalar"] = runtime.Long(50)
	coordinator.versions["scalar"]++
	if err := tx.Commit(context.Background()); err == nil || !strings.Contains(err.Error(), "transaction conflict") {
		t.Fatalf("Commit error = %v, want conflict", err)
	}
	if got, _ := coordinator.values["scalar"].Int64(); got != 50 { t.Fatalf("scalar = %d, want competing value 50", got) }
	gotBounds, err := coordinator.arrayValues["array"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	if !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("array bounds = %#v, want original %#v", gotBounds, wantBounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array"].Bounds, wantBounds) {
		t.Fatalf("array metadata bounds = %#v, want original %#v", coordinator.arrayMetadata["array"].Bounds, wantBounds)
	}
	value, err := coordinator.arrayValues["array"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if number, _ := value.Int64(); number != 7 { t.Fatalf("array value = %v, want original 7", value) }
}

func TestHostProcedureRejectsCommitWhenHostLocationChangesAfterSnapshot(t *testing.T) {
	const moduleName = "HostAtomicTransactionVersionConflict"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B2": runtime.Long(20)},
		versions: map[string]uint64{"cell-A1": 1, "cell-B2": 1},
	}
	coordinator.beforeCommit = func() {
		// Simulate a competing Host writer after Begin captured its snapshot.
		coordinator.values["cell-B2"] = runtime.Long(99)
		coordinator.versions["cell-B2"]++
	}
	first := &atomicHostTransactionReference{
		coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	second := &atomicHostTransactionReference{
		coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "opaque:cell-B2"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "IncrementBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "transaction conflict") {
		t.Fatalf("invoke error = %v, want transaction conflict", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || outcome.CommitOutcomeUnknown || outcome.CommitError == nil ||
		!errors.Is(outcome.CommitError, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("conflict outcome = %#v, want definite CommitFailed conflict", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("conflict cleanup outcome = %#v, want no rollback after Commit attempt and successful Close", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("unconflicted Host value = %d, want unchanged 10 (no partial commit)", got)
	}
	if got, _ := coordinator.values["cell-B2"].Int64(); got != 99 {
		t.Fatalf("conflicting Host value = %d, want competing writer value 99", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1 (no rollback after a Commit attempt)",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedurePreservesCommittedHostValuesWhenCloseFails(t *testing.T) {
	const moduleName = "HostTransactionCloseAfterCommitFailure"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	closeErr := errors.New("transaction close failed after commit")
	retryErr := errors.New("transaction close retry still busy")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		closeErrs: []error{closeErr, retryErr},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, closeErr) { t.Fatalf("invoke error = %v, want Close error", err) }
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitted || !outcome.CommitAttempted || !outcome.CommitSucceeded || outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want committed state despite Close failure", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeErr) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and recorded Close failure", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want committed value 41 despite Close failure", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}

	// The failed Close is transferred to EvaluationContext. Repeated retries
	// must eventually release the same handle without changing the committed
	// publication outcome or attempting Commit/Rollback again.
	if err := evaluation.Close(); !errors.Is(err, retryErr) {
		t.Fatalf("first EvaluationContext.Close retry = %v, want retained cleanup failure", err)
	}
	if evaluation.closed || len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("failed cleanup retry state: closed=%v pending transactions=%d, want false/1", evaluation.closed, len(evaluation.pendingTransactionCleanup))
	}
	if coordinator.closeCalls != 2 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 {
		t.Fatalf("lifecycle after failed cleanup retry = Close/Commit/Rollback %d/%d/%d, want 2/1/0", coordinator.closeCalls, coordinator.commitCalls, coordinator.rollbackCalls)
	}

	if err := evaluation.Close(); err != nil {
		t.Fatalf("second EvaluationContext.Close retry should release retained handle: %v", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 3 {
		t.Fatalf("lifecycle after successful retry = %d/%d/%d/%d, want 1/1/0/3", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value after cleanup retry = %d, want committed value 41", got)
	}
	if !evaluation.closed || len(evaluation.pendingTransactionCleanup) != 0 {
		t.Fatalf("context cleanup state: closed=%v pending transactions=%d, want true/0", evaluation.closed, len(evaluation.pendingTransactionCleanup))
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitted || transactionErr.Outcome.CloseSucceeded || !errors.Is(transactionErr.Outcome.CloseError, closeErr) {
		t.Fatalf("original invocation outcome changed after cleanup retries: %#v", transactionErr.Outcome)
	}
}

func TestHostArgumentTransactionScopeRejectsAccessAfterClose(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(1)},
		arrayValues: make(map[string]runtime.Variant),
		arrayMetadata: make(map[string]runtime.ArrayArgumentMetadata),
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		allowed: map[string]bool{"cell-A1": true},
		staged: make(map[string]runtime.Variant),
		stagedArrays: make(map[string]runtime.Variant),
		stagedArrayMetadata: make(map[string]runtime.ArrayArgumentMetadata),
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1", Handle: "opaque:cell-A1"}},
	}
	if err := scope.close(); err != nil { t.Fatalf("close: %v", err) }
	if _, err := scope.read(0); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Read after Close error = %v, want invalid-state error", err)
	}
	if _, _, err := scope.readArray(0); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("ReadArray after Close error = %v, want invalid-state error", err)
	}
	if err := scope.stage(0, runtime.Long(2)); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Stage after Close error = %v, want invalid-state error", err)
	}
	if err := scope.stageArray(0, runtime.Long(2), runtime.ArrayArgumentMetadata{}); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("StageArray after Close error = %v, want invalid-state error", err)
	}
	if len(tx.staged) != 0 || len(tx.stagedArrays) != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("post-close adapter mutation: staged=%v stagedArrays=%v closeCalls=%d", tx.staged, tx.stagedArrays, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionScopeEnforcesTerminalStateTransitions(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{values: map[string]runtime.Variant{"cell-A1": runtime.Long(1)}}
	tx := &atomicHostTransaction{owner: coordinator, allowed: map[string]bool{"cell-A1": true}, staged: make(map[string]runtime.Variant), stagedArrays: make(map[string]runtime.Variant), stagedArrayMetadata: make(map[string]runtime.ArrayArgumentMetadata)}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1", Handle: "opaque:cell-A1"}},
	}
	if err := scope.rollback(); err != nil { t.Fatalf("first rollback: %v", err) }
	if err := scope.rollback(); err != nil { t.Fatalf("repeated rollback should be idempotent: %v", err) }
	if coordinator.rollbackCalls != 1 { t.Fatalf("rollback calls = %d, want 1", coordinator.rollbackCalls) }
	if err := scope.commit(); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Commit after Rollback error = %v, want invalid-state error", err)
	}
	if err := scope.close(); err != nil { t.Fatalf("first Close: %v", err) }
	if err := scope.close(); err != nil { t.Fatalf("repeated Close should be idempotent: %v", err) }
	if coordinator.closeCalls != 1 { t.Fatalf("Close calls = %d, want 1", coordinator.closeCalls) }

	closedScope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: tx}
	if err := closedScope.close(); err != nil { t.Fatalf("close active scope: %v", err) }
	if err := closedScope.commit(); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Commit after Close error = %v, want invalid-state error", err)
	}
}

func TestHostProcedureClosesPartiallyInitializedTransactionWhenBeginReturnsError(t *testing.T) {
	const moduleName = "HostAtomicBeginPartialFailure"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	beginErr := errors.New("begin initialization failed")
	partialCloseErr := errors.New("partial transaction Close failed")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(12)},
		beginErr: beginErr,
		returnTransactionOnBeginError: true,
		closeErrs: []error{partialCloseErr, nil},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginErr) {
		t.Fatalf("Begin error = %v, want wrapped original error", err)
	}
	if coordinator.beginCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("partial Begin lifecycle begin/rollback/close = %d/%d/%d, want 1/0/1", coordinator.beginCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !errors.Is(err, partialCloseErr) {
		t.Fatalf("Begin error chain = %v, want partial-handle Close failure", err)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want 1", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want unchanged 12", got)
	}
	if closeErr := evaluation.Close(); closeErr != nil {
		t.Fatalf("context Close should retry partial Begin handle cleanup: %v", closeErr)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("partial transaction Close calls = %d, want failed initial Close plus successful context retry", coordinator.closeCalls)
	}
}

type panicOnceCloseHostTransaction struct {
	runtime.HostArgumentTransaction
	panicCause error
	panicked   bool
}

func (tx *panicOnceCloseHostTransaction) Close() error {
	if !tx.panicked {
		tx.panicked = true
		panic(tx.panicCause)
	}
	return tx.HostArgumentTransaction.Close()
}

type partialBeginPanicCloseCoordinator struct {
	*atomicHostTransactionCoordinator
	panicCause error
}

func (c *partialBeginPanicCloseCoordinator) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	tx, err := c.atomicHostTransactionCoordinator.Begin(ctx, domain, locations)
	if tx == nil {
		return nil, err
	}
	return &panicOnceCloseHostTransaction{
		HostArgumentTransaction: tx,
		panicCause:              c.panicCause,
	}, err
}

func TestHostProcedureRetainsPartiallyInitializedTransactionWhenClosePanics(t *testing.T) {
	const moduleName = "HostAtomicBeginPartialClosePanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	beginErr := errors.New("partial Begin initialization failed")
	closePanic := errors.New("partial Begin Close panic")
	retryCloseErr := errors.New("partial Begin Close retry failed")
	base := &atomicHostTransactionCoordinator{
		values:                        map[string]runtime.Variant{"cell-A1": runtime.Long(41)},
		beginErr:                      beginErr,
		returnTransactionOnBeginError: true,
		// The wrapper panics on its first Close attempt without delegating, so
		// the underlying coordinator only observes the teardown retries.
		closeErrs: []error{retryCloseErr, nil},
	}
	coordinator := &partialBeginPanicCloseCoordinator{
		atomicHostTransactionCoordinator: base,
		panicCause:                       closePanic,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain:      "workbook-1",
		location: runtime.HostArgumentTransactionLocation{
			Identity: "cell-A1",
			Handle:   "opaque:cell-A1",
		},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginErr) {
		t.Fatalf("invocation error = %v, want original Begin error", err)
	}
	if !errors.Is(err, closePanic) {
		t.Fatalf("invocation error = %v, want Close panic cause", err)
	}
	if base.beginCalls != 1 || base.rollbackCalls != 0 || base.closeCalls != 0 {
		t.Fatalf("Begin/Rollback/Close = %d/%d/%d, want 1/0/0 because the wrapper panics before delegating Close",
			base.beginCalls, base.rollbackCalls, base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want 1", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := base.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want unchanged 41", got)
	}
	if err := evaluation.Close(); !errors.Is(err, retryCloseErr) {
		t.Fatalf("first context teardown retry = %v, want retained-handle Close error", err)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 || evaluation.closed {
		t.Fatalf("failed retry must retain the partial handle: pending=%d closed=%v", len(evaluation.pendingTransactionCleanup), evaluation.closed)
	}
	if base.closeCalls != 1 {
		t.Fatalf("Close calls after failed teardown retry = %d, want 1", base.closeCalls)
	}
	if err := evaluation.Close(); err != nil {
		t.Fatalf("second context teardown retry: %v", err)
	}
	if base.closeCalls != 2 {
		t.Fatalf("Close calls after successful teardown retry = %d, want 2", base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 0 || !evaluation.closed {
		t.Fatalf("successful retry did not discharge cleanup: pending=%d closed=%v", len(evaluation.pendingTransactionCleanup), evaluation.closed)
	}
	if base.beginCalls != 1 || base.rollbackCalls != 0 {
		t.Fatalf("cleanup retries repeated Begin/Rollback: %d/%d, want 1/0", base.beginCalls, base.rollbackCalls)
	}
}

func TestHostProcedureUsesOneAtomicTransactionForAllScalarByRefArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostAtomicScalarTransaction",
		Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name:"first", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
				{Name:"second", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{
		"cell-A1":runtime.Long(1), "cell-B1":runtime.Long(2),
	}}
	makeReference := func(identity string) *atomicHostTransactionReference {
		return &atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:identity, Handle:"opaque:"+identity},
		}
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicScalarTransaction", "Mutate", []HostCallArgument{
		{Value:runtime.Empty(), Reference:makeReference("cell-A1")},
		{Value:runtime.Empty(), Reference:makeReference("cell-B1")},
	})
	if err != nil { t.Fatalf("invoke transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !reflect.DeepEqual(coordinator.lastLocations, []string{"cell-A1","cell-B1"}) {
		t.Fatalf("transaction locations = %#v", coordinator.lastLocations)
	}
	if got,_ := coordinator.values["cell-A1"].Int64(); got != 11 { t.Fatalf("A1 = %d, want 11", got) }
	if got,_ := coordinator.values["cell-B1"].Int64(); got != 22 { t.Fatalf("B1 = %d, want 22", got) }
	if got,_ := updated[0].Value.Int64(); got != 11 { t.Fatalf("updated first = %d, want 11", got) }
	if got,_ := updated[1].Value.Int64(); got != 22 { t.Fatalf("updated second = %d, want 22", got) }
}

func TestHostProcedureRollsBackAtomicTransactionWhenVBAExecutionFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostAtomicTransactionRollback",
		Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("MutateThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1: value = value / 0"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{"cell-A1":runtime.Long(7)}}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicTransactionRollback", "MutateThenFail", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err == nil { t.Fatal("expected VBA execution failure") }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got,_ := coordinator.values["cell-A1"].Int64(); got != 7 { t.Fatalf("Host value after rollback = %d, want 7", got) }
}


func TestHostProcedureClosesAtomicTransactionAfterFailedCommitWithoutRollback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostAtomicCommitFailure",
		Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	commitFailure := errors.New("atomic commit rejected")
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(9)},
		commitErr:commitFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicCommitFailure", "Mutate", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, commitFailure) { t.Fatalf("commit error = %v, want %v", err, commitFailure) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d; failed Commit is terminal and must not be followed by Rollback", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got,_ := coordinator.values["cell-A1"].Int64(); got != 9 { t.Fatalf("Host value after failed commit = %d, want 9", got) }
}


var _ runtime.HostArgumentArrayTransaction = (*atomicHostTransaction)(nil)

type atomicHostArrayTransactionReference struct {
	*atomicHostTransactionReference
	metadata runtime.ArrayArgumentMetadata
}
func (r *atomicHostArrayTransactionReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}
func (r *atomicHostArrayTransactionReference) ArrayStorageIdentity() string {
	return r.location.Identity
}
var _ runtime.ArrayArgumentReferenceIdentity = (*atomicHostArrayTransactionReference)(nil)

func TestHostProcedureCommitPanicDoesNotRollbackAndClosesTransaction(t *testing.T) {
	const moduleName = "HostAtomicCommitPanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(9)},
		panicCommit: true,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "Commit panicked; outcome is unknown") {
		t.Fatalf("commit panic error = %v, want unknown-outcome diagnostic", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d; panic during Commit must not trigger Rollback and must still Close", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 9 {
		t.Fatalf("fake adapter published value despite panic-before-publication = %d, want 9", got)
	}
}

func TestHostProcedureUsesAtomicTransactionForArrayValueAndMetadata(t *testing.T) {
	const moduleName = "HostAtomicArrayTransaction"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke array transaction: %v", err) }
	wantBounds := []runtime.ArrayBound{{Lower:-1, Upper:3}}
	gotBounds, err := coordinator.arrayValues["array-A1"].ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("committed array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, wantBounds) { t.Fatalf("committed metadata bounds = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, wantBounds) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	valueAtThree, err := coordinator.arrayValues["array-A1"].ArrayAt([]int64{3})
	if err != nil { t.Fatal(err) }
	if got, _ := valueAtThree.Int64(); got != 44 { t.Fatalf("array(3) = %v, want 44", valueAtThree) }
	if len(updated) != 1 { t.Fatalf("updated args = %d, want 1", len(updated)) }
}


func TestHostProcedureArrayTransactionCommitFailureKeepsValueAndMetadataTogether(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionCommitFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	commitFailure := errors.New("array transaction commit rejected")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		commitErr:commitFailure,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, commitFailure) { t.Fatalf("invoke error = %v, want %v", err, commitFailure) }
	// A failed Commit is terminal: the adapter may have partially published,
	// so no compensating Rollback is issued.
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d, want 1/1/0/1", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) { t.Fatalf("array value bounds after rollback = %#v, %v; want %#v", gotBounds, boundsErr, bounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) {
		t.Fatalf("array metadata after rollback = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, bounds)
	}
}


func TestHostProcedureCommitsScalarAndArrayInOneTransaction(t *testing.T) {
	const moduleName = "HostAtomicMixedScalarArrayTransaction"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
				{Name:"marker", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = arrayValue.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = arrayValue.SetArrayAt([]int64{1}, runtime.Long(20))
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-B1":runtime.Long(5)},
		arrayValues:map[string]runtime.Variant{"array-A1":arrayValue},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
	}
	arrayReference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	scalarReference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-B1", Handle:"opaque:cell-B1"},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value:runtime.Empty(), Reference:arrayReference},
		{Value:runtime.Empty(), Reference:scalarReference},
	})
	if err != nil { t.Fatalf("invoke mixed transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-B1"].Int64(); got != 6 { t.Fatalf("committed scalar = %d, want 6", got) }
	wantBounds := []runtime.ArrayBound{{Lower:-1, Upper:3}}
	gotBounds, err := coordinator.arrayValues["array-A1"].ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("committed array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, wantBounds) {
		t.Fatalf("committed array metadata bounds = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, wantBounds)
	}
}


func TestHostProcedureRollsBackWhenTransactionalArrayStageFails(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionStageFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	stageFailure := errors.New("array staging rejected")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		stageArrayErr:stageFailure,
		stageArrayMutateBeforeFailure:true,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, stageFailure) { t.Fatalf("invoke error = %v, want %v", err, stageFailure) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain transaction handle")
	}
	if len(coordinator.lastTransaction.stagedArrays) != 0 || len(coordinator.lastTransaction.stagedArrayMetadata) != 0 {
		t.Errorf("private staged array value/metadata after Rollback = %d/%d, want 0/0",
			len(coordinator.lastTransaction.stagedArrays), len(coordinator.lastTransaction.stagedArrayMetadata))
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) { t.Fatalf("array value changed after StageArray failure: %#v, %v", gotBounds, boundsErr) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) { t.Fatalf("array metadata changed after StageArray failure: %#v", coordinator.arrayMetadata["array-A1"].Bounds) }
}


func TestHostProcedureTransactionReceivesCallerContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionContext", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)}}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	marker := &struct{ value string }{value:"request-42"}
	callContext := context.WithValue(context.Background(), hostTransactionContextKey{}, marker)
	_, _, err := ctx.InvokePublicProcedureWithHostArgumentsContext(callContext, "HostTransactionContext", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("context-aware invocation: %v", err) }
	if len(coordinator.contextValues) != 4 {
		t.Fatalf("context observed by Begin/Read/Stage/Commit = %d, want 4", len(coordinator.contextValues))
	}
	for i, got := range coordinator.contextValues {
		if got != marker { t.Fatalf("transaction operation %d received context value %#v, want marker", i, got) }
	}
}

func TestHostProcedureContextCanceledBeforeBeginDoesNotOpenTransaction(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionCanceledContext", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)}}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	callContext, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := ctx.InvokePublicProcedureWithHostArgumentsContext(callContext, "HostTransactionCanceledContext", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, context.Canceled) { t.Fatalf("error = %v, want context.Canceled", err) }
	if coordinator.beginCalls != 0 || coordinator.commitCalls != 0 {
		t.Fatalf("canceled invocation opened transaction: Begin=%d Commit=%d", coordinator.beginCalls, coordinator.commitCalls)
	}
}


func TestHostProcedureCancellationAfterStageUsesDetachedRollbackContext(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionCancelDuringCommit", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	callContext, cancel := context.WithCancel(context.WithValue(context.Background(), hostTransactionContextKey{}, "request-context"))
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)},
		cancelAfterStage:cancel,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsContext(callContext, "HostTransactionCancelDuringCommit", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, context.Canceled) { t.Fatalf("invocation error = %v, want context.Canceled", err) }
	// Cancellation is observed before Commit is issued, so the transaction is
	// still Active and can be rolled back safely.
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin %d, Commit %d, Rollback %d, Close %d, want 1/0/1/1", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.rollbackContextErr != nil {
		t.Fatalf("rollback received canceled context %v; cleanup must be cancellation-detached", coordinator.rollbackContextErr)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("canceled transaction published value %d, want original 10", got)
	}
}


func TestHostProcedureReadFailureStillClosesTransaction(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionReadFailure", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	readFailure := errors.New("transaction read failed")
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)},
		readErr:readFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionReadFailure", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, readFailure) { t.Fatalf("invoke error = %v, want read failure", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin %d, Commit %d, Rollback %d, Close %d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedureJoinsStageRollbackAndCloseFailures(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionCleanupFailures", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	stageFailure := errors.New("stage failed")
	rollbackFailure := errors.New("rollback failed")
	closeFailure := errors.New("close failed")
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)},
		stageErr:stageFailure, rollbackErr:rollbackFailure, closeErr:closeFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionCleanupFailures", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	for _, want := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(err, want) { t.Errorf("invoke error %v does not preserve %v", err, want) }
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin %d, Commit %d, Rollback %d, Close %d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedureReadArrayFailureRollsBackAndCloses(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionReadFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	readFailure := errors.New("array snapshot rejected")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		readArrayErr:readFailure,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, readFailure) { t.Fatalf("invoke error = %v, want %v", err, readFailure) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) { t.Fatalf("array value changed after ReadArray failure: %#v, %v", gotBounds, boundsErr) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) { t.Fatalf("array metadata changed after ReadArray failure: %#v", coordinator.arrayMetadata["array-A1"].Bounds) }
}




func TestBeginHostArgumentTransactionUsesFirstArgumentAliasHandle(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(7)},
	}
	descriptors := map[int]runtime.HostArgumentTransactionDescriptor{
		3: {
			Coordinator: coordinator, CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque-from-argument-4"},
		},
		0: {
			Coordinator: coordinator, CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque-from-argument-1"},
		},
		2: {
			Coordinator: coordinator, CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity:"cell-B2", Handle:"opaque-from-argument-3"},
		},
	}
	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), descriptors, nil)
	if err != nil { t.Fatalf("begin transaction: %v", err) }
	if scope == nil { t.Fatal("expected transaction scope") }
	defer scope.close()
	if !reflect.DeepEqual(coordinator.lastLocations, []string{"cell-A1", "cell-B2"}) {
		t.Fatalf("transaction locations = %#v, want sorted unique identities", coordinator.lastLocations)
	}
	if !reflect.DeepEqual(coordinator.lastHandles, []any{"opaque-from-argument-1", "opaque-from-argument-3"}) {
		t.Fatalf("canonical handles = %#v, want handles from lowest input indexes", coordinator.lastHandles)
	}
	if got := scope.locations[3].Handle; got != "opaque-from-argument-1" {
		t.Fatalf("aliased argument did not use canonical transaction handle: %v", got)
	}
}


func TestHostProcedureConvertsArrayTransactionPanicsAndStillCleansUp(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionPanics"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		panicStageArray:true, panicRollback:true, panicClose:true,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err == nil || !strings.Contains(err.Error(), "StageArray panicked") ||
		!strings.Contains(err.Error(), "Rollback panicked") || !strings.Contains(err.Error(), "Close panicked") {
		t.Fatalf("panic errors were not all preserved: %v", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
		t.Fatalf("Host array changed despite StageArray panic: %#v, %v", gotBounds, boundsErr)
	}
}


func TestBeginHostArgumentTransactionSortsAndDeduplicatesLocations(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{values: map[string]runtime.Variant{}}
	descriptors := map[int]runtime.HostArgumentTransactionDescriptor{
		9: {Coordinator: coordinator, CoordinatorID: coordinator.Identity(), DomainIdentity: "workbook-1", Location: runtime.HostArgumentTransactionLocation{Identity: "cell-Z9", Handle: "handle-z"}},
		5: {Coordinator: coordinator, CoordinatorID: coordinator.Identity(), DomainIdentity: "workbook-1", Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "alias-handle-later"}},
		2: {Coordinator: coordinator, CoordinatorID: coordinator.Identity(), DomainIdentity: "workbook-1", Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "alias-handle-first"}},
	}
	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), descriptors, nil)
	if err != nil { t.Fatalf("begin transaction: %v", err) }
	defer scope.finish(nil)
	if !reflect.DeepEqual(coordinator.lastLocations, []string{"cell-A1", "cell-Z9"}) {
		t.Fatalf("Begin locations = %#v, want sorted unique identities [cell-A1 cell-Z9]", coordinator.lastLocations)
	}
	if !reflect.DeepEqual(coordinator.lastHandles, []any{"alias-handle-first", "handle-z"}) {
		t.Fatalf("Begin handles = %#v, want handles selected by lowest input index", coordinator.lastHandles)
	}
	for _, index := range []int{2, 5} {
		if got := scope.locations[index].Handle; got != "alias-handle-first" {
			t.Errorf("scope location for alias input %d uses handle %v, want canonical first handle", index, got)
		}
	}
}

func TestHostProcedureCanonicalizesDifferentHandlesForAliasedTransactionArguments(t *testing.T) {
	const moduleName = "HostAtomicAliasedDifferentHandles"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("IncrementAliases", ast.SubProcedure, []*ast.Parameter{
				{Name:"first", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
				{Name:"second", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(7)},
	}
	first := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"wrapper-handle-first"},
	}
	second := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"wrapper-handle-second"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "IncrementAliases", []HostCallArgument{
		{Value:runtime.Empty(), Reference:first},
		{Value:runtime.Empty(), Reference:second},
	})
	if err != nil { t.Fatalf("invoke aliased transaction arguments: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !reflect.DeepEqual(coordinator.lastHandles, []any{"wrapper-handle-first"}) {
		t.Fatalf("Begin handles = %#v, want canonical first wrapper handle", coordinator.lastHandles)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 9 {
		t.Fatalf("aliased Host value = %d, want 9", got)
	}
}


func TestHostProcedureErasesDynamicArrayValueAndMetadataAtomically(t *testing.T) {
	const moduleName = "HostAtomicArrayErase"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("ClearValues", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{},{}}},
			}, nil, "Erase values"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-2, Upper:1}, {Lower:3, Upper:4}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{-2, 3}, runtime.Long(12))
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, updated, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "ClearValues", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke Erase transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	stored := coordinator.arrayValues["array-A1"]
	if stored.Kind() != runtime.ArrayKind || stored.IsArrayAllocated() {
		t.Fatalf("Host array after Erase = kind %v allocated %v; want unallocated dynamic array", stored.Kind(), stored.IsArrayAllocated())
	}
	metadata := coordinator.arrayMetadata["array-A1"]
	if len(metadata.Bounds) != 0 || metadata.Fixed {
		t.Fatalf("Host array metadata after Erase = %#v; want unallocated dynamic metadata", metadata)
	}
	if metadata.ElementDefault.Kind() != runtime.LongKind {
		t.Fatalf("Host array element default after Erase = %v, want Long", metadata.ElementDefault.Kind())
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind || updated[0].Value.IsArrayAllocated() {
		t.Fatalf("returned ByRef array after Erase = %#v; want unallocated array", updated)
	}
}


func TestHostProcedureErasesFixedArrayWithoutDroppingBounds(t *testing.T) {
	const moduleName = "HostAtomicFixedArrayErase"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("ClearValues", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{},{}}},
			}, nil, "Erase values"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-2, Upper:1}, {Lower:3, Upper:4}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{-2, 3}, runtime.Long(12)); err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{1, 4}, runtime.Long(99)); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-fixed-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-fixed-A1":{ElementDefault:runtime.Long(0), Fixed:true, Bounds:bounds},
		},
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-fixed-A1", Handle:"opaque:array-fixed-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Fixed:true, Bounds:bounds},
	}
	_, updated, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "ClearValues", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke fixed-array Erase transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	stored := coordinator.arrayValues["array-fixed-A1"]
	gotBounds, err := stored.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, bounds) {
		t.Fatalf("fixed Host array bounds after Erase = %#v, %v; want %#v", gotBounds, err, bounds)
	}
	for _, index := range [][]int64{{-2, 3}, {1, 4}} {
		got, getErr := stored.ArrayAt(index)
		if getErr != nil { t.Fatalf("read reset element %v: %v", index, getErr) }
		number, numberErr := got.Int64()
		if numberErr != nil || number != 0 { t.Fatalf("element %v after Erase = %v, %v; want 0", index, number, numberErr) }
	}
	metadata := coordinator.arrayMetadata["array-fixed-A1"]
	if !metadata.Fixed || !reflect.DeepEqual(metadata.Bounds, bounds) {
		t.Fatalf("fixed Host metadata after Erase = %#v; want fixed bounds %#v", metadata, bounds)
	}
	if len(updated) != 1 || !updated[0].Value.IsArrayAllocated() {
		t.Fatalf("returned fixed ByRef array after Erase = %#v; want allocated array", updated)
	}
}


func TestHostProcedureTypedArrayAliasesPartialPreserveWriteFailureRollsBackOnce(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedAliasPartialWrite" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var elementDefault, original runtime.Variant
			var identity string
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
				body = "ReDim Preserve second(-1 To 2): second(2) = 2"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
				body = "ReDim Preserve second(-1 To 2): second(2).Value = 77"
			}
			module.Declarations = append(module.Declarations, procedure("ResizeAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				elementDefault, _ = runtime.Long(0).WithEnumType("Mode", identity)
				original, _ = runtime.Long(1).WithEnumType("Mode", identity)
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
				original = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
			}
			if identity == "" {
				t.Fatal("typed array identity is empty")
			}
			oldBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
			value, err := runtime.ArrayWithBounds(oldBounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			for _, index := range []int64{-1, 0} {
				if err := value.SetArrayAt([]int64{index}, original); err != nil {
					t.Fatal(err)
				}
			}
			oldMetadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault.Clone(),
				Bounds: append([]runtime.ArrayBound(nil), oldBounds...),
				ElementTypeIdentity: identity,
			}
			newBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
			newMetadata := oldMetadata.Clone()
			newMetadata.Bounds = newBounds
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-partial-" + strings.ToLower(kind),
				value: value,
				metadata: oldMetadata.Clone(),
				failAfterWrites: map[int]bool{1: true},
				metadataAfterWrite: map[int]runtime.ArrayArgumentMetadata{
					1: newMetadata,
					2: oldMetadata,
				},
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}

			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "ResizeAliases", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if err == nil {
				t.Fatal("expected Host array write to fail after partial mutation")
			}
			var writeErr *HostArgumentWriteError
			if !errors.As(err, &writeErr) || writeErr.InputIndex != 1 {
				t.Fatalf("write error = %#v, want partial write failure at first shared location: %v", writeErr, err)
			}
			if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
				t.Fatalf("successful shared-array compensation reported inconsistent storage: %#v", writeErr.RollbackErrors)
			}
			if storage.reads != 1 || storage.writes != 2 {
				t.Fatalf("physical Host reads/writes = %d/%d, want 1/2 (one commit attempt and one compensation)", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("wrapper reads/writes first=%d/%d second=%d/%d; want first 1/2 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.identityCalls != 1 || second.identityCalls != 1 || first.metadataCalls+second.metadataCalls != 1 {
				t.Fatalf("identity/metadata sampling = %d/%d and %d; want identity 1/1 and one metadata snapshot", first.identityCalls, second.identityCalls, first.metadataCalls+second.metadataCalls)
			}
			if !reflect.DeepEqual(storage.metadata, oldMetadata) {
				t.Fatalf("Host declaration metadata after compensation = %#v, want %#v", storage.metadata, oldMetadata)
			}
			gotBounds, boundsErr := storage.value.ArrayBounds()
			if boundsErr != nil || !reflect.DeepEqual(gotBounds, oldBounds) {
				t.Fatalf("Host value bounds after compensation = %#v, %v; want %#v", gotBounds, boundsErr, oldBounds)
			}
			for _, index := range []int64{-1, 0} {
				got, getErr := storage.value.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				if kind == "Enum" {
					name, gotIdentity, tagged := got.EnumType()
					number, numberErr := got.Int64()
					if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 1 {
						t.Fatalf("restored Enum element %d = %v (%q/%q/%v), %v; want original declaration-tagged value", index, got, name, gotIdentity, tagged, numberErr)
					}
				} else {
					name, nameErr := got.UserDefinedTypeName()
					gotIdentity, identityErr := got.UserDefinedTypeIdentity()
					field, fieldErr := got.Field("Value")
					number, numberErr := field.Int64()
					if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 11 {
						t.Fatalf("restored UDT element %d = %v identity=%q/%v field=%v/%v; want original Record identity and Value=11", index, got, gotIdentity, identityErr, field, numberErr)
					}
				}
			}
		})
	}
}

func TestHostParamArrayRejectsReferenceBeforeHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostParamArrayReferenceRejected",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "Consume",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{
					{Name: "items", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0)
	reference := &transactionalHostScalarReference{
		identity: "paramarray-source",
		name: "paramarray",
		events: &events,
		value: runtime.Long(42),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Consume", []HostCallArgument{
		{Value: runtime.Long(42), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke ParamArray procedure = %v, want ErrUnsupportedArgument", err)
	}
	if reference.writes != 0 || len(events) != 0 {
		t.Fatalf("ParamArray reference triggered Host callbacks: writes=%d events=%#v", reference.writes, events)
	}
}

func TestHostByValArgumentRejectsReferenceBeforeHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValReferenceRejected",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0)
	reference := &transactionalHostScalarReference{
		identity: "byval-source",
		name: "byval",
		events: &events,
		value: runtime.Long(42),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Consume", []HostCallArgument{
		{Value: runtime.Long(7), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke ByVal procedure = %v, want ErrUnsupportedArgument", err)
	}
	if reference.writes != 0 || len(events) != 0 {
		t.Fatalf("ByVal reference triggered Host callbacks: writes=%d events=%#v", reference.writes, events)
	}
}

func TestHostMissingOptionalArgumentRejectsReferenceBeforeHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMissingOptionalReference",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, Optional: true},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0)
	reference := &transactionalHostScalarReference{
		identity: "must-not-be-sampled",
		name: "missing",
		events: &events,
		value: runtime.Long(7),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Consume", []HostCallArgument{
		{Value: runtime.Missing(), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want ErrUnsupportedArgument", err)
	}
	if reference.writes != 0 || len(events) != 0 {
		t.Fatalf("omitted Optional argument touched Host storage: writes=%d events=%#v", reference.writes, events)
	}
}


type failingReadHostArgumentReference struct {
	identity string
	readErr error
	identityCalls int
	readCalls int
	writeCalls int
}

func (r *failingReadHostArgumentReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return runtime.Variant{}, r.readErr
}

func (r *failingReadHostArgumentReference) Write(runtime.Variant) error {
	r.writeCalls++
	return nil
}

func (r *failingReadHostArgumentReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func TestHostProcedureRestoresModuleAndInvocationStateAfterReadFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostContextRestore",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := ctx.currentModule
	readFailure := errors.New("Host read failed")
	reference := &failingReadHostArgumentReference{identity: "read-failure-location", readErr: readFailure}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostContextRestore", "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, readFailure) {
		t.Fatalf("invoke error = %v, want Host read failure", err)
	}
	if ctx.currentModule != previousModule {
		t.Fatal("current module was not restored after Host read failure")
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Host read failure")
	}
	if reference.identityCalls != 1 || reference.readCalls != 1 || reference.writeCalls != 0 {
		t.Fatalf("Host callback counts identity/read/write = %d/%d/%d, want 1/1/0",
			reference.identityCalls, reference.readCalls, reference.writeCalls)
	}
}


type panickingReadLeaseHostReference struct {
	identity string
	held int
	releaseCalls int
}

func (r *panickingReadLeaseHostReference) Read() (runtime.Variant, error) {
	panic("Host Read panic")
}

func (r *panickingReadLeaseHostReference) Write(runtime.Variant) error {
	return nil
}

func (r *panickingReadLeaseHostReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *panickingReadLeaseHostReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseCalls++
		r.held--
		return nil
	}, nil
}

func TestHostProcedurePanicRestoresContextAndReleasesLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostContextPanicRestore",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := ctx.currentModule
	reference := &panickingReadLeaseHostReference{identity: "panic-read-location"}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if recovered != "Host Read panic" {
		t.Fatalf("recovered panic = %#v, want original Host Read panic", recovered)
	}
	if ctx.currentModule != previousModule {
		t.Fatal("current module was not restored after Host Read panic")
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Host Read panic")
	}
	if reference.held != 0 || reference.releaseCalls != 1 {
		t.Fatalf("lease held/release calls = %d/%d, want 0/1", reference.held, reference.releaseCalls)
	}
}


func TestHostProcedureClosePanicPreservesCommittedValuesAndRestoresContext(t *testing.T) {
	const moduleName = "HostTransactionClosePanicContext"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		panicClose: true,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "Close panicked") {
		t.Fatalf("invoke error = %v, want structured transaction Close panic", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want committed value 41 despite Close panic", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after transaction Close panic")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after transaction Close panic")
	}
}


func TestHostProcedureRollbackPanicStillClosesAndPreservesExecutionError(t *testing.T) {
	const moduleName = "HostTransactionRollbackPanicCleanup"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1: value = value / 0"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(7)},
		panicRollback: true,
		panicClose: true,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "MutateThenFail", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected VBA execution and cleanup failures")
	}
	for _, want := range []string{"division by zero", "Rollback panicked", "Close panicked"} {
		if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
			t.Errorf("invoke error %q does not preserve %q", err, want)
		}
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 7 {
		t.Fatalf("Host value = %d, want unchanged snapshot 7", got)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after Rollback and Close panics")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Rollback and Close panics")
	}
}


func TestHostProcedureCommitFailureClosesWithoutRollbackAndRestoresContext(t *testing.T) {
	const moduleName = "HostTransactionCommitFailureCleanup"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	commitFailure := errors.New("Host commit outcome rejected")
	closeFailure := errors.New("Host transaction close failed")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		commitErr: commitFailure,
		closeErr: closeFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, commitFailure) {
		t.Fatalf("invoke error = %v, want primary Commit failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || outcome.CommitOutcomeUnknown || !errors.Is(outcome.CommitError, commitFailure) {
		t.Fatalf("Commit outcome = %#v, want definite CommitFailed with original Commit error", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and failed Close", outcome)
	}
	if !errors.Is(err, closeFailure) {
		t.Fatalf("invoke error = %v, want aggregated Close failure", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 40 {
		t.Fatalf("Host value = %d, want unchanged value 40 after rejected Commit", got)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after Commit and Close failures")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Commit and Close failures")
	}
}


func TestHostProcedureCommitPanicMarksOutcomeUnknownAndClosesWithoutRollback(t *testing.T) {
	const moduleName = "HostTransactionCommitPanicCleanup"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	closeFailure := errors.New("Host transaction close failed after Commit panic")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		panicCommit: true,
		closeErr: closeFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invoke error = %v, want ErrHostArgumentCommitOutcomeUnknown", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown ||
		!errors.Is(outcome.CommitError, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit outcome = %#v, want unknown publication outcome", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and successful Close", outcome)
	}
	if !errors.Is(err, closeFailure) {
		t.Fatalf("invoke error = %v, want aggregated Close failure", err)
	}
	if !strings.Contains(err.Error(), "Commit panicked") {
		t.Fatalf("invoke error = %v, want Commit panic diagnostic", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 40 {
		t.Fatalf("Host value = %d, want unchanged test-coordinator value 40", got)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after Commit panic and Close failure")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Commit panic and Close failure")
	}
}


func TestHostProcedureAmbiguousCommitErrorIsPreservedWithoutRollback(t *testing.T) {
	const moduleName = "HostTransactionAmbiguousCommitError"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ambiguousFailure := fmt.Errorf("%w: transport disconnected after dispatch", runtime.ErrHostArgumentCommitOutcomeUnknown)
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		commitErr: ambiguousFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invoke error = %v, want ambiguous Commit outcome sentinel", err)
	}
	if !errors.Is(err, ambiguousFailure) {
		t.Fatalf("invoke error = %v, want original adapter Commit error", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


type mismatchedIdentityHostTransactionCoordinator struct {
	*atomicHostTransactionCoordinator
	identity string
}

func (c *mismatchedIdentityHostTransactionCoordinator) Identity() string {
	return c.identity
}

type fixedHostTransactionDescriptorReference struct {
	*atomicHostTransactionReference
	descriptor runtime.HostArgumentTransactionDescriptor
}

func (r *fixedHostTransactionDescriptorReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return r.descriptor, nil
}

func TestSnapshotHostArgumentTransactionsValidatesEveryCoordinatorIdentity(t *testing.T) {
	firstCoordinator := &atomicHostTransactionCoordinator{}
	secondCoordinator := &mismatchedIdentityHostTransactionCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		identity: "coordinator-that-does-not-match-declared-id",
	}
	first := &atomicHostTransactionReference{
		coordinator: firstCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
	}
	secondBase := &atomicHostTransactionReference{
		coordinator: secondCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "handle-B2"},
	}
	second := &fixedHostTransactionDescriptorReference{
		atomicHostTransactionReference: secondBase,
		descriptor: runtime.HostArgumentTransactionDescriptor{
			Coordinator: secondCoordinator,
			CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: secondBase.location,
		},
	}
	parameters := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	}

	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0, 1}, map[int]string{
		0: "cell-A1",
		1: "cell-B2",
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("snapshot error = %v, want ErrUnsupportedArgument for second coordinator identity mismatch", err)
	}
	if !strings.Contains(err.Error(), "argument 2") {
		t.Fatalf("snapshot error = %v, want mismatch attributed to argument 2", err)
	}
}


type panickingIdentityHostTransactionCoordinator struct {
	*atomicHostTransactionCoordinator
}

func (c *panickingIdentityHostTransactionCoordinator) Identity() string {
	panic("coordinator identity unavailable")
}

func TestSnapshotHostArgumentTransactionsRejectsPanickingSecondaryCoordinatorIdentity(t *testing.T) {
	firstCoordinator := &atomicHostTransactionCoordinator{}
	secondCoordinator := &panickingIdentityHostTransactionCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
	}
	first := &atomicHostTransactionReference{
		coordinator: firstCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
	}
	secondBase := &atomicHostTransactionReference{
		coordinator: secondCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "handle-B2"},
	}
	second := &fixedHostTransactionDescriptorReference{
		atomicHostTransactionReference: secondBase,
		descriptor: runtime.HostArgumentTransactionDescriptor{
			Coordinator: secondCoordinator,
			CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: secondBase.location,
		},
	}
	parameters := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	}

	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0, 1}, map[int]string{
		0: "cell-A1",
		1: "cell-B2",
	})
	if err == nil {
		t.Fatal("snapshot succeeded; want secondary Coordinator.Identity panic to be converted to an error")
	}
	if !strings.Contains(err.Error(), "argument 2") {
		t.Fatalf("snapshot error = %v, want failure attributed to argument 2", err)
	}
}


func TestBeginHostArgumentTransactionUsesFirstDescriptorHandleForAllAliases(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(7)},
	}
	firstHandle := &struct{ name string }{name: "first-wrapper"}
	secondHandle := &struct{ name string }{name: "second-wrapper"}
	firstLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: firstHandle}
	secondLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: secondHandle}
	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{
		0: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: firstLocation,
		},
		1: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: secondLocation,
		},
	}, nil)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	if coordinator.beginCalls != 1 {
		t.Fatalf("Begin calls = %d, want 1", coordinator.beginCalls)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("Begin locations = %v, want one deduplicated cell-A1", coordinator.lastLocations)
	}
	if len(coordinator.lastHandles) != 1 || coordinator.lastHandles[0] != firstHandle {
		t.Fatalf("Begin handles = %#v, want first descriptor handle %#v", coordinator.lastHandles, firstHandle)
	}
	if scope.locations[0].Handle != firstHandle || scope.locations[1].Handle != firstHandle {
		t.Fatalf("alias handles = %#v / %#v, want canonical first handle %#v", scope.locations[0].Handle, scope.locations[1].Handle, firstHandle)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
	if coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("cleanup Rollback/Close = %d/%d, want 1/1", coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostArgumentTransactionDescriptorIsCapturedBeforeProviderMutation(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(9)},
	}
	originalHandle := &struct{ name string }{name: "captured"}
	replacementHandle := &struct{ name string }{name: "replacement"}
	base := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: originalHandle},
	}
	reference := &fixedHostTransactionDescriptorReference{
		atomicHostTransactionReference: base,
		descriptor: runtime.HostArgumentTransactionDescriptor{
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: originalHandle},
		},
	}
	parameters := []*ast.Parameter{
		{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	snapshot, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if err != nil {
		t.Fatalf("snapshot descriptor: %v", err)
	}

	// A provider may reuse and mutate its descriptor storage after sampling.
	// The invocation must retain the sampled descriptor values, not re-query it.
	reference.descriptor.CoordinatorID = "changed-after-snapshot"
	reference.descriptor.DomainIdentity = "other-workbook"
	reference.descriptor.Location.Identity = "cell-B2"
	reference.descriptor.Location.Handle = replacementHandle

	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), snapshot, nil)
	if err != nil {
		t.Fatalf("begin from captured descriptor: %v", err)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("Begin locations = %v, want captured cell-A1", coordinator.lastLocations)
	}
	if len(coordinator.lastHandles) != 1 || coordinator.lastHandles[0] != originalHandle {
		t.Fatalf("Begin handles = %#v, want captured handle %#v", coordinator.lastHandles, originalHandle)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
}


func TestBeginHostArgumentTransactionPanicRequiresAdapterOwnedCleanup(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{panicBeginAfterAllocation: true}
	_, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{
		0: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
		},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "Begin panicked") {
		t.Fatalf("Begin error = %v, want converted Begin panic", err)
	}
	if coordinator.beginCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 0 {
		t.Fatalf("Begin/Rollback/Close calls = %d/%d/%d, want 1/0/0 when no handle was returned", coordinator.beginCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.orphanedBeginResources != 1 {
		t.Fatalf("simulated adapter-owned partial resources = %d, want 1", coordinator.orphanedBeginResources)
	}
}


type errorPanickingBeginCoordinator struct {
	*atomicHostTransactionCoordinator
	panicErr error
}

func (c *errorPanickingBeginCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	panic(c.panicErr)
}

func TestBeginHostArgumentTransactionPreservesErrorPanicCause(t *testing.T) {
	panicCause := errors.New("adapter begin panic cause")
	coordinator := &errorPanickingBeginCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		panicErr: panicCause,
	}
	_, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{
		0: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
		},
	}, nil)
	if !errors.Is(err, panicCause) {
		t.Fatalf("Begin panic error = %v, want errors.Is to preserve panic cause", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Host transaction Begin panicked") {
		t.Fatalf("Begin error = %v, want contextual panic error", err)
	}
	if coordinator.beginCalls != 0 {
		t.Fatalf("embedded coordinator Begin calls = %d, want 0", coordinator.beginCalls)
	}
}


type errorPanickingIdentityCoordinator struct {
	*atomicHostTransactionCoordinator
	panicErr error
}

func (c *errorPanickingIdentityCoordinator) Identity() string {
	panic(c.panicErr)
}

type valuePanickingIdentityCoordinator struct {
	*atomicHostTransactionCoordinator
	panicValue any
}

func (c *valuePanickingIdentityCoordinator) Identity() string {
	panic(c.panicValue)
}

func TestSampleHostTransactionCoordinatorIdentityContextualizesNonErrorPanic(t *testing.T) {
	coordinator := &valuePanickingIdentityCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		panicValue: "coordinator identity panic value",
	}
	_, err := sampleHostTransactionCoordinatorIdentity(coordinator)
	if err == nil || !strings.Contains(err.Error(), "Host transaction Coordinator.Identity panicked") {
		t.Fatalf("identity error = %v, want consistent Coordinator.Identity panic context", err)
	}
}

func TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause(t *testing.T) {
	panicCause := errors.New("coordinator identity panic cause")
	coordinator := &errorPanickingIdentityCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		panicErr: panicCause,
	}
	base := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
	}
	// Keep descriptor sampling independent from Coordinator.Identity so that
	// the identity callback's panic is reported by its own capability boundary.
	reference := &coordinatorIdentityPanicReference{
		coordinator: coordinator,
		location: base.location,
	}
	parameters := []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if !errors.Is(err, panicCause) {
		t.Fatalf("snapshot error = %v, want errors.Is to preserve Identity panic cause", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Coordinator.Identity panicked") {
		t.Fatalf("snapshot error = %v, want contextual Identity panic error", err)
	}
}


// coordinatorIdentityPanicReference provides a descriptor without invoking
// Coordinator.Identity. Keeping it independent from the atomic reference fixture
// makes the descriptor and identity panic boundaries unambiguous.
type coordinatorIdentityPanicReference struct {
	coordinator runtime.HostArgumentTransactionCoordinator
	location runtime.HostArgumentTransactionLocation
}

func (r *coordinatorIdentityPanicReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (r *coordinatorIdentityPanicReference) Write(runtime.Variant) error {
	return nil
}

func (r *coordinatorIdentityPanicReference) ArgumentReferenceIdentity() string {
	return r.location.Identity
}

func (r *coordinatorIdentityPanicReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: "atomic-host-coordinator",
		DomainIdentity: "workbook-1",
		Location: r.location,
	}, nil
}

type errorPanickingDescriptorReference struct {
	*atomicHostTransactionReference
	panicErr error
}

func (r *errorPanickingDescriptorReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	panic(r.panicErr)
}

func TestSnapshotHostArgumentTransactionsPreservesDescriptorPanicCause(t *testing.T) {
	panicCause := errors.New("descriptor provider panic cause")
	coordinator := &atomicHostTransactionCoordinator{}
	reference := &errorPanickingDescriptorReference{
		atomicHostTransactionReference: &atomicHostTransactionReference{
			coordinator: coordinator,
			domain: "workbook-1",
			location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
		},
		panicErr: panicCause,
	}
	parameters := []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if !errors.Is(err, panicCause) {
		t.Fatalf("snapshot error = %v, want errors.Is to preserve descriptor panic cause", err)
	}
	var capabilityPanic *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("snapshot error type chain = %T, want HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "transaction descriptor" {
		t.Fatalf("capability = %q, want transaction descriptor", capabilityPanic.Capability)
	}
}


func TestHostArgumentTransactionOperationsPreserveErrorPanicCauses(t *testing.T) {
	panicCause := errors.New("adapter operation panic cause")
	t.Run("Read", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicReadCause: panicCause}
		scope := &hostArgumentTransactionScope{
			ctx: context.Background(),
			transaction: &atomicHostTransaction{owner: owner},
			locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1"}},
			state: hostArgumentTransactionActive,
		}
		_, err := scope.read(0)
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Read panicked") {
			t.Fatalf("Read error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("Stage", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicStageCause: panicCause}
		scope := &hostArgumentTransactionScope{
			ctx: context.Background(),
			transaction: &atomicHostTransaction{owner: owner, allowed: map[string]bool{"cell-A1": true}},
			locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1"}},
			state: hostArgumentTransactionActive,
		}
		err := scope.stage(0, runtime.Long(2))
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Stage panicked") {
			t.Fatalf("Stage error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("ReadArray", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicReadArrayCause: panicCause}
		scope := &hostArgumentTransactionScope{
			ctx: context.Background(),
			transaction: &atomicHostTransaction{owner: owner},
			locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "array-A1"}},
			state: hostArgumentTransactionActive,
		}
		_, _, err := scope.readArray(0)
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "ReadArray panicked") {
			t.Fatalf("ReadArray error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("StageArray", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicStageArrayCause: panicCause}
		metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
		value, err := runtime.ArrayWithBounds(metadata.Bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		scope := &hostArgumentTransactionScope{
			ctx:         context.Background(),
			transaction: &atomicHostTransaction{owner: owner, allowed: map[string]bool{"array-A1": true}},
			locations:   map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "array-A1"}},
			state:       hostArgumentTransactionActive,
		}
		err = scope.stageArray(0, value, metadata)
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "StageArray panicked") {
			t.Fatalf("StageArray error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("Commit", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicCommitCause: panicCause}
		scope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: &atomicHostTransaction{owner: owner}, state: hostArgumentTransactionActive}
		err := scope.commit()
		if !errors.Is(err, panicCause) || !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
			t.Fatalf("Commit error = %v, want original cause and unknown-outcome sentinel", err)
		}
		if scope.state != hostArgumentTransactionCommitOutcomeUnknown || !scope.commitOutcomeUnknown {
			t.Fatalf("Commit state = %d, outcome unknown = %t", scope.state, scope.commitOutcomeUnknown)
		}
	})
	t.Run("Rollback", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicRollbackCause: panicCause}
		scope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: &atomicHostTransaction{owner: owner}, state: hostArgumentTransactionActive}
		err := scope.rollback()
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Rollback panicked") {
			t.Fatalf("Rollback error = %v, want contextual panic preserving cause", err)
		}
		if scope.state != hostArgumentTransactionRollbackFailed {
			t.Fatalf("Rollback state = %d, want rollback-failed", scope.state)
		}
	})
	t.Run("Close", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicCloseCause: panicCause}
		scope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: &atomicHostTransaction{owner: owner}, state: hostArgumentTransactionActive}
		err := scope.close()
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Close panicked") {
			t.Fatalf("Close error = %v, want contextual panic preserving cause", err)
		}
		if !scope.closeAttempted || scope.closeSucceeded {
			t.Fatalf("Close flags attempted/succeeded = %t/%t", scope.closeAttempted, scope.closeSucceeded)
		}
	})
}


func TestHostArgumentTransactionFinishRespectsTerminalStatesAndIsIdempotent(t *testing.T) {
	terminalStates := []hostArgumentTransactionState{
		hostArgumentTransactionCommitAttempted,
		hostArgumentTransactionCommitted,
		hostArgumentTransactionRolledBack,
		hostArgumentTransactionBeginFailed,
		hostArgumentTransactionRollbackFailed,
		hostArgumentTransactionCommitFailed,
		hostArgumentTransactionCommitOutcomeUnknown,
	}
	for _, state := range terminalStates {
		t.Run(string(hostArgumentTransactionStateName(state)), func(t *testing.T) {
			owner := &atomicHostTransactionCoordinator{}
			scope := &hostArgumentTransactionScope{
				ctx: context.Background(),
				transaction: &atomicHostTransaction{owner: owner},
				state: state,
			}
			if err := scope.finish(nil); err != nil {
				t.Fatalf("finish terminal transaction: %v", err)
			}
			if owner.rollbackCalls != 0 || owner.closeCalls != 1 {
				t.Fatalf("Rollback/Close calls = %d/%d, want 0/1 for terminal state %q", owner.rollbackCalls, owner.closeCalls, hostArgumentTransactionStateName(state))
			}
			if err := scope.finish(nil); err != nil {
				t.Fatalf("repeat finish: %v", err)
			}
			if owner.rollbackCalls != 0 || owner.closeCalls != 1 {
				t.Fatalf("repeated finish changed lifecycle to %d/%d, want 0/1", owner.rollbackCalls, owner.closeCalls)
			}
		})
	}
}

func TestHostArgumentTransactionFinishRollsBackActiveScopeOnlyOnce(t *testing.T) {
	owner := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		transaction: &atomicHostTransaction{owner: owner},
		state: hostArgumentTransactionActive,
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish active transaction: %v", err)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("repeat finish: %v", err)
	}
	if owner.rollbackCalls != 1 || owner.closeCalls != 1 {
		t.Fatalf("Rollback/Close calls = %d/%d, want exactly 1/1", owner.rollbackCalls, owner.closeCalls)
	}
	if scope.state != hostArgumentTransactionRolledBack {
		t.Fatalf("terminal state = %q, want rolled-back", hostArgumentTransactionStateName(scope.state))
	}
}

func TestHostArgumentTransactionRollbackAcceptsNilContext(t *testing.T) {
	owner := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		transaction: &atomicHostTransaction{owner: owner},
		state: hostArgumentTransactionActive,
	}
	if err := scope.rollback(); err != nil {
		t.Fatalf("rollback with nil context: %v", err)
	}
	if owner.rollbackCalls != 1 || owner.rollbackContextErr != nil {
		t.Fatalf("Rollback calls/context error = %d/%v, want 1/nil", owner.rollbackCalls, owner.rollbackContextErr)
	}
}

func TestHostProcedurePreservesCommittedHostValuesWhenClosePanics(t *testing.T) {
	const moduleName = "HostTransactionCloseAfterCommitPanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	closePanic := errors.New("transaction close panicked after commit")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		panicCloseCause: closePanic,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, closePanic) {
		t.Fatalf("invoke error = %v, want Close panic cause", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}

	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitted ||
		!outcome.CommitAttempted || !outcome.CommitSucceeded || outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want committed state despite Close panic", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closePanic) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and recorded Close panic", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want committed value 41 despite Close panic", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostProcedureMixedScalarArrayConflictPublishesNeitherStagedWrite(t *testing.T) {
	const moduleName = "HostAtomicMixedScalarArrayConflict"
	for _, conflictLocation := range []string{"cell-B1", "array-A1"} {
		t.Run(conflictLocation, func(t *testing.T) {
			evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName, Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
						{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
						{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1"),
				},
			}
			if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }

			bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
			arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			_ = arrayValue.SetArrayAt([]int64{0}, runtime.Long(10))
			_ = arrayValue.SetArrayAt([]int64{1}, runtime.Long(20))
			coordinator := &atomicHostTransactionCoordinator{
				values: map[string]runtime.Variant{"cell-B1": runtime.Long(5)},
				arrayValues: map[string]runtime.Variant{"array-A1": arrayValue},
				arrayMetadata: map[string]runtime.ArrayArgumentMetadata{
					"array-A1": {ElementDefault: runtime.Long(0), Bounds: bounds},
				},
			}
			coordinator.beforeCommit = func() {
				// Simulate an independent Host writer winning after VBA has
				// staged both the scalar and array replacements.
				coordinator.versions[conflictLocation]++
				if conflictLocation == "cell-B1" {
					coordinator.values["cell-B1"] = runtime.Long(99)
					return
				}
				externalArray, buildErr := runtime.ArrayWithBounds(bounds, runtime.Long(0))
				if buildErr != nil { t.Fatalf("build competing array: %v", buildErr) }
				_ = externalArray.SetArrayAt([]int64{0}, runtime.Long(77))
				_ = externalArray.SetArrayAt([]int64{1}, runtime.Long(20))
				coordinator.arrayValues["array-A1"] = externalArray
				coordinator.arrayMetadata["array-A1"] = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds}
			}
			arrayReference := &atomicHostArrayTransactionReference{
				atomicHostTransactionReference: &atomicHostTransactionReference{
					coordinator: coordinator, domain: "workbook-1",
					location: runtime.HostArgumentTransactionLocation{Identity: "array-A1", Handle: "opaque:array-A1"},
				},
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			}
			scalarReference := &atomicHostTransactionReference{
				coordinator: coordinator, domain: "workbook-1",
				location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"},
			}
			_, _, err = evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: arrayReference},
				{Value: runtime.Empty(), Reference: scalarReference},
			})
			if !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
				t.Fatalf("invoke error = %v, want transaction conflict", err)
			}
			if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
				t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
					coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
			}

			scalar, conversionErr := coordinator.values["cell-B1"].Int64()
			if conversionErr != nil { t.Fatalf("read final scalar: %v", conversionErr) }
			if conflictLocation == "cell-B1" {
				if scalar != 99 { t.Fatalf("conflicting scalar = %d, want competing value 99", scalar) }
			} else if scalar != 5 {
				t.Fatalf("non-conflicting scalar = %d, want original value 5 (staged increment must not leak)", scalar)
			}

			finalArray := coordinator.arrayValues["array-A1"]
			finalBounds, boundsErr := finalArray.ArrayBounds()
			if boundsErr != nil { t.Fatalf("read final array bounds: %v", boundsErr) }
			if conflictLocation == "array-A1" {
				if !reflect.DeepEqual(finalBounds, bounds) { t.Fatalf("competing array bounds = %#v, want %#v", finalBounds, bounds) }
				got, getErr := finalArray.ArrayAt([]int64{0})
				if getErr != nil { t.Fatalf("read competing array element: %v", getErr) }
				value, intErr := got.Int64()
				if intErr != nil || value != 77 { t.Fatalf("competing array element = %d, %v; want 77", value, intErr) }
			} else {
				if !reflect.DeepEqual(finalBounds, bounds) { t.Fatalf("non-conflicting array bounds = %#v, want original %#v (staged ReDim must not leak)", finalBounds, bounds) }
				got, getErr := finalArray.ArrayAt([]int64{0})
				if getErr != nil { t.Fatalf("read original array element: %v", getErr) }
				value, intErr := got.Int64()
				if intErr != nil || value != 10 { t.Fatalf("non-conflicting array element = %d, %v; want original 10", value, intErr) }
			}
			if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) {
				t.Fatalf("array metadata bounds = %#v, want original %#v", coordinator.arrayMetadata["array-A1"].Bounds, bounds)
			}
		})
	}
}


func TestHostProcedureDoesNotRollbackWhenCommitReturnsContextCanceled(t *testing.T) {
	const moduleName = "HostTransactionCommitCanceled"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	commitErr := context.Canceled
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		commitErr: commitErr,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		moduleName,
		"Increment",
		[]HostCallArgument{{Value:runtime.Empty(), Reference:reference}},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invocation error = %v, want context.Canceled", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want unchanged value 10 after definite Commit failure", got)
	}
}


func TestHostProcedurePreservesCanceledAndUnknownCommitOutcomeTogether(t *testing.T) {
	const moduleName = "HostTransactionCanceledUnknownOutcome"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	adapterErr := errors.Join(
		context.Canceled,
		fmt.Errorf("%w: transport closed after dispatch", runtime.ErrHostArgumentCommitOutcomeUnknown),
	)
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1":runtime.Long(40)},
		commitErr: adapterErr,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		moduleName,
		"Increment",
		[]HostCallArgument{{Value:runtime.Empty(), Reference:reference}},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invoke error = %v, want context.Canceled preserved", err)
	}
	if !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invoke error = %v, want unknown Commit outcome preserved", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want terminal unknown publication state", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and successful Close", outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedureRetainsFailedTransactionCloseUntilContextTeardownRetry(t *testing.T) {
	firstCloseErr := errors.New("transaction Close failed at invocation boundary")
	secondCloseErr := errors.New("transaction Close failed during first context teardown")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
		closeErrs: []error{firstCloseErr, secondCloseErr, nil},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1", location: location}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TransactionCloseRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments("TransactionCloseRetry", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(invokeErr, firstCloseErr) {
		t.Fatalf("invocation error = %v, want first Close failure", invokeErr)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup callbacks = %d, want 1", len(ctx.pendingTransactionCleanup))
	}
	if coordinator.closeCalls != 1 {
		t.Fatalf("Close calls after invocation = %d, want 1", coordinator.closeCalls)
	}

	if err := ctx.Close(); !errors.Is(err, secondCloseErr) {
		t.Fatalf("first context Close = %v, want second Close failure", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 || ctx.closed {
		t.Fatal("failed context cleanup was not retained for another Close attempt")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should finish retained transaction cleanup: %v", err)
	}
	if coordinator.closeCalls != 3 {
		t.Fatalf("transaction Close calls = %d, want initial failure plus two context retries", coordinator.closeCalls)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 {
		t.Fatalf("terminal transaction calls after cleanup retries = Commit:%d Rollback:%d, want 1/0", coordinator.commitCalls, coordinator.rollbackCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed {
		t.Fatal("successful retry did not discharge transaction cleanup and close context")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated completed context Close: %v", err)
	}
	if coordinator.closeCalls != 3 {
		t.Fatalf("repeated completed Close invoked adapter again: %d", coordinator.closeCalls)
	}
}


func TestHostProcedureRetainsPanickingTransactionCloseForContextRetry(t *testing.T) {
	closePanic := errors.New("transaction Close panic cause")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
		panicCloseCause: closePanic,
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1", location: location}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TransactionClosePanicRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments("TransactionClosePanicRetry", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(invokeErr, closePanic) || !strings.Contains(invokeErr.Error(), "Close panicked") {
		t.Fatalf("invocation error = %v, want contextual Close panic preserving cause", invokeErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(invokeErr, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", invokeErr)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitted || transactionErr.Outcome.CloseSucceeded || !errors.Is(transactionErr.Outcome.CloseError, closePanic) {
		t.Fatalf("original transaction outcome = %#v, want committed with original Close panic", transactionErr.Outcome)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup callbacks = %d, want 1", len(ctx.pendingTransactionCleanup))
	}
	coordinator.panicCloseCause = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry transaction after panic: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial panic plus successful context retry", coordinator.closeCalls)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitted || transactionErr.Outcome.CloseSucceeded || !errors.Is(transactionErr.Outcome.CloseError, closePanic) {
		t.Fatalf("context retry mutated original invocation outcome: %#v", transactionErr.Outcome)
	}
	if !ctx.closed || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("context cleanup after retry: closed=%v pending=%d, want true/0", ctx.closed, len(ctx.pendingTransactionCleanup))
	}
}


type closeThenPanicHostArgumentTransaction struct {
	runtime.HostArgumentTransaction
	panicCause error
	panicked   bool
}

func (tx *closeThenPanicHostArgumentTransaction) Close() error {
	err := tx.HostArgumentTransaction.Close()
	if !tx.panicked {
		tx.panicked = true
		panic(tx.panicCause)
	}
	return err
}

type partialBeginOperationClosePanicCoordinator struct {
	*atomicHostTransactionCoordinator
	panicCause error
}

func (c *partialBeginOperationClosePanicCoordinator) BeginOperation(
	ctx context.Context,
	domain string,
	operation runtime.HostArgumentTransactionOperation,
	locations []runtime.HostArgumentTransactionLocation,
) (runtime.HostArgumentTransaction, error) {
	tx, err := c.atomicHostTransactionCoordinator.BeginOperation(ctx, domain, operation, locations)
	if tx == nil {
		return nil, err
	}
	return &closeThenPanicHostArgumentTransaction{
		HostArgumentTransaction: tx,
		panicCause:              c.panicCause,
	}, err
}

func TestRecoverableBeginOperationRetainsPartialHandleWhenClosePanics(t *testing.T) {
	const moduleName = "RecoverablePartialBeginOperation"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := evaluation.RegisterModule(&ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}

	beginErr := errors.New("recoverable BeginOperation reservation initialization failed")
	closePanic := errors.New("recoverable partial handle Close panic")
	base := &atomicHostTransactionCoordinator{
		values:                       map[string]runtime.Variant{"cell-A1": runtime.Long(73)},
		versions:                     map[string]uint64{"cell-A1": 9},
		beginErr:                     beginErr,
		returnTransactionOnBeginError: true,
	}
	coordinator := &partialBeginOperationClosePanicCoordinator{
		atomicHostTransactionCoordinator: base,
		panicCause:                       closePanic,
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain:      "workbook-1",
		location:    location,
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(),
		"operation-partial-begin-0001",
		[]byte("request-version=1"),
		moduleName,
		"Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(err, beginErr) {
		t.Fatalf("invocation error = %v, want BeginOperation error", err)
	}
	if !errors.Is(err, closePanic) {
		t.Fatalf("invocation error = %v, want partial transaction Close panic", err)
	}
	if base.operationCalls != 1 || base.beginCalls != 1 {
		t.Fatalf("BeginOperation/Begin calls = %d/%d, want 1/1", base.operationCalls, base.beginCalls)
	}
	if base.rollbackCalls != 0 || base.closeCalls != 1 {
		t.Fatalf("Rollback/Close calls = %d/%d, want 0/1", base.rollbackCalls, base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want 1", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := base.values["cell-A1"].Int64(); got != 73 {
		t.Fatalf("Host value = %d, want unchanged 73", got)
	}
	if err := evaluation.Close(); err != nil {
		t.Fatalf("EvaluationContext cleanup retry: %v", err)
	}
	if base.closeCalls != 2 {
		t.Fatalf("Close calls after teardown retry = %d, want 2", base.closeCalls)
	}
}

func TestRecoverableBeginOperationPanicLeavesUnreturnedResourcesAdapterOwned(t *testing.T) {
	const moduleName = "RecoverableBeginOperationPanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := evaluation.RegisterModule(&ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}
	base := &atomicHostTransactionCoordinator{
		values:                    map[string]runtime.Variant{"cell-A1": runtime.Long(12)},
		versions:                  map[string]uint64{"cell-A1": 2},
		panicBeginAfterAllocation: true,
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{
		coordinator: base,
		domain:      "workbook-1",
		location:    location,
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(),
		"operation-begin-panic-0001",
		[]byte("request-version=1"),
		moduleName,
		"Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil || !strings.Contains(err.Error(), "BeginOperation panicked") {
		t.Fatalf("invocation error = %v, want BeginOperation panic", err)
	}
	if base.operationCalls != 1 || base.beginCalls != 1 || base.orphanedBeginResources != 1 {
		t.Fatalf("operation/begin/orphaned resources = %d/%d/%d, want 1/1/1", base.operationCalls, base.beginCalls, base.orphanedBeginResources)
	}
	if base.rollbackCalls != 0 || base.closeCalls != 0 {
		t.Fatalf("Rollback/Close calls = %d/%d, want 0/0 because no handle was returned", base.rollbackCalls, base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 0 {
		t.Fatalf("pending cleanup callbacks = %d, want 0 when no handle was returned", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := base.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want unchanged 12", got)
	}
}

func TestHostProcedurePassesCallerOperationIdentityToRecoverableCoordinator(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(4)},
		versions: map[string]uint64{"cell-A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1", location: location}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "RecoverableOperation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}
	metadata := []byte("request-version=7;business-key=invoice-42")
	_, _, err := ctx.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(), "operation-2026-00042", metadata, "RecoverableOperation", "Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("recoverable invocation: %v", err)
	}
	if coordinator.operationCalls != 1 || coordinator.beginCalls != 1 {
		t.Fatalf("operation Begin calls = %d, legacy Begin calls = %d, want 1/1", coordinator.operationCalls, coordinator.beginCalls)
	}
	got := coordinator.lastOperation
	if got.OperationID != "operation-2026-00042" {
		t.Fatalf("operation ID = %q", got.OperationID)
	}
	if got.OperationKind != "vba-procedure-call" || got.ModuleName != "recoverableoperation" || got.ProcedureName != "increment" {
		t.Fatalf("operation descriptor = %+v", got)
	}
	if got.Fingerprint == "" || len(got.Fingerprint) != 64 {
		t.Fatalf("fingerprint = %q, want SHA-256 hex", got.Fingerprint)
	}
	if string(got.Metadata) != string(metadata) {
		t.Fatalf("operation metadata = %q, want %q", got.Metadata, metadata)
	}
	metadata[0] = 'X'
	if got.Metadata[0] == 'X' {
		t.Fatal("coordinator operation metadata aliases caller memory")
	}
}

func TestHostProcedureInvocationFingerprintBindsMetadataAndTargetLocations(t *testing.T) {
	locations := []runtime.HostArgumentTransactionLocation{
		{Identity: "cell-A1", Handle: "handle-a"},
		{Identity: "cell-B2", Handle: "handle-b"},
	}
	base := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations, []byte("payload-a"))
	if base == "" {
		t.Fatal("fingerprint is empty")
	}
	same := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations, []byte("payload-a"))
	if same != base {
		t.Fatalf("same invocation fingerprint changed: %q != %q", same, base)
	}
	differentMetadata := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations, []byte("payload-b"))
	if differentMetadata == base {
		t.Fatal("different canonical metadata produced the same fingerprint")
	}
	differentLocation := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations[:1], []byte("payload-a"))
	if differentLocation == base {
		t.Fatal("different target locations produced the same fingerprint")
	}
}


func TestHostProcedureInvocationFingerprintBindsEveryExecutionNamespace(t *testing.T) {
	locations := []runtime.HostArgumentTransactionLocation{
		{Identity: "cell-A1", Handle: "opaque-A1"},
	}
	base := fingerprintHostArgumentInvocation(
		"coordinator-A", "workbook-A", "vba-procedure-call",
		"module-A", "procedure-A", locations, []byte("canonical-request"),
	)
	if base == "" {
		t.Fatal("base fingerprint is empty")
	}
	cases := []struct {
		name string
		got  string
	}{
		{
			name: "coordinator",
			got: fingerprintHostArgumentInvocation(
				"coordinator-B", "workbook-A", "vba-procedure-call",
				"module-A", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "domain",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-B", "vba-procedure-call",
				"module-A", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "operation kind",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-A", "different-operation",
				"module-A", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "module",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-A", "vba-procedure-call",
				"module-B", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "procedure",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-A", "vba-procedure-call",
				"module-A", "procedure-B", locations, []byte("canonical-request"),
			),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got == "" || tc.got == base {
				t.Fatalf("changing %s did not change the invocation fingerprint: %q", tc.name, tc.got)
			}
		})
	}
}



func TestHostProcedureArrayStagePanicAfterPartialMutationRollsBackValueAndMetadataBuffers(t *testing.T) {
	const moduleName = "HostArrayStagePanicPartialMutation"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("array adapter panicked after writing staging buffers")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues: map[string]runtime.Variant{"array-A1": value},
		arrayMetadata: map[string]runtime.ArrayArgumentMetadata{
			"array-A1": {ElementDefault: runtime.Long(0), Bounds: bounds},
		},
		panicStageArrayCause: panicCause,
		stageArrayMutateBeforeFailure: true,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference: &atomicHostTransactionReference{
			coordinator: coordinator,
			domain: "workbook-1",
			location: runtime.HostArgumentTransactionLocation{Identity: "array-A1", Handle: "opaque:array-A1"},
		},
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	_, _, err = evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want array Stage panic cause", err)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain transaction handle")
	}
	if len(coordinator.lastTransaction.stagedArrays) != 0 ||
		len(coordinator.lastTransaction.stagedArrayMetadata) != 0 {
		t.Errorf("private staged array state after Rollback = %d/%d, want 0/0",
			len(coordinator.lastTransaction.stagedArrays), len(coordinator.lastTransaction.stagedArrayMetadata))
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
		t.Errorf("published array bounds after panic = %#v, %v; want %#v", gotBounds, boundsErr, bounds)
	}
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) {
		t.Errorf("published array metadata after panic = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, bounds)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRolledBack ||
		!transactionErr.Outcome.RollbackAttempted || !transactionErr.Outcome.RollbackSucceeded ||
		transactionErr.Outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want successful rollback and no Commit", transactionErr.Outcome)
	}
	if coordinator.stageArrayCalls != 1 || coordinator.rollbackCalls != 1 || coordinator.commitCalls != 0 {
		t.Errorf("StageArray/Rollback/Commit calls = %d/%d/%d, want 1/1/0",
			coordinator.stageArrayCalls, coordinator.rollbackCalls, coordinator.commitCalls)
	}
}


// A Host argument supplied to a ByVal parameter is a value snapshot even when
// the same adapter reference is also supplied to a ByRef parameter. The local
// ByVal reassignment must not join the ByRef alias group or be written back.
func TestHostProcedureMixedByValAndByRefSameReferenceKeepsValueSemantics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMixedByValByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "actual", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "snapshot = snapshot + 100: actual = actual + snapshot"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0, 4)
	reference := &transactionalHostScalarReference{
		identity: "mixed-byval-byref-cell",
		value: runtime.Long(5),
		failAt: map[int]error{},
		panicAt: map[int]any{},
		events: &events,
		name: "shared",
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostMixedByValByRef", "Mutate", []HostCallArgument{
		// A ByVal parameter is a value input: it may not carry a Host storage
		// reference even when the same adapter location is also supplied ByRef.
		{Value: runtime.Long(5)},
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef procedure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 110 {
		t.Fatalf("Host value = %d, want 110 (ByRef receives the original cell plus the local ByVal snapshot)", got)
	}
	if reference.reads != 1 {
		t.Fatalf("Host reads = %d, want 1 (only the ByRef staging read)", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes = %d, want exactly one ByRef publication", reference.writes)
	}
	if len(events) != 1 || events[0] != "shared:1" {
		t.Fatalf("Host write events = %#v, want only the ByRef write", events)
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
}


type sharedLegacyAliasScalarReference struct {
	identity string
	value *runtime.Variant
	name string
	reads int
	writes int
	failWrites map[int]error
	errorAfterWrites map[int]error
	panicWrites map[int]any
	events *[]string
}

func (r *sharedLegacyAliasScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *sharedLegacyAliasScalarReference) Write(value runtime.Variant) error {
	r.writes++
	if r.events != nil {
		*r.events = append(*r.events, fmt.Sprintf("%s:%d", r.name, r.writes))
	}
	if err := r.failWrites[r.writes]; err != nil {
		return err
	}
	*r.value = value.Clone()
	if panicValue, ok := r.panicWrites[r.writes]; ok {
		panic(panicValue)
	}
	if err := r.errorAfterWrites[r.writes]; err != nil {
		return err
	}
	return nil
}

func (r *sharedLegacyAliasScalarReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// A later distinct location fails after the earlier canonical alias group has
// been published. Compensation must visit each physical location once, in
// reverse order, and must never write through a duplicate alias wrapper.
func TestHostProcedureWriteFailureCompensatesDistinctAliasGroupsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctAliasRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location write failed")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{1: writeFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostDistinctAliasRollback", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second distinct location write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("primary write failure = %#v, want argument 3 and original cause", writeErr)
	}
	if len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("rollback errors = %#v, want successful compensation", writeErr.RollbackErrors)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("successful compensation must report consistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 {
		t.Fatalf("Read calls first/alias/second = %d/%d/%d, want 1/0/1", first.reads, alias.reads, second.reads)
	}
	if first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("Write calls first/alias/second = %d/%d/%d, want 2/0/2", first.writes, alias.writes, second.writes)
	}
	if got, _ := shared.Int64(); got != 1 {
		t.Fatalf("shared aliased storage = %d, want restored original 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second storage = %d, want original 2", got)
	}
}


func TestHostProcedureAliasGroupCompensationFailureIsReportedOnceAtCanonicalInput(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctAliasRollbackFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	rollbackFailure := errors.New("canonical alias storage rollback failed")
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{2: rollbackFailure},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location write failed")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{1: writeFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostDistinctAliasRollbackFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected primary write and canonical compensation failures")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("primary write failure = %#v, want argument 3 and original cause", writeErr)
	}
	if len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback errors = %#v, want exactly one canonical alias-group failure", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 || !errors.Is(err, rollbackFailure) {
		t.Fatalf("rollback error = %#v, want canonical first input 1 and original cause", writeErr.RollbackErrors[0])
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed canonical compensation must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 {
		t.Fatalf("Read calls first/alias/second = %d/%d/%d, want 1/0/1", first.reads, alias.reads, second.reads)
	}
	if first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("Write calls first/alias/second = %d/%d/%d, want 2/0/2", first.writes, alias.writes, second.writes)
	}
	if got, _ := shared.Int64(); got != 31 {
		t.Fatalf("shared storage after failed compensation = %d, want partially committed 31", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second storage after compensation = %d, want original 2", got)
	}
}


func TestHostProcedureAliasGroupCompensationPanicIsReportedOnceAtCanonicalInput(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctAliasRollbackPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	panicCause := errors.New("canonical alias rollback panicked after mutation")
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{}, panicWrites: map[int]any{2: panicCause},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{}, panicWrites: map[int]any{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location write failed")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{1: writeFailure}, panicWrites: map[int]any{},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostDistinctAliasRollbackPanic", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected primary write failure and canonical rollback panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("primary failure = %#v, want argument 3", writeErr)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one canonical input 1 failure", writeErr.RollbackErrors)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(err, &adapterPanic) || !errors.Is(err, panicCause) {
		t.Fatalf("rollback panic not preserved in error chain: %v", err)
	}
	if adapterPanic.Operation != "Write rollback" {
		t.Fatalf("panic operation = %q, want Write rollback", adapterPanic.Operation)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("rollback panic must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 ||
		first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("canonical/alias/second I/O = read %d/%d/%d write %d/%d/%d",
			first.reads, alias.reads, second.reads, first.writes, alias.writes, second.writes)
	}
	// The fixture mutates the storage before panicking. The runtime must still
	// report an uncertain compensation outcome rather than infer success.
	if got, _ := shared.Int64(); got != 1 {
		t.Fatalf("shared value after panic-after-mutation = %d, want original 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second value = %d, want original 2", got)
	}
}


func TestHostProcedureLegacyWriteErrorAfterMutationCompensatesCurrentAliasLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLegacyWriteAfterMutation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{}, errorAfterWrites: map[int]error{}, panicWrites: map[int]any{},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{}, errorAfterWrites: map[int]error{}, panicWrites: map[int]any{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location mutated and then returned an error")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{},
		errorAfterWrites: map[int]error{1: writeFailure}, panicWrites: map[int]any{},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLegacyWriteAfterMutation", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected Host Write error after mutation")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v (%v), want primary failure at argument 3", writeErr, err)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("all legacy locations were compensated; rollback errors = %#v", writeErr.RollbackErrors)
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 ||
		first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("canonical/alias/second I/O = read %d/%d/%d write %d/%d/%d",
			first.reads, alias.reads, second.reads, first.writes, alias.writes, second.writes)
	}
	if got, _ := shared.Int64(); got != 1 {
		t.Fatalf("shared alias cell = %d, want restored 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("partially-mutated failing cell = %d, want restored 2", got)
	}
}


// ownedSnapshotArrayCoordinator models a Host adapter whose transactional
// ReadArray returns independently retained object-reference snapshots.
type ownedSnapshotArrayCoordinator struct {
	base *atomicHostTransactionCoordinator
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
}
func (c *ownedSnapshotArrayCoordinator) Identity() string { return "owned-snapshot-array-coordinator" }
func (c *ownedSnapshotArrayCoordinator) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	tx, err := c.base.Begin(ctx, domain, locations)
	if err != nil { return nil, err }
	return &ownedSnapshotArrayTransaction{HostArgumentTransaction: tx, value: c.value, metadata: c.metadata}, nil
}
type ownedSnapshotArrayTransaction struct {
	runtime.HostArgumentTransaction
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
}
func (tx *ownedSnapshotArrayTransaction) ReadArray(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, runtime.ArrayArgumentMetadata, error) {
	value, err := runtime.CloneOwnedObjectReferences(tx.value)
	if err != nil { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err }
	metadata := tx.metadata.Clone()
	metadata.ElementDefault, err = runtime.CloneOwnedObjectReferences(tx.metadata.ElementDefault)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(value)
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err
	}
	return value, metadata, nil
}
func (tx *ownedSnapshotArrayTransaction) StageArray(ctx context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) error {
	arrayTx, ok := tx.HostArgumentTransaction.(runtime.HostArgumentArrayTransaction)
	if !ok { return errors.New("underlying transaction does not support arrays") }
	return arrayTx.StageArray(ctx, location, value, metadata)
}
var _ runtime.HostArgumentTransactionCoordinator = (*ownedSnapshotArrayCoordinator)(nil)
var _ runtime.HostArgumentArrayTransaction = (*ownedSnapshotArrayTransaction)(nil)

func newOwnedObjectArrayTransactionFixture(t *testing.T, readMetadata runtime.ArrayArgumentMetadata) (*EvaluationContext, *ownedSnapshotArrayCoordinator, *atomicHostArrayTransactionReference, *hostStageReferenceOwner) {
	t.Helper()
	const moduleName = "HostOwnedObjectArrayTransaction"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name: moduleName, Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Object"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, ""),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	object := &hostStageReferenceOwner{}
	bounds := []runtime.ArrayBound{{Lower:0, Upper:0}}
	// ArrayWithBounds already seeds every element with the object, so the
	// fixture must not additionally SetArrayAt: that would acquire a lease the
	// fixture never releases (it is not an owned Host snapshot).
	value, err := runtime.ArrayWithBounds(bounds, runtime.ObjectValue(object))
	if err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{ElementDefault:runtime.ObjectValue(object), Bounds:bounds}
	readMetadata.ElementDefault = runtime.ObjectValue(object)
	base := &atomicHostTransactionCoordinator{
		arrayValues: map[string]runtime.Variant{"array-owned":value},
		arrayMetadata: map[string]runtime.ArrayArgumentMetadata{"array-owned":metadata},
	}
	coordinator := &ownedSnapshotArrayCoordinator{base:base, value:value, metadata:readMetadata}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-owned", Handle:"opaque:array-owned"},
		},
		metadata:metadata,
	}
	return evaluation, coordinator, reference, object
}

func TestHostProcedureTransactionalReadArrayReleasesOwnedElementAndDefaultSnapshots(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower:0, Upper:0}}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault:runtime.Empty(), Bounds:bounds}
	evaluation, coordinator, reference, owner := newOwnedObjectArrayTransactionFixture(t, metadata)
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostOwnedObjectArrayTransaction", "Touch", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke object array transaction: %v", err) }
	if coordinator.base.beginCalls != 1 || coordinator.base.commitCalls != 1 || coordinator.base.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/close = %d/%d/%d, want 1/1/1", coordinator.base.beginCalls, coordinator.base.commitCalls, coordinator.base.closeCalls)
	}
	owner.mu.Lock()
	active, releases := owner.active, owner.releases
	owner.mu.Unlock()
	// The fixture shares one object between the array element and the array's
	// element default, so every owned clone of the snapshot counts twice:
	// ReadArray transfers 2 leases for the value plus 1 for the metadata
	// default, and initializeOwned retains two independent copies (4 leases).
	// Successful teardown must release all seven.
	if active != 0 || releases != 7 {
		t.Fatalf("object leases after successful array invocation = (active=%d, releases=%d), want (0, 7)", active, releases)
	}
}

func TestHostProcedureTransactionalReadArrayReleasesSnapshotsWhenMetadataValidationFails(t *testing.T) {
	// The Host's preflight declaration is valid, but the atomic ReadArray
	// snapshot returns different bounds. Both owned outputs must be released
	// even though the interpreter rejects the snapshot before creating a stage.
	malformed := runtime.ArrayArgumentMetadata{ElementDefault:runtime.Empty(), Bounds:[]runtime.ArrayBound{{Lower:1, Upper:1}}}
	evaluation, coordinator, reference, owner := newOwnedObjectArrayTransactionFixture(t, malformed)
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostOwnedObjectArrayTransaction", "Touch", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err == nil || !strings.Contains(err.Error(), "metadata changed") {
		t.Fatalf("invoke error = %v, want transactional array metadata mismatch", err)
	}
	if coordinator.base.beginCalls != 1 || coordinator.base.commitCalls != 0 || coordinator.base.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/close = %d/%d/%d, want 1/0/1", coordinator.base.beginCalls, coordinator.base.commitCalls, coordinator.base.closeCalls)
	}
	owner.mu.Lock()
	active, releases := owner.active, owner.releases
	owner.mu.Unlock()
	if active != 0 || releases != 3 {
		t.Fatalf("object leases after rejected ReadArray snapshot = (active=%d, releases=%d), want (0, 3)", active, releases)
	}
}


func TestHostProcedureTransactionalReadArrayRetriesFailedObjectLeaseReleaseOnContextClose(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower:0, Upper:0}}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault:runtime.Empty(), Bounds:bounds}
	evaluation, _, reference, owner := newOwnedObjectArrayTransactionFixture(t, metadata)
	owner.mu.Lock()
	owner.failReleases = 3
	owner.mu.Unlock()
	_, _, invokeErr := evaluation.InvokePublicProcedureWithHostArguments("HostOwnedObjectArrayTransaction", "Touch", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if invokeErr == nil || !strings.Contains(invokeErr.Error(), "release Host ByRef staged object references") {
		t.Fatalf("invoke error = %v, want staged object cleanup failure", invokeErr)
	}
	if len(evaluation.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanup = %d, want one retry obligation", len(evaluation.pendingHostLeaseCleanup))
	}
	owner.mu.Lock()
	active, releases := owner.active, owner.releases
	owner.mu.Unlock()
	if active != 3 || releases != 4 {
		t.Fatalf("leases before context retry = (active=%d, releases=%d), want (3, 4)", active, releases)
	}
	if err := evaluation.Close(); err != nil {
		t.Fatalf("retry pending Host lease cleanup during EvaluationContext.Close: %v", err)
	}
	owner.mu.Lock()
	active, releases = owner.active, owner.releases
	owner.mu.Unlock()
	if active != 0 || releases != 7 {
		t.Fatalf("leases after context retry = (active=%d, releases=%d), want (0, 7)", active, releases)
	}
}

// Source: internal/interpreter/host_procedure_versioned_array_alias_test.go
// Passing the same versioned Host array to two ByRef parameters must produce
// one coherent VBA working location and one atomic Host compare-and-write.
// Both parameter names must observe ReDim and element writes through the alias.
func TestHostProcedureVersionedArrayDuplicateByRefAliasesShareOneCommit(t *testing.T) {
	const moduleName = "HostVersionedArrayDuplicateAliases"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAliases", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"),
				arrayParameter("second"),
			}, nil, "ReDim Preserve first(-1 To 2): first(2) = 40: second(2) = second(2) + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &versionedHostArrayTestReference{
		identity: "one-host-array-location",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: initialBounds,
			ElementTypeIdentity: "host-long-alias-test-v1",
		},
		version: "v1",
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "MutateAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host array parameters: %v", err)
	}

	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	if !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host array metadata bounds = %#v; want %#v", storage.metadata.Bounds, wantBounds)
	}
	got, err := storage.value.ArrayAt([]int64{2})
	if err != nil {
		t.Fatalf("read aliased ReDim element: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("Host array element 2 = %v, %v; want 42 after both aliases mutate one working copy", got, numberErr)
	}
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 || storage.legacyReads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d; want 1/1/0/0",
			storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("Host array version = %q; want v1-next", storage.version)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		if argument.Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated argument %d kind = %s; want Array", index+1, argument.Value.Kind())
		}
		bounds, boundsErr := argument.Value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
			t.Fatalf("updated argument %d bounds = %#v, %v; want %#v", index+1, bounds, boundsErr, wantBounds)
		}
	}
}

// Source: internal/interpreter/host_procedure_versioned_array_test.go
type versionedHostArrayTestReference struct {
	identity                string
	value                   runtime.Variant
	metadata                runtime.ArrayArgumentMetadata
	version                 string
	snapshotCalls           int
	metadataCalls           int
	compareCalls            int
	emptyCommitToken        bool
	emptyTokenOnCompareCall int
	legacyReads             int
	legacyWrites            int
	conflictOnFirstCompare  bool
	conflictOnCompareCall   int
	compareErrorOnCall      int
	compareError             error
	panicOnCompareCall       int
	comparePanicValue        any
	externalValue           runtime.Variant
	externalMetadata        runtime.ArrayArgumentMetadata
}

func (r *versionedHostArrayTestReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *versionedHostArrayTestReference) Read() (runtime.Variant, error) {
	r.legacyReads++
	return r.value.Clone(), nil
}
func (r *versionedHostArrayTestReference) Write(value runtime.Variant) error {
	r.legacyWrites++
	r.value = value.Clone()
	return nil
}
func (r *versionedHostArrayTestReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.metadata.Clone(), nil
}
func (r *versionedHostArrayTestReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotCalls++
	return r.value.Clone(), r.metadata.Clone(), r.version, nil
}
func (r *versionedHostArrayTestReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.compareCalls++
	if r.panicOnCompareCall > 0 && r.compareCalls == r.panicOnCompareCall {
		// Simulate an adapter whose mutation outcome becomes unknown because it
		// panics after the backing store accepted the replacement.
		r.value = value.Clone()
		r.metadata = metadata.Clone()
		r.version = r.version + "-panic-committed"
		panic(r.comparePanicValue)
	}
	if r.compareErrorOnCall > 0 && r.compareCalls == r.compareErrorOnCall {
		return r.version, r.compareError
	}
	if (r.conflictOnFirstCompare && r.compareCalls == 1) || (r.conflictOnCompareCall > 0 && r.compareCalls == r.conflictOnCompareCall) {
		r.value = r.externalValue.Clone()
		r.metadata = r.externalMetadata.Clone()
		r.version = r.version + "-external"
		return r.version, runtime.ErrHostArrayVersionConflict
	}
	if expected != r.version {
		return r.version, runtime.ErrHostArrayVersionConflict
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version = r.version + "-next"
	if (r.emptyCommitToken && r.compareCalls == 1) || (r.emptyTokenOnCompareCall > 0 && r.compareCalls == r.emptyTokenOnCompareCall) {
		return "", nil
	}
	return r.version, nil
}

var _ runtime.VersionedArrayArgumentReference = (*versionedHostArrayTestReference)(nil)

func newVersionedArrayTestFixture(t *testing.T, moduleName, body string, withMarker bool) (*EvaluationContext, *versionedHostArrayTestReference, *transactionalHostScalarReference) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	params := []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}}}
	if withMarker {
		params = append(params, &ast.Parameter{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef})
	}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{-1}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	array := &versionedHostArrayTestReference{
		identity: "versioned-" + moduleName,
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	events := []string{}
	marker := &transactionalHostScalarReference{
		identity: "marker-" + moduleName,
		value: runtime.Long(5),
		failAt: map[int]error{},
		events: &events,
		name: "marker",
	}
	return ctx, array, marker
}

func TestHostProcedureVersionedArrayUsesAtomicSnapshotAndCASForReDim(t *testing.T) {
	const moduleName = "HostVersionedArrayReDim"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	gotBounds, err := array.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds) }
	if !reflect.DeepEqual(array.metadata.Bounds, wantBounds) { t.Fatalf("Host metadata bounds = %#v, want %#v", array.metadata.Bounds, wantBounds) }
	if array.snapshotCalls != 1 || array.compareCalls != 1 || array.legacyReads != 0 || array.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d, want 1/1/0/0", array.snapshotCalls, array.compareCalls, array.legacyReads, array.legacyWrites)
	}
	if array.version != "v1-next" { t.Fatalf("version = %q, want v1-next", array.version) }
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind { t.Fatalf("updated args = %#v", updated) }
}

func TestHostProcedureCommitsVersionedArrayAndScalarTogether(t *testing.T) {
	const moduleName = "HostMixedVersionedArrayScalarCommit"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	scalar := &versionedHostArgumentReference{value: runtime.Long(5)}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if err != nil {
		t.Fatalf("invoke mixed versioned arguments: %v", err)
	}
	if array.snapshotCalls != 1 || array.compareCalls != 1 {
		t.Fatalf("array snapshot/CAS = %d/%d, want 1/1", array.snapshotCalls, array.compareCalls)
	}
	if scalar.compareCalls != 1 || scalar.writes != 1 {
		t.Fatalf("scalar CAS/writes = %d/%d, want 1/1", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 6 {
		t.Fatalf("scalar Host value = %d, want 6", got)
	}
	value, getErr := array.value.ArrayAt([]int64{3})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, _ := value.Int64(); got != 44 {
		t.Fatalf("array(3) = %d, want 44", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
}


func TestHostProcedureRollsBackVersionedArrayWhenLaterScalarCASConflicts(t *testing.T) {
	const moduleName = "HostMixedVersionedArrayScalarRollback"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	scalar := &versionedHostArgumentReference{value: runtime.Long(5)}
	scalar.externalUpdateOnCall = 1

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want scalar CAS conflict", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v (%v), want scalar failure at input 2", writeErr, err)
	}
	if writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("array compensation should succeed: %#v", writeErr.RollbackErrors)
	}
	if array.compareCalls != 2 || array.version != "v1-next-next" {
		t.Fatalf("array CAS/version = %d/%q, want commit plus rollback", array.compareCalls, array.version)
	}
	if !reflect.DeepEqual(array.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array metadata after compensation = %#v, want original bounds", array.metadata.Bounds)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array bounds after compensation = %#v, %v", bounds, boundsErr)
	}
	if scalar.compareCalls != 1 || scalar.writes != 0 {
		t.Fatalf("scalar CAS/writes = %d/%d, want one conflicting CAS and no write", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 99 {
		t.Fatalf("external scalar update = %d, want preserved value 99", got)
	}
}


func TestHostProcedureVersionedArrayConflictPreservesExternalMutation(t *testing.T) {
	const moduleName = "HostVersionedArrayConflict"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	externalBounds := []runtime.ArrayBound{{Lower: 10, Upper: 11}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = external.SetArrayAt([]int64{10}, runtime.Long(777))
	array.conflictOnFirstCompare = true
	array.externalValue = external
	array.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionConflict) { t.Fatalf("error = %v, want array version conflict", err) }
	gotBounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, externalBounds) { t.Fatalf("external bounds overwritten: %#v, %v", gotBounds, boundsErr) }
	value, getErr := array.value.ArrayAt([]int64{10})
	if getErr != nil { t.Fatal(getErr) }
	if got, _ := value.Int64(); got != 777 { t.Fatalf("external value = %v, want 777", value) }
	if array.compareCalls != 1 || array.version != "v1-external" { t.Fatalf("compare calls/version = %d/%q", array.compareCalls, array.version) }
}

func TestHostProcedureVersionedArrayRollbackUsesPostCommitToken(t *testing.T) {
	const moduleName = "HostVersionedArrayRollback"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	marker.failAt[1] = errors.New("marker commit failed")
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil { t.Fatal("expected marker commit failure") }
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 { t.Fatalf("write error = %#v, %v", writeErr, err) }
	if writeErr.StorageMayBeInconsistent() { t.Fatalf("successful array rollback marked inconsistent: %#v", writeErr.RollbackErrors) }
	if array.compareCalls != 2 { t.Fatalf("array CAS calls = %d, want commit + rollback", array.compareCalls) }
	if array.version != "v1-next-next" { t.Fatalf("version after rollback = %q", array.version) }
	if !reflect.DeepEqual(array.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) { t.Fatalf("array metadata not restored: %#v", array.metadata) }
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) { t.Fatalf("array value not restored: %#v, %v", bounds, boundsErr) }
}


func TestHostProcedureVersionedArrayRejectsEmptySnapshotTokenBeforeVBA(t *testing.T) {
	const moduleName = "HostVersionedArrayEmptySnapshotToken"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	array.version = ""
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("error = %v, want invalid array version token", err)
	}
	if array.snapshotCalls != 1 || array.compareCalls != 0 || array.legacyReads != 0 || array.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d; VBA staging must not proceed", array.snapshotCalls, array.compareCalls, array.legacyReads, array.legacyWrites)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("Host value changed before VBA invocation: %#v, %v", bounds, boundsErr)
	}
}

func TestHostProcedureVersionedArrayEmptyCommitTokenReportsUncertainty(t *testing.T) {
	const moduleName = "HostVersionedArrayEmptyCommitToken"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	array.emptyCommitToken = true
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("error = %v, want invalid array version token", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("write error must report unknown storage state: %#v (%v)", writeErr, err)
	}
	if array.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want one; unsafe blind rollback must not occur", array.compareCalls)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
		t.Fatalf("successful but un-tokened commit value bounds = %#v, %v; want %#v", bounds, boundsErr, wantBounds)
	}
}


type legacyHostArrayAliasWrapper struct {
	storage *versionedHostArrayTestReference
	identity string
	metadataCalls int
}
func (r *legacyHostArrayAliasWrapper) ArgumentReferenceIdentity() string { return r.identity }
func (r *legacyHostArrayAliasWrapper) ArrayStorageIdentity() string { return r.identity }
func (r *legacyHostArrayAliasWrapper) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *legacyHostArrayAliasWrapper) Write(v runtime.Variant) error { return r.storage.Write(v) }
func (r *legacyHostArrayAliasWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.storage.ArrayMetadata()
}

type versionedHostArrayAliasWrapper struct {
	*legacyHostArrayAliasWrapper
}
func (r *versionedHostArrayAliasWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	return r.storage.ReadArrayWithMetadataAndVersion()
}
func (r *versionedHostArrayAliasWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	return r.storage.CompareAndWriteArray(expected, value, metadata)
}
var _ runtime.ArrayArgumentReferenceIdentity = (*legacyHostArrayAliasWrapper)(nil)
var _ runtime.VersionedArrayArgumentReference = (*versionedHostArrayAliasWrapper)(nil)

func TestHostProcedureVersionedArrayCapabilityNegotiatesAcrossAliasWrappers(t *testing.T) {
	const moduleName = "HostVersionedArrayAliasNegotiation"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = second(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{-1}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	storage := &versionedHostArrayTestReference{
		identity: "versioned-alias-shared",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	firstBase := &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity}
	secondBase := &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity}
	first := firstBase
	second := &versionedHostArrayAliasWrapper{legacyHostArrayAliasWrapper: secondBase}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "MutateAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil { t.Fatalf("invoke aliased versioned wrappers: %v", err) }
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 || storage.legacyReads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d, want 1/1/0/0", storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("metadata calls first/second = %d/%d, want 1/0", first.metadataCalls, second.metadataCalls)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) { t.Fatalf("metadata bounds = %#v, want %#v", storage.metadata.Bounds, wantBounds) }
	valueAtThree, err := storage.value.ArrayAt([]int64{3})
	if err != nil { t.Fatal(err) }
	if got, _ := valueAtThree.Int64(); got != 1 { t.Fatalf("array(3) = %v, want 1", valueAtThree) }
	if len(updated) != 2 { t.Fatalf("updated args = %d, want 2", len(updated)) }
	for i := range updated {
		b, err := updated[i].Value.ArrayBounds()
		if err != nil || !reflect.DeepEqual(b, wantBounds) { t.Fatalf("updated alias %d bounds = %#v, %v", i, b, err) }
	}
}



func TestHostProcedureVersionedArrayRollbackConflictPreservesExternalMutation(t *testing.T) {
	const moduleName = "HostVersionedArrayRollbackConflict"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	marker.failAt[1] = errors.New("marker commit failed")
	externalBounds := []runtime.ArrayBound{{Lower: 20, Upper: 21}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := external.SetArrayAt([]int64{20}, runtime.Long(909)); err != nil {
		t.Fatal(err)
	}
	array.conflictOnCompareCall = 2
	array.externalValue = external
	array.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v (%v), want marker failure at input 2", writeErr, err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback conflict must report uncertain storage: %#v", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 || !errors.Is(writeErr.RollbackErrors[0].Err, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("rollback error = %#v, want array CAS conflict at input 1", writeErr.RollbackErrors[0])
	}
	if array.compareCalls != 2 || array.version != "v1-next-external" {
		t.Fatalf("CAS calls/version = %d/%q, want 2/v1-next-external", array.compareCalls, array.version)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, externalBounds) {
		t.Fatalf("external bounds overwritten by rollback: %#v, %v", bounds, boundsErr)
	}
	value, getErr := array.value.ArrayAt([]int64{20})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, _ := value.Int64(); got != 909 {
		t.Fatalf("external value = %v, want 909", value)
	}
}

func TestHostProcedureVersionedArrayPreserveRetainsAllDimensionBounds(t *testing.T) {
	const moduleName = "HostVersionedArrayMultiDimensional"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef,
				Dimensions: []*ast.ArrayBound{{}, {}},
			}}, nil, "ReDim Preserve values(0 To 1, -1 To 3): values(1, 3) = 88"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1, 1}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	array := &versionedHostArrayTestReference{
		identity: "versioned-" + moduleName,
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if err != nil {
		t.Fatalf("invoke multidimensional array: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: -1, Upper: 3}}
	gotBounds, err := array.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	if !reflect.DeepEqual(array.metadata.Bounds, wantBounds) {
		t.Fatalf("metadata bounds = %#v, want %#v", array.metadata.Bounds, wantBounds)
	}
	cell, err := array.value.ArrayAt([]int64{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := cell.Int64(); got != 88 {
		t.Fatalf("values(1, 3) = %v, want 88", cell)
	}
	if array.snapshotCalls != 1 || array.compareCalls != 1 {
		t.Fatalf("snapshot/CAS calls = %d/%d, want 1/1", array.snapshotCalls, array.compareCalls)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated args = %#v", updated)
	}
}

func TestHostProcedureVersionedArrayEmptyRollbackTokenReportsUncertainty(t *testing.T) {
	const moduleName = "HostVersionedArrayEmptyRollbackToken"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	marker.failAt[1] = errors.New("marker commit failed")
	array.emptyTokenOnCompareCall = 2
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v (%v), want marker failure at input 2", writeErr, err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("empty rollback token must report uncertain storage: %#v", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 || !errors.Is(writeErr.RollbackErrors[0].Err, runtime.ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("rollback error = %#v, want invalid array token at input 1", writeErr.RollbackErrors[0])
	}
	if array.compareCalls != 2 {
		t.Fatalf("CAS calls = %d, want commit + rollback only", array.compareCalls)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("rollback value was not restored: %#v, %v", bounds, boundsErr)
	}
}

func TestHostProcedureVersionedArrayPreserveRetainsEnumAndUDTIdentity(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			moduleName := "HostVersionedArrayTyped" + kind
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			var elementType *ast.TypeReference
			var elementDefault runtime.Variant
			var identity string
			body := "ReDim Preserve values(-1 To 2): values(2) = 2"
			module := &ast.Module{Name: moduleName, Kind: ast.StandardModule}
			if kind == "Enum" {
				elementType = &ast.TypeReference{Name: "Mode"}
				module.Declarations = append(module.Declarations,
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}})
			} else {
				elementType = udtType("Record")
				body = "ReDim Preserve values(-1 To 2): values(2).Value = 77"
				module.Declarations = append(module.Declarations,
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}})
			}
			module.Declarations = append(module.Declarations, procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
				Name: "values", Type: elementType, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
			}}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(moduleName)]
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(elementType)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
					"Value": runtime.Long(0),
				})
			}
			if identity == "" {
				t.Fatal("typed declaration identity is empty")
			}
			bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			array := &versionedHostArrayTestReference{
				identity: "versioned-" + moduleName,
				value: value,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: elementDefault, ElementTypeIdentity: identity, Bounds: bounds,
				},
				version: "v1",
			}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: array},
			})
			if err != nil {
				t.Fatalf("invoke typed %s array: %v", kind, err)
			}
			if array.snapshotCalls != 1 || array.compareCalls != 1 {
				t.Fatalf("snapshot/CAS calls = %d/%d, want 1/1", array.snapshotCalls, array.compareCalls)
			}
			if array.metadata.ElementTypeIdentity != identity {
				t.Fatalf("metadata type identity = %q, want %q", array.metadata.ElementTypeIdentity, identity)
			}
			if array.metadata.ElementDefault.Kind() != elementDefault.Kind() {
				t.Fatalf("metadata element default kind = %s, want %s", array.metadata.ElementDefault.Kind(), elementDefault.Kind())
			}
			got, err := array.value.ArrayAt([]int64{2})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "Enum" {
				name, gotIdentity, tagged := got.EnumType()
				number, numberErr := got.Int64()
				if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 2 {
					t.Fatalf("Enum element = %v (%q/%q/%v), %v", got, name, gotIdentity, tagged, numberErr)
				}
			} else {
				name, nameErr := got.UserDefinedTypeName()
				gotIdentity, identityErr := got.UserDefinedTypeIdentity()
				field, fieldErr := got.Field("Value")
				number, numberErr := field.Int64()
				if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 77 {
					t.Fatalf("UDT element = %v identity=%q/%v field=%v/%v", got, gotIdentity, identityErr, field, numberErr)
				}
			}
		})
	}
}

func TestHostProcedureVersionedArrayRejectsInconsistentAtomicSnapshotBeforeExecution(t *testing.T) {
	const moduleName = "HostVersionedArrayInconsistentSnapshot"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "values(0) = 777: marker = marker + 1", true)
	array.metadata.Bounds = []runtime.ArrayBound{{Lower: 0, Upper: 2}}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil {
		t.Fatal("expected inconsistent Host array snapshot to be rejected")
	}
	if array.snapshotCalls != 1 || array.compareCalls != 0 || array.legacyReads != 0 || array.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy calls = %d/%d/%d/%d, want 1/0/0/0", array.snapshotCalls, array.compareCalls, array.legacyReads, array.legacyWrites)
	}
	if marker.writes != 0 {
		t.Fatalf("later Host argument was written before array snapshot validation: writes=%d", marker.writes)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker = %d, want unchanged 5", got)
	}
}


type orderedVersionedHostArrayAliasWrapper struct {
	*legacyHostArrayAliasWrapper
	name string
	operations *[]string
}

func (r *orderedVersionedHostArrayAliasWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	*r.operations = append(*r.operations, "snapshot:"+r.name)
	return r.storage.ReadArrayWithMetadataAndVersion()
}

func (r *orderedVersionedHostArrayAliasWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	*r.operations = append(*r.operations, "cas:"+r.name)
	return r.storage.CompareAndWriteArray(expected, value, metadata)
}

func TestHostProcedureVersionedArraySelectsFirstCapableAliasInArgumentOrder(t *testing.T) {
	const moduleName = "HostVersionedArrayOrderedAliasNegotiation"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = second(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &versionedHostArrayTestReference{
		identity: "versioned-array-ordered-alias",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	operations := []string{}
	first := &orderedVersionedHostArrayAliasWrapper{
		legacyHostArrayAliasWrapper: &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity},
		name: "first", operations: &operations,
	}
	second := &orderedVersionedHostArrayAliasWrapper{
		legacyHostArrayAliasWrapper: &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity},
		name: "second", operations: &operations,
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "MutateAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased versioned arrays: %v", err)
	}
	wantOperations := []string{"snapshot:first", "cas:first"}
	if !reflect.DeepEqual(operations, wantOperations) {
		t.Fatalf("selected array provider operations = %#v, want %#v", operations, wantOperations)
	}
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 || storage.legacyReads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d, want 1/1/0/0",
			storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("version = %q, want v1-next", storage.version)
	}
}


// changingSnapshotMetadataArrayReference simulates an Adapter whose declaration
// metadata changes between preflight and its atomic value/metadata/version read.
type changingSnapshotMetadataArrayReference struct {
	*versionedHostArrayTestReference
	snapshotMetadata runtime.ArrayArgumentMetadata
}

func (r *changingSnapshotMetadataArrayReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotCalls++
	return r.value.Clone(), r.snapshotMetadata.Clone(), r.version, nil
}

func TestHostProcedureVersionedArrayRejectsMetadataChangedAfterPreflight(t *testing.T) {
	const moduleName = "HostVersionedArrayMetadataChangedDuringSnapshot"
	ctx, storage, marker := newVersionedArrayTestFixture(t, moduleName, "values(0) = 777: marker = marker + 1", true)
	changedBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	reference := &changingSnapshotMetadataArrayReference{
		versionedHostArrayTestReference: storage,
		snapshotMetadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: changedBounds,
		},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil {
		t.Fatal("expected atomic snapshot metadata differing from preflight to be rejected")
	}
	if !strings.Contains(err.Error(), "metadata changed after declaration preflight") {
		t.Fatalf("error = %v, want metadata-change diagnostic", err)
	}
	if storage.metadataCalls != 1 || storage.snapshotCalls != 1 || storage.compareCalls != 0 {
		t.Fatalf("metadata/snapshot/CAS calls = %d/%d/%d, want 1/1/0",
			storage.metadataCalls, storage.snapshotCalls, storage.compareCalls)
	}
	if marker.writes != 0 {
		t.Fatalf("later Host argument was written despite rejected snapshot: writes=%d", marker.writes)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker = %d, want unchanged 5", got)
	}
	bounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("Host array changed before snapshot validation: %#v, %v", bounds, boundsErr)
	}
}

// TestHostProcedureVersionedArrayRejectsEverySnapshotMetadataDrift guards the
// complete metadata contract, not only bounds. Each snapshot remains internally
// valid so rejection specifically exercises preflight/snapshot equality.
func TestHostProcedureVersionedArrayRejectsEverySnapshotMetadataDrift(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*runtime.ArrayArgumentMetadata)
	}{
		{name: "fixed", mutate: func(m *runtime.ArrayArgumentMetadata) { m.Fixed = true }},
		{name: "element type identity", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ElementTypeIdentity = "host:Long:foreign" }},
		{name: "element default value", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ElementDefault = runtime.Long(1) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			moduleName := "HostVersionedArrayMetadataDrift" + strings.NewReplacer(" ", "", "-", "").Replace(test.name)
			ctx, storage, marker := newVersionedArrayTestFixture(t, moduleName, "values(0) = 777: marker = marker + 1", true)
			snapshotMetadata := storage.metadata.Clone()
			test.mutate(&snapshotMetadata)
			reference := &changingSnapshotMetadataArrayReference{
				versionedHostArrayTestReference: storage,
				snapshotMetadata:                snapshotMetadata,
			}

			_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: reference},
				{Value: runtime.Empty(), Reference: marker},
			})
			assertVersionedArrayMetadataDriftRejected(t, err, storage, marker)
		})
	}
}

func TestHostProcedureVersionedArrayRejectsObjectTypeMetadataDrift(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*runtime.ArrayArgumentMetadata)
	}{
		{name: "object type name", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ObjectTypeName = "Gadget" }},
		{name: "object type identity", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ObjectTypeIdentity = "project:Gadget" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			moduleName := "HostVersionedArrayObjectMetadataDrift" + strings.NewReplacer(" ", "", "-", "").Replace(test.name)
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
						Name: "values", Type: &ast.TypeReference{Name: "Variant"},
						Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
					}}, nil, "values(0) = values(0)"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
			if err != nil {
				t.Fatal(err)
			}
			storage := &versionedHostArrayTestReference{
				identity: "object-metadata-" + moduleName,
				value: value,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: runtime.Nothing(), Bounds: bounds,
					ObjectTypeName: "Widget", ObjectTypeIdentity: "project:Widget",
				},
				version: "v1",
			}
			snapshotMetadata := storage.metadata.Clone()
			test.mutate(&snapshotMetadata)
			reference := &changingSnapshotMetadataArrayReference{
				versionedHostArrayTestReference: storage,
				snapshotMetadata: snapshotMetadata,
			}
			_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: reference},
			})
			assertVersionedArrayMetadataDriftRejected(t, invokeErr, storage, nil)
		})
	}
}

func assertVersionedArrayMetadataDriftRejected(
	t *testing.T,
	err error,
	storage *versionedHostArrayTestReference,
	marker *transactionalHostScalarReference,
) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "metadata changed after declaration preflight") {
		t.Fatalf("error = %v, want metadata drift rejection", err)
	}
	if storage.metadataCalls != 1 || storage.snapshotCalls != 1 || storage.compareCalls != 0 {
		t.Fatalf("metadata/snapshot/CAS calls = %d/%d/%d, want 1/1/0",
			storage.metadataCalls, storage.snapshotCalls, storage.compareCalls)
	}
	if marker != nil {
		if marker.writes != 0 {
			t.Fatalf("later Host argument was written: writes=%d", marker.writes)
		}
		if got, _ := marker.value.Int64(); got != 5 {
			t.Fatalf("marker = %d, want unchanged 5", got)
		}
	}
	bounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || len(bounds) == 0 {
		t.Fatalf("Host array became invalid before snapshot validation: %#v, %v", bounds, boundsErr)
	}
}

type leaseArrayAliasWrapper struct {
	storage *versionedHostArrayTestReference
	transaction string
	held int
}

func (r *leaseArrayAliasWrapper) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *leaseArrayAliasWrapper) HostArgumentTransactionIdentity() string { return r.transaction }
func (r *leaseArrayAliasWrapper) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *leaseArrayAliasWrapper) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *leaseArrayAliasWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *leaseArrayAliasWrapper) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error { r.held--; return nil }, nil
}

type versionedArrayAliasWrapper struct {
	storage *versionedHostArrayTestReference
	transaction string
}

func (r *versionedArrayAliasWrapper) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *versionedArrayAliasWrapper) HostArgumentTransactionIdentity() string { return r.transaction }
func (r *versionedArrayAliasWrapper) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *versionedArrayAliasWrapper) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *versionedArrayAliasWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *versionedArrayAliasWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	return r.storage.ReadArrayWithMetadataAndVersion()
}
func (r *versionedArrayAliasWrapper) CompareAndWriteArray(version string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	return r.storage.CompareAndWriteArray(version, value, metadata)
}


type leaseArrayAliasWithoutTransactionIdentity struct {
	storage *versionedHostArrayTestReference
	held int
}

func (r *leaseArrayAliasWithoutTransactionIdentity) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *leaseArrayAliasWithoutTransactionIdentity) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *leaseArrayAliasWithoutTransactionIdentity) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *leaseArrayAliasWithoutTransactionIdentity) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *leaseArrayAliasWithoutTransactionIdentity) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error { r.held--; return nil }, nil
}

func TestHostProcedureRejectsArrayLeaseWithoutTransactionIdentityCapability(t *testing.T) {
	const moduleName = "HostArrayLeaseMissingTransactionIdentity"
	ctx, storage, _ := newVersionedArrayTestFixture(t, moduleName, "values(0) = values(0) + 1", false)
	lease := &leaseArrayAliasWithoutTransactionIdentity{storage: storage}
	versioned := &versionedArrayAliasWrapper{storage: storage, transaction: "host-array-tx"}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: lease},
		{Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported argument for missing lease transaction identity", err)
	}
	if storage.snapshotCalls != 0 || storage.compareCalls != 0 {
		t.Fatalf("array snapshot/CAS = %d/%d, want 0/0 before rejection", storage.snapshotCalls, storage.compareCalls)
	}
	if lease.held != 0 {
		t.Fatalf("lease held after rejection = %d, want 0", lease.held)
	}
}

func TestHostProcedureRequiresSharedTransactionIdentityForLeaseAndVersionedArrayAliases(t *testing.T) {
	for _, test := range []struct {
		name string
		leaseTransaction string
		arrayTransaction string
		wantError bool
	}{
		{name: "matching transaction", leaseTransaction: "host-tx-1", arrayTransaction: "host-tx-1"},
		{name: "different transaction", leaseTransaction: "host-tx-1", arrayTransaction: "host-tx-2", wantError: true},
		{name: "missing lease transaction", leaseTransaction: "", arrayTransaction: "host-tx-1", wantError: true},
		{name: "missing array transaction", leaseTransaction: "host-tx-1", arrayTransaction: "", wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			const moduleName = "HostArrayLeaseTransactionIdentity"
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
						{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					}, nil, "first(0) = first(0) + 1: second(1) = second(1) + 1"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
			_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
			storage := &versionedHostArrayTestReference{
				identity: "shared-array-" + test.name,
				value: value,
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
				version: "v1",
			}
			lease := &leaseArrayAliasWrapper{storage: storage, transaction: test.leaseTransaction}
			versioned := &versionedArrayAliasWrapper{storage: storage, transaction: test.arrayTransaction}
			_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: lease},
				{Value: runtime.Empty(), Reference: versioned},
			})
			if test.wantError {
				if invokeErr == nil || !strings.Contains(invokeErr.Error(), "same non-empty transaction identity") {
					t.Fatalf("error = %v, want shared transaction identity rejection", invokeErr)
				}
				if storage.snapshotCalls != 0 || storage.compareCalls != 0 {
					t.Fatalf("snapshot/CAS = %d/%d, want 0/0", storage.snapshotCalls, storage.compareCalls)
				}
				if lease.held != 0 { t.Fatalf("lease held after rejection = %d, want 0", lease.held) }
				return
			}
			if invokeErr != nil { t.Fatalf("invoke: %v", invokeErr) }
			if storage.snapshotCalls != 1 || storage.compareCalls != 1 {
				t.Fatalf("snapshot/CAS = %d/%d, want 1/1", storage.snapshotCalls, storage.compareCalls)
			}
			if lease.held != 0 { t.Fatalf("lease held after success = %d, want 0", lease.held) }
			first, _ := storage.value.ArrayAt([]int64{0})
			second, _ := storage.value.ArrayAt([]int64{1})
			if got, _ := first.Int64(); got != 11 { t.Fatalf("first element = %v, want 11", first) }
			if got, _ := second.Int64(); got != 21 { t.Fatalf("second element = %v, want 21", second) }
		})
	}
}

var _ runtime.ArgumentReferenceLease = (*leaseArrayAliasWrapper)(nil)
var _ runtime.ArrayArgumentReference = (*leaseArrayAliasWrapper)(nil)
var _ runtime.VersionedArrayArgumentReference = (*versionedArrayAliasWrapper)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*leaseArrayAliasWrapper)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*versionedArrayAliasWrapper)(nil)

type leasedVersionedArrayTestReference struct {
	*versionedHostArrayTestReference
	mu sync.Mutex
}

func (r *leasedVersionedArrayTestReference) AcquireArgumentLease() (func() error, error) {
	r.mu.Lock()
	return func() error {
		r.mu.Unlock()
		return nil
	}, nil
}

func (r *leasedVersionedArrayTestReference) HostArgumentTransactionIdentity() string {
	return "transaction:" + r.identity
}


func TestHostProcedureCombinesArrayAndScalarLeasesInOneTransaction(t *testing.T) {
	const moduleName = "HostMixedArrayScalarLeaseTransaction"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "arrayLease", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "arrayVersioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "scalarVersioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "scalarLease", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "arrayLease(0) = arrayLease(0) + 1: arrayVersioned(1) = arrayVersioned(1) + 2: scalarVersioned = scalarVersioned + 3: scalarLease = scalarLease + 4"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = arrayValue.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = arrayValue.SetArrayAt([]int64{1}, runtime.Long(20))
	arrayStorage := &versionedHostArrayTestReference{
		identity: "mixed-array-location",
		value: arrayValue,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "array-v1",
	}
	const transaction = "shared-office-host-transaction"
	arrayLease := &leaseArrayAliasWrapper{storage: arrayStorage, transaction: transaction}
	arrayVersioned := &versionedArrayAliasWrapper{storage: arrayStorage, transaction: transaction}

	scalarStorage := &versionedHostArgumentReference{value: runtime.Long(30)}
	scalarSelected := []string{}
	scalarEvents := []string{}
	scalarVersioned := &orderedVersionedScalarAlias{
		identity: "mixed-scalar-location", transaction: transaction,
		name: "scalar", target: scalarStorage, selected: &scalarSelected,
	}
	scalarLease := &leaseOnlyScalarAlias{
		legacyAliasedScalarReference: &legacyAliasedScalarReference{identity: "mixed-scalar-location", target: scalarStorage},
		target: scalarStorage, transaction: transaction, events: &scalarEvents,
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayLease},
		{Value: runtime.Empty(), Reference: arrayVersioned},
		{Value: runtime.Empty(), Reference: scalarVersioned},
		{Value: runtime.Empty(), Reference: scalarLease},
	})
	if err != nil {
		t.Fatalf("invoke mixed array/scalar transaction: %v", err)
	}
	if arrayLease.held != 0 {
		t.Fatalf("array lease held after invoke = %d, want 0", arrayLease.held)
	}
	if !reflect.DeepEqual(scalarEvents, []string{"lease:acquire", "lease:release:cas=1"}) {
		t.Fatalf("scalar lease events = %#v, want acquire and release after scalar CAS", scalarEvents)
	}
	if arrayStorage.snapshotCalls != 1 || arrayStorage.compareCalls != 1 {
		t.Fatalf("array snapshot/CAS = %d/%d, want 1/1", arrayStorage.snapshotCalls, arrayStorage.compareCalls)
	}
	if !reflect.DeepEqual(scalarSelected, []string{"read:scalar", "write:scalar"}) {
		t.Fatalf("scalar versioned operations = %#v", scalarSelected)
	}
	if scalarStorage.compareCalls != 1 || scalarStorage.writes != 1 {
		t.Fatalf("scalar CAS/writes = %d/%d, want 1/1", scalarStorage.compareCalls, scalarStorage.writes)
	}
	for index, want := range map[int64]int64{0: 11, 1: 22} {
		got, getErr := arrayStorage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if actual, _ := got.Int64(); actual != want {
			t.Errorf("array(%d) = %d, want %d", index, actual, want)
		}
	}
	if got, _ := scalarStorage.value.Int64(); got != 37 {
		t.Fatalf("scalar Host value = %d, want 37", got)
	}
}

func TestHostProcedureVersionedArrayLeasePreventsLostUpdatesAcrossContexts(t *testing.T) {
	const (
		moduleName = "HostVersionedArrayLeaseConcurrency"
		workers    = 8
		iterations = 25
	)
	ctxs := make([]*EvaluationContext, workers)
	for i := range ctxs {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: moduleName,
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("Increment", ast.SubProcedure, []*ast.Parameter{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "values(0) = values(0) + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module for worker %d: %v", i, err)
		}
		ctxs[i] = ctx
	}

	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &leasedVersionedArrayTestReference{
		versionedHostArrayTestReference: &versionedHostArrayTestReference{
			identity: "concurrent-versioned-array",
			value:    value,
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds:         bounds,
			},
			version: "v1",
		},
	}

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for worker, ctx := range ctxs {
		wg.Add(1)
		go func(worker int, ctx *EvaluationContext) {
			defer wg.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{{
					Value: runtime.Empty(), Reference: storage,
				}})
				if invokeErr != nil {
					errs <- fmt.Errorf("worker %d iteration %d: %w", worker, iteration, invokeErr)
					return
				}
			}
		}(worker, ctx)
	}
	wg.Wait()
	close(errs)
	for invokeErr := range errs {
		t.Error(invokeErr)
	}

	got, err := storage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if actual, _ := got.Int64(); actual != workers*iterations {
		t.Fatalf("array value = %v, want %d (lost update)", got, workers*iterations)
	}
	if storage.snapshotCalls != workers*iterations || storage.compareCalls != workers*iterations {
		t.Fatalf("snapshot/CAS = %d/%d, want %d/%d",
			storage.snapshotCalls, storage.compareCalls, workers*iterations, workers*iterations)
	}
	wantVersion := "v1" + strings.Repeat("-next", workers*iterations)
	if storage.version != wantVersion {
		t.Fatalf("version token = %q, want %q", storage.version, wantVersion)
	}
	if !reflect.DeepEqual(storage.metadata.Bounds, bounds) {
		t.Fatalf("array metadata bounds = %#v, want %#v", storage.metadata.Bounds, bounds)
	}
}

var _ runtime.ArgumentReferenceLease = (*leasedVersionedArrayTestReference)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*leasedVersionedArrayTestReference)(nil)

func TestHostProcedureMixedVersionedArraysAndScalarRollbackTogether(t *testing.T) {
	const moduleName = "HostMixedVersionedArraysAndScalarRollback"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	params := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	body := "ReDim Preserve first(0 To 3): first(3) = 44: ReDim Preserve second(0 To 4): second(4) = 55: marker = marker + 1"
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	newArray := func(identity string) *versionedHostArrayTestReference {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
		_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
		return &versionedHostArrayTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
		}
	}
	first := newArray("mixed-first")
	second := newArray("mixed-second")
	events := []string{}
	markerFailure := errors.New("mixed scalar commit failed")
	marker := &transactionalHostScalarReference{
		identity: "mixed-marker",
		value: runtime.Long(5),
		failAt: map[int]error{1: markerFailure},
		events: &events,
		name: "marker",
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil || !errors.Is(err, markerFailure) {
		t.Fatalf("invoke error = %v, want scalar commit failure", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 {
		t.Fatalf("write error = %#v, want failure at argument 3", writeErr)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful mixed rollback marked inconsistent: %#v", writeErr.RollbackErrors)
	}

	for name, array := range map[string]*versionedHostArrayTestReference{"first": first, "second": second} {
		if array.snapshotCalls != 1 || array.compareCalls != 2 {
			t.Errorf("%s snapshot/CAS = %d/%d, want 1/2", name, array.snapshotCalls, array.compareCalls)
		}
		if array.version != "v1-next-next" {
			t.Errorf("%s version = %q, want v1-next-next", name, array.version)
		}
		if !reflect.DeepEqual(array.metadata.Bounds, bounds) {
			t.Errorf("%s metadata bounds = %#v, want %#v", name, array.metadata.Bounds, bounds)
		}
		gotBounds, boundsErr := array.value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
			t.Errorf("%s value bounds = %#v, %v; want %#v", name, gotBounds, boundsErr, bounds)
		}
		for index, want := range map[int64]int64{0: 10, 1: 20} {
			got, getErr := array.value.ArrayAt([]int64{index})
			if getErr != nil {
				t.Errorf("%s[%d] read: %v", name, index, getErr)
				continue
			}
			actual, _ := got.Int64()
			if actual != want {
				t.Errorf("%s[%d] = %d, want restored value %d", name, index, actual, want)
			}
		}
	}
	if marker.writes != 2 {
		t.Errorf("marker writes = %d, want failed commit + rollback", marker.writes)
	}
	if actual, _ := marker.value.Int64(); actual != 5 {
		t.Errorf("marker = %d, want restored value 5", actual)
	}
}

func TestHostProcedureMultiArrayCommitConflictPreservesExternalRollbackConflict(t *testing.T) {
	const moduleName = "HostMultiArrayRollbackConflict"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	params := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
	}
	body := "ReDim Preserve first(0 To 3): first(3) = 44: ReDim Preserve second(0 To 4): second(4) = 55"
	module := &ast.Module{Name: moduleName, Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	newArray := func(identity string) *versionedHostArrayTestReference {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
		_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
		return &versionedHostArrayTestReference{
			identity: identity, value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
		}
	}
	first := newArray("rollback-conflict-first")
	second := newArray("rollback-conflict-second")
	externalBounds := []runtime.ArrayBound{{Lower: 10, Upper: 11}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = external.SetArrayAt([]int64{10}, runtime.Long(777))
	first.conflictOnCompareCall = 2 // first commit succeeds; its compensation conflicts
	first.externalValue = external
	first.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}
	second.conflictOnFirstCompare = true // second location's initial commit fails
	second.externalValue = external.Clone()
	second.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want array version conflict", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("write error must report failed compensation: %#v (%v)", writeErr, err)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one failure for argument 1", writeErr.RollbackErrors)
	}
	if first.compareCalls != 2 || second.compareCalls != 1 {
		t.Fatalf("first/second CAS calls = %d/%d, want 2/1", first.compareCalls, second.compareCalls)
	}
	for name, array := range map[string]*versionedHostArrayTestReference{"first": first, "second": second} {
		gotBounds, boundsErr := array.value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(gotBounds, externalBounds) {
			t.Errorf("%s external bounds = %#v, %v; want %#v", name, gotBounds, boundsErr, externalBounds)
		}
		got, getErr := array.value.ArrayAt([]int64{10})
		if getErr != nil {
			t.Errorf("%s external value read: %v", name, getErr)
			continue
		}
		if actual, _ := got.Int64(); actual != 777 {
			t.Errorf("%s external value = %v, want 777", name, got)
		}
	}
}



// malformedVersionedArraySnapshotReference deliberately returns a value whose
// embedded array shape disagrees with the metadata returned in the same
// versioned snapshot. The interpreter must reject the pair before VBA runs.
type malformedVersionedArraySnapshotReference struct {
	*versionedHostArrayTestReference
	snapshotValue runtime.Variant
}

func (r *malformedVersionedArraySnapshotReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotCalls++
	return r.snapshotValue.Clone(), r.metadata.Clone(), r.version, nil
}

func TestHostProcedureVersionedArrayRejectsMalformedSnapshotValueBeforeExecution(t *testing.T) {
	for _, test := range []struct {
		name  string
		value func(*testing.T) runtime.Variant
	}{
		{
			name: "bounds disagree with metadata",
			value: func(t *testing.T) runtime.Variant {
				t.Helper()
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Long(0))
				if err != nil {
					t.Fatal(err)
				}
				return value
			},
		},
		{
			name: "array rank disagrees with metadata",
			value: func(t *testing.T) runtime.Variant {
				t.Helper()
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 0, Upper: 1}}, runtime.Long(0))
				if err != nil {
					t.Fatal(err)
				}
				return value
			},
		},
		{
			name: "element default disagrees with metadata",
			value: func(t *testing.T) runtime.Variant {
				t.Helper()
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(1))
				if err != nil {
					t.Fatal(err)
				}
				return value
			},
			},
		{
			name: "snapshot is not an array",
			value: func(*testing.T) runtime.Variant { return runtime.Long(99) },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			moduleName := "HostMalformedArraySnapshot" + strings.NewReplacer(" ", "", "-", "").Replace(test.name)
			ctx, storage, marker := newVersionedArrayTestFixture(
				t, moduleName, "values(0) = 777: marker = marker + 1", true,
			)
			reference := &malformedVersionedArraySnapshotReference{
				versionedHostArrayTestReference: storage,
				snapshotValue: test.value(t),
			}
			_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: reference},
				{Value: runtime.Empty(), Reference: marker},
			})
			if invokeErr == nil || !errors.Is(invokeErr, ErrUnsupportedArgument) {
				t.Fatalf("invoke error = %v, want malformed Host array snapshot rejection", invokeErr)
			}
			if storage.metadataCalls != 1 || storage.snapshotCalls != 1 || storage.compareCalls != 0 ||
				storage.legacyReads != 0 || storage.legacyWrites != 0 {
				t.Fatalf("metadata/snapshot/CAS/legacy read/write = %d/%d/%d/%d/%d, want 1/1/0/0/0",
					storage.metadataCalls, storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
			}
			if marker.writes != 0 {
				t.Fatalf("later Host argument writes = %d, want 0 before VBA execution", marker.writes)
			}
			if got, _ := marker.value.Int64(); got != 5 {
				t.Fatalf("marker = %d, want unchanged 5", got)
			}
			if storage.version != "v1" {
				t.Fatalf("Host version = %q, want unchanged v1", storage.version)
			}
		})
	}
}


// sharedTransactionLeaseAlias and sharedTransactionVersionedArrayAlias model
// separate Adapter wrappers backed by one concrete transaction handle. The
// versioned wrapper checks that the lease acquired through the other wrapper
// is still held while snapshot and CAS execute.
type sharedTransactionLeaseAlias struct {
	storage     *versionedHostArrayTestReference
	mu          *sync.Mutex
	transaction string
	held        int
}

func (r *sharedTransactionLeaseAlias) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *sharedTransactionLeaseAlias) HostArgumentTransactionIdentity() string { return r.transaction }
func (r *sharedTransactionLeaseAlias) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *sharedTransactionLeaseAlias) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *sharedTransactionLeaseAlias) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *sharedTransactionLeaseAlias) AcquireArgumentLease() (func() error, error) {
	r.mu.Lock()
	r.held++
	return func() error {
		r.held--
		r.mu.Unlock()
		return nil
	}, nil
}

type sharedTransactionVersionedArrayAlias struct {
	storage          *versionedHostArrayTestReference
	mu               *sync.Mutex
	transaction      string
	snapshotHeldLock bool
	compareHeldLock  bool
}

func (r *sharedTransactionVersionedArrayAlias) ArgumentReferenceIdentity() string {
	return r.storage.identity
}
func (r *sharedTransactionVersionedArrayAlias) HostArgumentTransactionIdentity() string {
	return r.transaction
}
func (r *sharedTransactionVersionedArrayAlias) Read() (runtime.Variant, error) {
	return r.storage.Read()
}
func (r *sharedTransactionVersionedArrayAlias) Write(value runtime.Variant) error {
	return r.storage.Write(value)
}
func (r *sharedTransactionVersionedArrayAlias) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *sharedTransactionVersionedArrayAlias) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotHeldLock = !r.mu.TryLock()
	if !r.snapshotHeldLock {
		r.mu.Unlock()
	}
	return r.storage.ReadArrayWithMetadataAndVersion()
}
func (r *sharedTransactionVersionedArrayAlias) CompareAndWriteArray(version string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.compareHeldLock = !r.mu.TryLock()
	if !r.compareHeldLock {
		r.mu.Unlock()
	}
	return r.storage.CompareAndWriteArray(version, value, metadata)
}

func TestHostProcedureLeaseAndVersionedArrayAliasesShareConcreteTransactionHandle(t *testing.T) {
	const moduleName = "HostArrayAliasesSharedTransactionHandle"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = first(0) + 1: second(1) = second(1) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	storage := &versionedHostArrayTestReference{
		identity: "shared-concrete-transaction-array",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	mu := &sync.Mutex{}
	const transaction = "concrete-host-transaction-1"
	lease := &sharedTransactionLeaseAlias{storage: storage, mu: mu, transaction: transaction}
	versioned := &sharedTransactionVersionedArrayAlias{storage: storage, mu: mu, transaction: transaction}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: lease},
		{Value: runtime.Empty(), Reference: versioned},
	})
	if invokeErr != nil {
		t.Fatalf("invoke with shared transaction handle: %v", invokeErr)
	}
	if !versioned.snapshotHeldLock || !versioned.compareHeldLock {
		t.Fatalf("lease held during snapshot/CAS = %v/%v, want true/true",
			versioned.snapshotHeldLock, versioned.compareHeldLock)
	}
	if lease.held != 0 {
		t.Fatalf("lease count after invocation = %d, want 0", lease.held)
	}
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 {
		t.Fatalf("snapshot/CAS calls = %d/%d, want 1/1", storage.snapshotCalls, storage.compareCalls)
	}
	for index, want := range map[int64]int64{0: 11, 1: 21} {
		got, readErr := storage.value.ArrayAt([]int64{index})
		if readErr != nil {
			t.Errorf("read array[%d]: %v", index, readErr)
			continue
		}
		if actual, _ := got.Int64(); actual != want {
			t.Errorf("array[%d] = %d, want %d", index, actual, want)
		}
	}
}

var _ runtime.ArgumentReferenceLease = (*sharedTransactionLeaseAlias)(nil)
var _ runtime.ArrayArgumentReference = (*sharedTransactionLeaseAlias)(nil)
var _ runtime.VersionedArrayArgumentReference = (*sharedTransactionVersionedArrayAlias)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*sharedTransactionLeaseAlias)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*sharedTransactionVersionedArrayAlias)(nil)


type panicAfterVersionedArrayWriteReference struct {
	*versionedHostArrayTestReference
	panicOnCompareCall int
	panicValue         error
}

func (r *panicAfterVersionedArrayWriteReference) CompareAndWriteArray(
	expected string,
	value runtime.Variant,
	metadata runtime.ArrayArgumentMetadata,
) (string, error) {
	version, err := r.versionedHostArrayTestReference.CompareAndWriteArray(expected, value, metadata)
	if err == nil && r.compareCalls == r.panicOnCompareCall {
		panic(r.panicValue)
	}
	return version, err
}

func TestHostProcedureVersionedArrayRollbackPanicReportsUncertainStorage(t *testing.T) {
	const moduleName = "HostVersionedArrayRollbackPanic"
	ctx, storage, marker := newVersionedArrayTestFixture(
		t,
		moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1",
		true,
	)
	markerFailure := errors.New("marker commit failed after array CAS")
	rollbackPanic := errors.New("array rollback adapter panic after applying compensation")
	marker.failAt[1] = markerFailure
	array := &panicAfterVersionedArrayWriteReference{
		versionedHostArrayTestReference: storage,
		panicOnCompareCall: 2,
		panicValue: rollbackPanic,
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if invokeErr == nil {
		t.Fatal("expected marker commit failure and array rollback panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 2 {
		t.Fatalf("primary write input index = %d, want 2", writeErr.InputIndex)
	}
	if !errors.Is(invokeErr, markerFailure) {
		t.Fatalf("error chain does not preserve primary marker failure: %v", invokeErr)
	}
	if !errors.Is(invokeErr, rollbackPanic) {
		t.Fatalf("error chain does not preserve rollback panic payload: %v", invokeErr)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one rollback failure for input 1", writeErr.RollbackErrors)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(writeErr.RollbackErrors[0].Err, &panicErr) {
		t.Fatalf("rollback error = %T %v, want HostArgumentAdapterPanicError", writeErr.RollbackErrors[0].Err, writeErr.RollbackErrors[0].Err)
	}
	if panicErr.Operation != "CompareAndWriteArray rollback" || !errors.Is(panicErr, rollbackPanic) {
		t.Fatalf("rollback panic details = %#v, want CompareAndWriteArray and original payload", panicErr)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("rollback panic must mark Host storage as potentially inconsistent even if adapter applied compensation")
	}
	if storage.compareCalls != 2 {
		t.Fatalf("array CAS calls = %d, want initial commit + one rollback attempt", storage.compareCalls)
	}
	if storage.version != "v1-next-next" {
		t.Fatalf("version after panic-after-compensation = %q, want v1-next-next", storage.version)
	}
	if !reflect.DeepEqual(storage.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array metadata after compensation = %#v, want original bounds", storage.metadata.Bounds)
	}
	bounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array value after compensation = %#v, %v; want original bounds", bounds, boundsErr)
	}
	wantMetadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 1}}}
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("array metadata after compensation = %#v, want %#v", storage.metadata, wantMetadata)
	}
	for index, want := range map[int64]int64{-1: 10, 1: 20} {
		got, readErr := storage.value.ArrayAt([]int64{index})
		if readErr != nil {
			t.Errorf("read restored array[%d]: %v", index, readErr)
			continue
		}
		if actual, _ := got.Int64(); actual != want {
			t.Errorf("restored array[%d] = %d, want %d", index, actual, want)
		}
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker after failed commit = %d, want unchanged 5", got)
	}
}


func TestHostProcedureVersionedArrayInitialCASPanicReportsUnknownCommitOutcome(t *testing.T) {
	const moduleName = "HostVersionedArrayInitialCASPanic"
	ctx, storage, marker := newVersionedArrayTestFixture(
		t,
		moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1",
		true,
	)
	commitPanic := errors.New("initial array CAS applied then adapter panicked")
	array := &panicAfterVersionedArrayWriteReference{
		versionedHostArrayTestReference: storage,
		panicOnCompareCall: 1,
		panicValue: commitPanic,
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if invokeErr == nil {
		t.Fatal("expected initial VersionedArray CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 1 {
		t.Fatalf("failed write input index = %d, want 1", writeErr.InputIndex)
	}
	if !errors.Is(invokeErr, commitPanic) {
		t.Fatalf("error chain does not preserve CAS panic payload: %v", invokeErr)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &panicErr) {
		t.Fatalf("primary cause = %T %v, want HostArgumentAdapterPanicError", writeErr.Cause, writeErr.Cause)
	}
	if panicErr.Operation != "CompareAndWriteArray" || !errors.Is(panicErr, commitPanic) {
		t.Fatalf("panic details = %#v, want initial CompareAndWriteArray panic", panicErr)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one uncertain array commit for input 1", writeErr.RollbackErrors)
	}
	if !errors.Is(writeErr.RollbackErrors[0].Err, commitPanic) {
		t.Fatalf("uncertain commit error chain lost panic payload: %v", writeErr.RollbackErrors[0].Err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("panic after an unknown CAS outcome must mark Host storage potentially inconsistent")
	}
	if storage.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want 1; stale-token compensation must not be attempted", storage.compareCalls)
	}
	if storage.version != "v1-next" {
		t.Fatalf("Host version = %q, want applied commit token v1-next", storage.version)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host metadata bounds = %#v, want committed bounds %#v", storage.metadata.Bounds, wantBounds)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want committed bounds %#v", gotBounds, boundsErr, wantBounds)
	}
	newValue, readErr := storage.value.ArrayAt([]int64{3})
	if readErr != nil {
		t.Fatalf("read committed array[3]: %v", readErr)
	}
	if got, _ := newValue.Int64(); got != 44 {
		t.Fatalf("Host array[3] = %d, want committed value 44", got)
	}
	if marker.writes != 0 {
		t.Fatalf("later scalar Host writes = %d, want 0 after uncertain array commit", marker.writes)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker = %d, want unchanged 5", got)
	}
}


func TestHostProcedureSecondVersionedArrayCASPanicRollsBackEarlierArray(t *testing.T) {
	const moduleName = "HostSecondVersionedArrayCASPanic"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first(0) = first(0) + 1: second(0) = second(0) + 1: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	newArray := func(identity string, initial int64) *versionedHostArrayTestReference {
		bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(int32(initial))); err != nil {
			t.Fatal(err)
		}
		return &versionedHostArrayTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
		}
	}
	first := newArray("first-versioned-array", 10)
	secondStorage := newArray("second-versioned-array", 20)
	commitPanic := errors.New("second array CAS applied then adapter panicked")
	second := &panicAfterVersionedArrayWriteReference{
		versionedHostArrayTestReference: secondStorage,
		panicOnCompareCall: 1,
		panicValue: commitPanic,
	}
	marker := &transactionalHostScalarReference{
		identity: "second-array-panic-marker",
		value: runtime.Long(5),
		failAt: map[int]error{},
		events: &[]string{},
		name: "marker",
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Long(5), Reference: marker},
	})
	if invokeErr == nil {
		t.Fatal("expected second VersionedArray CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 2 || !errors.Is(invokeErr, commitPanic) {
		t.Fatalf("write error = %#v, want second array input and original panic", writeErr)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &panicErr) || panicErr.Operation != "CompareAndWriteArray" {
		t.Fatalf("primary cause = %#v, want initial CompareAndWriteArray adapter panic", writeErr.Cause)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 2 ||
		!errors.Is(writeErr.RollbackErrors[0].Err, commitPanic) {
		t.Fatalf("rollback errors = %#v, want only uncertain second array commit", writeErr.RollbackErrors)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("unknown second array commit outcome must mark storage potentially inconsistent")
	}
	if first.compareCalls != 2 || first.version != "v1-next-next" {
		t.Fatalf("first array CAS calls/version = %d/%q, want commit + compensation and v1-next-next", first.compareCalls, first.version)
	}
	if secondStorage.compareCalls != 1 || secondStorage.version != "v1-next" {
		t.Fatalf("second array CAS calls/version = %d/%q, want one applied but uncertain commit", secondStorage.compareCalls, secondStorage.version)
	}
	firstValue, err := first.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := firstValue.Int64(); got != 10 {
		t.Fatalf("first array after compensation = %d, want restored value 10", got)
	}
	secondValue, err := secondStorage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := secondValue.Int64(); got != 21 {
		t.Fatalf("second array after unknown commit = %d, want applied value 21", got)
	}
	if got, _ := marker.value.Int64(); got != 5 || marker.writes != 0 {
		t.Fatalf("marker value/writes = %v/%d, want unchanged 5/0", got, marker.writes)
	}
}


func TestHostProcedureThreeVersionedArraysAggregateReverseRollbackConflicts(t *testing.T) {
	const moduleName = "HostThreeVersionedArrayRollbackConflicts"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	params := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
	}
	body := "first(0) = 101: second(0) = 202: third(0) = 303"
	module := &ast.Module{Name: moduleName, Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	newArray := func(identity string, externalValue int64) *versionedHostArrayTestReference {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
			t.Fatal(err)
		}
		external, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := external.SetArrayAt([]int64{0}, runtime.Long(int32(externalValue))); err != nil {
			t.Fatal(err)
		}
		return &versionedHostArrayTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
			conflictOnCompareCall: 2,
			externalValue: external,
			externalMetadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		}
	}
	first := newArray("three-array-first", 901)
	second := newArray("three-array-second", 902)
	third := newArray("three-array-third", 903)
	third.conflictOnCompareCall = 1 // third's initial commit conflicts before any third-array write.
	third.conflictOnFirstCompare = true

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Empty(), Reference: third},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want initial third-array version conflict", invokeErr)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) || writeErr.InputIndex != 3 {
		t.Fatalf("write error = %#v, want primary failure at third argument", writeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want both earlier array compensation conflicts", writeErr.RollbackErrors)
	}
	if got := []int{writeErr.RollbackErrors[0].InputIndex, writeErr.RollbackErrors[1].InputIndex}; !reflect.DeepEqual(got, []int{2, 1}) {
		t.Fatalf("rollback input order = %v, want reverse commit order [2 1]", got)
	}
	for _, rollbackErr := range writeErr.RollbackErrors {
		if !errors.Is(rollbackErr, runtime.ErrHostArrayVersionConflict) {
			t.Errorf("rollback error for input %d lost version conflict: %v", rollbackErr.InputIndex, rollbackErr)
		}
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("two failed compensations must report potentially inconsistent Host storage")
	}
	if first.compareCalls != 2 || second.compareCalls != 2 || third.compareCalls != 1 {
		t.Fatalf("CAS calls first/second/third = %d/%d/%d, want 2/2/1", first.compareCalls, second.compareCalls, third.compareCalls)
	}
	for _, item := range []struct {
		name string
		ref *versionedHostArrayTestReference
		want int64
	}{
		{name: "first", ref: first, want: 901},
		{name: "second", ref: second, want: 902},
		{name: "third", ref: third, want: 903},
	} {
		got, readErr := item.ref.value.ArrayAt([]int64{0})
		if readErr != nil {
			t.Errorf("%s read: %v", item.name, readErr)
			continue
		}
		if actual, _ := got.Int64(); actual != item.want {
			t.Errorf("%s external value = %d, want %d", item.name, actual, item.want)
		}
		gotBounds, boundsErr := item.ref.value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
			t.Errorf("%s bounds = %#v, %v; want original bounds %#v", item.name, gotBounds, boundsErr, bounds)
		}
	}
}


func TestHostProcedureVersionedArrayCASReturnedErrorDoesNotMutateLocation(t *testing.T) {
	const moduleName = "HostVersionedArrayCASReturnedErrorAtomicity"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	original := array.value.Clone()
	originalMetadata := array.metadata.Clone()
	originalVersion := array.version
	adapterErr := errors.New("host storage unavailable")
	array.compareErrorOnCall = 1
	array.compareError = adapterErr

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, adapterErr) {
		t.Fatalf("invoke error = %v, want adapter error", err)
	}
	if array.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want 1", array.compareCalls)
	}
	if !reflect.DeepEqual(array.value, original) {
		t.Fatalf("CAS error mutated Host array value: got %#v, want original %#v", array.value, original)
	}
	if !reflect.DeepEqual(array.metadata, originalMetadata) {
		t.Fatalf("CAS error mutated Host metadata: got %#v, want original %#v", array.metadata, originalMetadata)
	}
	if array.version != originalVersion {
		t.Fatalf("CAS error changed version = %q, want %q", array.version, originalVersion)
	}
}

func TestHostProcedureReportsInconsistentStorageWhenArrayCompensationConflicts(t *testing.T) {
	const moduleName = "HostMixedVersionedArrayCompensationConflict"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	scalar := &versionedHostArgumentReference{value: runtime.Long(5)}
	scalar.externalUpdateOnCall = 1

	externalBounds := []runtime.ArrayBound{{Lower: 20, Upper: 21}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := external.SetArrayAt([]int64{20}, runtime.Long(909)); err != nil {
		t.Fatal(err)
	}
	array.conflictOnCompareCall = 2
	array.externalValue = external
	array.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want scalar version conflict", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("invoke error %T does not expose HostArgumentWriteError: %v", err, err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("failed array compensation must report potentially inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback errors = %d, want one failed array compensation: %#v", len(writeErr.RollbackErrors), writeErr.RollbackErrors)
	}
	if array.compareCalls != 2 {
		t.Fatalf("array CAS calls = %d, want initial commit + failed compensation", array.compareCalls)
	}
	if array.version != "v1-next-external" {
		t.Fatalf("array version = %q, want external conflict version", array.version)
	}
	gotBounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, externalBounds) {
		t.Fatalf("external array bounds overwritten: %#v, %v; want %#v", gotBounds, boundsErr, externalBounds)
	}
	value, valueErr := array.value.ArrayAt([]int64{20})
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	if got, _ := value.Int64(); got != 909 {
		t.Fatalf("external array value = %v, want 909", value)
	}
	if scalar.compareCalls != 1 || scalar.writes != 0 {
		t.Fatalf("scalar CAS/writes = %d/%d, want one conflict and no committed write", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 99 {
		t.Fatalf("external scalar value = %d, want preserved 99", got)
	}
}


func TestHostProcedureVersionedArrayPanicWithUnknownCommitOutcomeIsNotCompensated(t *testing.T) {
	const moduleName = "HostVersionedArrayPanicUnknownOutcome"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44", false)
	panicCause := errors.New("adapter panicked after backing-store mutation")
	array.panicOnCompareCall = 1
	array.comparePanicValue = panicCause

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if err == nil {
		t.Fatal("expected Host adapter panic to become a write error")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("invoke error %T, want *HostArgumentWriteError: %v", err, err)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(err, &panicErr) || !errors.Is(err, panicCause) {
		t.Fatalf("error chain does not preserve adapter panic: %v", err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("unknown versioned commit outcome must be marked inconsistent: %#v", writeErr)
	}
	if !errors.As(writeErr.RollbackErrors[0], &panicErr) {
		t.Fatalf("rollback diagnostic should retain panic context: %#v", writeErr.RollbackErrors)
	}
	if array.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want one; stale-token compensation must not run", array.compareCalls)
	}
	if array.version != "v1-panic-committed" {
		t.Fatalf("version = %q, want the simulated post-panic committed version", array.version)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
		t.Fatalf("array bounds = %#v, %v; want staged bounds %#v", bounds, boundsErr, wantBounds)
	}
	value, valueErr := array.value.ArrayAt([]int64{3})
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	if got, _ := value.Int64(); got != 44 {
		t.Fatalf("array value after unknown commit outcome = %v, want 44", value)
	}
}


type aliasPreflightScalarReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
}

func (r *aliasPreflightScalarReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *aliasPreflightScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *aliasPreflightScalarReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostProcedureRejectsScalarArrayAliasBeforeHostReadsOrMetadata(t *testing.T) {
	const moduleName = "HostScalarArrayAliasPreflight"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "scalar = scalar + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	array := &versionedHostArrayTestReference{
		identity: "shared-scalar-array-location",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	scalar := &aliasPreflightScalarReference{
		identity: "shared-scalar-array-location",
		value: runtime.Long(7),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: scalar},
		{Value: runtime.Empty(), Reference: array},
	})
	if err == nil {
		t.Fatal("expected scalar/array alias collision to be rejected")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if scalar.reads != 0 || scalar.writes != 0 {
		t.Fatalf("scalar Host reads/writes = %d/%d, want 0/0 before preflight rejection", scalar.reads, scalar.writes)
	}
	if array.metadataCalls != 0 || array.snapshotCalls != 0 || array.legacyReads != 0 || array.compareCalls != 0 {
		t.Fatalf("array metadata/snapshot/read/CAS = %d/%d/%d/%d, want all zero before rejection",
			array.metadataCalls, array.snapshotCalls, array.legacyReads, array.compareCalls)
	}
}


type typedAliasHostScalarReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
}

func (r *typedAliasHostScalarReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *typedAliasHostScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *typedAliasHostScalarReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostProcedureScalarAliasesRequireMatchingDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstType string
		secondType string
		wantErr bool
	}{
		{name: "same Long declaration", firstType: "Long", secondType: "Long"},
		{name: "case-insensitive Long declaration", firstType: "Long", secondType: "long"},
		{name: "Integer versus Long", firstType: "Integer", secondType: "Long", wantErr: true},
		{name: "Variant versus Long", firstType: "Variant", secondType: "Long", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const moduleName = "HostScalarAliasDeclarations"
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Touch", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: tc.firstType}, Passing: ast.ByRef},
						{Name: "second", Type: &ast.TypeReference{Name: tc.secondType}, Passing: ast.ByRef},
					}, nil, "first = first"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			firstReference := &typedAliasHostScalarReference{identity: "one-host-scalar", value: runtime.Long(7)}
			secondReference := &typedAliasHostScalarReference{identity: "one-host-scalar", value: runtime.Long(99)}
			_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
				{Value: runtime.Empty(), Reference: firstReference},
				{Value: runtime.Empty(), Reference: secondReference},
			})
			if tc.wantErr {
				if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("invocation error = %v, want ErrUnsupportedArgument", err)
				}
				if firstReference.reads != 0 || firstReference.writes != 0 || secondReference.reads != 0 || secondReference.writes != 0 {
					t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want all zero for incompatible aliases", firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("matching scalar aliases rejected: %v", err)
			}
			if firstReference.reads != 1 || firstReference.writes != 1 || secondReference.reads != 0 || secondReference.writes != 0 {
				t.Fatalf("canonical Host read/write = %d/%d, alias read/write = %d/%d; want 1/1 and 0/0", firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
			}
		})
	}
}


func TestHostProcedureEnumAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEnumAliasDeclarationIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "FirstState"},
			&ast.EnumDeclaration{Name: "SecondState"},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "FirstState"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "SecondState"}, Passing: ast.ByRef},
			}, nil, "first = first"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	firstReference := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(1)}
	secondReference := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(2)}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: firstReference},
		{Value: runtime.Empty(), Reference: secondReference},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for distinct Enum declarations", err)
	}
	if firstReference.reads != 0 || firstReference.writes != 0 ||
		secondReference.reads != 0 || secondReference.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want all zero before rejecting identity mismatch",
			firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
	}
}


func TestHostProcedureFixedStringAliasesRequireMatchingWidthBeforeRead(t *testing.T) {
	const moduleName = "HostFixedStringAliasWidths"
	source := "Public Sub Touch(ByRef first As String * 4, ByRef second As String * 5)\nfirst = first\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("a   ")}
	second := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("b    ")}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for aliased fixed Strings with different widths", err)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting width mismatch",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureEquivalentFixedStringAliasesAcceptMatchingWidth(t *testing.T) {
	const moduleName = "HostFixedStringAliasMatchingWidths"
	source := "Public Sub Touch(ByRef first As String * 5, ByRef second As String * 5)\nfirst = first\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("first")}
	second := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("other")}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("equivalent fixed-length String declarations were rejected: %v", err)
	}
	if first.reads != 1 || second.reads != 0 {
		t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", first.reads, second.reads)
	}
}


func TestHostProcedureUDTAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTAliasDeclarationIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "FirstRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.UserTypeDeclaration{Name: "SecondRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "FirstRecord"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "SecondRecord"}, Passing: ast.ByRef},
			}, nil, "first = first"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.Empty()}
	second := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.Empty()}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for distinct UDT declarations", err)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting declaration identity mismatch",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureEquivalentArrayAliasesUseSemanticRank(t *testing.T) {
	const moduleName = "HostEquivalentArrayAliasRank"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatalf("create array: %v", err)
	}
	first := &versionedHostArrayTestReference{
		identity: "one-equivalent-array-location", value: value.Clone(),
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds}, version: "v1",
	}
	second := &versionedHostArrayTestReference{
		identity: "one-equivalent-array-location", value: value.Clone(),
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds}, version: "v1",
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("equivalent array declarations with independent bound nodes were rejected: %v", err)
	}
	if first.snapshotCalls != 1 || second.snapshotCalls != 0 {
		t.Fatalf("Host snapshots = first %d, second %d; want canonical first wrapper only", first.snapshotCalls, second.snapshotCalls)
	}
}


func TestHostProcedureUDTAliasesAcceptSameDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTSameDeclarationIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "RecordValue", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "RecordValue"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "RecordValue"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.UserDefinedValueWithIdentity("RecordValue", "hostudtsamedeclarationidentity.recordvalue", map[string]runtime.Variant{"Value": runtime.Long(1)})}
	second := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.UserDefinedValueWithIdentity("RecordValue", "hostudtsamedeclarationidentity.recordvalue", map[string]runtime.Variant{"Value": runtime.Long(2)})}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("same UDT declaration aliases were rejected: %v", err)
	}
	if first.reads != 1 || second.reads != 0 {
		t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", first.reads, second.reads)
	}
}


func TestHostProcedureEnumAliasesAcceptMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEnumAliasMatchingDeclaration",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "RunState"},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "RunState"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "RunState"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(1)}
	second := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(2)}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("same Enum declaration aliases were rejected: %v", err)
	}
	// The canonical wrapper owns the only stage for the shared identity, so it
	// performs the single read and single write of `first = first`; the alias
	// wrapper is never consulted. This matches the equivalent scalar case in
	// TestHostProcedureScalarAliasesRequireMatchingDeclarations.
	if first.reads != 1 || first.writes != 1 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want canonical 1/1 and alias 0/0", first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureClassAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstType string
		secondType string
		wantErr bool
	}{
		{name: "same class declaration"},
		{name: "different class declarations", firstType: "FirstHostAliasClass", secondType: "SecondHostAliasClass", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			firstType, secondType := tc.firstType, tc.secondType
			if firstType == "" {
				firstType, secondType = "FirstHostAliasClass", "FirstHostAliasClass"
			}
			firstClass := &ast.Module{Name: "FirstHostAliasClass", Kind: ast.ClassModule}
			secondClass := &ast.Module{Name: "SecondHostAliasClass", Kind: ast.ClassModule}
			if err := ctx.RegisterClassModules([]*ast.Module{firstClass, secondClass}); err != nil {
				t.Fatalf("register class modules: %v", err)
			}
			module := &ast.Module{
				Name: "HostClassAliasDeclarations",
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Touch", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: firstType}, Passing: ast.ByRef},
						{Name: "second", Type: &ast.TypeReference{Name: secondType}, Passing: ast.ByRef},
					}, nil, ""),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("Dim seed As FirstHostAliasClass\nSet seed = New FirstHostAliasClass")); err != nil {
				t.Fatalf("create Host argument object: %v", err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("seed"))
			if err != nil {
				t.Fatalf("read Host argument object: %v", err)
			}
			firstReference := &typedAliasHostScalarReference{identity: "one-class-object-storage", value: value}
			secondReference := &typedAliasHostScalarReference{identity: "one-class-object-storage", value: value}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
				{Value: runtime.Empty(), Reference: firstReference},
				{Value: runtime.Empty(), Reference: secondReference},
			})
			if tc.wantErr {
				if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for different class declarations", err)
				}
				if firstReference.reads != 0 || firstReference.writes != 0 || secondReference.reads != 0 || secondReference.writes != 0 {
					t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting class identity mismatch",
						firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("same class declaration aliases rejected: %v", err)
			}
			if firstReference.reads != 1 || secondReference.reads != 0 {
				t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", firstReference.reads, secondReference.reads)
			}
		})
	}
}


func TestHostProcedureObjectAndConcreteClassAliasesAreRejectedBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "ConcreteHostAliasClass", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{classModule}); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	module := &ast.Module{
		Name: "HostObjectClassAliasDeclarations",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "generic", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByRef},
				{Name: "concrete", Type: &ast.TypeReference{Name: "ConcreteHostAliasClass"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim seed As ConcreteHostAliasClass\nSet seed = New ConcreteHostAliasClass")); err != nil {
		t.Fatalf("create Host argument object: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("seed"))
	if err != nil {
		t.Fatalf("read Host argument object: %v", err)
	}
	first := &typedAliasHostScalarReference{identity: "one-object-class-slot", value: value}
	second := &typedAliasHostScalarReference{identity: "one-object-class-slot", value: value}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for Object/concrete-Class aliases", err)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting declaration mismatch",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureInterfaceAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstType string
		secondType string
		wantErr bool
	}{
		{name: "same interface declaration", firstType: "IHostAliasViewA", secondType: "IHostAliasViewA"},
		{name: "different interface declarations over same object", firstType: "IHostAliasViewA", secondType: "IHostAliasViewB", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			left := &ast.Module{Name: "IHostAliasViewA", Kind: ast.ClassModule}
			right := &ast.Module{Name: "IHostAliasViewB", Kind: ast.ClassModule}
			implementation := &ast.Module{
				Name: "HostAliasViewImplementation", Kind: ast.ClassModule,
				Implements: []string{"IHostAliasViewA", "IHostAliasViewB"},
			}
			if err := ctx.RegisterClassModules([]*ast.Module{left, right, implementation}); err != nil {
				t.Fatalf("register interface declarations: %v", err)
			}
			module := &ast.Module{
				Name: "HostInterfaceAliasDeclarations", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Touch", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: tc.firstType, IsObject: true}, Passing: ast.ByRef},
						{Name: "second", Type: &ast.TypeReference{Name: tc.secondType, IsObject: true}, Passing: ast.ByRef},
					}, nil, ""),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register helper module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("Dim seed As HostAliasViewImplementation\nSet seed = New HostAliasViewImplementation")); err != nil {
				t.Fatalf("create shared object: %v", err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("seed"))
			if err != nil {
				t.Fatalf("read shared object: %v", err)
			}
			first := &typedAliasHostScalarReference{identity: "one-interface-object-slot", value: value}
			second := &typedAliasHostScalarReference{identity: "one-interface-object-slot", value: value}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if tc.wantErr {
				if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for distinct interface declarations", err)
				}
				if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
					t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting interface declaration mismatch",
						first.reads, first.writes, second.reads, second.writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("same interface declaration aliases rejected: %v", err)
			}
			if first.reads != 1 || second.reads != 0 {
				t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", first.reads, second.reads)
			}
		})
	}
}


func TestHostByRefInterfaceTypeKeyIsProjectQualified(t *testing.T) {
	makeKey := func(projectIdentity string) string {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(projectIdentity); err != nil {
			t.Fatalf("set project identity %q: %v", projectIdentity, err)
		}
		contract := &ast.Module{Name: "ISharedProjectContract", Kind: ast.ClassModule}
		if err := ctx.RegisterClassModules([]*ast.Module{contract}); err != nil {
			t.Fatalf("register interface in project %q: %v", projectIdentity, err)
		}
		parameter := &ast.Parameter{
			Name: "value",
			Type: &ast.TypeReference{Name: "ISharedProjectContract", IsObject: true},
			Passing: ast.ByRef,
		}
		return hostByRefParameterTypeKey(ctx, parameter)
	}
	first := makeKey("ProjectAlpha")
	sameProject := makeKey("ProjectAlpha")
	otherProject := makeKey("ProjectBeta")
	if first != sameProject {
		t.Fatalf("same project interface keys differ: %q != %q", first, sameProject)
	}
	if first == otherProject {
		t.Fatalf("same-named interface declarations in different projects share Host ByRef key %q", first)
	}
}


type panicAfterVersionedScalarWriteReference struct {
	*versionedHostArgumentReference
	panicValue any
}

func (r *panicAfterVersionedScalarWriteReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	r.compareCalls++
	if expected != fmt.Sprintf("%d", r.version) {
		return "", ErrHostArgumentVersionConflict
	}
	// Simulate a Host adapter that publishes the scalar value and then loses
	// control before it can return the new version token.
	r.value = value.Clone()
	r.version++
	r.writes++
	panic(r.panicValue)
}

func TestHostProcedureScalarCASPanicPreservesEarlierArrayCompensation(t *testing.T) {
	const moduleName = "HostScalarCASPanicAfterArrayCommit"
	ctx, array, _ := newVersionedArrayTestFixture(
		t,
		moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1",
		true,
	)
	panicCause := errors.New("scalar CAS published then panicked")
	scalar := &panicAfterVersionedScalarWriteReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(5)},
		panicValue: panicCause,
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if invokeErr == nil {
		t.Fatal("expected scalar CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 2 || !errors.Is(invokeErr, panicCause) {
		t.Fatalf("write error = %#v, want scalar input 2 and original panic cause", writeErr)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &adapterPanic) || adapterPanic.Operation != "CompareAndWrite" {
		t.Fatalf("primary cause = %#v, want CompareAndWrite adapter panic", writeErr.Cause)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 2 {
		t.Fatalf("rollback errors = %#v, want only uncertain scalar input 2", writeErr.RollbackErrors)
	}
	if !errors.Is(writeErr.RollbackErrors[0].Err, panicCause) || !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("uncertain scalar commit not represented in rollback outcome: %#v", writeErr.RollbackErrors)
	}

	// The first array commit must be compensated with its post-commit token.
	// The scalar's own outcome is unknown, so it must not be blindly retried.
	if array.compareCalls != 2 || array.version != "v1-next-next" {
		t.Fatalf("array CAS/version = %d/%q, want commit and compensation", array.compareCalls, array.version)
	}
	if !reflect.DeepEqual(array.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array metadata after compensation = %#v, want original bounds", array.metadata.Bounds)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array bounds after compensation = %#v, %v", bounds, boundsErr)
	}
	if scalar.compareCalls != 1 || scalar.writes != 1 {
		t.Fatalf("scalar CAS/writes = %d/%d, want one uncertain publication", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 6 {
		t.Fatalf("scalar value = %d, want adapter-published value 6", got)
	}
}


type failOnVersionedScalarCompareCallReference struct {
	*versionedHostArgumentReference
	failOnCall int
	failErr error
}

func (r *failOnVersionedScalarCompareCallReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	if r.compareCalls+1 == r.failOnCall {
		r.compareCalls++
		return "", r.failErr
	}
	return r.versionedHostArgumentReference.CompareAndWrite(expected, value)
}

func TestHostProcedureMixedArrayScalarRollbackContinuesAfterScalarCompensationFailure(t *testing.T) {
	const moduleName = "HostMixedArrayScalarRollbackFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	array := &versionedHostArrayTestReference{
		identity: "mixed-rollback-array",
		value: arrayValue,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	rollbackFailure := errors.New("scalar compensation conflict")
	second := &failOnVersionedScalarCompareCallReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(20)},
		failOnCall: 2,
		failErr: errors.Join(ErrHostArgumentVersionConflict, rollbackFailure),
	}
	thirdPanic := errors.New("third scalar published then panicked")
	third := &panicAfterVersionedScalarWriteReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(30)},
		panicValue: thirdPanic,
	}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "values(0) = values(0) + 1: second = second + 1: third = third + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Long(20), Reference: second},
		{Value: runtime.Long(30), Reference: third},
	})
	if invokeErr == nil {
		t.Fatal("expected third scalar CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) || writeErr.InputIndex != 3 {
		t.Fatalf("write error = %#v, want primary failure at third argument", writeErr)
	}
	if !errors.Is(invokeErr, thirdPanic) || !errors.Is(invokeErr, rollbackFailure) {
		t.Fatalf("aggregate error lost primary panic or scalar compensation failure: %v", invokeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want uncertain third scalar plus failed second scalar compensation", writeErr.RollbackErrors)
	}
	if got := []int{writeErr.RollbackErrors[0].InputIndex, writeErr.RollbackErrors[1].InputIndex}; !reflect.DeepEqual(got, []int{3, 2}) {
		t.Fatalf("rollback error order = %v, want reverse commit order [3 2]", got)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("unknown third scalar and failed second scalar compensation must mark storage inconsistent")
	}

	// A failed scalar compensation must not short-circuit restoration of the
	// earlier array. The array must use its post-commit version token.
	if array.compareCalls != 2 || array.version != "v1-next-next" {
		t.Fatalf("array CAS/version = %d/%q, want commit plus compensation", array.compareCalls, array.version)
	}
	arrayBounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(arrayBounds, bounds) {
		t.Fatalf("array bounds after compensation = %#v, %v; want original %#v", arrayBounds, boundsErr, bounds)
	}
	arrayElement, readErr := array.value.ArrayAt([]int64{0})
	if readErr != nil {
		t.Fatalf("read compensated array: %v", readErr)
	}
	if got, _ := arrayElement.Int64(); got != 10 {
		t.Fatalf("array value after compensation = %d, want 10", got)
	}
	if second.compareCalls != 2 || second.writes != 1 {
		t.Fatalf("second scalar CAS/writes = %d/%d, want successful commit and failed compensation", second.compareCalls, second.writes)
	}
	if got, _ := second.value.Int64(); got != 21 {
		t.Fatalf("second scalar after failed compensation = %d, want committed value 21", got)
	}
	if third.compareCalls != 1 || third.writes != 1 {
		t.Fatalf("third scalar CAS/writes = %d/%d, want one unknown publication", third.compareCalls, third.writes)
	}
	if got, _ := third.value.Int64(); got != 31 {
		t.Fatalf("third scalar after unknown commit = %d, want published value 31", got)
	}
}


func TestSnapshotHostArgumentTransactionsRejectsTypedNilCoordinatorAndHandle(t *testing.T) {
	validCoordinator := &atomicHostTransactionCoordinator{}
	var typedNilCoordinator *atomicHostTransactionCoordinator
	var typedNilHandle *struct{ name string }

	tests := []struct {
		name        string
		coordinator runtime.HostArgumentTransactionCoordinator
		handle      any
	}{
		{
			name:        "typed nil coordinator",
			coordinator: typedNilCoordinator,
			handle:      "handle-A1",
		},
		{
			name:        "typed nil location handle",
			coordinator: validCoordinator,
			handle:      typedNilHandle,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base := &atomicHostTransactionReference{
				coordinator: validCoordinator,
				domain:      "workbook-1",
				location: runtime.HostArgumentTransactionLocation{
					Identity: "cell-A1",
					Handle:   "base-handle",
				},
			}
			reference := &fixedHostTransactionDescriptorReference{
				atomicHostTransactionReference: base,
				descriptor: runtime.HostArgumentTransactionDescriptor{
					Coordinator:    test.coordinator,
					CoordinatorID:  "atomic-host-coordinator",
					DomainIdentity: "workbook-1",
					Location: runtime.HostArgumentTransactionLocation{
						Identity: "cell-A1",
						Handle:   test.handle,
					},
				},
			}
			parameters := []*ast.Parameter{{
				Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef,
			}}
			supplied := []HostCallArgument{{
				Value: runtime.Empty(), Reference: reference,
			}}

			_, err := snapshotHostArgumentTransactions(
				parameters, supplied, []int{0}, map[int]string{0: "cell-A1"},
			)
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("snapshot error = %v, want ErrUnsupportedArgument", err)
			}
			if !strings.Contains(err.Error(), "argument 1") {
				t.Fatalf("snapshot error = %v, want failure attributed to argument 1", err)
			}
		})
	}
}

type typedNilHostArgumentTransactionCoordinator struct {
	*atomicHostTransactionCoordinator
	transaction *atomicHostTransaction
	beginErr    error
}

func (c *typedNilHostArgumentTransactionCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.beginCalls++
	return c.transaction, c.beginErr
}

func TestBeginHostArgumentTransactionRejectsTypedNilTransaction(t *testing.T) {
	beginFailure := errors.New("transaction initialization failed")
	tests := []struct {
		name     string
		beginErr error
	}{
		{name: "nil transaction without Begin error"},
		{name: "nil transaction with Begin error", beginErr: beginFailure},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base := &atomicHostTransactionCoordinator{}
			var typedNil *atomicHostTransaction
			coordinator := &typedNilHostArgumentTransactionCoordinator{
				atomicHostTransactionCoordinator: base,
				transaction: typedNil,
				beginErr:    test.beginErr,
			}
			descriptors := map[int]runtime.HostArgumentTransactionDescriptor{
				0: {
					Coordinator:    coordinator,
					CoordinatorID:  coordinator.Identity(),
					DomainIdentity: "workbook-1",
					Location: runtime.HostArgumentTransactionLocation{
						Identity: "cell-A1",
						Handle:   "handle-A1",
					},
				},
			}

			scope, err := beginHostArgumentTransaction(
				NewEvaluationContext(semantic.ModuleOptions{}),
				context.Background(),
				descriptors,
				nil,
			)
			if scope != nil {
				t.Fatal("transaction scope is non-nil for a typed-nil transaction")
			}
			if test.beginErr == nil {
				if !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("begin error = %v, want ErrUnsupportedArgument", err)
				}
			} else if !errors.Is(err, test.beginErr) {
				t.Fatalf("begin error = %v, want original Begin error %v", err, test.beginErr)
			}
			if coordinator.beginCalls != 1 {
				t.Fatalf("Begin calls = %d, want exactly one", coordinator.beginCalls)
			}
			if base.rollbackCalls != 0 || base.closeCalls != 0 {
				t.Fatalf("cleanup callbacks for a nil transaction = Rollback %d, Close %d; want neither", base.rollbackCalls, base.closeCalls)
			}
		})
	}
}

