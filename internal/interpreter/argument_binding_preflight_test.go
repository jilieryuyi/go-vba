package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
		{Name: "tail", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant"}},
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
		{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant"}},
	}
	if err := validatePlannedRequiredParameters(paramArray, []int{0}, 0, "Collect"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("direct ParamArray slot error = %v, want ErrUnsupportedArgument", err)
	}
	if err := validatePlannedRequiredParameters(paramArray, []int{-1}, -1, "Collect"); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("missing ParamArray index error = %v, want ErrUnsupportedArgument", err)
	}
}
