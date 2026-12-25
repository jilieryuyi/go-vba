package interpreter

import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"strings"
	"testing"
)

// Source: internal/interpreter/standard_procedure_argument_integration_test.go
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
		{name: "explicit Missing", expression: "CheckOptional(counter,)", missing: true, want: 22},
		{name: "Empty", expression: "CheckOptional(target:=counter, value:=Empty)", want: 23},
		{name: "Null", expression: "CheckOptional(target:=counter, value:=Null)", want: 24},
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

func TestStandardProcedureParamArrayBoundsForEmptyAndPopulatedCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("LowerBound", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "LowerBound = LBound(values)"),
		procedure("UpperBound", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "UpperBound = UBound(values)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{expression: "LowerBound()", want: 0},
		{expression: "UpperBound()", want: -1},
		{expression: "LowerBound(10)", want: 0},
		{expression: "UpperBound(10)", want: 0},
		{expression: "LowerBound(10, 20, 30)", want: 0},
		{expression: "UpperBound(10, 20, 30)", want: 2},
	} {
		t.Run(tc.expression, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatal(err)
			}
			converted, err := runtime.Convert(value, runtime.LongKind)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := converted.Int64(); got != tc.want {
				t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
			}
		})
	}
}

func TestArrayBoundBuiltinsValidateAllocationAndDimension(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	matrix, err := runtime.ArrayWithBounds([]runtime.ArrayBound{
		{Lower: -2, Upper: 1},
		{Lower: 3, Upper: 5},
	}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("matrix", matrix); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("unallocated", runtime.UnallocatedArray()); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{expression: "LBound(matrix)", want: -2},
		{expression: "UBound(matrix)", want: 1},
		{expression: "LBound(matrix, 2)", want: 3},
		{expression: "UBound(matrix, 2)", want: 5},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		converted, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := converted.Int64(); got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
		}
	}
	for _, expression := range []string{
		"LBound(unallocated)",
		"UBound(matrix, 0)",
		"LBound(matrix, 3)",
		"UBound(42)",
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected error", expression)
		}
	}
}

func TestParamArrayUsesZeroBasedBoundsUnderOptionBaseOne(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("ParamLower", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "ParamLower = LBound(values)"),
		procedure("ParamUpper", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "ParamUpper = UBound(values)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"ParamLower()", 0},
		{"ParamUpper()", -1},
		{"ParamLower(4, 5)", 0},
		{"ParamUpper(4, 5)", 1},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		converted, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := converted.Int64(); got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
		}
	}
}

func TestParamArrayElementsCanBeForwardedThroughAnotherProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CountItems", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "CountItems = UBound(values) - LBound(values) + 1"),
		procedure("ForwardItems", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "ForwardItems = CountItems(values(0), values(1), values(2))"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("ForwardItems(7, 8, 9)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 3 {
		t.Fatalf("forwarded ParamArray count = %d, want 3", got)
	}
}


func TestStandardProcedureOptionalByRefDefaultIsLocalButSuppliedArgumentAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("IncrementOptional", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("5"), Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "value = value + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Optional ByRef procedure: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("IncrementOptional")); err != nil {
		t.Fatalf("invoke with omitted Optional ByRef argument: %v", err)
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := counter.Int64(); valueErr != nil || got != 20 {
		t.Fatalf("counter after omitted Optional ByRef call = %v, %v; want unchanged 20", counter, valueErr)
	}

	if err := ctx.Execute(parseStatementsForContext("IncrementOptional value:=counter")); err != nil {
		t.Fatalf("invoke with supplied Optional ByRef argument: %v", err)
	}
	counter, err = ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := counter.Int64(); valueErr != nil || got != 21 {
		t.Fatalf("counter after supplied Optional ByRef call = %v, %v; want 21", counter, valueErr)
	}
}


func TestStandardProcedureOptionalDefaultUsesDeclaringModuleScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("DefaultValue", runtime.Long(99)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "Defaults", Declarations: []ast.Declaration{
		&ast.ConstantDeclaration{Name: "DefaultValue", Value: parseExpressionForContext("7")},
		procedure("ReadDefault", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("DefaultValue"), Type: &ast.TypeReference{Name: "Long"}},
		}, &ast.TypeReference{Name: "Long"}, "ReadDefault = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Defaults.ReadDefault()"))
	if err != nil {
		t.Fatalf("call procedure with omitted Optional argument: %v", err)
	}
	converted, err := runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 7 {
		t.Fatalf("Optional default resolved in caller scope = %d, want declaring module constant 7", got)
	}
}

func TestStandardModuleHostByRefAliasesShareOneCallerLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardHostAlias",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "first = first + 1: second = second + 1")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	reference := &identityTestArgumentReference{identity: "standard-module-shared-cell", value: runtime.Long(10)}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("StandardHostAlias", "Mutate", []HostCallArgument{
		{Name: "second", Value: runtime.Empty(), Reference: reference},
		{Name: "first", Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke standard module Host procedure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("shared Host value = %d, want 12", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	for i := range updated {
		if got, _ := updated[i].Value.Int64(); got != 12 {
			t.Fatalf("updated argument %d = %d, want 12", i+1, got)
		}
	}
}

func TestStandardModuleHostByRefAliasPreflightRejectsDifferentDeclarationsBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardHostAliasMismatch",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "integerValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "floatingValue", Type: &ast.TypeReference{Name: "Double"}, Passing: ast.ByRef},
		}, nil, "integerValue = integerValue + 1: floatingValue = floatingValue + 1")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	reference := &identityTestArgumentReference{identity: "standard-module-incompatible-cell", value: runtime.Long(10)}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("StandardHostAliasMismatch", "Mutate", []HostCallArgument{
		{Name: "integerValue", Value: runtime.Empty(), Reference: reference},
		{Name: "floatingValue", Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible scalar/array views") {
		t.Fatalf("incompatible alias error = %v, want declaration mismatch", err)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("Host reads/writes before alias rejection = %d/%d, want 0/0", reference.reads, reference.writes)
	}
}

func TestStandardModuleHostByRefWriteFailureRollsBackOriginalValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardHostRollback",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "first = first + 1: second = second + 1")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	reference := &identityTestArgumentReference{
		identity: "standard-module-rollback-cell",
		value: runtime.Long(10),
		failWrites: map[int]bool{1: true},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("StandardHostRollback", "Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "injected host write failure") {
		t.Fatalf("Host write error = %v, want injected failure", err)
	}
	if got, _ := reference.value.Int64(); got != 10 {
		t.Fatalf("Host value after rollback = %d, want original 10", got)
	}
	if reference.reads != 1 || reference.writes != 2 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/2", reference.reads, reference.writes)
	}
}

func TestStandardModuleHostParamArrayCollectsTrailingPositionalArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardHostParamArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "SumTail",
				Parameters: []*ast.Parameter{
					{Name: "base", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
					{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true},
				},
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("SumTail = base + values(0) + values(1)"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	result, updated, err := ctx.InvokePublicProcedureWithHostArguments("StandardHostParamArray", "SumTail", []HostCallArgument{
		{Value: runtime.Long(10)},
		{Value: runtime.Long(2)},
		{Value: runtime.Long(4)},
	})
	if err != nil {
		t.Fatalf("invoke Host ParamArray procedure: %v", err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 16 {
		t.Fatalf("ParamArray result = %v, %v; want 16", result, valueErr)
	}
	if len(updated) != 3 {
		t.Fatalf("updated argument count = %d, want 3", len(updated))
	}
}

func TestStandardModuleHostByRefArrayRejectsBeforeReadingHostReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardHostArrayPreflight",
		Declarations: []ast.Declaration{
			procedure("TouchArray", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	reference := &identityTestArgumentReference{
		identity: "host-array-preflight",
		value: runtime.Array([]runtime.Variant{runtime.Long(1)}),
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("StandardHostArrayPreflight", "TouchArray", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "Host ByRef array") {
		t.Fatalf("Host ByRef array error = %v, want unsupported-array rejection", err)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want 0/0 for preflight rejection", reference.reads, reference.writes)
	}
}


type hostArrayLifecycleTestReference struct {
	identity string
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	reads int
	writes int
	failWrites map[int]bool
	failAfterWrites map[int]bool
	metadataAfterWrite map[int]runtime.ArrayArgumentMetadata
}

func (r *hostArrayLifecycleTestReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *hostArrayLifecycleTestReference) Write(value runtime.Variant) error {
	r.writes++
	if r.failWrites[r.writes] {
		return fmt.Errorf("injected Host array write failure")
	}
	r.value = value.Clone()
	if value.Kind() == runtime.ArrayKind {
		r.metadata.Bounds, _ = value.ArrayBounds()
	}
	if metadata, ok := r.metadataAfterWrite[r.writes]; ok {
		r.metadata = metadata.Clone()
	}
	if r.failAfterWrites[r.writes] {
		return fmt.Errorf("injected Host array write failure after mutation")
	}
	return nil
}

func (r *hostArrayLifecycleTestReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *hostArrayLifecycleTestReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

func TestStandardModuleHostByRefUnallocatedDynamicArrayCanReDim(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUnallocatedDynamicArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Allocate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim values(0 To 1): values(0) = 41: values(1) = 42"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "unallocated-dynamic-host-array",
		value: runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Fixed: false,
		},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostUnallocatedDynamicArray", "Allocate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke procedure with unallocated dynamic Host array: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	bounds, err := storage.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("Host array bounds after ReDim = %#v, want 0 To 1", bounds)
	}
	if len(storage.metadata.Bounds) != 1 || storage.metadata.Bounds[0] != bounds[0] {
		t.Fatalf("Host metadata bounds after writeback = %#v, want %#v", storage.metadata.Bounds, bounds)
	}
	for index, want := range []int64{41, 42} {
		value, valueErr := storage.value.ArrayAt([]int64{int64(index)})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		got, numberErr := value.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("Host array value at %d = %v, %v; want %d", index, value, numberErr, want)
		}
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host argument = %#v, want returned array value", updated)
	}
}


func TestStandardModuleHostByRefArrayMutationWritesBackOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayWriteback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = values(0) + 5: values(1) = values(1) + 7"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-writeback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayWriteback", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host array procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host array reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for index, want := range map[int64]int64{0: 15, 1: 27} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host argument = %#v, want one array value", updated)
	}
}

func TestStandardModuleHostByRefArrayAliasesShareStageAndWriteBackOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = first(0) + 1: second(1) = second(1) + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-shared",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayAliases", "MutateAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host array procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("aliased Host array reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for index, want := range map[int64]int64{0: 1, 1: 2} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("aliased Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	for i := range updated {
		if updated[i].Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated alias %d is %s, want Array", i, updated[i].Value.Kind())
		}
	}
}

func TestStandardModuleHostByRefArrayWriteFailureRestoresOriginal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-1}, runtime.Long(42)); err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 0}},
		},
		failWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayRollback", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "injected Host array write failure") {
		t.Fatalf("Host array write error = %v, want injected failure", err)
	}
	if reference.reads != 1 || reference.writes != 2 {
		t.Fatalf("Host array reads/writes = %d/%d, want 1/2 including rollback", reference.reads, reference.writes)
	}
	got, getErr := reference.value.ArrayAt([]int64{-1})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("Host array after rollback = %v, %v; want original 42", got, numberErr)
	}
}


func TestStandardModuleHostByRefArrayPreservesMultidimensionalNonZeroBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
	}
	module := &ast.Module{
		Name: "HostArrayMultidimensionalBounds",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}}},
			}, nil, "values(-1, 2) = 17: values(0, 3) = 29"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatalf("allocate Host array: %v", err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-multidimensional-nonzero",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayMultidimensionalBounds", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host array procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host array reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for _, tc := range []struct {
		indices []int64
		want int64
	}{
		{indices: []int64{-1, 2}, want: 17},
		{indices: []int64{0, 3}, want: 29},
	} {
		got, getErr := reference.value.ArrayAt(tc.indices)
		if getErr != nil {
			t.Fatalf("read Host array at %v: %v", tc.indices, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != tc.want {
			t.Fatalf("Host array at %v = %v, %v; want %d", tc.indices, got, numberErr, tc.want)
		}
	}
	if !equalHostArrayBounds(reference.metadata.Bounds, bounds) {
		t.Fatalf("Host array metadata bounds changed: got %#v, want %#v", reference.metadata.Bounds, bounds)
	}
}


func TestStandardModuleHostByRefArrayAliasesEraseThenReDimAcrossParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	module := &ast.Module{
		Name: "HostArrayAliasLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResetAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = 10: Erase first: ReDim second(5 To 6): second(5) = 55: second(6) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-array-alias-lifecycle",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	first := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: storage.identity,
		metadata: storage.metadata.Clone(),
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: storage.identity,
		metadata: storage.metadata.Clone(),
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayAliasLifecycle", "ResetAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host array lifecycle: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("shared Host storage reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 5, Upper: 6}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !equalHostArrayBounds(gotBounds, wantBounds) || !equalHostArrayBounds(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("shared Host bounds/metadata = %#v/%#v, want %#v", gotBounds, storage.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{5: 55, 6: 66} {
		value, valueErr := storage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		got, numberErr := value.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("shared Host array(%d) = %v, %v; want %d", index, value, numberErr, want)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated Host argument count = %d, want 2", len(updated))
	}
	for index := range updated {
		if updated[index].Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated alias %d has kind %s, want Array", index, updated[index].Value.Kind())
		}
		got, boundsErr := updated[index].Value.ArrayBounds()
		if boundsErr != nil || !equalHostArrayBounds(got, wantBounds) {
			t.Fatalf("updated alias %d bounds = %#v, %v; want %#v", index, got, boundsErr, wantBounds)
		}
	}
}


func TestStandardModuleHostByRefArrayEraseThenReDimInSameCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	initialBounds := []runtime.ArrayBound{{Lower: -2, Upper: 0}}
	module := &ast.Module{
		Name: "HostArrayEraseThenReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Reset", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(-2) = 12: Erase values: ReDim values(5 To 6): values(5) = 55: values(6) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-erase-redim-cycle",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: initialBounds,
		},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayEraseThenReDim", "Reset", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host Erase/ReDim cycle: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1 for one staged lifecycle transaction", reference.reads, reference.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 5, Upper: 6}}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !equalHostArrayBounds(gotBounds, wantBounds) || !equalHostArrayBounds(reference.metadata.Bounds, wantBounds) {
		t.Fatalf("Host bounds/storage metadata = %#v/%#v, want %#v", gotBounds, reference.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{5: 55, 6: 66} {
		value, valueErr := reference.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		got, numberErr := value.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("Host array(%d) = %v, %v; want %d", index, value, numberErr, want)
		}
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host arguments = %#v, want one returned array", updated)
	}
}


