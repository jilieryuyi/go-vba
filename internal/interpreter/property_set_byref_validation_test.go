package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertySetByRefObjectTypeMismatchDoesNotExecuteSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExpectedPropertyChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register expected child class: %v", err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "ExpectedPropertyChild"}
	holderModule := &ast.Module{
		Name: "TypedByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	holder, err := ctx.Evaluate(parseExpressionForContext("New TypedByRefPropertySetHolder"))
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
		t.Fatal("expected incompatible ByRef object declaration type to be rejected")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because setter must not execute after value type validation fails", index, numberErr)
	}
}

func TestPropertySetByRefConstantValueDoesNotExecuteSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	holderModule := &ast.Module{
		Name: "ConstantByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	holder, err := ctx.Evaluate(parseExpressionForContext("New ConstantByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareConstant("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected a constant expression to be rejected for a ByRef property value")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because setter must not execute after constant ByRef validation fails", index, numberErr)
	}
}
