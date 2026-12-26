package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/argument_binding_integration_test.go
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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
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

// Source: internal/interpreter/argument_binding_order_test.go
func TestSourceAndHostCallsShareArgumentOrderingRules(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal},
		{Name: "second", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	tests := []struct {
		name string
		source []*ast.Argument
		host []*ast.Argument
		wantErr error
	}{
		{
			name: "positional then named is accepted",
			source: []*ast.Argument{{Value: parseExpressionForContext("1")}, {Name: "second", Value: parseExpressionForContext("2")}},
			host: []*ast.Argument{{Value: parseExpressionForContext("1")}, {Name: "second", Value: parseExpressionForContext("2")}},
		},
		{
			name: "named argument whitespace is normalized",
			source: []*ast.Argument{{Value: parseExpressionForContext("1")}, {Name: " second ", Value: parseExpressionForContext("2")}},
			host: []*ast.Argument{{Value: parseExpressionForContext("1")}, {Name: " second ", Value: parseExpressionForContext("2")}},
		},
		{
			name: "positional after named is rejected",
			source: []*ast.Argument{{Name: "first", Value: parseExpressionForContext("1")}, {Value: parseExpressionForContext("2")}},
			host: []*ast.Argument{{Name: "first", Value: parseExpressionForContext("1")}, {Value: parseExpressionForContext("2")}},
			wantErr: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "duplicate names are case insensitive",
			source: []*ast.Argument{{Name: "first", Value: parseExpressionForContext("1")}, {Name: " FIRST ", Value: parseExpressionForContext("2")}},
			host: []*ast.Argument{{Name: "first", Value: parseExpressionForContext("1")}, {Name: " FIRST ", Value: parseExpressionForContext("2")}},
			wantErr: runtime.ErrWrongNumberOfArguments,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, sourceErr := planProcedureArgumentPositions(parameters, tc.source, -1, "Example")
			hostErr := validateHostCallArgumentShape(tc.host)
			if tc.wantErr == nil {
				if sourceErr != nil || hostErr != nil {
					t.Fatalf("valid ordering rejected: source=%v host=%v", sourceErr, hostErr)
				}
				return
			}
			if !errors.Is(sourceErr, tc.wantErr) || !errors.Is(hostErr, tc.wantErr) {
				t.Fatalf("ordering errors = source:%v host:%v; both should wrap %v", sourceErr, hostErr, tc.wantErr)
			}
		})
	}
}

func TestSharedArgumentOrderingRejectsMissingHostAndSourceValues(t *testing.T) {
	if err := validateHostCallArgumentShape([]*ast.Argument{nil}); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("nil Host argument error = %v, want ErrUnsupportedArgument", err)
	}
	_, err := planProcedureArgumentPositions(nil, []*ast.Argument{{}}, -1, "Empty")
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("empty source argument error = %v, want ErrUnsupportedArgument", err)
	}
}

