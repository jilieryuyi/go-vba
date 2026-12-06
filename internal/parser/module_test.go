package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func TestParseModuleOptionsDeclarationsAndProcedures(t *testing.T) {
	src := "Option Explicit\nOption Base 1\nPrivate count As Long\nPublic Const Limit As Long = 20\nPublic Sub Reset()\ncount = 0\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("Module1", ast.StandardModule)
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if module.Name != "Module1" || module.Kind != ast.StandardModule {
		t.Fatalf("unexpected module identity: %#v", module)
	}
	if len(module.Options) != 2 || module.Options[0].Name != "Explicit" || module.Options[1].Name != "Base" {
		t.Fatalf("unexpected options: %#v", module.Options)
	}
	if len(module.Declarations) != 3 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	if _, ok := module.Declarations[0].(*ast.VariableDeclaration); !ok {
		t.Fatalf("first declaration = %T, want variable", module.Declarations[0])
	}
	if _, ok := module.Declarations[1].(*ast.ConstantDeclaration); !ok {
		t.Fatalf("second declaration = %T, want constant", module.Declarations[1])
	}
	if proc, ok := module.Declarations[2].(*ast.ProcedureDeclaration); !ok || proc.Name != "Reset" {
		t.Fatalf("third declaration = %#v, want Reset procedure", module.Declarations[2])
	}
}

func TestParseStaticProcedure(t *testing.T) {
	tokens, _ := lexer.New("Static Function NextId() As Long\nEnd Function").Scan()
	proc, diags := New(tokens).ParseProcedureDeclaration()
	if len(diags) != 0 || proc == nil || !proc.IsStatic {
		t.Fatalf("proc=%#v diagnostics=%+v", proc, diags)
	}
}

func TestModuleReportsUnexpectedDeclarationToken(t *testing.T) {
	tokens, _ := lexer.New("nonsense\nDim value As Long").Scan()
	module, diags := New(tokens).ParseModule("Broken", ast.StandardModule)
	if module == nil || len(diags) == 0 {
		t.Fatalf("module=%#v diagnostics=%+v", module, diags)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations after recovery", len(module.Declarations))
	}
}

func TestParseProcedureLocalDeclarations(t *testing.T) {
	src := "Sub Work()\nDim count As Long, name As String\nStatic calls As Long\nConst Limit As Long = 10\ncount = count + 1\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	proc, diags := New(tokens).ParseProcedureDeclaration()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if proc == nil || len(proc.Body) != 4 {
		t.Fatalf("procedure body = %#v", proc)
	}
	first, ok := proc.Body[0].(*ast.LocalDeclarationStatement)
	if !ok {
		t.Fatalf("first body node = %T, want local declaration", proc.Body[0])
	}
	vars, ok := first.Declaration.(*ast.VariableDeclaration)
	if !ok || len(vars.Variables) != 2 {
		t.Fatalf("Dim declaration = %#v", first.Declaration)
	}
	second := proc.Body[1].(*ast.LocalDeclarationStatement).Declaration.(*ast.VariableDeclaration)
	if !second.IsStatic || second.Variables[0].Name != "calls" {
		t.Fatalf("Static declaration = %#v", second)
	}
	third := proc.Body[2].(*ast.LocalDeclarationStatement).Declaration.(*ast.ConstantDeclaration)
	if third.Name != "Limit" {
		t.Fatalf("Const declaration = %#v", third)
	}
}

func TestParseModuleImplementsStatements(t *testing.T) {
	src := "Implements IReadable\nImplements IWritable\nPublic Sub Read()\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("Document", ast.ClassModule)
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if len(module.Implements) != 2 || module.Implements[0] != "IReadable" || module.Implements[1] != "IWritable" {
		t.Fatalf("Implements declarations = %#v", module.Implements)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("declarations = %d, want 1", len(module.Declarations))
	}
}

func TestParseModuleRejectsMissingImplementsTarget(t *testing.T) {
	tokens, _ := lexer.New("Implements\nDim value As Long").Scan()
	module, diags := New(tokens).ParseModule("Broken", ast.ClassModule)
	if module == nil || len(diags) == 0 {
		t.Fatalf("module=%#v diagnostics=%+v, want missing target diagnostic", module, diags)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("declarations after recovery = %d, want 1", len(module.Declarations))
	}
}

func TestParseModuleProjectQualifiedImplements(t *testing.T) {
	src := "Implements BridgeAlias.OwnerAlias.IReader\nPublic Sub Read()\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("ReaderAdapter", ast.ClassModule)
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if len(module.Implements) != 1 || module.Implements[0] != "BridgeAlias.OwnerAlias.IReader" {
		t.Fatalf("qualified Implements = %#v", module.Implements)
	}
}