func TestStandardModuleHostByRefFailedReDimPreserveDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayFailedPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Allocate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(0 To 1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-preserve-unallocated",
		value: runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayFailedPreserve", "Allocate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("ReDim Preserve on an unallocated dynamic Host array unexpectedly succeeded")
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/0 when interpreter execution fails", reference.reads, reference.writes)
	}
	if reference.value.IsArrayAllocated() || len(reference.metadata.Bounds) != 0 {
		t.Fatalf("Host array changed after failed Preserve: allocated=%t metadata bounds=%#v", reference.value.IsArrayAllocated(), reference.metadata.Bounds)
	}
}


func TestStandardModuleHostByRefArrayReDimPreserveUpdatesHostBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostArrayReDimPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(-1) = 11: values(1) = 33: ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{1}, runtime.Long(33)); err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-redim-preserve",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayReDimPreserve", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host ReDim Preserve: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !equalHostArrayBounds(gotBounds, []runtime.ArrayBound{{Lower: -1, Upper: 3}}) ||
		!equalHostArrayBounds(reference.metadata.Bounds, gotBounds) {
		t.Fatalf("Host bounds/storage metadata = %#v/%#v, want -1 To 3", gotBounds, reference.metadata.Bounds)
	}
	for index, want := range map[int64]int64{-1: 11, 1: 33, 3: 44} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array(%d) = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}

func TestStandardModuleHostByRefArrayEraseLeavesDynamicArrayUnallocated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}}
	module := &ast.Module{
		Name: "HostArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Clear", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(2) = 77: Erase values"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-erase",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayErase", "Clear", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host Erase: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if reference.value.IsArrayAllocated() {
		t.Fatal("dynamic Host array remains allocated after Erase")
	}
	if len(reference.metadata.Bounds) != 0 {
		t.Fatalf("Host metadata bounds after Erase = %#v, want unallocated bounds", reference.metadata.Bounds)
	}
	defaultValue, err := reference.value.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := defaultValue.Int64(); numberErr != nil || number != 0 {
		t.Fatalf("Host array element default after Erase = %v, %v; want Long 0", defaultValue, numberErr)
	}
}


func TestStandardModuleHostByRefFixedArrayEraseRetainsBoundsAndResetsElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}}
	module := &ast.Module{
		Name: "HostFixedArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Clear", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(2) = 77: values(3) = 88: Erase values"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-fixed-array-erase",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			Fixed: true,
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostFixedArrayErase", "Clear", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host fixed-array Erase: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if !reference.value.IsArrayAllocated() {
		t.Fatal("fixed Host array became unallocated after Erase")
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !equalHostArrayBounds(gotBounds, bounds) || !equalHostArrayBounds(reference.metadata.Bounds, bounds) {
		t.Fatalf("fixed Host array bounds after Erase = %#v / %#v, want %#v", gotBounds, reference.metadata.Bounds, bounds)
	}
	for _, index := range []int64{2, 3} {
		value, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read fixed Host array(%d): %v", index, getErr)
		}
		if number, numberErr := value.Int64(); numberErr != nil || number != 0 {
			t.Fatalf("fixed Host array(%d) after Erase = %v, %v; want default Long 0", index, value, numberErr)
		}
	}
}


func TestStandardModuleHostByRefDynamicEnumArrayEraseThenReDimPreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDynamicEnumArrayLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("Reset", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase values: ReDim values(3 To 4)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostdynamicenumarraylifecycle"]
	_, identity := ctx.declaredEnumType(&ast.TypeReference{Name: "Mode"})
	if identity == "" {
		t.Fatal("failed to resolve Enum declaration identity")
	}
	defaultValue, err := runtime.Long(0).WithEnumType("Mode", identity)
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-dynamic-enum-array-lifecycle",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue,
			ElementTypeIdentity: identity,
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostDynamicEnumArrayLifecycle", "Reset", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke dynamic Enum-array lifecycle: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 3, Upper: 4}}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil || !equalHostArrayBounds(gotBounds, wantBounds) {
		t.Fatalf("dynamic Enum array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	elementDefault, err := reference.value.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	defaultName, defaultIdentity, defaultAnnotated := elementDefault.EnumType()
	if !defaultAnnotated || defaultName != "Mode" || defaultIdentity != identity {
		t.Fatalf("reallocated Enum default declaration = %q/%q/%v, want Mode/%q/true", defaultName, defaultIdentity, defaultAnnotated, identity)
	}
	if reference.metadata.ElementTypeIdentity != identity || !equalHostArrayBounds(reference.metadata.Bounds, wantBounds) {
		t.Fatalf("Host metadata after ReDim = identity %q, bounds %#v; want %q and %#v", reference.metadata.ElementTypeIdentity, reference.metadata.Bounds, identity, wantBounds)
	}
	for _, index := range []int64{3, 4} {
		value, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		name, gotIdentity, annotated := value.EnumType()
		if !annotated || name != "Mode" || gotIdentity != identity {
			t.Fatalf("Enum array(%d) declaration = %q/%q/%v, want Mode/%q/true", index, name, gotIdentity, annotated, identity)
		}
	}
}


func TestStandardModuleHostByRefFixedEnumArrayErasePreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostFixedEnumArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("Clear", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase values"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostfixedenumarrayerase"]
	_, identity := ctx.declaredEnumType(&ast.TypeReference{Name: "Mode"})
	if identity == "" {
		t.Fatal("failed to resolve Enum declaration identity")
	}
	defaultValue, err := runtime.Long(0).WithEnumType("Mode", identity)
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: 1, Upper: 2}}
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-fixed-enum-array-erase",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			Fixed: true,
			ElementDefault: defaultValue,
			ElementTypeIdentity: identity,
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostFixedEnumArrayErase", "Clear", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host fixed Enum-array Erase: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for _, index := range []int64{1, 2} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Enum array(%d): %v", index, getErr)
		}
		name, gotIdentity, annotated := got.EnumType()
		if !annotated || name != "Mode" || gotIdentity != identity {
			t.Fatalf("Enum array(%d) declaration = %q/%q/%v, want Mode/%q/true", index, name, gotIdentity, annotated, identity)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != 0 {
			t.Fatalf("Enum array(%d) after Erase = %v, %v; want 0", index, got, numberErr)
		}
	}
	if !equalHostArrayBounds(reference.metadata.Bounds, bounds) || reference.metadata.ElementTypeIdentity != identity {
		t.Fatalf("Host Enum metadata after Erase = %#v, want original bounds and identity %q", reference.metadata, identity)
	}
}

func TestStandardModuleHostByRefFixedUDTArrayErasePreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostFixedUDTArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("Clear", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: udtType("Record"), Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase values"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostfixedudtarrayerase"]
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve UDT declaration identity")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: -1}}
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-fixed-udt-array-erase",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			Fixed: true,
			ElementDefault: defaultValue,
			ElementTypeIdentity: identity,
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostFixedUDTArrayErase", "Clear", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host fixed UDT-array Erase: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for _, index := range []int64{-2, -1} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read UDT array(%d): %v", index, getErr)
		}
		name, nameErr := got.UserDefinedTypeName()
		gotIdentity, identityErr := got.UserDefinedTypeIdentity()
		if nameErr != nil || name != "Record" || identityErr != nil || gotIdentity != identity {
			t.Fatalf("UDT array(%d) declaration = %q/%q (%v/%v), want Record/%q", index, name, gotIdentity, nameErr, identityErr, identity)
		}
		fields, fieldsErr := got.Fields()
		if fieldsErr != nil {
			t.Fatalf("read UDT array(%d) fields: %v", index, fieldsErr)
		}
		number, numberErr := fields["Value"].Int64()
		if numberErr != nil || number != 0 {
			t.Fatalf("UDT array(%d).Value after Erase = %v, %v; want 0", index, fields["Value"], numberErr)
		}
	}
	if !equalHostArrayBounds(reference.metadata.Bounds, bounds) || reference.metadata.ElementTypeIdentity != identity {
		t.Fatalf("Host UDT metadata after Erase = %#v, want original bounds and identity %q", reference.metadata, identity)
	}
}


func TestStandardModuleHostByRefFixedObjectArrayErasePreservesDeclarationAndNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "Range", Kind: ast.ClassModule}
	if err := ctx.RegisterModule(classModule); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	module := &ast.Module{
		Name: "HostFixedObjectArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Clear", ast.SubProcedure, []*ast.Parameter{
				{Name: "items", Type: &ast.TypeReference{Name: "Range"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase items"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostfixedobjectarrayerase"]
	objectIdentity := ctx.declaredObjectIdentity(&ast.TypeReference{Name: "Range"})
	if objectIdentity == "" {
		t.Fatal("failed to resolve object declaration identity")
	}
	bounds := []runtime.ArrayBound{{Lower: 4, Upper: 5}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-fixed-object-array-erase",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			Fixed: true,
			ElementDefault: runtime.Nothing(),
			ObjectTypeName: "Range",
			ObjectTypeIdentity: objectIdentity,
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostFixedObjectArrayErase", "Clear", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host fixed object-array Erase: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if !reference.value.IsArrayAllocated() {
		t.Fatal("fixed Host object array became unallocated after Erase")
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !equalHostArrayBounds(gotBounds, bounds) ||
		!equalHostArrayBounds(reference.metadata.Bounds, bounds) ||
		reference.metadata.ObjectTypeName != "Range" ||
		reference.metadata.ObjectTypeIdentity != objectIdentity {
		t.Fatalf("Host object-array metadata after Erase = %#v, want Range/%q and original bounds", reference.metadata, objectIdentity)
	}
	for _, index := range []int64{4, 5} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read object array(%d): %v", index, getErr)
		}
		if got.Kind() != runtime.NothingKind {
			t.Fatalf("object array(%d) after Erase = %v, want Nothing", index, got.Kind())
		}
	}
}


func TestStandardModuleHostByRefArrayReDimPreserveWriteFailureRestoresBoundsAndElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalBounds := []runtime.ArrayBound{{Lower: -2, Upper: 1}}
	module := &ast.Module{
		Name: "HostArrayReDimRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(-2) = 12: values(1) = 34: ReDim Preserve values(-2 To 4): values(4) = 56"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(originalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-2}, runtime.Long(12)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{1}, runtime.Long(34)); err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-redim-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: originalBounds,
		},
		failWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayReDimRollback", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "injected Host array write failure") {
		t.Fatalf("Host ReDim write error = %v, want injected failure", err)
	}
	if reference.reads != 1 || reference.writes != 2 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/2 including rollback", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !equalHostArrayBounds(gotBounds, originalBounds) || !equalHostArrayBounds(reference.metadata.Bounds, originalBounds) {
		t.Fatalf("Host bounds after failed ReDim = %#v / %#v, want original %#v", gotBounds, reference.metadata.Bounds, originalBounds)
	}
	for index, want := range map[int64]int64{-2: 12, 1: 34} {
		got, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array(%d) after rollback = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestStandardModuleHostByRefMultipleArrayCommitFailureRollsBackAllArrays(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMultipleArrayRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(0 To 2): first(2) = 22: ReDim Preserve second(5 To 7): second(7) = 77"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	firstBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	secondBounds := []runtime.ArrayBound{{Lower: 5, Upper: 6}}
	firstArray, err := runtime.ArrayWithBounds(firstBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	secondArray, err := runtime.ArrayWithBounds(secondBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := firstArray.SetArrayAt([]int64{1}, runtime.Long(11)); err != nil { t.Fatal(err) }
	if err := secondArray.SetArrayAt([]int64{6}, runtime.Long(66)); err != nil { t.Fatal(err) }
	first := &hostArrayLifecycleTestReference{
		identity: "host-multi-array-first",
		value: firstArray,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: firstBounds},
	}
	second := &hostArrayLifecycleTestReference{
		identity: "host-multi-array-second",
		value: secondArray,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: secondBounds},
		failWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostMultipleArrayRollback", "ResizeBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "injected Host array write failure") {
		t.Fatalf("multi-array Host write error = %v, want injected failure", err)
	}
	if first.reads != 1 || first.writes != 2 || second.reads != 1 || second.writes != 2 {
		t.Fatalf("Host access counts first=%d/%d second=%d/%d, want reads 1 and writes 2 each", first.reads, first.writes, second.reads, second.writes)
	}
	for _, item := range []struct {
		name string
		ref *hostArrayLifecycleTestReference
		bounds []runtime.ArrayBound
		index int64
		want int64
	}{
		{name: "first", ref: first, bounds: firstBounds, index: 1, want: 11},
		{name: "second", ref: second, bounds: secondBounds, index: 6, want: 66},
	} {
		gotBounds, boundsErr := item.ref.value.ArrayBounds()
		if boundsErr != nil { t.Fatal(boundsErr) }
		if !equalHostArrayBounds(gotBounds, item.bounds) || !equalHostArrayBounds(item.ref.metadata.Bounds, item.bounds) {
			t.Fatalf("%s bounds after rollback = %#v / %#v, want %#v", item.name, gotBounds, item.ref.metadata.Bounds, item.bounds)
		}
		got, getErr := item.ref.value.ArrayAt([]int64{item.index})
		if getErr != nil { t.Fatal(getErr) }
		number, numberErr := got.Int64()
		if numberErr != nil || number != item.want {
			t.Fatalf("%s(%d) after rollback = %v, %v; want %d", item.name, item.index, got, numberErr, item.want)
		}
	}
}


func TestStandardModuleHostByRefArrayPartialWriteFailureRestoresOriginal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	module := &ast.Module{
		Name: "HostArrayPartialWriteRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(-1) = 99: ReDim Preserve values(-1 To 2): values(2) = 22"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{-1}, runtime.Long(41)); err != nil { t.Fatal(err) }
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-partial-write-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		failAfterWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayPartialWriteRollback", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("Host partial write error = %v, want failure after mutation", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("Host partial write error type = %T, want *HostArgumentWriteError", err)
	}
	if writeFailure.StorageMayBeInconsistent() {
		t.Fatal("Host storage marked inconsistent although restoration succeeded")
	}
	if reference.reads != 1 || reference.writes != 2 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/2 including rollback", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if !equalHostArrayBounds(gotBounds, bounds) || !equalHostArrayBounds(reference.metadata.Bounds, bounds) {
		t.Fatalf("Host bounds after partial-write rollback = %#v / %#v, want %#v", gotBounds, reference.metadata.Bounds, bounds)
	}
	got, err := reference.value.ArrayAt([]int64{-1})
	if err != nil { t.Fatal(err) }
	if number, numberErr := got.Int64(); numberErr != nil || number != 41 {
		t.Fatalf("Host array(-1) after partial-write rollback = %v, %v; want 41", got, numberErr)
	}
}


