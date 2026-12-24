package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func parseExpression(t *testing.T, source string) ast.Expression {
	t.Helper()
	tokens, diagnostics := lexer.New(source).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("lex %q: %v", source, diagnostics)
	}
	expression, diagnostics := parser.New(tokens).ParseExpression()
	if len(diagnostics) != 0 {
		t.Fatalf("parse %q: %v", source, diagnostics)
	}
	return expression
}

func evalSource(t *testing.T, source string, resolve Resolver, options semantic.ModuleOptions) runtime.Variant {
	t.Helper()
	value, err := EvaluateExpression(parseExpression(t, source), resolve, options)
	if err != nil {
		t.Fatalf("evaluate %q: %v", source, err)
	}
	return value
}

func TestEvaluateExpressionArithmeticAndPrecedence(t *testing.T) {
	got := evalSource(t, "1 + 2 * 3", nil, semantic.ModuleOptions{})
	if n, _ := got.Float64(); n != 7 {
		t.Fatalf("1 + 2 * 3 = %v, want 7", n)
	}
	got = evalSource(t, "(1 + 2) * 3", nil, semantic.ModuleOptions{})
	if n, _ := got.Float64(); n != 9 {
		t.Fatalf("(1 + 2) * 3 = %v, want 9", n)
	}
}

func TestEvaluateExpressionOperatorsAndLiterals(t *testing.T) {
	cases := []struct {
		source  string
		kind    runtime.Kind
		number  float64
		text    string
		boolean bool
	}{
		{`"A" & "B"`, runtime.StringKind, 0, "AB", false},
		{"Not False", runtime.BooleanKind, 0, "", true},
		{"True And False", runtime.BooleanKind, 0, "", false},
		{"&H10 + 1", runtime.LongKind, 17, "", false},
		{"-3 + 5", runtime.LongKind, 2, "", false},
	}
	for _, tc := range cases {
		got := evalSource(t, tc.source, nil, semantic.ModuleOptions{})
		if got.Kind() != tc.kind {
			t.Errorf("%s kind = %s, want %s", tc.source, got.Kind(), tc.kind)
			continue
		}
		switch tc.kind {
		case runtime.StringKind:
			value, err := got.Text()
			if err != nil || value != tc.text {
				t.Errorf("%s = %q (%v), want %q", tc.source, value, err, tc.text)
			}
		case runtime.BooleanKind:
			value, err := got.Bool()
			if err != nil || value != tc.boolean {
				t.Errorf("%s = %v (%v), want %v", tc.source, value, err, tc.boolean)
			}
		case runtime.DoubleKind:
			value, err := got.Float64()
			if err != nil || value != tc.number {
				t.Errorf("%s = %v (%v), want %v", tc.source, value, err, tc.number)
			}
		case runtime.LongKind:
			value, err := got.Int64()
			if err != nil || float64(value) != tc.number {
				t.Errorf("%s = %v (%v), want %v", tc.source, value, err, tc.number)
			}
		}
	}
}

func TestEvaluateExpressionUsesModuleCompareOption(t *testing.T) {
	expression := parseExpression(t, `"Alpha" = "alpha"`)
	binary, err := EvaluateExpression(expression, nil, semantic.ModuleOptions{Compare: semantic.CompareBinary})
	if err != nil {
		t.Fatal(err)
	}
	binaryValue, _ := binary.Bool()
	if binaryValue {
		t.Fatal("Option Compare Binary must distinguish case")
	}
	text, err := EvaluateExpression(expression, nil, semantic.ModuleOptions{Compare: semantic.CompareText})
	if err != nil {
		t.Fatal(err)
	}
	textValue, _ := text.Bool()
	if !textValue {
		t.Fatal("Option Compare Text must ignore case")
	}
	if _, err := EvaluateExpression(expression, nil, semantic.ModuleOptions{Compare: semantic.CompareDatabase}); !errors.Is(err, ErrUnsupportedCompare) {
		t.Fatalf("Database compare error = %v", err)
	}
	if _, err := EvaluateExpression(parseExpression(t, "1 + 2"), nil, semantic.ModuleOptions{Compare: semantic.CompareDatabase}); err != nil {
		t.Fatalf("arithmetic should not require database collation: %v", err)
	}
}

func TestEvaluateExpressionIdentifierAndIs(t *testing.T) {
	object := &struct{ Value int }{Value: 1}
	resolver := func(name string) (runtime.Variant, error) {
		switch name {
		case "a", "b":
			return runtime.ObjectValue(object), nil
		default:
			return runtime.Variant{}, ErrUnknownIdentifier
		}
	}
	got := evalSource(t, "a Is b", resolver, semantic.ModuleOptions{})
	value, err := got.Bool()
	if err != nil || !value {
		t.Fatalf("a Is b = %v, %v", value, err)
	}
	if _, err := EvaluateExpression(parseExpression(t, "missing"), resolver, semantic.ModuleOptions{}); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("unknown identifier error = %v", err)
	}
}

func TestEvaluateExpressionLogicalOperatorsAreEager(t *testing.T) {
	calls := 0
	resolver := func(name string) (runtime.Variant, error) {
		calls++
		if name == "left" {
			return runtime.Boolean(false), nil
		}
		return runtime.Boolean(true), nil
	}
	got := evalSource(t, "left And right", resolver, semantic.ModuleOptions{})
	if calls != 2 {
		t.Fatalf("resolver called %d times, want both operands evaluated", calls)
	}
	value, _ := got.Bool()
	if value {
		t.Fatal("False And True must be False")
	}
}


