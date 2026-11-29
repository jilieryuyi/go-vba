package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func parseExternalModule(t *testing.T, input string) (*ast.Module, []string) {
	t.Helper()
	tokens, lexDiags := lexer.New(input).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("External", ast.StandardModule)
	messages := make([]string, len(diags))
	for i, d := range diags {
		messages[i] = d.Code + ": " + d.Message
	}
	return module, messages
}

func TestParseDeclarePtrSafeFunctionWithAlias(t *testing.T) {
	src := "Private Declare PtrSafe Function GetUserName Lib \"kernel32\" Alias \"GetUserNameW\" (ByVal buffer As String, ByRef size As Long) As Long\n"
	module, diagnostics := parseExternalModule(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.ExternalDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Access != ast.PrivateAccess || !decl.IsPtrSafe || !decl.IsFunction ||
		decl.Name != "GetUserName" || decl.Library != "kernel32" || decl.Alias != "GetUserNameW" {
		t.Fatalf("unexpected external declaration: %#v", decl)
	}
	if len(decl.Parameters) != 2 || decl.Parameters[0].Passing != ast.ByVal ||
		decl.Parameters[1].Passing != ast.ByRef || decl.ReturnType == nil || decl.ReturnType.Name != "Long" {
		t.Fatalf("unexpected external signature: %#v", decl)
	}
}

func TestParsePublicDeclareSubWithoutAlias(t *testing.T) {
	src := "Public Declare Sub Sleep Lib \"kernel32\" (ByVal milliseconds As Long)\n"
	module, diagnostics := parseExternalModule(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.ExternalDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Access != ast.PublicAccess || decl.IsFunction || decl.Name != "Sleep" ||
		decl.Library != "kernel32" || len(decl.Parameters) != 1 || decl.ReturnType != nil {
		t.Fatalf("unexpected Declare Sub: %#v", decl)
	}
}

func TestDeclareRequiresLibraryString(t *testing.T) {
	module, diagnostics := parseExternalModule(t, "Declare Function MissingLib() As Long\n")
	if len(module.Declarations) != 1 || len(diagnostics) == 0 {
		t.Fatalf("module=%#v diagnostics=%v", module, diagnostics)
	}
}

func TestDeclareSubRejectsReturnType(t *testing.T) {
	module, diagnostics := parseExternalModule(t, "Declare Sub Invalid Lib \"kernel32\"() As Long\n")
	if len(module.Declarations) != 1 || len(diagnostics) == 0 {
		t.Fatalf("module=%#v diagnostics=%v", module, diagnostics)
	}
}
