package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertyLetByValValueParameterDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByValPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByVal Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertyLetHolder"))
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
		t.Fatalf("assign Property Let with ByVal value argument: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	sourceNumber, err := source.Int64()
	if err != nil || sourceNumber != 10 {
		t.Fatalf("sourceValue = %v, %v; want 10 because ByVal must not write back", source, err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	storedNumber, err := stored.Int64()
	if err != nil || storedNumber != 11 {
		t.Fatalf("item.Value = %v, %v; want 11", stored, err)
	}
}


// Property Let must also evaluate a ByVal value expression once. This is the
// scalar counterpart to the Property Set object-value regression.
func TestPropertyLetByValValueExpressionEvaluatedOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetByValSingleEvaluation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "calls", Type: longType},
				{Name: "sourceValue", Type: longType},
				{Name: "stored", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "NextValue",
				ReturnType: longType,
				Body: parseStatementsForContext("calls = calls + 1\nNextValue = sourceValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetByValSingleEvaluation"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.sourceValue = 10")); err != nil {
		t.Fatalf("initialize source value: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = item.NextValue()")); err != nil {
		t.Fatalf("assign Property Let from function result: %v", err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.calls"))
	if err != nil {
		t.Fatalf("read function call count: %v", err)
	}
	if got, intErr := calls.Int64(); intErr != nil || got != 1 {
		t.Fatalf("item.calls = %v, %v; want 1 because the ByVal value expression must be evaluated once", calls, intErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read stored Property Let value: %v", err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 11 {
		t.Fatalf("item.Value = %v, %v; want 11 after mutating the ByVal parameter", stored, intErr)
	}
}


func TestClassPropertyLetByValNumericParameterUsesLetCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByValNumericPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = 2.5\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register numeric ByVal Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValNumericPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("assign numeric ByVal Property Let: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := stored.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("item.Value = %v, %v; want 2 after Long Let-coercion in ByVal parameter cell", stored, valueErr)
	}
}
