package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestArgumentBindingErrorsDoNotEvaluateEarlierArguments(t *testing.T) {
	cases := []struct {
		name      string
		arguments []*ast.Argument
	}{
		{
			name: "duplicate named parameter",
			arguments: []*ast.Argument{
				{Value: parseExpressionForContext("Bump()")},
				{Name: "right", Value: parseExpressionForContext("2")},
				{Name: "right", Value: parseExpressionForContext("3")},
			},
		},
		{
			name: "unknown named parameter",
			arguments: []*ast.Argument{
				{Value: parseExpressionForContext("Bump()")},
				{Name: "unknown", Value: parseExpressionForContext("2")},
			},
		},
		{
			name: "positional argument after named parameter",
			arguments: []*ast.Argument{
				{Name: "right", Value: parseExpressionForContext("2")},
				{Value: parseExpressionForContext("Bump()")},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			module := &ast.Module{Declarations: []ast.Declaration{
				procedure("Bump", ast.FunctionProcedure, nil,
					&ast.TypeReference{Name: "Long"},
					"counter = counter + 1\nBump = counter"),
				procedure("Pair", ast.FunctionProcedure, []*ast.Parameter{
					{Name: "left", Passing: ast.ByVal},
					{Name: "right", Passing: ast.ByVal},
				}, nil, ""),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}

			_, err := ctx.Evaluate(&ast.CallExpression{
				Callee:    &ast.IdentifierExpression{Name: "Pair"},
				Arguments: tc.arguments,
			})
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("binding error = %v, want ErrUnsupportedArgument", err)
			}
			counter, getErr := ctx.Variables.Get("counter")
			if getErr != nil {
				t.Fatal(getErr)
			}
			if got, _ := counter.Int64(); got != 0 {
				t.Fatalf("argument side effect ran before binding failed: counter = %d, want 0", got)
			}
		})
	}
}

func TestArgumentPreflightPreservesValidNamedOptionalCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("Describe", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "prefix", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "suffix", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5"), Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "Describe = suffix"),
	}}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(&ast.CallExpression{
		Callee: &ast.IdentifierExpression{Name: "Describe"},
		Arguments: []*ast.Argument{
			{Name: "prefix", Value: parseExpressionForContext("1")},
			{Name: "suffix", Value: parseExpressionForContext("9")},
		},
	})
	if err != nil {
		t.Fatalf("valid named Optional call rejected: %v", err)
	}
	if got, _ := value.Int64(); got != 9 {
		t.Fatalf("named Optional result = %d, want 9", got)
	}
}


func TestInvalidNamedMappingDoesNotCommitByRefCallerStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutatePair", ast.SubProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "amount", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "target = target + amount"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []*ast.Argument
	}{
		{
			name: "duplicate name after ByRef argument",
			args: []*ast.Argument{
				{Name: "target", Value: parseExpressionForContext("counter")},
				{Name: "target", Value: parseExpressionForContext("1")},
			},
		},
		{
			name: "unknown name after ByRef argument",
			args: []*ast.Argument{
				{Name: "target", Value: parseExpressionForContext("counter")},
				{Name: "unknown", Value: parseExpressionForContext("1")},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ctx.Execute([]ast.Statement{&ast.ExpressionStatement{Expression: &ast.CallExpression{
				Callee: &ast.IdentifierExpression{Name: "MutatePair"},
				Arguments: tc.args,
			}}})
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("call error = %v, want ErrUnsupportedArgument", err)
			}
			value, getErr := ctx.Resolve("counter")
			if getErr != nil {
				t.Fatal(getErr)
			}
			if got, convErr := value.Int64(); convErr != nil || got != 10 {
				t.Fatalf("caller ByRef storage = %v (%v), want unchanged 10", value, convErr)
			}
		})
	}
}
