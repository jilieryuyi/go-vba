package interpreter

import (
	"errors"
	"testing"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/token"
	"strings"
)

// ---- Consolidated from array_object_identity_test.go ----

type arrayIdentityTestObject struct {
	name     string
	identity string
}

func (o *arrayIdentityTestObject) VBATypeName() string { return o.name }
func (o *arrayIdentityTestObject) VBATypeIdentity() string { return o.identity }

func TestObjectArrayElementAssignmentEnforcesProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	base := &variable{
		name:                       "customers",
		value:                      runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Nothing()}, 0),
		arrayDeclared:              true,
		arrayElementDefault:        runtime.Nothing(),
		arrayElementObjectType:     "Customer",
		arrayElementObjectIdentity: "project.crm.Customer",
	}
	element, err := ctx.arrayElementCellFromBase("customers", base, []*ast.Argument{
		{Value: parseExpressionForContext("0")},
	})
	if err != nil {
		t.Fatalf("resolve array element: %v", err)
	}

	wrongProject := runtime.ObjectValue(&arrayIdentityTestObject{
		name: "Customer", identity: "project.billing.Customer",
	})
	if err := element.assignValue(wrongProject, ast.SetAssignment); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("cross-project object assignment error = %v, want ErrObjectTypeMismatch", err)
	}

	correctProject := runtime.ObjectValue(&arrayIdentityTestObject{
		name: "Customer", identity: "project.crm.Customer",
	})
	if err := element.assignValue(correctProject, ast.SetAssignment); err != nil {
		t.Fatalf("same-project object assignment: %v", err)
	}
	stored, err := base.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	value, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(*arrayIdentityTestObject)
	if !ok || typed.identity != "project.crm.Customer" {
		t.Fatalf("stored array element = %#v, want CRM Customer", object)
	}
}


func TestByValObjectArrayParameterRetainsIdentityThroughReDimAndErase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "ExerciseCustomers",
		Parameters: []*ast.Parameter{{
			Name: "customers", Type: &ast.TypeReference{Name: "Customer"},
			Passing: ast.ByVal, IsArray: true,
		}},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "CustomerService", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{procedure},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim customers() As Customer")); err != nil {
		t.Fatal(err)
	}
	arrayCell, err := ctx.Variables.findVariable("customers")
	if err != nil {
		t.Fatal(err)
	}
	arrayValue, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(&arrayIdentityTestObject{
		name: "Customer", identity: "project.billing::customer",
	})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("ownCustomer", runtime.ObjectValue(&arrayIdentityTestObject{
		name: "Customer", identity: "project.crm::customer",
	})); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		body string
		want error
	}{
		{
			name: "ReDim rejects foreign project element",
			body: "ReDim customers(0 To 1)\nSet customers(0) = foreignCustomer",
			want: ErrObjectTypeMismatch,
		},
		{
			name: "ReDim Preserve rejects foreign project element",
			body: "ReDim customers(0 To 1)\nReDim Preserve customers(0 To 3)\nSet customers(3) = foreignCustomer",
			want: ErrObjectTypeMismatch,
		},
		{
			name: "Erase and ReDim reject foreign project element",
			body: "ReDim customers(0 To 1)\nErase customers\nReDim customers(0 To 0)\nSet customers(0) = foreignCustomer",
			want: ErrObjectTypeMismatch,
		},
		{
			name: "same project element remains assignable",
			body: "ReDim customers(0 To 0)\nSet customers(0) = ownCustomer",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			procedure.Body = parseStatementsForContext(tc.body)
			_, callErr := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: arrayCell, value: arrayValue,
			}})
			if tc.want != nil && !errors.Is(callErr, tc.want) {
				t.Fatalf("procedure error = %v, want %v", callErr, tc.want)
			}
			if tc.want == nil && callErr != nil {
				t.Fatalf("same-project object array assignment failed: %v", callErr)
			}
			// The ByVal frame owns a cloned array value. ReDim/Erase and
			// element writes in the callee must not mutate the caller's array.
			callerValue, valueErr := arrayCell.currentValue()
			if valueErr != nil {
				t.Fatal(valueErr)
			}
			callerBounds, boundsErr := callerValue.ArrayBounds()
			if boundsErr != nil {
				t.Fatal(boundsErr)
			}
			if len(callerBounds) != 0 {
				t.Fatalf("ByVal procedure mutated caller array bounds: %v", callerBounds)
			}
		})
	}
}


func TestObjectArrayParameterPassingPreservesReferenceAndContainerSemantics(t *testing.T) {
	for _, passing := range []struct {
		name string
		mode ast.PassingMode
		wantCallerReplacement bool
	}{
		{name: "ByVal", mode: ast.ByVal, wantCallerReplacement: false},
		{name: "ByRef", mode: ast.ByRef, wantCallerReplacement: true},
	} {
		t.Run(passing.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
				Name: "Customer", Kind: ast.ClassModule,
			}); err != nil {
				t.Fatal(err)
			}

			original := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
			replacement := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
			if err := ctx.DeclareVariable("originalCustomer", runtime.ObjectValue(original)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("replacementCustomer", runtime.ObjectValue(replacement)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("Dim customers() As Customer\nReDim customers(0 To 0)\nSet customers(0) = originalCustomer")); err != nil {
				t.Fatal(err)
			}
			arrayCell, err := ctx.Variables.findVariable("customers")
			if err != nil {
				t.Fatal(err)
			}
			arrayValue, err := arrayCell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceCustomer",
				Parameters: []*ast.Parameter{{
					Name: "customers",
					Type: &ast.TypeReference{Name: "Customer"},
					Passing: passing.mode,
					IsArray: true,
				}},
				Body: parseStatementsForContext("Set customers(0) = replacementCustomer"),
			}
			if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: arrayCell, value: arrayValue,
			}}); err != nil {
				t.Fatalf("%s invocation failed: %v", passing.name, err)
			}

			callerValue, err := arrayCell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			element, err := callerValue.ArrayAt([]int64{0})
			if err != nil {
				t.Fatal(err)
			}
			object, err := element.Object()
			if err != nil {
				t.Fatal(err)
			}
			want := runtime.Object(original)
			if passing.wantCallerReplacement {
				want = replacement
			}
			if object != want {
				t.Fatalf("%s caller element = %p, want %p", passing.name, object, want)
			}

			// Even when the array container is copied (ByVal), its elements
			// remain object references; the original object instance is not cloned.
			if !passing.wantCallerReplacement && object != original {
				t.Fatalf("ByVal changed the caller's original object reference: got %p, want %p", object, original)
			}
		})
	}
}


