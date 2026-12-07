package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant"}},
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
			name: "byval declared array is rejected before evaluation",
			parameters: []*ast.Parameter{{Name: "values", Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}}},
			arguments: []*ast.Argument{{Value: parseExpressionForContext("1")}},
			wantErr: ErrUnsupportedArgument,
			paramArray: -1,
		},
		{
			name: "byval array marker is rejected before evaluation",
			parameters: []*ast.Parameter{{Name: "values", Passing: ast.ByVal, IsArray: true}},
			arguments: []*ast.Argument{{Value: parseExpressionForContext("1")}},
			wantErr: ErrUnsupportedArgument,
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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	tests := []struct {
		name string
		inputs []hostArgumentBindingInput
		want []int
		wantErr error
	}{
		{name: "positional and named", inputs: []hostArgumentBindingInput{{}, {Name: "right"}}, want: []int{0, 1}},
		{name: "case insensitive named order", inputs: []hostArgumentBindingInput{{Name: "RIGHT"}, {Name: "left"}}, want: []int{1, 0}},
		{name: "variadic tail", inputs: []hostArgumentBindingInput{{}, {}, {}}, want: []int{0, 1, -1}},
		{name: "missing optional variant", inputs: []hostArgumentBindingInput{{}, {Name: "right", Missing: true}}, want: []int{0, 1}},
		{name: "missing optional with reference", inputs: []hostArgumentBindingInput{{}, {Name: "right", Missing: true, HasReference: true}}, wantErr: runtime.ErrArgumentNotOptional},
		{name: "missing param array element", inputs: []hostArgumentBindingInput{{}, {Missing: true}}, wantErr: ErrUnsupportedArgument},
		{name: "positional after named", inputs: []hostArgumentBindingInput{{Name: "left"}, {}}, wantErr: runtime.ErrWrongNumberOfArguments},
		{name: "unknown named", inputs: []hostArgumentBindingInput{{Name: "unknown"}}, wantErr: runtime.ErrNamedArgumentNotFound},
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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	tests := []struct {
		name string
		inputs []hostArgumentBindingInput
		want []int
		wantErr error
	}{
		{name: "mixed fixed and ParamArray", inputs: []hostArgumentBindingInput{{}, {}, {}}, want: []int{0, 1, -1}},
		{name: "named fixed parameters", inputs: []hostArgumentBindingInput{{Name: "OPTIONAL"}, {Name: "first"}}, want: []int{1, 0}},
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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	cases := []struct {
		name string
		parameters []*ast.Parameter
		paramArrayIndex int
	}{
		{name: "index points to ordinary parameter", parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}}, paramArrayIndex: 0},
		{name: "declaration omitted from index", parameters: base, paramArrayIndex: -1},
		{name: "index supplied without declaration", parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}}, paramArrayIndex: 0},
		{name: "multiple declarations", parameters: []*ast.Parameter{{Name: "a", ParamArray: true}, {Name: "b", ParamArray: true}}, paramArrayIndex: 1},
		{name: "ParamArray is not final", parameters: []*ast.Parameter{{Name: "tail", ParamArray: true}, {Name: "later", Passing: ast.ByVal}}, paramArrayIndex: 0},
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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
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