func TestStandardModuleHostByRefArrayRollbackFailureIsStructured(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRollbackFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(17)); err != nil { t.Fatal(err) }
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-rollback-error",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		failWrites: map[int]bool{1: true, 2: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayRollbackFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil { t.Fatal("expected Host write and rollback failures") }
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("error type = %T (%v), want *HostArgumentWriteError", err, err)
	}
	if writeFailure.InputIndex != 1 || writeFailure.Cause == nil {
		t.Fatalf("structured primary failure = %#v, want argument 1 and cause", writeFailure)
	}
	if !writeFailure.StorageMayBeInconsistent() {
		t.Fatal("Host storage consistency = false, want true after failed rollback")
	}
	if len(writeFailure.RollbackErrors) != 1 || writeFailure.RollbackErrors[0].InputIndex != 1 || writeFailure.RollbackErrors[0].Err == nil {
		t.Fatalf("structured rollback failures = %#v, want one failure for argument 1", writeFailure.RollbackErrors)
	}
	var rollbackFailure *HostArgumentRollbackError
	if !errors.As(err, &rollbackFailure) || rollbackFailure.InputIndex != 1 {
		t.Fatalf("errors.As rollback failure = %#v, want typed argument 1 failure", rollbackFailure)
	}
	if !strings.Contains(err.Error(), "rollback argument 1") {
		t.Fatalf("error string %q does not retain rollback context", err)
	}
}


type distinctIdentityArgumentStorage struct {
	value runtime.Variant
}

type distinctIdentityArgumentReference struct {
	storage *distinctIdentityArgumentStorage
	identity string
	identityCalls int
	reads int
	writes int
}

func (r *distinctIdentityArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.storage.value.Clone(), nil
}

func (r *distinctIdentityArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.storage.value = value.Clone()
	return nil
}

func (r *distinctIdentityArgumentReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func TestStandardModuleHostByRefDistinctReferencesWithSameIdentityShareOneStage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DistinctHostAlias",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "first = first + 1: second = second + 1")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}

	storage := &distinctIdentityArgumentStorage{value: runtime.Long(10)}
	first := &distinctIdentityArgumentReference{storage: storage, identity: "same-host-location"}
	second := &distinctIdentityArgumentReference{storage: storage, identity: "same-host-location"}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("DistinctHostAlias", "Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: first},
		{Name: "second", Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke procedure with distinct wrappers for same Host location: %v", err)
	}
	if got, _ := storage.value.Int64(); got != 12 {
		t.Fatalf("shared Host storage = %d, want 12", got)
	}
	if first.reads != 1 || first.writes != 1 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("reference lifecycle first=%d/%d second=%d/%d; want first 1/1 and second 0/0", first.reads, first.writes, second.reads, second.writes)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("identity calls first=%d second=%d, want exactly once per supplied reference", first.identityCalls, second.identityCalls)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	for i := range updated {
		if got, _ := updated[i].Value.Int64(); got != 12 {
			t.Fatalf("updated argument %d = %d, want 12", i+1, got)
		}
	}
}


// hostArrayAliasMetadataReference models distinct adapter wrappers that claim
// to address one Host location while exposing their own array metadata view.
type hostArrayAliasMetadataReference struct {
	storage *hostArrayLifecycleTestReference
	identity string
	metadata runtime.ArrayArgumentMetadata
	identityCalls int
	metadataReads int
	identityCallsAtMetadataRead int
}

func (r *hostArrayAliasMetadataReference) Read() (runtime.Variant, error) {
	return r.storage.Read()
}

func (r *hostArrayAliasMetadataReference) Write(value runtime.Variant) error {
	return r.storage.Write(value)
}

func (r *hostArrayAliasMetadataReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func (r *hostArrayAliasMetadataReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataReads++
	r.identityCallsAtMetadataRead = r.identityCalls
	return r.metadata.Clone(), nil
}

// hostArrayStorageIdentityReference explicitly opts into cross-wrapper array
// metadata snapshot reuse. Its embedded generic identity alone is insufficient.
type hostArrayStorageIdentityReference struct {
	*hostArrayAliasMetadataReference
	arrayIdentity string
}

func (r *hostArrayStorageIdentityReference) ArrayStorageIdentity() string {
	return r.arrayIdentity
}

func TestStandardModuleHostByRefArrayAliasMetadataMismatchRejectsBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayAliasMetadataMismatch",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = 11: second(0) = 22"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	actualBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(actualBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "shared-array-location",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: actualBounds,
		},
	}
	first := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "shared-array-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: actualBounds,
		},
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "shared-array-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}},
		},
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayAliasMetadataMismatch", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible Host storage metadata") {
		t.Fatalf("alias metadata error = %v, want incompatible Host storage metadata", err)
	}
	if storage.reads != 0 || storage.writes != 0 {
		t.Fatalf("Host storage reads/writes before metadata rejection = %d/%d, want 0/0", storage.reads, storage.writes)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("identity calls first=%d second=%d, want exactly once per ByRef wrapper", first.identityCalls, second.identityCalls)
	}
	if first.metadataReads != 1 || second.metadataReads != 1 {
		t.Fatalf("metadata reads first=%d second=%d, want independent snapshots without explicit array identity", first.metadataReads, second.metadataReads)
	}
}


func TestStandardModuleHostArrayMetadataOptInCannotHideByRefAliasMismatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayMetadataMixedOptIn",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = 11: second(0) = 22"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "mixed-opt-in-shared-location",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	firstBase := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "mixed-opt-in-shared-location",
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "mixed-opt-in-shared-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}},
		},
	}
	first := &hostArrayStorageIdentityReference{
		hostArrayAliasMetadataReference: firstBase,
		arrayIdentity: "mixed-opt-in-shared-location",
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayMetadataMixedOptIn", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible Host storage metadata") {
		t.Fatalf("mixed opt-in alias error = %v, want incompatible Host storage metadata", err)
	}
	if firstBase.metadataReads != 1 || second.metadataReads != 1 {
		t.Fatalf("metadata reads opt-in=%d plain=%d, want independent snapshots", firstBase.metadataReads, second.metadataReads)
	}
	if storage.reads != 0 || storage.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want 0/0 before alias rejection", storage.reads, storage.writes)
	}
	if firstBase.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls opt-in=%d plain=%d, want once each", firstBase.identityCalls, second.identityCalls)
	}
}


func TestStandardModuleHostArrayStorageIdentityCachesMetadataAcrossWrappers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayStorageIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = first(0) + 1: second(0) = second(0) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "array-storage-shared",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	firstBase := &hostArrayAliasMetadataReference{
		storage: storage, identity: "array-storage-shared",
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	secondBase := &hostArrayAliasMetadataReference{
		storage: storage, identity: "array-storage-shared",
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	first := &hostArrayStorageIdentityReference{hostArrayAliasMetadataReference: firstBase, arrayIdentity: "array-storage-shared"}
	second := &hostArrayStorageIdentityReference{hostArrayAliasMetadataReference: secondBase, arrayIdentity: "array-storage-shared"}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayStorageIdentity", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke Host array procedure with explicit shared identity: %v", err)
	}
	if first.metadataReads != 1 || second.metadataReads != 0 {
		t.Fatalf("metadata reads first=%d second=%d, want one shared snapshot", first.metadataReads, second.metadataReads)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host storage reads/writes = %d/%d, want 1/1 for aliased storage", storage.reads, storage.writes)
	}
	if got, valueErr := storage.value.ArrayAt([]int64{0}); valueErr != nil {
		t.Fatal(valueErr)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 2 {
		t.Fatalf("aliased array element = %v (%v), want 2", got, numberErr)
	}
}


func TestStandardModuleHostArrayStorageIdentityMustMatchByRefIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayStorageIdentityMismatch",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "actual-byref-location",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	base := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "generic-byref-location",
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	reference := &hostArrayStorageIdentityReference{
		hostArrayAliasMetadataReference: base,
		arrayIdentity: "different-array-location",
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayStorageIdentityMismatch", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "does not match its ByRef storage identity") {
		t.Fatalf("identity mismatch error = %v, want explicit storage identity rejection", err)
	}
	if storage.reads != 0 || storage.writes != 0 || base.metadataReads != 0 {
		t.Fatalf("Host reads/writes/metadata reads = %d/%d/%d, want 0/0/0", storage.reads, storage.writes, base.metadataReads)
	}
	if base.identityCalls != 1 {
		t.Fatalf("generic identity calls = %d, want exactly once", base.identityCalls)
	}
}


type hostIdentityCountingReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
	identityCalls int
}

func (r *hostIdentityCountingReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *hostIdentityCountingReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *hostIdentityCountingReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func TestStandardModuleHostByValReferenceDoesNotJoinByRefAliasGroup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValAliasIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AddSnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "target = target + snapshot"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	// The wrappers deliberately advertise the same storage identity. ByVal
	// must nevertheless be copied as a value and must not participate in the
	// ByRef alias preflight/staging protocol.
	byVal := &hostIdentityCountingReference{identity: "shared-location", value: runtime.Long(5)}
	byRef := &hostIdentityCountingReference{identity: "shared-location", value: runtime.Long(5)}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostByValAliasIsolation", "AddSnapshot", []HostCallArgument{
		{Value: runtime.Empty(), Reference: byVal},
		{Value: runtime.Empty(), Reference: byRef},
	})
	if err != nil {
		t.Fatalf("invoke Host procedure: %v", err)
	}
	if byVal.identityCalls != 0 || byRef.identityCalls != 1 {
		t.Fatalf("identity calls ByVal=%d ByRef=%d, want 0/1", byVal.identityCalls, byRef.identityCalls)
	}
	if byVal.reads != 1 || byVal.writes != 0 || byRef.reads != 1 || byRef.writes != 1 {
		t.Fatalf("Host I/O ByVal=%d/%d ByRef=%d/%d, want ByVal 1/0 and ByRef 1/1", byVal.reads, byVal.writes, byRef.reads, byRef.writes)
	}
	got, valueErr := byRef.value.Int64()
	if valueErr != nil || got != 10 {
		t.Fatalf("ByRef value = %v, %v; want 10", byRef.value, valueErr)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	target, targetErr := updated[1].Value.Int64()
	if targetErr != nil || target != 10 {
		t.Fatalf("updated ByRef snapshot = %v (%v); want 10", updated[1].Value, targetErr)
	}
}


func TestStandardModuleHostByRefArrayAliasFixedMetadataMismatchRejectsBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayAliasFixedMismatch",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = 11: second(0) = 22"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "shared-fixed-array-location",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	first := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "shared-fixed-array-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			Fixed: false,
		},
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "shared-fixed-array-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			Fixed: true,
		},
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayAliasFixedMismatch", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible Host storage metadata") {
		t.Fatalf("alias metadata error = %v, want incompatible Host storage metadata", err)
	}
	if storage.reads != 0 || storage.writes != 0 {
		t.Fatalf("Host storage reads/writes before fixed metadata rejection = %d/%d, want 0/0", storage.reads, storage.writes)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("identity calls first=%d second=%d, want exactly once per ByRef wrapper", first.identityCalls, second.identityCalls)
	}
}


func TestStandardModuleHostByRefVariantArrayAliasElementIdentityMismatchRejectsBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVariantArrayAliasIdentityMismatch",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef, IsArray: true},
				{Name: "second", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef, IsArray: true},
			}, nil, "first(0) = 11: second(0) = 22"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "shared-variant-array-location",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
		},
	}
	first := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "shared-variant-array-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "project-a.module.record",
		},
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: "shared-variant-array-location",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "project-b.module.record",
		},
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostVariantArrayAliasIdentityMismatch", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible Host storage metadata") {
		t.Fatalf("alias metadata error = %v, want incompatible Host storage metadata", err)
	}
	if storage.reads != 0 || storage.writes != 0 {
		t.Fatalf("Host storage reads/writes before element identity rejection = %d/%d, want 0/0", storage.reads, storage.writes)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("identity calls first=%d second=%d, want exactly once per ByRef wrapper", first.identityCalls, second.identityCalls)
	}
}


type hostScalarTransactionReference struct {
	identity string
	value runtime.Variant
	writes int
	reads int
	failAfterMutation map[int]error
	failBeforeMutation map[int]error
}

func (r *hostScalarTransactionReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *hostScalarTransactionReference) Write(value runtime.Variant) error {
	r.writes++
	if err := r.failBeforeMutation[r.writes]; err != nil {
		return err
	}
	r.value = value.Clone()
	if err := r.failAfterMutation[r.writes]; err != nil {
		return err
	}
	return nil
}

