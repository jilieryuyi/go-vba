package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func parseSource(t *testing.T, input string) ast.Expression {
	t.Helper()
	tokens, lexDiags := lexer.New(input).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	expr, diags := New(tokens).ParseExpression()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if expr == nil {
		t.Fatal("expected expression")
	}
	return expr
}

func TestMultiplicationBindsMoreTightlyThanAddition(t *testing.T) {
	expr := parseSource(t, "a + b * c")
	add, ok := expr.(*ast.BinaryExpression)
	if !ok || add.Operator.Kind != token.Plus {
		t.Fatalf("root = %#v, want addition", expr)
	}
	mul, ok := add.Right.(*ast.BinaryExpression)
	if !ok || mul.Operator.Kind != token.Star {
		t.Fatalf("right = %#v, want multiplication", add.Right)
	}
}

func TestExponentiationIsRightAssociative(t *testing.T) {
	expr := parseSource(t, "a ^ b ^ c")
	root := expr.(*ast.BinaryExpression)
	if root.Operator.Kind != token.Caret {
		t.Fatalf("root operator = %s", root.Operator.Kind)
	}
	if _, ok := root.Right.(*ast.BinaryExpression); !ok {
		t.Fatalf("right operand = %#v, want nested exponentiation", root.Right)
	}
}

func TestUnaryNotAndParentheses(t *testing.T) {
	expr := parseSource(t, "Not (a = b)")
	unary, ok := expr.(*ast.UnaryExpression)
	if !ok || unary.Operator.Lexeme != "Not" {
		t.Fatalf("expression = %#v, want unary Not", expr)
	}
	if _, ok := unary.Operand.(*ast.ParenthesizedExpression); !ok {
		t.Fatalf("operand = %#v, want explicit parenthesized expression", unary.Operand)
	}
}

func TestMemberCallChainAndIndex(t *testing.T) {
	expr := parseSource(t, "obj.Range(\"A1\").Value")
	member, ok := expr.(*ast.MemberExpression)
	if !ok || member.Name != "Value" {
		t.Fatalf("expression = %#v, want Value member", expr)
	}
	call, ok := member.Receiver.(*ast.CallExpression)
	if !ok {
		t.Fatalf("receiver = %#v, want call", member.Receiver)
	}
	if _, ok := call.Callee.(*ast.MemberExpression); !ok {
		t.Fatalf("callee = %#v, want Range member", call.Callee)
	}
	_ = parseSource(t, "items(1)")
}

func TestNamedArgument(t *testing.T) {
	expr := parseSource(t, "Calculate(value:=x + 1)")
	call := expr.(*ast.CallExpression)
	if len(call.Arguments) != 1 || call.Arguments[0].Name != "value" {
		t.Fatalf("arguments = %#v", call.Arguments)
	}
}

func TestMalformedExpressionReportsDiagnostic(t *testing.T) {
	tokens, _ := lexer.New("a +").Scan()
	expr, diags := New(tokens).ParseExpression()
	if expr == nil || len(diags) == 0 || diags[0].Code != "PAR005" && diags[0].Code != "PAR002" {
		t.Fatalf("expr=%#v diagnostics=%+v", expr, diags)
	}
}

func TestOmittedCallArgumentsPreserveEveryPlaceholder(t *testing.T) {
	for _, test := range []struct {
		source string
		count  int
	}{
		{"CallTarget(1,)", 2},
		{"CallTarget(, 2)", 2},
		{"CallTarget(,)", 2},
		{"CallTarget(,,)", 3},
	} {
		expression := parseSource(t, test.source)
		call, ok := expression.(*ast.CallExpression)
		if !ok {
			t.Fatalf("%s: expression = %T, want CallExpression", test.source, expression)
		}
		if len(call.Arguments) != test.count {
			t.Fatalf("%s: got %d arguments, want %d", test.source, len(call.Arguments), test.count)
		}
		for i, argument := range call.Arguments {
			if argument == nil || argument.Value == nil {
				t.Fatalf("%s: argument %d is nil", test.source, i)
			}
		}
	}
}

func TestNamedOptionalArgumentCanBeExplicitlyOmitted(t *testing.T) {
	for _, source := range []string{
		"CallTarget(first:=, second:=7)",
		"CallTarget(first:=)",
	} {
		expression := parseSource(t, source)
		call, ok := expression.(*ast.CallExpression)
		if !ok {
			t.Fatalf("%s: expression = %T, want CallExpression", source, expression)
		}
		if len(call.Arguments) == 0 {
			t.Fatalf("%s: expected named argument", source)
		}
		first := call.Arguments[0]
		if first.Name != "first" {
			t.Fatalf("%s: first argument name = %q, want first", source, first.Name)
		}
		if _, ok := first.Value.(*ast.MissingExpression); !ok {
			t.Fatalf("%s: first argument value = %T, want MissingExpression", source, first.Value)
		}
	}
	expression := parseSource(t, "CallTarget(first:=, second:=7)")
	call := expression.(*ast.CallExpression)
	if len(call.Arguments) != 2 || call.Arguments[1].Name != "second" {
		t.Fatalf("named arguments after omitted placeholder = %#v", call.Arguments)
	}
	if _, ok := call.Arguments[1].Value.(*ast.LiteralExpression); !ok {
		t.Fatalf("second argument value = %T, want LiteralExpression", call.Arguments[1].Value)
	}
}
