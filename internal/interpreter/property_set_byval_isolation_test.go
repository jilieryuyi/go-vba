package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertySetByValArgumentsDoNotWriteBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "ByValPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertySetHolder"))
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

	if err := ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject")); err != nil {
		t.Fatalf("assign Property Set with ByVal arguments: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because ByVal index mutation must remain local", index, numberErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because ByVal Variant reassignment must not replace caller storage", source.Kind())
	}
}


// A ByVal Property Set value expression is evaluated by the assignment
// evaluator exactly once. The function call below mutates class state, so a
// second evaluation would be observable even though the setter receives a
// cloned value.
func TestPropertySetByValValueExpressionEvaluatedOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertySetByValSingleEvaluation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "calls", Type: longType},
				{Name: "source", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "CreateObject",
				ReturnType: objectType,
				Body: parseStatementsForContext("calls = calls + 1\nSet CreateObject = source"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertySetByValSingleEvaluation"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.source = sourceObject")); err != nil {
		t.Fatalf("initialize source object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.Child = item.CreateObject()")); err != nil {
		t.Fatalf("assign Property Set from function result: %v", err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.calls"))
	if err != nil {
		t.Fatalf("read function call count: %v", err)
	}
	if got, intErr := calls.Int64(); intErr != nil || got != 1 {
		t.Fatalf("item.calls = %v, %v; want 1 because the ByVal value expression must be evaluated once", calls, intErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because setter-local ByVal assignment must not write back", source.Kind())
	}
}