func TestMultidimensionalObjectArrayPreserveRetainsObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	original := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	foreign := &arrayIdentityTestObject{name: "Customer", identity: "project.billing::customer"}
	if err := ctx.DeclareVariable("originalCustomer", runtime.ObjectValue(original)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(foreign)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim customers() As Customer
ReDim customers(-1 To 0, 2 To 3)
Set customers(-1, 2) = originalCustomer
ReDim Preserve customers(-1 To 0, 2 To 5)
`)); err != nil {
		t.Fatalf("declare, assign and preserve multidimensional object array: %v", err)
	}

	value, err := ctx.Resolve("customers")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 5}}
	if len(bounds) != len(wantBounds) || bounds[0] != wantBounds[0] || bounds[1] != wantBounds[1] {
		t.Fatalf("bounds after Preserve = %#v, want %#v", bounds, wantBounds)
	}
	element, err := value.ArrayAt([]int64{-1, 2})
	if err != nil {
		t.Fatal(err)
	}
	object, err := element.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != original {
		t.Fatalf("Preserve replaced object identity: got %p, want %p", object, original)
	}

	if err := ctx.Execute(parseStatementsForContext("Set customers(0, 5) = foreignCustomer")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("cross-project assignment after Preserve = %v, want ErrObjectTypeMismatch", err)
	}
	// A failed typed-element assignment must leave the preserved array and
	// previously stored object reference unchanged.
	value, err = ctx.Resolve("customers")
	if err != nil {
		t.Fatal(err)
	}
	element, err = value.ArrayAt([]int64{-1, 2})
	if err != nil {
		t.Fatal(err)
	}
	object, err = element.Object()
	if err != nil || object != original {
		t.Fatalf("failed assignment changed retained object: got %p, err=%v; want %p", object, err, original)
	}
}


func TestVariantFunctionAndPropertyGetReturnObjectArrayWithoutLosingReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}

	original := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	replacement := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	if err := ctx.DeclareVariable("originalCustomer", runtime.ObjectValue(original)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("replacementCustomer", runtime.ObjectValue(replacement)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim sourceCustomers() As Customer
ReDim sourceCustomers(4 To 5)
Set sourceCustomers(4) = originalCustomer
Set sourceCustomers(5) = replacementCustomer
`)); err != nil {
		t.Fatalf("initialize source object array: %v", err)
	}

	factory := &ast.Module{Name: "ArrayFactory", Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.FunctionProcedure, Name: "MakeCustomers",
			ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Body: parseStatementsForContext("MakeCustomers = sourceCustomers"),
		},
	}}
	if err := ctx.RegisterModule(factory); err != nil {
		t.Fatal(err)
	}
	holderModule := &ast.Module{Name: "ArrayHolder", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.PropertyGetProcedure, Name: "Customers",
			ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
			// The getter's own result slot is named Customers. Refer to the
			// source array by a name that does not collide with it, because a
			// procedure-local return variable shadows module scope.
			Body: parseStatementsForContext("Customers = sourceCustomers"),
		},
	}}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", holderModule); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.NewClassInstanceByIdentity("project.crm", "ArrayHolder")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	for _, expression := range []string{"MakeCustomers()", "holder.Customers"} {
		t.Run(expression, func(t *testing.T) {
			value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
			if evalErr != nil {
				t.Fatalf("evaluate %s: %v", expression, evalErr)
			}
			bounds, boundsErr := value.ArrayBounds()
			if boundsErr != nil {
				t.Fatalf("%s did not return an array: %v (kind %s)", expression, boundsErr, value.Kind())
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 4, Upper: 5}) {
				t.Fatalf("%s bounds = %#v, want 4 To 5", expression, bounds)
			}
			for index, want := range map[int64]interface{}{4: original, 5: replacement} {
				element, elementErr := value.ArrayAt([]int64{index})
				if elementErr != nil {
					t.Fatalf("%s element %d: %v", expression, index, elementErr)
				}
				object, objectErr := element.Object()
				if objectErr != nil || object != want {
					t.Fatalf("%s element %d object = %p, err=%v; want %p", expression, index, object, objectErr, want)
				}
			}
		})
	}
}


func TestVariantObjectArrayParameterPassingCopiesOrAliasesContainer(t *testing.T) {
	for _, passing := range []struct {
		name string
		mode ast.PassingMode
		wantCallerReplacement bool
	}{
		{name: "ByVal", mode: ast.ByVal, wantCallerReplacement: false},
		{name: "ByRef", mode: ast.ByRef, wantCallerReplacement: true},
	} {
		t.Run(passing.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			original := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
			replacement := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
			if err := ctx.DeclareVariable("originalCustomer", runtime.ObjectValue(original)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("replacementCustomer", runtime.ObjectValue(replacement)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(`
Dim customers() As Variant
ReDim customers(2 To 2)
Set customers(2) = originalCustomer
`)); err != nil {
				t.Fatalf("initialize Variant object array: %v", err)
			}
			arrayCell, err := ctx.Variables.findVariable("customers")
			if err != nil {
				t.Fatal(err)
			}
			arrayValue, err := arrayCell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceVariantCustomer",
				Parameters: []*ast.Parameter{{
					Name: "customers",
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
					Passing: passing.mode,
					IsArray: true,
				}},
				Body: parseStatementsForContext("Set customers(2) = replacementCustomer"),
			}
			if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: arrayCell, value: arrayValue,
			}}); err != nil {
				t.Fatalf("%s invocation failed: %v", passing.name, err)
			}
			callerValue, err := arrayCell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			element, err := callerValue.ArrayAt([]int64{2})
			if err != nil {
				t.Fatal(err)
			}
			object, err := element.Object()
			if err != nil {
				t.Fatal(err)
			}
			want := interface{}(original)
			if passing.wantCallerReplacement {
				want = replacement
			}
			if object != want {
				t.Fatalf("%s caller element = %p, want %p", passing.name, object, want)
			}
		})
	}
}


