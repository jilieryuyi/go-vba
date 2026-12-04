package project

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestLoadSourcesBuildsProjectAndModuleIndexes(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Accounting", "{PROJECT-1}", []ModuleSource{
		{Name: "Common", Kind: ast.StandardModule, Path: "src/Common.bas", Text: "Option Explicit\nPublic Function Tax() As Long\nTax = 5\nEnd Function"},
		{Name: "Invoice", Kind: ast.ClassModule, Path: "src/Invoice.cls", Text: "Private total As Long\nPublic Property Get Total() As Long\nTotal = total\nEnd Property"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if loaded == nil || loaded.Name != "Accounting" || loaded.GUID != "{PROJECT-1}" {
		t.Fatalf("loaded project = %#v", loaded)
	}
	if len(loaded.Modules) != 2 {
		t.Fatalf("module count = %d, want 2", len(loaded.Modules))
	}
	common, ok := loaded.FindModule("common")
	if !ok || common.SourcePath != "src/Common.bas" || common.Class != nil {
		t.Fatalf("standard module metadata = %#v, %v", common, ok)
	}
	invoice, ok := loaded.FindModule("INVOICE")
	if !ok || invoice.Class == nil || invoice.Class.Module != invoice {
		t.Fatalf("class module metadata = %#v, %v", invoice, ok)
	}
	if got := len(common.FindProcedures("tax")); got != 1 {
		t.Fatalf("Tax procedure count = %d, want 1", got)
	}
}

func TestLoadSourcesIsAtomicOnSyntaxDiagnostics(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Broken", "", []ModuleSource{
		{Name: "Good", Kind: ast.StandardModule, Text: "Public Sub Run()\nEnd Sub"},
		{Name: "Bad", Kind: ast.StandardModule, Text: "not a declaration\nDim value As Long"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if loaded != nil {
		t.Fatalf("invalid source set published a project: %#v", loaded)
	}
	if len(diagnostics) == 0 || diagnostics[0].Severity != source.SeverityError {
		t.Fatalf("diagnostics = %+v, want parser error", diagnostics)
	}
}

func TestLoadSourcesRejectsDuplicateModuleNamesBeforePublishing(t *testing.T) {
	loaded, _, err := LoadSources("Duplicate", "", []ModuleSource{
		{Name: "Core", Kind: ast.StandardModule, Text: "Option Explicit"},
		{Name: "core", Kind: ast.ClassModule, Text: "Option Explicit"},
	})
	if err == nil {
		t.Fatal("expected duplicate module error")
	}
	if loaded != nil {
		t.Fatalf("duplicate source set published a project: %#v", loaded)
	}
}

func TestLoadSourcesRejectsEmptyProjectAndModuleNames(t *testing.T) {
	if loaded, _, err := LoadSources(" ", "", nil); err == nil || loaded != nil {
		t.Fatalf("empty project name: project=%#v err=%v", loaded, err)
	}
	if loaded, _, err := LoadSources("Valid", "", []ModuleSource{{Text: "Option Explicit"}}); err == nil || loaded != nil {
		t.Fatalf("empty module name: project=%#v err=%v", loaded, err)
	}
}

func TestLoadSourcesPreservesLexerDiagnosticsAndDoesNotPublish(t *testing.T) {
	loaded, diagnostics, err := LoadSources("LexicalError", "", []ModuleSource{
		{Name: "Broken", Kind: ast.StandardModule, Text: "Public Sub Run()\nDim value As Long\nvalue = \"unterminated\nEnd Sub"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if loaded != nil {
		t.Fatalf("lexically invalid source published a project: %#v", loaded)
	}
	if len(diagnostics) == 0 {
		t.Fatal("expected lexer/parser diagnostics")
	}
}
