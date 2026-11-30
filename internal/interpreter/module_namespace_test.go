package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestQualifiedModuleProceduresAndAmbiguousUnqualifiedCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{
		Name: "FirstModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 11"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "PrivateValue", Access: ast.PrivateAccess,
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("PrivateValue = 7"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadPrivate",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("ReadPrivate = PrivateValue()"),
			},
		},
	}
	second := &ast.Module{
		Name: "SecondModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 22"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "CallPrivate",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("CallPrivate = FirstModule.PrivateValue()"),
			},
		},
	}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatal(err)
	}
	firstValue, err := ctx.Evaluate(parseExpressionForContext("FirstModule.Value()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := firstValue.Int64(); number != 11 {
		t.Fatalf("FirstModule.Value = %v, want 11", firstValue)
	}
	secondValue, err := ctx.Evaluate(parseExpressionForContext("SecondModule.Value()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := secondValue.Int64(); number != 22 {
		t.Fatalf("SecondModule.Value = %v, want 22", secondValue)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Value()")); !errors.Is(err, ErrAmbiguousProcedure) {
		t.Fatalf("unqualified duplicate procedure error = %v, want ErrAmbiguousProcedure", err)
	}
	privateValue, err := ctx.Evaluate(parseExpressionForContext("FirstModule.ReadPrivate()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := privateValue.Int64(); number != 7 {
		t.Fatalf("same-module Private call = %v, want 7", privateValue)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("SecondModule.CallPrivate()")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("cross-module Private call error = %v, want ErrMemberNotAccessible", err)
	}
}

func TestClassMemberRemainsCallableWhenModuleProcedureNameIsAmbiguous(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, item := range []*ast.Module{
		{
			Name: "ValueModuleA",
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "Value", ReturnType: &ast.TypeReference{Name: "Long"}, Body:       parseStatementsForContext("Value = 1")},
			},
		},
		{
			Name: "ValueModuleB",
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "Value", ReturnType: &ast.TypeReference{Name: "Long"}, Body:       parseStatementsForContext("Value = 2")},
			},
		},
	} {
		if err := ctx.RegisterModule(item); err != nil {
			t.Fatal(err)
		}
	}
	classModule := &ast.Module{
		Name: "ValueClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 9"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ValueClass"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("item.Value()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := result.Int64(); number != 9 {
		t.Fatalf("class member Value = %v, want 9", result)
	}
}
