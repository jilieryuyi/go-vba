package semantic

import (
	"errors"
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

func TestAnalyzeProjectSemanticsResolvesReferencedUDTFieldsInRegistry(t *testing.T) {
	library, err := project.New("ReferencedTypes")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{REFERENCED-TYPES}"
	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Payload",
				Fields: []*ast.VariableDeclarator{{
					Name: "Text", Type: &ast.TypeReference{Name: "String"},
				}},
			},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("DataLib", library); err != nil {
		t.Fatal(err)
	}
	field := &ast.VariableDeclarator{
		Name: "Body", Type: &ast.TypeReference{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Payload"},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Envelope", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Message",
				Fields: []*ast.VariableDeclarator{field},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Current", Type: &ast.TypeReference{Name: "Payload"},
			}}},
		},
	}, "Envelope.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM014" || diagnostic.Code == "SEM016" {
			t.Fatalf("referenced UDT field was not resolved: %#v", diagnostic)
		}
	}
	descriptors := analysis.Scopes.LookupTypesByName("Message")
	if len(descriptors) != 1 || len(descriptors[0].Fields) != 1 {
		t.Fatalf("Message descriptors = %#v", descriptors)
	}
	resolvedField := descriptors[0].Fields[0]
	if !resolvedField.TypeResolved {
		t.Fatalf("referenced field remains unresolved: %#v", resolvedField)
	}
	if resolvedField.Type.Kind != UserDefinedType ||
		resolvedField.Type.Name != "Payload" ||
		resolvedField.Type.ProjectIdentity != library.Identity() ||
		resolvedField.Type.ModuleName != "Types" {
		t.Fatalf("referenced field type lost owner identity: %#v", resolvedField.Type)
	}
	if resolvedField.Type.Symbol == nil || resolvedField.Type.Symbol.ProjectIdentity != library.Identity() {
		t.Fatalf("referenced field type lost declaration symbol identity: %#v", resolvedField.Type)
	}
	// The consumer registry must also expose the referenced type descriptor
	// by its canonical source identity, not merely return a foreign Symbol.
	importedDescriptor, ok := analysis.Scopes.LookupType(resolvedField.Type.Identity())
	if !ok {
		t.Fatal("referenced Payload descriptor is missing from consumer TypeRegistry")
	}
	if importedDescriptor.Symbol != resolvedField.Type.Symbol || importedDescriptor.Resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("referenced descriptor lost source ownership: %#v", importedDescriptor)
	}
	if len(importedDescriptor.Fields) != 1 || importedDescriptor.Fields[0].Name != "Text" ||
		!importedDescriptor.Fields[0].TypeResolved || importedDescriptor.Fields[0].Type.Kind != IntrinsicType {
		t.Fatalf("referenced UDT field metadata was not indexed: %#v", importedDescriptor.Fields)
	}

	moduleScope, ok := analysis.Scopes.ModuleScope("Envelope")
	if !ok {
		t.Fatal("consumer module scope missing")
	}
	current, ok := moduleScope.LookupLocal("Current")
	if !ok || current.DeclaredType == nil {
		t.Fatalf("consumer variable type was not rebound after reference import: %#v", current)
	}
	if current.DeclaredType.ProjectIdentity != library.Identity() ||
		current.DeclaredType.ModuleName != "Types" ||
		current.DeclaredType.Symbol != resolvedField.Type.Symbol {
		t.Fatalf("consumer variable lost referenced type identity: %#v", current.DeclaredType)
	}
}

func TestAnalyzeProjectSemanticsResolvesNestedReferencedUDTFieldTypes(t *testing.T) {
	base, err := project.New("BaseTypes")
	if err != nil { t.Fatal(err) }
	base.GUID = "{BASE-TYPES}"
	if _, err := base.AddModule(&ast.Module{
		Name: "CoreTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Core",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}, "CoreTypes.bas"); err != nil { t.Fatal(err) }

	middle, err := project.New("MiddleTypes")
	if err != nil { t.Fatal(err) }
	middle.GUID = "{MIDDLE-TYPES}"
	if err := middle.AddProjectReference("BaseLib", base); err != nil { t.Fatal(err) }
	if _, err := middle.AddModule(&ast.Module{
		Name: "EnvelopeTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Envelope",
				Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: &ast.TypeReference{Name: "Core"}}}},
		},
	}, "EnvelopeTypes.bas"); err != nil { t.Fatal(err) }

	consumer, err := project.New("NestedConsumer")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("MiddleLib", middle); err != nil { t.Fatal(err) }
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Current", Type: &ast.TypeReference{Name: "Envelope"},
			}}},
		},
	}, "Main.bas"); err != nil { t.Fatal(err) }

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM014" || diagnostic.Code == "SEM016" {
			t.Fatalf("nested referenced field type was not resolved: %#v", diagnostic)
		}
	}
	envelopes := analysis.Scopes.LookupTypesByName("Envelope")
	if len(envelopes) != 1 || len(envelopes[0].Fields) != 1 {
		t.Fatalf("Envelope descriptors = %#v", envelopes)
	}
	field := envelopes[0].Fields[0]
	if !field.TypeResolved || field.Type.Name != "Core" ||
		field.Type.ProjectIdentity != base.Identity() ||
		field.Type.ModuleName != "CoreTypes" {
		t.Fatalf("nested field lost transitive source type identity: %#v", field)
	}
	coreDescriptor, ok := analysis.Scopes.LookupType(field.Type.Identity())
	if !ok {
		t.Fatal("transitive Core descriptor is missing from consumer registry")
	}
	if coreDescriptor.Symbol != field.Type.Symbol || coreDescriptor.Resolved.ProjectIdentity != base.Identity() {
		t.Fatalf("transitive Core descriptor lost source identity: %#v", coreDescriptor)
	}
	if len(coreDescriptor.Fields) != 1 || coreDescriptor.Fields[0].Name != "Value" ||
		!coreDescriptor.Fields[0].TypeResolved || coreDescriptor.Fields[0].Type.Kind != IntrinsicType {
		t.Fatalf("transitive Core field metadata is incomplete: %#v", coreDescriptor.Fields)
	}

	if _, err := analysis.Scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "Core"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("transitive dependency leaked into consumer unqualified namespace: %v", err)
	}
}


func TestAnalyzeProjectSemanticsReportsPropertyNameConflictWithoutAborting(t *testing.T) {
	model, err := project.New("PropertyNameConflict")
	if err != nil { t.Fatal(err) }
	module := &ast.Module{
		Name: "Module1", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Item"}}},
			&ast.ProcedureDeclaration{Name: "item", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "String"}},
		},
	}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatalf("analysis aborted instead of returning semantic diagnostic: %v", err) }
	found := false
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM033" { found = true; break }
	}
	if !found { t.Fatalf("diagnostics = %#v, want SEM033", analysis.Diagnostics) }
}
