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
		{"&H10 + 1", runtime.DoubleKind, 17, "", false},
		{"-3 + 5", runtime.DoubleKind, 2, "", false},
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
