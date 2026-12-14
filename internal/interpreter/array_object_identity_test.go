package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