func TestEvaluateExpressionExplicitArrayIndexUsesRuntimeSubscripts(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 1},
	}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{2, 0}, runtime.Long(42)); err != nil {
		t.Fatal(err)
	}

	calls := map[string]int{}
	resolver := func(name string) (runtime.Variant, error) {
		calls[name]++
		switch name {
		case "matrix":
			return array, nil
		case "row":
			return runtime.Long(2), nil
		case "column":
			return runtime.Long(0), nil
		default:
			return runtime.Variant{}, ErrUnknownIdentifier
		}
	}
	expression := &ast.IndexExpression{
		Target: &ast.IdentifierExpression{Name: "matrix"},
		Indices: []ast.Expression{
			&ast.IdentifierExpression{Name: "row"},
			&ast.IdentifierExpression{Name: "column"},
		},
	}
	got, err := EvaluateExpression(expression, resolver, semantic.ModuleOptions{})
	if err != nil {
		t.Fatalf("evaluate explicit array index: %v", err)
	}
	if number, _ := got.Int64(); number != 42 {
		t.Fatalf("matrix(row, column) = %v, want 42", got)
	}
	for _, name := range []string{"matrix", "row", "column"} {
		if calls[name] != 1 {
			t.Errorf("%s evaluated %d times, want exactly once", name, calls[name])
		}
	}
}

func TestEvaluateExpressionExplicitArrayIndexRejectsInvalidShapeAndBounds(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 3, Upper: 4}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	resolver := func(name string) (runtime.Variant, error) {
		if name == "items" {
			return array, nil
		}
		return runtime.Long(9), nil
	}
	tests := []struct {
		name string
		expression ast.Expression
	}{
		{
			name: "missing target",
			expression: &ast.IndexExpression{Indices: []ast.Expression{&ast.IdentifierExpression{Name: "index"}}},
		},
		{
			name: "missing index",
			expression: &ast.IndexExpression{Target: &ast.IdentifierExpression{Name: "items"}},
		},
		{
			name: "nil index",
			expression: &ast.IndexExpression{Target: &ast.IdentifierExpression{Name: "items"}, Indices: []ast.Expression{nil}},
		},
		{
			name: "out of bounds",
			expression: &ast.IndexExpression{Target: &ast.IdentifierExpression{Name: "items"}, Indices: []ast.Expression{&ast.IdentifierExpression{Name: "index"}}},
		},
		{
			name: "wrong rank",
			expression: &ast.IndexExpression{Target: &ast.IdentifierExpression{Name: "items"}, Indices: []ast.Expression{
				&ast.IdentifierExpression{Name: "index"}, &ast.IdentifierExpression{Name: "index"},
			}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, evalErr := EvaluateExpression(test.expression, resolver, semantic.ModuleOptions{}); evalErr == nil {
				t.Fatal("expected invalid array index expression to fail")
			}
		})
	}
}


func TestEvaluateArrayIndexExpressionsConvertsEachSubscriptOnce(t *testing.T) {
	calls := map[string]int{}
	expressions := []ast.Expression{
		&ast.IdentifierExpression{Name: "first"},
		&ast.IdentifierExpression{Name: "second"},
	}
	indices, err := evaluateArrayIndexExpressions(expressions, func(expression ast.Expression) (runtime.Variant, error) {
		identifier, ok := expression.(*ast.IdentifierExpression)
		if !ok {
			t.Fatalf("unexpected expression type %T", expression)
		}
		calls[identifier.Name]++
		switch identifier.Name {
		case "first":
			return runtime.Long(4), nil
		case "second":
			return runtime.Long(int32(-2)), nil
		default:
			return runtime.Variant{}, ErrUnknownIdentifier
		}
	})
	if err != nil {
		t.Fatalf("evaluate array indices: %v", err)
	}
	if len(indices) != 2 || indices[0] != 4 || indices[1] != -2 {
		t.Fatalf("indices = %v, want [4 -2]", indices)
	}
	if calls["first"] != 1 || calls["second"] != 1 {
		t.Fatalf("subscript evaluation counts = %#v, want exactly once each", calls)
	}
}

func TestEvaluateArrayIndexExpressionsRejectsNilAndConversionErrors(t *testing.T) {
	if _, err := evaluateArrayIndexExpressions([]ast.Expression{nil}, func(ast.Expression) (runtime.Variant, error) {
		return runtime.Long(1), nil
	}); err == nil {
		t.Fatal("nil subscript must fail")
	}
	if _, err := evaluateArrayIndexExpressions([]ast.Expression{
		&ast.IdentifierExpression{Name: "notNumeric"},
	}, func(ast.Expression) (runtime.Variant, error) {
		return runtime.String("not numeric"), nil
	}); err == nil {
		t.Fatal("non-numeric subscript must fail Long conversion")
	}
}


func TestEvaluateExpressionLikeUsesModuleCompareOption(t *testing.T) {
	binary := evalSource(t, `"Alpha" Like "a*"`, nil, semantic.ModuleOptions{Compare: semantic.CompareBinary})
	binaryMatch, err := binary.Bool()
	if err != nil || binaryMatch { t.Fatalf("Binary Like result = %v, %v; want false", binaryMatch, err) }

	text := evalSource(t, `"Alpha" Like "a*"`, nil, semantic.ModuleOptions{Compare: semantic.CompareText})
	textMatch, err := text.Bool()
	if err != nil || !textMatch { t.Fatalf("Text Like result = %v, %v; want true", textMatch, err) }
}


func TestEvaluateExpressionLikeRejectsDatabaseCompareWithoutHostProvider(t *testing.T) {
	_, err := EvaluateExpression(parseExpression(t, `"abc" Like "a*"`), nil, semantic.ModuleOptions{Compare: semantic.CompareDatabase})
	if !errors.Is(err, ErrUnsupportedCompare) {
		t.Fatalf("Database Like comparison error = %v, want ErrUnsupportedCompare", err)
	}
}
