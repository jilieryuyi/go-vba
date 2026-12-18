package parser

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func parseDeclaration(t *testing.T, src string) ast.Declaration {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	decl, diags := New(tokens).ParseDeclaration()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if decl == nil {
		t.Fatal("declaration is nil")
	}
	return decl
}

func TestParseDimDeclarationWithMultipleVariables(t *testing.T) {
	decl := parseDeclaration(t, "Dim count As Long, title As String").(*ast.VariableDeclaration)
	if len(decl.Variables) != 2 {
		t.Fatalf("got %d variables", len(decl.Variables))
	}
	if decl.Variables[0].Name != "count" || decl.Variables[0].Type.Name != "Long" {
		t.Fatalf("unexpected first variable: %#v", decl.Variables[0])
	}
	if decl.Variables[1].Name != "title" || decl.Variables[1].Type.Name != "String" {
		t.Fatalf("unexpected second variable: %#v", decl.Variables[1])
	}
}

func TestParseAccessAndWithEvents(t *testing.T) {
	decl := parseDeclaration(t, "Private Dim WithEvents app As Object").(*ast.VariableDeclaration)
	if decl.Access != ast.PrivateAccess || !decl.IsWithEvents {
		t.Fatalf("unexpected declaration flags: %#v", decl)
	}
}

func TestParseStaticDeclaration(t *testing.T) {
	decl := parseDeclaration(t, "Static counter As Long").(*ast.VariableDeclaration)
	if !decl.IsStatic || len(decl.Variables) != 1 || decl.Variables[0].Name != "counter" {
		t.Fatalf("unexpected static declaration: %#v", decl)
	}
}

func TestParseArrayBounds(t *testing.T) {
	src := "Dim matrix(0 To 3, 1 To 5) As Double"
	decl := parseDeclaration(t, src).(*ast.VariableDeclaration)
	dims := decl.Variables[0].Dimensions
	if len(dims) != 2 || dims[0].Lower == nil || dims[1].Lower == nil {
		t.Fatalf("unexpected dimensions: %#v", dims)
	}
	wantEnd := strings.Index(src, "matrix(0 To 3, 1 To 5) As Double") + len("matrix(0 To 3, 1 To 5) As Double")
	if got := decl.Variables[0].GetSpan().End.Offset; got != wantEnd {
		t.Errorf("array declarator span ends at byte %d, want %d (after its As Double type)", got, wantEnd)
	}
}

func TestParseConstantDeclaration(t *testing.T) {
	decl := parseDeclaration(t, "Public Const MaxItems As Long = 100").(*ast.ConstantDeclaration)
	if decl.Access != ast.PublicAccess || decl.Name != "MaxItems" || decl.Type.Name != "Long" || decl.Value == nil {
		t.Fatalf("unexpected constant declaration: %#v", decl)
	}
}

func TestParseAsNewObjectVariable(t *testing.T) {
	decl := parseDeclaration(t, "Dim node As New TreeNode").(*ast.VariableDeclaration)
	if len(decl.Variables) != 1 {
		t.Fatalf("got %d variables", len(decl.Variables))
	}
	variable := decl.Variables[0]
	if !variable.IsAsNew || variable.Type == nil || variable.Type.Name != "TreeNode" {
		t.Fatalf("unexpected As New declarator: %#v", variable)
	}
}
