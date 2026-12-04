package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertyLetByRefBindingFailureDoesNotPartiallyWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AtomicPropertyBindingHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicPropertyBindingHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Item(indexValue) = sourceValue")); err == nil {
		t.Fatal("expected ByRef value argument type mismatch")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	number, err := index.Int64()
	if err != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because argument binding must fail before setter execution", index, err)
	}
}
