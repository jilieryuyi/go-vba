package semantic

import (
	"errors"
	"testing"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
	"reflect"
)

// ---- Consolidated from internal/semantic/project_analysis_test.go ----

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


// ---- Consolidated from internal/semantic/project_constant_defaults_test.go ----

func integerConstant(value string) ast.Expression {
	return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
}

func TestAnalyzeProjectSemanticsEvaluatesImportedConstantsInDeclaringModule(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	hidden := &ast.ConstantDeclaration{Name: "HiddenBase", Access: ast.PrivateAccess, Value: integerConstant("40")}
	exported := &ast.ConstantDeclaration{
		Name: "ExportedValue", Access: ast.PublicAccess,
		Value: &ast.BinaryExpression{
			Left:     &ast.IdentifierExpression{Name: "HiddenBase"},
			Operator: token.Token{Kind: token.Plus, Lexeme: "+"},
			Right:    integerConstant("2"),
		},
	}
	enum := &ast.EnumDeclaration{
		Name: "PublicMode", Access: ast.PublicAccess,
		Members: []*ast.EnumMember{{
			Name: "Fast",
			Value: &ast.BinaryExpression{
				Left:     &ast.IdentifierExpression{Name: "HiddenBase"},
				Operator: token.Token{Kind: token.Plus, Lexeme: "+"},
				Right:    integerConstant("3"),
			},
		}},
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{hidden, exported, enum},
	}, "PublicAPI.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	defaults := &ast.ProcedureDeclaration{
		Name: "UseDefaults", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "value", Optional: true, Default: &ast.IdentifierExpression{Name: "ExportedValue"}},
			{Name: "mode", Optional: true, Default: &ast.MemberExpression{
				Receiver: &ast.IdentifierExpression{Name: "PublicMode"},
				Name:     "Fast",
			}},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{defaults},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" || diagnostic.Code == "SEM027" || diagnostic.Code == "SEM028" || diagnostic.Code == "SEM029" {
			t.Fatalf("valid imported constant dependency produced diagnostic: %+v", diagnostic)
		}
	}
}

func TestAnalyzeProjectSemanticsDoesNotExportPrivateConstantDependencies(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "HiddenBase", Access: ast.PrivateAccess, Value: integerConstant("40")},
			&ast.ConstantDeclaration{Name: "ExportedValue", Access: ast.PublicAccess, Value: integerConstant("42")},
		},
	}, "PublicAPI.bas"); err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UsePrivate", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{Name: "value", Optional: true, Default: &ast.IdentifierExpression{Name: "HiddenBase"}}},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" {
			found = true
		}
	}
	if !found {
		t.Fatalf("private dependency must remain invisible to consumer; diagnostics=%+v", analysis.Diagnostics)
	}
}

func TestAnalyzeProjectSemanticsHonorsOptionPrivateForImportedConstants(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PrivateAPI", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "ExportedValue", Access: ast.PublicAccess, Value: integerConstant("42")},
			&ast.EnumDeclaration{Name: "PublicMode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Fast"}}},
		},
	}, "PrivateAPI.bas"); err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseHiddenAPI", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "value", Optional: true, Default: &ast.IdentifierExpression{Name: "ExportedValue"}},
			{Name: "mode", Optional: true, Default: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "PublicMode"}, Name: "Fast"}},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("Option Private Module must hide both exports; SEM026 count=%d diagnostics=%+v; want one diagnostic per hidden optional default", count, analysis.Diagnostics)
	}
}


// ---- Consolidated from internal/semantic/project_exports_test.go ----

func TestBuildProjectExportViewFiltersAccessAndModuleOptions(t *testing.T) {
	model, _ := project.New("Library")
	_, _ = model.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Run", Kind: ast.SubProcedure},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "SharedValue"}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "InternalValue"}}},
			&ast.ConstantDeclaration{Name: "DefaultPrivate"},
			&ast.ConstantDeclaration{Access: ast.PublicAccess, Name: "Version"},
		},
	}, "PublicAPI.bas")
	_, _ = model.AddModule(&ast.Module{
		Name: "HiddenAPI", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "HiddenRun", Kind: ast.SubProcedure},
		},
	}, "HiddenAPI.bas")
	_, _ = model.AddModule(&ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Create", Kind: ast.SubProcedure},
		},
	}, "Customer.cls")

	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildProjectExportView(model, scopes)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Run", "SharedValue", "Version"} {
		if got := view.Lookup(name); len(got) != 1 {
			t.Errorf("export %q count = %d, want 1", name, len(got))
		}
	}
	for _, name := range []string{"InternalValue", "DefaultPrivate", "HiddenRun", "Create"} {
		if got := view.Lookup(name); len(got) != 0 {
			t.Errorf("non-exported %q unexpectedly exported: %#v", name, got)
		}
	}
}

func TestBuildProjectExportViewDoesNotChangeLocalPrivateModuleScope(t *testing.T) {
	model, _ := project.New("Library")
	_, _ = model.AddModule(&ast.Module{
		Name: "InternalAPI", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "InternalRun", Kind: ast.SubProcedure},
		},
	}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scopes.ModuleMember("InternalAPI", "InternalRun"); !ok {
		t.Fatal("Option Private Module must not hide declarations inside the owning project")
	}
	view, err := BuildProjectExportView(model, scopes)
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Lookup("InternalRun"); len(got) != 0 {
		t.Fatalf("Option Private Module export = %#v, want none", got)
	}
}

func TestBuildProjectExportViewRejectsNilInputs(t *testing.T) {
	model, _ := project.New("Library")
	if _, err := BuildProjectExportView(nil, nil); err != ErrNilProject {
		t.Fatalf("nil project error = %v", err)
	}
	if _, err := BuildProjectExportView(model, nil); err != ErrNilProjectScopes {
		t.Fatalf("nil scopes error = %v", err)
	}
}


func TestBuildProjectExportViewExportsOnlyExplicitlyExposedClasses(t *testing.T) {
	model, _ := project.New("ClassLibrary")
	_, _ = model.AddModule(&ast.Module{
		Name: "VisibleCustomer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.LiteralExpression{Token: token.Token{Kind: token.Keyword, Lexeme: "True"}}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "DisplayName", Kind: ast.FunctionProcedure},
		},
	}, "VisibleCustomer.cls")
	_, _ = model.AddModule(&ast.Module{
		Name: "InternalCustomer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Secret", Kind: ast.FunctionProcedure},
		},
	}, "InternalCustomer.cls")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildProjectExportView(model, scopes)
	if err != nil {
		t.Fatal(err)
	}
	visible := view.Lookup("VisibleCustomer")
	if len(visible) != 1 || visible[0].Kind != ClassSymbol {
		t.Fatalf("VisibleCustomer export = %#v, want one ClassSymbol", visible)
	}
	if hidden := view.Lookup("InternalCustomer"); len(hidden) != 0 {
		t.Fatalf("unexposed class unexpectedly exported: %#v", hidden)
	}
	if members := view.Lookup("DisplayName"); len(members) != 0 {
		t.Fatalf("class instance member was flattened into project exports: %#v", members)
	}
}


// ---- Consolidated from internal/semantic/project_loader_test.go ----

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


// ---- Consolidated from internal/semantic/project_reference_graph_test.go ----

func graphProject(t *testing.T, name, guid string) *project.Project {
	t.Helper()
	p, err := project.New(name)
	if err != nil {
		t.Fatal(err)
	}
	p.GUID = guid
	return p
}

func TestBuildProjectReferenceGraphFindsTransitiveCycle(t *testing.T) {
	a := graphProject(t, "A", "{GRAPH-A}")
	b := graphProject(t, "B", "{GRAPH-B}")
	c := graphProject(t, "C", "{GRAPH-C}")
	if err := a.AddProjectReference("ToB", b); err != nil { t.Fatal(err) }
	if err := b.AddProjectReference("ToC", c); err != nil { t.Fatal(err) }
	if err := c.AddProjectReference("BackToA", a); err != nil { t.Fatal(err) }

	graph, err := BuildProjectReferenceGraph(a)
	if err != nil { t.Fatal(err) }
	if !graph.HasCycles() { t.Fatal("expected a transitive cycle") }
	if len(graph.Projects) != 3 || len(graph.Edges) != 3 {
		t.Fatalf("graph sizes: projects=%d edges=%d", len(graph.Projects), len(graph.Edges))
	}
	want := ProjectReferenceCycle{
		Projects: []string{"A", "B", "C", "A"},
		Identities: []string{a.Identity(), b.Identity(), c.Identity(), a.Identity()},
		Aliases: []string{"ToB", "ToC", "BackToA"},
	}
	if !reflect.DeepEqual(graph.Cycles[0], want) {
		t.Fatalf("cycle = %#v, want %#v", graph.Cycles[0], want)
	}
}

func TestBuildProjectReferenceGraphKeepsAcyclicDiamondAndDuplicateEdges(t *testing.T) {
	root := graphProject(t, "Root", "{GRAPH-ROOT}")
	left := graphProject(t, "Left", "{GRAPH-LEFT}")
	right := graphProject(t, "Right", "{GRAPH-RIGHT}")
	shared := graphProject(t, "Shared", "{GRAPH-SHARED}")
	// This test exercises graph traversal over already-loaded metadata, not
	// the public mutation API. Populate the imported edges directly so the
	// fixture remains independent of AddProjectReference's validation rules.
	for _, edge := range []struct{ from *project.Project; alias string; to *project.Project }{
		{root, "L", left}, {root, "R", right},
		{left, "Shared", shared}, {right, "Shared", shared},
	} {
		edge.from.References = append(edge.from.References, project.Reference{Name: edge.alias, Target: edge.to})
	}
	// Preserve a second legacy edge to the same target under another alias.
	root.References = append(root.References, project.Reference{Name: "LAgain", Target: left})
	graph, err := BuildProjectReferenceGraph(root)
	if err != nil { t.Fatal(err) }
	if graph.HasCycles() { t.Fatalf("unexpected cycles: %#v", graph.Cycles) }
	if len(graph.Projects) != 4 { t.Fatalf("projects = %d, want 4", len(graph.Projects)) }
	if len(graph.Edges) != 5 { t.Fatalf("edges = %d, want 5", len(graph.Edges)) }
	if graph.Edges[0].Alias != "L" || graph.Edges[2].Alias != "LAgain" {
		t.Fatalf("declared edge order was not preserved: %#v", graph.Edges)
	}
}


func TestBuildProjectReferenceGraphDisambiguatesSameNamedProjectsByIdentity(t *testing.T) {
	root := graphProject(t, "Root", "{GRAPH-DUP-ROOT}")
	first := graphProject(t, "Shared", "{GRAPH-DUP-FIRST}")
	second := graphProject(t, "Shared", "{GRAPH-DUP-SECOND}")
	if err := root.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := first.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("Back", root); err != nil {
		t.Fatal(err)
	}

	graph, err := BuildProjectReferenceGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Cycles) != 1 {
		t.Fatalf("cycles = %#v, want one cycle", graph.Cycles)
	}
	cycle := graph.Cycles[0]
	if !reflect.DeepEqual(cycle.Projects, []string{"Root", "Shared", "Shared", "Root"}) {
		t.Fatalf("display path = %#v", cycle.Projects)
	}
	wantIdentities := []string{root.Identity(), first.Identity(), second.Identity(), root.Identity()}
	if !reflect.DeepEqual(cycle.Identities, wantIdentities) {
		t.Fatalf("identity path = %#v, want %#v", cycle.Identities, wantIdentities)
	}
	if !reflect.DeepEqual(cycle.Aliases, []string{"First", "Second", "Back"}) {
		t.Fatalf("alias path = %#v", cycle.Aliases)
	}
}

func TestBuildProjectReferenceGraphFindsSelfReferenceAndRejectsNil(t *testing.T) {
	self := graphProject(t, "Self", "{GRAPH-SELF}")
	if err := self.AddProjectReference("SelfRef", self); err != nil { t.Fatal(err) }
	graph, err := BuildProjectReferenceGraph(self)
	if err != nil { t.Fatal(err) }
	if len(graph.Cycles) != 1 || !reflect.DeepEqual(graph.Cycles[0].Projects, []string{"Self", "Self"}) {
		t.Fatalf("self cycle = %#v", graph.Cycles)
	}
	if _, err := BuildProjectReferenceGraph(nil); !errors.Is(err, ErrNilProjectReferenceGraph) {
		t.Fatalf("nil root error = %v", err)
	}
}


// ---- Consolidated from internal/semantic/project_references_refresh_test.go ----

func TestProjectReferenceResolverRefreshRebuildsExportSnapshots(t *testing.T) {
	library, err := project.New("RefreshLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{REFRESH-LIBRARY}"
	consumer, err := project.New("RefreshConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{REFRESH-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}

	original, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "RunMode", Members: []*ast.EnumMember{{Name: "Ready"}}},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}

	// A resolver already handed to an analysis remains a stable snapshot.
	if _, err := original.ResolveQualifiedType("Lib", "Types", "RunMode"); !errors.Is(err, ErrUnknownReferencedModule) {
		t.Fatalf("old resolver observed later module mutation: %v", err)
	}

	refreshed, err := original.Refresh()
	if err != nil {
		t.Fatalf("refresh resolver: %v", err)
	}
	if refreshed == original {
		t.Fatal("Refresh returned the original snapshot")
	}
	resolved, err := refreshed.ResolveQualifiedType("Lib", "Types", "RunMode")
	if err != nil {
		t.Fatalf("refreshed resolver did not observe exported type: %v", err)
	}
	if resolved.Kind != EnumType || resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("resolved type = %#v, want library enum identity %q", resolved, library.Identity())
	}

	// Refresh is repeatable and does not mutate the previous refreshed view.
	again, err := refreshed.Refresh()
	if err != nil {
		t.Fatalf("second refresh: %v", err)
	}
	if _, err := again.ResolveQualifiedType("Lib", "Types", "RunMode"); err != nil {
		t.Fatalf("second refreshed resolver lost exported type: %v", err)
	}
}

func TestProjectReferenceResolverRefreshRejectsNilReceiver(t *testing.T) {
	var resolver *ProjectReferenceResolver
	if _, err := resolver.Refresh(); !errors.Is(err, ErrNilProject) {
		t.Fatalf("Refresh error = %v, want ErrNilProject", err)
	}
}

func TestProjectReferenceResolverRefreshObservesReferenceGraphChanges(t *testing.T) {
	library, err := project.New("LateLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{LATE-LIBRARY}"
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Lifecycle", Members: []*ast.EnumMember{{Name: "Loaded"}}},
		},
	}, "PublicAPI.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("LateConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{LATE-CONSUMER}"
	original, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	if err := consumer.AddProjectReference("LateLib", library); err != nil {
		t.Fatal(err)
	}
	if _, err := original.ResolveQualifiedType("LateLib", "PublicAPI", "Lifecycle"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("old resolver observed newly-added reference: %v", err)
	}

	refreshed, err := original.Refresh()
	if err != nil {
		t.Fatalf("refresh after reference graph change: %v", err)
	}
	resolved, err := refreshed.ResolveQualifiedType("LateLib", "PublicAPI", "Lifecycle")
	if err != nil {
		t.Fatalf("refreshed resolver did not observe new reference: %v", err)
	}
	if resolved.Kind != EnumType || resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("resolved type = %#v, want enum owned by %q", resolved, library.Identity())
	}
}


// ---- Consolidated from internal/semantic/project_references_test.go ----

func referenceProject(t *testing.T, name, moduleName, memberName string, access ast.AccessModifier) *project.Project {
	t.Helper()
	model, err := project.New(name)
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.AddModule(&ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: access, Name: memberName, Kind: ast.SubProcedure},
		},
	}, moduleName+".bas")
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func TestProjectReferenceResolverImportsAndQualifiesExports(t *testing.T) {
	library := referenceProject(t, "Library", "PublicAPI", "ExternalFunc", ast.PublicAccess)
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolver.ResolveUnqualified("externalfunc")
	if err != nil || got == nil || got.Name != "ExternalFunc" {
		t.Fatalf("unqualified resolution = %#v, %v", got, err)
	}
	got, err = resolver.ResolveQualified("libalias", "publicapi", "EXTERNALFUNC")
	if err != nil || got == nil || got.Name != "ExternalFunc" {
		t.Fatalf("qualified resolution = %#v, %v", got, err)
	}
	if _, err := resolver.ResolveQualified("wrongAlias", "PublicAPI", "ExternalFunc"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("unknown alias error = %v", err)
	}
	if _, err := resolver.ResolveQualified("LibAlias", "MissingModule", "ExternalFunc"); !errors.Is(err, ErrUnknownReferencedModule) {
		t.Fatalf("unknown module error = %v", err)
	}
	if _, err := resolver.ResolveQualified("LibAlias", "PublicAPI", "Missing"); !errors.Is(err, ErrUnknownReferencedMember) {
		t.Fatalf("unknown member error = %v", err)
	}
}

func TestProjectReferenceResolverUsesDeclaredReferencePriority(t *testing.T) {
	first := referenceProject(t, "First", "API", "Open", ast.PublicAccess)
	second := referenceProject(t, "Second", "API", "Open", ast.PublicAccess)
	consumer, _ := project.New("Consumer")
	_ = consumer.AddProjectReference("FirstAlias", first)
	_ = consumer.AddProjectReference("SecondAlias", second)

	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolver.ResolveUnqualified("Open")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ModuleName != "API" || resolver.views[0].ProjectName != "First" {
		t.Fatalf("first reference did not retain priority: %#v", got)
	}
}

func TestProjectReferenceResolverRejectsAmbiguousExportsWithinReference(t *testing.T) {
	library, _ := project.New("Library")
	for _, moduleName := range []string{"API1", "API2"} {
		_, err := library.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas")
		if err != nil {
			t.Fatal(err)
		}
	}
	consumer, _ := project.New("Consumer")
	_ = consumer.AddProjectReference("Lib", library)
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resolver.ResolveUnqualified("Run"); !errors.Is(err, ErrAmbiguousReferencedName) {
		t.Fatalf("ambiguous export error = %v", err)
	}
	if _, err := resolver.ResolveQualified("Lib", "API1", "Run"); err != nil {
		t.Fatalf("qualified lookup should disambiguate module: %v", err)
	}
}

func TestAnalyzeProjectSemanticsRecognizesImportedNamesAndReferenceAliases(t *testing.T) {
	library := referenceProject(t, "Library", "API", "ExternalFunc", ast.PublicAccess)
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Run", Kind: ast.SubProcedure,
		Body: []ast.Statement{
			&ast.ExpressionStatement{Expression: &ast.CallExpression{
				Callee: &ast.IdentifierExpression{Name: "ExternalFunc"},
			}},
			&ast.ExpressionStatement{Expression: &ast.MemberExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Receiver: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Name:     "LibAlias",
					},
					Name: "API",
				},
				Name: "ExternalFunc",
			}},
		},
	}
	_, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options:      []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics for imported name and known alias: %#v", analysis.Diagnostics)
	}
}


func TestProjectReferenceResolverResolvesTransitiveQualifiedMemberPath(t *testing.T) {
	third := referenceProject(t, "Third", "PublicAPI", "ExternalFunc", ast.PublicAccess)
	second, _ := project.New("Second")
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	first, _ := project.New("First")
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}

	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolver.ResolveQualifiedMemberPath(
		[]string{"SecondAlias", "ThirdAlias"}, "PublicAPI", "ExternalFunc",
	)
	if err != nil {
		t.Fatalf("resolve transitive qualified member: %v", err)
	}
	if got == nil || got.Name != "ExternalFunc" || got.ProjectIdentity != third.Identity() {
		t.Fatalf("resolved symbol lost declaring project identity: %#v", got)
	}

	terminal, err := resolver.ReferencedProjectPath([]string{"SecondAlias", "ThirdAlias"})
	if err != nil {
		t.Fatalf("resolve terminal project path: %v", err)
	}
	if terminal.Identity() != third.Identity() {
		t.Fatalf("terminal project identity = %q, want %q", terminal.Identity(), third.Identity())
	}
	if _, err := resolver.ReferencedProjectPath([]string{"SecondAlias", "MissingAlias"}); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("missing transitive alias error = %v, want ErrUnknownProjectReference", err)
	}
	if _, err := resolver.ResolveQualifiedMemberPath(
		[]string{"SecondAlias", "MissingAlias"}, "PublicAPI", "ExternalFunc",
	); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("unknown intermediate alias error = %v", err)
	}
}

func TestAnalyzeProjectSemanticsAcceptsTransitiveQualifiedMemberExpression(t *testing.T) {
	third := referenceProject(t, "Third", "PublicAPI", "ExternalFunc", ast.PublicAccess)
	second, _ := project.New("Second")
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}

	expression := ast.Expression(&ast.MemberExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Receiver: &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: &ast.MemberExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Receiver: &ast.IdentifierExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Name: "SecondAlias",
				},
				Name: "ThirdAlias",
			},
			Name: "PublicAPI",
		},
		Name: "ExternalFunc",
	})
	procedure := &ast.ProcedureDeclaration{
		Name: "Run", Kind: ast.SubProcedure,
		Body: []ast.Statement{
			&ast.ExpressionStatement{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Expression: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: expression,
				},
			},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics for transitive qualified member: %#v", analysis.Diagnostics)
	}
}

func TestProjectReferenceResolverHandlesCyclesAndUnloadedReferences(t *testing.T) {
	first, _ := project.New("First")
	second, _ := project.New("Second")
	_ = first.AddProjectReference("SecondAlias", second)
	_ = second.AddProjectReference("FirstAlias", first)
	_ = first.AddReference(project.Reference{Name: "UnloadedTypeLib", GUID: "{00000000-0000-0000-0000-000000000000}"})

	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	if resolver == nil {
		t.Fatal("resolver is nil")
	}
	if _, err := resolver.ResolveQualified("UnloadedTypeLib", "AnyModule", "AnyMember"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("unloaded reference should remain unresolved metadata: %v", err)
	}
}

func TestAnalyzeProjectSemanticsDiagnosesUnknownQualifiedReferenceMember(t *testing.T) {
	library := referenceProject(t, "Library", "API", "ExternalFunc", ast.PublicAccess)
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	qualified := &ast.MemberExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Receiver: &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: &ast.IdentifierExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Name:     "LibAlias",
			},
			Name: "API",
		},
		Name: "MissingMember",
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Run",
		Kind: ast.SubProcedure,
		Body: []ast.Statement{
			&ast.ExpressionStatement{
				NodeBase:   ast.NodeBase{Span: testSpan()},
				Expression: &ast.CallExpression{Callee: qualified},
			},
		},
	}
	_, err := consumer.AddModule(&ast.Module{
		Name:         "Main",
		Kind:         ast.StandardModule,
		Options:      []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one qualified-reference diagnostic", analysis.Diagnostics)
	}
	diagnostic := analysis.Diagnostics[0]
	if diagnostic.Code != "SEM012" {
		t.Fatalf("diagnostic code = %q, want SEM012", diagnostic.Code)
	}
	if diagnostic.Span != qualified.GetSpan() {
		t.Fatalf("diagnostic span = %#v, want qualified expression span %#v", diagnostic.Span, qualified.GetSpan())
	}
}

