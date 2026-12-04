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
