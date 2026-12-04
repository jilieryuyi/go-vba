package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

type projectLoaderMap map[string]string

func (m projectLoaderMap) ReadFile(name string) ([]byte, error) {
	value, ok := m[name]
	if !ok {
		return nil, errors.New("file not found")
	}
	return []byte(value), nil
}

func TestLoadProjectSourcesValidatesOnlyAfterAllModulesAreRegistered(t *testing.T) {
	inputs := []project.ModuleSource{
		{Name: "Constants", Kind: ast.StandardModule, Path: "Constants.bas", Text: "Option Explicit\nPublic Const BaseValue As Long = 40"},
		{Name: "Consumer", Kind: ast.StandardModule, Path: "Consumer.bas", Text: "Option Explicit\nPublic Function ReadValue(Optional value As Long = BaseValue) As Long\nReadValue = value\nEnd Function"},
	}
	model, analysis, diagnostics, err := LoadProjectSources("Complete", "", inputs)
	if err != nil {
		t.Fatalf("load valid cross-module constant default: %v", err)
	}
	if model == nil || analysis == nil {
		t.Fatal("successful load must return both project and semantic analysis")
	}
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected parser diagnostics: %+v", diagnostics)
	}
	if len(model.Modules) != 2 {
		t.Fatalf("module count = %d, want 2", len(model.Modules))
	}
}

func TestLoadProjectSourcesRejectsSemanticErrorsWithoutPublishingProject(t *testing.T) {
	inputs := []project.ModuleSource{
		{Name: "Main", Kind: ast.StandardModule, Text: "Option Explicit\nPublic Sub Run()\nmissingName = 1\nEnd Sub"},
	}
	model, analysis, _, err := LoadProjectSources("Invalid", "", inputs)
	if model != nil {
		t.Fatalf("semantically invalid project was published: %#v", model)
	}
	if analysis == nil {
		t.Fatal("semantic analysis must be retained for diagnostics")
	}
	var validation *ProjectValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ProjectValidationError", err)
	}
	if len(validation.Diagnostics) == 0 || validation.Diagnostics[0].Code != "SEM007" {
		t.Fatalf("validation diagnostics = %+v, want SEM007", validation.Diagnostics)
	}
}

func TestLoadProjectFilesUsesSameValidationBoundary(t *testing.T) {
	files := projectLoaderMap{
		"Constants.bas": "Option Explicit\nPublic Const Answer As Long = 42",
		"Main.bas": "Option Explicit\nPublic Function GetAnswer(Optional value As Long = Answer) As Long\nGetAnswer = value\nEnd Function",
	}
	model, analysis, diagnostics, err := LoadProjectFiles("FromFS", "", files, []string{"Constants.bas", "Main.bas"})
	if err != nil {
		t.Fatalf("load project files: %v", err)
	}
	if model == nil || analysis == nil || len(diagnostics) != 0 {
		t.Fatalf("model=%v analysis=%v diagnostics=%+v", model != nil, analysis != nil, diagnostics)
	}
}

func TestLoadVBAProjectValidatesManifestLoadedModules(t *testing.T) {
	files := projectLoaderMap{
		"Demo.vbp": "Type=Exe\nName=Demo\nModule=Constants; Constants.bas\nModule=Main; Main.bas\n",
		"Constants.bas": "Option Explicit\nPublic Const Answer As Long = 42",
		"Main.bas": "Option Explicit\nPublic Function GetAnswer(Optional value As Long = Answer) As Long\nGetAnswer = value\nEnd Function",
	}
	model, analysis, diagnostics, err := LoadVBAProject("Demo.vbp", files)
	if err != nil {
		t.Fatalf("load VBP: %v", err)
	}
	if model == nil || model.VBP == nil || analysis == nil || len(diagnostics) != 0 {
		t.Fatalf("model=%v manifest=%v analysis=%v diagnostics=%+v", model != nil, model != nil && model.VBP != nil, analysis != nil, diagnostics)
	}
}

func TestLoadProjectSourcesDoesNotPublishSyntaxInvalidProject(t *testing.T) {
	model, analysis, diagnostics, err := LoadProjectSources("SyntaxBroken", "", []project.ModuleSource{
		{Name: "Main", Kind: ast.StandardModule, Text: "not a declaration"},
	})
	if err != nil {
		t.Fatalf("syntax diagnostics should remain diagnostic results, got error: %v", err)
	}
	if model != nil || analysis != nil || len(diagnostics) == 0 || diagnostics[0].Severity != source.SeverityError {
		t.Fatalf("model=%v analysis=%v diagnostics=%+v", model != nil, analysis != nil, diagnostics)
	}
}