func (r *hostScalarTransactionReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestStandardModuleHostByRefDistinctWriteBackReturnsCommittedSnapshots(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostScalarCommitSnapshots",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "first = first + 1: second = second + 2")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	first := &hostScalarTransactionReference{identity: "scalar-first", value: runtime.Long(10)}
	second := &hostScalarTransactionReference{identity: "scalar-second", value: runtime.Long(20)}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostScalarCommitSnapshots", "Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke Host procedure: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	for i, want := range []int64{11, 22} {
		got, valueErr := updated[i].Value.Int64()
		if valueErr != nil || got != want {
			t.Fatalf("updated argument %d = %v, %v; want committed snapshot %d", i+1, updated[i].Value, valueErr, want)
		}
	}
	for name, item := range map[string]struct {
		ref *hostScalarTransactionReference
		want int64
	}{"first": {first, 11}, "second": {second, 22}} {
		got, valueErr := item.ref.value.Int64()
		if valueErr != nil || got != item.want {
			t.Fatalf("%s Host storage = %v, %v; want %d", name, item.ref.value, valueErr, item.want)
		}
		if item.ref.reads != 1 || item.ref.writes != 1 {
			t.Fatalf("%s Host reads/writes = %d/%d, want 1/1", name, item.ref.reads, item.ref.writes)
		}
	}
}

func TestStandardModuleHostByRefDistinctWriteFailureRestoresEveryCommittedLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostScalarMultiRollback",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "first = first + 1: second = second + 1")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	primaryFailure := errors.New("injected second scalar write failure after mutation")
	first := &hostScalarTransactionReference{identity: "scalar-rollback-first", value: runtime.Long(10)}
	second := &hostScalarTransactionReference{
		identity: "scalar-rollback-second",
		value: runtime.Long(20),
		failAfterMutation: map[int]error{1: primaryFailure},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostScalarMultiRollback", "Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil {
		t.Fatal("expected injected Host write failure")
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("write error type = %T, want *HostArgumentWriteError", err)
	}
	if writeFailure.InputIndex != 2 || !errors.Is(err, primaryFailure) {
		t.Fatalf("primary write failure = %#v; want argument 2 and original cause", writeFailure)
	}
	if writeFailure.StorageMayBeInconsistent() || len(writeFailure.RollbackErrors) != 0 {
		t.Fatalf("rollback status = %#v; want successful restoration of every location", writeFailure)
	}
	for name, item := range map[string]struct {
		ref *hostScalarTransactionReference
		want int64
	}{"first": {first, 10}, "second": {second, 20}} {
		got, valueErr := item.ref.value.Int64()
		if valueErr != nil || got != item.want {
			t.Fatalf("%s Host storage after rollback = %v, %v; want original %d", name, item.ref.value, valueErr, item.want)
		}
		if item.ref.reads != 1 || item.ref.writes != 2 {
			t.Fatalf("%s Host reads/writes = %d/%d, want one snapshot and commit/rollback writes", name, item.ref.reads, item.ref.writes)
		}
	}
}


func TestStandardModuleHostByRefRollbackFailureAggregatesPrimaryAndRestoreErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostScalarRollbackErrorAggregation",
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "first = first + 1: second = second + 1")},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	primaryFailure := errors.New("injected second scalar write failure")
	restoreFailure := errors.New("injected first scalar rollback failure")
	first := &hostScalarTransactionReference{
		identity: "scalar-rollback-error-first",
		value: runtime.Long(10),
		failBeforeMutation: map[int]error{2: restoreFailure},
	}
	second := &hostScalarTransactionReference{
		identity: "scalar-rollback-error-second",
		value: runtime.Long(20),
		failAfterMutation: map[int]error{1: primaryFailure},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostScalarRollbackErrorAggregation", "Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil {
		t.Fatal("expected primary write and rollback failures")
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError", err)
	}
	if writeFailure.InputIndex != 2 || !errors.Is(err, primaryFailure) {
		t.Fatalf("primary failure = %#v; want input 2 and original cause", writeFailure)
	}
	if len(writeFailure.RollbackErrors) != 1 || writeFailure.RollbackErrors[0].InputIndex != 1 ||
		!errors.Is(err, restoreFailure) || !writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("rollback failures = %#v; want input 1 failure and potentially inconsistent storage", writeFailure.RollbackErrors)
	}
	var rollbackFailure *HostArgumentRollbackError
	if !errors.As(err, &rollbackFailure) || rollbackFailure == nil || rollbackFailure.InputIndex != 1 || !errors.Is(rollbackFailure, restoreFailure) {
		t.Fatalf("errors.As rollback error = %#v; want typed input 1 restore failure", rollbackFailure)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host storage = %d; want 11 to reflect failed restoration", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second Host storage = %d; want restored original 20", got)
	}
}

func TestStandardModuleHostByRefDynamicUDTArrayEraseThenReDimPreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDynamicUDTArrayLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("Reset", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase values: ReDim values(3 To 4)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostdynamicudtarraylifecycle"]
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve UDT declaration identity")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-dynamic-udt-array-lifecycle",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue,
			ElementTypeIdentity: identity,
			Bounds: bounds,
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostDynamicUDTArrayLifecycle", "Reset", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke dynamic UDT-array lifecycle: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 3, Upper: 4}}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil || !equalHostArrayBounds(gotBounds, wantBounds) {
		t.Fatalf("dynamic UDT array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	elementDefault, err := reference.value.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	defaultName, nameErr := elementDefault.UserDefinedTypeName()
	defaultIdentity, identityErr := elementDefault.UserDefinedTypeIdentity()
	if nameErr != nil || identityErr != nil || !strings.EqualFold(defaultName, "Record") || defaultIdentity != identity {
		t.Fatalf("reallocated UDT default declaration = %q/%q (%v/%v), want Record/%q", defaultName, defaultIdentity, nameErr, identityErr, identity)
	}
	if reference.metadata.ElementTypeIdentity != identity || !equalHostArrayBounds(reference.metadata.Bounds, wantBounds) {
		t.Fatalf("Host metadata after ReDim = identity %q, bounds %#v; want %q and %#v", reference.metadata.ElementTypeIdentity, reference.metadata.Bounds, identity, wantBounds)
	}
	for _, index := range []int64{3, 4} {
		value, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		name, valueNameErr := value.UserDefinedTypeName()
		gotIdentity, valueIdentityErr := value.UserDefinedTypeIdentity()
		if valueNameErr != nil || valueIdentityErr != nil || !strings.EqualFold(name, "Record") || gotIdentity != identity {
			t.Fatalf("UDT array(%d) declaration = %q/%q (%v/%v), want Record/%q", index, name, gotIdentity, valueNameErr, valueIdentityErr, identity)
		}
	}
}

func TestStandardModuleHostByRefArrayAndVariantAliasRejectsIncompatibleDeclarationsBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayVariantAliasConflict",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "alias", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef},
			}, nil, "values(0) = 99: alias = Empty"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-array-variant-alias-conflict",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayVariantAliasConflict", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible scalar/array views") {
		t.Fatalf("array/Variant alias error = %v, want incompatible declaration rejection", err)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want 0/0 for alias preflight rejection", reference.reads, reference.writes)
	}
}

func TestStandardModuleHostByRefUDTAliasesEraseThenReDimPreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTAliasLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("ResetAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase first: ReDim second(2 To 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostudtaliaslifecycle"]
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve UDT declaration identity")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-udt-array-alias-lifecycle",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue,
			ElementTypeIdentity: identity,
			Bounds: bounds,
		},
	}
	first := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: storage.identity,
		metadata: storage.metadata.Clone(),
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: storage.identity,
		metadata: storage.metadata.Clone(),
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostUDTAliasLifecycle", "ResetAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host UDT-array lifecycle: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("shared Host storage reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !equalHostArrayBounds(gotBounds, wantBounds) {
		t.Fatalf("shared UDT array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	metadataName, metadataNameErr := storage.metadata.ElementDefault.UserDefinedTypeName()
	metadataIdentity, metadataIdentityErr := storage.metadata.ElementDefault.UserDefinedTypeIdentity()
	if metadataNameErr != nil || metadataIdentityErr != nil ||
		!strings.EqualFold(metadataName, "Record") || metadataIdentity != identity ||
		storage.metadata.ElementTypeIdentity != identity ||
		!equalHostArrayBounds(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host UDT metadata = %q/%q (%v/%v), element identity %q, bounds %#v; want Record/%q and %#v",
			metadataName, metadataIdentity, metadataNameErr, metadataIdentityErr,
			storage.metadata.ElementTypeIdentity, storage.metadata.Bounds, identity, wantBounds)
	}
	for _, index := range []int64{2, 3} {
		value, valueErr := storage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, nameErr := value.UserDefinedTypeName()
		gotIdentity, identityErr := value.UserDefinedTypeIdentity()
		if nameErr != nil || identityErr != nil || !strings.EqualFold(name, "Record") || gotIdentity != identity {
			t.Fatalf("UDT alias array(%d) declaration = %q/%q (%v/%v), want Record/%q",
				index, name, gotIdentity, nameErr, identityErr, identity)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated alias count = %d, want 2", len(updated))
	}
	for i := range updated {
		if updated[i].Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated alias %d kind = %s, want Array", i, updated[i].Value.Kind())
		}
		updatedBounds, boundsErr := updated[i].Value.ArrayBounds()
		if boundsErr != nil || !equalHostArrayBounds(updatedBounds, wantBounds) {
			t.Fatalf("updated alias %d bounds = %#v, %v; want %#v", i, updatedBounds, boundsErr, wantBounds)
		}
		elementDefault, defaultErr := updated[i].Value.ArrayElementDefault()
		if defaultErr != nil {
			t.Fatal(defaultErr)
		}
		name, nameErr := elementDefault.UserDefinedTypeName()
		gotIdentity, identityErr := elementDefault.UserDefinedTypeIdentity()
		if nameErr != nil || identityErr != nil || !strings.EqualFold(name, "Record") || gotIdentity != identity {
			t.Fatalf("updated alias %d default declaration = %q/%q (%v/%v), want Record/%q",
				i, name, gotIdentity, nameErr, identityErr, identity)
		}
	}
}

func TestStandardModuleHostByRefEnumAliasesEraseThenReDimPreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEnumAliasLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("ResetAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "Erase first: ReDim second(2 To 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostenumaliaslifecycle"]
	_, identity := ctx.declaredEnumType(&ast.TypeReference{Name: "Mode"})
	if identity == "" {
		t.Fatal("failed to resolve Enum declaration identity")
	}
	defaultValue, err := runtime.Long(0).WithEnumType("Mode", identity)
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-enum-array-alias-lifecycle",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue,
			ElementTypeIdentity: identity,
			Bounds: bounds,
		},
	}
	first := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: storage.identity,
		metadata: storage.metadata.Clone(),
	}
	second := &hostArrayAliasMetadataReference{
		storage: storage,
		identity: storage.identity,
		metadata: storage.metadata.Clone(),
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostEnumAliasLifecycle", "ResetAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host Enum-array lifecycle: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("shared Host storage reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !equalHostArrayBounds(gotBounds, wantBounds) {
		t.Fatalf("shared Enum array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	metadataName, metadataIdentity, metadataAnnotated := storage.metadata.ElementDefault.EnumType()
	if !metadataAnnotated || metadataName != "Mode" || metadataIdentity != identity ||
		storage.metadata.ElementTypeIdentity != identity ||
		!equalHostArrayBounds(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host Enum metadata = %q/%q/%v, element identity %q, bounds %#v; want Mode/%q/true and %#v",
			metadataName, metadataIdentity, metadataAnnotated, storage.metadata.ElementTypeIdentity, storage.metadata.Bounds, identity, wantBounds)
	}
	for _, index := range []int64{2, 3} {
		value, valueErr := storage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, gotIdentity, annotated := value.EnumType()
		if !annotated || name != "Mode" || gotIdentity != identity {
			t.Fatalf("Enum alias array(%d) declaration = %q/%q/%v, want Mode/%q/true",
				index, name, gotIdentity, annotated, identity)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated alias count = %d, want 2", len(updated))
	}
	for i := range updated {
		if updated[i].Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated alias %d kind = %s, want Array", i, updated[i].Value.Kind())
		}
		updatedBounds, boundsErr := updated[i].Value.ArrayBounds()
		if boundsErr != nil || !equalHostArrayBounds(updatedBounds, wantBounds) {
			t.Fatalf("updated alias %d bounds = %#v, %v; want %#v", i, updatedBounds, boundsErr, wantBounds)
		}
		elementDefault, defaultErr := updated[i].Value.ArrayElementDefault()
		if defaultErr != nil {
			t.Fatal(defaultErr)
		}
		name, gotIdentity, annotated := elementDefault.EnumType()
		if !annotated || name != "Mode" || gotIdentity != identity {
			t.Fatalf("updated alias %d default declaration = %q/%q/%v, want Mode/%q/true",
				i, name, gotIdentity, annotated, identity)
		}
	}
}

func TestStandardModuleHostByRefUDTArrayReDimPreservePartialWriteFailureRestoresDeclarationMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostUDTArrayMetadataRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostudtarraymetadatarollback"]
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve UDT declaration identity")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	array, err := runtime.ArrayWithBounds(originalBounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
			"Value": runtime.Long(int32(want)),
		})
		if err := array.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatalf("initialize UDT array(%d): %v", index, err)
		}
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-udt-array-metadata-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue.Clone(),
			ElementTypeIdentity: identity,
			Bounds: append([]runtime.ArrayBound(nil), originalBounds...),
		},
		failAfterWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostUDTArrayMetadataRollback", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("Host UDT ReDim Preserve write error = %v, want failure after mutation", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("Host UDT write failure = %#v; want structured error with successful rollback", writeFailure)
	}
	if reference.reads != 1 || reference.writes != 2 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/2 including rollback", reference.reads, reference.writes)
	}
	gotBounds, boundsErr := reference.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(gotBounds, originalBounds) ||
		!equalHostArrayBounds(reference.metadata.Bounds, originalBounds) {
		t.Fatalf("UDT bounds after rollback = %#v / %#v (%v), want %#v", gotBounds, reference.metadata.Bounds, boundsErr, originalBounds)
	}
	metadataName, metadataNameErr := reference.metadata.ElementDefault.UserDefinedTypeName()
	metadataIdentity, metadataIdentityErr := reference.metadata.ElementDefault.UserDefinedTypeIdentity()
	if metadataNameErr != nil || metadataIdentityErr != nil ||
		!strings.EqualFold(metadataName, "Record") || metadataIdentity != identity ||
		reference.metadata.ElementTypeIdentity != identity {
		t.Fatalf("Host UDT metadata after rollback = %q/%q (%v/%v), element identity %q; want Record/%q",
			metadataName, metadataIdentity, metadataNameErr, metadataIdentityErr,
			reference.metadata.ElementTypeIdentity, identity)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value, valueErr := reference.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, nameErr := value.UserDefinedTypeName()
		gotIdentity, identityErr := value.UserDefinedTypeIdentity()
		if nameErr != nil || identityErr != nil || !strings.EqualFold(name, "Record") || gotIdentity != identity {
			t.Fatalf("restored UDT array(%d) declaration = %q/%q (%v/%v), want Record/%q",
				index, name, gotIdentity, nameErr, identityErr, identity)
		}
		field, fieldErr := value.Field("Value")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		number, numberErr := field.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("restored UDT array(%d).Value = %v, %v; want %d", index, field, numberErr, want)
		}
	}
}