func TestVariantScalarByValParameterReceivesArrayWithIndependentContainer(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	original := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	replacement := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	if err := ctx.DeclareVariable("originalCustomer", runtime.ObjectValue(original)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("replacementCustomer", runtime.ObjectValue(replacement)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim customers() As Variant
ReDim customers(2 To 2)
Set customers(2) = originalCustomer
`)); err != nil {
		t.Fatalf("initialize source Variant array: %v", err)
	}
	arrayCell, err := ctx.Variables.findVariable("customers")
	if err != nil {
		t.Fatal(err)
	}
	arrayValue, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceVariantContainer",
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByVal,
		}},
		Body: parseStatementsForContext("Set value(2) = replacementCustomer"),
	}
	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
		cell: arrayCell, value: arrayValue,
	}}); err != nil {
		t.Fatalf("ByVal Variant scalar invocation with array value failed: %v", err)
	}
	callerValue, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	callerElement, err := callerValue.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	callerObject, err := callerElement.Object()
	if err != nil {
		t.Fatal(err)
	}
	if callerObject != original {
		t.Fatalf("ByVal Variant scalar changed caller array element: got %p, want %p", callerObject, original)
	}
}


func TestUnallocatedVariantArrayParameterPassingPreservesAllocationOwnership(t *testing.T) {
	for _, passing := range []struct {
		name string
		mode ast.PassingMode
		wantCallerAllocated bool
	}{
		{name: "ByVal", mode: ast.ByVal, wantCallerAllocated: false},
		{name: "ByRef", mode: ast.ByRef, wantCallerAllocated: true},
	} {
		t.Run(passing.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.Execute(parseStatementsForContext("Dim values() As Variant")); err != nil {
				t.Fatalf("declare unallocated dynamic array: %v", err)
			}
			arrayCell, err := ctx.Variables.findVariable("values")
			if err != nil {
				t.Fatal(err)
			}
			initial, err := arrayCell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			if initial.Kind() != runtime.ArrayKind || initial.IsArrayAllocated() {
				t.Fatalf("initial value = %s, allocated=%t; want unallocated dynamic array", initial.Kind(), initial.IsArrayAllocated())
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "AllocateValues",
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
					Passing: passing.mode,
					IsArray: true,
				}},
				Body: parseStatementsForContext("ReDim items(1 To 2)\nitems(1) = 42"),
			}
			if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: arrayCell, value: initial,
			}}); err != nil {
				t.Fatalf("%s invocation with unallocated array failed: %v", passing.name, err)
			}
			got, err := arrayCell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			if got.IsArrayAllocated() != passing.wantCallerAllocated {
				t.Fatalf("%s caller allocation state = %t, want %t", passing.name, got.IsArrayAllocated(), passing.wantCallerAllocated)
			}
			if passing.wantCallerAllocated {
				element, elementErr := got.ArrayAt([]int64{1})
				if elementErr != nil {
					t.Fatal(elementErr)
				}
				number, numberErr := element.Int64()
				if numberErr != nil || number != 42 {
					t.Fatalf("ByRef caller element = %v, %v; want 42", element, numberErr)
				}
			}
		})
	}
}


func TestExplicitArrayParameterRankRejectsMismatchedActualRank(t *testing.T) {
	for _, passing := range []struct {
		name string
		mode ast.PassingMode
	}{
		{name: "ByVal", mode: ast.ByVal},
		{name: "ByRef", mode: ast.ByRef},
	} {
		t.Run(passing.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.Execute(parseStatementsForContext("Dim values() As Variant\nReDim values(0 To 1, 0 To 1)")); err != nil {
				t.Fatalf("declare two-dimensional actual array: %v", err)
			}
			cell, err := ctx.Variables.findVariable("values")
			if err != nil {
				t.Fatal(err)
			}
			value, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "AcceptOneDimension",
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
					Passing: passing.mode,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}},
				}},
			}
			if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: cell, value: value,
			}}); err == nil {
				t.Fatalf("%s accepted a two-dimensional actual array for an explicitly one-dimensional parameter", passing.name)
			}
		})
	}
}


func TestEraseDynamicArrayParameterRespectsByValAndByRefOwnership(t *testing.T) {
	for _, passing := range []struct {
		name string
		mode ast.PassingMode
		wantCallerAllocated bool
	}{
		{name: "ByVal", mode: ast.ByVal, wantCallerAllocated: true},
		{name: "ByRef", mode: ast.ByRef, wantCallerAllocated: false},
	} {
		t.Run(passing.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.Execute(parseStatementsForContext(
				"Dim values() As Variant\nReDim values(4 To 5)\nvalues(4) = 17",
			)); err != nil {
				t.Fatalf("initialize dynamic array: %v", err)
			}
			cell, err := ctx.Variables.findVariable("values")
			if err != nil {
				t.Fatal(err)
			}
			value, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseValues",
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
					Passing: passing.mode,
					IsArray: true,
				}},
				Body: parseStatementsForContext("Erase items"),
			}
			if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: cell, value: value,
			}}); err != nil {
				t.Fatalf("%s Erase invocation failed: %v", passing.name, err)
			}
			got, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			if got.IsArrayAllocated() != passing.wantCallerAllocated {
				t.Fatalf("%s caller allocation state = %t, want %t", passing.name, got.IsArrayAllocated(), passing.wantCallerAllocated)
			}
			if passing.wantCallerAllocated {
				element, elementErr := got.ArrayAt([]int64{4})
				if elementErr != nil {
					t.Fatal(elementErr)
				}
				number, numberErr := element.Int64()
				if numberErr != nil || number != 17 {
					t.Fatalf("ByVal Erase changed caller element = %v, %v; want 17", element, numberErr)
				}
			}
		})
	}
}

func TestReDimPreserveParameterRespectsByValAndByRefOwnership(t *testing.T) {
	for _, passing := range []struct {
		name string
		mode ast.PassingMode
		wantCallerUpper int64
	}{
		{name: "ByVal", mode: ast.ByVal, wantCallerUpper: 2},
		{name: "ByRef", mode: ast.ByRef, wantCallerUpper: 4},
	} {
		t.Run(passing.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.Execute(parseStatementsForContext(
				"Dim values() As Variant\nReDim values(1 To 2)\nvalues(1) = 31\nvalues(2) = 32",
			)); err != nil {
				t.Fatalf("initialize dynamic array: %v", err)
			}
			cell, err := ctx.Variables.findVariable("values")
			if err != nil {
				t.Fatal(err)
			}
			value, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ExtendValues",
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
					Passing: passing.mode,
					IsArray: true,
				}},
				Body: parseStatementsForContext("ReDim Preserve items(1 To 4)\nitems(4) = 44"),
			}
			if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
				cell: cell, value: value,
			}}); err != nil {
				t.Fatalf("%s ReDim Preserve invocation failed: %v", passing.name, err)
			}
			got, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := got.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0].Upper != passing.wantCallerUpper {
				t.Fatalf("%s caller bounds = %#v, want upper bound %d", passing.name, bounds, passing.wantCallerUpper)
			}
			for index, want := range map[int64]int64{1: 31, 2: 32} {
				element, elementErr := got.ArrayAt([]int64{index})
				if elementErr != nil {
					t.Fatal(elementErr)
				}
				number, numberErr := element.Int64()
				if numberErr != nil || number != want {
					t.Fatalf("%s preserved element %d = %v, %v; want %d", passing.name, index, element, numberErr, want)
				}
			}
			if passing.mode == ast.ByRef {
				element, elementErr := got.ArrayAt([]int64{4})
				if elementErr != nil {
					t.Fatal(elementErr)
				}
				number, numberErr := element.Int64()
				if numberErr != nil || number != 44 {
					t.Fatalf("ByRef appended element = %v, %v; want 44", element, numberErr)
				}
			}
		})
	}
}


func TestVariantScalarByRefParameterAliasesArrayContainer(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	original := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	replacement := &arrayIdentityTestObject{name: "Customer", identity: "project.crm::customer"}
	if err := ctx.DeclareVariable("originalCustomer", runtime.ObjectValue(original)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("replacementCustomer", runtime.ObjectValue(replacement)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim customers As Variant
customers = Array(originalCustomer)
`)); err != nil {
		t.Fatalf("initialize Variant scalar containing array: %v", err)
	}
	cell, err := ctx.Variables.findVariable("customers")
	if err != nil {
		t.Fatal(err)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceVariantArrayElement",
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByRef,
		}},
		Body: parseStatementsForContext("Set value(0) = replacementCustomer"),
	}
	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
		cell: cell, value: value,
	}}); err != nil {
		t.Fatalf("ByRef Variant scalar invocation failed: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	element, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	object, err := element.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != replacement {
		t.Fatalf("ByRef Variant scalar array element = %p, want replacement object %p", object, replacement)
	}
}


func TestReconstructedArrayElementCellsShareRevisionByIndex(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	base := &variable{
		name:  "values",
		value: runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Long(1), runtime.Long(2)}, 0),
	}
	first, err := ctx.arrayElementCellFromBase("values(0)", base, []*ast.Argument{{Value: parseExpressionForContext("0")}})
	if err != nil { t.Fatal(err) }
	reconstructed, err := ctx.arrayElementCellFromBase("values(0)", base, []*ast.Argument{{Value: parseExpressionForContext("0")}})
	if err != nil { t.Fatal(err) }
	other, err := ctx.arrayElementCellFromBase("values(1)", base, []*ast.Argument{{Value: parseExpressionForContext("1")}})
	if err != nil { t.Fatal(err) }

	if err := first.assignValue(runtime.Long(10), ast.LetAssignment); err != nil {
		t.Fatalf("write first array element proxy: %v", err)
	}
	if first.revisionCounter().Load() != 1 || reconstructed.revisionCounter().Load() != 1 {
		t.Fatalf("same array index revisions = first:%d reconstructed:%d, want both 1",
			first.revisionCounter().Load(), reconstructed.revisionCounter().Load())
	}
	if other.revisionCounter().Load() != 0 {
		t.Fatalf("different array index revision = %d, want 0", other.revisionCounter().Load())
	}
	if err := reconstructed.assignValue(runtime.Long(11), ast.LetAssignment); err != nil {
		t.Fatalf("write reconstructed array element proxy: %v", err)
	}
	if first.revisionCounter().Load() != 2 || reconstructed.revisionCounter().Load() != 2 {
		t.Fatalf("same array index revisions after second write = first:%d reconstructed:%d, want both 2",
			first.revisionCounter().Load(), reconstructed.revisionCounter().Load())
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


// ---- Consolidated from array_runtime_test.go ----

func TestFixedLengthStringArrayReDimPreserveAndEraseLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim codes() As String * 2
ReDim codes(1 To 2)
codes(1) = "ABCDE"
codes(2) = "X"
ReDim Preserve codes(1 To 3)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("ReDim Preserve fixed-length String array: %v", err)
	}
	for expression, want := range map[string]string{
		"codes(1)": "AB",
		"codes(2)": "X ",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatal(err)
		}
		actual, textErr := value.Text()
		if textErr != nil || actual != want {
			t.Fatalf("%s = %q, %v; want %q", expression, actual, textErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Erase codes")); err != nil {
		t.Fatalf("Erase fixed-length dynamic String array: %v", err)
	}
	array, err := ctx.Resolve("codes")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("Erase must leave a dynamic String array unallocated")
	}
	defaultValue, err := array.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	if actual, textErr := defaultValue.Text(); textErr != nil || actual != "  " {
		t.Fatalf("array default after Erase = %q, %v; want two spaces", actual, textErr)
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim codes(5 To 5)")); err != nil {
		t.Fatalf("ReDim after Erase: %v", err)
	}
	zero, err := ctx.Evaluate(parseExpressionForContext("codes(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if actual, textErr := zero.Text(); textErr != nil || actual != "  " {
		t.Fatalf("new element after ReDim = %q, %v; want two spaces", actual, textErr)
	}
}

