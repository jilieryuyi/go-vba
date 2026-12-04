package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestValidateHostCallArgumentShape(t *testing.T) {
	tests := []struct {
		name string
		args []*ast.Argument
		wantErr bool
	}{
		{name: "positional", args: []*ast.Argument{{Value: parseExpressionForContext("1")}, {Value: parseExpressionForContext("2")}}},
		{name: "named", args: []*ast.Argument{{Name: "left", Value: parseExpressionForContext("1")}, {Name: "right", Value: parseExpressionForContext("2")}}},
		{name: "positional before named", args: []*ast.Argument{{Value: parseExpressionForContext("1")}, {Name: "right", Value: parseExpressionForContext("2")}}},
		{name: "positional after named", args: []*ast.Argument{{Name: "left", Value: parseExpressionForContext("1")}, {Value: parseExpressionForContext("2")}}, wantErr: true},
		{name: "duplicate names ignoring case", args: []*ast.Argument{{Name: "left", Value: parseExpressionForContext("1")}, {Name: "LEFT", Value: parseExpressionForContext("2")}}, wantErr: true},
		{name: "nil argument", args: []*ast.Argument{nil}, wantErr: true},
		{name: "missing expression", args: []*ast.Argument{{Name: "left"}}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateHostCallArgumentShape(test.args)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateHostCallArgumentShape() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
