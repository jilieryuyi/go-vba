package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestDiagnoseParameterSignaturesForHostConstructedAST(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 3, Column: 5}, End: source.Position{Line: 3, Column: 18}}
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		want       string
	}{
		{"required after optional", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Optional: true, Type: variantType}, {NodeBase: ast.NodeBase{Span: span}, Type: longType}}, "SEM023"},
		{"ParamArray with Optional", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Optional: true, Type: variantType}, {NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: variantType}}, "SEM018"},
		{"ParamArray not final", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: variantType}, {NodeBase: ast.NodeBase{Span: span}, Type: longType}}, "SEM019"},
		{"ParamArray wrong type", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: longType}}, "SEM020"},
		{"ParamArray missing suffix", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, Type: variantType}}, "SEM021"},
		{"Optional non-Variant without default", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Optional: true, Type: longType}}, "SEM024"},
		{"default without Optional", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Type: longType, Default: &ast.LiteralExpression{}}}, "SEM025"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diagnostics := DiagnoseParameterSignatures(&ast.ProcedureDeclaration{Parameters: tc.parameters})
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == tc.want {
					if !diagnostic.Span.IsValid() {
						t.Fatalf("invalid diagnostic span: %+v", diagnostic)
					}
					return
				}
			}
			t.Fatalf("missing %s diagnostic: %+v", tc.want, diagnostics)
		})
	}
}

func TestAnalyzeProjectSemanticsValidatesHostConstructedProcedureParameters(t *testing.T) {
	model, err := project.New("HostAST")
	if err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 1, Column: 10}, End: source.Position{Line: 1, Column: 25}}
	module := &ast.Module{Name: "Module1", Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Name: "Run", Parameters: []*ast.Parameter{
			{NodeBase: ast.NodeBase{Span: span}, Name: "value", Optional: true, Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM024" && diagnostic.Span.IsValid() {
			return
		}
	}
	t.Fatalf("expected SEM024 with source span, got %+v", analysis.Diagnostics)
}

func TestDiagnoseParameterSignaturesAcceptsValidForms(t *testing.T) {
	variant := &ast.TypeReference{Name: "Variant", IsVariant: true}
	long := &ast.TypeReference{Name: "Long"}
	cases := [][]*ast.Parameter{
		{{Optional: true, Type: variant}, {Optional: true, Type: long, Default: &ast.LiteralExpression{}}},
		{{Type: long}, {ParamArray: true, IsArray: true, Type: variant}},
		{{Optional: true, Type: variant}},
	}
	for i, parameters := range cases {
		if diagnostics := DiagnoseParameterSignatures(&ast.ProcedureDeclaration{Parameters: parameters}); len(diagnostics) != 0 {
			t.Fatalf("case %d diagnostics: %+v", i, diagnostics)
		}
	}
}




func TestDiagnoseParameterSignaturesRejectsPropertyParamArray(t *testing.T) {
	variant := &ast.TypeReference{Name: "Variant", IsVariant: true}
	for _, kind := range []ast.ProcedureKind{ast.PropertyGetProcedure, ast.PropertyLetProcedure, ast.PropertySetProcedure} {
		declaration := &ast.ProcedureDeclaration{
			Kind: kind,
			Parameters: []*ast.Parameter{
				{ParamArray: true, IsArray: true, Passing: ast.ByVal, Type: variant},
				{Type: &ast.TypeReference{Name: "Long"}},
			},
		}
		diagnostics := DiagnoseParameterSignatures(declaration)
		found := false
		for _, diagnostic := range diagnostics {
			if diagnostic.Code == "SEM026" {
				found = true
			}
		}
		if !found {
			t.Fatalf("property kind %v: missing SEM026 in %+v", kind, diagnostics)
		}
	}
}
