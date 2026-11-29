package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func TestParsePublicEventDeclaration(t *testing.T) {
	src := "Public Event Completed(ByVal result As Long, Optional message As String = \"\")\n"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diagnostics := New(tokens).ParseModule("Events", ast.ClassModule)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.EventDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Access != ast.PublicAccess || decl.Name != "Completed" || len(decl.Parameters) != 2 {
		t.Fatalf("unexpected event declaration: %#v", decl)
	}
	if decl.Parameters[0].Passing != ast.ByVal || decl.Parameters[0].Type.Name != "Long" ||
		!decl.Parameters[1].Optional || decl.Parameters[1].Default == nil {
		t.Fatalf("unexpected event parameters: %#v", decl.Parameters)
	}
}

func TestParsePrivateEventWithoutParameters(t *testing.T) {
	tokens, _ := lexer.New("Private Event Reset\n").Scan()
	module, diagnostics := New(tokens).ParseModule("Events", ast.ClassModule)
	if len(diagnostics) != 0 || len(module.Declarations) != 1 {
		t.Fatalf("module=%#v diagnostics=%+v", module, diagnostics)
	}
	decl, ok := module.Declarations[0].(*ast.EventDeclaration)
	if !ok || decl.Access != ast.PrivateAccess || decl.Name != "Reset" || len(decl.Parameters) != 0 {
		t.Fatalf("unexpected event: %#v", module.Declarations[0])
	}
}
