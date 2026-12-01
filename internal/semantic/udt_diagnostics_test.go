package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestDiagnoseDeclarationTypesReportsDuplicateUDTFieldsCaseInsensitively(t *testing.T) {
	model, err := project.New("UDT")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.AddModule(&ast.Module{Name: "Types", Kind: ast.StandardModule}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	first := &ast.VariableDeclarator{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}
	duplicate := &ast.VariableDeclarator{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "value",
		Type:     &ast.TypeReference{Name: "Double"},
	}
	declaration := &ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{first, duplicate}}
	diagnostics := DiagnoseDeclarationTypes("Types", declaration, analysis.Scopes)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM017" {
		t.Fatalf("diagnostics = %#v, want one SEM017 duplicate-field diagnostic", diagnostics)
	}
	if diagnostics[0].Span != duplicate.GetSpan() {
		t.Fatalf("duplicate diagnostic span = %#v, want %#v", diagnostics[0].Span, duplicate.GetSpan())
	}
}