func TestAnalyzeProjectSemanticsDiagnosesAmbiguousUnqualifiedReference(t *testing.T) {
	library, _ := project.New("Library")
	for _, moduleName := range []string{"API1", "API2"} {
		_, err := library.AddModule(&ast.Module{
			Name: moduleName,
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas")
		if err != nil {
			t.Fatal(err)
		}
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	callName := &ast.IdentifierExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "Run",
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Main",
		Kind: ast.SubProcedure,
		Body: []ast.Statement{
			&ast.ExpressionStatement{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Expression: &ast.CallExpression{
					Callee: callName,
				},
			},
		},
	}
	_, err := consumer.AddModule(&ast.Module{
		Name:         "Main",
		Kind:         ast.StandardModule,
		Options:      []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one ambiguity diagnostic", analysis.Diagnostics)
	}
	diagnostic := analysis.Diagnostics[0]
	if diagnostic.Code != "SEM013" {
		t.Fatalf("diagnostic code = %q, want SEM013", diagnostic.Code)
	}
	if diagnostic.Span != callName.GetSpan() {
		t.Fatalf("diagnostic span = %#v, want identifier span %#v", diagnostic.Span, callName.GetSpan())
	}
}

func TestAnalyzeProjectSemanticsDiagnosesAmbiguousModuleDeclarationExpression(t *testing.T) {
	library, _ := project.New("Library")
	for _, moduleName := range []string{"API1", "API2"} {
		_, err := library.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas")
		if err != nil {
			t.Fatal(err)
		}
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	value := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Run"}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "Value", Value: value},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one ambiguity diagnostic", analysis.Diagnostics)
	}
	diagnostic := analysis.Diagnostics[0]
	if diagnostic.Code != "SEM013" {
		t.Fatalf("diagnostic code = %q, want SEM013", diagnostic.Code)
	}
	if diagnostic.Span != value.GetSpan() {
		t.Fatalf("diagnostic span = %#v, want identifier span %#v", diagnostic.Span, value.GetSpan())
	}
}

func TestAnalyzeProjectSemanticsDiagnosesAmbiguousLocalDeclarationExpression(t *testing.T) {
	library, _ := project.New("Library")
	for _, moduleName := range []string{"API1", "API2"} {
		_, err := library.AddModule(&ast.Module{
			Name: moduleName,
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas")
		if err != nil {
			t.Fatal(err)
		}
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	value := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Run"}
	procedure := &ast.ProcedureDeclaration{
		Name: "Main",
		Kind: ast.SubProcedure,
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.ConstantDeclaration{
				Name: "ambiguousValue", Value: value,
			}},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one ambiguity diagnostic", analysis.Diagnostics)
	}
	diagnostic := analysis.Diagnostics[0]
	if diagnostic.Code != "SEM013" {
		t.Fatalf("diagnostic code = %q, want SEM013", diagnostic.Code)
	}
	if diagnostic.Span != value.GetSpan() {
		t.Fatalf("diagnostic span = %#v, want identifier span %#v", diagnostic.Span, value.GetSpan())
	}
}

func TestProjectReferenceResolverResolvesQualifiedUDTAndEnforcesExportBoundary(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "PublicRecord"},
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "InternalRecord"},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "CreateRecord", Kind: ast.FunctionProcedure},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("DataLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	got, err := resolver.ResolveQualifiedType("DataLib", "Types", "publicrecord")
	if err != nil {
		t.Fatalf("resolve public UDT: %v", err)
	}
	if got.Kind != UserDefinedType || got.Symbol == nil || got.Symbol.ModuleName != "Types" {
		t.Fatalf("resolved public UDT = %#v, want Types.PublicRecord", got)
	}
	if _, err := resolver.ResolveQualifiedType("DataLib", "Types", "InternalRecord"); !errors.Is(err, ErrUnknownReferencedMember) {
		t.Fatalf("private UDT error = %v, want ErrUnknownReferencedMember", err)
	}
	if _, err := resolver.ResolveQualifiedType("DataLib", "Types", "CreateRecord"); !errors.Is(err, ErrInvalidTypeTarget) {
		t.Fatalf("procedure as qualified type error = %v, want ErrInvalidTypeTarget", err)
	}
}

func TestResolveQualifiedTypeRetainsReferencedProjectIdentity(t *testing.T) {
	library, err := project.New("SharedTypes")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{LIBRARY-GUID}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Shared", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolver.ResolveQualifiedType("Shared", "Types", "Point")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Kind != UserDefinedType || resolved.ModuleName != "Types" {
		t.Fatalf("resolved type metadata = %#v", resolved)
	}
	if resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("resolved ProjectIdentity = %q, want %q", resolved.ProjectIdentity, library.Identity())
	}
}

func TestProjectReferenceResolverTraversesMultiLevelTypePath(t *testing.T) {
	third, err := project.New("Third")
	if err != nil {
		t.Fatal(err)
	}
	third.GUID = "{THIRD-PROJECT}"
	_, err = third.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "PublicRecord"},
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "PrivateRecord"},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}

	second, _ := project.New("Second")
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	first, _ := project.New("First")
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}

	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolver.ResolveQualifiedTypePath([]string{"SecondAlias", "ThirdAlias"}, "Types", "PublicRecord")
	if err != nil {
		t.Fatalf("resolve A -> B -> C type: %v", err)
	}
	if resolved.ProjectIdentity != third.Identity() || resolved.ModuleName != "Types" || resolved.Symbol == nil || resolved.Symbol.Name != "PublicRecord" {
		t.Fatalf("multi-level resolution lost declaration provenance: %#v", resolved)
	}
	if _, err := resolver.ResolveQualifiedTypePath([]string{"SecondAlias", "ThirdAlias"}, "Types", "PrivateRecord"); !errors.Is(err, ErrUnknownReferencedMember) {
		t.Fatalf("private type must remain hidden at final hop: %v", err)
	}
	if _, err := resolver.ResolveQualifiedTypePath([]string{"SecondAlias", "MissingAlias"}, "Types", "PublicRecord"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("unknown second-hop alias error = %v", err)
	}
}

func TestProjectReferenceResolverRejectsRepeatedProjectInExplicitPath(t *testing.T) {
	first, _ := project.New("First")
	second, _ := project.New("Second")
	_ = first.AddProjectReference("SecondAlias", second)
	_ = second.AddProjectReference("FirstAlias", first)
	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolver.ResolveQualifiedTypePath([]string{"SecondAlias", "FirstAlias", "SecondAlias"}, "Types", "Record")
	if !errors.Is(err, ErrCyclicProjectReference) {
		t.Fatalf("cyclic path error = %v, want ErrCyclicProjectReference", err)
	}
}

// An ambiguous export in the first referenced project must not silently fall
// through to a later project that happens to expose a unique declaration.
func TestProjectReferenceResolverDoesNotFallThroughAfterPriorityAmbiguity(t *testing.T) {
	first, err := project.New("First")
	if err != nil {
		t.Fatal(err)
	}
	for _, moduleName := range []string{"API1", "API2"} {
		if _, err := first.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas"); err != nil {
			t.Fatal(err)
		}
	}
	second := referenceProject(t, "Second", "API", "Run", ast.PublicAccess)
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resolver.ResolveUnqualified("Run"); !errors.Is(err, ErrAmbiguousReferencedName) {
		t.Fatalf("first-reference ambiguity = %v, want ErrAmbiguousReferencedName", err)
	}
}

func TestProjectReferenceResolverUsesFirstUniqueMatchInDeclaredOrder(t *testing.T) {
	first := referenceProject(t, "First", "FirstAPI", "Run", ast.PublicAccess)
	second, err := project.New("Second")
	if err != nil {
		t.Fatal(err)
	}
	for _, moduleName := range []string{"SecondAPI1", "SecondAPI2"} {
		if _, err := second.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas"); err != nil {
			t.Fatal(err)
		}
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolver.ResolveUnqualified("Run")
	if err != nil {
		t.Fatalf("resolve first unique match: %v", err)
	}
	if got == nil || got.ProjectIdentity != first.Identity() {
		t.Fatalf("resolved symbol = %#v, want declaration from first reference %q", got, first.Identity())
	}
}

func TestProjectReferenceResolverFallsThroughWhenEarlierProjectHasNoMatch(t *testing.T) {
	first, err := project.New("First")
	if err != nil {
		t.Fatal(err)
	}
	second := referenceProject(t, "Second", "SecondAPI", "Run", ast.PublicAccess)
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolver.ResolveUnqualified("Run")
	if err != nil {
		t.Fatalf("resolve later unique match: %v", err)
	}
	if got == nil || got.ProjectIdentity != second.Identity() {
		t.Fatalf("resolved symbol = %#v, want declaration from second reference %q", got, second.Identity())
	}
}

func TestQualifiedTypePathReusesGraphScopedResolversAndExports(t *testing.T) {
	third, err := project.New("Third")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := third.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Create"},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	second, err := project.New("Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	first, err := project.New("First")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}

	firstResult, err := resolver.ResolveQualifiedTypePath([]string{"SecondAlias", "ThirdAlias"}, "Types", "Create")
	if err != nil {
		t.Fatal(err)
	}
	secondResolver, err := resolver.ReferencedResolver("SecondAlias")
	if err != nil {
		t.Fatal(err)
	}
	secondResolverAgain, err := resolver.ReferencedResolver("SecondAlias")
	if err != nil {
		t.Fatal(err)
	}
	if secondResolver != secondResolverAgain {
		t.Fatal("referenced resolver was rebuilt instead of reusing graph cache")
	}
	secondResult, err := secondResolver.ResolveQualifiedType("ThirdAlias", "Types", "Create")
	if err != nil {
		t.Fatal(err)
	}
	if firstResult.Symbol == nil || firstResult.Symbol != secondResult.Symbol {
		t.Fatal("qualified type path did not preserve graph-scoped export symbol identity")
	}
}

func TestResolveQualifiedTypePathRejectsRepeatedProjectIdentity(t *testing.T) {
	first, err := project.New("First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := project.New("Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("FirstAlias", first); err != nil {
		t.Fatal(err)
	}

	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolver.ResolveQualifiedTypePath(
		[]string{"SecondAlias", "FirstAlias", "SecondAlias"},
		"MissingModule",
		"MissingType",
	)
	if !errors.Is(err, ErrCyclicProjectReference) {
		t.Fatalf("repeated project identity error = %v, want ErrCyclicProjectReference", err)
	}
}

func TestResolveQualifiedTypePathDetectsSameProjectThroughDifferentAliases(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	// The resolver must detect identity cycles even when imported legacy
	// metadata exposes the same target through multiple aliases. Keep this
	// malformed graph local to the fixture; AddProjectReference correctly
	// rejects multiple aliases for one loaded target.
	consumer.References = append(consumer.References,
		project.Reference{Name: "Primary", Target: library},
		project.Reference{Name: "SameLibrary", Target: library},
	)
	library.References = append(library.References, project.Reference{Name: "BackToConsumer", Target: consumer})

	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolver.ResolveQualifiedTypePath(
		[]string{"Primary", "BackToConsumer", "SameLibrary"},
		"MissingModule",
		"MissingType",
	)
	if !errors.Is(err, ErrCyclicProjectReference) {
		t.Fatalf("same project through different aliases error = %v, want ErrCyclicProjectReference", err)
	}
}


// An explicit reference path must resolve the terminal project's declaration,
// even when every intermediate project exports a same-named UDT.
func TestQualifiedTypePathSelectsTerminalDeclarationAcrossSameNamedTypes(t *testing.T) {
	newLibrary := func(name, guid, field string) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		if _, err := library.AddModule(&ast.Module{
			Name: "Types", Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{
					Access: ast.PublicAccess, Name: "SharedRecord",
					Fields: []*ast.VariableDeclarator{{Name: field, Type: &ast.TypeReference{Name: "Long"}}},
				},
			},
		}, "Types.bas"); err != nil {
			t.Fatal(err)
		}
		return library
	}

	third := newLibrary("TerminalLibrary", "{TERMINAL-LIBRARY}", "TerminalValue")
	second := newLibrary("IntermediateLibrary", "{INTERMEDIATE-LIBRARY}", "IntermediateValue")
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	first, err := project.New("PathConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}

	direct, err := resolver.ResolveQualifiedType("SecondAlias", "Types", "SharedRecord")
	if err != nil {
		t.Fatalf("resolve intermediate declaration: %v", err)
	}
	terminal, err := resolver.ResolveQualifiedTypePath(
		[]string{"SecondAlias", "ThirdAlias"}, "Types", "SharedRecord",
	)
	if err != nil {
		t.Fatalf("resolve terminal declaration: %v", err)
	}
	if direct.ProjectIdentity != second.Identity() {
		t.Fatalf("direct declaration identity = %q, want intermediate %q", direct.ProjectIdentity, second.Identity())
	}
	if terminal.ProjectIdentity != third.Identity() {
		t.Fatalf("path declaration identity = %q, want terminal %q", terminal.ProjectIdentity, third.Identity())
	}
	if direct.Symbol == nil || terminal.Symbol == nil || direct.Symbol == terminal.Symbol {
		t.Fatal("same-named declarations from distinct projects were not kept distinct")
	}
	if direct.Symbol.Node == nil || terminal.Symbol.Node == nil {
		t.Fatal("resolved UDT symbols must retain their source declarations")
	}
	if direct.Symbol.Node.(*ast.UserTypeDeclaration).Fields[0].Name != "IntermediateValue" {
		t.Fatal("direct lookup selected the wrong project's UDT declaration")
	}
	if terminal.Symbol.Node.(*ast.UserTypeDeclaration).Fields[0].Name != "TerminalValue" {
		t.Fatal("qualified path selected the wrong project's UDT declaration")
	}
}


func TestQualifiedTypePathSelectsTerminalEnumDeclarationAcrossSameNamedTypes(t *testing.T) {
	newEnumLibrary := func(name, guid, member string) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		if _, err := library.AddModule(&ast.Module{
			Name: "Enums", Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{
					Access: ast.PublicAccess, Name: "SharedMode",
					Members: []*ast.EnumMember{{Name: member}},
				},
			},
		}, "Enums.bas"); err != nil {
			t.Fatal(err)
		}
		return library
	}

	terminal := newEnumLibrary("TerminalEnums", "{TERMINAL-ENUMS}", "TerminalOnly")
	intermediate := newEnumLibrary("IntermediateEnums", "{INTERMEDIATE-ENUMS}", "IntermediateOnly")
	if err := intermediate.AddProjectReference("TerminalAlias", terminal); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("EnumConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("IntermediateAlias", intermediate); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	direct, err := resolver.ResolveQualifiedType("IntermediateAlias", "Enums", "SharedMode")
	if err != nil {
		t.Fatalf("resolve intermediate enum: %v", err)
	}
	terminalType, err := resolver.ResolveQualifiedTypePath(
		[]string{"IntermediateAlias", "TerminalAlias"}, "Enums", "SharedMode",
	)
	if err != nil {
		t.Fatalf("resolve terminal enum: %v", err)
	}
	if direct.Kind != EnumType || terminalType.Kind != EnumType {
		t.Fatalf("enum kinds = %v and %v, want EnumType", direct.Kind, terminalType.Kind)
	}
	if direct.ProjectIdentity != intermediate.Identity() {
		t.Fatalf("direct enum identity = %q, want %q", direct.ProjectIdentity, intermediate.Identity())
	}
	if terminalType.ProjectIdentity != terminal.Identity() {
		t.Fatalf("terminal enum identity = %q, want %q", terminalType.ProjectIdentity, terminal.Identity())
	}
	if direct.Symbol == nil || terminalType.Symbol == nil || direct.Symbol == terminalType.Symbol {
		t.Fatal("same-named enums from different projects must retain distinct symbols")
	}
	directDeclaration, ok := direct.Symbol.Node.(*ast.EnumDeclaration)
	if !ok || len(directDeclaration.Members) != 1 || directDeclaration.Members[0].Name != "IntermediateOnly" {
		t.Fatalf("intermediate enum declaration = %#v", direct.Symbol.Node)
	}
	terminalDeclaration, ok := terminalType.Symbol.Node.(*ast.EnumDeclaration)
	if !ok || len(terminalDeclaration.Members) != 1 || terminalDeclaration.Members[0].Name != "TerminalOnly" {
		t.Fatalf("terminal enum declaration = %#v", terminalType.Symbol.Node)
	}
}


func TestQualifiedTypePathSelectsTerminalExposedClassDeclaration(t *testing.T) {
	newClassLibrary := func(name, guid, member string) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		if _, err := library.AddModule(&ast.Module{
			Name: "Customer", Kind: ast.ClassModule,
			Attributes: []*ast.Attribute{{
				Name: "VB_Exposed",
				Value: &ast.IdentifierExpression{Name: "True"},
			}},
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: member, Kind: ast.SubProcedure},
			},
		}, "Customer.cls"); err != nil {
			t.Fatal(err)
		}
		return library
	}

	terminal := newClassLibrary("TerminalClasses", "{TERMINAL-CLASS}", "TerminalOperation")
	intermediate := newClassLibrary("IntermediateClasses", "{INTERMEDIATE-CLASS}", "IntermediateOperation")
	if err := intermediate.AddProjectReference("TerminalAlias", terminal); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("ClassConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("IntermediateAlias", intermediate); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	direct, err := resolver.ResolveQualifiedType("IntermediateAlias", "Customer", "Customer")
	if err != nil {
		t.Fatalf("resolve intermediate class: %v", err)
	}
	terminalType, err := resolver.ResolveQualifiedTypePath(
		[]string{"IntermediateAlias", "TerminalAlias"}, "Customer", "Customer",
	)
	if err != nil {
		t.Fatalf("resolve terminal class: %v", err)
	}
	if direct.Kind != ClassInstanceType || terminalType.Kind != ClassInstanceType {
		t.Fatalf("class kinds = %v and %v, want ClassInstanceType", direct.Kind, terminalType.Kind)
	}
	if direct.ProjectIdentity != intermediate.Identity() || terminalType.ProjectIdentity != terminal.Identity() {
		t.Fatalf("class identities = %q and %q, want %q and %q",
			direct.ProjectIdentity, terminalType.ProjectIdentity, intermediate.Identity(), terminal.Identity())
	}
	if direct.Symbol == nil || terminalType.Symbol == nil || direct.Symbol == terminalType.Symbol {
		t.Fatal("same-named exposed classes must retain distinct declaration symbols")
	}
	if direct.Symbol.Node.(*ast.Module).Declarations[0].(*ast.ProcedureDeclaration).Name != "IntermediateOperation" {
		t.Fatal("direct class resolution selected the wrong declaration")
	}
	if terminalType.Symbol.Node.(*ast.Module).Declarations[0].(*ast.ProcedureDeclaration).Name != "TerminalOperation" {
		t.Fatal("terminal class resolution selected the wrong declaration")
	}
}


func TestResolveQualifiedClassMemberUsesReferencedProjectScopeAndVisibility(t *testing.T) {
	newLibrary := func(name, guid, publicName string) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		if _, err := library.AddModule(&ast.Module{
			Name: "Customer", Kind: ast.ClassModule,
			Attributes: []*ast.Attribute{{
				Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"},
			}},
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: publicName, Kind: ast.FunctionProcedure},
				&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Name: "InternalOnly", Kind: ast.FunctionProcedure},
				&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "FriendOnly", Kind: ast.SubProcedure},
			},
		}, "Customer.cls"); err != nil {
			t.Fatal(err)
		}
		return library
	}

	first := newLibrary("FirstClassLibrary", "{FIRST-CLASS-MEMBERS}", "ReadFirst")
	second := newLibrary("SecondClassLibrary", "{SECOND-CLASS-MEMBERS}", "ReadSecond")
	consumer, err := project.New("ClassMemberConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		alias, wantName, identity string
	}{
		{"First", "ReadFirst", first.Identity()},
		{"Second", "ReadSecond", second.Identity()},
	} {
		member, err := resolver.ResolveQualifiedClassMember(tc.alias, "Customer", tc.wantName)
		if err != nil {
			t.Fatalf("%s.Customer.%s: %v", tc.alias, tc.wantName, err)
		}
		if member.Name != tc.wantName || member.Kind != ProcedureSymbol {
			t.Fatalf("%s member = %#v", tc.alias, member)
		}
		if member.ProjectIdentity != tc.identity || member.ModuleName != "Customer" ||
			member.DeclarationScope == nil || member.DeclarationScope.Kind != ClassScope {
			t.Fatalf("%s member lost class/project provenance: %#v", tc.alias, member)
		}
		again, err := resolver.ResolveQualifiedClassMember(tc.alias, "Customer", tc.wantName)
		if err != nil || again != member {
			t.Fatalf("%s member lookup did not reuse the export snapshot: first=%p second=%p err=%v", tc.alias, member, again, err)
		}
	}

	for _, tc := range []struct{ alias, name string }{
		{"First", "InternalOnly"},
		{"First", "FriendOnly"},
		{"Second", "InternalOnly"},
		{"Second", "FriendOnly"},
	} {
		if _, err := resolver.ResolveQualifiedClassMember(tc.alias, "Customer", tc.name); !errors.Is(err, ErrUnknownReferencedMember) {
			t.Errorf("%s.Customer.%s error = %v, want ErrUnknownReferencedMember", tc.alias, tc.name, err)
		}
	}
}


func TestResolveClassInstanceMemberForTypeRejectsSameNamedForeignReceiver(t *testing.T) {
	newLibrary := func(name, guid, member string) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		if _, err := library.AddModule(&ast.Module{
			Name: "Customer", Kind: ast.ClassModule,
			Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: member, Kind: ast.SubProcedure},
			},
		}, "Customer.cls"); err != nil {
			t.Fatal(err)
		}
		return library
	}
	first := newLibrary("ReceiverFirst", "{RECEIVER-FIRST}", "FirstOnly")
	second := newLibrary("ReceiverSecond", "{RECEIVER-SECOND}", "SecondOnly")
	consumer, err := project.New("ReceiverConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	firstType, err := resolver.ResolveQualifiedType("First", "Customer", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	secondType, err := resolver.ResolveQualifiedType("Second", "Customer", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	member, err := resolver.ResolveClassInstanceMemberForType("First", firstType, "FirstOnly")
	if err != nil || member.ProjectIdentity != first.Identity() {
		t.Fatalf("first receiver member = %#v, err=%v", member, err)
	}
	if _, err := resolver.ResolveClassInstanceMemberForType("Second", firstType, "SecondOnly"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("foreign receiver error = %v, want ErrUnknownProjectReference", err)
	}
	if _, err := resolver.ResolveClassInstanceMemberForType("First", secondType, "FirstOnly"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("mismatched receiver error = %v, want ErrUnknownProjectReference", err)
	}
	if _, err := resolver.ResolveClassInstanceMemberForType("First", ResolvedType{Name: "Customer", Kind: ClassInstanceType}, "FirstOnly"); !errors.Is(err, ErrInvalidTypeTarget) {
		t.Fatalf("incomplete receiver error = %v, want ErrInvalidTypeTarget", err)
	}
}


func TestResolveImportedUDTArrayFieldBoundsInDeclaringProjectScope(t *testing.T) {
	library, err := project.New("ArrayLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{ARRAY-LIBRARY-GUID}"
	integer := func(value string) ast.Expression {
		return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
	}
	_, err = library.AddModule(&ast.Module{
		Name: "API",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "MaxRows", Value: integer("12")},
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Limits", Members: []*ast.EnumMember{{Name: "Max", Value: integer("20")}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Child", Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}}}},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess,
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{
					{
						Name: "Items",
						Type: &ast.TypeReference{Name: "Long"},
						IsArray: true,
						Dimensions: []*ast.ArrayBound{{
							Upper: &ast.BinaryExpression{
								Left: &ast.IdentifierExpression{Name: "MaxRows"},
								Operator: token.Token{Lexeme: "+"},
								Right: integer("3"),
							},
						}},
					},
					{
						Name: "Children",
						Type: &ast.TypeReference{Name: "Child"},
						IsArray: true,
						Dimensions: []*ast.ArrayBound{{Upper: integer("4")}},
					},
					{
						Name: "EnumItems",
						Type: &ast.TypeReference{Name: "Long"},
						IsArray: true,
						Dimensions: []*ast.ArrayBound{{
							Upper: &ast.BinaryExpression{
								Left: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "Limits"}, Name: "Max"},
								Operator: token.Token{Lexeme: "+"},
								Right: integer("1"),
							},
						}},
					},
				},
			},
		},
	}, "API.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("ArrayConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("ArrayLib", library); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := analysis.Scopes.ResolveUDTFieldPath("Main", "Record", "Items")
	if err != nil {
		t.Fatalf("resolve imported UDT array field: %v", err)
	}
	if resolved.Array == nil {
		t.Fatal("expected array descriptor for Items field")
	}
	if resolved.Array.Rank != 1 || resolved.Array.Dynamic {
		t.Fatalf("array descriptor = %#v, want one-dimensional fixed array", resolved.Array)
	}
	if got := resolved.Array.Bounds[0]; got != (ArrayDimension{Lower: 0, Upper: 15}) {
		t.Fatalf("imported array bounds = %#v, want 0 To 15", got)
	}
	if resolved.Field == nil || resolved.Field.ModuleName != "API" ||
		resolved.Field.DeclarationScope == nil || resolved.Field.DeclarationScope.Name != "API" {
		t.Fatalf("field declaration provenance = %#v, want API scope", resolved.Field)
	}

	children, err := analysis.Scopes.ResolveUDTFieldPath("Main", "Record", "Children")
	if err != nil {
		t.Fatalf("resolve imported UDT array with imported-project element type: %v", err)
	}
	if children.Array == nil || children.Array.Element.Kind != UserDefinedType ||
		children.Array.Element.Name != "Child" || children.Array.Element.ProjectIdentity != library.Identity() {
		t.Fatalf("imported UDT array element = %#v, want library Child type", children.Array)
	}
	if children.Type.Kind != UserDefinedType || children.Type.Name != "Child" ||
		children.Type.ProjectIdentity != library.Identity() {
		t.Fatalf("imported UDT field type = %#v, want library Child type", children.Type)
	}

	validEnumIndex := &ast.BinaryExpression{
		Left: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "Limits"}, Name: "Max"},
		Operator: token.Token{Lexeme: "-"},
		Right: integer("1"),
	}
	if _, err := analysis.Scopes.ResolveUDTArrayFieldPath("Main", "Record", "EnumItems", []ast.Expression{validEnumIndex}); err != nil {
		t.Fatalf("resolve imported UDT array with in-range constant Enum index: %v", err)
	}

	if _, err := analysis.Scopes.ResolveUDTArrayFieldPath("Main", "Record", "EnumItems", nil); !errors.Is(err, ErrInvalidUDTArrayIndex) {
		t.Fatalf("missing imported array index error = %v, want ErrInvalidUDTArrayIndex", err)
	}
	if _, err := analysis.Scopes.ResolveUDTArrayFieldPath("Main", "Record", "EnumItems", []ast.Expression{validEnumIndex, integer("1")}); !errors.Is(err, ErrInvalidUDTArrayIndex) {
		t.Fatalf("excess imported array index error = %v, want ErrInvalidUDTArrayIndex", err)
	}
	indexedChild, err := analysis.Scopes.ResolveUDTArrayFieldPath("Main", "Record", "Children", []ast.Expression{integer("2")}, "Payload")
	if err != nil {
		t.Fatalf("resolve nested field on imported UDT array element: %v", err)
	}
	if indexedChild.Type.Kind != ObjectType || indexedChild.Type.Name != "Object" {
		t.Fatalf("indexed imported UDT nested field = %#v, want Object", indexedChild.Type)
	}
	invalidEnumIndex := &ast.BinaryExpression{
		Left: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "Limits"}, Name: "Max"},
		Operator: token.Token{Lexeme: "+"},
		Right: integer("2"),
	}
	if _, err := analysis.Scopes.ResolveUDTArrayFieldPath("Main", "Record", "EnumItems", []ast.Expression{invalidEnumIndex}); err == nil {
		t.Fatal("expected out-of-range imported Enum constant index to be rejected")
	}
	// Non-constant indices are intentionally deferred to runtime bounds checks.
	if _, err := analysis.Scopes.ResolveUDTArrayFieldPath("Main", "Record", "EnumItems", []ast.Expression{&ast.IdentifierExpression{Name: "runtimeIndex"}}); err != nil {
		t.Fatalf("runtime-dependent index should be deferred: %v", err)
	}
	if got := children.Array.Bounds[0]; got != (ArrayDimension{Lower: 0, Upper: 4}) {
		t.Fatalf("Children bounds = %#v, want 0 To 4", got)
	}

	enumItems, err := analysis.Scopes.ResolveUDTFieldPath("Main", "Record", "EnumItems")
	if err != nil {
		t.Fatalf("resolve imported UDT array with Enum member bound: %v", err)
	}
	if got := enumItems.Array.Bounds[0]; got != (ArrayDimension{Lower: 0, Upper: 21}) {
		t.Fatalf("EnumItems bounds = %#v, want 0 To 21", got)
	}
}


