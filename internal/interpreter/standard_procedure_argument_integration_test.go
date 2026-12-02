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
			convertedCounter, err := runtime.Convert(counter, runtime.LongKind)
			if err != nil {
				t.Fatalf("convert ByRef caller storage: %v", err)
			}
			got, err = convertedCounter.Int64()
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
			convertedCounter, err := runtime.Convert(counter, runtime.LongKind)
			if err != nil {
				t.Fatalf("convert ByRef caller storage: %v", err)
			}
			got, err := convertedCounter.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("ByRef caller storage = %v (%v), want %d", counter, err, tc.want)
			}
		})
	}
}


func TestStandardProcedureParamArrayAcceptsZeroOneAndManyValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("HasValues", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Boolean"}, "HasValues = IsArray(values)"),
		procedure("FirstValue", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "FirstValue = values(0)"),
		procedure("SumValues", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "SumValues = values(0) + values(1) + values(2)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	empty, err := ctx.Evaluate(parseExpressionForContext("HasValues()"))
	if err != nil {
		t.Fatalf("zero-element ParamArray: %v", err)
	}
	if isArray, _ := empty.Bool(); !isArray {
		t.Fatal("zero-element ParamArray must still be an array")
	}
	one, err := ctx.Evaluate(parseExpressionForContext("FirstValue(7)"))
	if err != nil {
		t.Fatalf("one-element ParamArray: %v", err)
	}
	oneConverted, err := runtime.Convert(one, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := oneConverted.Int64(); got != 7 {
		t.Fatalf("one-element ParamArray result = %v, want 7", one)
	}
	many, err := ctx.Evaluate(parseExpressionForContext("SumValues(7, 8, 9)"))
	if err != nil {
		t.Fatalf("multi-element ParamArray: %v", err)
	}
	converted, err := runtime.Convert(many, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 24 {
		t.Fatalf("multi-element ParamArray result = %v, want 24", many)
	}
}

func TestStandardProcedureByRefStorageSurvivesMultiLevelForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "target = target + 1"),
		procedure("Forward", ast.SubProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "Increment target"),
		procedure("ForwardAgain", ast.SubProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "Forward target"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAgain counter")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 31 {
		t.Fatalf("multi-level ByRef write-back = %v, want 31", value)
	}
}