func TestStandardModuleHostByRefEnumArrayReDimPreservePartialWriteFailureRestoresDeclarationMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostEnumArrayMetadataRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostenumarraymetadatarollback"]
	_, identity := ctx.declaredEnumType(&ast.TypeReference{Name: "Mode"})
	if identity == "" {
		t.Fatal("failed to resolve Enum declaration identity")
	}
	defaultValue, err := runtime.Long(0).WithEnumType("Mode", identity)
	if err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds(originalBounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	for index, raw := range map[int64]int64{-1: 0, 0: 1, 1: 0} {
		value, valueErr := runtime.Long(int32(raw)).WithEnumType("Mode", identity)
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if err := array.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatalf("initialize Enum array(%d): %v", index, err)
		}
	}
	reference := &hostArrayLifecycleTestReference{
		identity: "host-enum-array-metadata-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue.Clone(),
			ElementTypeIdentity: identity,
			Bounds: append([]runtime.ArrayBound(nil), originalBounds...),
		},
		failAfterWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostEnumArrayMetadataRollback", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("Host Enum ReDim Preserve write error = %v, want failure after mutation", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("Host Enum write failure = %#v; want structured error with successful rollback", writeFailure)
	}
	if reference.reads != 1 || reference.writes != 2 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/2 including rollback", reference.reads, reference.writes)
	}
	gotBounds, boundsErr := reference.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(gotBounds, originalBounds) ||
		!equalHostArrayBounds(reference.metadata.Bounds, originalBounds) {
		t.Fatalf("Enum bounds after rollback = %#v / %#v (%v), want %#v", gotBounds, reference.metadata.Bounds, boundsErr, originalBounds)
	}
	metadataName, metadataIdentity, metadataAnnotated := reference.metadata.ElementDefault.EnumType()
	if !metadataAnnotated || metadataName != "Mode" || metadataIdentity != identity ||
		reference.metadata.ElementTypeIdentity != identity {
		t.Fatalf("Host Enum metadata after rollback = %q/%q/%v, element identity %q; want Mode/%q/true",
			metadataName, metadataIdentity, metadataAnnotated, reference.metadata.ElementTypeIdentity, identity)
	}
	for index, want := range map[int64]int64{-1: 0, 0: 1, 1: 0} {
		value, valueErr := reference.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, gotIdentity, annotated := value.EnumType()
		number, numberErr := value.Int64()
		if !annotated || name != "Mode" || gotIdentity != identity || numberErr != nil || number != want {
			t.Fatalf("restored Enum array(%d) = %v (%q/%q/%v), %v; want %d annotated Mode/%q",
				index, value, name, gotIdentity, annotated, numberErr, want, identity)
		}
	}
}

func TestStandardModuleHostByRefUDTAliasesReDimPreservePartialWriteFailureRestoresSharedStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostUDTAliasPreserveRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("ResizeAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): ReDim Preserve second(-1 To 4)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostudtaliaspreserverollback"]
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve UDT declaration identity")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
	array, err := runtime.ArrayWithBounds(originalBounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(int32(want))})
		if err := array.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatalf("initialize UDT array(%d): %v", index, err)
		}
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-udt-alias-preserve-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue.Clone(),
			ElementTypeIdentity: identity,
			Bounds: append([]runtime.ArrayBound(nil), originalBounds...),
		},
		failAfterWrites: map[int]bool{1: true},
	}
	first := &hostArrayAliasMetadataReference{storage: storage, identity: storage.identity, metadata: storage.metadata.Clone()}
	second := &hostArrayAliasMetadataReference{storage: storage, identity: storage.identity, metadata: storage.metadata.Clone()}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostUDTAliasPreserveRollback", "ResizeAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("aliased UDT Preserve write error = %v, want injected partial-write failure", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || writeFailure.InputIndex != 1 || writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("aliased UDT write failure = %#v; want first input and successful restoration", writeFailure)
	}
	if storage.reads != 1 || storage.writes != 2 || first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("shared storage lifecycle reads/writes=%d/%d, identity calls=%d/%d; want 1/2 and 1/1",
			storage.reads, storage.writes, first.identityCalls, second.identityCalls)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(gotBounds, originalBounds) ||
		!equalHostArrayBounds(storage.metadata.Bounds, originalBounds) {
		t.Fatalf("shared UDT bounds after rollback = %#v / %#v (%v), want %#v",
			gotBounds, storage.metadata.Bounds, boundsErr, originalBounds)
	}
	metadataName, nameErr := storage.metadata.ElementDefault.UserDefinedTypeName()
	metadataIdentity, identityErr := storage.metadata.ElementDefault.UserDefinedTypeIdentity()
	if nameErr != nil || identityErr != nil || !strings.EqualFold(metadataName, "Record") ||
		metadataIdentity != identity || storage.metadata.ElementTypeIdentity != identity {
		t.Fatalf("shared UDT metadata after rollback = %q/%q (%v/%v), type identity %q; want Record/%q",
			metadataName, metadataIdentity, nameErr, identityErr, storage.metadata.ElementTypeIdentity, identity)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value, valueErr := storage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, typeErr := value.UserDefinedTypeName()
		gotIdentity, identityErr := value.UserDefinedTypeIdentity()
		field, fieldErr := value.Field("Value")
		number, numberErr := field.Int64()
		if typeErr != nil || identityErr != nil || fieldErr != nil || numberErr != nil ||
			!strings.EqualFold(name, "Record") || gotIdentity != identity || number != want {
			t.Fatalf("shared UDT array(%d) after rollback = %q/%q (%v/%v), field %v (%v), want Record/%q Value=%d",
				index, name, gotIdentity, typeErr, identityErr, field, numberErr, identity, want)
		}
	}
}

func TestStandardModuleHostByRefEnumAliasesReDimPreservePartialWriteFailureRestoresSharedStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostEnumAliasPreserveRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("ResizeAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): ReDim Preserve second(-1 To 4)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hostenumaliaspreserverollback"]
	_, identity := ctx.declaredEnumType(&ast.TypeReference{Name: "Mode"})
	if identity == "" {
		t.Fatal("failed to resolve Enum declaration identity")
	}
	defaultValue, err := runtime.Long(0).WithEnumType("Mode", identity)
	if err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds(originalBounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	for index, raw := range map[int64]int64{-1: 0, 0: 1, 1: 0} {
		value, valueErr := runtime.Long(int32(raw)).WithEnumType("Mode", identity)
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if err := array.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatalf("initialize Enum array(%d): %v", index, err)
		}
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-enum-alias-preserve-rollback",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultValue.Clone(),
			ElementTypeIdentity: identity,
			Bounds: append([]runtime.ArrayBound(nil), originalBounds...),
		},
		failAfterWrites: map[int]bool{1: true},
	}
	first := &hostArrayAliasMetadataReference{storage: storage, identity: storage.identity, metadata: storage.metadata.Clone()}
	second := &hostArrayAliasMetadataReference{storage: storage, identity: storage.identity, metadata: storage.metadata.Clone()}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostEnumAliasPreserveRollback", "ResizeAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("aliased Enum Preserve write error = %v, want injected partial-write failure", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || writeFailure.InputIndex != 1 || writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("aliased Enum write failure = %#v; want first input and successful restoration", writeFailure)
	}
	if storage.reads != 1 || storage.writes != 2 || first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("shared storage lifecycle reads/writes=%d/%d, identity calls=%d/%d; want 1/2 and 1/1",
			storage.reads, storage.writes, first.identityCalls, second.identityCalls)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(gotBounds, originalBounds) ||
		!equalHostArrayBounds(storage.metadata.Bounds, originalBounds) {
		t.Fatalf("shared Enum bounds after rollback = %#v / %#v (%v), want %#v",
			gotBounds, storage.metadata.Bounds, boundsErr, originalBounds)
	}
	metadataName, metadataIdentity, annotated := storage.metadata.ElementDefault.EnumType()
	if !annotated || metadataName != "Mode" || metadataIdentity != identity ||
		storage.metadata.ElementTypeIdentity != identity {
		t.Fatalf("shared Enum metadata after rollback = %q/%q/%v, element identity %q; want Mode/%q/true",
			metadataName, metadataIdentity, annotated, storage.metadata.ElementTypeIdentity, identity)
	}
	for index, want := range map[int64]int64{-1: 0, 0: 1, 1: 0} {
		value, valueErr := storage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, gotIdentity, isAnnotated := value.EnumType()
		number, numberErr := value.Int64()
		if !isAnnotated || name != "Mode" || gotIdentity != identity || numberErr != nil || number != want {
			t.Fatalf("shared Enum array(%d) after rollback = %v (%q/%q/%v), %v; want %d Mode/%q",
				index, value, name, gotIdentity, isAnnotated, numberErr, want, identity)
		}
	}
}

func TestStandardModuleHostByRefTypedArrayMultiStorageRollbackRestoresInReverseOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostTypedArrayMultiStorageRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("ResizeBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "records", Type: &ast.TypeReference{Name: "Record"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "modes", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve records(-1 To 3): ReDim Preserve modes(-1 To 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx.currentModule = ctx.modules["hosttypedarraymultistoragerollback"]
	udtIdentity := ctx.userTypeIdentity("Record")
	_, enumIdentity := ctx.declaredEnumType(&ast.TypeReference{Name: "Mode"})
	if udtIdentity == "" || enumIdentity == "" {
		t.Fatalf("declaration identities UDT=%q Enum=%q, want both non-empty", udtIdentity, enumIdentity)
	}
	udtDefault := runtime.UserDefinedValueWithIdentity("Record", udtIdentity, map[string]runtime.Variant{"Value": runtime.Long(0)})
	udtArray, err := runtime.ArrayWithBounds(originalBounds, udtDefault)
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value := runtime.UserDefinedValueWithIdentity("Record", udtIdentity, map[string]runtime.Variant{"Value": runtime.Long(int32(want))})
		if err := udtArray.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatalf("initialize UDT array(%d): %v", index, err)
		}
	}
	enumDefault, err := runtime.Long(0).WithEnumType("Mode", enumIdentity)
	if err != nil {
		t.Fatal(err)
	}
	enumArray, err := runtime.ArrayWithBounds(originalBounds, enumDefault)
	if err != nil {
		t.Fatal(err)
	}
	for index, raw := range map[int64]int64{-1: 0, 0: 1, 1: 0} {
		value, valueErr := runtime.Long(int32(raw)).WithEnumType("Mode", enumIdentity)
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if err := enumArray.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatalf("initialize Enum array(%d): %v", index, err)
		}
	}
	udtStorage := &hostArrayLifecycleTestReference{
		identity: "host-typed-array-multi-rollback-udt",
		value: udtArray,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: udtDefault.Clone(),
			ElementTypeIdentity: udtIdentity,
			Bounds: append([]runtime.ArrayBound(nil), originalBounds...),
		},
	}
	enumStorage := &hostArrayLifecycleTestReference{
		identity: "host-typed-array-multi-rollback-enum",
		value: enumArray,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: enumDefault.Clone(),
			ElementTypeIdentity: enumIdentity,
			Bounds: append([]runtime.ArrayBound(nil), originalBounds...),
		},
		failAfterWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostTypedArrayMultiStorageRollback", "ResizeBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: udtStorage},
		{Value: runtime.Empty(), Reference: enumStorage},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("typed multi-storage write error = %v, want second Host write failure after mutation", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || writeFailure.InputIndex != 2 ||
		writeFailure.StorageMayBeInconsistent() || len(writeFailure.RollbackErrors) != 0 {
		t.Fatalf("typed multi-storage failure = %#v, want input 2 failure and complete reverse rollback", writeFailure)
	}
	if udtStorage.reads != 1 || udtStorage.writes != 2 || enumStorage.reads != 1 || enumStorage.writes != 2 {
		t.Fatalf("Host lifecycle UDT=%d/%d Enum=%d/%d; want one read and commit+rollback per storage",
			udtStorage.reads, udtStorage.writes, enumStorage.reads, enumStorage.writes)
	}
	for _, item := range []struct {
		name string
		ref *hostArrayLifecycleTestReference
		defaultValue runtime.Variant
		identity string
	}{
		{name: "UDT", ref: udtStorage, defaultValue: udtDefault, identity: udtIdentity},
		{name: "Enum", ref: enumStorage, defaultValue: enumDefault, identity: enumIdentity},
	} {
		gotBounds, boundsErr := item.ref.value.ArrayBounds()
		if boundsErr != nil || !equalHostArrayBounds(gotBounds, originalBounds) ||
			!equalHostArrayBounds(item.ref.metadata.Bounds, originalBounds) {
			t.Fatalf("%s bounds after reverse rollback = %#v / %#v (%v), want %#v",
				item.name, gotBounds, item.ref.metadata.Bounds, boundsErr, originalBounds)
		}
		if !equalHostArrayElementDeclaration(item.defaultValue, item.ref.metadata.ElementDefault) ||
			item.ref.metadata.ElementTypeIdentity != item.identity {
			t.Fatalf("%s metadata after reverse rollback = %#v, want original declaration identity %q",
				item.name, item.ref.metadata, item.identity)
		}
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value, valueErr := udtStorage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, nameErr := value.UserDefinedTypeName()
		gotIdentity, identityErr := value.UserDefinedTypeIdentity()
		field, fieldErr := value.Field("Value")
		number, numberErr := field.Int64()
		if nameErr != nil || identityErr != nil || fieldErr != nil || numberErr != nil ||
			!strings.EqualFold(name, "Record") || gotIdentity != udtIdentity || number != want {
			t.Fatalf("UDT array(%d) after rollback = %q/%q (%v/%v), field %v (%v); want Record/%q Value=%d",
				index, name, gotIdentity, nameErr, identityErr, field, numberErr, udtIdentity, want)
		}
	}
	for index, want := range map[int64]int64{-1: 0, 0: 1, 1: 0} {
		value, valueErr := enumStorage.value.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		name, gotIdentity, annotated := value.EnumType()
		number, numberErr := value.Int64()
		if !annotated || name != "Mode" || gotIdentity != enumIdentity || numberErr != nil || number != want {
			t.Fatalf("Enum array(%d) after rollback = %v (%q/%q/%v), %v; want %d Mode/%q",
				index, value, name, gotIdentity, annotated, numberErr, want, enumIdentity)
		}
	}
}