// ProjectReferenceResolver is an immutable semantic snapshot. Mutating a
// referenced project's graph does not mutate already-built nested resolvers;
// callers must rebuild the root resolver to observe reference changes.

func TestAnalyzeProjectSemanticsBindsTransitiveQualifiedMemberToAST(t *testing.T) {
	third := referenceProject(t, "BindingThird", "PublicAPI", "ExternalFunc", ast.PublicAccess)
	second, err := project.New("BindingSecond")
	if err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("BindingConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}

	identifier := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "SecondAlias"}
	firstHop := &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver: identifier, Name: "ThirdAlias"}
	moduleHop := &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver: firstHop, Name: "PublicAPI"}
	qualified := &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver: moduleHop, Name: "ExternalFunc"}
	procedure := &ast.ProcedureDeclaration{
		Name: "Run", Kind: ast.SubProcedure,
		Body: []ast.Statement{
			&ast.ExpressionStatement{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Expression: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: qualified,
				},
			},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := analysis.Bindings.Lookup(qualified)
	if !ok {
		t.Fatal("qualified AST member has no semantic binding")
	}
	if binding.Kind != QualifiedMemberBinding || binding.Symbol == nil {
		t.Fatalf("qualified binding = %#v", binding)
	}
	if binding.Symbol.Name != "ExternalFunc" || binding.Symbol.ProjectIdentity != third.Identity() {
		t.Fatalf("binding lost declaring symbol identity: %#v", binding.Symbol)
	}
	if _, ok := analysis.Bindings.Lookup(identifier); !ok {
		t.Fatal("reference alias identifier has no lexical binding")
	}
}

func TestProjectReferenceResolverRequiresRebuildAfterNestedReferenceMutation(t *testing.T) {
	terminal, err := project.New("ResolverTerminal")
	if err != nil {
		t.Fatal(err)
	}
	terminal.GUID = "{RESOLVER-TERMINAL}"
	if _, err := terminal.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "TerminalMode", Members: []*ast.EnumMember{{Name: "Ready"}}},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}

	intermediate, err := project.New("ResolverIntermediate")
	if err != nil {
		t.Fatal(err)
	}
	intermediate.GUID = "{RESOLVER-INTERMEDIATE}"
	consumer, err := project.New("ResolverConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{RESOLVER-CONSUMER}"
	if err := consumer.AddProjectReference("Intermediate", intermediate); err != nil {
		t.Fatal(err)
	}

	initialResolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	initialNested, err := initialResolver.ReferencedResolver("Intermediate")
	if err != nil {
		t.Fatal(err)
	}
	if err := intermediate.AddProjectReference("Terminal", terminal); err != nil {
		t.Fatal(err)
	}

	// The previously-created nested resolver remains a snapshot and cannot
	// unexpectedly observe graph mutations behind its back.
	if _, err := initialNested.ResolveQualifiedType("Terminal", "Types", "TerminalMode"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("old nested resolver observed a later reference mutation: %v", err)
	}
	if again, err := initialResolver.ReferencedResolver("Intermediate"); err != nil || again != initialNested {
		t.Fatalf("nested resolver cache changed unexpectedly: got=%p want=%p err=%v", again, initialNested, err)
	}

	// Rebuilding from the root project observes the updated reference graph.
	refreshedResolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := refreshedResolver.ResolveQualifiedTypePath(
		[]string{"Intermediate", "Terminal"}, "Types", "TerminalMode",
	)
	if err != nil {
		t.Fatalf("fresh resolver did not observe newly-added nested reference: %v", err)
	}
	if resolved.Kind != EnumType || resolved.ProjectIdentity != terminal.Identity() {
		t.Fatalf("refreshed type = %#v, want terminal enum identity %q", resolved, terminal.Identity())
	}
}

func TestProjectReferenceResolverPreservesResolverIdentityAcrossCycle(t *testing.T) {
	first, err := project.New("CycleFirst")
	if err != nil {
		t.Fatal(err)
	}
	second, err := project.New("CycleSecond")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("FirstAlias", first); err != nil {
		t.Fatal(err)
	}
	if _, err := first.AddModule(&ast.Module{
		Name: "FirstTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "FirstMode", Members: []*ast.EnumMember{{Name: "FirstValue"}}},
		},
	}, "FirstTypes.bas"); err != nil { t.Fatal(err) }
	if _, err := second.AddModule(&ast.Module{
		Name: "SecondTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "SecondMode", Members: []*ast.EnumMember{{Name: "SecondValue"}}},
		},
	}, "SecondTypes.bas"); err != nil { t.Fatal(err) }

	root, err := BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	secondResolver, err := root.ReferencedResolver("SecondAlias")
	if err != nil {
		t.Fatal(err)
	}
	backToRoot, err := secondResolver.ReferencedResolver("FirstAlias")
	if err != nil {
		t.Fatal(err)
	}
	if backToRoot != root {
		t.Fatalf("cycle resolver identity was not reused: got %p, want root %p", backToRoot, root)
	}
	rootAgain, err := backToRoot.ReferencedResolver("SecondAlias")
	if err != nil {
		t.Fatal(err)
	}
	if rootAgain != secondResolver {
		t.Fatalf("second cycle edge rebuilt resolver: got %p, want %p", rootAgain, secondResolver)
	}
	if _, err := secondResolver.ResolveQualifiedType("FirstAlias", "FirstTypes", "FirstMode"); err != nil {
		t.Fatalf("cyclic back-edge could not resolve owner's exported enum: %v", err)
	}
	if _, err := root.ResolveQualifiedType("SecondAlias", "SecondTypes", "SecondMode"); err != nil {
		t.Fatalf("root edge could not resolve referenced project's exported enum: %v", err)
	}
}


func TestAnalyzeProjectSemanticsBindsTransitiveQualifiedNewClassExpression(t *testing.T) {
	third, err := project.New("NewBindingThird")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := third.AddModule(&ast.Module{
		Name: "Widget", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
	}, "Widget.cls"); err != nil {
		t.Fatal(err)
	}
	second, err := project.New("NewBindingSecond")
	if err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("NewBindingConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}

	newExpression := &ast.NewExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		TypeName: "SecondAlias.ThirdAlias.Widget",
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Create", Kind: ast.SubProcedure,
		Body: []ast.Statement{&ast.ExpressionStatement{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Expression: newExpression,
		}},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{procedure},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := analysis.Bindings.Lookup(newExpression)
	if !ok {
		t.Fatal("project-qualified New expression has no semantic binding")
	}
	if binding.Kind != QualifiedMemberBinding || binding.Symbol == nil {
		t.Fatalf("qualified New binding = %#v", binding)
	}
	if binding.Symbol.Kind != ClassSymbol || binding.Symbol.Name != "Widget" ||
		binding.Symbol.ProjectIdentity != third.Identity() {
		t.Fatalf("New binding lost declaring Class identity: %#v", binding.Symbol)
	}
}

func TestProjectReferenceResolverResolvesParsedQualifiedTypeReference(t *testing.T) {
	owner, err := project.New("TypeOwner")
	if err != nil {
		t.Fatal(err)
	}
	_, err = owner.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Customer"},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	bridge, err := project.New("TypeBridge")
	if err != nil {
		t.Fatal(err)
	}
	if err := bridge.AddProjectReference("OwnerAlias", owner); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("TypeConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("BridgeAlias", bridge); err != nil {
		t.Fatal(err)
	}
	_, err = consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "AcceptCustomer", Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "value", Passing: ast.ByVal,
					Type: &ast.TypeReference{
						Name: "Customer", ModuleName: "Types",
						ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
					},
				}},
			},
		},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatalf("analyze qualified project type declaration: %v", err)
	}
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("qualified project type produced diagnostics: %#v", analysis.Diagnostics)
	}
	resolver, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	reference := &ast.TypeReference{
		Name: "Customer", ModuleName: "Types",
		ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
	}
	resolved, err := resolver.ResolveQualifiedTypeReference(reference)
	if err != nil {
		t.Fatalf("resolve parsed qualified type: %v", err)
	}
	if resolved.Kind != UserDefinedType || resolved.Name != "Customer" ||
		resolved.ModuleName != "Types" || resolved.ProjectIdentity != owner.Identity() {
		t.Fatalf("resolved type lost declaration identity: %#v", resolved)
	}
}



func TestProjectAnalysisResolvesQualifiedTypeInsteadOfSameNamedLocalType(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	_, err = library.AddModule(&ast.Module{
		Name: "API", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
		},
	}, "API.bas")
	if err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	_, err = consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Point"},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "RemotePoint", Type: &ast.TypeReference{Name: "Point", ProjectAliases: []string{"LibAlias"}}},
				{Name: "RemotePoints", Type: &ast.TypeReference{Name: "Point", ProjectAliases: []string{"LibAlias"}}, IsArray: true},
			}},
		},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics for qualified scalar and dynamic array declarations: %#v", analysis.Diagnostics)
	}
	local, err := analysis.ResolveTypeReference("Main", &ast.TypeReference{Name: "Point"})
	if err != nil {
		t.Fatalf("resolve local Point: %v", err)
	}
	if local.ProjectIdentity != consumer.Identity() {
		t.Fatalf("unqualified Point resolved to project %q, want consumer %q", local.ProjectIdentity, consumer.Identity())
	}

	qualified, err := analysis.ResolveTypeReference("Main", &ast.TypeReference{
		Name: "Point", ProjectAliases: []string{"LibAlias"},
	})
	if err != nil {
		t.Fatalf("resolve qualified LibAlias.Point: %v", err)
	}
	if qualified.ProjectIdentity != library.Identity() || qualified.ModuleName != "API" {
		t.Fatalf("qualified Point = %#v, want Library.API.Point identity", qualified)
	}

	moduleScope, ok := analysis.Scopes.ModuleScope("Main")
	if !ok {
		t.Fatal("consumer module scope missing")
	}
	remote, ok := moduleScope.LookupLocal("RemotePoint")
	if !ok {
		t.Fatal("qualified declaration symbol RemotePoint missing")
	}
	if remote.DeclaredType == nil ||
		remote.DeclaredType.ProjectIdentity != library.Identity() ||
		remote.DeclaredType.ModuleName != "API" ||
		remote.DeclaredType.Name != "Point" {
		t.Fatalf("qualified declaration lost referenced type identity: %#v", remote.DeclaredType)
	}
}


func TestQualifiedUDTFieldsRetainReferencedTypeIdentity(t *testing.T) {
	pointProject, err := project.New("UDTFieldPointLibrary")
	if err != nil { t.Fatal(err) }
	addUDTModule(t, pointProject, "API",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
	)
	library, err := project.New("UDTFieldLibrary")
	if err != nil { t.Fatal(err) }
	if err := library.AddProjectReference("PointAlias", pointProject); err != nil { t.Fatal(err) }
	// The consumer addresses Point through LibAlias.API, so the directly
	// referenced project must own that module itself. LibraryModels only
	// exercises the nested alias case below.
	addUDTModule(t, library, "API",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
	)
	addUDTModule(t, library, "LibraryModels",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess, Name: "RemoteRecord",
			Fields: []*ast.VariableDeclarator{{
				Name: "Position",
				Type: &ast.TypeReference{Name: "Point", ModuleName: "API", ProjectAliases: []string{"PointAlias"}},
			}},
		},
	)
	consumer, err := project.New("UDTFieldConsumer")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("LibAlias", library); err != nil { t.Fatal(err) }
	addUDTModule(t, consumer, "Models",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "Record",
			Fields: []*ast.VariableDeclarator{
				{Name: "Position", Type: &ast.TypeReference{Name: "Point", ModuleName: "API", ProjectAliases: []string{"LibAlias"}}},
				{Name: "Positions", Type: &ast.TypeReference{Name: "Point", ModuleName: "API", ProjectAliases: []string{"LibAlias"}}, IsArray: true},
			},
		},
	)
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil { t.Fatal(err) }
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", analysis.Diagnostics)
	}
	recordType, err := analysis.ResolveTypeReference("Models", &ast.TypeReference{Name: "Record"})
	if err != nil { t.Fatal(err) }
	descriptor, ok := analysis.Scopes.LookupType(recordType.Identity())
	if !ok { t.Fatal("Record descriptor missing from type registry") }
	if len(descriptor.Fields) != 2 { t.Fatalf("field count = %d, want 2", len(descriptor.Fields)) }
	for _, field := range descriptor.Fields {
		if !field.TypeResolved || field.Type.ProjectIdentity != library.Identity() || field.Type.ModuleName != "API" || field.Type.Name != "Point" {
			t.Errorf("field %s lost referenced type identity: resolved=%v type=%#v error=%q", field.Name, field.TypeResolved, field.Type, field.ResolutionError)
		}
	}
	arrayField := descriptor.Fields[1]
	if arrayField.Array == nil {
		t.Fatal("qualified dynamic array field lost its array descriptor")
	}
	if !arrayField.TypeResolved || arrayField.StorageKind != UDTFieldStorageDynamicArray || !arrayField.Array.Dynamic {
		t.Fatalf("qualified dynamic array field has inconsistent resolution/storage metadata: %#v", arrayField)
	}
	for label, element := range map[string]ResolvedType{
		"field": arrayField.Type,
		"array": arrayField.Array.Element,
	} {
		if element.ProjectIdentity != library.Identity() || element.ModuleName != "API" || element.Name != "Point" || element.Kind != UserDefinedType {
			t.Errorf("%s element lost canonical imported type identity: %#v", label, element)
		}
	}
	// The consumer's registry also indexes imported declarations. Their
	// qualified fields must be resolved in the imported project's own alias
	// namespace, not in the consumer's namespace.
	remoteRecord, err := analysis.ResolveTypeReference("Models", &ast.TypeReference{Name: "RemoteRecord", ModuleName: "LibraryModels", ProjectAliases: []string{"LibAlias"}})
	if err != nil { t.Fatal(err) }
	remoteDescriptor, ok := analysis.Scopes.LookupType(remoteRecord.Identity())
	if !ok { t.Fatal("imported RemoteRecord descriptor missing from consumer registry") }
	if len(remoteDescriptor.Fields) != 1 || !remoteDescriptor.Fields[0].TypeResolved ||
		remoteDescriptor.Fields[0].Type.ProjectIdentity != pointProject.Identity() ||
		remoteDescriptor.Fields[0].Type.ModuleName != "API" {
		t.Fatalf("imported UDT field was not resolved in its owner's reference namespace: %#v", remoteDescriptor.Fields)
	}

	graph, err := BuildUDTDependencyGraph(consumer)
	if err != nil { t.Fatal(err) }
	found := false
	for _, edge := range graph.Edges {
		if edge.From.ProjectIdentity == consumer.Identity() && edge.From.TypeName == "Record" &&
			edge.To.ProjectIdentity == library.Identity() && edge.To.ModuleName == "API" && edge.To.TypeName == "Point" {
			found = true
		}
	}
	if !found { t.Fatalf("UDT dependency graph omitted qualified field edge: %#v", graph.Edges) }
}


func TestProjectAnalysisResolvesQualifiedEnumAgainstSameNamedLocalEnum(t *testing.T) {
	library, err := project.New("EnumIdentityLibrary")
	if err != nil { t.Fatal(err) }
	addUDTModule(t, library, "API",
		&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Mode", Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
	)
	consumer, err := project.New("EnumIdentityConsumer")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("LibAlias", library); err != nil { t.Fatal(err) }
	addUDTModule(t, consumer, "Main",
		&ast.EnumDeclaration{Access: ast.PrivateAccess, Name: "Mode", Members: []*ast.EnumMember{{Name: "Local"}}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "remoteMode",
			Type: &ast.TypeReference{Name: "Mode", ModuleName: "API", ProjectAliases: []string{"LibAlias"}},
		}}},
	)
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil { t.Fatal(err) }
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", analysis.Diagnostics)
	}
	reference := &ast.TypeReference{Name: "Mode", ModuleName: "API", ProjectAliases: []string{"LibAlias"}}
	resolved, err := analysis.ResolveTypeReference("Main", reference)
	if err != nil { t.Fatal(err) }
	if resolved.Kind != EnumType || resolved.ProjectIdentity != library.Identity() || resolved.ModuleName != "API" || resolved.Name != "Mode" {
		t.Fatalf("qualified Enum identity = %#v", resolved)
	}
	descriptor, ok := analysis.Scopes.LookupType(resolved.Identity())
	if !ok {
		t.Fatal("qualified Enum descriptor missing from registry")
	}
	if descriptor.Resolved.Identity() != resolved.Identity() || descriptor.Symbol == nil || descriptor.Symbol.ProjectIdentity != library.Identity() {
		t.Fatalf("Enum registry descriptor lost declaration identity: %#v", descriptor)
	}
	local, err := analysis.ResolveTypeReference("Main", &ast.TypeReference{Name: "Mode"})
	if err != nil { t.Fatal(err) }
	if local.ProjectIdentity != consumer.Identity() {
		t.Fatalf("unqualified Enum should resolve to local declaration: %#v", local)
	}
}


func TestQualifiedUDTArrayWithUnknownAliasDoesNotBecomeVariant(t *testing.T) {
	model, err := project.New("UDTUnknownArrayAlias")
	if err != nil { t.Fatal(err) }
	addUDTModule(t, model, "Models",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess, Name: "Record",
			Fields: []*ast.VariableDeclarator{{
				Name: "Items",
				Type: &ast.TypeReference{Name: "MissingType", ModuleName: "API", ProjectAliases: []string{"MissingAlias"}},
				IsArray: true,
			}},
		},
	)
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	record, err := analysis.ResolveTypeReference("Models", &ast.TypeReference{Name: "Record"})
	if err != nil { t.Fatal(err) }
	descriptor, ok := analysis.Scopes.LookupType(record.Identity())
	if !ok { t.Fatal("Record descriptor missing") }
	if len(descriptor.Fields) != 1 { t.Fatalf("fields = %#v", descriptor.Fields) }
	field := descriptor.Fields[0]
	if field.TypeResolved || field.ResolutionError == "" {
		t.Fatalf("unresolved qualified element was incorrectly accepted: %#v", field)
	}
	if field.Array == nil || !field.Array.Dynamic || field.StorageKind != UDTFieldStorageDynamicArray {
		t.Fatalf("array shape should remain available independently of element resolution: %#v", field)
	}
}


// ---- Consolidated from internal/semantic/project_scopes_test.go ----

func TestBuildProjectScopesIndexesModuleDeclarations(t *testing.T) {
	model, _ := project.New("Sample")
	procedure := &ast.ProcedureDeclaration{
		Name: "Calculate",
		Kind: ast.FunctionProcedure,
		Parameters: []*ast.Parameter{
			{Name: "factor"},
		},
	}
	module, err := model.AddModule(&ast.Module{
		Name: "Core",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "total"}}},
			&ast.ConstantDeclaration{Name: "Limit"},
			procedure,
			&ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "Fast"}}},
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Code"}}},
			&ast.EventDeclaration{Name: "Changed"},
			&ast.ExternalDeclaration{Name: "Sleep"},
		},
	}, "Core.bas")
	if err != nil {
		t.Fatal(err)
	}
	_ = module

	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	moduleScope, ok := scopes.ModuleScope("cOrE")
	if !ok {
		t.Fatal("module scope lookup failed")
	}
	for _, name := range []string{"total", "limit", "calculate", "mode", "fast", "record", "changed", "sleep"} {
		if _, ok := moduleScope.Lookup(name); !ok {
			t.Errorf("module scope cannot resolve %q", name)
		}
	}
	procedureScope, ok := scopes.ProcedureScope(procedure)
	if !ok {
		t.Fatal("procedure scope missing")
	}
	if symbol, ok := procedureScope.Lookup("FACTOR"); !ok || symbol.Kind != ParameterSymbol {
		t.Fatalf("parameter lookup = %#v, %v", symbol, ok)
	}
	if symbol, ok := procedureScope.Lookup("TOTAL"); !ok || symbol.Kind != VariableSymbol {
		t.Fatalf("parent module lookup = %#v, %v", symbol, ok)
	}
	typeScope := scopes.Types[model.Modules[0].Syntax.Declarations[4].(*ast.UserTypeDeclaration)]
	if symbol, ok := typeScope.LookupLocal("code"); !ok || symbol.Kind != VariableSymbol {
		t.Fatalf("user type field lookup = %#v, %v", symbol, ok)
	}
}

func TestBuildProjectScopesCreatesClassSymbol(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	symbol, ok := scopes.Project.Lookup("customer")
	if !ok || symbol.Kind != ClassSymbol {
		t.Fatalf("class module symbol = %#v, %v", symbol, ok)
	}
}

func TestBuildProjectScopesRejectsDuplicateDeclarations(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{
		Name: "Broken",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Value"}}},
			&ast.ConstantDeclaration{Name: "value"},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildProjectScopes(model); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("duplicate declaration error = %v", err)
	}
}

func TestBuildProjectScopesRejectsNilProject(t *testing.T) {
	if _, err := BuildProjectScopes(nil); !errors.Is(err, ErrNilProject) {
		t.Fatalf("nil project error = %v", err)
	}
}

func TestQualifiedModuleMemberLookupPreservesPropertyAccessors(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{
		Name: "Customer",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure},
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure},
		},
	}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	members, ok := scopes.ModuleMember("customer", "VALUE")
	if !ok || len(members) != 2 {
		t.Fatalf("qualified property members = %#v, %v", members, ok)
	}
	if members[0].Kind != ProcedureSymbol || members[1].Kind != ProcedureSymbol {
		t.Fatalf("unexpected member kinds: %#v", members)
	}
	if _, ok := scopes.ModuleMember("customer", "missing"); ok {
		t.Fatal("missing qualified member unexpectedly resolved")
	}
}

func TestClassModuleUsesClassScope(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ModuleScope("Customer")
	if !ok || scope.Kind != ClassScope {
		t.Fatalf("class module scope = %#v", scope)
	}
}

func TestBuildProjectScopesIndexesProcedureLocalDeclarations(t *testing.T) {
	model, _ := project.New("Sample")
	procedure := &ast.ProcedureDeclaration{
		Name:       "Work",
		Parameters: []*ast.Parameter{{Name: "input"}},
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{Name: "count"}, {Name: "buffer"}},
			}},
			&ast.IfStatement{Branches: []*ast.IfBranch{{Body: []ast.Statement{
				&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
					IsStatic: true, Variables: []*ast.VariableDeclarator{{Name: "cached"}},
				}},
			}}}},
			&ast.LocalDeclarationStatement{Declaration: &ast.ConstantDeclaration{Name: "Limit"}},
		},
	}
	_, err := model.AddModule(&ast.Module{Name: "Core", Kind: ast.StandardModule, Declarations: []ast.Declaration{procedure}}, "")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ProcedureScope(procedure)
	if !ok {
		t.Fatal("procedure scope missing")
	}
	for _, name := range []string{"input", "count", "buffer", "cached", "Limit"} {
		if _, ok := scope.LookupLocal(name); !ok {
			t.Errorf("procedure-local name %q not indexed", name)
		}
	}
	if symbol, _ := scope.LookupLocal("Limit"); symbol.Kind != ConstantSymbol {
		t.Fatalf("Limit kind = %v", symbol.Kind)
	}
	if symbol, _ := scope.LookupLocal("cached"); symbol.Kind != VariableSymbol || !symbol.IsStatic {
		t.Fatalf("cached symbol = %#v, want static variable", symbol)
	}
}

