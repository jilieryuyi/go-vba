package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Property Set whose value parameter is interface-typed must reject an
// unrelated object before the setter can replace its backing reference.
func TestInterfacePropertySetRejectsIncompatibleObjectWithoutMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	interfaceType := &ast.TypeReference{Name: "IPropertyChild", IsObject: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childContract := &ast.Module{Name: "IPropertyChild", Kind: ast.ClassModule}
	holderContract := &ast.Module{
		Name: "IPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Child", ReturnType: interfaceType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: interfaceType, Passing: ast.ByVal}},
			},
		},
	}
	validChild := &ast.Module{
		Name: "ValidPropertyChild", Kind: ast.ClassModule,
		Implements: []string{"IPropertyChild"},
	}
	unrelatedChild := &ast.Module{Name: "UnrelatedPropertyChild", Kind: ast.ClassModule}
	holder := &ast.Module{
		Name: "InterfacePropertyHolder",
		Kind: ast.ClassModule,
		Implements: []string{"IPropertyHolder"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure,
				Name: "_IPropertyHolder_Child", ReturnType: interfaceType,
				Body: parseStatementsForContext("Set _IPropertyHolder_Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure,
				Name: "_IPropertyHolder_Child",
				Parameters: []*ast.Parameter{{Name: "newChild", Type: interfaceType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = newChild"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{
		holder, validChild, unrelatedChild, childContract, holderContract,
	}); err != nil {
		t.Fatalf("register interface property fixtures: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(`
Dim target As IPropertyHolder
Set target = New InterfacePropertyHolder
Set target.Child = New ValidPropertyChild
`)); err != nil {
		t.Fatalf("initialize interface property: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("Set target.Child = New UnrelatedPropertyChild"))
	if err == nil {
		t.Fatal("Property Set accepted an object that does not implement its interface value type")
	}

	value, err := ctx.Evaluate(parseExpressionForContext("target.Child"))
	if err != nil {
		t.Fatalf("read interface property after rejected assignment: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("property kind after rejected assignment = %v, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read retained property object: %v", err)
	}
	if got := objectTypeName(t, object); got != "ValidPropertyChild" {
		t.Fatalf("failed Property Set replaced backing object with %q, want ValidPropertyChild", got)
	}
}
