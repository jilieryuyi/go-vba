package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestTypedObjectUDTArrayFieldWholeAssignmentProjectsInterfaceElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IWholeArrayFieldContract", Kind: ast.ClassModule}
	implementing := &ast.Module{
		Name: "WholeArrayFieldImplementation", Kind: ast.ClassModule,
		Implements: []string{"IWholeArrayFieldContract"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementing}); err != nil {
		t.Fatalf("register interface fixtures: %v", err)
	}

	module := &ast.Module{
		Name: "TypedObjectUDTArrayFieldInterfaceAssignment",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "WholeArrayInterfaceContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items", Type: &ast.TypeReference{Name: contract.Name}, IsArray: true,
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "WholeArrayInterfaceContainer"}},
				{Name: "implementations", Type: &ast.TypeReference{Name: implementing.Name}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim implementations(1 To 2)\n"+
			"Set implementations(1) = New WholeArrayFieldImplementation\n"+
			"Set implementations(2) = New WholeArrayFieldImplementation\n"+
			"ReDim source.Items(1 To 2)\n"+
			"source.Items = implementations",
	)); err != nil {
		t.Fatalf("assign compatible interface array to UDT field: %v", err)
	}

	for _, index := range []string{"1", "2"} {
		value, err := ctx.Evaluate(parseExpressionForContext("source.Items(" + index + ")"))
		if err != nil {
			t.Fatalf("read projected interface element %s: %v", index, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read projected interface object %s: %v", index, err)
		}
		view, ok := object.(*classInterfaceView)
		if !ok {
			t.Fatalf("element %s has runtime view %T, want *classInterfaceView", index, object)
		}
		if view.interfaceName != contract.Name {
			t.Fatalf("element %s interface view = %q, want %q", index, view.interfaceName, contract.Name)
		}
		if view.VBAObjectIdentity() == nil {
			t.Fatalf("element %s lost concrete object identity", index)
		}
	}
}
