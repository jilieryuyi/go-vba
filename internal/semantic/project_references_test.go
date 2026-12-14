package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
)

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
	if err := consumer.AddProjectReference("Primary", library); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("SameLibrary", library); err != nil {
		t.Fatal(err)
	}
	if err := library.AddProjectReference("BackToConsumer", consumer); err != nil {
		t.Fatal(err)
	}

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
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Child"},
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