func TestStandardModuleHostByRefArrayMultipleRollbackFailuresAreAggregatedInReverseOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayMultipleRollbackFailures",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeAll", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(0 To 2): ReDim Preserve second(0 To 2): ReDim Preserve third(0 To 2)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	newStorage := func(identity string, initial int64, failAfter map[int]bool) *hostArrayLifecycleTestReference {
		bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(int32(initial))); err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{1}, runtime.Long(int32(initial+1))); err != nil {
			t.Fatal(err)
		}
		return &hostArrayLifecycleTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds: append([]runtime.ArrayBound(nil), bounds...),
			},
			failAfterWrites: failAfter,
		}
	}
	first := newStorage("multi-rollback-first", 10, map[int]bool{2: true})
	second := newStorage("multi-rollback-second", 20, map[int]bool{2: true})
	third := newStorage("multi-rollback-third", 30, map[int]bool{1: true})
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayMultipleRollbackFailures", "ResizeAll", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Empty(), Reference: third},
	})
	if err == nil || !strings.Contains(err.Error(), "after mutation") {
		t.Fatalf("multi-array write error = %v, want injected third-storage write failure", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError", err)
	}
	if writeFailure.InputIndex != 3 || writeFailure.Cause == nil || !writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("primary failure = %#v, want input 3 and potentially inconsistent storage", writeFailure)
	}
	if len(writeFailure.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want failures for inputs 2 and 1", writeFailure.RollbackErrors)
	}
	if writeFailure.RollbackErrors[0].InputIndex != 2 || writeFailure.RollbackErrors[1].InputIndex != 1 {
		t.Fatalf("rollback error order = %#v, want reverse input order [2, 1]", writeFailure.RollbackErrors)
	}
	var rollbackFailure *HostArgumentRollbackError
	if !errors.As(err, &rollbackFailure) || rollbackFailure.InputIndex != 2 {
		t.Fatalf("first errors.As rollback failure = %#v, want input 2", rollbackFailure)
	}
	if first.reads != 1 || first.writes != 2 || second.reads != 1 || second.writes != 2 ||
		third.reads != 1 || third.writes != 2 {
		t.Fatalf("Host lifecycle first=%d/%d second=%d/%d third=%d/%d; want one read and two writes each",
			first.reads, first.writes, second.reads, second.writes, third.reads, third.writes)
	}
	if got, _ := first.value.ArrayBounds(); !equalHostArrayBounds(got, []runtime.ArrayBound{{Lower: 0, Upper: 1}}) {
		t.Fatalf("first bounds after rollback attempt = %#v", got)
	}
	if got, _ := second.value.ArrayBounds(); !equalHostArrayBounds(got, []runtime.ArrayBound{{Lower: 0, Upper: 1}}) {
		t.Fatalf("second bounds after rollback attempt = %#v", got)
	}
	if got, _ := third.value.ArrayBounds(); !equalHostArrayBounds(got, []runtime.ArrayBound{{Lower: 0, Upper: 1}}) {
		t.Fatalf("third bounds after rollback = %#v", got)
	}
	for _, item := range []struct {
		name string
		ref *hostArrayLifecycleTestReference
		original int64
	}{
		{name: "first", ref: first, original: 10},
		{name: "second", ref: second, original: 20},
		{name: "third", ref: third, original: 30},
	} {
		for offset, want := range []int64{item.original, item.original + 1} {
			got, readErr := item.ref.value.ArrayAt([]int64{int64(offset)})
			number, numberErr := got.Int64()
			if readErr != nil || numberErr != nil || number != want {
				t.Fatalf("%s array(%d) after rollback attempt = %v (%v/%v), want %d",
					item.name, offset, got, readErr, numberErr, want)
			}
		}
		if !equalHostArrayBounds(item.ref.metadata.Bounds, []runtime.ArrayBound{{Lower: 0, Upper: 1}}) {
			t.Fatalf("%s Host metadata bounds after rollback attempt = %#v", item.name, item.ref.metadata.Bounds)
		}
	}
}

// Even when a Host Write reports failure before mutating storage, the
// interpreter restores the failing stage as well as any earlier stages. This
// protects adapters whose failure point is not observable to the caller.
func TestStandardModuleHostByRefArrayPreMutationWriteFailureRestoresFailingStage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayPreMutationWriteFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = 99: values(1) = 101"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	for index, value := range map[int64]int64{0: 17, 1: 23} {
		if err := array.SetArrayAt([]int64{index}, runtime.Long(int32(value))); err != nil {
			t.Fatalf("initialize array(%d): %v", index, err)
		}
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-array-pre-mutation-failure",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: append([]runtime.ArrayBound(nil), bounds...),
		},
		failWrites: map[int]bool{1: true},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayPreMutationWriteFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err == nil || !strings.Contains(err.Error(), "injected Host array write failure") {
		t.Fatalf("Host write error = %v, want injected pre-mutation failure", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError", err)
	}
	if writeFailure.InputIndex != 1 || writeFailure.StorageMayBeInconsistent() || len(writeFailure.RollbackErrors) != 0 {
		t.Fatalf("write failure = %#v; want input 1 with successful restoration", writeFailure)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot, failed commit, and restoration", storage.reads, storage.writes)
	}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !equalHostArrayBounds(gotBounds, bounds) {
		t.Fatalf("Host bounds after restoration = %#v (%v), want %#v", gotBounds, err, bounds)
	}
	for index, want := range map[int64]int64{0: 17, 1: 23} {
		value, readErr := storage.value.ArrayAt([]int64{index})
		got, numberErr := value.Int64()
		if readErr != nil || numberErr != nil || got != want {
			t.Fatalf("Host array(%d) after restoration = %v (%v/%v), want %d", index, value, readErr, numberErr, want)
		}
	}
}

// Metadata preflight is deliberately read-free, so the staging snapshot must
// verify that the subsequently read Host value still matches that contract.
// A mismatch is rejected before procedure execution and never written back.
func TestStandardModuleHostArrayReadSnapshotMustMatchMetadata(t *testing.T) {
	cases := []struct {
		name string
		metadataBounds []runtime.ArrayBound
		actualBounds []runtime.ArrayBound
		metadataDefault runtime.Variant
		actualDefault runtime.Variant
		wantError string
	}{
		{
			name: "bounds changed after metadata snapshot",
			metadataBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			actualBounds: []runtime.ArrayBound{{Lower: 0, Upper: 2}},
			metadataDefault: runtime.Long(0),
			actualDefault: runtime.Long(0),
			wantError: "VBA array value bounds do not match metadata",
		},
		{
			name: "element declaration changed after metadata snapshot",
			metadataBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			actualBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			metadataDefault: runtime.Long(0),
			actualDefault: runtime.Double(0),
			wantError: "VBA array element declaration does not match metadata",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "HostArrayReadSnapshotMismatch",
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
						{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					}, nil, "values(0) = 99"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			array, err := runtime.ArrayWithBounds(tc.actualBounds, tc.actualDefault)
			if err != nil {
				t.Fatal(err)
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "host-array-read-snapshot-mismatch",
				value: array,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: tc.metadataDefault,
					Bounds: append([]runtime.ArrayBound(nil), tc.metadataBounds...),
				},
			}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayReadSnapshotMismatch", "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: storage},
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("Host snapshot mismatch error = %v, want %q", err, tc.wantError)
			}
			if storage.reads != 1 || storage.writes != 0 {
				t.Fatalf("Host reads/writes = %d/%d, want one snapshot read and no write", storage.reads, storage.writes)
			}
		})
	}
}


func TestStandardModuleHostByRefArrayReadRejectsEnumIdentityDriftBeforeProcedureBody(t *testing.T) {
	metadataDefault, err := runtime.Long(0).WithEnumType("Mode", "ProjectA.Mode")
	if err != nil {
		t.Fatal(err)
	}
	actualDefault, err := runtime.Long(0).WithEnumType("Mode", "ProjectB.Mode")
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayEnumReadSnapshotMismatch",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, actualDefault)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, actualDefault); err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-array-enum-read-snapshot-mismatch",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: metadataDefault,
			ElementTypeIdentity: "ProjectA.Mode",
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayEnumReadSnapshotMismatch", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err == nil || !strings.Contains(err.Error(), "VBA array element declaration does not match metadata") {
		t.Fatalf("Host Enum identity drift error = %v", err)
	}
	if storage.reads != 1 || storage.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot read and no write", storage.reads, storage.writes)
	}
	got, err := storage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if _, identity, ok := got.EnumType(); !ok || identity != "ProjectB.Mode" {
		t.Fatalf("Host array element identity after rejected call = %q, %v; want ProjectB.Mode", identity, ok)
	}
}


// Identity-less Host references must not be grouped under the empty identity
// sentinel. Each supplied location receives its own stage and write-back.
func TestStandardModuleHostByRefIdentitylessArraysKeepIndependentStages(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "IdentitylessHostArrays",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = first(0) + 1: second(0) = second(0) + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	firstValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	secondValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	first := &hostArrayLifecycleTestReference{
		value: firstValue,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	second := &hostArrayLifecycleTestReference{
		value: secondValue,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("IdentitylessHostArrays", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke with identity-less Host arrays: %v", err)
	}
	for name, reference := range map[string]*hostArrayLifecycleTestReference{"first": first, "second": second} {
		if reference.reads != 1 || reference.writes != 1 {
			t.Errorf("%s Host reads/writes = %d/%d, want 1/1", name, reference.reads, reference.writes)
		}
	}
	for _, tc := range []struct {
		name      string
		reference *hostArrayLifecycleTestReference
		want      int64
	}{{"first", first, 1}, {"second", second, 2}} {
		got, getErr := tc.reference.value.ArrayAt([]int64{0})
		if getErr != nil {
			t.Fatalf("%s array read: %v", tc.name, getErr)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != tc.want {
			t.Errorf("%s array value = %v, %v; want %d", tc.name, got, numberErr, tc.want)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
}


// A successful ReDim Preserve write-back must publish matching metadata for
// the next invocation, not just return a correctly shaped Variant to this call.
func TestStandardModuleHostByRefArrayReDimPreserveMetadataIsReusableNextInvocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: "HostArrayReDimAcrossCalls",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
			procedure("MutateNewBound", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "values(3) = values(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-array-redim-across-calls",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	argument := func() []HostCallArgument {
		return []HostCallArgument{{Value: runtime.Empty(), Reference: storage}}
	}
	if _, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayReDimAcrossCalls", "Resize", argument()); err != nil {
		t.Fatalf("first invocation (ReDim Preserve): %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if !equalHostArrayBounds(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("metadata after resize = %#v, want %#v", storage.metadata.Bounds, wantBounds)
	}
	if _, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayReDimAcrossCalls", "MutateNewBound", argument()); err != nil {
		t.Fatalf("second invocation using newly allocated bound: %v", err)
	}
	if storage.reads != 2 || storage.writes != 2 {
		t.Fatalf("cross-call Host reads/writes = %d/%d, want 2/2", storage.reads, storage.writes)
	}
	got, err := storage.value.ArrayAt([]int64{3})
	if err != nil {
		t.Fatalf("read newly allocated element after second invocation: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 45 {
		t.Fatalf("newly allocated element after second invocation = %v, %v; want 45", got, numberErr)
	}
	if !equalHostArrayBounds(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("metadata after second invocation = %#v, want %#v", storage.metadata.Bounds, wantBounds)
	}
}


// Generic ByRef identity aliases staging, but does not implicitly opt into
// sharing ArrayMetadata snapshots across distinct wrappers.
func TestStandardModuleHostByRefArrayAliasesWithoutStorageOptInSampleMetadataIndependently(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayAliasWithoutMetadataOptIn",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = first(0) + 1: second(1) = second(1) + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "host-array-shared-without-metadata-opt-in",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	first := &hostArrayAliasMetadataReference{storage: storage, identity: storage.identity, metadata: storage.metadata.Clone()}
	second := &hostArrayAliasMetadataReference{storage: storage, identity: storage.identity, metadata: storage.metadata.Clone()}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayAliasWithoutMetadataOptIn", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host arrays without metadata opt-in: %v", err)
	}
	if first.metadataReads != 1 || second.metadataReads != 1 {
		t.Fatalf("metadata samples = %d/%d, want independent sample from each wrapper", first.metadataReads, second.metadataReads)
	}
	if first.identityCallsAtMetadataRead != 1 || second.identityCallsAtMetadataRead != 1 {
		t.Fatalf("ByRef identity calls observed at metadata sampling = %d/%d, want identity captured before each metadata read", first.identityCallsAtMetadataRead, second.identityCallsAtMetadataRead)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("identity calls = %d/%d, want one per wrapper", first.identityCalls, second.identityCalls)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("shared storage reads/writes = %d/%d, want one staged read and one write", storage.reads, storage.writes)
	}
	for index, want := range map[int64]int64{0: 1, 1: 2} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read shared Host array(%d): %v", index, getErr)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != want {
			t.Fatalf("shared Host array(%d) = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	if len(updated) != 2 || updated[0].Value.Kind() != runtime.ArrayKind || updated[1].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated aliased arguments = %#v; want two array values", updated)
	}
}


type hostScalarAliasTestReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
}

func (r *hostScalarAliasTestReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *hostScalarAliasTestReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}
func (r *hostScalarAliasTestReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// A scalar and an array cannot be aliases of one Host storage slot even when
// an adapter accidentally assigns them the same generic ByRef identity.
func TestStandardModuleHostByRefScalarArrayIdentityCollisionRejectsBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostScalarArrayIdentityCollision",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "scalar = scalar + 1: values(0) = values(0) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(10))
	if err != nil {
		t.Fatal(err)
	}
	identity := "accidental-scalar-array-identity-collision"
	scalar := &hostScalarAliasTestReference{identity: identity, value: runtime.Long(5)}
	arrayRef := &hostArrayLifecycleTestReference{
		identity: identity,
		value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostScalarArrayIdentityCollision", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: scalar},
		{Value: runtime.Empty(), Reference: arrayRef},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible scalar/array views") {
		t.Fatalf("invoke error = %v, want incompatible scalar/array alias declaration", err)
	}
	if scalar.reads != 0 || scalar.writes != 0 || arrayRef.reads != 0 || arrayRef.writes != 0 {
		t.Fatalf("Host scalar reads/writes=%d/%d, array reads/writes=%d/%d; want no Host access before alias rejection",
			scalar.reads, scalar.writes, arrayRef.reads, arrayRef.writes)
	}
}