// Source: internal/interpreter/argument_binding_plan_test.go
func TestPlanProcedureArgumentPositions(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "left", Passing: ast.ByVal},
		{Name: "right", Passing: ast.ByVal},
	}
	tests := []struct {
		name string
		args []*ast.Argument
		want []int
		wantErr error
	}{
		{
			name: "mixed positional and named",
			args: []*ast.Argument{
				{Value: parseExpressionForContext("1")},
				{Name: "right", Value: parseExpressionForContext("2")},
			},
			want: []int{0, 1},
		},
		{
			name: "case insensitive named",
			args: []*ast.Argument{
				{Name: "RIGHT", Value: parseExpressionForContext("2")},
				{Name: "left", Value: parseExpressionForContext("1")},
			},
			want: []int{1, 0},
		},
		{
			name: "duplicate named argument",
			args: []*ast.Argument{
				{Name: "left", Value: parseExpressionForContext("1")},
				{Name: "LEFT", Value: parseExpressionForContext("2")},
			},
			wantErr: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "unknown named argument",
			args: []*ast.Argument{
				{Name: "missing", Value: parseExpressionForContext("1")},
			},
			wantErr: runtime.ErrNamedArgumentNotFound,
		},
		{
			name: "positional after named",
			args: []*ast.Argument{
				{Name: "left", Value: parseExpressionForContext("1")},
				{Value: parseExpressionForContext("2")},
			},
			wantErr: runtime.ErrWrongNumberOfArguments,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := planProcedureArgumentPositions(parameters, tc.args, -1, "Pair")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected planning error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("positions = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("positions = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestPlanProcedureArgumentPositionsParamArray(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "head", Passing: ast.ByVal},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant"}},
	}
	args := []*ast.Argument{
		{Value: parseExpressionForContext("1")},
		{Value: parseExpressionForContext("2")},
		{Value: parseExpressionForContext("3")},
	}
	got, err := planProcedureArgumentPositions(parameters, args, 1, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{0, -1, -1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("positions = %v, want %v", got, want)
		}
	}
	omitted := []*ast.Argument{
		{Value: parseExpressionForContext("1")},
		{Value: &ast.MissingExpression{}},
		{Value: parseExpressionForContext("3")},
	}
	got, err = planProcedureArgumentPositions(parameters, omitted, 1, "Collect")
	if err != nil {
		t.Fatalf("interior omitted ParamArray element rejected: %v", err)
	}
	wantOmitted := []int{0, omittedParamArrayArgumentPosition, -1}
	if len(got) != len(wantOmitted) {
		t.Fatalf("positions with omitted ParamArray element = %v, want %v", got, wantOmitted)
	}
	for i := range wantOmitted {
		if got[i] != wantOmitted[i] {
			t.Fatalf("positions with omitted ParamArray element = %v, want %v", got, wantOmitted)
		}
	}
	trailingMissing := []*ast.Argument{
		{Value: parseExpressionForContext("1")},
		{Value: &ast.MissingExpression{}},
	}
	if _, err := planProcedureArgumentPositions(parameters, trailingMissing, 1, "Collect"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("trailing Missing ParamArray element error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestPlanProcedureArgumentPositionsValidatesOptionalAndArrayRules(t *testing.T) {
	tests := []struct {
		name       string
		parameters []*ast.Parameter
		arguments  []*ast.Argument
		paramArray int
		wantErr    error
	}{
		{
			name: "omitted required parameter",
			parameters: []*ast.Parameter{{Name: "required", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			wantErr: runtime.ErrArgumentNotOptional,
			paramArray: -1,
		},
		{
			name: "missing placeholder requires optional variant",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			wantErr: runtime.ErrArgumentNotOptional,
			paramArray: -1,
		},
		{
			name: "missing optional variant is accepted",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			paramArray: -1,
		},
		{
			name: "missing optional typed parameter with default is accepted",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("7"), Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			paramArray: -1,
		},
		{
			name: "missing optional typed parameter without default is rejected",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			wantErr: runtime.ErrArgumentNotOptional,
			paramArray: -1,
		},
		{
			name:       "byval declared array is accepted before evaluation",
			parameters: []*ast.Parameter{{Name: "values", Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}}},
			arguments:  []*ast.Argument{{Value: parseExpressionForContext("1")}},
			paramArray: -1,
		},
		{
			name:       "byval array marker is accepted before evaluation",
			parameters: []*ast.Parameter{{Name: "values", Passing: ast.ByVal, IsArray: true}},
			arguments:  []*ast.Argument{{Value: parseExpressionForContext("1")}},
			paramArray: -1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := planProcedureArgumentPositions(tc.parameters, tc.arguments, tc.paramArray, "Validate")
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("planning error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && err != nil {
				t.Fatalf("unexpected planning error: %v", err)
			}
		})
	}
}

func TestPlanHostProcedureArgumentPositionsSharesProcedureRules(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "left", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "right", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	tests := []struct {
		name string
		inputs []hostArgumentBindingInput
		want []int
		wantErr error
	}{
		{name: "named fixed parameter rejected when ParamArray declared", inputs: []hostArgumentBindingInput{{}, {Name: "right"}}, wantErr: ErrUnsupportedArgument},
		{name: "multiple named fixed parameters rejected when ParamArray declared", inputs: []hostArgumentBindingInput{{Name: "RIGHT"}, {Name: "left"}}, wantErr: ErrUnsupportedArgument},
		{name: "variadic tail", inputs: []hostArgumentBindingInput{{}, {}, {}}, want: []int{0, 1, -1}},
		{name: "named optional variant rejected when ParamArray declared", inputs: []hostArgumentBindingInput{{}, {Name: "right", Missing: true}}, wantErr: ErrUnsupportedArgument},
		{name: "named optional reference rejected when ParamArray declared", inputs: []hostArgumentBindingInput{{}, {Name: "right", Missing: true, HasReference: true}}, wantErr: ErrUnsupportedArgument},
		{name: "trailing missing param array element", inputs: []hostArgumentBindingInput{{}, {}, {Missing: true}}, wantErr: ErrUnsupportedArgument},
		{name: "omitted param array element before supplied element", inputs: []hostArgumentBindingInput{{}, {}, {Missing: true}, {}}, want: []int{0, 1, -2, -1}},
		{name: "positional after named", inputs: []hostArgumentBindingInput{{Name: "left"}, {}}, wantErr: runtime.ErrWrongNumberOfArguments},
		{name: "unknown named rejected when ParamArray declared", inputs: []hostArgumentBindingInput{{Name: "unknown"}}, wantErr: ErrUnsupportedArgument},
		{name: "ParamArray cannot be named", inputs: []hostArgumentBindingInput{{}, {Name: "tail"}}, wantErr: ErrUnsupportedArgument},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := planHostProcedureArgumentPositions(parameters, tc.inputs, 2, "HostPlan")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("positions = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("positions = %v, want %v", got, tc.want)
				}
			}
		})
	}
}


