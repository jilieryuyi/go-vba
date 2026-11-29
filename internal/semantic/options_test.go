package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
)

func parseOptionsModule(t *testing.T, name, sourceText string) *ast.Module {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(sourceText).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, diagnostics := parser.New(tokens).ParseModule(name, ast.StandardModule)
	if len(diagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", diagnostics)
	}
	return module
}

func TestAnalyzeModuleOptionsDefaultsAndExplicitSettings(t *testing.T) {
	module := parseOptionsModule(t, "Options", "Option Explicit\nOption Compare Text\nOption Base 1")
	options, diagnostics := AnalyzeModuleOptions(module)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if !options.Explicit || options.Compare != CompareText || options.Base != 1 {
		t.Fatalf("options = %#v", options)
	}

	defaults, diagnostics := AnalyzeModuleOptions(&ast.Module{Name: "Defaults"})
	if len(diagnostics) != 0 {
		t.Fatalf("default diagnostics: %+v", diagnostics)
	}
	if defaults.Explicit || defaults.Compare != CompareBinary || defaults.Base != 0 {
		t.Fatalf("default options = %#v", defaults)
	}
}

func TestAnalyzeModuleOptionsSupportsDatabaseCompare(t *testing.T) {
	module := parseOptionsModule(t, "AccessModule", "Option Compare Database")
	options, diagnostics := AnalyzeModuleOptions(module)
	if len(diagnostics) != 0 || options.Compare != CompareDatabase {
		t.Fatalf("options = %#v diagnostics = %+v", options, diagnostics)
	}
}

func TestAnalyzeModuleOptionsReportsInvalidAndDuplicateOptions(t *testing.T) {
	module := parseOptionsModule(t, "Broken", "Option Explicit\nOption Explicit\nOption Compare Locale\nOption Base 2\nOption Mystery")
	_, diagnostics := AnalyzeModuleOptions(module)
	if len(diagnostics) != 4 {
		t.Fatalf("got %d diagnostics: %+v", len(diagnostics), diagnostics)
	}
	wantCodes := []string{"SEM002", "SEM004", "SEM005", "SEM006"}
	for i, want := range wantCodes {
		if diagnostics[i].Code != want || !diagnostics[i].IsValid() {
			t.Errorf("diagnostic[%d] = %#v, want valid %s", i, diagnostics[i], want)
		}
	}
}

func TestAnalyzeModuleOptionsIsCaseInsensitive(t *testing.T) {
	module := parseOptionsModule(t, "Mixed", "oPtIoN eXpLiCiT\nOPTION compare binary\noption BASE 0")
	options, diagnostics := AnalyzeModuleOptions(module)
	if len(diagnostics) != 0 || !options.Explicit || options.Compare != CompareBinary || options.Base != 0 {
		t.Fatalf("options = %#v diagnostics = %+v", options, diagnostics)
	}
}

func TestAnalyzeProjectOptionsKeepsModuleSettingsSeparate(t *testing.T) {
	first := parseOptionsModule(t, "First", "Option Explicit\nOption Base 1")
	second := parseOptionsModule(t, "Second", "Option Compare Text")
	options, diagnostics := AnalyzeProjectOptions([]*ast.Module{first, second})
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if !options["first"].Explicit || options["first"].Base != 1 {
		t.Fatalf("first options = %#v", options["first"])
	}
	if options["second"].Explicit || options["second"].Compare != CompareText || options["second"].Base != 0 {
		t.Fatalf("second options = %#v", options["second"])
	}
}

func TestAnalyzeModuleOptionsNilModuleReturnsDiagnostic(t *testing.T) {
	_, diagnostics := AnalyzeModuleOptions(nil)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM001" || !diagnostics[0].IsValid() {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
}

func TestAnalyzeModuleOptionsSupportsPrivateModule(t *testing.T) {
	module := parseOptionsModule(t, "PrivateModule", "Option Private Module")
	options, diagnostics := AnalyzeModuleOptions(module)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if !options.PrivateModule {
		t.Fatalf("PrivateModule = false, want true")
	}
}

func TestAnalyzeModuleOptionsRejectsIncompletePrivateOption(t *testing.T) {
	module := parseOptionsModule(t, "InvalidPrivate", "Option Private")
	_, diagnostics := AnalyzeModuleOptions(module)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM011" || !diagnostics[0].IsValid() {
		t.Fatalf("diagnostics = %+v, want one valid SEM011", diagnostics)
	}
}
