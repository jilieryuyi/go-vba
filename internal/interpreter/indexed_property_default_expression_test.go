package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestIndexedPropertyOptionalDefaultExpressionStructure(t *testing.T) {
	parse := func(source string) ast.Expression {
		t.Helper()
		expression, err := parseExpressionForContext(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		return expression
	}

	tests := []struct {
		name  string
		left  string
		right string
		want  bool
	}{
		{name: "identifier comparison is case insensitive", left: "defaultRow", right: "DEFAULTROW", want: true},
		{name: "equal literal defaults", left: "17", right: "17", want: true},
		{name: "different literal defaults", left: "17", right: "18", want: false},
		{name: "equal binary expression defaults", left: "baseRow + offset", right: "BASEROW + OFFSET", want: true},
		{name: "different binary operand", left: "baseRow + offset", right: "baseRow - offset", want: false},
		{name: "operator precedence is structural", left: "baseRow + offset * 2", right: "(baseRow + offset) * 2", want: false},
		{name: "named call arguments compare case insensitively", left: "Resolve(row:=1, column:=2)", right: "resolve(ROW:=1, COLUMN:=2)", want: true},
		{name: "named call argument order is significant", left: "Resolve(row:=1, column:=2)", right: "Resolve(column:=2, row:=1)", want: false},
		{name: "call argument values must match", left: "Resolve(row:=1)", right: "Resolve(row:=2)", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := defaultExpressionEquivalent(parse(test.left), parse(test.right))
			if got != test.want {
				t.Fatalf("defaultExpressionEquivalent(%q, %q) = %v, want %v", test.left, test.right, got, test.want)
			}
		})
	}
}

func TestIndexedPropertyAccessorRejectsStructurallyDifferentOptionalDefaults(t *testing.T) {
	parse := func(source string) ast.Expression {
		t.Helper()
		expression, err := parseExpressionForContext(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		return expression
	}

	getter := &ast.ProcedureDeclaration{
		Kind:       ast.PropertyGetProcedure,
		Name:       "Item",
		ReturnType: &ast.TypeReference{Name: "Long"},
		Parameters: []*ast.Parameter{{
			Name: "row",
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByVal,
			Optional: true,
			Default: parse("baseRow + 1"),
		}},
	}
	letter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure,
		Name: "Item",
		Parameters: []*ast.Parameter{
			{
				Name: "row",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
				Optional: true,
				Default: parse("baseRow + 2"),
			},
			{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
		},
	}

	if err := validateIndexedPropertyAccessorSignatures("Item", getter, letter, nil); err == nil {
		t.Fatal("Property Let with a structurally different Optional index default was accepted")
	}
}