func TestSourceAndHostArgumentPlanningStayInLockstep(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "optional", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	tests := []struct {
		name string
		inputs []hostArgumentBindingInput
		want []int
		wantErr error
	}{
		{name: "mixed fixed and ParamArray", inputs: []hostArgumentBindingInput{{}, {}, {}}, want: []int{0, 1, -1}},
		{name: "named fixed parameters rejected with ParamArray", inputs: []hostArgumentBindingInput{{Name: "OPTIONAL"}, {Name: "first"}}, wantErr: ErrUnsupportedArgument},
		{name: "named ParamArray is rejected", inputs: []hostArgumentBindingInput{{Name: "tail"}}, wantErr: ErrUnsupportedArgument},
		{name: "required argument omitted", inputs: []hostArgumentBindingInput{{Name: "optional"}}, wantErr: runtime.ErrArgumentNotOptional},
		{name: "positional after named rejected", inputs: []hostArgumentBindingInput{{Name: "first"}, {}}, wantErr: runtime.ErrWrongNumberOfArguments},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hostPositions, hostErr := planHostProcedureArgumentPositions(parameters, tc.inputs, 2, "Parity")
			arguments := make([]*ast.Argument, len(tc.inputs))
			for i, input := range tc.inputs {
				value := ast.Expression(parseExpressionForContext("1"))
				if input.Missing {
					value = &ast.MissingExpression{}
				}
				arguments[i] = &ast.Argument{Name: input.Name, Value: value}
			}
			sourcePositions, sourceErr := planProcedureArgumentPositions(parameters, arguments, 2, "Parity")
			if tc.wantErr != nil {
				if !errors.Is(hostErr, tc.wantErr) || !errors.Is(sourceErr, tc.wantErr) {
					t.Fatalf("source error = %v, host error = %v, want both to wrap %v", sourceErr, hostErr, tc.wantErr)
				}
				return
			}
			if hostErr != nil || sourceErr != nil {
				t.Fatalf("source error = %v, host error = %v", sourceErr, hostErr)
			}
			if len(hostPositions) != len(tc.want) || len(sourcePositions) != len(tc.want) {
				t.Fatalf("source positions = %v, host positions = %v, want %v", sourcePositions, hostPositions, tc.want)
			}
			for i := range tc.want {
				if hostPositions[i] != tc.want[i] || sourcePositions[i] != tc.want[i] {
					t.Fatalf("source positions = %v, host positions = %v, want %v", sourcePositions, hostPositions, tc.want)
				}
			}
		})
	}
}

func TestPlanArgumentPositionsRejectsNilParameterBeforeNamedLookup(t *testing.T) {
	_, err := planProcedureArgumentPositions(
		[]*ast.Parameter{nil},
		[]*ast.Argument{{Name: "missing", Value: parseExpressionForContext("1")}},
		-1,
		"Malformed",
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestPlanArgumentPositionsRejectsNilParameterBeforePositionalBinding(t *testing.T) {
	_, err := planHostProcedureArgumentPositions(
		[]*ast.Parameter{nil},
		[]hostArgumentBindingInput{{}},
		-1,
		"MalformedHost",
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestPlanArgumentPositionsValidatesParamArrayDeclarationContract(t *testing.T) {
	base := []*ast.Parameter{
		{Name: "head", Passing: ast.ByVal},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	cases := []struct {
		name string
		parameters []*ast.Parameter
		paramArrayIndex int
	}{
		{name: "index points to ordinary parameter", parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}}, paramArrayIndex: 0},
		{name: "declaration omitted from index", parameters: base, paramArrayIndex: -1},
		{name: "index supplied without declaration", parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}}, paramArrayIndex: 0},
		{name: "multiple declarations", parameters: []*ast.Parameter{{Name: "a", ParamArray: true, IsArray: true, Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant"}}, {Name: "b", ParamArray: true, IsArray: true, Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant"}}}, paramArrayIndex: 1},
		{name: "ParamArray is not final", parameters: []*ast.Parameter{{Name: "tail", ParamArray: true, IsArray: true, Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant"}}, {Name: "later", Passing: ast.ByVal}}, paramArrayIndex: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := planProcedureArgumentPositions(tc.parameters, nil, tc.paramArrayIndex, "InvalidParamArray")
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
			}
		})
	}
}