func TestBuildProjectScopesRejectsLocalParameterNameCollision(t *testing.T) {
	model, _ := project.New("Sample")
	procedure := &ast.ProcedureDeclaration{
		Name:       "Work",
		Parameters: []*ast.Parameter{{Name: "value"}},
		Body: []ast.Statement{&ast.LocalDeclarationStatement{
			Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "VALUE"}}},
		}},
	}
	_, err := model.AddModule(&ast.Module{Name: "Core", Declarations: []ast.Declaration{procedure}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildProjectScopes(model); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("parameter/local collision error = %v", err)
	}
}

func TestResolveUnqualifiedHonorsModuleVisibility(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "PublicAPI", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "SharedValue"}}},
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
		&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "HiddenValue"}}},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}

	got, err := scopes.ResolveUnqualified("Consumer", "sharedvalue")
	if err != nil || got == nil || got.ModuleName != "PublicAPI" {
		t.Fatalf("public lookup = %#v, %v", got, err)
	}
	got, err = scopes.ResolveUnqualified("Consumer", "hiddenvalue")
	if err != nil || got != nil {
		t.Fatalf("private lookup = %#v, %v; want unresolved", got, err)
	}
	got, err = scopes.ResolveUnqualified("PublicAPI", "hiddenvalue")
	if err != nil || got == nil || got.Access != ast.PrivateAccess {
		t.Fatalf("same-module private lookup = %#v, %v", got, err)
	}
}

func TestResolveUnqualifiedDetectsAmbiguousPublicMembers(t *testing.T) {
	model, _ := project.New("Sample")
	for _, moduleName := range []string{"First", "Second"} {
		_, _ = model.AddModule(&ast.Module{Name: moduleName, Kind: ast.StandardModule, Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Access: ast.PublicAccess, Name: "Mode"},
		}}, "")
	}
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scopes.ResolveUnqualified("Consumer", "mode"); !errors.Is(err, ErrAmbiguousName) {
		t.Fatalf("ambiguous lookup error = %v", err)
	}
}

func TestResolveQualifiedModuleMemberEnforcesVisibility(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "Library", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Open"},
		&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Name: "Internal"},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Save"},
	}}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if symbol, ok := scopes.ResolveQualifiedModuleMember("Client", "Library", "Open"); !ok || symbol.Name != "Open" {
		t.Fatalf("public qualified lookup = %#v, %v", symbol, ok)
	}
	if _, ok := scopes.ResolveQualifiedModuleMember("Client", "Library", "Internal"); ok {
		t.Fatal("private member unexpectedly visible to another module")
	}
	if symbol, ok := scopes.ResolveQualifiedModuleMember("Library", "Library", "Internal"); !ok || symbol.Name != "Internal" {
		t.Fatalf("same-module private lookup = %#v, %v", symbol, ok)
	}
	if _, ok := scopes.ResolveQualifiedModuleMember("Client", "Customer", "Save"); ok {
		t.Fatal("class member incorrectly resolved as a standard module member")
	}
}

func TestResolveClassInstanceMemberHonorsPublicFriendAndPrivate(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Save", Kind: ast.SubProcedure},
		&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "InternalAPI", Kind: ast.SubProcedure},
		&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Name: "Reset", Kind: ast.SubProcedure},
		&ast.ProcedureDeclaration{Access: ast.DefaultAccess, Name: "Unspecified", Kind: ast.SubProcedure},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"save", "INTERNALAPI", "Unspecified"} {
		if symbol, ok := scopes.ResolveClassInstanceMember("client", "customer", name); !ok || symbol == nil {
			t.Errorf("external class instance lookup for %q = %#v, %v", name, symbol, ok)
		}
	}
	for _, name := range []string{"Reset"} {
		if symbol, ok := scopes.ResolveClassInstanceMember("Client", "Customer", name); ok {
			t.Errorf("non-public class member %q unexpectedly visible: %#v", name, symbol)
		}
	}
	if symbol, ok := scopes.ResolveClassInstanceMember("CUSTOMER", "customer", "Reset"); !ok || symbol.Access != ast.PrivateAccess {
		t.Fatalf("same-class private lookup = %#v, %v", symbol, ok)
	}
}

func TestResolveClassInstanceMemberRejectsNonClassAndInvalidFriendSymbol(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.FriendAccess, Variables: []*ast.VariableDeclarator{{Name: "FriendField"}}},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Utilities", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run"},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scopes.ResolveClassInstanceMember("Client", "Utilities", "Run"); ok {
		t.Fatal("standard module was accepted as a class instance target")
	}
	if _, ok := scopes.ResolveClassInstanceMember("Client", "Customer", "FriendField"); ok {
		t.Fatal("Friend field was exposed; Friend visibility is limited to procedures")
	}
}

func TestProcedureParametersAndLocalsInheritProjectAndModuleIdentity(t *testing.T) {
	model, _ := project.New("IdentityProject")
	procedure := &ast.ProcedureDeclaration{
		Name:       "Work",
		Parameters: []*ast.Parameter{{Name: "customer"}},
		Body: []ast.Statement{
			&ast.IfStatement{Branches: []*ast.IfBranch{{Body: []ast.Statement{
				&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
					Variables: []*ast.VariableDeclarator{{Name: "cached"}},
				}},
			}}}},
		},
	}
	_, err := model.AddModule(&ast.Module{
		Name: "Orders", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "Orders.bas")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ProcedureScope(procedure)
	if !ok {
		t.Fatal("procedure scope missing")
	}
	for _, name := range []string{"customer", "cached"} {
		symbol, found := scope.LookupLocal(name)
		if !found {
			t.Fatalf("symbol %q missing", name)
		}
		if symbol.ProjectIdentity != scopes.ProjectIdentity {
			t.Errorf("%s project identity = %q, want %q", name, symbol.ProjectIdentity, scopes.ProjectIdentity)
		}
		if symbol.ModuleName != "Orders" {
			t.Errorf("%s module name = %q, want Orders", name, symbol.ModuleName)
		}
		if symbol.DeclarationScope != scope {
			t.Errorf("%s declaration scope = %p, want procedure scope %p", name, symbol.DeclarationScope, scope)
		}
	}
}

func TestBuildProjectScopesBindsDeclaredClassTypes(t *testing.T) {
	model, _ := project.New("TypeBinding")
	_, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	customerType := func() *ast.TypeReference { return &ast.TypeReference{Name: "Customer", IsObject: true} }
	procedure := &ast.ProcedureDeclaration{
		Name: "Load",
		Kind: ast.FunctionProcedure,
		ReturnType: customerType(),
		Parameters: []*ast.Parameter{{Name: "input", Type: customerType()}},
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{Name: "cached", Type: customerType()}},
			}},
		},
	}
	_, err = model.AddModule(&ast.Module{
		Name: "Orders", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "current", Type: customerType()}}},
			procedure,
		},
	}, "Orders.bas")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	classSymbol, ok := scopes.Project.Lookup("Customer")
	if !ok || classSymbol.Kind != ClassSymbol {
		t.Fatal("Customer class symbol missing")
	}
	moduleScope, _ := scopes.ModuleScope("Orders")
	current, _ := moduleScope.LookupLocal("current")
	procedureSymbol, _ := moduleScope.LookupLocal("Load")
	procedureScope, _ := scopes.ProcedureScope(procedure)
	input, _ := procedureScope.LookupLocal("input")
	cached, _ := procedureScope.LookupLocal("cached")
	for name, symbol := range map[string]*Symbol{
		"module variable": current,
		"parameter": input,
		"local variable": cached,
	} {
		if symbol == nil || symbol.DeclaredType == nil {
			t.Errorf("%s has no resolved declared type", name)
			continue
		}
		if symbol.DeclaredType.Kind != ClassInstanceType {
			t.Errorf("%s type kind = %v, want ClassInstanceType", name, symbol.DeclaredType.Kind)
		}
		if symbol.DeclaredType.Symbol != classSymbol {
			t.Errorf("%s resolved to wrong class symbol: %#v", name, symbol.DeclaredType.Symbol)
		}
		if symbol.DeclaredType.ProjectIdentity != scopes.ProjectIdentity {
			t.Errorf("%s project identity = %q, want %q", name, symbol.DeclaredType.ProjectIdentity, scopes.ProjectIdentity)
		}
	}
	if procedureSymbol == nil || procedureSymbol.ReturnType == nil {
		t.Fatal("function return type was not bound")
	}
	if procedureSymbol.ReturnType.Symbol != classSymbol || procedureSymbol.ReturnType.ProjectIdentity != scopes.ProjectIdentity {
		t.Fatalf("function return type binding = %#v", procedureSymbol.ReturnType)
	}
}

func TestBuildProjectScopesRebuildsIndependentTypeRegistrySnapshot(t *testing.T) {
	model, err := project.New("RegistryRefresh")
	if err != nil {
		t.Fatal(err)
	}
	declaration := &ast.UserTypeDeclaration{
		Access: ast.PublicAccess,
		Name: "Record",
		Fields: []*ast.VariableDeclarator{{Name: "Original", Type: &ast.TypeReference{Name: "String"}}},
	}
	if _, err := model.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{declaration},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}

	first, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	initialDescriptors := first.LookupTypesByName("Record")
	if len(initialDescriptors) != 1 {
		t.Fatalf("initial descriptors = %#v, want exactly one", initialDescriptors)
	}
	firstDescriptor := initialDescriptors[0]
	if len(firstDescriptor.Fields) != 1 || firstDescriptor.Fields[0].Name != "Original" {
		t.Fatalf("initial type descriptor = %#v", firstDescriptor)
	}

	// Model edits are observed only by a newly built semantic snapshot.
	declaration.Fields[0].Name = "Updated"
	second, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if first.TypeRegistry == second.TypeRegistry {
		t.Fatal("rebuilding project scopes reused the previous type registry")
	}
	oldSnapshot, ok := first.LookupType(firstDescriptor.Identity)
	if !ok || oldSnapshot.Fields[0].Name != "Original" {
		t.Fatalf("previous semantic snapshot changed after rebuild: %#v", oldSnapshot.Fields)
	}
	newDescriptors := second.LookupTypesByName("Record")
	if len(newDescriptors) != 1 || newDescriptors[0].Fields[0].Name != "Updated" {
		t.Fatalf("rebuilt type descriptor = %#v", newDescriptors)
	}
}


func TestBuildProjectScopesRetainsPropertyNameConflictForDiagnostics(t *testing.T) {
	model, err := project.New("PropertyNameConflict")
	if err != nil { t.Fatal(err) }
	_, err = model.AddModule(&ast.Module{
		Name: "Module1", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Item"}}},
			&ast.ProcedureDeclaration{Name: "item", Kind: ast.PropertyGetProcedure},
		},
	}, "Module1.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatalf("scope construction should retain conflict for semantic diagnosis: %v", err) }
	moduleScope, ok := scopes.ModuleScope("Module1")
	if !ok || len(moduleScope.LookupAll("item")) != 2 {
		t.Fatalf("property conflict symbols = %#v, want both declarations retained", moduleScope.LookupAll("item"))
	}
}

func TestAnalyzeProjectSemanticsDiagnosesGetForbiddenDeclaredTypes(t *testing.T) {
	model, err := project.New("GetTypes")
	if err != nil { t.Fatal(err) }
	classModule := &ast.Module{Name: "Customer", Kind: ast.ClassModule}
	typesModule := &ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "ContainsObject", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Object"}}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "NestedObject", Fields: []*ast.VariableDeclarator{{Name: "Inner", Type: &ast.TypeReference{Name: "ContainsObject"}}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "ContainsClass", Fields: []*ast.VariableDeclarator{{Name: "Customer", Type: &ast.TypeReference{Name: "Customer"}}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "SafeRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}
	get := func(name string) ast.Statement {
		return &ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: name}}
	}
	getExpression := func(expression ast.Expression) ast.Statement {
		return &ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: expression}
	}
	procedure := &ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
		get("objectValue"), get("classValue"), get("directUDT"), get("nestedUDT"), get("classUDT"),
		get("safeUDT"), get("variantValue"),
		getExpression(&ast.IndexExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "indexedNested"}}),
		getExpression(&ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "nestedUDT"}, Name: "Inner"}),
		getExpression(&ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "safeUDT"}, Name: "Value"}),
	}}
	mainModule := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "objectValue", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "classValue", Type: &ast.TypeReference{Name: "Customer"}},
				{Name: "directUDT", Type: &ast.TypeReference{Name: "ContainsObject"}},
				{Name: "nestedUDT", Type: &ast.TypeReference{Name: "NestedObject"}},
				{Name: "indexedNested", Type: &ast.TypeReference{Name: "NestedObject"}, IsArray: true},
				{Name: "classUDT", Type: &ast.TypeReference{Name: "ContainsClass"}},
				{Name: "safeUDT", Type: &ast.TypeReference{Name: "SafeRecord"}},
				{Name: "variantValue", Type: &ast.TypeReference{IsVariant: true, Name: "Variant"}},
			}},
			procedure,
		},
	}
	for _, item := range []*ast.Module{classModule, typesModule, mainModule} {
		if _, err := model.AddModule(item, item.Name); err != nil { t.Fatal(err) }
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	count := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType { count++ }
	}
	if count != 7 {
		t.Fatalf("forbidden Get target diagnostics = %d, want 7; diagnostics=%+v", count, analysis.Diagnostics)
	}
}

func TestAnalyzeProjectSemanticsRequiresGetTargetToBeVariable(t *testing.T) {
	model, err := project.New("GetTargetClassification")
	if err != nil { t.Fatal(err) }
	procedure := &ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
		&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Answer"}},
	}}
	module := &ast.Module{Name: "Main", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.ConstantDeclaration{Name: "Answer", Value: integerConstant("42")},
		procedure,
	}}
	if _, err := model.AddModule(module, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable { return }
	}
	t.Fatalf("expected Get variable-classification diagnostic, got %+v", analysis.Diagnostics)
}

func TestAnalyzeProjectSemanticsDiagnosesGetClassMembersAndLocalTypes(t *testing.T) {
	model, err := project.New("GetClassAndLocalTargets")
	if err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
			}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "PayloadProperty", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "Object"}},
		},
	}
	localObject := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "localObject", Type: &ast.TypeReference{Name: "Object"}},
		}},
	}
	getIdentifier := func(name string) ast.Statement {
		return &ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: name}}
	}
	getMember := &ast.GetFileStatement{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Target: &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customerValue"},
			Name: "Payload",
		},
	}
	getProperty := &ast.GetFileStatement{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Target: &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customerValue"},
			Name: "PayloadProperty",
		},
	}
	getWithRelative := &ast.WithStatement{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customerValue"},
		Body: []ast.Statement{&ast.GetFileStatement{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Target: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Payload"},
		}},
	}
	procedure := &ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
		localObject, getIdentifier("localObject"), getMember, getProperty, getWithRelative,
	}}
	mainModule := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "customerValue", Type: &ast.TypeReference{Name: "Customer"}},
			}},
			procedure,
		},
	}
	for _, module := range []*ast.Module{classModule, mainModule} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			count++
		}
	}
	if count != 3 {
		t.Fatalf("forbidden Get target diagnostics = %d, want 3 (including With-relative member); diagnostics=%+v", count, analysis.Diagnostics)
	}
	nonVariable := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable {
			nonVariable++
		}
	}
	if nonVariable != 1 {
		t.Fatalf("non-variable Get target diagnostics = %d, want 1 for Property Get; diagnostics=%+v", nonVariable, analysis.Diagnostics)
	}
}
func TestBindWithRelativeGetTargetRecursesThroughCompositeExpressions(t *testing.T) {
	receiver := &ast.IdentifierExpression{Name: "customer"}
	leadingDot := func(name string) ast.Expression {
		return &ast.MemberExpression{Name: name}
	}
	expression := &ast.CallExpression{
		Callee: &ast.IdentifierExpression{Name: "Read"},
		Arguments: []*ast.Argument{{
			Value: &ast.BinaryExpression{
				Left: leadingDot("Payload"),
				Operator: token.Token{},
				Right: &ast.IndexExpression{
					Target: &ast.IdentifierExpression{Name: "items"},
					Indices: []ast.Expression{leadingDot("Index")},
				},
			},
		}},
	}
	bound := bindWithRelativeGetTarget(expression, receiver).(*ast.CallExpression)
	binary := bound.Arguments[0].Value.(*ast.BinaryExpression)
	left := binary.Left.(*ast.MemberExpression)
	if left.Receiver != receiver {
		t.Fatal("leading-dot member in binary operand was not bound to With receiver")
	}
	index := binary.Right.(*ast.IndexExpression)
	indexMember := index.Indices[0].(*ast.MemberExpression)
	if indexMember.Receiver != receiver {
		t.Fatal("leading-dot member in index argument was not bound to With receiver")
	}
	if expression.Arguments[0].Value.(*ast.BinaryExpression).Left.(*ast.MemberExpression).Receiver != nil {
		t.Fatal("binding mutated the original expression tree")
	}
}
func TestResolveStatementsBindsNestedWithRelativeReferences(t *testing.T) {
	relative := func(name string) ast.Expression {
		return &ast.MemberExpression{Name: name}
	}
	statements := []ast.Statement{
		&ast.WithStatement{
			Receiver: &ast.IdentifierExpression{Name: "customer"},
			Body: []ast.Statement{
				&ast.ExpressionStatement{Expression: relative("Payload")},
				&ast.WithStatement{
					Receiver: relative("Address"),
					Body: []ast.Statement{
						&ast.ExpressionStatement{Expression: relative("City")},
					},
				},
			},
		},
	}
	scope := NewScope("test", ProcedureScope, nil)
	if err := scope.Declare(&Symbol{Name: "customer", Kind: VariableSymbol}); err != nil {
		t.Fatal(err)
	}
	bindings := ResolveStatements(statements, scope)
	customerReferences := 0
	for _, binding := range bindings {
		if binding.Name == "customer" && binding.Symbol != nil {
			customerReferences++
		}
		if binding.Name == "" {
			t.Fatalf("unexpected empty lexical binding: %#v", binding)
		}
	}
	if customerReferences != 4 {
		t.Fatalf("resolved customer references = %d, want 4 (outer receiver, outer member, nested With receiver, and nested member)", customerReferences)
	}
	if statements[0].(*ast.WithStatement).Body[0].(*ast.ExpressionStatement).Expression.(*ast.MemberExpression).Receiver != nil {
		t.Fatal("lexical resolution mutated the original leading-dot expression")
	}
}


func TestResolveStatementsKeepsWithReceiverAcrossNestedControlFlowAndRestoresScope(t *testing.T) {
	relative := func(name string) ast.Expression {
		return &ast.MemberExpression{Name: name}
	}
	statements := []ast.Statement{
		&ast.WithStatement{
			Receiver: &ast.IdentifierExpression{Name: "customer"},
			Body: []ast.Statement{
				&ast.IfStatement{Branches: []*ast.IfBranch{{
					Condition: relative("Enabled"),
					Body: []ast.Statement{
						&ast.AssignmentStatement{
							Target: relative("Value"),
							Value:  relative("Input"),
						},
					},
				}}},
				&ast.ForStatement{
					Variable: "index",
					From:     relative("First"),
					To:       relative("Last"),
					Body:     []ast.Statement{&ast.ExpressionStatement{Expression: relative("Item")}},
				},
			},
		},
		// A leading-dot expression after End With must not inherit customer.
		&ast.ExpressionStatement{Expression: relative("Outside")},
	}
	scope := NewScope("test", ProcedureScope, nil)
	if err := scope.Declare(&Symbol{Name: "customer", Kind: VariableSymbol}); err != nil {
		t.Fatal(err)
	}

	bindings := ResolveStatements(statements, scope)
	customerReferences := 0
	for _, binding := range bindings {
		if binding.Name == "customer" && binding.Symbol != nil {
			customerReferences++
		}
	}
	if customerReferences != 7 {
		t.Fatalf("resolved customer references = %d, want 7 (With receiver, If condition, assignment target/value, For bounds, and loop body); bindings=%#v", customerReferences, bindings)
	}
	for _, binding := range bindings {
		if binding.Node == statements[1].(*ast.ExpressionStatement).Expression {
			t.Fatal("leading-dot expression outside With unexpectedly produced a lexical binding")
		}
	}
	if statements[0].(*ast.WithStatement).Body[0].(*ast.IfStatement).Branches[0].Condition.(*ast.MemberExpression).Receiver != nil {
		t.Fatal("lexical resolution mutated the original nested With expression")
	}
}


func TestResolveStatementsTraversesBlocksWithinWithScope(t *testing.T) {
	relative := func(name string) ast.Expression {
		return &ast.MemberExpression{Name: name}
	}
	outside := &ast.ExpressionStatement{Expression: relative("Outside")}
	statements := []ast.Statement{
		&ast.WithStatement{
			Receiver: &ast.IdentifierExpression{Name: "customer"},
			Body: []ast.Statement{
				&ast.BlockStatement{Statements: []ast.Statement{
					&ast.BlockStatement{Statements: []ast.Statement{
						&ast.ExpressionStatement{Expression: relative("Inner")},
					}},
					&ast.AssignmentStatement{
						Target: relative("Value"),
						Value:  &ast.IdentifierExpression{Name: "input"},
					},
				}},
			},
		},
		outside,
	}
	scope := NewScope("test", ProcedureScope, nil)
	for _, symbol := range []*Symbol{
		{Name: "customer", Kind: VariableSymbol},
		{Name: "input", Kind: VariableSymbol},
	} {
		if err := scope.Declare(symbol); err != nil {
			t.Fatal(err)
		}
	}

	bindings := ResolveStatements(statements, scope)
	customerReferences := 0
	inputReferences := 0
	for _, binding := range bindings {
		switch binding.Name {
		case "customer":
			if binding.Symbol != nil {
				customerReferences++
			}
		case "input":
			if binding.Symbol != nil {
				inputReferences++
			}
		}
		if binding.Node == outside.Expression {
			t.Fatal("leading-dot expression after With inherited the previous receiver")
		}
	}
	if customerReferences != 3 {
		t.Fatalf("With receiver references = %d, want 3 (receiver plus two block members); bindings=%#v", customerReferences, bindings)
	}
	if inputReferences != 1 {
		t.Fatalf("ordinary identifier references = %d, want 1; bindings=%#v", inputReferences, bindings)
	}
	if statements[0].(*ast.WithStatement).Body[0].(*ast.BlockStatement).Statements[0].(*ast.BlockStatement).Statements[0].(*ast.ExpressionStatement).Expression.(*ast.MemberExpression).Receiver != nil {
		t.Fatal("block traversal mutated the original AST")
	}
}


func TestAnalyzeProjectSemanticsChecksFixedLengthStringExpressionsAtEveryDeclarationScope(t *testing.T) {
	model, err := project.New("FixedLengthExplicit")
	if err != nil {
		t.Fatal(err)
	}
	identifier := func(name string) ast.Expression {
		return &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: name}
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Run",
		Parameters: []*ast.Parameter{{
			Name: "argument",
			Type: &ast.TypeReference{Name: "String", FixedLength: identifier("missingParameterLength")},
		}},
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{
					Name: "localText",
					Type: &ast.TypeReference{Name: "String", FixedLength: identifier("missingLocalLength")},
					Dimensions: []*ast.ArrayBound{{Upper: identifier("missingLocalUpperBound")}},
				}},
			}},
			&ast.LocalDeclarationStatement{Declaration: &ast.ConstantDeclaration{
				Name: "localLimit", Value: identifier("missingLocalConstantValue"),
			}},
		},
	}
	module := &ast.Module{
		Name: "Module1",
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "moduleText",
				Type: &ast.TypeReference{Name: "String", FixedLength: identifier("missingModuleLength")},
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
	got := make(map[string]int)
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM007" {
			got[diagnostic.Message]++
		}
	}
	for _, name := range []string{"missingModuleLength", "missingParameterLength", "missingLocalLength", "missingLocalUpperBound", "missingLocalConstantValue"} {
		if got["variable or type is not declared: "+name] != 1 {
			t.Errorf("expected exactly one Option Explicit diagnostic for %s; diagnostics = %#v", name, analysis.Diagnostics)
		}
	}
	if len(got) != 5 {
		t.Errorf("got %d distinct fixed-length diagnostics, want 5: %#v", len(got), got)
	}
}

