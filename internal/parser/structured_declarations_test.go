package parser

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func parseModuleForStructuredTests(t *testing.T, src string) (*ast.Module, []string) {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("Declarations", ast.StandardModule)
	messages := make([]string, len(diags))
	for i, d := range diags {
		messages[i] = d.Code + ": " + d.Message
	}
	return module, messages
}

func TestParseEnumDeclaration(t *testing.T) {
	src := "Public Enum Color\n    Red = 1\n    Green = 2\n    Blue\nEnd Enum\n"
	module, diagnostics := parseModuleForStructuredTests(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.EnumDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Name != "Color" || decl.Access != ast.PublicAccess || len(decl.Members) != 3 {
		t.Fatalf("unexpected enum: %#v", decl)
	}
	if decl.Members[0].Name != "Red" || decl.Members[0].Value == nil ||
		decl.Members[1].Name != "Green" || decl.Members[1].Value == nil ||
		decl.Members[2].Name != "Blue" || decl.Members[2].Value != nil {
		t.Fatalf("unexpected enum members: %#v", decl.Members)
	}
}

func TestParseUserDefinedTypeDeclaration(t *testing.T) {
	src := "Private Type Customer\n    Id As Long\n    Name As String * 12\n    Scores(0 To 2) As Double\nEnd Type\n"
	module, diagnostics := parseModuleForStructuredTests(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.UserTypeDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Name != "Customer" || decl.Access != ast.PrivateAccess || len(decl.Fields) != 3 {
		t.Fatalf("unexpected user type: %#v", decl)
	}
	if decl.Fields[0].Name != "Id" || decl.Fields[0].Type.Name != "Long" ||
		decl.Fields[1].Name != "Name" || decl.Fields[1].Type.Name != "String" || decl.Fields[1].Type.FixedLength == nil {
		t.Fatalf("unexpected fields: %#v", decl.Fields)
	}
	if decl.Fields[2].Name != "Scores" || !decl.Fields[2].IsArray || len(decl.Fields[2].Dimensions) != 1 || decl.Fields[2].Type.Name != "Double" {
		t.Fatalf("unexpected array field: %#v", decl.Fields[2])
	}
	wantFieldEnd := strings.Index(src, "Scores(0 To 2) As Double") + len("Scores(0 To 2) As Double")
	if got := decl.Fields[2].GetSpan().End.Offset; got != wantFieldEnd {
		t.Errorf("array field span ends at byte %d, want %d (after its As Double type)", got, wantFieldEnd)
	}
	if decl.Fields[1].Type.FixedLength == nil {
		t.Fatal("fixed String length expression was not retained")
	}
}

func TestStructuredDeclarationRecoveryKeepsFollowingDeclaration(t *testing.T) {
	src := "Public Enum Broken\n    First =\nEnd Enum\nPrivate Type Valid\n    Value As Long\nEnd Type\n"
	module, diagnostics := parseModuleForStructuredTests(t, src)
	if len(diagnostics) == 0 {
		t.Fatal("expected diagnostic for malformed enum member")
	}
	if len(module.Declarations) != 2 {
		t.Fatalf("got %d declarations after recovery: %#v", len(module.Declarations), module.Declarations)
	}
	if decl, ok := module.Declarations[1].(*ast.UserTypeDeclaration); !ok || decl.Name != "Valid" {
		t.Fatalf("following declaration was not preserved: %#v", module.Declarations[1])
	}
}

func TestMissingEndEnumProducesDiagnostic(t *testing.T) {
	module, diagnostics := parseModuleForStructuredTests(t, "Enum State\n    Ready = 1\n")
	if len(module.Declarations) != 1 || len(diagnostics) == 0 {
		t.Fatalf("module=%#v diagnostics=%v", module, diagnostics)
	}
}

func TestParseFixedStringLengthMustBePresent(t *testing.T) {
	module, diagnostics := parseModuleForStructuredTests(t, "Type T\n Text As String * 24\nEnd Type\n")
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	decl := module.Declarations[0].(*ast.UserTypeDeclaration)
	if decl.Fields[0].Type.FixedLength == nil {
		t.Fatal("fixed String length expression was not retained in AST")
	}
}
