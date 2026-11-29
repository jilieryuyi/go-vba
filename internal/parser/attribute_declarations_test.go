package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func TestParseModuleAttributes(t *testing.T) {
	src := "Attribute VB_Name = \"Module1\"\nAttribute VB_Description = \"Utilities\"\nAttribute Worker.VB_Description = \"Background worker\"\n"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diagnostics := New(tokens).ParseModule("Module1", ast.StandardModule)
	if len(diagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", diagnostics)
	}
	if len(module.Attributes) != 3 {
		t.Fatalf("got %d attributes", len(module.Attributes))
	}
	want := []string{"VB_Name", "VB_Description", "Worker.VB_Description"}
	for i, attribute := range module.Attributes {
		if attribute.Name != want[i] {
			t.Errorf("attribute[%d].Name = %q, want %q", i, attribute.Name, want[i])
		}
		if _, ok := attribute.Value.(*ast.LiteralExpression); !ok {
			t.Errorf("attribute[%d].Value type = %T, want literal", i, attribute.Value)
		}
	}
}

func TestAttributeMissingEqualsReportsDiagnosticAndRecovers(t *testing.T) {
	tokens, lexDiags := lexer.New("Attribute VB_Name \"Module1\"\nDim count As Long\n").Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diagnostics := New(tokens).ParseModule("Broken", ast.StandardModule)
	if len(diagnostics) == 0 {
		t.Fatal("expected Attribute syntax diagnostic")
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("expected parser to continue with following declaration, got %d", len(module.Declarations))
	}
}
