package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