// TestAnalyzeProjectSemanticsDiagnosesAmbiguousDeclarationExpressionMatrix keeps
// declaration-expression ambiguity cases together in the project semantic suite.
func TestAnalyzeProjectSemanticsDiagnosesAmbiguousDeclarationExpressionMatrix(t *testing.T) {
	buildCases := []struct {
		name string
		declaration func(*ast.IdentifierExpression) ast.Declaration
	}{
		{
			name: "parameter default",
			declaration: func(value *ast.IdentifierExpression) ast.Declaration {
				return &ast.ProcedureDeclaration{
					Name: "UseDefault", Kind: ast.SubProcedure,
					Parameters: []*ast.Parameter{{Name: "value", Optional: true, Default: value}},
				}
			},
		},
		{
			name: "enum member value",
			declaration: func(value *ast.IdentifierExpression) ast.Declaration {
				return &ast.EnumDeclaration{
					Name: "Mode", Members: []*ast.EnumMember{{Name: "Ambiguous", Value: value}},
				}
			},
		},
		{
			name: "array upper bound",
			declaration: func(value *ast.IdentifierExpression) ast.Declaration {
				return &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
					Name: "items", Dimensions: []*ast.ArrayBound{{Upper: value}},
				}}}
			},
		},
		{
			name: "fixed string length",
			declaration: func(value *ast.IdentifierExpression) ast.Declaration {
				return &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
					Name: "text", Type: &ast.TypeReference{Name: "String", FixedLength: value},
				}}}
			},
		},
	}

	for _, testCase := range buildCases {
		t.Run(testCase.name, func(t *testing.T) {
			library, err := project.New("Library")
			if err != nil {
				t.Fatal(err)
			}
			for _, moduleName := range []string{"API1", "API2"} {
				_, err := library.AddModule(&ast.Module{
					Name: moduleName, Kind: ast.StandardModule,
					Declarations: []ast.Declaration{
						&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
					},
				}, moduleName+".bas")
				if err != nil {
					t.Fatal(err)
				}
			}
			consumer, err := project.New("Consumer")
			if err != nil {
				t.Fatal(err)
			}
			if err := consumer.AddProjectReference("LibAlias", library); err != nil {
				t.Fatal(err)
			}

			value := &ast.IdentifierExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Name: "Run",
			}
			if _, err := consumer.AddModule(&ast.Module{
				Name: "Main", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{testCase.declaration(value)},
			}, "Main.bas"); err != nil {
				t.Fatal(err)
			}
			analysis, err := AnalyzeProjectSemantics(consumer)
			if err != nil {
				t.Fatal(err)
			}
			if len(analysis.Diagnostics) != 1 {
				t.Fatalf("diagnostics = %#v, want exactly one ambiguity diagnostic", analysis.Diagnostics)
			}
			diagnostic := analysis.Diagnostics[0]
			if diagnostic.Code != "SEM013" {
				t.Fatalf("diagnostic code = %q, want SEM013", diagnostic.Code)
			}
			if diagnostic.Span != value.GetSpan() {
				t.Fatalf("diagnostic span = %#v, want identifier span %#v", diagnostic.Span, value.GetSpan())
			}
		})
	}
}


func TestAnalyzeProjectSemanticsDiagnosesGetTargetWithCrossProjectNestedObjectUDT(t *testing.T) {
	library, err := project.New("GetTargetTypeLibrary")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, library, "API",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "RemoteLeaf",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Object"},
			}},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "RemoteOuter",
			Fields: []*ast.VariableDeclarator{{
				Name: "Inner",
				Type: &ast.TypeReference{Name: "RemoteLeaf", ModuleName: "API"},
			}},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "RemoteSafe",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Long"},
			}},
		},
	)

	consumer, err := project.New("GetTargetTypeConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("LibAlias", library); err != nil {
		t.Fatal(err)
	}
	get := func(name string) ast.Statement {
		return &ast.GetFileStatement{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Target: &ast.IdentifierExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Name: name,
			},
		}
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{
					Name: "remoteOuter",
					Type: &ast.TypeReference{
						Name: "RemoteOuter", ModuleName: "API",
						ProjectAliases: []string{"LibAlias"},
					},
				},
				{
					Name: "remoteSafe",
					Type: &ast.TypeReference{
						Name: "RemoteSafe", ModuleName: "API",
						ProjectAliases: []string{"LibAlias"},
					},
				},
			}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{get("remoteOuter"), get("remoteSafe")},
			},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	var forbidden []source.Diagnostic
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden = append(forbidden, diagnostic)
		}
	}
	if len(forbidden) != 1 {
		t.Fatalf("forbidden Get target diagnostics = %#v, want exactly one for nested imported Object UDT", analysis.Diagnostics)
	}
	if forbidden[0].Span != testSpan() {
		t.Fatalf("diagnostic span = %#v, want Get target span %#v", forbidden[0].Span, testSpan())
	}
}


func TestAnalyzeProjectSemanticsDiagnosesGetClassMemberWithNestedObjectUDT(t *testing.T) {
	model, err := project.New("GetClassNestedUDT")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, model, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "ObjectLeaf",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Object"},
			}},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "NestedPayload",
			Fields: []*ast.VariableDeclarator{{
				Name: "Leaf",
				Type: &ast.TypeReference{Name: "ObjectLeaf"},
			}},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "SafePayload",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Long"},
			}},
		},
	)
	classModule := &ast.Module{
		Name: "Customer",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "Payload", Type: &ast.TypeReference{Name: "NestedPayload"}},
					{Name: "SafePayload", Type: &ast.TypeReference{Name: "SafePayload"}},
				},
			},
		},
	}
	if _, err := model.AddModule(classModule, "Customer.cls"); err != nil {
		t.Fatal(err)
	}
	memberTarget := func(name string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: &ast.IdentifierExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Name: "customer",
			},
			Name: name,
		}
	}
	mainModule := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "customer",
				Type: &ast.TypeReference{Name: "Customer"},
			}}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: memberTarget("Payload")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: memberTarget("SafePayload")},
				},
			},
		},
	}
	if _, err := model.AddModule(mainModule, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	var forbidden []source.Diagnostic
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden = append(forbidden, diagnostic)
		}
	}
	if len(forbidden) != 1 {
		t.Fatalf("forbidden Get target diagnostics = %#v, want exactly one for recursively Object-containing class member", analysis.Diagnostics)
	}
	if forbidden[0].Span != testSpan() {
		t.Fatalf("diagnostic span = %#v, want Get target span %#v", forbidden[0].Span, testSpan())
	}
}


func TestAnalyzeProjectSemanticsDiagnosesQualifiedModuleGetTargets(t *testing.T) {
	model, err := project.New("QualifiedModuleGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	storage := &ast.Module{
		Name: "Storage", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "PrivatePayload", Type: &ast.TypeReference{Name: "Object"}},
			}},
		},
	}
	getModuleMember := func(name string) ast.Statement {
		return &ast.GetFileStatement{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Target: &ast.MemberExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Storage"},
				Name: name,
			},
		}
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				getModuleMember("Payload"),
				getModuleMember("Count"),
				getModuleMember("PrivatePayload"),
			}},
		},
	}
	for _, module := range []*ast.Module{storage, main} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden, nonVariable := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetForbiddenType:
			forbidden++
		case diagnosticGetTargetNotVariable:
			nonVariable++
		}
	}
	if forbidden != 1 || nonVariable != 0 {
		t.Fatalf("qualified module Get diagnostics: forbidden=%d non-variable=%d, want 1 and 0; all=%+v", forbidden, nonVariable, analysis.Diagnostics)
	}
}


// TestAnalyzeProjectSemanticsPrefersShadowingReceiverForQualifiedGetTarget
// ensures a local value named like a standard module is resolved as the
// receiver, rather than being misclassified as ModuleName.Variable.
func TestAnalyzeProjectSemanticsPrefersShadowingReceiverForQualifiedGetTarget(t *testing.T) {
	model, err := project.New("QualifiedModuleGetTargetShadowing")
	if err != nil {
		t.Fatal(err)
	}
	storage := &ast.Module{
		Name: "Storage", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "Payload", Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	box := &ast.Module{
		Name: "Box", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "Payload", Type: &ast.TypeReference{Name: "Object"},
			}}},
		},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Storage", Type: &ast.TypeReference{Name: "Box"},
			}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Target: &ast.MemberExpression{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Storage"},
						Name: "Payload",
					},
				},
			}},
		},
	}
	for _, module := range []*ast.Module{storage, box, main} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	var forbidden []source.Diagnostic
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden = append(forbidden, diagnostic)
		}
	}
	if len(forbidden) != 1 {
		t.Fatalf("forbidden Get target diagnostics = %#v, want exactly one from shadowing Box.Payload (Object), not Storage.Payload (Long)", analysis.Diagnostics)
	}
	if forbidden[0].Span != testSpan() {
		t.Fatalf("diagnostic span = %#v, want Get target span %#v", forbidden[0].Span, testSpan())
	}
}


func TestAnalyzeProjectSemanticsRejectsPropertyAccessorsAsGetFileTargets(t *testing.T) {
	model, err := project.New("GetPropertyAccessorTargets")
	if err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "Record", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "Long"}},
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure, Parameters: []*ast.Parameter{{Name: "rhs", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Name: "ObjectValue", Kind: ast.PropertySetProcedure, Parameters: []*ast.Parameter{{Name: "rhs", Type: &ast.TypeReference{Name: "Object"}}}},
		},
	}
	mainModule := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "recordValue", Type: &ast.TypeReference{Name: "Record"},
			}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "record"},
					Name: "Value",
				}},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "record"},
					Name: "ObjectValue",
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{classModule, mainModule} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	nonVariable := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable {
			nonVariable++
		}
	}
	if nonVariable != 2 {
		t.Fatalf("non-variable Get target diagnostics = %d, want 2 for Property Get and Property Set; diagnostics=%+v", nonVariable, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksGetArrayElementDeclaredTypes(t *testing.T) {
	model, err := project.New("GetArrayElementTargets")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, model, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "ContainsObject",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Object"},
			}},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "SafeRecord",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Long"},
			}},
		},
	)

	arrayTarget := func(name string) ast.Expression {
		return &ast.IndexExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Target: &ast.IdentifierExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Name: name,
			},
			Indices: []ast.Expression{&ast.MissingExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
			}},
		}
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{
					Name: "records",
					Type: &ast.TypeReference{Name: "ContainsObject"},
					IsArray: true,
				},
				{
					Name: "safeRecords",
					Type: &ast.TypeReference{Name: "SafeRecord"},
					IsArray: true,
				},
				{
					Name: "objects",
					Type: &ast.TypeReference{Name: "Object"},
					IsArray: true,
				},
			}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: arrayTarget("records")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: arrayTarget("safeRecords")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: arrayTarget("objects")},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 2 {
		t.Fatalf("forbidden Get array-element diagnostics = %d, want 2 (recursive Object UDT element and Object element); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksNestedUDTGetTargetFieldTypes(t *testing.T) {
	model, err := project.New("NestedUDTGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, model, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "InnerRecord",
			Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "OuterRecord",
			Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: &ast.TypeReference{Name: "InnerRecord"}},
			},
		},
	)
	member := func(receiver ast.Expression, name string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: receiver,
			Name: name,
		}
	}
	outer := &ast.IdentifierExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name: "record",
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "record",
				Type: &ast.TypeReference{Name: "OuterRecord"},
			}}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member(member(outer, "Inner"), "Payload")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member(member(outer, "Inner"), "Count")},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden nested UDT Get target diagnostics = %d, want 1 (Object field only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksIndexedUDTArrayGetTargetFieldTypes(t *testing.T) {
	model, err := project.New("IndexedUDTArrayGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, model, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "LineRecord",
			Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "OrderRecord",
			Fields: []*ast.VariableDeclarator{
				{Name: "Lines", Type: &ast.TypeReference{Name: "LineRecord"}, IsArray: true},
			},
		},
	)
	member := func(receiver ast.Expression, name string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: receiver,
			Name: name,
		}
	}
	record := &ast.IdentifierExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name: "order",
	}
	indexedLines := &ast.IndexExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Target: member(record, "Lines"),
		Indices: []ast.Expression{&ast.MissingExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
		}},
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "order",
				Type: &ast.TypeReference{Name: "OrderRecord"},
			}}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member(indexedLines, "Payload")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member(indexedLines, "Count")},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden indexed UDT-array Get target diagnostics = %d, want 1 (Object element field only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksMultidimensionalGetArrayElementTypes(t *testing.T) {
	model, err := project.New("MultidimensionalGetArrayTargets")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, model, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "ContainsObject",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Object"},
			}},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "SafeRecord",
			Fields: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Long"},
			}},
		},
	)
	indexed := func(name string) ast.Expression {
		return &ast.IndexExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Target: &ast.IdentifierExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Name: name,
			},
			Indices: []ast.Expression{
				&ast.MissingExpression{NodeBase: ast.NodeBase{Span: testSpan()}},
				&ast.MissingExpression{NodeBase: ast.NodeBase{Span: testSpan()}},
			},
		}
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: &ast.TypeReference{Name: "ContainsObject"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}}},
				{Name: "safeRecords", Type: &ast.TypeReference{Name: "SafeRecord"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}}},
			}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: indexed("records")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: indexed("safeRecords")},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden multidimensional Get array-element diagnostics = %d, want 1 (recursive Object UDT only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}

func TestAnalyzeProjectSemanticsChecksImportedNestedUDTGetTargetTypes(t *testing.T) {
	library, err := project.New("ReferencedUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "Types",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess,
				Name: "InnerRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess,
				Name: "OuterRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Inner",
					Type: &ast.TypeReference{Name: "InnerRecord"},
				}},
			},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	model, err := project.New("ImportedNestedUDTGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.AddProjectReference("LibraryAlias", library); err != nil {
		t.Fatal(err)
	}
	record := &ast.IdentifierExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name: "record",
	}
	member := func(receiver ast.Expression, name string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: receiver,
			Name: name,
		}
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "record",
				Type: &ast.TypeReference{
					Name: "OuterRecord",
					ProjectAliases: []string{"LibraryAlias"},
					ModuleName: "Types",
				},
			}}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member(member(record, "Inner"), "Payload")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member(member(record, "Inner"), "Count")},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden imported nested UDT Get target diagnostics = %d, want 1 (imported Object leaf only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksImportedIndexedUDTArrayGetTargetTypes(t *testing.T) {
	library, err := project.New("ImportedArrayUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "Types",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess,
				Name: "LineRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess,
				Name: "OrderRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Lines",
					Type: &ast.TypeReference{Name: "LineRecord"},
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: fixedArrayBoundInteger("0"), Upper: fixedArrayBoundInteger("1")}, {Lower: fixedArrayBoundInteger("0"), Upper: fixedArrayBoundInteger("1")}},
				}},
			},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	model, err := project.New("ImportedIndexedUDTArrayGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.AddProjectReference("LibraryAlias", library); err != nil {
		t.Fatal(err)
	}
	record := &ast.IdentifierExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name: "order",
	}
	lines := &ast.MemberExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Receiver: record,
		Name: "Lines",
	}
	indexedLines := &ast.IndexExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Target: lines,
		Indices: []ast.Expression{
			&ast.MissingExpression{NodeBase: ast.NodeBase{Span: testSpan()}},
			&ast.MissingExpression{NodeBase: ast.NodeBase{Span: testSpan()}},
		},
	}
	member := func(name string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: indexedLines,
			Name: name,
		}
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "order",
				Type: &ast.TypeReference{
					Name: "OrderRecord",
					ProjectAliases: []string{"LibraryAlias"},
					ModuleName: "Types",
				},
			}}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member("Payload")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: member("Count")},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden imported indexed UDT-array Get target diagnostics = %d, want 1 (imported Object leaf only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksWithRelativeNestedUDTGetTargets(t *testing.T) {
	model, err := project.New("WithRelativeNestedUDTGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	addUDTModule(t, model, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "InnerRecord",
			Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			},
		},
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name: "OuterRecord",
			Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: &ast.TypeReference{Name: "InnerRecord"}},
				{Name: "Lines", Type: &ast.TypeReference{Name: "InnerRecord"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: fixedArrayBoundInteger("0"), Upper: fixedArrayBoundInteger("1")}}},
			},
		},
	)
	relative := func(name string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Name: name,
		}
	}
	indexedLine := &ast.IndexExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Target: relative("Lines"),
		Indices: []ast.Expression{&ast.MissingExpression{NodeBase: ast.NodeBase{Span: testSpan()}}},
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "record",
				Type: &ast.TypeReference{Name: "OuterRecord"},
			}}},
			&ast.ProcedureDeclaration{
				Name: "Read",
				Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.WithStatement{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{
							NodeBase: ast.NodeBase{Span: testSpan()},
							Name: "record",
						},
						Body: []ast.Statement{
							&ast.GetFileStatement{
								NodeBase: ast.NodeBase{Span: testSpan()},
								Target: &ast.MemberExpression{
									NodeBase: ast.NodeBase{Span: testSpan()},
									Receiver: relative("Inner"),
									Name: "Payload",
								},
							},
							&ast.GetFileStatement{
								NodeBase: ast.NodeBase{Span: testSpan()},
								Target: &ast.MemberExpression{
									NodeBase: ast.NodeBase{Span: testSpan()},
									Receiver: relative("Inner"),
									Name: "Count",
								},
							},
							&ast.GetFileStatement{
								NodeBase: ast.NodeBase{Span: testSpan()},
								Target: &ast.MemberExpression{
									NodeBase: ast.NodeBase{Span: testSpan()},
									Receiver: indexedLine,
									Name: "Payload",
								},
							},
							&ast.GetFileStatement{
								NodeBase: ast.NodeBase{Span: testSpan()},
								Target: &ast.MemberExpression{
									NodeBase: ast.NodeBase{Span: testSpan()},
									Receiver: indexedLine,
									Name: "Count",
								},
							},
							&ast.WithStatement{
								NodeBase: ast.NodeBase{Span: testSpan()},
								Receiver: indexedLine,
								Body: []ast.Statement{
									&ast.GetFileStatement{
										NodeBase: ast.NodeBase{Span: testSpan()},
										Target: &ast.MemberExpression{
											NodeBase: ast.NodeBase{Span: testSpan()},
											Name: "Payload",
										},
									},
									&ast.GetFileStatement{
										NodeBase: ast.NodeBase{Span: testSpan()},
										Target: &ast.MemberExpression{
											NodeBase: ast.NodeBase{Span: testSpan()},
											Name: "Count",
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan())
			}
		}
	}
	if forbidden != 3 {
		t.Fatalf("forbidden With-relative nested UDT Get target diagnostics = %d, want 3 (Object leaves only, including nested With); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksWithRelativeImportedUDTArrayGetTargets(t *testing.T) {
	library, err := project.New("WithRelativeImportedUDTArrayLibrary")
	if err != nil { t.Fatal(err) }
	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "LineRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "OrderRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Lines", Type: &ast.TypeReference{Name: "LineRecord"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: fixedArrayBoundInteger("0"), Upper: fixedArrayBoundInteger("1")}, {Lower: fixedArrayBoundInteger("0"), Upper: fixedArrayBoundInteger("1")}}},
			}},
		},
	}, "Types.bas"); err != nil { t.Fatal(err) }

	model, err := project.New("WithRelativeImportedUDTArrayGetTargets")
	if err != nil { t.Fatal(err) }
	if err := model.AddProjectReference("LibraryAlias", library); err != nil { t.Fatal(err) }
	span := testSpan()
	missing := func() ast.Expression { return &ast.MissingExpression{NodeBase: ast.NodeBase{Span: span}} }
	indexedLines := &ast.IndexExpression{
		NodeBase: ast.NodeBase{Span: span},
		Target: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}, Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "order"}, Name: "Lines"},
		Indices: []ast.Expression{missing(), missing()},
	}
	relative := func(name string) ast.Expression {
		return &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}, Name: name}
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "order", Type: &ast.TypeReference{
				Name: "OrderRecord", ProjectAliases: []string{"LibraryAlias"}, ModuleName: "Types",
			}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.WithStatement{NodeBase: ast.NodeBase{Span: span}, Receiver: indexedLines, Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: span}, Target: relative("Payload")},
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: span}, Target: relative("Count")},
				}},
			}},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != span { t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, span) }
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden With-relative imported UDT-array Get target diagnostics = %d, want 1 (imported Object leaf only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksQualifiedModuleGetTargets(t *testing.T) {
	model, err := project.New("QualifiedModuleGetTargets")
	if err != nil { t.Fatal(err) }
	storage := &ast.Module{
		Name: "Storage", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}
	if _, err := model.AddModule(storage, "Storage.bas"); err != nil { t.Fatal(err) }
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Storage"},
					Name: "Payload",
				}},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Storage"},
					Name: "Count",
				}},
			}},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() { t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan()) }
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden qualified-module Get target diagnostics = %d, want 1 (Object module variable only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsChecksReferencedQualifiedModuleGetTargets(t *testing.T) {
	library, err := project.New("ReferencedQualifiedGetLibrary")
	if err != nil { t.Fatal(err) }
	storage := &ast.Module{
		Name: "Storage", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}
	if _, err := library.AddModule(storage, "Storage.bas"); err != nil { t.Fatal(err) }
	model, err := project.New("ReferencedQualifiedGetTargets")
	if err != nil { t.Fatal(err) }
	if err := model.AddProjectReference("LibraryAlias", library); err != nil { t.Fatal(err) }
	qualified := func(member string) ast.Expression {
		return &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: testSpan()},
			Receiver: &ast.MemberExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "LibraryAlias"},
				Name: "Storage",
			},
			Name: member,
		}
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: qualified("Payload")},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: qualified("Count")},
			}},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	forbidden := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType {
			forbidden++
			if diagnostic.Span != testSpan() { t.Errorf("diagnostic span = %#v, want Get target span %#v", diagnostic.Span, testSpan()) }
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden referenced-qualified module Get target diagnostics = %d, want 1 (imported Object variable only); diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
}


func TestAnalyzeProjectSemanticsDoesNotExposePrivateReferencedModuleGetTargets(t *testing.T) {
	tests := []struct {
		name string
		access ast.AccessModifier
		privateModule bool
	}{
		{name: "private member", access: ast.PrivateAccess},
		{name: "option private module", access: ast.PublicAccess, privateModule: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library, err := project.New("HiddenGetLibrary")
			if err != nil { t.Fatal(err) }
			storage := &ast.Module{
				Name: "Storage", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Access: test.access, Variables: []*ast.VariableDeclarator{
						{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
					}},
				},
			}
			if test.privateModule {
				storage.Options = []*ast.OptionStatement{{
					Name: "Private",
					Value: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Module"},
				}}
			}
			if _, err := library.AddModule(storage, "Storage.bas"); err != nil { t.Fatal(err) }
			model, err := project.New("HiddenReferencedGetTargets")
			if err != nil { t.Fatal(err) }
			if err := model.AddProjectReference("LibraryAlias", library); err != nil { t.Fatal(err) }
			target := &ast.MemberExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Receiver: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "LibraryAlias"},
					Name: "Storage",
				},
				Name: "Payload",
			}
			main := &ast.Module{Name: "Main", Kind: ast.StandardModule, Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: target},
				}},
			}}
			if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil { t.Fatal(err) }
			for _, diagnostic := range analysis.Diagnostics {
				if diagnostic.Code == diagnosticGetTargetForbiddenType || diagnostic.Code == diagnosticGetTargetNotVariable {
					t.Errorf("inaccessible referenced member produced Get target diagnostic: %+v", diagnostic)
				}
			}
		})
	}
}



func TestAnalyzeProjectSemanticsDoesNotMisclassifyUnresolvedReferencedGetTargets(t *testing.T) {
	tests := []struct {
		name string
		moduleName string
		memberName string
	}{
		{name: "missing member", moduleName: "Storage", memberName: "Missing"},
		{name: "missing module", moduleName: "UnknownStorage", memberName: "Payload"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library, err := project.New("UnresolvedGetLibrary")
			if err != nil { t.Fatal(err) }
			storage := &ast.Module{Name: "Storage", Kind: ast.StandardModule, Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
					{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				}},
			}}
			if _, err := library.AddModule(storage, "Storage.bas"); err != nil { t.Fatal(err) }
			model, err := project.New("UnresolvedReferencedGetTargets")
			if err != nil { t.Fatal(err) }
			if err := model.AddProjectReference("LibraryAlias", library); err != nil { t.Fatal(err) }
			target := &ast.MemberExpression{
				NodeBase: ast.NodeBase{Span: testSpan()},
				Receiver: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "LibraryAlias"},
					Name: test.moduleName,
				},
				Name: test.memberName,
			}
			main := &ast.Module{Name: "Main", Kind: ast.StandardModule, Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: target},
				}},
			}}
			if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil { t.Fatal(err) }
			for _, diagnostic := range analysis.Diagnostics {
				if diagnostic.Code == diagnosticGetTargetForbiddenType || diagnostic.Code == diagnosticGetTargetNotVariable {
					t.Errorf("unresolved referenced member was misclassified as a Get target: %+v", diagnostic)
				}
			}
		})
	}
}


