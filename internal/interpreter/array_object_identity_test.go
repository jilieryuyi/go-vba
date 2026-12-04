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