// Module variables must be visible while evaluating an omitted Optional
// default, even when the caller has a same-named root variable.
func TestStandardProcedureOptionalDefaultUsesDeclaringModuleVariableScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "OptionalDefaultOwnerModule",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: &ast.TypeReference{Name: "Long"},
			}}},
			procedure("SetSeed", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"},
			}}, nil, "seed = value"),
			procedure("ReadSeed", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"}, "ReadSeed = seed"),
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "fallback", Passing: ast.ByVal, Optional: true,
				Default: parseExpressionForContext("seed + 2"),
				Type: &ast.TypeReference{Name: "Long"},
			}}, &ast.TypeReference{Name: "Long"}, "DefaultValue = fallback"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("SetSeed 40")); err != nil {
		t.Fatalf("initialize declaring module variable: %v", err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("DefaultValue()"))
	if err != nil {
		t.Fatalf("invoke standard procedure with omitted Optional: %v", err)
	}
	if got, convErr := result.Int64(); convErr != nil || got != 42 {
		t.Fatalf("Optional default = %v, %v; want 42 from declaring module seed", result, convErr)
	}

	callerSeed, err := ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed = %v, %v; want 7 after owner-scope evaluation", callerSeed, convErr)
	}
	moduleSeed, err := ctx.Evaluate(parseExpressionForContext("ReadSeed()"))
	if err != nil {
		t.Fatalf("read declaring module variable after invocation: %v", err)
	}
	if got, convErr := moduleSeed.Int64(); convErr != nil || got != 40 {
		t.Fatalf("declaring module seed = %v, %v; want 40", moduleSeed, convErr)
	}
}


// A failing default expression must not leave the evaluator switched into
// the declaring module's environment.
func TestStandardProcedureOptionalDefaultErrorRestoresCallerScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "OptionalDefaultErrorOwner",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "fallback", Passing: ast.ByVal, Optional: true,
				Default: parseExpressionForContext("missingName + 2"),
				Type: &ast.TypeReference{Name: "Long"},
			}}, &ast.TypeReference{Name: "Long"}, "DefaultValue = fallback"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	callerVariables := ctx.Variables
	callerModule := ctx.currentModule

	if _, err := ctx.Evaluate(parseExpressionForContext("DefaultValue()")); err == nil {
		t.Fatal("expected the unresolved identifier in the Optional default to fail")
	}
	if ctx.Variables != callerVariables {
		t.Fatal("failed Optional default evaluation did not restore caller Variables")
	}
	if ctx.currentModule != callerModule {
		t.Fatal("failed Optional default evaluation did not restore caller currentModule")
	}
	seed, err := ctx.Evaluate(parseExpressionForContext("seed"))
	if err != nil {
		t.Fatalf("resolve caller variable after failed call: %v", err)
	}
	if got, convErr := seed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after failed call = %v, %v; want 7", seed, convErr)
	}
}


// A nested call made by an Optional default must not replace the declaration
// module used by the remaining part of that default expression.
func TestStandardProcedureOptionalDefaultRestoresOwnerAfterNestedModuleCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	owner := &ast.Module{
		Name: "OptionalDefaultOwnerAfterNestedCall",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: &ast.TypeReference{Name: "Long"},
			}}},
			procedure("SetSeed", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"},
			}}, nil, "seed = value"),
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "fallback", Passing: ast.ByVal, Optional: true,
				Default: parseExpressionForContext("NestedDefaults.ReadSeed() + seed"),
				Type: &ast.TypeReference{Name: "Long"},
			}}, &ast.TypeReference{Name: "Long"}, "DefaultValue = fallback"),
		},
	}
	nested := &ast.Module{
		Name: "NestedDefaults",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: &ast.TypeReference{Name: "Long"},
			}}},
			procedure("SetSeed", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"},
			}}, nil, "seed = value"),
			procedure("ReadSeed", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"}, "ReadSeed = seed"),
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatalf("register owner module: %v", err)
	}
	if err := ctx.RegisterModule(nested); err != nil {
		t.Fatalf("register nested module: %v", err)
	}
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("OptionalDefaultOwnerAfterNestedCall.SetSeed 40")); err != nil {
		t.Fatalf("initialize owner module seed: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("NestedDefaults.SetSeed 2")); err != nil {
		t.Fatalf("initialize nested module seed: %v", err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("OptionalDefaultOwnerAfterNestedCall.DefaultValue()"))
	if err != nil {
		t.Fatalf("evaluate Optional default with nested module call: %v", err)
	}
	if got, convErr := runtime.Convert(result, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := got.Int64(); number != 42 {
		t.Fatalf("Optional default result = %v, want 42 (nested module value 2 + owner module value 40)", result)
	}
	callerSeed, err := ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after nested default = %v, %v; want 7", callerSeed, convErr)
	}
	ownerSeed, err := ctx.Evaluate(parseExpressionForContext("OptionalDefaultOwnerAfterNestedCall.DefaultValue(0)"))
	if err != nil {
		t.Fatalf("explicit Optional call after nested default: %v", err)
	}
	if got, convErr := ownerSeed.Int64(); convErr != nil || got != 0 {
		t.Fatalf("explicit Optional argument = %v, %v; want 0", ownerSeed, convErr)
	}
}

// Source: internal/interpreter/standard_procedure_byref_alias_lifecycle_test.go
// Erase through one ByRef alias must update the shared caller cell. A later
// ReDim through the other alias must allocate the same logical array again.
func TestStandardProcedureAliasedByRefArrayEraseAndReallocate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseAndGrowAliases",
				Parameters: []*ast.Parameter{
					{
						Name: "first",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
					{
						Name: "second",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
				},
				Body: parseStatementsForContext(
					"Erase first\n" +
						"ReDim second(3 To 4)\n" +
						"second(3) = 31\n" +
						"second(4) = 47",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\n" +
			"ReDim values(0 To 1)\n" +
			"values(0) = 10\n" +
			"values(1) = 20",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("EraseAndGrowAliases values, values")); err != nil {
		t.Fatalf("invoke procedure with aliased ByRef arrays: %v", err)
	}

	for expression, want := range map[string]int64{
		"LBound(values)": 3,
		"UBound(values)": 4,
		"values(3)":      31,
		"values(4)":      47,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased Erase/ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after Erase through one alias and ReDim through the other", expression, got, numberErr, want)
		}
	}
}


// Aliased array references must remain aliases when both are forwarded through
// another ByRef procedure frame before Erase and reallocation occur.
func TestStandardProcedureForwardedAliasedByRefArrayEraseAndReallocate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardForwardedAliasedByRefArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseAndGrow",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("Erase first\nReDim second(2 To 3)\nsecond(2) = 23\nsecond(3) = 37"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("EraseAndGrow left, right"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 9")); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAliases values, values")); err != nil {
		t.Fatalf("forward aliased ByRef arrays: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": 2,
		"UBound(values)": 3,
		"values(2)":      23,
		"values(3)":      37,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after forwarded aliased Erase/ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after forwarding aliased array references", expression, got, numberErr, want)
		}
	}
}


// Mutations made through aliased ByRef array parameters before a subscript
// error must remain visible when the caller handles the error with Resume Next.
func TestStandardProcedureAliasedByRefArrayMutationSurvivesHandledError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrayHandledError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAliasesThenFail",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 5\n" +
						"ReDim Preserve first(0 To 2)\n" +
						"second(2) = 32\n" +
						"second(3) = 99",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateAliasesThenFail values, values\n" +
			"values(0) = values(0) + 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle aliased callee subscript error: %v", err)
	}

	for expression, want := range map[string]int64{
		"values(0)":   16,
		"values(2)":   32,
		"UBound(values)": 2,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after handled aliased-array error: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after handled aliased-array error", expression, got, numberErr, want)
		}
	}
	assertErrMetadata(t, ctx, 9, "Subscript out of range", "MutateAliasesThenFail")
	assertProcedureFrameRestored(t, ctx)
}


// Variant parameters can carry dynamic arrays too. Passing the same Variant
// cell ByRef twice must preserve the shared array value and element updates.
func TestStandardProcedureAliasedByRefVariantArrayParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefVariantArrays",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateVariantAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 1\n" +
						"second(1) = second(1) + 2",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim payload As Variant\npayload = Array(10, 20)")); err != nil {
		t.Fatalf("initialize Variant array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateVariantAliases payload, payload")); err != nil {
		t.Fatalf("invoke with aliased ByRef Variant arguments: %v", err)
	}
	for expression, want := range map[string]int64{
		"payload(0)": 11,
		"payload(1)": 22,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased Variant-array call: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after aliased ByRef Variant-array call", expression, got, numberErr, want)
		}
	}
}


// ByVal Variant array copies isolate value elements while retaining the
// identity of host objects stored inside the copied array.
func TestStandardProcedureByValVariantArrayPreservesObjectReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.Array([]runtime.Variant{runtime.Long(10), runtime.ObjectValue(counter)})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatalf("declare caller Variant array: %v", err)
	}
	module := &ast.Module{
		Name: "StandardByValVariantArrayObjectIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateVariantCopy",
				Parameters: []*ast.Parameter{
					{Name: "payload", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"payload(0) = payload(0) + 100\n" +
						"payload(1).Increment",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateVariantCopy payload")); err != nil {
		t.Fatalf("invoke ByVal Variant procedure: %v", err)
	}
	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	first, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := first.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("caller payload(0) = %v, %v; want 10 (ByVal value isolation)", first, numberErr)
	}
	second, err := got.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	object, err := second.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("ByVal array copy changed the host object reference identity")
	}
	if counter.calls != 1 {
		t.Fatalf("host object Increment calls = %d, want 1 (shared reference identity)", counter.calls)
	}
}

// Passing the same scalar cell through two ByRef parameters must preserve
// aliasing across an additional procedure frame. The second parameter reads
// the value written through the first parameter, not the call-time snapshot.
func TestStandardProcedureForwardedAliasedByRefScalarParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardForwardedAliasedByRefScalars",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("IncrementAliases left, right"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim value As Long\nvalue = 5\nForwardAliases value, value")); err != nil {
		t.Fatalf("invoke forwarded aliased ByRef scalars: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, err := got.Int64(); err != nil || number != 12 {
		t.Fatalf("value = %v, %v; want 12 after writes through the same forwarded cell", got, err)
	}
}

// Parenthesized arguments force a temporary ByVal copy even when the
// receiving parameter is declared ByRef. Mutating that temporary must not
// overwrite the caller's cell or break the other argument's live alias.
func TestStandardProcedureParenthesizedByRefArgumentIsIsolatedFromAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardParenthesizedByRefAliasIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateReferenceAndTemporary",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "copy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("target = target + 1\ncopy = copy + 10"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim value As Long\nvalue = 5\nMutateReferenceAndTemporary value, (value)")); err != nil {
		t.Fatalf("invoke ByRef with parenthesized temporary: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, err := got.Int64(); err != nil || number != 6 {
		t.Fatalf("value = %v, %v; want 6 (only the true ByRef argument writes back)", got, err)
	}
}

// Source: internal/interpreter/standard_procedure_byref_byval_test.go
func TestStandardProcedureByRefAliasesCallerVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefBinding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment counter")); err != nil {
		t.Fatalf("invoke ByRef procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 41 {
		t.Fatalf("counter = %v, %v; want 41 after ByRef procedure call", got, numberErr)
	}
}

func TestStandardProcedureByValReassignmentDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValBinding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("value = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Replace counter")); err != nil {
		t.Fatalf("invoke ByVal procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 40 {
		t.Fatalf("counter = %v, %v; want 40 because ByVal reassignment is local", got, numberErr)
	}
}


func TestStandardProcedureByRefArgumentsPreserveAliasing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefAliasing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("IncrementBoth counter, counter")); err != nil {
		t.Fatalf("invoke aliased ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("counter = %v, %v; want 12 because both ByRef parameters alias the same caller cell", got, numberErr)
	}
}