func TestAnalyzeProjectSemanticsChecksReferencedClassInstanceGetTargets(t *testing.T) {
	tests := []struct {
		name string
		access ast.AccessModifier
		typeName string
		wantForbidden int
	}{
		{name: "public object member", access: ast.PublicAccess, typeName: "Object", wantForbidden: 1},
		{name: "public scalar member", access: ast.PublicAccess, typeName: "Long"},
		{name: "private object member", access: ast.PrivateAccess, typeName: "Object"},
		{name: "friend object member", access: ast.FriendAccess, typeName: "Object"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library, err := project.New("ReferencedClassGetLibrary")
			if err != nil { t.Fatal(err) }
			classModule := &ast.Module{
				Name: "Record", Kind: ast.ClassModule,
				Attributes: []*ast.Attribute{{
					Name: "VB_Exposed",
					Value: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "True"},
				}},
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Access: test.access, Variables: []*ast.VariableDeclarator{
						{Name: "Payload", Type: &ast.TypeReference{Name: test.typeName}},
					}},
				},
			}
			if _, err := library.AddModule(classModule, "Record.cls"); err != nil { t.Fatal(err) }
			model, err := project.New("ReferencedClassGetTargets")
			if err != nil { t.Fatal(err) }
			if err := model.AddProjectReference("LibraryAlias", library); err != nil { t.Fatal(err) }
			main := &ast.Module{
				Name: "Main", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
						{Name: "item", Type: &ast.TypeReference{ProjectAliases: []string{"LibraryAlias"}, Name: "Record"}},
					}},
					&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
						&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
							NodeBase: ast.NodeBase{Span: testSpan()},
							Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "item"},
							Name: "Payload",
						}},
					}},
				},
			}
			if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil { t.Fatal(err) }
			forbidden := 0
			for _, diagnostic := range analysis.Diagnostics {
				if diagnostic.Code == diagnosticGetTargetForbiddenType {
					forbidden++
				}
				if diagnostic.Code == diagnosticGetTargetNotVariable {
					t.Errorf("class member variable produced not-variable diagnostic: %+v", diagnostic)
				}
			}
			if forbidden != test.wantForbidden {
				t.Fatalf("forbidden Get target diagnostics = %d, want %d; diagnostics=%+v", forbidden, test.wantForbidden, analysis.Diagnostics)
			}
		})
	}
}


func TestAnalyzeProjectSemanticsChecksReferencedClassMemberUDTGetTargets(t *testing.T) {
	tests := []struct {
		name string
		fieldType string
		wantForbidden int
	}{
		{name: "UDT contains Object", fieldType: "Object", wantForbidden: 1},
		{name: "UDT contains scalar", fieldType: "Long"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library, err := project.New("ReferencedClassUDTLibrary")
			if err != nil { t.Fatal(err) }
			types := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Envelope", Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: test.fieldType}},
				}},
			}}
			if _, err := library.AddModule(types, "Types.bas"); err != nil { t.Fatal(err) }
			classModule := &ast.Module{
				Name: "Record", Kind: ast.ClassModule,
				Attributes: []*ast.Attribute{{
					Name: "VB_Exposed",
					Value: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "True"},
				}},
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
						{Name: "Payload", Type: &ast.TypeReference{Name: "Envelope"}},
					}},
				},
			}
			if _, err := library.AddModule(classModule, "Record.cls"); err != nil { t.Fatal(err) }
			model, err := project.New("ReferencedClassUDTGetTargets")
			if err != nil { t.Fatal(err) }
			if err := model.AddProjectReference("LibraryAlias", library); err != nil { t.Fatal(err) }
			main := &ast.Module{Name: "Main", Kind: ast.StandardModule, Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
					{Name: "item", Type: &ast.TypeReference{ProjectAliases: []string{"LibraryAlias"}, Name: "Record"}},
				}},
				&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
					&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "item"},
						Name: "Payload",
					}},
				}},
			}}
			if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil { t.Fatal(err) }
			forbidden := 0
			for _, diagnostic := range analysis.Diagnostics {
				if diagnostic.Code == diagnosticGetTargetForbiddenType { forbidden++ }
				if diagnostic.Code == diagnosticGetTargetNotVariable {
					t.Errorf("UDT-backed class member produced not-variable diagnostic: %+v", diagnostic)
				}
			}
			if forbidden != test.wantForbidden {
				t.Fatalf("forbidden Get target diagnostics = %d, want %d; diagnostics=%+v", forbidden, test.wantForbidden, analysis.Diagnostics)
			}
		})
	}
}

func TestAnalyzeProjectSemanticsChecksLocalClassInstanceGetTargets(t *testing.T) {
	model, err := project.New("LocalClassGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "Record",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Hidden", Type: &ast.TypeReference{Name: "Object"}},
			}},
		},
	}
	mainModule := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "item", Type: &ast.TypeReference{Name: "Record"}},
			}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "item"},
					Name: "Payload",
				}},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "item"},
					Name: "Count",
				}},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "item"},
					Name: "Hidden",
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{classModule, mainModule} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	forbidden, nonVariable := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetForbiddenType:
			forbidden++
			if diagnostic.Span != testSpan() {
				t.Errorf("forbidden target diagnostic span = %#v, want %#v", diagnostic.Span, testSpan())
			}
		case diagnosticGetTargetNotVariable:
			nonVariable++
		}
	}
	if forbidden != 1 {
		t.Fatalf("forbidden local Class Get target diagnostics = %d, want 1 for Public Object member; diagnostics=%+v", forbidden, analysis.Diagnostics)
	}
	if nonVariable != 0 {
		t.Fatalf("local Class data members produced non-variable diagnostics = %d, want 0; diagnostics=%+v", nonVariable, analysis.Diagnostics)
	}
}


// Late-bound member receivers cannot be assigned a declared member type during
// static Get-target analysis. Keep these cases unresolved rather than emitting
// a speculative variable/type diagnostic.
func TestAnalyzeProjectSemanticsLeavesLateBoundGetTargetsUnresolved(t *testing.T) {
	model, err := project.New("LateBoundGetTargets")
	if err != nil {
		t.Fatal(err)
	}
	main := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "lateObject", Type: &ast.TypeReference{Name: "Object"}},
				{Name: "lateVariant", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "lateObject"},
					Name: "Payload",
				}},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "lateVariant"},
					Name: "Payload",
				}},
			}},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetForbiddenType || diagnostic.Code == diagnosticGetTargetNotVariable {
			t.Errorf("late-bound receiver was speculatively classified as a Get target: %+v", diagnostic)
		}
	}
}


// Indexed Property Get/Let accessors are callable properties, not variable
// storage locations. Indexing must not make them valid Binary Get targets.
func TestAnalyzeProjectSemanticsRejectsIndexedPropertyGetTargets(t *testing.T) {
	model, err := project.New("IndexedGetPropertyAccessorTargets")
	if err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "Record",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "Item",
				Kind: ast.PropertyGetProcedure,
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
				// Even an Object-returning property is not a variable Get target.
				ReturnType: &ast.TypeReference{Name: "Object"},
			},
			&ast.ProcedureDeclaration{
				Name: "Item",
				Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{
					{Name: "index", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "rhs", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
		},
	}
	mainModule := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "recordValue", Type: &ast.TypeReference{Name: "Record"},
			}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.IndexExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Target: &ast.MemberExpression{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "recordValue"},
						Name: "Item",
					},
					Indices: []ast.Expression{&ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "index"}},
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{classModule, mainModule} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	nonVariable, forbiddenType := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetNotVariable:
			nonVariable++
			if diagnostic.Span != testSpan() {
				t.Errorf("indexed Property Get diagnostic span = %#v, want %#v", diagnostic.Span, testSpan())
			}
		case diagnosticGetTargetForbiddenType:
			forbiddenType++
		}
	}
	if nonVariable != 1 {
		t.Fatalf("indexed Property Get target diagnostics = %d, want 1; diagnostics=%+v", nonVariable, analysis.Diagnostics)
	}
	if forbiddenType != 0 {
		t.Fatalf("non-variable indexed Property Get target produced %d forbidden-type diagnostics, want 0; diagnostics=%+v", forbiddenType, analysis.Diagnostics)
	}
}


// A call-shaped class receiver invokes its implicit default Property Get.
// It is a property invocation, not a variable storage location for Binary Get.
func TestAnalyzeProjectSemanticsRejectsImplicitDefaultPropertyGetTargets(t *testing.T) {
	model, err := project.New("ImplicitDefaultPropertyGetTarget")
	if err != nil {
		t.Fatal(err)
	}
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
			ReturnType: &ast.TypeReference{Name: "Object"},
		}},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "customerValue", Type: &ast.TypeReference{Name: "Customer"}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customerValue"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{customer, main} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	nonVariable, forbiddenType := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetNotVariable:
			nonVariable++
			if diagnostic.Span != testSpan() {
				t.Errorf("implicit default-property Get diagnostic span = %#v, want %#v", diagnostic.Span, testSpan())
			}
		case diagnosticGetTargetForbiddenType:
			forbiddenType++
		}
	}
	if nonVariable != 1 {
		t.Fatalf("implicit default Property Get target diagnostics = %d, want 1; diagnostics=%+v", nonVariable, analysis.Diagnostics)
	}
	if forbiddenType != 0 {
		t.Fatalf("default Property Get result type produced %d forbidden-variable-type diagnostics, want 0; diagnostics=%+v", forbiddenType, analysis.Diagnostics)
	}
}



 // Explicit member invocation remains a property access, not a variable target.
func TestAnalyzeProjectSemanticsRejectsExplicitPropertyGetCallTargets(t *testing.T) {
	model, err := project.New("ExplicitPropertyGetCallTarget")
	if err != nil {
		t.Fatal(err)
	}
	record := &ast.Module{
		Name: "Record", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
			ReturnType: &ast.TypeReference{Name: "Object"},
		}},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "recordValue", Type: &ast.TypeReference{Name: "Record"}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.MemberExpression{
						NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "recordValue"},
						Name: "Item",
					},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{record, main} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	nonVariable, forbiddenType := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetNotVariable:
			nonVariable++
			if diagnostic.Span != testSpan() {
				t.Errorf("explicit Property Get diagnostic span = %#v, want %#v", diagnostic.Span, testSpan())
			}
		case diagnosticGetTargetForbiddenType:
			forbiddenType++
		}
	}
	if nonVariable != 1 || forbiddenType != 0 {
		t.Fatalf("explicit Property Get call diagnostics: SEM030=%d SEM031=%d; want 1 and 0; all=%+v",
			nonVariable, forbiddenType, analysis.Diagnostics)
	}
}



 // A member selected from an implicit default-property result remains a
 // non-variable target throughout the member chain.
func TestAnalyzeProjectSemanticsRejectsNestedImplicitDefaultPropertyGetTargets(t *testing.T) {
	model, err := project.New("NestedImplicitDefaultPropertyGetTarget")
	if err != nil {
		t.Fatal(err)
	}
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
			ReturnType: &ast.TypeReference{Name: "Object"},
		}},
	}
	defaultInvocation := &ast.CallExpression{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Callee: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customerValue"},
		Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "customerValue", Type: &ast.TypeReference{Name: "Customer"}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.MemberExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Receiver: defaultInvocation,
					Name: "Name",
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{customer, main} {
		if _, err := model.AddModule(module, module.Name); err != nil {
			t.Fatal(err)
		}
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	nonVariable, forbiddenType := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetNotVariable:
			nonVariable++
			if diagnostic.Span != testSpan() {
				t.Errorf("nested default-property Get diagnostic span = %#v, want %#v", diagnostic.Span, testSpan())
			}
		case diagnosticGetTargetForbiddenType:
			forbiddenType++
		}
	}
	if nonVariable != 1 || forbiddenType != 0 {
		t.Fatalf("nested default Property Get diagnostics: SEM030=%d SEM031=%d; want 1 and 0; all=%+v",
			nonVariable, forbiddenType, analysis.Diagnostics)
	}
}



 // The parser intentionally keeps x(i) syntax neutral. Semantic analysis
 // distinguishes declared array element lvalues from function invocations.
func TestAnalyzeProjectSemanticsDistinguishesArrayElementAndFunctionCallGetTargets(t *testing.T) {
	model, err := project.New("ArrayElementVsFunctionGetTarget")
	if err != nil {
		t.Fatal(err)
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "items"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "MakeValue"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
			&ast.ProcedureDeclaration{Name: "MakeValue", Kind: ast.FunctionProcedure, ReturnType: &ast.TypeReference{Name: "Long"}},
		},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	nonVariable, forbiddenType := 0, 0
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case diagnosticGetTargetNotVariable:
			nonVariable++
			if diagnostic.Span != testSpan() {
				t.Errorf("call-shaped Get diagnostic span = %#v, want %#v", diagnostic.Span, testSpan())
			}
		case diagnosticGetTargetForbiddenType:
			forbiddenType++
		}
	}
	if nonVariable != 1 || forbiddenType != 0 {
		t.Fatalf("array/function Get diagnostics: SEM030=%d SEM031=%d; want 1 and 0; all=%+v",
			nonVariable, forbiddenType, analysis.Diagnostics)
	}
}



func TestAnalyzeProjectSemanticsAcceptsUDTArrayFieldGetTarget(t *testing.T) {
	model, err := project.New("UDTArrayFieldGetTarget")
	if err != nil { t.Fatal(err) }
	record := &ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.UserTypeDeclaration{
			Name: "Record",
			Fields: []*ast.VariableDeclarator{{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: &ast.TypeReference{Name: "Record"}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "record"}, Name: "items"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{record, main} {
		if _, err := model.AddModule(module, module.Name); err != nil { t.Fatal(err) }
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable || diagnostic.Code == diagnosticGetTargetForbiddenType {
			t.Fatalf("UDT array field element should be a valid Get target: %+v", diagnostic)
		}
	}
}



func TestAnalyzeProjectSemanticsAcceptsClassArrayMemberGetTarget(t *testing.T) {
	model, err := project.New("ClassArrayMemberGetTarget")
	if err != nil { t.Fatal(err) }
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.VariableDeclaration{
			Access: ast.PublicAccess,
			Variables: []*ast.VariableDeclarator{{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()},
						Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customer"}, Name: "items"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{customer, main} {
		if _, err := model.AddModule(module, module.Name); err != nil { t.Fatal(err) }
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable || diagnostic.Code == diagnosticGetTargetForbiddenType {
			t.Fatalf("class array member element should be a valid Get target: %+v", diagnostic)
		}
	}
}

func TestAnalyzeProjectSemanticsAcceptsNestedUDTArrayFieldGetTarget(t *testing.T) {
	model, err := project.New("NestedUDTArrayFieldGetTarget")
	if err != nil { t.Fatal(err) }
	records := &ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Customer", Fields: []*ast.VariableDeclarator{{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.UserTypeDeclaration{Name: "Order", Fields: []*ast.VariableDeclarator{{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}}}},
		},
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "order", Type: &ast.TypeReference{Name: "Order"}}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "items",
						Receiver: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customer",
							Receiver: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "order"}}},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	for _, module := range []*ast.Module{records, main} {
		if _, err := model.AddModule(module, module.Name); err != nil { t.Fatal(err) }
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable || diagnostic.Code == diagnosticGetTargetForbiddenType {
			t.Fatalf("nested UDT array field element should be a valid Get target: %+v", diagnostic)
		}
	}
}



func TestAnalyzeProjectSemanticsAcceptsReferencedClassArrayMemberGetTarget(t *testing.T) {
	library, err := project.New("ReferencedClassArrayLibrary")
	if err != nil { t.Fatal(err) }
	library.GUID = "{REFERENCED-CLASS-ARRAY}"
	if _, err := library.AddModule(&ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{&ast.VariableDeclaration{
			Access: ast.PublicAccess,
			Variables: []*ast.VariableDeclarator{{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}, "Customer.cls"); err != nil { t.Fatal(err) }

	consumer, err := project.New("ReferencedClassArrayConsumer")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("CustomerLib", library); err != nil { t.Fatal(err) }
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "customer", Type: &ast.TypeReference{Name: "Customer", ProjectAliases: []string{"CustomerLib"}},
			}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver:
						&ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customer"}, Name: "items"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	if _, err := consumer.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable || diagnostic.Code == diagnosticGetTargetForbiddenType {
			t.Fatalf("referenced class array element should be a valid Get target: %+v", diagnostic)
		}
	}
	resolved, err := analysis.ResolveTypeReference("Main", &ast.TypeReference{Name: "Customer", ProjectAliases: []string{"CustomerLib"}})
	if err != nil { t.Fatal(err) }
	if resolved.Kind != ClassInstanceType || resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("referenced class type lost project identity: %#v", resolved)
	}
}



func TestAnalyzeProjectSemanticsAcceptsMultiHopReferencedClassArrayGetTarget(t *testing.T) {
	terminal, err := project.New("TerminalArrayClassLibrary")
	if err != nil { t.Fatal(err) }
	terminal.GUID = "{TERMINAL-ARRAY-CLASS}"
	if _, err := terminal.AddModule(&ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{&ast.VariableDeclaration{
			Access: ast.PublicAccess,
			Variables: []*ast.VariableDeclarator{{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}, "Customer.cls"); err != nil { t.Fatal(err) }

	intermediate, err := project.New("IntermediateArrayClassLibrary")
	if err != nil { t.Fatal(err) }
	intermediate.GUID = "{INTERMEDIATE-ARRAY-CLASS}"
	if err := intermediate.AddProjectReference("TerminalAlias", terminal); err != nil { t.Fatal(err) }

	consumer, err := project.New("MultiHopArrayClassConsumer")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("IntermediateAlias", intermediate); err != nil { t.Fatal(err) }
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "customerValue", Type: &ast.TypeReference{Name: "Customer", ProjectAliases: []string{"IntermediateAlias", "TerminalAlias"}},
			}}},
			&ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure, Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Receiver:
						&ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "customerValue"}, Name: "items"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			}},
		},
	}
	if _, err := consumer.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable || diagnostic.Code == diagnosticGetTargetForbiddenType {
			t.Fatalf("multi-hop referenced class array element should be a valid Get target: %+v", diagnostic)
		}
	}
	resolved, err := analysis.ResolveTypeReference("Main", &ast.TypeReference{
		Name: "Customer", ProjectAliases: []string{"IntermediateAlias", "TerminalAlias"},
	})
	if err != nil { t.Fatal(err) }
	if resolved.Kind != ClassInstanceType || resolved.ProjectIdentity != terminal.Identity() {
		t.Fatalf("multi-hop class type lost terminal project identity: %#v", resolved)
	}
}



func TestAnalyzeProjectSemanticsAcceptsArrayParameterGetTarget(t *testing.T) {
	model, err := project.New("ArrayParameterGetTarget")
	if err != nil { t.Fatal(err) }
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Name: "Read", Kind: ast.SubProcedure,
			Parameters: []*ast.Parameter{{Name: "values", IsArray: true, Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}}},
			Body: []ast.Statement{
				&ast.GetFileStatement{NodeBase: ast.NodeBase{Span: testSpan()}, Target: &ast.CallExpression{
					NodeBase: ast.NodeBase{Span: testSpan()},
					Callee: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "values"},
					Arguments: []*ast.Argument{{Value: &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: testSpan()}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1", Span: testSpan()}}}},
				}},
			},
		}},
	}
	if _, err := model.AddModule(main, "Main.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == diagnosticGetTargetNotVariable || diagnostic.Code == diagnosticGetTargetForbiddenType {
			t.Fatalf("array parameter element should be a valid Get target: %+v", diagnostic)
		}
	}
}


func defaultMemberTestAttribute(member, value string) *ast.Attribute {
	return &ast.Attribute{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     member + ".VB_UserMemId",
		Value: &ast.LiteralExpression{Token: token.Token{
			Kind: token.IntegerLiteral, Lexeme: value, Span: testSpan(),
		}},
	}
}

func TestBuildProjectScopesIndexesValidatedDefaultMembers(t *testing.T) {
	cases := []struct {
		name       string
		kind       ast.ProcedureKind
		value      string
		parameters []*ast.Parameter
	}{
		{name: "property get decimal", kind: ast.PropertyGetProcedure, value: "0"},
		{name: "required index property get", kind: ast.PropertyGetProcedure, value: "0", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}}},
		{name: "optional property get", kind: ast.PropertyGetProcedure, value: "0", parameters: []*ast.Parameter{{Name: "index", Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}}},
		{name: "paramarray property get", kind: ast.PropertyGetProcedure, value: "0", parameters: []*ast.Parameter{{Name: "indexes", ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}}},
		{name: "optional function", kind: ast.FunctionProcedure, value: "0", parameters: []*ast.Parameter{{Name: "fallback", Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}}},
		{name: "function decimal", kind: ast.FunctionProcedure, value: "0"},
		{name: "hexadecimal zero", kind: ast.PropertyGetProcedure, value: "&H0"},
		{name: "octal zero", kind: ast.PropertyGetProcedure, value: "&O0"},
		{name: "explicit positive zero", kind: ast.PropertyGetProcedure, value: "+0"},
		{name: "negative zero", kind: ast.PropertyGetProcedure, value: "-0"},
		{name: "integer type character", kind: ast.PropertyGetProcedure, value: "0%"},
		{name: "LongLong type character", kind: ast.PropertyGetProcedure, value: "0^"},
		{name: "LongLong hexadecimal zero", kind: ast.PropertyGetProcedure, value: "&H0^"},
		{name: "LongLong octal zero", kind: ast.PropertyGetProcedure, value: "&O0^"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, err := project.New("DefaultMember")
			if err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: tc.kind, Name: "Item", Parameters: tc.parameters,
			}
			module := &ast.Module{
				Name: "Customer", Kind: ast.ClassModule,
				Attributes:   []*ast.Attribute{defaultMemberTestAttribute("Item", tc.value)},
				Declarations: []ast.Declaration{procedure},
			}
			if _, err := model.AddModule(module, "Customer.cls"); err != nil {
				t.Fatal(err)
			}
			scopes, err := BuildProjectScopes(model)
			if err != nil {
				t.Fatal(err)
			}
			got := scopes.DefaultMembers["customer"]
			if got == nil || got.Procedure != procedure || got.MemberName != "Item" {
				t.Fatalf("default member = %#v, want Item procedure %p", got, procedure)
			}
			if len(scopes.DefaultMemberDiagnostics) != 0 {
				t.Fatalf("unexpected default-member diagnostics: %#v", scopes.DefaultMemberDiagnostics)
			}
		})
	}
}

func TestBuildProjectScopesIgnoresNonzeroMemberIDs(t *testing.T) {
	model, _ := project.New("NonDefaultMember")
	module := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "1")},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
		}},
	}
	if _, err := model.AddModule(module, "Customer.cls"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if scopes.DefaultMembers["customer"] != nil || len(scopes.DefaultMemberDiagnostics) != 0 {
		t.Fatalf("nonzero member ID produced default metadata or diagnostics: %#v %#v",
			scopes.DefaultMembers, scopes.DefaultMemberDiagnostics)
	}
}

func TestAnalyzeProjectSemanticsDiagnosesInvalidDefaultMemberMetadata(t *testing.T) {
	cases := []struct {
		name         string
		attributes   []*ast.Attribute
		declarations []ast.Declaration
	}{
		{
			name: "non-integer value",
			attributes: []*ast.Attribute{{
				NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Item.VB_UserMemId",
				Value: &ast.LiteralExpression{Token: token.Token{Kind: token.StringLiteral, Lexeme: "\"0\"", Span: testSpan()}},
			}},
			declarations: []ast.Declaration{&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item"}},
		},
		{
			name: "floating zero value",
			attributes: []*ast.Attribute{{
				NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Item.VB_UserMemId",
				Value: &ast.LiteralExpression{Token: token.Token{Kind: token.FloatingLiteral, Lexeme: "0.0", Span: testSpan()}},
			}},
			declarations: []ast.Declaration{&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item"}},
		},
		{
			name:       "missing target",
			attributes: []*ast.Attribute{defaultMemberTestAttribute("Missing", "0")},
		},
		{
			name:         "private target",
			attributes:   []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
			declarations: []ast.Declaration{&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "Item"}},
		},
		{
			name:       "multiple default members",
			attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0"), defaultMemberTestAttribute("Current", "0")},
			declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item"},
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Current"},
			},
		},
		{
			name:         "duplicate default attribute",
			attributes:   []*ast.Attribute{defaultMemberTestAttribute("Item", "0"), defaultMemberTestAttribute("Item", "0")},
			declarations: []ast.Declaration{&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, err := project.New("InvalidDefaultMember")
			if err != nil {
				t.Fatal(err)
			}
			module := &ast.Module{
				Name: "Customer", Kind: ast.ClassModule,
				Attributes: tc.attributes, Declarations: tc.declarations,
			}
			if _, err := model.AddModule(module, "Customer.cls"); err != nil {
				t.Fatal(err)
			}
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, diagnostic := range analysis.Diagnostics {
				if diagnostic.Code == "SEM050" {
					found++
				}
			}
			if found == 0 {
				t.Fatalf("expected SEM050 default-member metadata diagnostic, got %#v", analysis.Diagnostics)
			}
			if analysis.Scopes.DefaultMembers["customer"] != nil {
				t.Fatal("invalid default-member metadata was published")
			}
		})
	}
}


