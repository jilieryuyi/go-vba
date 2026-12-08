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


func TestIndexedPropertyTypeShapeComparison(t *testing.T) {
	parse := func(source string) ast.Expression {
		t.Helper()
		expression, err := parseExpressionForContext(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		return expression
	}
	tests := []struct {
		name string
		left, right *ast.TypeReference
		want bool
	}{
		{name: "nil types", want: true},
		{name: "qualified aliases compare case insensitively", left: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectA"}}, right: &ast.TypeReference{Name: "widget", ProjectAliases: []string{"projecta"}}, want: true},
		{name: "different project aliases", left: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectA"}}, right: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectB"}}, want: false},
		{name: "different module qualification", left: &ast.TypeReference{Name: "Widget", ModuleName: "First"}, right: &ast.TypeReference{Name: "Widget", ModuleName: "Second"}, want: false},
		{name: "fixed string lengths must match", left: &ast.TypeReference{Name: "String", FixedLength: parse("8")}, right: &ast.TypeReference{Name: "String", FixedLength: parse("16")}, want: false},
		{name: "object marker must match", left: &ast.TypeReference{Name: "Widget", IsObject: true}, right: &ast.TypeReference{Name: "Widget"}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := indexedPropertyTypeEquivalent(test.left, test.right); got != test.want {
				t.Fatalf("indexedPropertyTypeEquivalent() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestIndexedPropertyArrayBoundsComparison(t *testing.T) {
	parse := func(source string) ast.Expression {
		t.Helper()
		expression, err := parseExpressionForContext(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		return expression
	}
	left := []*ast.ArrayBound{{Lower: parse("0"), Upper: parse("7")}}
	equal := []*ast.ArrayBound{{Lower: parse("0"), Upper: parse("7")}}
	differentLower := []*ast.ArrayBound{{Lower: parse("1"), Upper: parse("7")}}
	differentUpper := []*ast.ArrayBound{{Lower: parse("0"), Upper: parse("8")}}
	if !indexedPropertyArrayBoundsEquivalent(left, equal) {
		t.Fatal("structurally equal array bounds were rejected")
	}
	if indexedPropertyArrayBoundsEquivalent(left, differentLower) {
		t.Fatal("different lower bounds were accepted")
	}
	if indexedPropertyArrayBoundsEquivalent(left, differentUpper) {
		t.Fatal("different upper bounds were accepted")
	}
}

func TestIndexedPropertyAccessorRejectsDifferentQualifiedValueTypes(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyGetProcedure, Name: "Current",
		ReturnType: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectA"}},
	}
	letter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure, Name: "Current",
		Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectB"}}}},
	}
	if err := validateIndexedPropertyAccessorSignatures("Current", getter, letter, nil); err == nil {
		t.Fatal("Property Let with a different qualified value type was accepted")
	}
}

func TestIndexedPropertyAccessorRejectsDifferentArrayBounds(t *testing.T) {
	parse := func(source string) ast.Expression {
		t.Helper()
		expression, err := parseExpressionForContext(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		return expression
	}
	getter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyGetProcedure, Name: "Item",
		ReturnType: &ast.TypeReference{Name: "Long"},
		Parameters: []*ast.Parameter{{
			Name: "indices", Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByVal, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parse("0"), Upper: parse("7")}},
		}},
	}
	letter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure, Name: "Item",
		Parameters: []*ast.Parameter{
			{
				Name: "indices", Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parse("0"), Upper: parse("8")}},
			},
			{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
		},
	}
	if err := validateIndexedPropertyAccessorSignatures("Item", getter, letter, nil); err == nil {
		t.Fatal("Property Let with different index array bounds was accepted")
	}
}


func TestRuntimeTypeReferenceComparisonIncludesQualifiedIdentity(t *testing.T) {
	tests := []struct {
		name string
		left, right *ast.TypeReference
		want bool
	}{
		{
			name: "same qualified project type",
			left: &ast.TypeReference{Name: "Widget", ModuleName: "Controls", ProjectAliases: []string{"UIProject"}},
			right: &ast.TypeReference{Name: "widget", ModuleName: "controls", ProjectAliases: []string{"uiproject"}},
			want: true,
		},
		{
			name: "different project alias",
			left: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectA"}},
			right: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"ProjectB"}},
			want: false,
		},
		{
			name: "different module qualification",
			left: &ast.TypeReference{Name: "Widget", ModuleName: "First"},
			right: &ast.TypeReference{Name: "Widget", ModuleName: "Second"},
			want: false,
		},
		{
			name: "different alias path length",
			left: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"Outer", "Inner"}},
			right: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"Outer"}},
			want: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := sameTypeReference(test.left, test.right); got != test.want {
				t.Fatalf("sameTypeReference() = %v, want %v", got, test.want)
			}
		})
	}
}