func TestPlanArgumentPositionsAcceptsMatchingFinalParamArray(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "head", Passing: ast.ByVal},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	positions, err := planProcedureArgumentPositions(parameters, []*ast.Argument{
		{Value: parseExpressionForContext("1")},
		{Value: parseExpressionForContext("2")},
	}, 1, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 2 || positions[0] != 0 || positions[1] != -1 {
		t.Fatalf("positions = %v, want [0 -1]", positions)
	}
}

// Source: internal/interpreter/argument_binding_preflight_test.go
func TestValidatePlannedRequiredParameters(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal},
		{Name: "optional", Passing: ast.ByVal, Optional: true},
		{Name: "last", Passing: ast.ByVal},
	}
	tests := []struct {
		name      string
		positions []int
		wantErr   error
	}{
		{name: "all required assigned", positions: []int{0, 2}},
		{name: "missing trailing required", positions: []int{0}, wantErr: runtime.ErrArgumentNotOptional},
		{name: "missing leading required", positions: []int{2}, wantErr: runtime.ErrArgumentNotOptional},
		{name: "variadic slots require ParamArray", positions: []int{0, -1, -1}, wantErr: ErrUnsupportedArgument},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePlannedRequiredParameters(parameters, tc.positions, -1, "Example")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidatePlannedRequiredParametersParamArray(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "head", Passing: ast.ByVal},
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant"}},
	}
	if err := validatePlannedRequiredParameters(parameters, []int{0, -1, -1}, 1, "Collect"); err != nil {
		t.Fatalf("ParamArray call rejected: %v", err)
	}
}

func TestValidatePlannedRequiredParametersRejectsInvalidPlan(t *testing.T) {
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByVal}}
	if err := validatePlannedRequiredParameters(parameters, []int{1}, -1, "Example"); err == nil {
		t.Fatal("expected invalid position error")
	}
	if err := validatePlannedRequiredParameters([]*ast.Parameter{nil}, nil, -1, "Example"); err == nil {
		t.Fatal("expected nil parameter error")
	}
}

func TestValidatePlannedRequiredParametersRejectsMalformedSlotContracts(t *testing.T) {
	plain := []*ast.Parameter{{Name: "value", Passing: ast.ByVal}}
	if err := validatePlannedRequiredParameters(plain, []int{-2}, -1, "Plain"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("negative slot error = %v, want ErrUnsupportedArgument", err)
	}
	if err := validatePlannedRequiredParameters(plain, []int{-1}, -1, "Plain"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("variadic slot error = %v, want ErrUnsupportedArgument", err)
	}
	if err := validatePlannedRequiredParameters(plain, []int{0, 0}, -1, "Plain"); !errors.Is(err, runtime.ErrWrongNumberOfArguments) {
		t.Fatalf("duplicate slot error = %v, want ErrWrongNumberOfArguments", err)
	}
	paramArray := []*ast.Parameter{
		{Name: "items", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant"}},
	}
	if err := validatePlannedRequiredParameters(paramArray, []int{0}, 0, "Collect"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("direct ParamArray slot error = %v, want ErrUnsupportedArgument", err)
	}
	if err := validatePlannedRequiredParameters(paramArray, []int{-1}, -1, "Collect"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("missing ParamArray index error = %v, want ErrUnsupportedArgument", err)
	}
}

// Source: internal/interpreter/argument_binding_slots_test.go
func TestSharedArgumentSlotResolution(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "row"},
		{Name: "column"},
		{Name: "newValue"},
	}
	if got := findNamedParameterIndex(parameters, "COLUMN", 2); got != 1 {
		t.Fatalf("named index = %d, want 1", got)
	}
	if got := findNamedParameterIndex(parameters, "newValue", 2); got != -1 {
		t.Fatalf("setter value parameter leaked into index lookup: got %d, want -1", got)
	}
	assigned := []bool{true, false, true}
	if got := nextUnassignedParameterIndex(assigned, 0, 2); got != 1 {
		t.Fatalf("next unassigned positional slot = %d, want 1", got)
	}
	if got := nextUnassignedParameterIndex(assigned, 2, 3); got != 3 {
		t.Fatalf("exhausted positional slots = %d, want 3", got)
	}
}

