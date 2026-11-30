package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassModuleIndexedPropertyLetAndGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedBox",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New IndexedBox"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("box.Item(2) = 73")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("box.Item(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 73 {
		t.Fatalf("box.Item(2) = %d, want 73", number)
	}
}
