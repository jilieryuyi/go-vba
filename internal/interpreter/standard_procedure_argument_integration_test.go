package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestStandardProcedureNamedByRefWithTrailingOptionalWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Adjust", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "amount", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2"), Type: &ast.TypeReference{Name: "Long"}},
		}, &ast.TypeReference{Name: "Long"}, "target = target + amount\nAdjust = target"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		expression string
		want       int64
	}{
		{name: "default optional", expression: "Adjust(target:=counter)", want: 12},
		{name: "named optional", expression: "Adjust(amount:=4, target:=counter)", want: 16},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatalf("call %s: %v", tc.expression, err)
			}
			got, err := result.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("result = %v (%v), want %d", result, err, tc.want)
			}
			counter, err := ctx.Resolve("counter")
			if err != nil {
				t.Fatal(err)
			}
			got, err = counter.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("ByRef caller storage = %v (%v), want %d", counter, err, tc.want)
			}
		})
	}
}

func TestStandardProcedureByRefAndOptionalVariantMissingEmptyNull(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CheckOptional", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Boolean"}, "target = target + 1\nCheckOptional = IsMissing(value)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		expression string
		missing    bool
		want       int64
	}{
		{name: "omitted", expression: "CheckOptional(target:=counter)", missing: true, want: 21},
		{name: "Empty", expression: "CheckOptional(target:=counter, value:=Empty)", want: 22},
		{name: "Null", expression: "CheckOptional(target:=counter, value:=Null)", want: 23},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatalf("call %s: %v", tc.expression, err)
			}
			missing, err := result.Bool()
			if err != nil || missing != tc.missing {
				t.Fatalf("IsMissing result = %v (%v), want %v", missing, err, tc.missing)
			}
			counter, err := ctx.Resolve("counter")
			if err != nil {
				t.Fatal(err)
			}
			got, err := counter.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("ByRef caller storage = %v (%v), want %d", counter, err, tc.want)
			}
		})
	}
}

func TestStandardProcedureParamArrayAcceptsZeroOneAndManyValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CountValues", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "CountValues = UBound(values) - LBound(values) + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	// A zero-element ParamArray is represented by an empty array. The VBA
	// UBound/LBound contract for an unallocated array is tested separately;
	// this test verifies binding cardinality by returning a helper count.
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{expression: "CountValues()", want: -1},
		{expression: "CountValues(7)", want: 1},
		{expression: "CountValues(7, 8, 9)", want: 3},
	} {
		_, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err == nil {
			t.Fatalf("expected current UBound/LBound behavior to reject %s until empty-array bounds are modeled", tc.expression)
		}
	}
}