// Source: internal/interpreter/argument_binding_validation_test.go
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

// Source: internal/interpreter/argument_parameter_validation_test.go
func TestValidateProcedureParametersSharedRules(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	tests := []struct {
		name            string
		parameters      []*ast.Parameter
		allowParamArray bool
		wantRequired    int
		wantParamArray  int
		wantErr         bool
	}{
		{
			name: "required followed by optional default",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType},
				{Name: "second", Type: longType, Optional: true, Default: parseExpressionForContext("3")},
			},
			wantRequired: 1, wantParamArray: -1,
		},
		{
			name: "optional variant without default",
			parameters: []*ast.Parameter{
				{Name: "first", Type: variantType, Optional: true},
			},
			wantRequired: 0, wantParamArray: -1,
		},
		{
			name: "required after optional",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType, Optional: true, Default: parseExpressionForContext("1")},
				{Name: "second", Type: longType},
			},
			wantParamArray: -1, wantErr: true,
		},
		{
			name: "optional typed parameter without default",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType, Optional: true},
			},
			wantParamArray: -1, wantErr: true,
		},
		{
			name: "Optional parameter before final ParamArray",
			parameters: []*ast.Parameter{
				{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal, IsArray: true},
			},
			allowParamArray: true, wantRequired: 0, wantParamArray: 1,
		},
		{
			name: "final ParamArray Variant",
			parameters: []*ast.Parameter{
				{Name: "first", Type: longType},
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal, IsArray: true},
			},
			allowParamArray: true, wantRequired: 1, wantParamArray: 1,
		},
		{
			name: "ParamArray requires empty array suffix",
			parameters: []*ast.Parameter{
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal},
			},
			allowParamArray: true, wantParamArray: -1, wantErr: true,
		},
		{
			name: "ParamArray requires an unranked array suffix",
			parameters: []*ast.Parameter{
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal, IsArray: true, ArrayRank: 1},
			},
			allowParamArray: true, wantParamArray: -1, wantErr: true,
		},
		{
			name: "ParamArray rejected for property indices",
			parameters: []*ast.Parameter{
				{Name: "rest", Type: variantType, ParamArray: true, Passing: ast.ByVal, IsArray: true},
			},
			allowParamArray: false, wantParamArray: -1, wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			required, paramArray, err := validateProcedureParameters(tc.parameters, tc.allowParamArray)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if required != tc.wantRequired || paramArray != tc.wantParamArray {
				t.Fatalf("got required=%d ParamArray=%d; want required=%d ParamArray=%d",
					required, paramArray, tc.wantRequired, tc.wantParamArray)
			}
		})
	}
}


func TestValidateProcedureParametersRejectsInvalidPassingMode(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name       string
		parameters []*ast.Parameter
	}{
		{
			name: "required parameter",
			parameters: []*ast.Parameter{{
				Name: "value", Type: longType, Passing: ast.PassingMode(2),
			}},
		},
		{
			name: "optional parameter",
			parameters: []*ast.Parameter{{
				Name: "value", Type: longType, Optional: true,
				Default: parseExpressionForContext("1"), Passing: ast.PassingMode(2),
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := validateProcedureParameters(tc.parameters, true); err == nil {
				t.Fatal("expected invalid passing mode to be rejected")
			}
		})
	}
}

func TestValidateProcedureParametersAcceptsExplicitByRefAndByVal(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	for _, mode := range []ast.PassingMode{ast.ByRef, ast.ByVal} {
		parameters := []*ast.Parameter{{
			Name: "value", Type: longType, Passing: mode,
		}}
		if _, _, err := validateProcedureParameters(parameters, true); err != nil {
			t.Fatalf("passing mode %d rejected: %v", mode, err)
		}
	}
}


func TestInvokeProcedureDeclarationRejectsInvalidPassingModeBeforeBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "InvalidPassingMode",
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.PassingMode(2),
		}},
	}
	_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
		value: runtime.Long(1),
	}})
	if err == nil {
		t.Fatal("expected invalid parameter declaration to be rejected")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v; want ErrUnsupportedArgument", err)
	}
}


func TestInvokeProcedureDeclarationRejectsNonArrayParamArrayValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "Collect",
		Parameters: []*ast.Parameter{{
			Name: "values",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByVal,
			ParamArray: true,
		}},
	}
	_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{
		value: runtime.Long(7),
	}})
	if err == nil {
		t.Fatal("expected scalar pre-bound value to be rejected for ParamArray")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v; want ErrUnsupportedArgument", err)
	}
}