func TestReDimMultidimensionalArrayPreserveAndErase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim values()
ReDim values(1 To 2, -1 To 0)
values(1, -1) = 10
values(1, 0) = 20
ReDim Preserve values(1 To 2, -1 To 2)
values(2, 2) = 30
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("values(1, -1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := first.Int64(); number != 10 {
		t.Fatalf("first array value = %v, want 10", first)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("values(2, 2)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(last, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 30 {
		t.Fatalf("new preserved dimension value = %v, want 30", last)
	}
	if err := ctx.Execute(parseStatementsForContext("Erase values")); err != nil {
		t.Fatal(err)
	}
	array, err := ctx.Resolve("values")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic array should be unallocated after Erase")
	}
}

func TestFixedArrayEraseResetsElementsAndKeepsBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := `
Dim values(1 To 2) As Long
values(1) = 8
Erase values
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("fixed array value after Erase = %v, want 0", value)
	}
}

func TestArrayElementAssignmentUsesDeclaredTypeAndLetSetRules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := `
Dim numbers(0 To 1) As Long
numbers(0) = "7"
Dim values()
ReDim values(0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	number, err := ctx.Evaluate(parseExpressionForContext("numbers(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := number.Int64(); value != 7 {
		t.Fatalf("typed array element = %v, want Long 7", number)
	}

	objectValue := runtime.ObjectValue(&struct{ ID int }{ID: 1})
	if err := ctx.DeclareVariable("objectValue", objectValue); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Let values(0) = objectValue")); err == nil {
		t.Fatal("Let assignment must reject an object reference in an array element")
	}
	if err := ctx.Execute(parseStatementsForContext("Set values(0) = objectValue")); err != nil {
		t.Fatal(err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Kind() != runtime.ObjectKind {
		t.Fatalf("array element kind = %s, want Object", stored.Kind())
	}
}


func TestDynamicUDTArrayReDimPreserveAndEraseLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	module := &ast.Module{
		Name: "DynamicUDTArrayLifecycle",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Point",
				Fields: []*ast.VariableDeclarator{
					{Name: "X", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Y", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "points", Type: &ast.TypeReference{Name: "Point"}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("DynamicUDTArrayLifecycle", parseStatementsForContext(`
ReDim points(-2 To 0)
points(-2).X = 10
points(-1).X = 20
points(0).Y = 30
ReDim Preserve points(-2 To 2)
`)); err != nil {
		t.Fatalf("ReDim Preserve UDT array: %v", err)
	}
	array, err := ctx.modules[normalizeIdentifier("DynamicUDTArrayLifecycle")].variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		index []int64
		field string
		want  int64
	}{
		{[]int64{-2}, "X", 10},
		{[]int64{-1}, "X", 20},
		{[]int64{0}, "Y", 30},
	} {
		item, itemErr := array.ArrayAt(check.index)
		if itemErr != nil {
			t.Fatal(itemErr)
		}
		value, fieldErr := item.Field(check.field)
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		number, numberErr := value.Int64()
		if numberErr != nil || number != check.want {
			t.Fatalf("points(%d).%s = %v, %v; want %d", check.index[0], check.field, value, numberErr, check.want)
		}
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -2, Upper: 2}) {
		t.Fatalf("bounds after Preserve = %#v, want -2 To 2", bounds)
	}
	identityBefore, err := array.ArrayAt([]int64{-2})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := identityBefore.UserDefinedTypeIdentity()
	if err != nil || identity == "" {
		t.Fatalf("UDT element identity = %q, %v; want non-empty", identity, err)
	}
	if err := ctx.ExecuteModule("DynamicUDTArrayLifecycle", parseStatementsForContext("Erase points")); err != nil {
		t.Fatalf("Erase dynamic UDT array: %v", err)
	}
	array, err = ctx.modules[normalizeIdentifier("DynamicUDTArrayLifecycle")].variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic UDT array must be unallocated after Erase")
	}
	if err := ctx.ExecuteModule("DynamicUDTArrayLifecycle", parseStatementsForContext("ReDim points(5 To 5)")); err != nil {
		t.Fatalf("ReDim after Erase: %v", err)
	}
	array, err = ctx.modules[normalizeIdentifier("DynamicUDTArrayLifecycle")].variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	newElement, err := array.ArrayAt([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	newField, err := newElement.Field("X")
	if err != nil {
		t.Fatal(err)
	}
	newNumber, err := newField.Int64()
	if err != nil || newNumber != 0 {
		t.Fatalf("new UDT array element X = %d, %v; want 0", newNumber, err)
	}
	newIdentity, err := newElement.UserDefinedTypeIdentity()
	if err != nil || newIdentity != identity {
		t.Fatalf("new UDT element identity = %q, %v; want %q", newIdentity, err, identity)
	}
}


func TestMultiTargetReDimPreflightsEveryTargetBeforeMutation(t *testing.T) {
	t.Run("fixed array target", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(
			"Dim dynamicValues() As Long\n" +
				"Dim fixedValues(0 To 1) As Long",
		)); err != nil {
			t.Fatalf("declare arrays: %v", err)
		}
		err := ctx.Execute(parseStatementsForContext(
			"ReDim dynamicValues(0 To 2), fixedValues(0 To 2)",
		))
		if err == nil {
			t.Fatal("ReDim with a fixed array target must fail")
		}
		value, resolveErr := ctx.Resolve("dynamicValues")
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if value.IsArrayAllocated() {
			t.Fatal("earlier dynamic array was allocated even though a later target failed")
		}
	})

	t.Run("invalid later bounds", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(
			"Dim firstValues() As Long\n" +
				"Dim secondValues() As Long",
		)); err != nil {
			t.Fatalf("declare arrays: %v", err)
		}
		err := ctx.Execute(parseStatementsForContext(
			"ReDim firstValues(0 To 2), secondValues(3 To 1)",
		))
		if err == nil {
			t.Fatal("ReDim with descending bounds must fail")
		}
		for _, name := range []string{"firstValues", "secondValues"} {
			value, resolveErr := ctx.Resolve(name)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			if value.IsArrayAllocated() {
				t.Fatalf("%s was allocated despite a later ReDim validation failure", name)
			}
		}
	})

	t.Run("valid targets commit together", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(
			"Dim firstValues() As Long\n" +
				"Dim secondValues() As Long",
		)); err != nil {
			t.Fatalf("declare arrays: %v", err)
		}
		if err := ctx.Execute(parseStatementsForContext(
			"ReDim firstValues(-1 To 1), secondValues(4 To 6)",
		)); err != nil {
			t.Fatalf("ReDim valid target list: %v", err)
		}
		for name, want := range map[string]runtime.ArrayBound{
			"firstValues":  {Lower: -1, Upper: 1},
			"secondValues": {Lower: 4, Upper: 6},
		} {
			value, resolveErr := ctx.Resolve(name)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			bounds, boundsErr := value.ArrayBounds()
			if boundsErr != nil || len(bounds) != 1 || bounds[0] != want {
				t.Fatalf("%s bounds = %v, err=%v; want %#v", name, bounds, boundsErr, want)
			}
		}
	})
}


func TestMultiTargetReDimPreserveAndDuplicateValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim firstValues() As Long
Dim secondValues() As Long
ReDim firstValues(-1 To 1), secondValues(4 To 6)
firstValues(0) = 17
secondValues(5) = 29
ReDim Preserve firstValues(-1 To 3), secondValues(4 To 8)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("multi-target ReDim Preserve: %v", err)
	}
	for expression, want := range map[string]int64{"firstValues(0)": 17, "secondValues(5)": 29} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v, want %d", expression, value, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim firstValues(0 To 1), firstValues(2 To 3)")); err == nil {
		t.Fatal("duplicate target in one ReDim statement must fail")
	}
	boundsValue, err := ctx.Resolve("firstValues")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := boundsValue.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 3}) {
		t.Fatalf("duplicate ReDim changed original bounds: %v, err=%v", bounds, err)
	}
}

func TestMultiTargetErasePreflightsAllTargets(t *testing.T) {
	t.Run("later non-array target leaves earlier array unchanged", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(`
Dim firstValues() As Long
Dim notAnArray As Long
ReDim firstValues(2 To 3)
firstValues(2) = 41
notAnArray = 9
`)); err != nil {
			t.Fatalf("setup: %v", err)
		}
		if err := ctx.Execute(parseStatementsForContext("Erase firstValues, notAnArray")); err == nil {
			t.Fatal("Erase must reject a non-array later target")
		}
		value, err := ctx.Evaluate(parseExpressionForContext("firstValues(2)"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != 41 {
			t.Fatalf("firstValues(2) = %v after failed Erase, want 41", value)
		}
	})

	t.Run("valid dynamic and fixed arrays erase together", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(`
Dim dynamicValues() As Long
Dim fixedValues(1 To 2) As Long
ReDim dynamicValues(-2 To 0)
dynamicValues(-2) = 5
fixedValues(1) = 8
Erase dynamicValues, fixedValues
`)); err != nil {
			t.Fatalf("multi-target Erase: %v", err)
		}
		dynamic, err := ctx.Resolve("dynamicValues")
		if err != nil {
			t.Fatal(err)
		}
		if dynamic.IsArrayAllocated() {
			t.Fatal("dynamic array should be unallocated after Erase")
		}
		fixed, err := ctx.Evaluate(parseExpressionForContext("fixedValues(1)"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := fixed.Int64(); got != 0 {
			t.Fatalf("fixedValues(1) = %v after Erase, want 0", fixed)
		}
	})

	t.Run("duplicate target rejected without mutation", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext("Dim values() As Long: ReDim values(0 To 1): values(0) = 12")); err != nil {
			t.Fatal(err)
		}
		if err := ctx.Execute(parseStatementsForContext("Erase values, values")); err == nil {
			t.Fatal("duplicate Erase target must fail")
		}
		value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != 12 {
			t.Fatalf("values(0) = %v after duplicate Erase, want 12", value)
		}
	})
}


func TestMultiTargetReDimRollsBackEarlierCellWhenLaterWriterFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(`
Dim firstValues() As Long
Dim secondValues() As Long
ReDim firstValues(0 To 1), secondValues(4 To 5)
firstValues(0) = 11
secondValues(4) = 22
`)); err != nil {
		t.Fatalf("setup: %v", err)
	}
	second, err := ctx.Variables.findVariable("secondValues")
	if err != nil {
		t.Fatal(err)
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return errors.New("simulated host write failure")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim firstValues(0 To 3), secondValues(4 To 7)")); err == nil {
		t.Fatal("expected second target writer failure")
	}
	for name, want := range map[string]runtime.ArrayBound{
		"firstValues":  {Lower: 0, Upper: 1},
		"secondValues": {Lower: 4, Upper: 5},
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil || len(bounds) != 1 || bounds[0] != want {
			t.Fatalf("%s bounds after failed commit = %v, err=%v; want %#v", name, bounds, boundsErr, want)
		}
	}
	for expression, want := range map[string]int64{"firstValues(0)": 11, "secondValues(4)": 22} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v after failed commit, want %d", expression, value, want)
		}
	}
}

func TestMultiTargetEraseRollsBackEarlierCellWhenLaterWriterFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(`
Dim firstValues() As Long
Dim secondValues() As Long
ReDim firstValues(0 To 1), secondValues(4 To 5)
firstValues(0) = 31
secondValues(4) = 42
`)); err != nil {
		t.Fatalf("setup: %v", err)
	}
	second, err := ctx.Variables.findVariable("secondValues")
	if err != nil {
		t.Fatal(err)
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return errors.New("simulated host write failure")
	}
	if err := ctx.Execute(parseStatementsForContext("Erase firstValues, secondValues")); err == nil {
		t.Fatal("expected second target writer failure")
	}
	for name, want := range map[string]runtime.ArrayBound{
		"firstValues":  {Lower: 0, Upper: 1},
		"secondValues": {Lower: 4, Upper: 5},
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil || len(bounds) != 1 || bounds[0] != want {
			t.Fatalf("%s bounds after failed Erase = %v, err=%v; want %#v", name, bounds, boundsErr, want)
		}
	}
	for expression, want := range map[string]int64{"firstValues(0)": 31, "secondValues(4)": 42} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v after failed Erase, want %d", expression, value, want)
		}
	}
}

func TestFixedLengthStringArrayElementByRefRetainsWidthAndCallerIsolation(t *testing.T) {
	for _, mode := range []struct {
		name string
		passing ast.PassingMode
		wantCallerChange bool
	}{
		{name: "ByRef", passing: ast.ByRef, wantCallerChange: true},
		{name: "ByVal", passing: ast.ByVal, wantCallerChange: false},
	} {
		t.Run(mode.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.Execute(parseStatementsForContext(`
Dim codes() As String * 2
ReDim codes(4 To 4)
codes(4) = "A"
`)); err != nil {
				t.Fatalf("declare fixed-length String array: %v", err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceCode",
				Parameters: []*ast.Parameter{{
					Name: "code", Type: &ast.TypeReference{Name: "String"},
					Passing: mode.passing,
				}},
				Body: parseStatementsForContext(`code = "WXYZ"`),
			}
			if err := ctx.RegisterModule(&ast.Module{Name: "FixedStringArrayMutator", Declarations: []ast.Declaration{procedure}}); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("FixedStringArrayMutator.ReplaceCode codes(4)")); err != nil {
				t.Fatalf("%s call with array element: %v", mode.name, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("codes(4)"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Text()
			if err != nil {
				t.Fatal(err)
			}
			want := "A "
			if mode.wantCallerChange {
				want = "WX"
			}
			if got != want {
				t.Fatalf("%s caller element = %q, want %q", mode.name, got, want)
			}
		})
	}
}

func TestFixedLengthStringArrayElementByRefPreserveKeepsNormalizedValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(`
Dim codes() As String * 3
ReDim codes(-1 To 0)
codes(-1) = "AB"
codes(0) = "LONG"
`)); err != nil {
		t.Fatalf("initialize fixed-length array: %v", err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "Append",
		Parameters: []*ast.Parameter{{
			Name: "code", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByRef,
		}},
		Body: parseStatementsForContext(`code = code & "Z"`),
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "FixedStringArrayPreserver", Declarations: []ast.Declaration{procedure}}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("FixedStringArrayPreserver.Append codes(-1)\nReDim Preserve codes(-1 To 2)")); err != nil {
		t.Fatalf("ByRef update and ReDim Preserve: %v", err)
	}
	for expression, want := range map[string]string{"codes(-1)": "ABZ", "codes(0)": "LON"} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Text()
		if err != nil || got != want {
			t.Fatalf("%s = %q, %v; want %q", expression, got, err, want)
		}
	}
	newValue, err := ctx.Evaluate(parseExpressionForContext("codes(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := newValue.Text(); err != nil || got != "   " {
		t.Fatalf("new preserved element = %q, %v; want three spaces", got, err)
	}
}


func TestExplicitIndexExpressionResolvesUDTArrayFieldLValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	module := &ast.Module{
		Name: "ExplicitUDTArrayFieldIndex",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "LeafRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Values",
					Type: &ast.TypeReference{Name: "Long"},
					IsArray: true,
					Dimensions: []*ast.ArrayBound{
						{
							Lower: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
							Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
						},
						{
							Lower: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "-1"}},
							Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
						},
					},
				}},
			},
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{{
					Name: "Payload",
					Type: &ast.TypeReference{Name: "LeafRecord"},
				}},
			},
			&ast.ProcedureDeclaration{
				Name: "SetSecond",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "target",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}, {
					Name: "other",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}},
				Body: []ast.Statement{
					&ast.AssignmentStatement{
						Target: &ast.IndexExpression{
							Target: &ast.MemberExpression{
								Receiver: &ast.MemberExpression{
									Receiver: &ast.IdentifierExpression{Name: "target"},
									Name: "Payload",
								},
								Name: "Values",
						},
							Indices: []ast.Expression{
								&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
								&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
							},
						},
						Value: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "92"}},
						Kind: ast.LetAssignment,
					},
					&ast.AssignmentStatement{
						Target: &ast.IndexExpression{
							Target: &ast.MemberExpression{
								Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "other"}, Name: "Payload"},
								Name: "Values",
							},
							Indices: []ast.Expression{
							&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
							&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
						},
						},
						Value: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "93"}},
						Kind: ast.LetAssignment,
					},
				},
			},
			&ast.ProcedureDeclaration{
				Name: "ForwardThird",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "outer",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}, {
					Name: "outerAlias",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}},
				Body: parseStatementsForContext("ForwardSecond outer, outerAlias"),
			},
			&ast.ProcedureDeclaration{
				Name: "ForwardSecond",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "forwarded",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}, {
					Name: "forwardedAlias",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}},
				Body: parseStatementsForContext("SetSecond forwarded, forwardedAlias"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	// RegisterModule keeps module declarations in a distinct variable
	// environment. Resolve the lvalue in that module scope rather than the
	// caller's empty root scope, and declare the module-local UDT value there.
	moduleState := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleState == nil {
		t.Fatal("registered module state is missing")
	}
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = moduleState.variables, moduleState
	defer func() {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
	}()
	if err := ctx.Execute(parseStatementsForContext("Dim record As Record")); err != nil {
		t.Fatalf("declare module-local UDT variable: %v", err)
	}

	expression := &ast.IndexExpression{
		Target: &ast.MemberExpression{
			Receiver: &ast.MemberExpression{
				Receiver: &ast.IdentifierExpression{Name: "record"},
				Name: "Payload",
			},
			Name: "Values",
		},
		Indices: []ast.Expression{
			&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
			&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
		},
	}
	cell, err := ctx.resolveLValue(expression)
	if err != nil {
		t.Fatalf("resolve explicit UDT array field lvalue: %v", err)
	}
	if err := cell.assignValue(runtime.Long(91), ast.LetAssignment); err != nil {
		t.Fatalf("assign UDT array field element: %v", err)
	}
	value, err := ctx.Evaluate(expression)
	if err != nil {
		t.Fatalf("read explicit UDT array field index: %v", err)
	}
	if number, _ := value.Int64(); number != 91 {
		t.Fatalf("record.Payload.Values(1, 0) = %v, want 91", value)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardThird record, record")); err != nil {
		t.Fatalf("invoke ByRef procedure with explicit indexed UDT field target: %v", err)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("record.Payload.Values(1, 0)"))
	if err != nil {
		t.Fatalf("read ByRef-updated UDT array field: %v", err)
	}
	if number, _ := value.Int64(); number != 93 {
		t.Fatalf("record.Payload.Values(1, 0) after ByRef procedure = %v, want 93", value)
	}
}


// ---- Consolidated from array_shape_preflight_test.go ----

func TestArrayIndexShapeIsValidatedBeforeEvaluatingAnySubscript(t *testing.T) {
	evaluations := 0
	_, err := evaluateArrayIndexExpressions(
		[]ast.Expression{parseExpressionForContext("1"), nil},
		func(expression ast.Expression) (runtime.Variant, error) {
			evaluations++
			return runtime.Long(1), nil
		},
	)
	if err == nil {
		t.Fatal("expected malformed second subscript to fail")
	}
	if evaluations != 0 {
		t.Fatalf("evaluated %d subscripts before rejecting malformed shape; want 0", evaluations)
	}
}

func TestArrayBoundsShapeIsValidatedBeforeEvaluatingAnyBound(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ArrayBoundsPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Bump", ast.FunctionProcedure, nil, longType,
				"counter = counter + 1\nBump = counter"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, err := ctx.evaluateArrayBounds([]*ast.ArrayBound{
		{Upper: parseExpressionForContext("Bump()")},
		nil,
	})
	if err == nil {
		t.Fatal("expected malformed second array dimension to fail")
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := counter.Int64(); got != 0 {
		t.Fatalf("first dimension expression ran before shape validation: counter = %d, want 0", got)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// ---- Consolidated from array_transaction_test.go ----

// Source: internal/interpreter/array_transaction_preflight_early_exit_test.go
// A later target can fail during preflight, before the transaction reaches
// bound evaluation or replacement staging. Snapshots acquired for earlier
// targets must still be released on every such exit.
func TestArrayTransactionPreflightReleasesEarlierSnapshots(t *testing.T) {
	for _, operation := range []string{
		"ReDim first(0 To 2), objectValue(0 To 1)",
		"Erase first, objectValue",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := `
Dim first()
ReDim first(0 To 1)
Set first(0) = objectValue
Set first(1) = objectValue
`
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize array: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected later non-array target to be rejected")
			}
			releaseDelta := state.releases - beforeReleases
			if state.clones != beforeClones {
				t.Fatalf("preflight changed outstanding references: before=%d after=%d", beforeClones, state.clones)
			}
			if strings.HasPrefix(operation, "Erase") {
				// Erase validates every target kind before acquiring any
				// snapshots, so a later invalid target must not cause
				// AddRef/Release traffic for an earlier array.
				if releaseDelta != 0 {
					t.Fatalf("invalid Erase preflight released %d temporary references; want no snapshot acquisition", releaseDelta)
				}
			} else if releaseDelta == 0 {
				// ReDim acquires snapshots while walking targets; when a
				// later target is invalid, the earlier snapshot must close.
				t.Fatal("ReDim preflight did not release its temporary object-reference snapshot")
			}

			array, err := ctx.Evaluate(parseExpressionForContext("first"))
			if err != nil {
				t.Fatalf("read original array: %v", err)
			}
			bounds, err := array.ArrayBounds()
			if err != nil {
				t.Fatalf("read original bounds: %v", err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("array bounds after rejected transaction = %#v, want original 0 To 1", bounds)
			}
			if err := runtime.CloseOwnedObjectReferences(array); err != nil {
				t.Fatalf("close array snapshot: %v", err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != 0 {
				t.Fatalf("object references unbalanced after context teardown: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

func TestArrayTransactionPreflightSnapshotOwnershipOnDuplicateTarget(t *testing.T) {
	for _, operation := range []string{
		"ReDim first(0 To 1), first(0 To 2)",
		"Erase first, first",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := `
Dim first()
ReDim first(0 To 1)
Set first(0) = objectValue
`
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize array: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected duplicate target to be rejected")
			}
			releaseDelta := state.releases - beforeReleases
			if strings.HasPrefix(operation, "Erase") {
				// Erase validates every target kind and duplicate identity before
				// acquiring any owned snapshots, so rejection must cause no
				// reference traffic at all.
				if state.clones != beforeClones || releaseDelta != 0 {
					t.Fatalf("duplicate Erase preflight changed references: before=%d after=%d, successful Releases=%d; want no snapshot acquisition", beforeClones, state.clones, releaseDelta)
				}
			} else if state.clones != beforeClones || releaseDelta == 0 {
				// ReDim acquires the first target snapshot before discovering
				// that the second target aliases it; that snapshot must close.
				t.Fatalf("duplicate ReDim snapshot changed outstanding references: before=%d after=%d, successful Releases=%d", beforeClones, state.clones, releaseDelta)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != 0 {
				t.Fatalf("object references unbalanced after context teardown: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

// Source: internal/interpreter/array_transaction_preflight_snapshot_cleanup_test.go
func TestArrayTransactionPreflightSnapshotOwnershipForInvalidTargetKind(t *testing.T) {
	for _, operation := range []string{
		"ReDim objectValue(0 To 1)",
		"Erase objectValue",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected non-array target to be rejected")
			}
			gotReleases := state.releases - beforeReleases
			if strings.HasPrefix(operation, "Erase") {
				// Erase rejects a non-array based on its kind before taking an
				// owned snapshot, so there is nothing to release.
				if state.clones != beforeClones || gotReleases != 0 {
					t.Fatalf("invalid Erase preflight changed references: outstanding before=%d after=%d, successful Releases=%d; want no snapshot acquisition", beforeClones, state.clones, gotReleases)
				}
			} else if state.clones != beforeClones || gotReleases != 1 {
				t.Fatalf("invalid ReDim snapshot ownership: outstanding before=%d after=%d, successful Releases=%d; want unchanged outstanding count and one Release", beforeClones, state.clones, gotReleases)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != 0 {
				t.Fatalf("object references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

// Source: internal/interpreter/array_transaction_rollback_test.go
func TestReDimReportsRollbackFailureAlongsideCommitFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	defer func() {
		if err := ctx.Close(); err != nil {
			t.Errorf("close context: %v", err)
		}
	}()
	if err := ctx.Execute(parseStatementsForContext("Dim first(), second()")); err != nil {
		t.Fatalf("declare arrays: %v", err)
	}

	commitErr := errors.New("second target write failed")
	rollbackErr := errors.New("first target restore failed")
	first, err := ctx.Variables.findVariable("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Variables.findVariable("second")
	if err != nil {
		t.Fatal(err)
	}
	firstWrites := 0
	first.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		firstWrites++
		if firstWrites == 2 {
			return rollbackErr
		}
		return nil
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return commitErr
	}

	err = ctx.Execute(parseStatementsForContext("ReDim first(0 To 1), second(0 To 1)"))
	if !errors.Is(err, commitErr) {
		t.Fatalf("ReDim error = %v, want original commit error", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("ReDim error = %v, want rollback error to remain discoverable", err)
	}
	if firstWrites != 2 {
		t.Fatalf("first target writes = %d, want commit plus rollback attempt", firstWrites)
	}
}

func TestEraseReportsRollbackFailureAlongsideCommitFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	defer func() {
		if err := ctx.Close(); err != nil {
			t.Errorf("close context: %v", err)
		}
	}()
	if err := ctx.Execute(parseStatementsForContext("Dim first(), second()\nReDim first(0 To 1), second(0 To 1)")); err != nil {
		t.Fatalf("declare and allocate arrays: %v", err)
	}

	commitErr := errors.New("second Erase target write failed")
	rollbackErr := errors.New("first Erase target restore failed")
	first, err := ctx.Variables.findVariable("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Variables.findVariable("second")
	if err != nil {
		t.Fatal(err)
	}
	firstWrites := 0
	first.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		firstWrites++
		if firstWrites == 2 {
			return rollbackErr
		}
		return nil
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return commitErr
	}

	err = ctx.Execute(parseStatementsForContext("Erase first, second"))
	if !errors.Is(err, commitErr) {
		t.Fatalf("Erase error = %v, want original commit error", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("Erase error = %v, want rollback error to remain discoverable", err)
	}
	if firstWrites != 2 {
		t.Fatalf("first target writes = %d, want commit plus rollback attempt", firstWrites)
	}
}

func TestArrayTransactionsRollbackCurrentTargetAfterCommittedCleanupFailure(t *testing.T) {
	for _, operation := range []string{"ReDim Preserve first(0 To 0), second(0 To 0)", "Erase first, second"} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := "Dim first(), second()\nReDim first(0 To 1), second(0 To 1)\nSet second(0) = objectValue\nSet second(1) = objectValue"
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize arrays: %v", err)
			}

			// The first target has no object graph to release. The second
			// target's old graph fails during Release, after its replacement
			// has already been published into the variable cell.
			state.failNext = 1
			err := ctx.Execute(parseStatementsForContext(operation))
			if err == nil {
				t.Fatal("expected injected old-array Release failure")
			}
			if strings.Contains(err.Error(), "VBA assignment committed before cleanup error") {
				t.Fatalf("internal transaction marker leaked into user-facing error: %v", err)
			}

			for _, name := range []string{"first", "second"} {
				array, readErr := ctx.Evaluate(parseExpressionForContext(name))
				if readErr != nil {
					t.Fatalf("read %s after failed transaction: %v", name, readErr)
				}
				bounds, boundsErr := array.ArrayBounds()
				if boundsErr != nil {
					t.Fatalf("read %s bounds: %v", name, boundsErr)
				}
				if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
					t.Fatalf("%s bounds after failed transaction = %#v, want original 0 To 1", name, bounds)
				}
				if closeErr := runtime.CloseOwnedObjectReferences(array); closeErr != nil {
					t.Fatalf("release %s snapshot: %v", name, closeErr)
				}
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != 0 {
				t.Fatalf("object reference imbalance after rollback: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

// Source: internal/interpreter/array_transaction_snapshot_cleanup_test.go
func TestReDimReleasesEarlierStagedSnapshotsWhenLaterBoundEvaluationFails(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim first(), second()
ReDim first(0 To 1), second(0 To 1)
Set first(0) = objectValue
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("initialize arrays: %v", err)
	}
	beforeClones, beforeReleases := state.clones, state.releases

	err := ctx.Execute(parseStatementsForContext("ReDim Preserve first(0 To 2), second(0 To 1 / 0)"))
	if err == nil {
		t.Fatal("expected later bound evaluation to fail")
	}
	if state.clones != beforeClones {
		t.Fatalf("failed ReDim changed outstanding references before cleanup: before=%d after=%d", beforeClones, state.clones)
	}
	if state.releases <= beforeReleases {
		t.Fatalf("temporary staged object references were not released: Release before=%d after=%d", beforeReleases, state.releases)
	}
	for _, name := range []string{"first", "second"} {
		value, readErr := ctx.Evaluate(parseExpressionForContext(name))
		if readErr != nil {
			t.Fatalf("read %s: %v", name, readErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil {
			t.Fatalf("read %s bounds: %v", name, boundsErr)
		}
		if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
			t.Fatalf("%s bounds after failed transaction = %#v, want original 0 To 1", name, bounds)
		}
		if closeErr := runtime.CloseOwnedObjectReferences(value); closeErr != nil {
			t.Fatalf("close %s snapshot: %v", name, closeErr)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("object references unbalanced after failed transaction: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Source: internal/interpreter/array_transaction_udt_storage_identity_test.go
func TestArrayTransactionsDetectRepeatedUDTArrayFieldStorage(t *testing.T) {
	for _, operation := range []string{
		"ReDim record.Values(0 To 2), record.Values(0 To 3)",
		"Erase record.Values, record.Values",
	} {
		t.Run(operation, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "UDTArrayStorageIdentity",
				Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{
						Name: "Record",
						Fields: []*ast.VariableDeclarator{{
							Name: "Values",
							Type: &ast.TypeReference{Name: "Long"},
							IsArray: true,
						}},
					},
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
						Name: "record",
						Type: &ast.TypeReference{Name: "Record"},
					}}},
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
				"ReDim record.Values(0 To 1)\nrecord.Values(0) = 73",
			)); err != nil {
				t.Fatalf("initialize UDT array field: %v", err)
			}
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(operation)); err == nil {
				t.Fatal("repeated UDT array field target must be rejected")
			}
			cell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("record")
			if err != nil {
				t.Fatalf("find UDT variable: %v", err)
			}
			value, err := cell.currentValue()
			if err != nil {
				t.Fatalf("read UDT variable: %v", err)
			}
			array, err := value.Field("Values")
			if err != nil {
				t.Fatalf("read UDT array field: %v", err)
			}
			bounds, err := array.ArrayBounds()
			if err != nil {
				t.Fatalf("read array bounds: %v", err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("rejected transaction changed UDT array bounds: %#v", bounds)
			}
			element, err := array.ArrayAt([]int64{0})
			if err != nil {
				t.Fatalf("read preserved element: %v", err)
			}
			if got, _ := element.Int64(); got != 73 {
				t.Fatalf("element after rejected transaction = %v, want 73", element)
			}
			for _, owned := range []runtime.Variant{element, array, value} {
				if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
					t.Fatalf("release snapshot: %v", err)
				}
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}


// ---- Consolidated from object_array_test.go ----

// Source: internal/interpreter/object_array_element_argument_passing_test.go
// Object array elements are assignable storage locations. ByRef must alias
// that element through nested calls, while ByVal must only replace its local
// parameter slot.
func TestObjectArrayElementByRefForwardingAndByValIsolation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ObjectArrayElementPassing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByRef",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardClearByRef",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ClearByRef target"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByVal",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("firstObject", runtime.ObjectValue(&arrayIdentityTestObject{name: "HostObject", identity: "test.host.HostObject"})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("secondObject", runtime.ObjectValue(&arrayIdentityTestObject{name: "HostObject", identity: "test.host.HostObject"})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim items() As Object\n" +
			"ReDim items(0 To 1)\n" +
			"Set items(0) = firstObject\n" +
			"Set items(1) = secondObject",
	)); err != nil {
		t.Fatalf("initialize object array: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("ForwardClearByRef items(0)")); err != nil {
		t.Fatalf("forward ByRef object array element: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read first array element after ByRef forwarding: %v", err)
	}
	if first.Kind() != runtime.NothingKind {
		t.Fatalf("items(0) kind = %s; want Nothing after nested ByRef replacement", first.Kind())
	}

	if err := ctx.Execute(parseStatementsForContext("ClearByVal items(1)")); err != nil {
		t.Fatalf("pass object array element ByVal: %v", err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("items(1)"))
	if err != nil {
		t.Fatalf("read second array element after ByVal call: %v", err)
	}
	if second.Kind() != runtime.ObjectKind {
		t.Fatalf("items(1) kind = %s; want Object because ByVal replacement must remain local", second.Kind())
	}
}

// Source: internal/interpreter/object_array_fixed_erase_multidimensional_preserve_test.go
func TestFixedObjectArrayEraseReleasesElementsAndPreservesAllocation(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	source := `
Dim values(0 To 1) As Object
Set values(0) = objectValue
Set values(1) = objectValue
Erase values
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute fixed object array Erase: %v", err)
	}
	array, err := ctx.Evaluate(parseExpressionForContext("values"))
	if err != nil {
		t.Fatalf("read fixed array after Erase: %v", err)
	}
	if !array.IsArrayAllocated() {
		t.Fatal("Erase of a fixed-size array must preserve its allocation and bounds")
	}
	for _, index := range []int64{0, 1} {
		value, elementErr := array.ArrayAt([]int64{index})
		if elementErr != nil {
			t.Fatalf("read reset element %d: %v", index, elementErr)
		}
		if value.Kind() != runtime.NothingKind {
			t.Errorf("element %d after Erase has kind %v, want Nothing", index, value.Kind())
		}
		if closeErr := runtime.CloseOwnedObjectReferences(value); closeErr != nil {
			t.Fatalf("close element snapshot %d: %v", index, closeErr)
		}
	}
	if err := runtime.CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("close array snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("object references unbalanced after fixed Erase: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

func TestMultidimensionalObjectArrayReDimPreserveReleasesOnlyTruncatedElements(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	source := `
Dim values()
ReDim values(0 To 1, 0 To 1)
Set values(0, 0) = objectValue
Set values(0, 1) = objectValue
Set values(1, 0) = objectValue
Set values(1, 1) = objectValue
ReDim Preserve values(0 To 1, 0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute multidimensional ReDim Preserve: %v", err)
	}
	for _, expression := range []string{"values(0, 0)", "values(1, 0)"} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("read preserved element %s: %v", expression, err)
		}
		if _, err := value.Object(); err != nil {
			t.Fatalf("preserved element %s lost its object: %v", expression, err)
		}
		if err := runtime.CloseOwnedObjectReferences(value); err != nil {
			t.Fatalf("close preserved element snapshot %s: %v", expression, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Erase values")); err != nil {
		t.Fatalf("Erase resized multidimensional array: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("object references unbalanced after multidimensional Preserve: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Source: internal/interpreter/object_array_redim_erase_execution_test.go
func TestObjectArrayReDimPreserveAndEraseStatementsBalanceReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim values()
ReDim values(0 To 1)
Set values(0) = objectValue
Set values(1) = objectValue
ReDim Preserve values(0 To 0)
Erase values
ReDim values(0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("execute object-array ReDim/Erase sequence: %v", err)
	}
	array, err := ctx.Evaluate(parseExpressionForContext("values"))
	if err != nil {
		t.Fatalf("read reallocated dynamic array: %v", err)
	}
	if !array.IsArrayAllocated() {
		t.Fatal("ReDim after Erase should allocate the dynamic array")
	}
	if err := runtime.CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("release array snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("object reference imbalance after interpreter teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

func TestObjectArrayReDimPreserveRetriesFailedTransactionSnapshotRelease(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim values()
ReDim values(0 To 1)
Set values(0) = objectValue
Set values(1) = objectValue
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("initialize object array: %v", err)
	}

	// Fail two Releases during ReDim's transaction-snapshot cleanup. The
	// transaction's cleanup owners must retain or complete every failed release
	// so Context.Close can finish without leaking an object reference.
	state.failNext = 2
	if err := ctx.Execute(parseStatementsForContext("ReDim Preserve values(0 To 0)")); err == nil {
		t.Fatal("expected ReDim Preserve to report the injected transaction-snapshot Release failure")
	}
	if state.failNext != 0 {
		t.Fatalf("ReDim Preserve consumed %d of 2 injected Release failures; cleanup path did not exercise the expected retry boundary", 2-state.failNext)
	}
	// A Release callback can fail after its owning layer has already taken
	// responsibility for retrying it. Depending on which transaction snapshot
	// encountered the injected failures, that retry may be completed inline or
	// remain queued on the cell/Context. The observable contract is that teardown
	// can finish and every acquired reference is eventually released.
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should finish cleanup after injected transaction-snapshot Release failures: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("object references remain unbalanced after retry: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Source: internal/interpreter/object_array_redim_erase_ownership_test.go
func TestObjectArrayReDimPreserveShrinkAndEraseBalanceOwnedReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	object := runtime.ObjectValue(&environmentOwnedObject{state: state})
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Nothing())
	if err != nil {
		t.Fatalf("create object array: %v", err)
	}
	if err := array.SetArrayAt([]int64{0}, object); err != nil {
		t.Fatalf("set first object element: %v", err)
	}
	if err := array.SetArrayAt([]int64{1}, object); err != nil {
		t.Fatalf("set second object element: %v", err)
	}
	if state.clones != 2 {
		t.Fatalf("array element AddRef count = %d, want 2", state.clones)
	}

	shrunk, err := array.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve shrink: %v", err)
	}
	if state.clones != 3 {
		t.Fatalf("preserved element AddRef count = %d, want 3", state.clones)
	}
	preserved, err := shrunk.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read preserved element: %v", err)
	}
	if _, err := preserved.Object(); err != nil {
		t.Fatalf("preserved element lost object identity: %v", err)
	}
	// ArrayAt returns an independently-owned element snapshot; close it
	// before releasing either owning array.
	if err := runtime.CloseOwnedObjectReferences(preserved); err != nil {
		t.Fatalf("release element snapshot: %v", err)
	}

	if err := runtime.CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("release pre-ReDim array: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("releases after old array cleanup and snapshot = %d, want 3", state.releases)
	}

	erased, err := shrunk.EraseArray(false)
	if err != nil {
		t.Fatalf("Erase dynamic object array: %v", err)
	}
	if erased.IsArrayAllocated() {
		t.Fatal("Erase of a dynamic array must deallocate its dimensions")
	}
	if err := runtime.CloseOwnedObjectReferences(shrunk); err != nil {
		t.Fatalf("release pre-Erase array: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("releases after Erase = %d, want 4", state.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(erased); err != nil {
		t.Fatalf("close erased array value: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("outstanding object references after Erase cleanup = %d, want 0 (cumulative successful Release calls=%d)", state.clones, state.releases)
	}
}