func TestStandardProcedureByRefRejectsNonVariableArguments(t *testing.T) {
	for _, call := range []string{"Increment 3", "Increment counter + 1"} {
		t.Run(call, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "RejectNonVariableByRef",
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure,
						Name: "Increment",
						Parameters: []*ast.Parameter{{
							Name: "value",
							Type: &ast.TypeReference{Name: "Long"},
							Passing: ast.ByRef,
						}},
						Body: parseStatementsForContext("value = value + 1"),
					},
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(call)); err == nil {
				t.Fatalf("%q unexpectedly satisfied a ByRef parameter", call)
			}
			got, err := ctx.Evaluate(parseExpressionForContext("counter"))
			if err != nil {
				t.Fatal(err)
			}
			if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
				t.Fatalf("counter = %v, %v; want unchanged 10 after rejected call", got, numberErr)
			}
		})
	}
}

func TestStandardProcedureNamedByRefArgumentWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardNamedByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment value:=counter")); err != nil {
		t.Fatalf("invoke named ByRef argument: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 21 {
		t.Fatalf("counter = %v, %v; want 21 after named ByRef write-back", got, numberErr)
	}
}


func TestStandardProcedureByRefBindingPreflightsAllArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "counter", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "label", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("counter = counter + 1\nlabel = label + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("label", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext("Mutate counter, label"))
	if err == nil {
		t.Fatal("expected second ByRef argument type mismatch")
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := counter.Int64(); valueErr != nil || value != 10 {
		t.Fatalf("counter = %v, %v; want 10 because binding failure must prevent procedure execution", counter, valueErr)
	}
	label, err := ctx.Evaluate(parseExpressionForContext("label"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := label.Text(); valueErr != nil || value != "not a Long" {
		t.Fatalf("label = %v, %v; want original string after rejected call", label, valueErr)
	}
}


// ByVal array parameters receive an independent array value. Mutating an
// element in the callee must not mutate the caller's dynamic array.
func TestStandardProcedureByValArrayMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Overwrite",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("values(0) = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Overwrite values")); err != nil {
		t.Fatalf("invoke ByVal array procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("caller values(0) = %v, %v; want 10 after callee mutation", got, numberErr)
	}
}


// ReDim on a ByVal dynamic-array parameter must replace only the callee's
// parameter storage; the caller retains both its original bounds and data.
func TestStandardProcedureByValArrayReDimDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValArrayReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Resize",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim values(0 To 1)\nvalues(0) = 99",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Resize values")); err != nil {
		t.Fatalf("invoke ByVal array procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("caller values(0) = %v, %v; want 10 after callee ReDim", got, numberErr)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil {
		t.Fatal(err)
	}
	if bound, boundErr := upper.Int64(); boundErr != nil || bound != 0 {
		t.Fatalf("caller UBound(values) = %v, %v; want 0 after callee ReDim", upper, boundErr)
	}
}


// ByRef dynamic-array parameters alias the caller's variable cell across nested
// procedure frames, so ReDim Preserve and Erase must update caller state.
func TestStandardProcedureByRefArrayReDimPreserveAndEraseWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefArrayLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Grow",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim Preserve values(0 To 2)\nvalues(2) = 30",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardGrow",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("Grow values"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Clear",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("Erase values"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardGrow values")); err != nil {
		t.Fatalf("invoke nested ByRef ReDim Preserve procedure: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 10,
		"values(2)": 30,
		"UBound(values)": 2,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after ByRef ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after ByRef ReDim", expression, got, numberErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Clear values")); err != nil {
		t.Fatalf("invoke ByRef Erase procedure: %v", err)
	}
	cleared, err := ctx.Resolve("values")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.IsArrayAllocated() {
		t.Fatal("caller dynamic array must be unallocated after Erase through ByRef")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim values(5 To 5)")); err != nil {
		t.Fatalf("caller ReDim after ByRef Erase: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 0 {
		t.Fatalf("new caller element = %v, %v; want 0 after ByRef Erase", value, numberErr)
	}
}


// Completed ByRef array writes and ReDim operations remain visible when the
// callee subsequently raises a subscript error handled by the caller.
func TestStandardProcedureByRefArrayMutationSurvivesHandledError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefArrayHandledError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenFail",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim Preserve values(0 To 2)\nvalues(0) = 10\nvalues(2) = 30\nvalues(3) = 40",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 1",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\nMutateThenFail values\nvalues(0) = values(0) + 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle callee subscript error: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 11,
		"values(2)": 30,
		"UBound(values)": 2,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after handled callee error: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after handled callee error", expression, got, numberErr, want)
		}
	}
	assertErrMetadata(t, ctx, 9, "Subscript out of range", "MutateThenFail")
	assertProcedureFrameRestored(t, ctx)
}


// Passing the same dynamic array to two ByRef parameters must preserve cell
// identity: writes and ReDim through either alias are visible through the other.
func TestStandardProcedureMultipleByRefParametersAliasSameArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrays",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAliases",
				Parameters: []*ast.Parameter{
					{
						Name: "first",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
					{
						Name: "second",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 1\n" +
						"second(0) = second(0) + 1\n" +
						"ReDim Preserve first(0 To 1)\n" +
						"second(1) = 77",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateAliases values, values")); err != nil {
		t.Fatalf("invoke procedure with aliased ByRef arguments: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 12,
		"values(1)": 77,
		"UBound(values)": 1,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased ByRef call: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d when both parameters alias one array", expression, got, numberErr, want)
		}
	}
}

// A Variant parameter can carry an array ByVal even though a typed array
// parameter cannot. The array's nested UDT payload must be copied recursively
// so field writes in the callee remain local to the parameter value.
func TestStandardProcedureByValVariantArrayDeepCopiesNestedUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValVariantUDTArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ChangeRecord",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Variant"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("values(0).Count = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve Record declaration identity")
	}
	hostObject := &struct{ marker string }{marker: "shared-host-identity"}
	record := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Count": runtime.Long(7),
		"Nested": runtime.UserDefinedValue("Details", map[string]runtime.Variant{
			"Label": runtime.String("caller"),
		}),
		"Host": runtime.ObjectValue(hostObject),
	})
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, record)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("values", array); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ChangeRecord values")); err != nil {
		t.Fatalf("invoke ByVal Variant array procedure: %v", err)
	}

	callerElement, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	count, err := callerElement.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 7 {
		t.Fatalf("caller UDT Count = %v, %v; want 7 after ByVal callee mutation", count, err)
	}
	nested, err := callerElement.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	label, err := nested.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := label.Text(); err != nil || got != "caller" {
		t.Fatalf("caller nested UDT Label = %q, %v; want caller", got, err)
	}
	hostValue, err := callerElement.Field("Host")
	if err != nil {
		t.Fatal(err)
	}
	gotHost, err := hostValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotHost != hostObject {
		t.Fatalf("caller Host object identity = %p, want original %p", gotHost, hostObject)
	}
}

// ReDim of an array carried by a Variant ByVal parameter must detach the
// callee's Variant storage from the caller before replacing its dimensions.
func TestStandardProcedureByValVariantArrayReDimIsLocal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValVariantArrayReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ResizeVariant",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Variant"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("ReDim values(0 To 1)\nvalues(0) = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(10),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("values", array); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ResizeVariant values")); err != nil {
		t.Fatalf("invoke ByVal Variant array ReDim: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 10 {
		t.Fatalf("caller values(0) = %v, %v; want 10", value, err)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := upper.Int64(); err != nil || got != 0 {
		t.Fatalf("caller UBound(values) = %v, %v; want 0", upper, err)
	}
}

// Replacing a ByVal Variant parameter with another array value must remain
// local to the callee, just like ReDim: the caller keeps its original array.
func TestStandardProcedureByValVariantArrayWholeAssignmentIsLocal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValVariantArrayAssignment",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceVariant",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Variant"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("values = replacement"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	original, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(10))
	if err != nil { t.Fatal(err) }
	replacement, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 5, Upper: 6}}, runtime.Long(90))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("values", original); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacement", replacement); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("ReplaceVariant values")); err != nil {
		t.Fatalf("invoke ByVal Variant whole-array assignment: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil { t.Fatal(err) }
	if got, err := first.Int64(); err != nil || got != 10 {
		t.Fatalf("caller values(0) = %v, %v; want original value 10", first, err)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil { t.Fatal(err) }
	if got, err := upper.Int64(); err != nil || got != 0 {
		t.Fatalf("caller UBound(values) = %v, %v; want original upper bound 0", upper, err)
	}
}


// An unallocated dynamic array has no runtime rank to compare yet. Passing it
// ByRef must allow the callee to establish its rank with ReDim and update the
// caller's original variable cell.
func TestStandardProcedureByRefCanAllocateUnallocatedDynamicArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefAllocateUnallocatedArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Allocate",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim values(5 To 6)\nvalues(5) = 31\nvalues(6) = 47",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long")); err != nil {
		t.Fatalf("declare unallocated caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Allocate values")); err != nil {
		t.Fatalf("pass unallocated dynamic array ByRef and allocate in callee: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": 5,
		"UBound(values)": 6,
		"values(5)": 31,
		"values(6)": 47,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after ByRef allocation: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after ByRef allocation", expression, got, numberErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim values(0 To 1, 0 To 1)")); err == nil {
		t.Fatal("successful ByRef allocation must establish the caller's one-dimensional rank")
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, numberErr := upper.Int64(); numberErr != nil || got != 6 {
		t.Fatalf("caller array changed after rejected rank change: UBound=%v, %v; want 6", upper, numberErr)
	}
}


// Nested ByRef forwarding must preserve the caller's unallocated array cell;
// the innermost procedure may allocate it and write data visible to the root.
func TestStandardProcedureNestedByRefForwardingAllocatesUnallocatedArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedByRefAllocateUnallocatedArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "AllocateInner",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("ReDim values(-2 To 0)\nvalues(-2) = 12\nvalues(0) = 34"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Forward",
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("AllocateInner items"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long")); err != nil {
		t.Fatalf("declare unallocated caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Forward values")); err != nil {
		t.Fatalf("forward unallocated array through nested ByRef parameters: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": -2,
		"UBound(values)": 0,
		"values(-2)": 12,
		"values(0)": 34,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after nested ByRef allocation: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after nested ByRef allocation", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Two ByRef parameters bound to the same unallocated array must remain aliases
// after one parameter allocates the shared cell.
func TestStandardProcedureAliasedByRefParametersAllocateUnallocatedArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "AliasedByRefAllocateUnallocatedArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "AllocateAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("ReDim first(3 To 4)\nfirst(3) = 18\nsecond(4) = 29"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long")); err != nil {
		t.Fatalf("declare unallocated caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("AllocateAliases values, values")); err != nil {
		t.Fatalf("invoke aliased ByRef parameters with unallocated array: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": 3,
		"UBound(values)": 4,
		"values(3)": 18,
		"values(4)": 29,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased ByRef allocation: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after aliased ByRef allocation", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


func TestStandardProcedureByRefBindingFailureDoesNotPoisonNextCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefBindingRecovery",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("invalid", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Mutate counter, invalid")); err == nil {
		t.Fatal("expected invalid second ByRef argument to reject the call")
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)

	if err := ctx.Execute(parseStatementsForContext("Mutate counter, counter")); err != nil {
		t.Fatalf("valid call after rejected binding: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("counter = %v, %v; want 12 after successful call following binding failure", got, numberErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// Two ByRef aliases and one ByVal snapshot may all receive the same array.
// Writes through either alias must reach the caller, while writes through the
// ByVal parameter remain confined to its independent array value.
func TestStandardProcedureMixedByRefAliasesAndByValArraySnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MixedByRefAliasesAndByValArraySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 1\n" +
						"second(1) = second(1) + 2\n" +
						"snapshot(0) = snapshot(0) + 100\n" +
						"snapshot(1) = snapshot(1) + 200",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\n" +
			"ReDim values(0 To 1)\n" +
			"values(0) = 10\n" +
			"values(1) = 20",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Mutate values, values, values")); err != nil {
		t.Fatalf("invoke with two ByRef aliases and one ByVal snapshot: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 11,
		"values(1)": 22,
		"LBound(values)": 0,
		"UBound(values)": 1,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after mixed parameter call: %v", expression, err)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after ByRef aliases and isolated ByVal snapshot", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// Mixed ByRef/ByVal identity must survive an intermediate forwarding frame:
// the two ByRef parameters still alias the root array, and the ByVal snapshot
// remains detached when passed to the innermost procedure.
func TestStandardProcedureForwardedMixedByRefAliasesAndByValArraySnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardedMixedByRefAliasesAndByValArraySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateInner",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "copy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext(
					"left(0) = left(0) + 3\n" +
						"right(1) = right(1) + 4\n" +
						"copy(0) = copy(0) + 300",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Forward",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("MutateInner first, second, snapshot"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\n" +
			"ReDim values(0 To 1)\n" +
			"values(0) = 10\n" +
			"values(1) = 20",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Forward values, values, values")); err != nil {
		t.Fatalf("forward mixed parameter identities: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 13,
		"values(1)": 24,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after forwarded mixed call: %v", expression, err)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after forwarded mixed parameter call", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/standard_procedure_mixed_byval_byref_object_test.go
// Passing the same object variable as both ByVal and ByRef must create two
// different parameter-storage contracts: rebinding the ByVal slot is local,
// while the ByRef slot remains an alias to the caller's variable.
func TestStandardProcedureMixedByValByRefObjectArgumentsKeepSlotsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "MixedPassingObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
		},
	}
	module := &ast.Module{
		Name: "MixedObjectArgumentHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReleaseLocalAndMutateAlias",
				Parameters: []*ast.Parameter{
					{
						Name: "localCopy",
						Type: &ast.TypeReference{Name: "Object", IsObject: true},
						Passing: ast.ByVal,
					},
					{
						Name: "callerAlias",
						Type: &ast.TypeReference{Name: "Object", IsObject: true},
						Passing: ast.ByRef,
					},
				},
				Body: parseStatementsForContext(
					"Set localCopy = Nothing: callerAlias.Value = callerAlias.Value + 1",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Set target = New MixedPassingObject\n" +
			"target.Value = 70",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"ReleaseLocalAndMutateAlias target, target",
	)); err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef procedure: %v", err)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; ByVal rebinding leaked into caller", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object member: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 71 {
		t.Fatalf("caller target.Value = %v, %v; want 71 after mutation through the ByRef alias", value, numberErr)
	}
}