func TestValidateProcedureParametersRejectsDuplicateNamesCaseInsensitively(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name string
		parameters []*ast.Parameter
	}{
		{
			name: "required parameters",
			parameters: []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByVal},
				{Name: "VALUE", Type: longType, Passing: ast.ByRef},
			},
		},
		{
			name: "optional and required parameters",
			parameters: []*ast.Parameter{
				{Name: "fallback", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("1")},
				{Name: "Fallback", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := validateProcedureParameters(tc.parameters, true); !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("error = %v, want ErrUnsupportedArgument for duplicate case-insensitive parameter name", err)
			}
		})
	}
}

func TestValidateProcedureParametersRejectsDefaultedParamArray(t *testing.T) {
	parameters := []*ast.Parameter{{
		Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		Passing: ast.ByVal, ParamArray: true, IsArray: true, Default: parseExpressionForContext("Array()"),
	}}
	if _, _, err := validateProcedureParameters(parameters, true); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument for a defaulted ParamArray", err)
	}
}


func TestValidateProcedureParametersAcceptsByValArrayDeclarations(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name      string
		parameter *ast.Parameter
	}{
		{
			name: "array marker",
			parameter: &ast.Parameter{Name: "values", Type: longType, Passing: ast.ByVal, IsArray: true},
		},
		{
			name: "explicit dimensions",
			parameter: &ast.Parameter{Name: "values", Type: longType, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := validateProcedureParameters([]*ast.Parameter{tc.parameter}, true); err != nil {
				t.Fatalf("validation rejected a valid ByVal array parameter: %v", err)
			}
		})
	}
}

func TestValidateProcedureParametersKeepsByRefArraysAndParamArrayValid(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	for _, parameter := range []*ast.Parameter{
		{Name: "values", Type: longType, Passing: ast.ByRef, IsArray: true},
		{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
	} {
		if _, _, err := validateProcedureParameters([]*ast.Parameter{parameter}, true); err != nil {
			t.Fatalf("valid array parameter %s rejected: %v", parameter.Name, err)
		}
	}
}


func TestRegisterModuleAcceptsByValArrayProcedureSignature(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "IsolatedArrayParameter",
			Parameters: []*ast.Parameter{{
				Name: "values",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
				IsArray: true,
			}},
		},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule rejected a valid ByVal array signature: %v", err)
	}
	if _, ok := ctx.procedures["isolatedarrayparameter"]; !ok {
		t.Fatal("accepted ByVal array procedure was not published")
	}
}

func TestRegisterModuleRejectedByValArrayFailureDoesNotReserveModuleOrProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	invalid := &ast.Module{
		Name: "RegistrationRollback",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RetryableProcedure",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
					{Name: "VALUE", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterModule(invalid); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("RegisterModule(invalid) error = %v, want ErrUnsupportedArgument", err)
	}

	// A failed declaration batch must not leave either the module key or its
	// procedure name reserved. Re-registering corrected source under the same
	// identities must succeed.
	corrected := &ast.Module{
		Name: "RegistrationRollback",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RetryableProcedure",
			},
		},
	}
	if err := ctx.RegisterModule(corrected); err != nil {
		t.Fatalf("RegisterModule(corrected) after rejected batch = %v", err)
	}
}

func TestValidateProcedureParametersRejectsBlankNames(t *testing.T) {
	for _, name := range []string{"", " ", "\t"} {
		parameters := []*ast.Parameter{{
			Name: name, Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
		}}
		if _, _, err := validateProcedureParameters(parameters, true); !errors.Is(err, ErrUnsupportedArgument) {
			t.Fatalf("parameter name %q: error = %v, want ErrUnsupportedArgument", name, err)
		}
	}
}

