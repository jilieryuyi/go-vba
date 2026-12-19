package semantic

// ---- Consolidated from option_explicit_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestDiagnoseUndeclaredIdentifiersRequiresOptionExplicit(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 2, Column: 1}, End: source.Position{Line: 2, Column: 6}}
	node := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "missing"}
	bindings := []IdentifierBinding{{Name: "missing", Node: node}}
	if diagnostics := DiagnoseUndeclaredIdentifiers(bindings, ModuleOptions{}); len(diagnostics) != 0 {
		t.Fatalf("Option Explicit Off diagnostics = %+v", diagnostics)
	}
	diagnostics := DiagnoseUndeclaredIdentifiers(bindings, ModuleOptions{Explicit: true})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM007" || !diagnostics[0].IsValid() || diagnostics[0].Span != span {
		t.Fatalf("Option Explicit diagnostics = %+v", diagnostics)
	}
}

func TestDiagnoseUndeclaredIdentifiersSkipsResolvedAndMe(t *testing.T) {
	scope := NewScope("Class1", ClassScope, nil)
	declared := &Symbol{Name: "value", Kind: VariableSymbol}
	if err := scope.Declare(declared); err != nil {
		t.Fatal(err)
	}
	bindings := []IdentifierBinding{
		{Name: "value", Symbol: declared, Node: &ast.IdentifierExpression{Name: "value"}},
		{Name: "Me", Node: &ast.IdentifierExpression{Name: "Me"}},
		{Name: "unknown", Node: &ast.IdentifierExpression{Name: "unknown"}},
	}
	diagnostics := DiagnoseUndeclaredIdentifiers(bindings, ModuleOptions{Explicit: true})
	if len(diagnostics) != 1 || diagnostics[0].Message != "variable or type is not declared: unknown" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
}

func TestResolveAndDiagnoseOptionExplicitCollectsStatementReferences(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	if err := scope.Declare(&Symbol{Name: "known", Kind: VariableSymbol}); err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 1, Column: 9}, End: source.Position{Line: 1, Column: 16}}
	statements := []ast.Statement{
		&ast.AssignmentStatement{
			Target: &ast.IdentifierExpression{Name: "known"},
			Value:  &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "missing"},
		},
	}
	diagnostics := ResolveAndDiagnoseOptionExplicit(statements, scope, ModuleOptions{Explicit: true})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM007" || diagnostics[0].Message != "variable or type is not declared: missing" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
}


// ---- Consolidated from options_test.go ----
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
