package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func parseConstantTestExpression(t *testing.T, sourceText string) ast.Expression {
	t.Helper()
	tokens, diagnostics := lexer.New(sourceText).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("lex %q: %+v", sourceText, diagnostics)
	}
	expression, diagnostics := parser.New(tokens).ParseExpression()
	if len(diagnostics) != 0 {
		t.Fatalf("parse %q: %+v", sourceText, diagnostics)
	}
	return expression
}

func TestEvaluateConstantExpressionVBAValues(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	constant := &ast.ConstantDeclaration{Name: "Base", Value: parseConstantTestExpression(t, "40 + 2")}
	_ = scope.Declare(&Symbol{Name: "Base", Kind: ConstantSymbol, Node: constant})
	enum := &ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "First"}, {Name: "Second"}, {Name: "Third", Value: parseConstantTestExpression(t, "10")}, {Name: "Fourth"}}}
	_ = scope.Declare(&Symbol{Name: "Mode", Kind: EnumSymbol, Node: enum})
	for _, member := range enum.Members {
		_ = scope.Declare(&Symbol{Name: member.Name, Kind: EnumMemberSymbol, ContainerName: "Mode", Node: member})
	}

	cases := []struct {
		name, source string
		kind         ConstantValueKind
		integer      int64
		text         string
		boolean      bool
	}{
		{"integer arithmetic", "1 + 2 * 3", ConstantInteger, 7, "", false},
		{"multiply by zero", "12 * 0", ConstantInteger, 0, "", false},
		{"hexadecimal", "&HFF", ConstantInteger, 255, "", false},
		{"constant reference", "Base + 1", ConstantInteger, 43, "", false},
		{"implicit enum ordinal", "Mode.Second", ConstantInteger, 1, "", false},
		{"enum after explicit value", "Mode.Fourth", ConstantInteger, 11, "", false},
		{"boolean literal", "True", ConstantBoolean, 0, "", true},
		{"boolean not", "Not False", ConstantBoolean, 0, "", true},
		{"boolean and", "True And False", ConstantBoolean, 0, "", false},
		{"boolean or", "True Or False", ConstantBoolean, 0, "", true},
		{"string concatenation", "\"go\" & \"vba\"", ConstantString, 0, "govba", false},
		{"intrinsic string constant", "vbCrLf", ConstantString, 0, "\r\n", false},
		{"vbObjectError base", "vbObjectError", ConstantInteger, -2147221504, "", false},
		{"vbObjectError custom number", "vbObjectError + 17", ConstantInteger, -2147221487, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EvaluateConstantExpression(parseConstantTestExpression(t, tc.source), scope)
			if err != nil {
				t.Fatal(err)
			}
			if got.Kind != tc.kind || got.Int != tc.integer || got.Text != tc.text || got.Bool != tc.boolean {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestEvaluateConstantExpressionRejectsUnsafeOperations(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	for _, tc := range []struct {
		name, source string
		want         error
	}{
		{"division by zero", "1 / 0", ErrConstantDivisionByZero},
		{"integer overflow", "9223372036854775807 + 1", ErrConstantOverflow},
		{"function call", "Abs(1)", ErrNotConstantExpression},
		{"date literal", "#1/2/2020#", ErrNotConstantExpression},
		{"unknown identifier", "missing", ErrNotConstantExpression},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := EvaluateConstantExpression(parseConstantTestExpression(t, tc.source), scope)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestEvaluateConstantExpressionDetectsConstantCycles(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	a := &ast.ConstantDeclaration{Name: "A"}
	b := &ast.ConstantDeclaration{Name: "B"}
	a.Value = &ast.IdentifierExpression{Name: "B"}
	b.Value = &ast.IdentifierExpression{Name: "A"}
	_ = scope.Declare(&Symbol{Name: "A", Kind: ConstantSymbol, Node: a})
	_ = scope.Declare(&Symbol{Name: "B", Kind: ConstantSymbol, Node: b})
	_, err := EvaluateConstantExpression(&ast.IdentifierExpression{Name: "A"}, scope)
	if !errors.Is(err, ErrNotConstantExpression) {
		t.Fatalf("error = %v, want constant-cycle rejection", err)
	}
}


func TestResolveEnumMemberValueEvaluatesExplicitAndImplicitValues(t *testing.T) {
	model, _ := project.New("EnumValues")
	module := &ast.Module{
		Name: "Definitions", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Mode", Members: []*ast.EnumMember{
				{Name: "First"}, {Name: "Second"},
				{Name: "Third", Value: parseConstantTestExpression(t, "10 + 2")},
				{Name: "Fourth"},
			}},
		},
	}
	if _, err := model.AddModule(module, "Definitions.bas"); err != nil { t.Fatal(err) }
	if _, err := model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	for _, tc := range []struct { member string; want int64 }{
		{"first", 0}, {"SECOND", 1}, {"Third", 12}, {"fourth", 13},
	} {
		got, err := scopes.ResolveEnumMemberValue("Consumer", "Mode", tc.member)
		if err != nil { t.Fatalf("resolve %s: %v", tc.member, err) }
		if got.Kind != ConstantInteger || got.Int != tc.want {
			t.Errorf("%s = %+v, want integer %d", tc.member, got, tc.want)
		}
	}
}

func TestResolveImportedEnumMemberValueUsesDeclaringScope(t *testing.T) {
	library, _ := project.New("EnumLibrary")
	if _, err := library.AddModule(&ast.Module{
		Name: "API", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Access: ast.PrivateAccess, Name: "BaseValue", Value: parseConstantTestExpression(t, "20")},
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Status", Members: []*ast.EnumMember{
				{Name: "Ready", Value: parseConstantTestExpression(t, "BaseValue + 2")},
				{Name: "Next"},
			}},
		},
	}, "API.bas"); err != nil { t.Fatal(err) }
	consumer, _ := project.New("EnumConsumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil { t.Fatal(err) }
	if _, err := consumer.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil { t.Fatal(err) }
	got, err := analysis.Scopes.ResolveEnumMemberValue("Main", "Status", "Next")
	if err != nil { t.Fatal(err) }
	if got.Kind != ConstantInteger || got.Int != 23 {
		t.Fatalf("imported implicit enum value = %+v, want integer 23", got)
	}
}
