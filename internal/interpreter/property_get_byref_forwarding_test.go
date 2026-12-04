package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Get index arguments are ordinary VBA procedure parameters: a ByRef
// index must alias the caller's l-value, including when forwarded to another
// procedure from inside the accessor.
func TestIndexedPropertyGetForwardsByRefArgumentToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Advance",
				Parameters: []*ast.Parameter{{
					Name: "position", Type: longType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("position = position + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("Advance index\nItem = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefForwarding"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("item.Item(indexValue)"))
	if err != nil {
		t.Fatalf("evaluate indexed Property Get: %v", err)
	}
	if value, valueErr := got.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("Property Get result = %v, %v; want 41", got, valueErr)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := index.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("caller indexValue = %v, %v; want 41 after forwarded ByRef mutation", index, valueErr)
	}
}