func TestBuildProjectScopesIgnoresNonzeroMemberDispatchIDs(t *testing.T) {
	cases := []struct {
		name     string
		lexeme   string
		negative bool
	}{
		{name: "negative decimal", lexeme: "4", negative: true},
		{name: "negative LongLong decimal", lexeme: "4^", negative: true},
		{name: "negative LongLong hexadecimal", lexeme: "&H4^", negative: true},
		{name: "negative LongLong octal", lexeme: "&O4^", negative: true},
		{name: "positive hexadecimal", lexeme: "&H4"},
		{name: "positive LongLong hexadecimal", lexeme: "&H4^"},
		{name: "positive octal", lexeme: "&O4"},
		{name: "positive LongLong octal", lexeme: "&O4^"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, err := project.New("DispatchMemberID")
			if err != nil {
				t.Fatal(err)
			}
			attribute := defaultMemberTestAttribute("_NewEnum", tc.lexeme)
			if tc.negative {
				attribute.Value = &ast.UnaryExpression{
					Operator: token.Token{Kind: token.Minus, Lexeme: "-", Span: testSpan()},
					Operand:  attribute.Value,
				}
			}
			module := &ast.Module{
				Name: "Collection", Kind: ast.ClassModule,
				Attributes: []*ast.Attribute{attribute},
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "_NewEnum",
				}},
			}
			if _, err := model.AddModule(module, "Collection.cls"); err != nil {
				t.Fatal(err)
			}
			scopes, err := BuildProjectScopes(model)
			if err != nil {
				t.Fatal(err)
			}
			if scopes.DefaultMembers["collection"] != nil || len(scopes.DefaultMemberDiagnostics) != 0 {
				t.Fatalf("nonzero member ID %q produced default metadata or diagnostics: %#v %#v",
					tc.lexeme, scopes.DefaultMembers, scopes.DefaultMemberDiagnostics)
			}
		})
	}
}

func TestDefaultMemberAcceptsArgumentCount(t *testing.T) {
	long := &ast.TypeReference{Name: "Long"}
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		count      int
		want       bool
	}{
		{name: "zero parameter", count: 0, want: true},
		{name: "required parameter missing", parameters: []*ast.Parameter{{Name: "index", Type: long}}, count: 0},
		{name: "required parameter supplied", parameters: []*ast.Parameter{{Name: "index", Type: long}}, count: 1, want: true},
		{name: "required parameter extra argument", parameters: []*ast.Parameter{{Name: "index", Type: long}}, count: 2},
		{name: "optional parameter omitted", parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, count: 0, want: true},
		{name: "optional parameter supplied", parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, count: 1, want: true},
		{name: "optional typed parameter with default omitted", parameters: []*ast.Parameter{{Name: "value", Type: long, Optional: true, Default: &ast.IdentifierExpression{Name: "defaultValue"}}}, count: 0, want: true},
		{name: "optional typed parameter with default supplied", parameters: []*ast.Parameter{{Name: "value", Type: long, Optional: true, Default: &ast.IdentifierExpression{Name: "defaultValue"}}}, count: 1, want: true},
		{name: "optional non-Variant parameter without default", parameters: []*ast.Parameter{{Name: "value", Type: long, Optional: true}}, count: 0},
		{name: "paramarray must be ByVal", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, ParamArray: true, IsArray: true}}, count: 0},
		{name: "paramarray must be Variant", parameters: []*ast.Parameter{{Name: "values", Type: long, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, count: 0},
		{name: "paramarray must be declared as array", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true}}, count: 0},
		{name: "paramarray cannot have fixed dimensions", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true, Dimensions: []*ast.ArrayBound{{}}}}, count: 0},
		{name: "optional parameters omitted", parameters: []*ast.Parameter{{Name: "first", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}, {Name: "second", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, count: 0, want: true},
		{name: "paramarray accepts zero", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, count: 0, want: true},
		{name: "paramarray accepts many", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, count: 3, want: true},
		{name: "required then paramarray", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, count: 0},
		{name: "required then paramarray supplied", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, count: 1, want: true},
		{name: "paramarray must be final", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}, {Name: "later", Type: long}}, count: 1},
		{name: "paramarray cannot follow optional", parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, count: 0},
		{name: "negative argument count", count: -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			member := &DefaultMember{Procedure: &ast.ProcedureDeclaration{Parameters: tc.parameters}}
			if got := member.AcceptsArgumentCount(tc.count); got != tc.want {
				t.Fatalf("AcceptsArgumentCount(%d) = %t, want %t", tc.count, got, tc.want)
			}
		})
	}
}

func TestProjectScopesResolveDefaultMemberOnlyForConcreteProjectClass(t *testing.T) {
	model, err := project.New("DefaultMemberTypes")
	if err != nil {
		t.Fatal(err)
	}
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}
	if _, err := model.AddModule(customer, "Customer.cls"); err != nil {
		t.Fatal(err)
	}
	record := &ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record"}},
	}
	if _, err := model.AddModule(record, "Records.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(reference *ast.TypeReference) ResolvedType {
		t.Helper()
		resolved, resolveErr := scopes.ResolveTypeReference("Records", reference)
		if resolveErr != nil {
			t.Fatalf("ResolveTypeReference(%q): %v", reference.Name, resolveErr)
		}
		return resolved
	}
	customerType := resolve(&ast.TypeReference{Name: "Customer"})
	if member, ok := scopes.DefaultMemberForType(customerType); !ok || member.MemberName != "Item" {
		t.Fatalf("concrete class default member = %#v, %t; want Item", member, ok)
	}
	if scopes.CanInvokeDefaultMember(customerType, 0) {
		t.Fatal("required-argument default member must not accept implicit zero-argument use")
	}
	if !scopes.CanInvokeDefaultMember(customerType, 1) {
		t.Fatal("required-argument default member must accept one explicit argument")
	}

	if !scopes.CanInvokeDefaultMemberArguments(customerType, []*ast.Argument{{Name: "INDEX", Value: &ast.IdentifierExpression{Name: "i"}}}) {
		t.Fatal("default member must accept a matching named argument")
	}
	if scopes.CanInvokeDefaultMemberArguments(customerType, []*ast.Argument{{Name: "missing", Value: &ast.IdentifierExpression{Name: "i"}}}) {
		t.Fatal("default member must reject an unknown named argument")
	}

	cases := []struct {
		name string
		typeInfo ResolvedType
	}{
		{name: "Object", typeInfo: resolve(&ast.TypeReference{Name: "Object"})},
		{name: "Variant", typeInfo: resolve(&ast.TypeReference{Name: "Variant", IsVariant: true})},
		{name: "UDT", typeInfo: resolve(&ast.TypeReference{Name: "Record"})},
		{name: "external", typeInfo: ResolvedType{Name: "Customer", Kind: ExternalLibraryType, ProjectIdentity: scopes.ProjectIdentity}},
		{name: "foreign project class", typeInfo: ResolvedType{Name: customerType.Name, Kind: ClassInstanceType, Symbol: customerType.Symbol, ProjectIdentity: "another-project", ModuleName: customerType.ModuleName}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if member, ok := scopes.DefaultMemberForType(tc.typeInfo); ok || member != nil {
				t.Fatalf("DefaultMemberForType(%s) = %#v, %t; want unresolved", tc.name, member, ok)
			}
			if scopes.CanInvokeDefaultMember(tc.typeInfo, 1) {
				t.Fatalf("CanInvokeDefaultMember(%s, 1) = true; want false", tc.name)
			}
		})
	}
}

func TestDefaultMemberAcceptsArguments(t *testing.T) {
	value := func(name string) ast.Expression {
		return &ast.IdentifierExpression{Name: name}
	}
	long := &ast.TypeReference{Name: "Long"}
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		arguments  []*ast.Argument
		want       bool
	}{
		{name: "zero args", want: true},
		{name: "required positional", parameters: []*ast.Parameter{{Name: "index", Type: long}}, arguments: []*ast.Argument{{Value: value("i")}}, want: true},
		{name: "required omitted", parameters: []*ast.Parameter{{Name: "index", Type: long}}},
		{name: "optional omitted", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, want: true},
		{name: "optional named case insensitive", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, arguments: []*ast.Argument{{Name: "INDEX", Value: value("i")}}, want: true},
		{name: "required named", parameters: []*ast.Parameter{{Name: "index", Type: long}}, arguments: []*ast.Argument{{Name: "Index", Value: value("i")}}, want: true},
		{name: "unknown named", parameters: []*ast.Parameter{{Name: "index", Type: long}}, arguments: []*ast.Argument{{Name: "other", Value: value("i")}}},
		{name: "duplicate named", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, arguments: []*ast.Argument{{Name: "index", Value: value("i")}, {Name: "INDEX", Value: value("j")}}},
		{name: "positional after named", parameters: []*ast.Parameter{{Name: "first", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}, {Name: "second", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, arguments: []*ast.Argument{{Name: "second", Value: value("j")}, {Value: value("i")}}},
		{name: "too many positional", parameters: []*ast.Parameter{{Name: "index", Type: long}}, arguments: []*ast.Argument{{Value: value("i")}, {Value: value("j")}}},
		{name: "paramarray zero", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, want: true},
		{name: "paramarray multiple", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: value("a")}, {Value: value("b")}}, want: true},
		{name: "required and paramarray", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: value("i")}, {Value: value("a")}, {Value: value("b")}}, want: true},
		{name: "required and empty paramarray", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: value("i")}}, want: true},
		{name: "required and paramarray leading omitted element", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: value("i")}, {Value: &ast.MissingExpression{}}, {Value: value("a")}}, want: true},
		{name: "required and paramarray multiple omitted elements", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: value("i")}, {Value: &ast.MissingExpression{}}, {Value: &ast.MissingExpression{}}, {Value: value("a")}}, want: true},
		{name: "required fixed parameter cannot be omitted before ParamArray", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}},
		{name: "omitted placeholder cannot satisfy required fixed parameter before ParamArray", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}}},
		{name: "paramarray cannot be supplied by name", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Name: "values", Value: value("a")}}},
		{name: "fixed parameter cannot be named when signature has paramarray", parameters: []*ast.Parameter{{Name: "index", Type: long}, {Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Name: "index", Value: value("i")}}},
		{name: "paramarray omitted placeholder skips element", parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}}, want: true},
		{name: "nil argument", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, arguments: []*ast.Argument{nil}},
		{name: "nil argument value", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true}}, arguments: []*ast.Argument{{Name: "index"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			member := &DefaultMember{Procedure: &ast.ProcedureDeclaration{Parameters: tc.parameters}}
			if got := member.AcceptsArguments(tc.arguments); got != tc.want {
				t.Fatalf("AcceptsArguments() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestProjectAnalysisResolveIdentifierTypeForDefaultMemberReceivers(t *testing.T) {
	model, err := project.New("ReceiverTypes")
	if err != nil {
		t.Fatal(err)
	}
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}
	if _, err := model.AddModule(customer, "Customer.cls"); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Load", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{Name: "input", Type: &ast.TypeReference{Name: "Customer"}}},
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "cached", Type: &ast.TypeReference{Name: "Customer"}},
				{Name: "items", Type: &ast.TypeReference{Name: "Customer"}, IsArray: true},
				{Name: "untyped"},
			}}},
		},
	}
	if _, err := model.AddModule(&ast.Module{
		Name: "Orders", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "current", Type: &ast.TypeReference{Name: "Customer"}},
				{Name: "customers", Type: &ast.TypeReference{Name: "Customer"}, IsArray: true},
				{Name: "unknown"},
			}},
			procedure,
		},
	}, "Orders.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	argument := []*ast.Argument{{Value: &ast.IdentifierExpression{Name: "i"}}}
	if !analysis.CanInvokeDefaultMemberForIdentifier("Orders", procedure, "input", argument) {
		t.Fatal("typed class parameter must accept its default member's required argument")
	}
	if !analysis.CanInvokeDefaultMemberForIdentifier("Orders", nil, "current", argument) {
		t.Fatal("typed module variable must accept its default member's required argument")
	}
	if !analysis.CanInvokeDefaultMemberForExpression("Orders", procedure, &ast.NewExpression{TypeName: "Customer"}, argument) {
		t.Fatal("New Customer expression must resolve its concrete default-member receiver")
	}
	if !analysis.CanInvokeDefaultMemberForExpression("Orders", procedure, &ast.ParenthesizedExpression{Inner: &ast.IdentifierExpression{Name: "input"}}, argument) {
		t.Fatal("parenthesized typed identifier must retain its default-member receiver type")
	}
	if analysis.CanInvokeDefaultMemberForExpression("Orders", procedure, &ast.NewExpression{TypeName: "Customer", ProjectIdentity: "foreign-project"}, argument) {
		t.Fatal("foreign-project New expression must not resolve as a local default-member receiver")
	}
	if analysis.CanInvokeDefaultMemberForExpression("Orders", procedure, &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "CreateCustomer"}}, argument) {
		t.Fatal("unbound function call must remain unresolved as a receiver")
	}
	if analysis.CanInvokeDefaultMemberForIdentifier("Orders", nil, "customers", argument) {
		t.Fatal("class array must not be treated as a scalar default-member receiver")
	}
	if analysis.CanInvokeDefaultMemberForIdentifier("Orders", nil, "unknown", argument) {
		t.Fatal("untyped identifier must not be treated as a concrete default-member receiver")
	}
	for _, tc := range []struct {
		name      string
		procedure *ast.ProcedureDeclaration
		want      bool
	}{
		{name: "module scalar", want: true},
		{name: "module array", want: false},
		{name: "module untyped", want: false},
		{name: "procedure parameter", procedure: procedure, want: true},
		{name: "procedure local scalar", procedure: procedure, want: true},
		{name: "procedure local array", procedure: procedure, want: false},
		{name: "procedure local untyped", procedure: procedure, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := map[string]string{
				"module scalar": "current", "module array": "customers", "module untyped": "unknown",
				"procedure parameter": "input", "procedure local scalar": "cached",
				"procedure local array": "items", "procedure local untyped": "untyped",
			}[tc.name]
			resolved, ok := analysis.ResolveIdentifierType("Orders", tc.procedure, name)
			if ok != tc.want {
				t.Fatalf("ResolveIdentifierType(%q) = %#v, %t; want resolved=%t", name, resolved, ok, tc.want)
			}
			if ok && (resolved.Kind != ClassInstanceType || resolved.Name != "Customer" || resolved.ProjectIdentity != analysis.Scopes.ProjectIdentity) {
				t.Fatalf("resolved receiver type = %#v, want this project's Customer class", resolved)
			}
		})
	}
}



func TestProjectAnalysisResolveDefaultMemberInvocation(t *testing.T) {
	model, err := project.New("DefaultMemberInvocation")
	if err != nil { t.Fatal(err) }
	leaf := &ast.Module{
		Name: "Leaf", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
		}},
	}
	if _, err := model.AddModule(leaf, "Leaf.cls"); err != nil { t.Fatal(err) }
	child := &ast.Module{
		Name: "Child", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Leaf",
				ReturnType: &ast.TypeReference{Name: "Leaf"}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "PrivateLeaf",
				ReturnType: &ast.TypeReference{Name: "Leaf"}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "IndexedLeaf",
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
				ReturnType: &ast.TypeReference{Name: "Leaf"}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "ObjectLeaf",
				ReturnType: &ast.TypeReference{IsObject: true}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "VariantLeaf",
				ReturnType: &ast.TypeReference{IsVariant: true}},
		},
	}
	if _, err := model.AddModule(child, "Child.cls"); err != nil { t.Fatal(err) }
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Item", "0")},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: &ast.TypeReference{Name: "Child"},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Child"}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Child"}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "PrivateChild",
				ReturnType: &ast.TypeReference{Name: "Child"},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "IndexedChild",
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
				ReturnType: &ast.TypeReference{Name: "Child"},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Text",
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Text",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "String"}}},
			},
		},
	}
	if _, err := model.AddModule(customer, "Customer.cls"); err != nil { t.Fatal(err) }
	procedure := &ast.ProcedureDeclaration{Name: "Load", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}}}}
	if _, err := model.AddModule(&ast.Module{Name: "Orders", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure,
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "lateObject", Type: &ast.TypeReference{IsObject: true}},
			{Name: "lateVariant", Type: &ast.TypeReference{IsVariant: true}},
		}},
	}}, "Orders.bas"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	arg := &ast.Argument{Value: &ast.IdentifierExpression{Name: "index"}}
	childReceiver := &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}
	resolvedChild, childOK := analysis.ResolveReceiverType("Orders", procedure, childReceiver)
	if !childOK || resolvedChild.Kind != ClassInstanceType || resolvedChild.ModuleName != "Child" ||
		resolvedChild.ProjectIdentity != analysis.Scopes.ProjectIdentity {
		t.Fatalf("Property Get Child receiver type = %#v, ok=%t; want this project's Child class", resolvedChild, childOK)
	}
	leafReceiver := &ast.MemberExpression{Receiver: childReceiver, Name: "Leaf"}
	resolvedLeaf, leafOK := analysis.ResolveReceiverType("Orders", procedure, leafReceiver)
	if !leafOK || resolvedLeaf.Kind != ClassInstanceType || resolvedLeaf.ModuleName != "Leaf" ||
		resolvedLeaf.ProjectIdentity != analysis.Scopes.ProjectIdentity {
		t.Fatalf("chained Property Get Leaf receiver type = %#v, ok=%t; want this project's Leaf class", resolvedLeaf, leafOK)
	}
	leafDefault := analysis.Scopes.DefaultMembers["leaf"]
	if leafDefault == nil || !leafDefault.AcceptsArguments([]*ast.Argument{arg}) {
		t.Fatalf("Leaf default member = %#v; want Item accepting one positional argument", leafDefault)
	}
	cases := []struct {
		name string
		expression ast.Expression
		want bool
	}{
		{name: "call syntax on concrete class", expression: &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "customer"}, Arguments: []*ast.Argument{arg}}, want: true},
		{name: "index syntax on concrete class", expression: &ast.IndexExpression{Target: &ast.IdentifierExpression{Name: "customer"}, Indices: []ast.Expression{&ast.IdentifierExpression{Name: "index"}}}, want: true},
		{name: "parenthesized receiver", expression: &ast.CallExpression{Callee: &ast.ParenthesizedExpression{Inner: &ast.IdentifierExpression{Name: "customer"}}, Arguments: []*ast.Argument{arg}}, want: true},
		{name: "parameterless Property Get receiver chain", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}, Arguments: []*ast.Argument{arg}}, want: true},
		{name: "multi-level Property Get receiver chain", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}, Name: "Leaf"}, Arguments: []*ast.Argument{arg}}, want: true},
		{name: "private intermediate getter blocks multi-level chain", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}, Name: "PrivateLeaf"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "indexed intermediate getter blocks multi-level chain", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}, Name: "IndexedLeaf"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "Object intermediate getter blocks multi-level chain", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}, Name: "ObjectLeaf"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "Variant intermediate getter blocks multi-level chain", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Child"}, Name: "VariantLeaf"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "private Property Get receiver is rejected", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "PrivateChild"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "indexed Property Get receiver is rejected", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "IndexedChild"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "Property Get and Let group with scalar return is not a class receiver", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Text"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "missing required argument", expression: &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "customer"}}, want: false},
		{name: "named member call", expression: &ast.CallExpression{Callee: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "customer"}, Name: "Item"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "unbound function call", expression: &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "CreateCustomer"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "non-call expression", expression: &ast.IdentifierExpression{Name: "customer"}, want: false},
		{name: "Object receiver remains late bound", expression: &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "lateObject"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "Variant receiver remains late bound", expression: &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "lateVariant"}, Arguments: []*ast.Argument{arg}}, want: false},
		{name: "foreign project New receiver", expression: &ast.CallExpression{Callee: &ast.NewExpression{TypeName: "Customer", ProjectIdentity: "foreign-project"}, Arguments: []*ast.Argument{arg}}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := analysis.ResolveDefaultMemberInvocation("Orders", procedure, tc.expression)
			if ok != tc.want { t.Fatalf("ResolveDefaultMemberInvocation() ok = %t, want %t (result %#v)", ok, tc.want, got) }
			if ok {
				if got.Member == nil || got.Member.MemberName != "Item" || len(got.Arguments) != 1 || got.ReceiverType.Kind != ClassInstanceType {
					t.Fatalf("unexpected invocation classification: %#v", got)
				}
			}
		})
	}
}


func TestProjectAnalysisResolveImplicitDefaultMemberValue(t *testing.T) {
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		want       bool
	}{
		{name: "zero parameter default", want: true},
		{name: "required parameter default", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}}, want: false},
		{name: "optional parameter default", parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant"}, Optional: true}}, want: true},
		{name: "ParamArray default", parameters: []*ast.Parameter{{Name: "indices", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, err := project.New("ImplicitDefaultMember")
			if err != nil { t.Fatal(err) }
			customer := &ast.Module{
				Name: "Customer", Kind: ast.ClassModule,
				Attributes: []*ast.Attribute{defaultMemberTestAttribute("Value", "0")},
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
					Parameters: tc.parameters,
				}},
			}
			if _, err := model.AddModule(customer, "Customer.cls"); err != nil { t.Fatal(err) }
			procedure := &ast.ProcedureDeclaration{Name: "Read", Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}}}}
			if _, err := model.AddModule(&ast.Module{Name: "Orders", Kind: ast.StandardModule, Declarations: []ast.Declaration{procedure}}, "Orders.bas"); err != nil { t.Fatal(err) }
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil { t.Fatal(err) }
			got, ok := analysis.ResolveImplicitDefaultMemberValue("Orders", procedure, &ast.IdentifierExpression{Name: "customer"})
			if ok != tc.want {
				t.Fatalf("ResolveImplicitDefaultMemberValue() ok = %t, want %t (result %#v)", ok, tc.want, got)
			}
			if ok && (got.Member == nil || got.Member.MemberName != "Value" || len(got.Arguments) != 0) {
				t.Fatalf("unexpected implicit invocation classification: %#v", got)
			}
		})
	}
}


