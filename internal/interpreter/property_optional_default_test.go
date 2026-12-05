package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertyOptionalIndexDefaultIsAppliedToLetAndGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	defaultIndex := parseExpressionForContext("5")
	module := &ast.Module{
		Name: "OptionalDefaultIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: defaultIndex, Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Get/Let with Optional default index: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 40")); err != nil {
		t.Fatalf("assign while omitting Optional index: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read while omitting Optional index: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 50 {
		t.Fatalf("item.Value = %v, %v; want 50 (setter and getter defaults both applied)", got, err)
	}
}


func TestClassPropertyOptionalDefaultRestoresInstanceAfterNestedMethodCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalPropertyNestedScope",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "seed", Type: longType},
				{Name: "stored", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "SetSeed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("seed = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "ReadSeed",
				ReturnType: longType, Body: parseStatementsForContext("ReadSeed = seed"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("ReadSeed() + seed"),
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{
					{
						Name: "index", Type: longType, Passing: ast.ByVal,
						Optional: true, Default: parseExpressionForContext("ReadSeed() + seed"),
					},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class with Optional property accessors: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalPropertyNestedScope"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.SetSeed 40")); err != nil {
		t.Fatalf("initialize instance field: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 5")); err != nil {
		t.Fatalf("Property Let with omitted Optional index: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("item.Value()"))
	if err != nil {
		t.Fatalf("Property Get with omitted Optional index: %v", err)
	}
	if got, convErr := runtime.Convert(result, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := got.Int64(); number != 165 {
		t.Fatalf("property result = %v, want 165 (setter stores 85; getter adds 80)", result)
	}

	callerSeed, err := ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after property defaults = %v, %v; want 7", callerSeed, convErr)
	}
}
