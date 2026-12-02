package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func TestDiagnoseOptionalParameterDefaults(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 2, Column: 20}, End: source.Position{Line: 2, Column: 30}}
	literal := &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: span}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}}
	scope := NewScope("Module1", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	enumMember := &ast.EnumMember{Name: "Fast"}
	enumDeclaration := &ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{enumMember}}
	_ = scope.Declare(&Symbol{Name: "Mode", Kind: EnumSymbol, Node: enumDeclaration})
	_ = scope.Declare(&Symbol{Name: "Fast", Kind: EnumMemberSymbol, ContainerName: "Mode", Node: enumMember})
	_ = scope.Declare(&Symbol{Name: "DefaultSize", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "DefaultSize", Value: literal}})
	_ = scope.Declare(&Symbol{Name: "MutableValue", Kind: VariableSymbol})
	_ = scope.Declare(&Symbol{Name: "BadConstant", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "BadConstant", Value: &ast.IdentifierExpression{Name: "MutableValue"}}})
	_ = scope.Declare(&Symbol{Name: "CycleA", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "CycleA", Value: &ast.IdentifierExpression{Name: "CycleB"}}})
	_ = scope.Declare(&Symbol{Name: "CycleB", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "CycleB", Value: &ast.IdentifierExpression{Name: "CycleA"}}})

	cases := []struct {
		name       string
		expression ast.Expression
		want       bool
	}{
		{"literal", literal, false},
		{"constant reference", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "DefaultSize"}, false},
		{"intrinsic constant", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "vbCr"}, false},
		{"qualified enum constant", &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}, Receiver: &ast.IdentifierExpression{Name: "Mode"}, Name: "Fast"}, false},
		{"constant arithmetic", &ast.BinaryExpression{NodeBase: ast.NodeBase{Span: span}, Left: literal, Operator: token.Token{Kind: token.Plus, Lexeme: "+"}, Right: &ast.IdentifierExpression{Name: "DefaultSize"}}, false},
		{"variable reference", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "MutableValue"}, true},
		{"constant with mutable dependency", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "BadConstant"}, true},
		{"cyclic constants", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "CycleA"}, true},
		{"unknown reference", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "Missing"}, true},
		{"function call", &ast.CallExpression{NodeBase: ast.NodeBase{Span: span}}, true},
		{"member access", &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			declaration := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{{Optional: true, Default: tc.expression}}}
			diagnostics := DiagnoseOptionalParameterDefaults(declaration, scope)
			if (len(diagnostics) != 0) != tc.want {
				t.Fatalf("diagnostics = %+v, want invalid=%v", diagnostics, tc.want)
			}
			for _, diagnostic := range diagnostics {
				if diagnostic.Code != "SEM026" || !diagnostic.Span.IsValid() {
					t.Fatalf("unexpected diagnostic: %+v", diagnostic)
				}
			}
		})
	}
}

func TestAnalyzeProjectSemanticsValidatesOptionalDefaultsAgainstConstants(t *testing.T) {
	model, err := project.New("OptionalDefaults")
	if err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 3, Column: 20}, End: source.Position{Line: 3, Column: 30}}
	module := &ast.Module{Name: "Module1", Declarations: []ast.Declaration{
		&ast.ConstantDeclaration{Name: "DefaultSize", Value: &ast.LiteralExpression{}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "MutableValue"}}},
		&ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "Fast"}}},
		&ast.ProcedureDeclaration{Name: "Good", Parameters: []*ast.Parameter{{
			Name: "value", Optional: true, Default: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "DefaultSize"},
			NodeBase: ast.NodeBase{Span: span},
		}}},
		&ast.ProcedureDeclaration{Name: "EnumGood", Parameters: []*ast.Parameter{{Name: "value", Optional: true, Default: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}, Receiver: &ast.IdentifierExpression{Name: "Mode"}, Name: "Fast"}, NodeBase: ast.NodeBase{Span: span}}}},
		&ast.ProcedureDeclaration{Name: "Bad", Parameters: []*ast.Parameter{{
			Name: "value", Optional: true, Default: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "MutableValue"},
			NodeBase: ast.NodeBase{Span: span},
		}}},
	}}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" && diagnostic.Span.IsValid() {
			return
		}
	}
	t.Fatalf("expected SEM026 for variable default reference, got %+v", analysis.Diagnostics)
}

func TestDiagnoseOptionalParameterDefaultTypeConversion(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	cases := []struct {
		name, expression, typeName string
		wantCode                   string
	}{
		{"byte in range", "255", "Byte", ""},
		{"byte overflow", "256", "Byte", "SEM028"},
		{"integer lower bound", "-32768", "Integer", ""},
		{"integer overflow", "32768", "Integer", "SEM028"},
		{"long overflow", "2147483648", "Long", "SEM028"},
		{"boolean numeric", "-1", "Boolean", ""},
		{"string literal", "\"hello\"", "String", ""},
		{"string to integer", "\"12\"", "Integer", ""},
		{"unsupported date", "1", "Date", "SEM028"},
		{"variant accepts null", "Null", "Variant", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expression := parseConstantTestExpression(t, tc.expression)
			parameter := &ast.Parameter{
				Optional: true, Default: expression,
				Type: &ast.TypeReference{Name: tc.typeName, IsVariant: tc.typeName == "Variant"},
			}
			diagnostics := DiagnoseOptionalParameterDefaults(&ast.ProcedureDeclaration{Parameters: []*ast.Parameter{parameter}}, scope)
			if tc.wantCode == "" && len(diagnostics) != 0 {
				t.Fatalf("unexpected diagnostics: %+v", diagnostics)
			}
			if tc.wantCode != "" {
				if len(diagnostics) != 1 || diagnostics[0].Code != tc.wantCode || !diagnostics[0].Span.IsValid() {
					t.Fatalf("diagnostics = %+v, want %s", diagnostics, tc.wantCode)
				}
			}
		})
	}
}

func TestDiagnoseOptionalParameterDefaultEvaluationFailure(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	expression := parseConstantTestExpression(t, "1 / 0")
	diagnostics := DiagnoseOptionalParameterDefaults(&ast.ProcedureDeclaration{
		Parameters: []*ast.Parameter{{Optional: true, Default: expression}},
	}, scope)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM027" {
		t.Fatalf("diagnostics = %+v, want SEM027", diagnostics)
	}
}
