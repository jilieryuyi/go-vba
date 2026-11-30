package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassMethodByRefAndOptionalDefaultArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ArgumentService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "DefaultValue",
				ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "amount", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("3")},
				},
				Body: parseStatementsForContext("DefaultValue = amount"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New ArgumentService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(9)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment counter")); err != nil {
		t.Fatal(err)
	}
	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.CDbl(counter)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Float64(); number != 10 {
		t.Fatalf("ByRef counter = %v, want 10", counter)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := result.Int64(); number != 3 {
		t.Fatalf("Optional default result = %v, want 3", result)
	}
	named, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue(amount:=8)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := named.Int64(); number != 8 {
		t.Fatalf("named class member argument result = %v, want 8", named)
	}
}

func TestClassMethodArgumentFailuresMapToVBAErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ArgumentErrors",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "Accept",
				Parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New ArgumentErrors"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("target", object); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		expression string
		number     int
	}{
		{"target.Accept()", runtime.ErrNumberArgumentNotOptional},
		{"target.Accept(1, 2)", runtime.ErrNumberWrongNumberOfArguments},
		{"target.Accept(other:=1)", runtime.ErrNumberNamedArgumentNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			_, callErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if callErr == nil {
				t.Fatal("expected argument binding error")
			}
			if got := runtime.MapError(callErr).Number; got != tc.number {
				t.Fatalf("VBA error number = %d, want %d; error: %v", got, tc.number, callErr)
			}
		})
	}
}