func TestDefaultMemberAcceptsArgumentsValidatesSignatureShape(t *testing.T) {
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		arguments  []*ast.Argument
		want       bool
	}{
		{
			name: "optional parameter accepts omission",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant"}, Optional: true}},
			want: true,
		},
		{
			name: "explicit omitted Optional positional argument",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant"}, Optional: true}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			want: true,
		},
		{
			name: "explicit omitted required positional argument",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			want: false,
		},
		{
			name: "required value followed by omitted Optional argument",
			parameters: []*ast.Parameter{
				{Name: "requiredValue", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "optionalValue", Type: &ast.TypeReference{Name: "Variant"}, Optional: true},
			},
			arguments: []*ast.Argument{
				{Value: &ast.IdentifierExpression{Name: "value"}},
				{Value: &ast.MissingExpression{}},
			},
			want: true,
		},
		{
			name: "explicit omitted Optional named argument",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant"}, Optional: true}},
			arguments: []*ast.Argument{{Name: "value", Value: &ast.MissingExpression{}}},
			want: true,
		},
		{
			name: "named argument matching is case insensitive",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{{Name: "VALUE", Value: &ast.IdentifierExpression{Name: "input"}}},
			want: true,
		},
		{
			name: "positional argument cannot follow named argument",
			parameters: []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}},
			},
			arguments: []*ast.Argument{
				{Name: "second", Value: &ast.IdentifierExpression{Name: "two"}},
				{Value: &ast.IdentifierExpression{Name: "one"}},
			},
			want: false,
		},
		{
			name: "positional and named arguments cannot assign the same parameter",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{
				{Value: &ast.IdentifierExpression{Name: "first"}},
				{Name: "value", Value: &ast.IdentifierExpression{Name: "second"}},
			},
			want: false,
		},
		{
			name: "duplicate named argument is rejected",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{
				{Name: "value", Value: &ast.IdentifierExpression{Name: "first"}},
				{Name: "VALUE", Value: &ast.IdentifierExpression{Name: "second"}},
			},
			want: false,
		},
		{
			name: "omitted positional Optional followed by named Optional",
			parameters: []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Variant"}, Optional: true},
				{Name: "second", Type: &ast.TypeReference{Name: "Variant"}, Optional: true},
			},
			arguments: []*ast.Argument{
				{Value: &ast.MissingExpression{}},
				{Name: "second", Value: &ast.IdentifierExpression{Name: "value"}},
			},
			want: true,
		},
		{
			name: "named Optional arguments may be supplied out of declaration order",
			parameters: []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Variant"}, Optional: true},
				{Name: "second", Type: &ast.TypeReference{Name: "Variant"}, Optional: true},
			},
			arguments: []*ast.Argument{
				{Name: "SECOND", Value: &ast.IdentifierExpression{Name: "two"}},
				{Name: "FIRST", Value: &ast.IdentifierExpression{Name: "one"}},
			},
			want: true,
		},
		{
			name: "unknown named argument is rejected",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant"}, Optional: true}},
			arguments: []*ast.Argument{{Name: "missing", Value: &ast.IdentifierExpression{Name: "input"}}},
			want: false,
		},
		{
			name: "explicit omitted required named argument",
			parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}},
			arguments: []*ast.Argument{{Name: "value", Value: &ast.MissingExpression{}}},
			want: false,
		},
		{
			name: "omitted ParamArray placeholder skips an element",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
			arguments: []*ast.Argument{{Value: &ast.MissingExpression{}}},
			want: true,
		},
		{
			name: "omitted ParamArray placeholder between supplied elements",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
			arguments: []*ast.Argument{
				{Value: &ast.IdentifierExpression{Name: "first"}},
				{Value: &ast.MissingExpression{}},
				{Value: &ast.IdentifierExpression{Name: "last"}},
			},
			want: true,
		},
		{
			name: "omitted ParamArray placeholder after fixed positional argument",
			parameters: []*ast.Parameter{
				{Name: "head", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
			arguments: []*ast.Argument{
				{Value: &ast.IdentifierExpression{Name: "head"}},
				{Value: &ast.MissingExpression{}},
				{Value: &ast.IdentifierExpression{Name: "last"}},
			},
			want: true,
		},
		{
			name: "ParamArray accepts empty argument list",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
			want: true,
		},
		{
			name: "ParamArray consumes multiple values after omitted placeholders",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
			arguments: []*ast.Argument{
				{Value: &ast.MissingExpression{}},
				{Value: &ast.IdentifierExpression{Name: "first"}},
				{Value: &ast.MissingExpression{}},
				{Value: &ast.IdentifierExpression{Name: "last"}},
			},
			want: true,
		},
		{
			name: "ParamArray cannot be supplied by name",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
			arguments: []*ast.Argument{{Name: "values", Value: &ast.IdentifierExpression{Name: "items"}}},
			want: false,
		},
		{
			name: "required parameter after Optional is invalid",
			parameters: []*ast.Parameter{
				{Name: "optionalValue", Type: &ast.TypeReference{Name: "Variant"}, Optional: true},
				{Name: "requiredValue", Type: &ast.TypeReference{Name: "Long"}},
			},
			want: false,
		},
		{
			name: "Optional ParamArray is invalid",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, Optional: true, ParamArray: true, IsArray: true}},
			want: false,
		},
		{
			name: "ParamArray must be final",
			parameters: []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				{Name: "tail", Type: &ast.TypeReference{Name: "Long"}},
			},
			want: false,
		},
		{
			name: "Optional parameter cannot be combined with ParamArray",
			parameters: []*ast.Parameter{
				{Name: "offset", Type: &ast.TypeReference{Name: "Long"}, Optional: true, Default: &ast.LiteralExpression{}},
				{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
			want: false,
		},
		{
			name: "ParamArray requires Variant array",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
			want: false,
		},
		{
			name: "ParamArray cannot have explicit bounds",
			parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal, ParamArray: true, IsArray: true, Dimensions: []*ast.ArrayBound{{}}}},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			member := &DefaultMember{Procedure: &ast.ProcedureDeclaration{Parameters: tc.parameters}}
			if got := member.AcceptsArguments(tc.arguments); got != tc.want {
				t.Fatalf("AcceptsArguments() = %t, want %t", got, tc.want)
			}
		})
	}
}


// TestProjectAnalysisResolveImplicitDefaultMemberFunctionValue covers the
// MS-VBAL default-member rule for Public Function procedures as well as
// Property Get procedures. A Function with required arguments remains a
// valid default member, but cannot be invoked implicitly as a simple value.
func TestProjectAnalysisResolveImplicitDefaultMemberFunctionValue(t *testing.T) {
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		want       bool
	}{
		{name: "zero-argument Function", want: true},
		{
			name: "Function with Optional argument",
			parameters: []*ast.Parameter{{
				Name: "fallback", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true,
			}},
			want: true,
		},
		{
			name: "Function with required argument",
			parameters: []*ast.Parameter{{
				Name: "index", Type: &ast.TypeReference{Name: "Long"},
			}},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, err := project.New("ImplicitDefaultFunction")
			if err != nil {
				t.Fatal(err)
			}
			function := &ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Value",
				Parameters: tc.parameters, ReturnType: &ast.TypeReference{Name: "Long"},
			}
			customer := &ast.Module{
				Name: "Customer", Kind: ast.ClassModule,
				Attributes: []*ast.Attribute{defaultMemberTestAttribute("Value", "0")},
				Declarations: []ast.Declaration{function},
			}
			if _, err := model.AddModule(customer, "Customer.cls"); err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Name: "Read", Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}}},
			}
			if _, err := model.AddModule(&ast.Module{
				Name: "Orders", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{procedure},
			}, "Orders.bas"); err != nil {
				t.Fatal(err)
			}
			analysis, err := AnalyzeProjectSemantics(model)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := analysis.ResolveImplicitDefaultMemberValue(
				"Orders", procedure, &ast.IdentifierExpression{Name: "customer"},
			)
			if ok != tc.want {
				t.Fatalf("ResolveImplicitDefaultMemberValue() ok = %t, want %t (result %#v)", ok, tc.want, got)
			}
			if ok && (got.Member == nil || got.Member.Procedure != function || got.Member.Procedure.Kind != ast.FunctionProcedure) {
				t.Fatalf("implicit default Function classification = %#v, want %p", got, function)
			}
		})
	}
}


// TestProjectAnalysisResolveDefaultMemberFunctionInvocation verifies that a
// Public Function marked with VB_UserMemId = 0 participates in explicit
// default-member call and index syntax, including argument-count validation.
func TestProjectAnalysisResolveDefaultMemberFunctionInvocation(t *testing.T) {
	model, err := project.New("DefaultFunctionInvocation")
	if err != nil {
		t.Fatal(err)
	}
	function := &ast.ProcedureDeclaration{
		Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Lookup",
		Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}}},
		ReturnType: &ast.TypeReference{Name: "String"},
	}
	customer := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{defaultMemberTestAttribute("Lookup", "0")},
		Declarations: []ast.Declaration{function},
	}
	if _, err := model.AddModule(customer, "Customer.cls"); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Read", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}}},
	}
	if _, err := model.AddModule(&ast.Module{
		Name: "Orders", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "Orders.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		expression ast.Expression
		want       bool
	}{
		{
			name: "explicit call syntax",
			expression: &ast.CallExpression{
				Callee: &ast.IdentifierExpression{Name: "customer"},
				Arguments: []*ast.Argument{{Value: &ast.IdentifierExpression{Name: "index"}}},
			},
			want: true,
		},
		{
			name: "explicit index syntax",
			expression: &ast.IndexExpression{
				Target: &ast.IdentifierExpression{Name: "customer"},
				Indices: []ast.Expression{&ast.IdentifierExpression{Name: "index"}},
			},
			want: true,
		},
		{
			name: "missing required argument",
			expression: &ast.CallExpression{Callee: &ast.IdentifierExpression{Name: "customer"}},
			want: false,
		},
		{
			name: "named required argument",
			expression: &ast.CallExpression{
				Callee: &ast.IdentifierExpression{Name: "customer"},
				Arguments: []*ast.Argument{{Name: "index", Value: &ast.IdentifierExpression{Name: "index"}}},
			},
			want: true,
		},
		{
			name: "unknown named argument",
			expression: &ast.CallExpression{
				Callee: &ast.IdentifierExpression{Name: "customer"},
				Arguments: []*ast.Argument{{Name: "missing", Value: &ast.IdentifierExpression{Name: "index"}}},
			},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := analysis.ResolveDefaultMemberInvocation("Orders", procedure, tc.expression)
			if ok != tc.want {
				t.Fatalf("ResolveDefaultMemberInvocation() ok = %t, want %t (result %#v)", ok, tc.want, got)
			}
			if ok && (got.Member == nil || got.Member.Procedure != function || got.Member.Procedure.Kind != ast.FunctionProcedure) {
				t.Fatalf("default Function invocation = %#v, want procedure %p", got, function)
			}
		})
	}
}


func TestDiagnoseImplementsDirectiveRejectsInvalidContainerAndTargets(t *testing.T) {
	cases := []struct {
		name string
		kind ast.ModuleKind
		implements []string
		wantCode string
	}{
		{name: "standard module", kind: ast.StandardModule, implements: []string{"IReadable"}, wantCode: "SEM041"},
		{name: "unknown interface class", kind: ast.ClassModule, implements: []string{"MissingInterface"}, wantCode: "SEM043"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, _ := project.New("Demo")
			_, err := model.AddModule(&ast.Module{Name: "Worker", Kind: tc.kind, Implements: tc.implements}, "Worker.cls")
			if err != nil { t.Fatal(err) }
			got := DiagnoseImplementsDirectives(model)
			if !hasDiagnosticCode(got, tc.wantCode) {
				t.Fatalf("diagnostics = %+v, want %s", got, tc.wantCode)
			}
		})
	}
}

func TestDiagnoseImplementsDirectiveRejectsSelfDuplicateAndOverlappingPrefixes(t *testing.T) {
	model, _ := project.New("Demo")
	for _, name := range []string{"Worker", "IReadable", "IReadable_Extra"} {
		if _, err := model.AddModule(&ast.Module{Name: name, Kind: ast.ClassModule}, name+".cls"); err != nil { t.Fatal(err) }
	}
	worker, _ := model.FindModule("Worker")
	worker.Syntax.Implements = []string{"Worker", "IReadable", "ireadable", "IReadable_Extra"}
	got := DiagnoseImplementsDirectives(model)
	for _, code := range []string{"SEM042", "SEM044", "SEM046"} {
		if !hasDiagnosticCode(got, code) {
			t.Errorf("diagnostics = %+v, want %s", got, code)
		}
	}
}

func TestDiagnoseImplementsDirectiveRequiresPublicInterfaceMembers(t *testing.T) {
	model, _ := project.New("Demo")
	interfaceModule := &ast.Module{
		Name: "IShape", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Area", Kind: ast.FunctionProcedure, Access: ast.DefaultAccess},
			&ast.ProcedureDeclaration{Name: "Bad_Method", Kind: ast.SubProcedure, Access: ast.PublicAccess},
		},
	}
	if _, err := model.AddModule(interfaceModule, "IShape.cls"); err != nil { t.Fatal(err) }
	implementation := &ast.Module{
		Name: "Rectangle", Kind: ast.ClassModule, Implements: []string{"IShape"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "IShape_Area", Kind: ast.FunctionProcedure, Access: ast.PrivateAccess},
		},
	}
	if _, err := model.AddModule(implementation, "Rectangle.cls"); err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(model)
	if !hasDiagnosticCode(got, "SEM045") || !hasDiagnosticCode(got, "SEM047") {
		t.Fatalf("diagnostics = %+v, want interface underscore and missing member errors", got)
	}
}

func TestDiagnoseImplementsDirectiveRequiresVariableAccessorSet(t *testing.T) {
	model, _ := project.New("Demo")
	interfaceModule := &ast.Module{
		Name: "IValues", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "AnyValue", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
				{Name: "ObjectValue", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
				{Name: "NumberValue", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}
	if _, err := model.AddModule(interfaceModule, "IValues.cls"); err != nil { t.Fatal(err) }
	implementation := &ast.Module{Name: "Store", Kind: ast.ClassModule, Implements: []string{"IValues"}}
	if _, err := model.AddModule(implementation, "Store.cls"); err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(model)
	if countDiagnosticCode(got, "SEM047") != 7 {
		t.Fatalf("SEM047 count = %d, diagnostics=%+v; want Variant(3)+Object(2)+Long(2)", countDiagnosticCode(got, "SEM047"), got)
	}
}

func TestAnalyzeProjectSemanticsIncludesImplementsDiagnostics(t *testing.T) {
	model, _ := project.New("Demo")
	if _, err := model.AddModule(&ast.Module{Name: "Worker", Kind: ast.ClassModule, Implements: []string{"MissingInterface"}}, "Worker.cls"); err != nil { t.Fatal(err) }
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	if !hasDiagnosticCode(analysis.Diagnostics, "SEM043") {
		t.Fatalf("project diagnostics = %+v, want unresolved Implements target", analysis.Diagnostics)
	}
}

func hasDiagnosticCode(diagnostics []source.Diagnostic, code string) bool {
	return countDiagnosticCode(diagnostics, code) > 0
}

func countDiagnosticCode(diagnostics []source.Diagnostic, code string) int {
	count := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code { count++ }
	}
	return count
}



func TestDiagnoseImplementsVariableAccessorsDistinguishClassAndValueTypes(t *testing.T) {
	model, _ := project.New("Demo")
	if _, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls"); err != nil { t.Fatal(err) }
	if _, err := model.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.UserTypeDeclaration{Name: "RecordInfo"}},
	}, "Types.bas"); err != nil { t.Fatal(err) }
	if _, err := model.AddModule(&ast.Module{
		Name: "IRecords", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Customer", Type: &ast.TypeReference{Name: "Customer"}},
				{Name: "Info", Type: &ast.TypeReference{Name: "RecordInfo"}},
			}},
		},
	}, "IRecords.cls"); err != nil { t.Fatal(err) }
	if _, err := model.AddModule(&ast.Module{Name: "Repository", Kind: ast.ClassModule, Implements: []string{"IRecords"}}, "Repository.cls"); err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(model)
	if countDiagnosticCode(got, "SEM047") != 4 {
		t.Fatalf("SEM047 count = %d, diagnostics=%+v; want class Get/Set and UDT Get/Let", countDiagnosticCode(got, "SEM047"), got)
	}
}



func TestDiagnoseQualifiedImplementsNamesUseUnqualifiedPrefixUniqueness(t *testing.T) {
	model, _ := project.New("Demo")
	worker, err := model.AddModule(&ast.Module{
		Name: "Worker", Kind: ast.ClassModule,
		Implements: []string{"FirstAlias.IReadable", "SecondAlias.IReadable"},
	}, "Worker.cls")
	if err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(model)
	if !hasDiagnosticCode(got, "SEM042") {
		t.Fatalf("diagnostics = %+v, want duplicate unqualified interface class name", got)
	}
	_ = worker
}



func TestDiagnoseImplementsDirectiveComparesProcedureSignatures(t *testing.T) {
	makeLiteral := func(value string) ast.Expression {
		return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
	}
	makeModel := func(implementationParameters []*ast.Parameter, implementationReturn *ast.TypeReference) *project.Project {
		model, err := project.New("Demo")
		if err != nil { t.Fatal(err) }
		iface := &ast.Module{Name: "ICalculator", Kind: ast.ClassModule, Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Calculate", Kind: ast.FunctionProcedure,
				Parameters: []*ast.Parameter{
					{Name: "input", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "mode", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: makeLiteral("1")},
				},
				ReturnType: &ast.TypeReference{Name: "Long"}},
		}}
		if _, err := model.AddModule(iface, "ICalculator.cls"); err != nil { t.Fatal(err) }
		implementation := &ast.Module{Name: "FastCalculator", Kind: ast.ClassModule, Implements: []string{"ICalculator"}, Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "ICalculator_Calculate", Kind: ast.FunctionProcedure,
				Parameters: implementationParameters, ReturnType: implementationReturn},
		}}
		if _, err := model.AddModule(implementation, "FastCalculator.cls"); err != nil { t.Fatal(err) }
		return model
	}
	matching := []*ast.Parameter{
		{Name: "differentName1", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		{Name: "differentName2", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: makeLiteral("01")},
	}
	valid := makeModel(matching, &ast.TypeReference{Name: "Long"})
	if got := DiagnoseImplementsDirectives(valid); hasDiagnosticCode(got, "SEM048") {
		t.Fatalf("parameter names and numerically equivalent defaults should match: %+v", got)
	}

	cases := []struct {
		name string
		parameters []*ast.Parameter
		returnType *ast.TypeReference
	}{
		{name: "parameter count", parameters: matching[:1], returnType: &ast.TypeReference{Name: "Long"}},
		{name: "passing mode", parameters: []*ast.Parameter{
			{Name: "x", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			matching[1],
		}, returnType: &ast.TypeReference{Name: "Long"}},
		{name: "optional default", parameters: []*ast.Parameter{
			matching[0],
			{Name: "mode", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: makeLiteral("2")},
		}, returnType: &ast.TypeReference{Name: "Long"}},
		{name: "return type", parameters: matching, returnType: &ast.TypeReference{Name: "String"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DiagnoseImplementsDirectives(makeModel(tc.parameters, tc.returnType))
			if !hasDiagnosticCode(got, "SEM048") {
				t.Fatalf("diagnostics = %+v, want SEM048 signature mismatch", got)
			}
		})
	}
}



func TestDiagnoseImplementsDirectiveComparesPropertyAccessorSignatures(t *testing.T) {
	model, err := project.New("Demo")
	if err != nil { t.Fatal(err) }
	iface := &ast.Module{Name: "IValues", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
			{Name: "Amount", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if _, err := model.AddModule(iface, "IValues.cls"); err != nil { t.Fatal(err) }
	implementation := &ast.Module{Name: "Store", Kind: ast.ClassModule, Implements: []string{"IValues"}, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Name: "IValues_Amount", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "String"}},
		&ast.ProcedureDeclaration{Name: "IValues_Amount", Kind: ast.PropertyLetProcedure, Parameters: []*ast.Parameter{
			{Name: "value", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByRef},
		}},
	}}
	if _, err := model.AddModule(implementation, "Store.cls"); err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(model)
	if countDiagnosticCode(got, "SEM048") != 2 {
		t.Fatalf("SEM048 count = %d, diagnostics=%+v; want Get and Let value type mismatches", countDiagnosticCode(got, "SEM048"), got)
	}
}



func TestDiagnoseImplementsDirectiveResolvesQualifiedReferencedClass(t *testing.T) {
	library, err := project.New("Contracts")
	if err != nil { t.Fatal(err) }
	interfaceModule := &ast.Module{
		Name: "IWorker", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.LiteralExpression{Token: token.Token{Kind: token.Keyword, Lexeme: "True"}}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Run", Kind: ast.SubProcedure, Access: ast.PublicAccess},
		},
	}
	if _, err := library.AddModule(interfaceModule, "IWorker.cls"); err != nil { t.Fatal(err) }
	consumer, err := project.New("Application")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("Contracts", library); err != nil { t.Fatal(err) }
	implementation := &ast.Module{
		Name: "Worker", Kind: ast.ClassModule, Implements: []string{"Contracts.IWorker"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "IWorker_Run", Kind: ast.SubProcedure, Access: ast.PrivateAccess},
		},
	}
	if _, err := consumer.AddModule(implementation, "Worker.cls"); err != nil { t.Fatal(err) }


	got := DiagnoseImplementsDirectives(consumer)
	if hasDiagnosticCode(got, "SEM049") || hasDiagnosticCode(got, "SEM050") || hasDiagnosticCode(got, "SEM047") {
		t.Fatalf("qualified referenced interface should resolve and be implemented: %+v", got)
	}
}

func TestDiagnoseImplementsDirectiveReportsUnresolvedQualifiedReference(t *testing.T) {
	consumer, err := project.New("Application")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddReference(project.Reference{Name: "Contracts"}); err != nil { t.Fatal(err) }
	if _, err := consumer.AddModule(&ast.Module{Name: "Worker", Kind: ast.ClassModule, Implements: []string{"Contracts.IWorker"}}, "Worker.cls"); err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(consumer)
	if !hasDiagnosticCode(got, "SEM049") {
		t.Fatalf("diagnostics = %+v, want SEM049 for unloaded qualified interface", got)
	}
}



func TestDiagnoseImplementsDirectiveUsesReferencedProjectTypeIdentity(t *testing.T) {
	library, err := project.New("Contracts")
	if err != nil { t.Fatal(err) }
	exposed := func() []*ast.Attribute {
		return []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.LiteralExpression{Token: token.Token{Kind: token.Keyword, Lexeme: "True"}}}}
	}
	if _, err := library.AddModule(&ast.Module{Name: "Payload", Kind: ast.ClassModule, Attributes: exposed()}, "Payload.cls"); err != nil { t.Fatal(err) }
	interfaceModule := &ast.Module{
		Name: "IWorker", Kind: ast.ClassModule, Attributes: exposed(),
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Run", Kind: ast.SubProcedure, Access: ast.PublicAccess,
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Payload"}, Passing: ast.ByVal}}},
		},
	}
	if _, err := library.AddModule(interfaceModule, "IWorker.cls"); err != nil { t.Fatal(err) }
	consumer, err := project.New("Application")
	if err != nil { t.Fatal(err) }
	if err := consumer.AddProjectReference("Contracts", library); err != nil { t.Fatal(err) }
	if _, err := consumer.AddModule(&ast.Module{Name: "Payload", Kind: ast.ClassModule}, "Payload.cls"); err != nil { t.Fatal(err) }
	implementation := &ast.Module{
		Name: "Worker", Kind: ast.ClassModule, Implements: []string{"Contracts.IWorker"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "IWorker_Run", Kind: ast.SubProcedure, Access: ast.PrivateAccess,
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Payload"}, Passing: ast.ByVal}}},
		},
	}
	if _, err := consumer.AddModule(implementation, "Worker.cls"); err != nil { t.Fatal(err) }

	implementationContext, err := buildImplementsProjectContext(consumer)
	if err != nil { t.Fatalf("build implementation semantic context: %v", err) }
	interfaceContext, err := buildImplementsProjectContext(library)
	if err != nil { t.Fatalf("build interface semantic context: %v", err) }
	implementationParameter := implementation.Declarations[0].(*ast.ProcedureDeclaration).Parameters[0]
	interfaceParameter := interfaceModule.Declarations[0].(*ast.ProcedureDeclaration).Parameters[0]
	implementationType, err := resolveImplementsType(implementationContext, implementation.Name, implementationParameter.Type)
	if err != nil { t.Fatalf("resolve implementation parameter type: %v", err) }
	interfaceType, err := resolveImplementsType(interfaceContext, interfaceModule.Name, interfaceParameter.Type)
	if err != nil { t.Fatalf("resolve interface parameter type: %v", err) }
	if implementationType.ProjectIdentity != consumer.Identity() || interfaceType.ProjectIdentity != library.Identity() {
		t.Fatalf("parameter type owners = implementation %q, interface %q; want %q and %q",
			implementationType.ProjectIdentity, interfaceType.ProjectIdentity, consumer.Identity(), library.Identity())
	}
	if implementationType.IdentityKey() == interfaceType.IdentityKey() {
		t.Fatalf("same-spelled parameter types unexpectedly share identity: implementation=%#v interface=%#v", implementationType, interfaceType)
	}
	if len(implementation.Implements) != 1 || implementation.Implements[0] != "Contracts.IWorker" {
		t.Fatalf("implementation Implements directives = %v; want [Contracts.IWorker]", implementation.Implements)
	}
	target, targetProject, targetOK := resolveQualifiedImplementsTarget(implementationContext.references, implementation.Implements[0])
	if !targetOK || target == nil || targetProject != library {
		t.Fatalf("qualified Implements target = module %#v, project %#v, ok=%t; want Contracts.IWorker", target, targetProject, targetOK)
	}
	var required *ast.ProcedureDeclaration
	for _, declaration := range target.Syntax.Declarations {
		if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "Run" {
			required = candidate
			break
		}
	}
	if required == nil {
		t.Fatalf("resolved interface %q does not expose its Run declaration: %#v", target.Name, target.Syntax.Declarations)
	}
	implementationModule, found := consumer.FindModule(implementation.Name)
	if !found || implementationModule == nil {
		t.Fatalf("implementation module %q is missing from consumer project", implementation.Name)
	}
	directDiagnostics := requireImplementedMethod(implementationModule, target, required, implementationContext, interfaceContext)
	if !hasDiagnosticCode(directDiagnostics, "SEM048") {
		t.Fatalf("direct interface member conformance diagnostics = %+v; implementation type=%#v interface type=%#v",
			directDiagnostics, implementationType, interfaceType)
	}

	got := DiagnoseImplementsDirectives(consumer)
	if !hasDiagnosticCode(got, "SEM048") {
		t.Fatalf("same-spelled but differently-owned class parameter types must not conform: %+v", got)
	}
}



func TestDiagnoseImplementsDirectiveRejectsNonScalarPropertyValueParameter(t *testing.T) {
	model, err := project.New("AccessorContract")
	if err != nil { t.Fatal(err) }
	iface := &ast.Module{Name: "IValue", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}}},
	}}
	if _, err := model.AddModule(iface, "IValue.cls"); err != nil { t.Fatal(err) }
	implementation := &ast.Module{Name: "Counter", Kind: ast.ClassModule, Implements: []string{"IValue"}, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Name: "IValue_Count", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "Long"}},
		&ast.ProcedureDeclaration{Name: "IValue_Count", Kind: ast.PropertyLetProcedure, Parameters: []*ast.Parameter{
			{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Optional: true},
		}},
	}}
	if _, err := model.AddModule(implementation, "Counter.cls"); err != nil { t.Fatal(err) }
	got := DiagnoseImplementsDirectives(model)
	if !hasDiagnosticCode(got, "SEM048") {
		t.Fatalf("optional property value parameter must not satisfy scalar interface variable: %+v", got)
	}
}

