package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestAnalyzeProjectSemanticsReportsDuplicateUDTFieldsCaseInsensitively(t *testing.T) {
	model, err := project.New("UDT")
	if err != nil {
		t.Fatal(err)
	}
	first := &ast.VariableDeclarator{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}
	duplicate := &ast.VariableDeclarator{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "value",
		Type:     &ast.TypeReference{Name: "Double"},
	}
	if _, err := model.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{first, duplicate}},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM017" {
			found = true
			if diagnostic.Span != duplicate.GetSpan() {
				t.Fatalf("duplicate diagnostic span = %#v, want %#v", diagnostic.Span, duplicate.GetSpan())
			}
		}
	}
	if !found {
		t.Fatalf("expected SEM017 duplicate UDT field diagnostic, got %#v", analysis.Diagnostics)
	}
}
