package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Set's index and object value are both ByRef-capable parameters.
// Forwarding either one through another procedure must retain the original
// caller storage rather than binding a temporary accessor-local copy.
func TestIndexedPropertySetForwardsByRefArgumentsToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	classModule := &ast.Module{
		Name: "IndexedSetByRefForwarding",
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
				Kind: ast.SubProcedure,
				Name: "ClearObject",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: variantType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("Advance index\nClearObject newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetByRefForwarding"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Item(indexValue) = sourceObject")); err != nil {
		t.Fatalf("execute indexed Property Set: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := index.Int64(); valueErr != nil || value != 8 {
		t.Fatalf("caller indexValue = %v, %v; want 8", index, valueErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("caller sourceObject kind = %s; want Nothing after forwarded ByRef object replacement", source.Kind())
	}
}
