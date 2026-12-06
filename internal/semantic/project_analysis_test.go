package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestAnalyzeProjectSemanticsUsesBuiltinsAndDiagnosesUnknownNames(t *testing.T) {
	model, err := project.New("Demo")
	if err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "Run",
		Body: []ast.Statement{
			&ast.ExpressionStatement{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Expression: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.IdentifierExpression{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Name:     "Len",
					},
					Arguments: []*ast.Argument{{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Value: &ast.IdentifierExpression{
							NodeBase: ast.NodeBase{Span: testSpan()},
							Name:     "missingValue",
						},
					}},
				},
			},
		},
	}
	module := &ast.Module{
		Name:    "Module1",
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "count",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
			procedure,
		},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if got := analysis.ModuleOptions["module1"]; !got.Explicit {
		t.Fatalf("Option Explicit = false, want true")
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %d, want 1: %#v", len(analysis.Diagnostics), analysis.Diagnostics)
	}
	if analysis.Diagnostics[0].Code != "SEM007" || analysis.Diagnostics[0].Message != "variable or type is not declared: missingValue" {
		t.Fatalf("unexpected diagnostic: %#v", analysis.Diagnostics[0])
	}
	if !IsVBABuiltin("lEn") || IsVBABuiltin("notAFunction") {
		t.Fatal("built-in catalog lookup is not case-insensitive or accepted an unknown name")
	}
}

func TestAnalyzeProjectSemanticsChecksDeclarationTypesAndInitializers(t *testing.T) {
	model, _ := project.New("Demo")
	module := &ast.Module{
		Name:    "Module1",
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "item",
				Type: &ast.TypeReference{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "UnknownType"},
			}}},
			&ast.ConstantDeclaration{
				Name: "Answer",
				Value: &ast.IdentifierExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Name:     "UnknownConstant",
				},
			},
		},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %d, want 2: %#v", len(analysis.Diagnostics), analysis.Diagnostics)
	}
	codes := map[string]int{}
	for _, diagnostic := range analysis.Diagnostics {
		codes[diagnostic.Code]++
	}
	if codes["SEM014"] != 1 || codes["SEM007"] != 1 {
		t.Fatalf("diagnostic codes = %#v, want one SEM014 and one SEM007", codes)
	}
}

func testSpan() source.Span {
	return source.Span{
		Start: source.Position{Line: 1, Column: 1},
		End:   source.Position{Line: 1, Column: 8},
	}
}


func TestValidateProjectSemanticsReturnsAllErrorsAndKeepsAnalysis(t *testing.T) {
	model, err := project.New("Invalid")
	if err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name:    "Module1",
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "item",
				Type: &ast.TypeReference{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "MissingType"},
			}}},
			&ast.ConstantDeclaration{
				Name: "Answer",
				Value: &ast.IdentifierExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Name:     "MissingConstant",
				},
			},
		},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := ValidateProjectSemantics(model)
	if err == nil {
		t.Fatal("expected project validation error")
	}
	if analysis == nil {
		t.Fatal("validation error must retain the analysis result")
	}
	validation, ok := err.(*ProjectValidationError)
	if !ok {
		t.Fatalf("error type = %T, want *ProjectValidationError", err)
	}
	if len(validation.Diagnostics) != 2 {
		t.Fatalf("validation diagnostics = %d, want 2: %#v", len(validation.Diagnostics), validation.Diagnostics)
	}
	for _, diagnostic := range validation.Diagnostics {
		if diagnostic.Severity != source.SeverityError {
			t.Fatalf("validation included non-error diagnostic: %#v", diagnostic)
		}
	}
	if validation.Error() == "" {
		t.Fatal("validation error must have a useful message")
	}
}

func TestValidateProjectSemanticsAcceptsValidProject(t *testing.T) {
	model, err := project.New("Valid")
	if err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name:    "Module1",
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := ValidateProjectSemantics(model)
	if err != nil {
		t.Fatalf("valid project rejected: %v", err)
	}
	if analysis == nil {
		t.Fatal("valid project returned no analysis")
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Severity == source.SeverityError {
			t.Fatalf("valid project has error diagnostic: %#v", diagnostic)
		}
	}
}


func TestAnalyzeProjectSemanticsRejectsInvalidArrayBounds(t *testing.T) {
	model, err := project.New("InvalidArray")
	if err != nil { t.Fatal(err) }
	module := &ast.Module{
		Name: "Module1", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"},
				Dimensions: []*ast.ArrayBound{{Upper: &ast.IdentifierExpression{Name: "Limit"}}},
			}}},
		},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	found := false
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM018" { found = true }
	}
	if !found { t.Fatalf("expected SEM018 array diagnostic, got %#v", analysis.Diagnostics) }
	if _, err := ValidateProjectSemantics(model); err == nil {
		t.Fatal("invalid array declaration must fail project validation")
	}
}

func TestAnalyzeProjectSemanticsAcceptsDynamicArrayDeclaration(t *testing.T) {
	model, err := project.New("DynamicArray")
	if err != nil { t.Fatal(err) }
	module := &ast.Module{
		Name: "Module1", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM018" { t.Fatalf("dynamic array rejected: %#v", diagnostic) }
	}
}


func TestAnalyzeProjectSemanticsIncludesUDTDependencySnapshot(t *testing.T) {
	model, err := project.New("AnalysisUDT")
	if err != nil { t.Fatal(err) }
	module := &ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Envelope",
				Fields: []*ast.VariableDeclarator{{Name:"Payload", Type:&ast.TypeReference{Name:"Payload"}}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Payload",
				Fields: []*ast.VariableDeclarator{{Name:"Text", Type:&ast.TypeReference{Name:"String"}}}},
		},
	}
	if _, err := model.AddModule(module, "Types.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	if analysis.UDTDependencies == nil { t.Fatal("analysis omitted UDT dependency snapshot") }
	if len(analysis.UDTDependencies.Nodes) != 2 || len(analysis.UDTDependencies.Edges) != 1 {
		t.Fatalf("unexpected UDT snapshot: nodes=%d edges=%d", len(analysis.UDTDependencies.Nodes), len(analysis.UDTDependencies.Edges))
	}
	if analysis.UDTDependencies.HasCycles() { t.Fatal("acyclic UDT graph reported a cycle") }
}
