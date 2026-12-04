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