// Source: internal/interpreter/argument_value_binding_test.go
func TestBindProcedureArgumentValueByRefAndForcedByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("source", runtime.Long(12)); err != nil {
		t.Fatal(err)
	}
	byRef := &ast.Parameter{Name: "value", Passing: ast.ByRef}
	bound, err := bindProcedureArgumentValue(ctx, byRef, parseExpressionForContext("source"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if bound.cell == nil {
		t.Fatal("ordinary ByRef argument did not retain caller storage")
	}
	if got, _ := bound.value.Int64(); got != 12 {
		t.Fatalf("bound value = %d, want 12", got)
	}

	forced, err := bindProcedureArgumentValue(ctx, byRef, parseExpressionForContext("(source)"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if forced.cell != nil || !forced.forcedByVal {
		t.Fatalf("parenthesized ByRef binding = %#v, want forced ByVal temporary", forced)
	}
	if err := ctx.Execute([]ast.Statement{assignment("source", "30", ast.LetAssignment)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := forced.value.Int64(); got != 12 {
		t.Fatalf("forced ByVal value changed with caller storage: %d", got)
	}
}

func TestBindProcedureArgumentValueMissingAndByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	optional := &ast.Parameter{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant"}}
	bound, err := bindProcedureArgumentValue(ctx, optional, &ast.MissingExpression{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !bound.missing || bound.value.Kind() != runtime.MissingKind {
		t.Fatalf("Missing binding = %#v", bound)
	}

	value, err := bindProcedureArgumentValue(ctx, &ast.Parameter{Name: "value", Passing: ast.ByVal}, parseExpressionForContext("42"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if value.cell != nil || value.forcedByVal {
		t.Fatalf("ByVal binding unexpectedly retained caller storage: %#v", value)
	}
	if got, _ := value.value.Int64(); got != 42 {
		t.Fatalf("ByVal value = %d, want 42", got)
	}
}

func TestBindOptionalProcedureArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	withDefault := &ast.Parameter{Name: "fallback", Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("seed + 1")}
	bound, err := bindOptionalProcedureArgument(ctx, withDefault)
	if err != nil {
		t.Fatal(err)
	}
	if !bound.forcedByVal || bound.cell != nil {
		t.Fatalf("optional default should be local ByVal storage: %#v", bound)
	}
	if got, _ := bound.value.Int64(); got != 8 {
		t.Fatalf("optional default = %d, want 8", got)
	}
	missing, err := bindOptionalProcedureArgument(ctx, &ast.Parameter{Name: "value", Optional: true, Type: &ast.TypeReference{Name: "Variant"}})
	if err != nil {
		t.Fatal(err)
	}
	if !missing.missing || missing.value.Kind() != runtime.MissingKind {
		t.Fatalf("optional Variant = %#v, want Missing", missing)
	}
}


func TestBindOptionalProcedureArgumentUsesOwnerModuleAndRestoresCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "OptionalDefaultOwner",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	owner := ctx.modules[normalizeIdentifier(module.Name)]
	if err := owner.variables.Assign("seed", runtime.Long(40), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}

	callerVariables, callerModule, callerOptions := ctx.Variables, ctx.currentModule, ctx.Options
	parameter := &ast.Parameter{
		Name: "fallback", Passing: ast.ByVal, Optional: true,
		Default: parseExpressionForContext("seed + 2"),
	}
	bound, err := bindOptionalProcedureArgumentInModule(ctx, owner, parameter)
	if err != nil {
		t.Fatalf("evaluate default in declaring module: %v", err)
	}
	if got, err := bound.value.Int64(); err != nil || got != 42 {
		t.Fatalf("default = %v, %v; want owner-module value 42", bound.value, err)
	}
	if ctx.Variables != callerVariables || ctx.currentModule != callerModule || ctx.Options != callerOptions {
		t.Fatal("caller execution environment was not restored after successful default evaluation")
	}
}

func TestBindOptionalProcedureArgumentRestoresCallerAfterDefaultError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "OptionalDefaultErrorOwner"}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	owner := ctx.modules[normalizeIdentifier(module.Name)]
	// The caller frame must sit below the owning module for the name to be
	// genuinely caller-only. Anything declared in the root Environment is
	// visible from every module, so it could never prove the isolation.
	callerFrame := NewChildEnvironment(owner.variables)
	ctx.Variables = callerFrame
	if err := ctx.DeclareVariable("callerOnly", runtime.Long(9)); err != nil {
		t.Fatal(err)
	}
	callerVariables, callerModule, callerOptions := ctx.Variables, ctx.currentModule, ctx.Options

	_, err := bindOptionalProcedureArgumentInModule(ctx, owner, &ast.Parameter{
		Name: "fallback", Passing: ast.ByVal, Optional: true,
		Default: parseExpressionForContext("callerOnly + 1"),
	})
	if err == nil {
		t.Fatal("expected owner-module default evaluation to fail for caller-only name")
	}
	if ctx.Variables != callerVariables || ctx.currentModule != callerModule || ctx.Options != callerOptions {
		t.Fatal("caller execution environment was not restored after default evaluation error")
	}
}


func TestBindPlannedProcedureArgumentsPreservesByRefAndPacksParamArray(t *testing.T) {
	// ParamArray is zero-based even when the caller module declares Option Base 1.
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	if err := ctx.DeclareVariable("counter", runtime.Long(12)); err != nil {
		t.Fatal(err)
	}
	parameters := []*ast.Parameter{
		{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "values", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	// VBA requires every positional argument before the first named one, so the
	// ByRef target is supplied positionally and the ParamArray tail follows it.
	supplied := []*ast.Argument{
		{Value: parseExpressionForContext("counter")},
		{Value: parseExpressionForContext("3")},
		{Value: parseExpressionForContext("4")},
	}
	positions, err := planProcedureArgumentPositions(parameters, supplied, 1, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, supplied, positions, 1, "Collect", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(bound) != 2 {
		t.Fatalf("bound argument count = %d, want 2", len(bound))
	}
	if bound[0].cell == nil {
		t.Fatal("planned ByRef argument lost its caller storage reference")
	}
	if got, _ := bound[0].value.Int64(); got != 12 {
		t.Fatalf("ByRef snapshot = %d, want 12", got)
	}
	if bound[1].value.Kind() != runtime.ArrayKind {
		t.Fatalf("ParamArray slot kind = %s, want Array", bound[1].value.Kind())
	}
	bounds, err := bound[1].value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("ParamArray bounds = %#v, want 0 To 1 under Option Base 1", bounds)
	}
	if bound[1].cell != nil {
		t.Fatal("ParamArray value unexpectedly aliases caller storage")
	}
}

func TestBindPlannedProcedureArgumentsEvaluatesOptionalDefaultAfterExplicitArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}); err != nil {
		t.Fatal(err)
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "fallback", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextValue()"), Type: &ast.TypeReference{Name: "Long"}},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("NextValue()")}}
	positions, err := planProcedureArgumentPositions(parameters, supplied, -1, "WithDefault")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, supplied, positions, -1, "WithDefault", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{1, 2} {
		if got, convErr := bound[i].value.Int64(); convErr != nil || got != want {
			t.Fatalf("bound slot %d = %v (%v), want %d", i, bound[i].value, convErr, want)
		}
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 2 {
		t.Fatalf("evaluated expressions = %v, want source argument first and default second (2)", sequence)
	}
}


func TestBindPlannedProcedureArgumentsCreatesEmptyParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	parameters := []*ast.Parameter{
		{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true},
	}
	positions, err := planProcedureArgumentPositions(parameters, nil, 0, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, nil, positions, 0, "Collect", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(bound) != 1 || bound[0].value.Kind() != runtime.ArrayKind {
		t.Fatalf("empty ParamArray binding = %#v, want one Array slot", bound)
	}
	if !bound[0].value.IsArrayAllocated() {
		t.Fatal("empty ParamArray must be an allocated zero-element array")
	}
	bounds, err := bound[0].value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: -1}) {
		t.Fatalf("empty ParamArray bounds = %#v, want 0 To -1", bounds)
	}
	elements, err := bound[0].value.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 0 {
		t.Fatalf("empty ParamArray has %d elements, want 0", len(elements))
	}
}

func TestBindPlannedProcedureArgumentsCreatesSingleElementParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	parameters := []*ast.Parameter{
		{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("42")}}
	positions, err := planProcedureArgumentPositions(parameters, supplied, 0, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, supplied, positions, 0, "Collect", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := bound[0].value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 0}) {
		t.Fatalf("single-element ParamArray bounds = %#v, want 0 To 0", bounds)
	}
	value, err := bound[0].value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("single ParamArray value = %v, want 42", value)
	}
}

// Source: internal/interpreter/procedure_argument_binding_error_frame_test.go
// Argument expressions are evaluated while the call is being bound, before
// the callee frame is entered. If a later argument raises, an earlier ByRef
// binding must remain inert and the caller's execution/error state is restored.
func TestLaterArgumentEvaluationErrorDoesNotEnterCalleeOrLeakFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ArgumentBindingFailure",
		Declarations: []ast.Declaration{
			procedure("FailSecondArgument", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"},
				"Err.Raise 716, \"argument.binding\", \"second argument failed\""),
			procedure("MutateBothArguments", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
				{Name: "delta", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			}, nil, "target = target + delta"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("target", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateBothArguments target, FailSecondArgument()\n" +
			"observed = target",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle argument evaluation error: %v", err)
	}
	for name, want := range map[string]int64{"target": 40, "observed": 40} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d (callee body must not run)", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 716, "second argument failed", "argument.binding")
	assertProcedureFrameRestored(t, ctx)
}
