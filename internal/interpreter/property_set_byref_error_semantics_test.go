package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertySetByRefChangesRemainVisibleWhenSetterReturnsError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "FailingByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				// VBA ByRef parameters alias caller storage. A later runtime
				// error does not roll back assignments already performed.
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing\nMissingSetterContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New FailingByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected the setter's unresolved continuation call to fail")
	}

	index, evalErr := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 5 {
		t.Fatalf("indexValue = %v, %v; want 5 because completed ByRef writes remain visible after a later setter error", index, numberErr)
	}

	source, evalErr := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("sourceObject kind = %s; want Nothing because the completed ByRef object replacement is not rolled back", source.Kind())
	}
}
