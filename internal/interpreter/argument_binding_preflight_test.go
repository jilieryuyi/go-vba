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
		{name: "paramarray elements do not occupy fixed slots", positions: []int{0, -1, -1}, wantErr: runtime.ErrArgumentNotOptional},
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
