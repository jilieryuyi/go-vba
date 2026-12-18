package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestProcedureArgumentExpressionsEvaluateInSourceOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
		procedure("Combine", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "second", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		}, &ast.TypeReference{Name: "Long"}, "Combine = first * 10 + second"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("Combine(second:=NextValue(), first:=NextValue())"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 21 {
		t.Fatalf("named argument result = %d, want 21 (source-order evaluation, parameter-order binding)", got)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	converted, err = runtime.Convert(sequence, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 2 {
		t.Fatalf("argument side effects = %d, want 2", got)
	}
}

func TestInvalidProcedureArgumentShapeDoesNotEvaluateEarlierArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
		procedure("Accept", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "second", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0"), Type: &ast.TypeReference{Name: "Long"}},
		}, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, expression := range []string{
		"Accept(NextValue(), unknown:=1)",
		"Accept(first:=1, NextValue())",
		"Accept(first:=1, FIRST:=2)",
	} {
		t.Run(expression, func(t *testing.T) {
			if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
				t.Fatalf("%s: expected argument binding error", expression)
			}
			value, err := ctx.Resolve("sequence")
			if err != nil {
				t.Fatal(err)
			}
			converted, err := runtime.Convert(value, runtime.LongKind)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := converted.Int64(); got != 0 {
				t.Fatalf("%s evaluated an earlier argument: sequence = %d, want 0", expression, got)
			}
		})
	}
}


func TestMissingRequiredParameterDoesNotEvaluateSuppliedArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
		procedure("RequirePair", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "second", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("RequirePair(NextValue())"))
	if err == nil {
		t.Fatal("expected missing required parameter error")
	}
	if !errors.Is(err, runtime.ErrArgumentNotOptional) {
		t.Fatalf("error = %v, want ErrArgumentNotOptional", err)
	}
	value, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("supplied argument ran before required-parameter preflight: sequence = %d, want 0", got)
	}
}

func TestPlannedArgumentExecutionRejectsStalePositionsBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "second", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
	}
	supplied := []*ast.Argument{
		{Value: parseExpressionForContext("NextValue()")},
		{Value: parseExpressionForContext("NextValue()")},
	}
	// The syntactic call is positional, so the only valid plan is [0, 1].
	// Swapping slots must be rejected before either expression runs.
	_, err := bindPlannedProcedureArguments(ctx, parameters, supplied, []int{1, 0}, -1, "Pair",
		nil, nil, nil, nil)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	value, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("stale plan evaluated argument expressions: sequence = %d, want 0", got)
	}
}

func TestPlannedArgumentExecutionRejectsInvalidParamArrayContractBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	parameters := []*ast.Parameter{
		{Name: "head", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("1")}}
	_, err := bindPlannedProcedureArguments(ctx, parameters, supplied, []int{0}, -1, "Collect",
		nil, nil, nil, nil)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestPlannedArgumentExecutionRevalidatesSharedDeclarationContractBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	parameters := []*ast.Parameter{
		{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "VALUE", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("NextValue()")}}
	_, err := bindPlannedProcedureArguments(ctx, parameters, supplied, []int{0}, -1, "Malformed",
		nil, nil, nil, nil)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument for duplicate declaration names", err)
	}
	value, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("malformed declaration evaluated argument expression: sequence = %d, want 0", got)
	}
}

func TestPlannedArgumentExecutionRejectsParamArrayIndexDrift(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	parameters := []*ast.Parameter{
		{Name: "head", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("1")}}
	_, err := bindPlannedProcedureArguments(ctx, parameters, supplied, []int{0}, -1, "Collect",
		nil, nil, nil, nil)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument for ParamArray index drift", err)
	}
}


func TestProcedureArgumentBindingSupportsPositionalThenNamedAndOmittedOptional(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
		procedure("Combine", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "second", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("10"), Type: &ast.TypeReference{Name: "Long"}},
		}, &ast.TypeReference{Name: "Long"}, "Combine = first * 100 + second"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("Combine(NextValue(), second:=NextValue())"))
	if err != nil {
		t.Fatalf("positional-then-named call: %v", err)
	}
	converted, err := runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 102 {
		t.Fatalf("mixed call result = %d, want 102", got)
	}

	value, err = ctx.Evaluate(parseExpressionForContext("Combine(NextValue())"))
	if err != nil {
		t.Fatalf("call with omitted Optional default: %v", err)
	}
	converted, err = runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 310 {
		t.Fatalf("omitted Optional result = %d, want 310", got)
	}

	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	converted, err = runtime.Convert(sequence, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 3 {
		t.Fatalf("argument expressions evaluated %d times, want 3", got)
	}
}

func TestMutatedInvalidParameterModeIsRejectedBeforeArgumentEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	next := procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
		"sequence = sequence + 1\nNextValue = sequence")
	accept := procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
		Name: "values", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
	}}, nil, "")
	module := &ast.Module{Declarations: []ast.Declaration{next, accept}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	// Simulate a stale/mutated declaration after registration. The call planner
	// must re-validate the signature before evaluating any argument.
	accept.Parameters[0].Passing = ast.PassingMode(99)
	if _, err := ctx.Evaluate(parseExpressionForContext("Accept(NextValue())")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("call error = %v, want ErrUnsupportedArgument", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("argument side effect ran before invalid signature was rejected: sequence = %d, want 0", got)
	}
}


func TestTypedNumericByValAndOptionalParameterCellsUseLetCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("AssignRequired", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Type: longType},
		}, nil, "value = 2.5\nobserved = value"),
		procedure("AssignOptional", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("1.5"), Type: longType},
		}, nil, "value = 3.5\nobserved = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("AssignRequired(1)")); err != nil {
		t.Fatalf("call required ByVal procedure: %v", err)
	}
	value, err := ctx.Resolve("observed")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("required ByVal assignment result = %v, %v; want 2", value, valueErr)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("AssignOptional()")); err != nil {
		t.Fatalf("call omitted Optional ByVal procedure: %v", err)
	}
	value, err = ctx.Resolve("observed")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 4 {
		t.Fatalf("Optional ByVal assignment result = %v, %v; want 4", value, valueErr)
	}
}
