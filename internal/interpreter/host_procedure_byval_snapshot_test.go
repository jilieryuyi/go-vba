package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
