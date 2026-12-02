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

func TestNamedByRefWriteBackWithOptionalMissingEmptyAndNull(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("Update", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "ignored", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Boolean"}, "target = target + 1\nUpdate = IsMissing(ignored)"),
	}}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		value   ast.Expression
		missing bool
	}{
		{name: "omitted", value: &ast.MissingExpression{}, missing: true},
		{name: "Empty", value: parseExpressionForContext("Empty")},
		{name: "Null", value: parseExpressionForContext("Null")},
	}
	for index, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ctx.Evaluate(&ast.CallExpression{
				Callee: &ast.IdentifierExpression{Name: "Update"},
				Arguments: func() []*ast.Argument {
					arguments := []*ast.Argument{{Name: "target", Value: &ast.IdentifierExpression{Name: "counter"}}}
					if !tc.missing {
						arguments = append(arguments, &ast.Argument{Name: "ignored", Value: tc.value})
					}
					return arguments
				}(),
			})
			if err != nil {
				t.Fatalf("invoke Update: %v", err)
			}
			gotMissing, err := result.Bool()
			if err != nil || gotMissing != tc.missing {
				t.Fatalf("IsMissing result = %v, %v; want %v", gotMissing, err, tc.missing)
			}
			counter, err := ctx.Variables.Get("counter")
			if err != nil {
				t.Fatal(err)
			}
			want := int64(11 + index)
			if got, _ := counter.Int64(); got != want {
				t.Fatalf("ByRef named target = %d, want %d", got, want)
			}
		})
	}
}
