package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// An omitted Optional index must receive its default while the final ByRef
// value parameter must still alias caller storage and write changes back.
func TestPropertyLetOptionalIndexAndByRefValueParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional + ByRef property: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = sourceValue")); err != nil {
		t.Fatalf("assign with omitted Optional index and ByRef value: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, intErr := source.Int64(); intErr != nil || got != 11 {
		t.Fatalf("sourceValue = %v, %v; want 11 after ByRef write-back", source, intErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read property with omitted Optional index: %v", err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 17 {
		t.Fatalf("item.Value = %v, %v; want 17 (stored 12 + default index 5)", stored, intErr)
	}
}
