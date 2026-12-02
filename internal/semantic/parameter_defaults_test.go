package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestDiagnoseOptionalParameterDefaults(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 2, Column: 20}, End: source.Position{Line: 2, Column: 30}}
	literal := &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: span}}
	scope := NewScope("Module1", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	_ = scope.Declare(&Symbol{Name: "Mode", Kind: EnumSymbol})
	_ = scope.Declare(&Symbol{Name: "Fast", Kind: EnumMemberSymbol, ContainerName: "Mode", Node: &ast.EnumMember{Name: "Fast"}})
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
		{"constant arithmetic", &ast.BinaryExpression{NodeBase: ast.NodeBase{Span: span}, Left: literal, Right: &ast.IdentifierExpression{Name: "DefaultSize"}}, false},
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
