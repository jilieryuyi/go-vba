package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestImportReferencedUserTypeGraphImportsNestedPublicTypes(t *testing.T) {
	library, err := project.New("GraphLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{GRAPH-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Child",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Parent",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Child"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("GraphConsumer")
	if err := consumer.AddProjectReference("GraphLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "GraphLib", "Types", "Parent"); err != nil {
		t.Fatalf("ImportReferencedUserTypeGraphFromResolver() error = %v", err)
	}
	if context.lookupUserType("Child") == nil || context.lookupUserType("Parent") == nil {
		t.Fatal("expected root and nested UDT declarations to be imported")
	}
	module := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "item", Type: &ast.TypeReference{Name: "Parent"}},
			}},
		},
	}
	if err := context.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := context.modules["main"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.UserDefinedKind {
		t.Fatalf("Parent value kind = %s, want UDT", value.Kind())
	}
	child, err := value.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	if child.Kind() != runtime.UserDefinedKind {
		t.Fatalf("Nested field kind = %s, want UDT", child.Kind())
	}
	identity, err := child.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	want := library.Identity() + ".types.child"
	if identity != want {
		t.Fatalf("nested Child identity = %q, want %q", identity, want)
	}
}

func TestImportReferencedUserTypeGraphRejectsUnexportedNestedType(t *testing.T) {
	library, err := project.New("PrivateDependencyLibrary")
	if err != nil {
		t.Fatal(err)
	}
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Hidden"},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Visible",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Hidden"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("PrivateDependencyConsumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	err = context.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Visible")
	if err == nil {
		t.Fatal("expected nested Private UDT dependency to be rejected")
	}
	if context.lookupUserType("Visible") != nil || context.lookupUserType("Hidden") != nil {
		t.Fatal("failed dependency graph import must not partially register types")
	}
}

func TestImportReferencedUserTypeGraphIsAtomicWhenLaterDependencyFails(t *testing.T) {
	library, err := project.New("AtomicGraphLibrary")
	if err != nil {
		t.Fatal(err)
	}
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Child"},
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Hidden"},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Parent",
				Fields: []*ast.VariableDeclarator{
					{Name: "First", Type: &ast.TypeReference{Name: "Child"}},
					{Name: "Second", Type: &ast.TypeReference{Name: "Hidden"}},
				},
			},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Visible"},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("AtomicGraphConsumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Parent"); err == nil {
		t.Fatal("expected inaccessible nested dependency to fail")
	}
	if context.lookupUserType("Child") != nil || context.lookupUserType("Parent") != nil {
		t.Fatal("failed graph import must not publish dependencies visited before the failure")
	}
	if context.lookupUserType("Visible") != nil {
		t.Fatal("failed graph import must not publish unrelated declarations")
	}
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Visible"); err != nil {
		t.Fatalf("context must remain usable after failed staged import: %v", err)
	}
}

func TestImportReferencedUserTypeGraphTraversesDeclaringProjectsReferences(t *testing.T) {
	leafProject, err := project.New("LeafProject")
	if err != nil {
		t.Fatal(err)
	}
	leafProject.GUID = "{LEAF-PROJECT}"
	_, err = leafProject.AddModule(&ast.Module{
		Name: "LeafTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Leaf",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "LeafTypes.bas")
	if err != nil {
		t.Fatal(err)
	}

	middleProject, err := project.New("MiddleProject")
	if err != nil {
		t.Fatal(err)
	}
	middleProject.GUID = "{MIDDLE-PROJECT}"
	_, err = middleProject.AddModule(&ast.Module{
		Name: "MiddleTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Middle",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Leaf"}}},
			},
		},
	}, "MiddleTypes.bas")
	if err != nil {
		t.Fatal(err)
	}
	if err := middleProject.AddProjectReference("LeafLib", leafProject); err != nil {
		t.Fatal(err)
	}

	rootProject, err := project.New("RootProject")
	if err != nil {
		t.Fatal(err)
	}
	rootProject.GUID = "{ROOT-PROJECT}"
	_, err = rootProject.AddModule(&ast.Module{
		Name: "RootTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Root",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Middle"}}},
			},
		},
	}, "RootTypes.bas")
	if err != nil {
		t.Fatal(err)
	}
	if err := rootProject.AddProjectReference("MiddleLib", middleProject); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("RootLib", rootProject); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "RootLib", "RootTypes", "Root"); err != nil {
		t.Fatalf("multi-project UDT graph import: %v", err)
	}

	want := map[string]string{
		"root":   rootProject.Identity() + ".roottypes.root",
		"middle": middleProject.Identity() + ".middletypes.middle",
		"leaf":   leafProject.Identity() + ".leaftypes.leaf",
	}
	for name, identity := range want {
		if got := context.userTypeIdentities[name]; got != identity {
			t.Errorf("%s identity = %q, want %q", name, got, identity)
		}
	}
}

func TestImportReferencedUserTypeGraphIsAtomicAcrossNestedProjectReferenceFailure(t *testing.T) {
	privateProject, err := project.New("PrivateLeafProject")
	if err != nil {
		t.Fatal(err)
	}
	_, err = privateProject.AddModule(&ast.Module{
		Name: "PrivateTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "HiddenLeaf"},
		},
	}, "PrivateTypes.bas")
	if err != nil {
		t.Fatal(err)
	}

	middleProject, err := project.New("MiddleWithPrivateDependency")
	if err != nil {
		t.Fatal(err)
	}
	_, err = middleProject.AddModule(&ast.Module{
		Name: "MiddleTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Middle",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "HiddenLeaf"}}},
			},
		},
	}, "MiddleTypes.bas")
	if err != nil {
		t.Fatal(err)
	}
	if err := middleProject.AddProjectReference("PrivateLeaf", privateProject); err != nil {
		t.Fatal(err)
	}

	rootProject, err := project.New("RootWithMiddleDependency")
	if err != nil {
		t.Fatal(err)
	}
	_, err = rootProject.AddModule(&ast.Module{
		Name: "RootTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Root",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Middle"}}},
			},
		},
	}, "RootTypes.bas")
	if err != nil {
		t.Fatal(err)
	}
	if err := rootProject.AddProjectReference("MiddleLib", middleProject); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("AtomicNestedConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("RootLib", rootProject); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "RootLib", "RootTypes", "Root"); err == nil {
		t.Fatal("expected inaccessible nested project dependency to fail")
	}
	if len(context.userTypes) != 0 || len(context.userTypeIdentities) != 0 {
		t.Fatalf("failed multi-project import leaked staged types: types=%v identities=%v", context.userTypes, context.userTypeIdentities)
	}
}

func TestImportReferencedUserTypeGraphDoesNotBindPrivateLocalTypeToReferenceExport(t *testing.T) {
	referenced, err := project.New("ReferencedTypeLibrary")
	if err != nil {
		t.Fatal(err)
	}
	_, err = referenced.AddModule(&ast.Module{
		Name: "ExternalTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Shadowed"},
		},
	}, "ExternalTypes.bas")
	if err != nil {
		t.Fatal(err)
	}

	declaring, err := project.New("DeclaringProject")
	if err != nil {
		t.Fatal(err)
	}
	_, err = declaring.AddModule(&ast.Module{
		Name: "PublicTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Shadowed"},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "PublicRoot",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Shadowed"}}},
			},
		},
	}, "PublicTypes.bas")
	if err != nil {
		t.Fatal(err)
	}
	if err := declaring.AddProjectReference("External", referenced); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("ShadowingConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Declaring", declaring); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "Declaring", "PublicTypes", "PublicRoot"); err == nil {
		t.Fatal("expected private local UDT shadowing an imported name to be rejected")
	}
	if len(context.userTypes) != 0 || len(context.userTypeIdentities) != 0 {
		t.Fatalf("failed shadowed UDT import leaked staged declarations: %v", context.userTypeIdentities)
	}
}


func TestImportReferencedUserTypeGraphPreservesNestedUDTArrayElementIdentity(t *testing.T) {
	library, err := project.New("NestedArrayLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{NESTED-ARRAY-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Child",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Parent",
				Fields: []*ast.VariableDeclarator{{
					Name: "Children", Type: &ast.TypeReference{Name: "Child"}, IsArray: true,
				}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add library module: %v", err)
	}

	consumer, err := project.New("NestedArrayConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("NestedArrayLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(
		resolver, "NestedArrayLib", "Types", "Parent",
	); err != nil {
		t.Fatalf("import nested UDT array graph: %v", err)
	}
	main := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "item", Type: &ast.TypeReference{Name: "Parent"}},
				{Name: "result", Type: &ast.TypeReference{Name: "Variant"}},
				{Name: "propertyResult", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			procedure("GetChildren", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "GetChildren = item.Children"),
		},
	}
	if err := ctx.RegisterModule(main); err != nil {
		t.Fatalf("register consumer module: %v", err)
	}
	propertyProvider := &ast.Module{
		Name: "NestedArrayPropertyProvider", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mChildren", Type: &ast.TypeReference{Name: "Variant"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Items",
				ReturnType: &ast.TypeReference{Name: "Variant"},
				Body: parseStatementsForContext("Items = mChildren"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("mChildren = newItems"),
			},
		},
	}
	if err := ctx.RegisterClassModule(propertyProvider); err != nil {
		t.Fatalf("register Variant Property Get provider: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NestedArrayPropertyProvider"))
	if err != nil {
		t.Fatalf("create Variant Property Get provider: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare Property Get holder: %v", err)
	}
	if err := ctx.ExecuteModule(main.Name, parseStatementsForContext(
		"ReDim item.Children(3 To 3)\nitem.Children(3).Value = 91\nresult = GetChildren()\nresult(3).Value = 92\nholder.Items = item.Children\npropertyResult = holder.Items\npropertyResult(3).Value = 93",
	)); err != nil {
		t.Fatalf("initialize nested UDT array: %v", err)
	}

	item, err := ctx.modules[normalizeIdentifier(main.Name)].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	children, err := item.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{3})
	if err != nil {
		t.Fatalf("read nested array element: %v", err)
	}
	identity, err := child.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity := library.Identity() + ".types.child"
	if identity != wantIdentity {
		t.Fatalf("nested array element identity = %q, want %q", identity, wantIdentity)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 91 {
		t.Fatalf("nested array element Value = %d, want 91", got)
	}

	result, err := ctx.modules[normalizeIdentifier(main.Name)].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	returnedChild, err := result.ArrayAt([]int64{3})
	if err != nil {
		t.Fatalf("read Project Reference UDT array from Variant Function: %v", err)
	}
	returnedIdentity, err := returnedChild.UserDefinedTypeIdentity()
	if err != nil || returnedIdentity != wantIdentity {
		t.Fatalf("Variant-returned nested array element identity = %q, err = %v; want %q", returnedIdentity, err, wantIdentity)
	}
	returnedValue, err := returnedChild.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := returnedValue.Int64(); got != 92 {
		t.Fatalf("Variant-returned nested array element Value = %d, want 92", got)
	}

	propertyResult, err := ctx.modules[normalizeIdentifier(main.Name)].variables.Get("propertyResult")
	if err != nil {
		t.Fatal(err)
	}
	propertyChild, err := propertyResult.ArrayAt([]int64{3})
	if err != nil {
		t.Fatalf("read Project Reference UDT array from Variant Property Get: %v", err)
	}
	propertyIdentity, err := propertyChild.UserDefinedTypeIdentity()
	if err != nil || propertyIdentity != wantIdentity {
		t.Fatalf("Property Get nested array element identity = %q, err = %v; want %q", propertyIdentity, err, wantIdentity)
	}
	propertyValue, err := propertyChild.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := propertyValue.Int64(); got != 93 {
		t.Fatalf("Property Get nested array element Value = %d, want 93", got)
	}
}



// Variant Property Get must preserve a referenced Public UDT declaration
// when the value crosses a class-module boundary.
func TestReferencedPublicUDTVariantPropertyGetSharesImportedDeclaration(t *testing.T) {
	library, err := project.New("PropertyProjectUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{PROPERTY-PROJECT-UDT-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "SharedRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add referenced Public UDT: %v", err)
	}
	consumerProject, err := project.New("PropertyProjectUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumerProject.GUID = "{PROPERTY-PROJECT-UDT-CONSUMER}"
	if err := consumerProject.AddProjectReference("PropertyLibrary", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumerProject)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(consumerProject.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(
		resolver, "PropertyLibrary", "Types", "SharedRecord",
	); err != nil {
		t.Fatalf("import referenced Public UDT: %v", err)
	}
	provider := &ast.Module{
		Name: "ReferencedPropertyProvider", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mItems", Type: &ast.TypeReference{Name: "Variant"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Items",
				ReturnType: &ast.TypeReference{Name: "Variant"},
				Body: parseStatementsForContext("Items = mItems"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("mItems = newItems"),
			},
		},
	}
	receiver := &ast.Module{
		Name: "ReferencedPropertyReceiver", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: &ast.TypeReference{Name: "SharedRecord"}, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModule(provider); err != nil {
		t.Fatalf("register Property Get provider: %v", err)
	}
	if err := ctx.RegisterModule(receiver); err != nil {
		t.Fatalf("register receiver module: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ReferencedPropertyProvider"))
	if err != nil {
		t.Fatalf("create Property Get provider: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare Property Get holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"ReDim source(6 To 6)\nsource(6).Value = 86\nholder.Items = source",
	)); err != nil {
		t.Fatalf("initialize source array and Property Let: %v", err)
	}
	if err := ctx.ExecuteModule(receiver.Name, parseStatementsForContext(
		"target = holder.Items",
	)); err != nil {
		t.Fatalf("assign referenced UDT array through Variant Property Get: %v", err)
	}
	target, err := ctx.modules[normalizeIdentifier(receiver.Name)].variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	element, err := target.ArrayAt([]int64{6})
	if err != nil {
		t.Fatalf("read Property Get result element: %v", err)
	}
	identity, err := element.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity := library.Identity() + ".types.sharedrecord"
	if identity != wantIdentity {
		t.Fatalf("Property Get UDT identity = %q, want %q", identity, wantIdentity)
	}
	value, err := element.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 86 {
		t.Fatalf("Property Get UDT value = %d, want 86", got)
	}
}

// A Public UDT imported from a referenced project must retain one shared
// declaration identity across runtime modules and Variant array returns.
func TestReferencedPublicUDTVariantArrayReturnSharesImportedDeclaration(t *testing.T) {
	library, err := project.New("SharedProjectUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{SHARED-PROJECT-UDT-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "SharedRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add referenced Public UDT: %v", err)
	}

	consumerProject, err := project.New("SharedProjectUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumerProject.GUID = "{SHARED-PROJECT-UDT-CONSUMER}"
	if err := consumerProject.AddProjectReference("SharedLibrary", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumerProject)
	if err != nil {
		t.Fatal(err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(consumerProject.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(
		resolver, "SharedLibrary", "Types", "SharedRecord",
	); err != nil {
		t.Fatalf("import referenced Public UDT: %v", err)
	}

	provider := &ast.Module{
		Name: "ReferencedArrayProvider", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "SharedRecord"}, IsArray: true,
			}}},
			procedure("BuildRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildRecords = source"),
		},
	}
	receiver := &ast.Module{
		Name: "ReferencedArrayReceiver", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: &ast.TypeReference{Name: "SharedRecord"}, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatalf("register provider runtime module: %v", err)
	}
	if err := ctx.RegisterModule(receiver); err != nil {
		t.Fatalf("register receiver runtime module: %v", err)
	}
	if err := ctx.ExecuteModule(provider.Name, parseStatementsForContext(
		"ReDim source(4 To 4)\nsource(4).Value = 64",
	)); err != nil {
		t.Fatalf("initialize referenced UDT array: %v", err)
	}
	if err := ctx.ExecuteModule(receiver.Name, parseStatementsForContext(
		"target = ReferencedArrayProvider.BuildRecords()",
	)); err != nil {
		t.Fatalf("assign Variant-returned referenced UDT array: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier(provider.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	target, err := ctx.modules[normalizeIdentifier(receiver.Name)].variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	sourceElement, err := source.ArrayAt([]int64{4})
	if err != nil {
		t.Fatal(err)
	}
	targetElement, err := target.ArrayAt([]int64{4})
	if err != nil {
		t.Fatal(err)
	}
	sourceIdentity, err := sourceElement.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	targetIdentity, err := targetElement.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity := library.Identity() + ".types.sharedrecord"
	if sourceIdentity != wantIdentity || targetIdentity != wantIdentity {
		t.Fatalf("referenced UDT identities = (%q, %q), want both %q", sourceIdentity, targetIdentity, wantIdentity)
	}
	value, err := targetElement.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 64 {
		t.Fatalf("received referenced UDT array value = %d, want 64", got)
	}
}




// Two referenced projects may each export a same-named Public UDT, but a
// single evaluation context must not silently replace the first declaration.
func TestReferencedPublicUDTImportRejectsSameNameFromDifferentProjectsAtomically(t *testing.T) {
	newLibrary := func(name, guid string, fieldName string, nested bool) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil { t.Fatal(err) }
		library.GUID = guid
		fieldType := "Long"
		declarations := []ast.Declaration{}
		if nested {
			fieldType = "ExtraRecord"
			declarations = append(declarations, &ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "ExtraRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: &ast.TypeReference{Name: "Long"}}},
			})
		}
		declarations = append(declarations, &ast.UserTypeDeclaration{
			Access: ast.PublicAccess, Name: "SharedRecord",
			Fields: []*ast.VariableDeclarator{{Name: fieldName, Type: &ast.TypeReference{Name: fieldType}}},
		})
		_, err = library.AddModule(&ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: declarations}, "Types.bas")
		if err != nil { t.Fatalf("add %s UDT declarations: %v", name, err) }
		return library
	}
	first := newLibrary("FirstUDTLibrary", "{FIRST-UDT-LIBRARY}", "FirstValue", false)
	second := newLibrary("SecondUDTLibrary", "{SECOND-UDT-LIBRARY}", "Extra", true)
	consumer, err := project.New("SameNameUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{SAME-NAME-UDT-CONSUMER}"
	if err := consumer.AddProjectReference("FirstLib", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("SecondLib", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(resolver, "FirstLib", "Types", "SharedRecord"); err != nil {
		t.Fatalf("import first project's UDT: %v", err)
	}
	firstDeclaration := ctx.lookupUserType("SharedRecord")
	firstIdentity := ctx.userTypeIdentity("SharedRecord")
	wantFirstIdentity := first.Identity() + ".types.sharedrecord"
	if firstIdentity != wantFirstIdentity {
		t.Fatalf("first imported identity = %q, want %q", firstIdentity, wantFirstIdentity)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(resolver, "SecondLib", "Types", "SharedRecord"); err == nil {
		t.Fatal("expected same-named UDT from a different project to be rejected")
	}
	if got := ctx.lookupUserType("SharedRecord"); got != firstDeclaration {
		t.Fatal("conflicting import replaced the first project's UDT declaration")
	}
	if got := ctx.userTypeIdentity("SharedRecord"); got != wantFirstIdentity {
		t.Fatalf("conflicting import changed UDT identity to %q, want %q", got, wantFirstIdentity)
	}
	if _, exists := ctx.userTypes["extrarecord"]; exists {
		t.Fatal("failed graph import leaked the second project's staged nested dependency")
	}
}



// Importing a Public UDT from B must follow B's own reference to C when one
// of its fields is declared by C; the nested value keeps C's identity.
func TestReferencedUDTGraphImportPreservesIdentityAcrossProjectReferenceChain(t *testing.T) {
	third, err := project.New("ChainThirdLibrary")
	if err != nil {
		t.Fatal(err)
	}
	third.GUID = "{CHAIN-THIRD-LIBRARY}"
	_, err = third.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "LeafRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add third-project UDT: %v", err)
	}

	second, err := project.New("ChainSecondLibrary")
	if err != nil {
		t.Fatal(err)
	}
	second.GUID = "{CHAIN-SECOND-LIBRARY}"
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	_, err = second.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "EnvelopeRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Leaf", Type: &ast.TypeReference{Name: "LeafRecord"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add second-project UDT: %v", err)
	}

	first, err := project.New("ChainFirstConsumer")
	if err != nil {
		t.Fatal(err)
	}
	first.GUID = "{CHAIN-FIRST-CONSUMER}"
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(first.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(
		resolver, "SecondAlias", "Types", "EnvelopeRecord",
	); err != nil {
		t.Fatalf("import chained referenced UDT graph: %v", err)
	}
	if got := ctx.userTypeIdentity("EnvelopeRecord"); got != second.Identity()+".types.enveloperecord" {
		t.Fatalf("envelope identity = %q, want %q", got, second.Identity()+".types.enveloperecord")
	}
	if got := ctx.userTypeIdentity("LeafRecord"); got != third.Identity()+".types.leafrecord" {
		t.Fatalf("leaf identity = %q, want %q", got, third.Identity()+".types.leafrecord")
	}

	main := &ast.Module{
		Name: "ChainMain", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "item", Type: &ast.TypeReference{Name: "EnvelopeRecord"},
			}}},
		},
	}
	if err := ctx.RegisterModule(main); err != nil {
		t.Fatalf("register chain consumer module: %v", err)
	}
	if err := ctx.ExecuteModule(main.Name, parseStatementsForContext(
		"item.Leaf.Value = 137",
	)); err != nil {
		t.Fatalf("write through chained referenced UDT field: %v", err)
	}
	item, err := ctx.modules[normalizeIdentifier(main.Name)].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := item.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := leaf.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if identity != third.Identity()+".types.leafrecord" {
		t.Fatalf("nested field identity = %q, want %q", identity, third.Identity()+".types.leafrecord")
	}
	value, err := leaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 137 {
		t.Fatalf("nested field value = %d, want 137", got)
	}
}


// A declaration in the referenced project must shadow a same-named type in
// that project's own dependency graph. Importing the exported root must bind
// its fields to the declaring project's local type, not the dependency's type.
func TestReferencedUDTGraphImportPrefersDeclaringProjectLocalType(t *testing.T) {
	third, err := project.New("ShadowThirdLibrary")
	if err != nil {
		t.Fatal(err)
	}
	third.GUID = "{SHADOW-THIRD-LIBRARY}"
	_, err = third.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "LeafRecord",
				Fields: []*ast.VariableDeclarator{{Name: "ThirdValue", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add dependency UDT: %v", err)
	}

	second, err := project.New("ShadowSecondLibrary")
	if err != nil {
		t.Fatal(err)
	}
	second.GUID = "{SHADOW-SECOND-LIBRARY}"
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	_, err = second.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "LeafRecord",
				Fields: []*ast.VariableDeclarator{{Name: "SecondValue", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "EnvelopeRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Leaf", Type: &ast.TypeReference{Name: "LeafRecord"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add declaring-project UDTs: %v", err)
	}

	first, err := project.New("ShadowFirstConsumer")
	if err != nil {
		t.Fatal(err)
	}
	first.GUID = "{SHADOW-FIRST-CONSUMER}"
	if err := first.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(first)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(first.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ImportReferencedUserTypeGraphFromResolver(
		resolver, "SecondAlias", "Types", "EnvelopeRecord",
	); err != nil {
		t.Fatalf("import shadowed UDT graph: %v", err)
	}

	wantIdentity := second.Identity() + ".types.leafrecord"
	if got := ctx.userTypeIdentity("LeafRecord"); got != wantIdentity {
		t.Fatalf("resolved LeafRecord identity = %q, want local declaration %q", got, wantIdentity)
	}
	if _, exists := ctx.userTypes["thirdvalue"]; exists {
		t.Fatal("dependency's shadowed LeafRecord was imported")
	}

	main := &ast.Module{
		Name: "ShadowMain", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "item", Type: &ast.TypeReference{Name: "EnvelopeRecord"},
			}}},
		},
	}
	if err := ctx.RegisterModule(main); err != nil {
		t.Fatalf("register consumer module: %v", err)
	}
	if err := ctx.ExecuteModule(main.Name, parseStatementsForContext(
		"item.Leaf.SecondValue = 211",
	)); err != nil {
		t.Fatalf("execute against declaring-project local UDT: %v", err)
	}
	item, err := ctx.modules[normalizeIdentifier(main.Name)].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := item.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := leaf.UserDefinedTypeIdentity(); got != wantIdentity {
		t.Fatalf("nested field identity = %q, want %q", got, wantIdentity)
	}
	value, err := leaf.Field("SecondValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 211 {
		t.Fatalf("nested field value = %d, want 211", got)
	}
}


// A Public root UDT is not importable when its field graph depends on a
// Private UDT. The graph import must fail atomically instead of leaking the
// root declaration into the consumer's type table.
func TestImportReferencedUserTypeGraphRejectsPrivateNestedDependencyAtomically(t *testing.T) {
	library, err := project.New("PrivateNestedGraphLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{PRIVATE-NESTED-GRAPH-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PrivateAccess, Name: "InternalRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "PublicEnvelope",
				Fields: []*ast.VariableDeclarator{{Name: "Internal", Type: &ast.TypeReference{Name: "InternalRecord"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("PrivateNestedGraphConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{PRIVATE-NESTED-GRAPH-CONSUMER}"
	if err := consumer.AddProjectReference("PrivateLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}

	if err := context.ImportReferencedUserTypeGraphFromResolver(
		resolver, "PrivateLib", "Types", "PublicEnvelope",
	); err == nil {
		t.Fatal("expected Public UDT import to reject its Private nested dependency")
	}
	if context.lookupUserType("PublicEnvelope") != nil {
		t.Fatal("failed graph import leaked the Public root declaration")
	}
	if context.lookupUserType("InternalRecord") != nil {
		t.Fatal("failed graph import leaked the Private nested declaration")
	}
	if identity := context.userTypeIdentity("PublicEnvelope"); identity != "" {
		t.Fatalf("failed graph import leaked root identity %q", identity)
	}
}


// Visibility is a property of the complete exported type graph, not only of
// the immediate field type. A chain of Public UDTs must not hide a Private
// dependency several edges below the requested root.
func TestImportReferencedUserTypeGraphRejectsDeepPrivateDependencyAtomically(t *testing.T) {
	library, err := project.New("DeepPrivateDependencyLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{DEEP-PRIVATE-DEPENDENCY-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "PrivateLeaf"},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "PublicLeaf",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "PrivateLeaf"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "PublicMiddle",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "PublicLeaf"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "PublicRoot",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "PublicMiddle"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("DeepPrivateDependencyConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{DEEP-PRIVATE-DEPENDENCY-CONSUMER}"
	if err := consumer.AddProjectReference("DeepLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}

	if err := context.ImportReferencedUserTypeGraphFromResolver(
		resolver, "DeepLib", "Types", "PublicRoot",
	); err == nil {
		t.Fatal("expected deep Private dependency to reject the entire UDT graph")
	}
	for _, name := range []string{"PublicRoot", "PublicMiddle", "PublicLeaf", "PrivateLeaf"} {
		if context.lookupUserType(name) != nil {
			t.Errorf("failed graph import leaked UDT %s", name)
		}
		if identity := context.userTypeIdentity(name); identity != "" {
			t.Errorf("failed graph import leaked identity for %s: %q", name, identity)
		}
	}
}


func TestImportReferencedUserTypeGraphRejectsMutualCycleAtomically(t *testing.T) {
	library, err := project.New("MutualCycleLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{MUTUAL-CYCLE-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "First",
				Fields: []*ast.VariableDeclarator{{Name: "Next", Type: &ast.TypeReference{Name: "Second"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Second",
				Fields: []*ast.VariableDeclarator{{Name: "Previous", Type: &ast.TypeReference{Name: "First"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add mutually-referencing UDT declarations: %v", err)
	}

	consumer, err := project.New("MutualCycleConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{MUTUAL-CYCLE-CONSUMER}"
	if err := consumer.AddProjectReference("CycleLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}

	err = context.ImportReferencedUserTypeGraphFromResolver(resolver, "CycleLib", "Types", "First")
	if err == nil {
		t.Fatal("expected mutually recursive UDT dependency graph to be rejected")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cyclic") {
		t.Fatalf("cycle error = %v, want an explicit cyclic dependency diagnostic", err)
	}
	for _, part := range []string{"Types.First", "Types.Second"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("cycle diagnostic %q does not identify dependency node %q", err, part)
		}
	}
	if len(context.userTypes) != 0 || len(context.userTypeIdentities) != 0 {
		t.Fatalf("failed cyclic graph import leaked staged declarations: types=%v identities=%v", context.userTypes, context.userTypeIdentities)
	}
}

func TestImportReferencedUserTypeGraphRejectsSelfCycleAtomically(t *testing.T) {
	library, err := project.New("SelfCycleLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{SELF-CYCLE-LIBRARY}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Node",
				Fields: []*ast.VariableDeclarator{{Name: "Child", Type: &ast.TypeReference{Name: "Node"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatalf("add self-referencing UDT declaration: %v", err)
	}

	consumer, err := project.New("SelfCycleConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{SELF-CYCLE-CONSUMER}"
	if err := consumer.AddProjectReference("SelfCycleLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}

	err = context.ImportReferencedUserTypeGraphFromResolver(resolver, "SelfCycleLib", "Types", "Node")
	if err == nil {
		t.Fatal("expected self-referencing UDT dependency graph to be rejected")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cyclic") {
		t.Fatalf("self-cycle error = %v, want an explicit cyclic dependency diagnostic", err)
	}
	if !strings.Contains(err.Error(), "Types.Node") {
		t.Errorf("self-cycle diagnostic %q does not identify Types.Node", err)
	}
	if len(context.userTypes) != 0 || len(context.userTypeIdentities) != 0 {
		t.Fatalf("failed self-cycle import leaked staged declarations: types=%v identities=%v", context.userTypes, context.userTypeIdentities)
	}
}


// Project References can form a cycle even when each project's own UDT
// declarations are individually valid. The importer must detect the repeated
// declaration identity across project boundaries and leave the context intact.
func TestImportReferencedUserTypeGraphRejectsCrossProjectCycleAtomically(t *testing.T) {
	projectA, err := project.New("CycleProjectA")
	if err != nil {
		t.Fatal(err)
	}
	projectA.GUID = "{CROSS-PROJECT-CYCLE-A}"
	projectB, err := project.New("CycleProjectB")
	if err != nil {
		t.Fatal(err)
	}
	projectB.GUID = "{CROSS-PROJECT-CYCLE-B}"

	if err := projectA.AddProjectReference("ProjectB", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.AddProjectReference("ProjectA", projectA); err != nil {
		t.Fatal(err)
	}
	if _, err := projectA.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "ARecord",
				Fields: []*ast.VariableDeclarator{{Name: "Other", Type: &ast.TypeReference{Name: "BRecord"}}},
			},
		},
	}, "TypesA.bas"); err != nil {
		t.Fatalf("add Project A UDT: %v", err)
	}
	if _, err := projectB.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "BRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Other", Type: &ast.TypeReference{Name: "ARecord"}}},
			},
		},
	}, "TypesB.bas"); err != nil {
		t.Fatalf("add Project B UDT: %v", err)
	}

	consumer, err := project.New("CrossProjectCycleConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{CROSS-PROJECT-CYCLE-CONSUMER}"
	if err := consumer.AddProjectReference("CycleA", projectA); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}

	err = context.ImportReferencedUserTypeGraphFromResolver(resolver, "CycleA", "Types", "ARecord")
	if err == nil {
		t.Fatal("expected cross-project UDT dependency cycle to be rejected")
	}
	for _, part := range []string{"cyclic", "Types.ARecord", "Types.BRecord"} {
		if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(part)) {
			t.Errorf("cross-project cycle diagnostic %q does not contain %q", err, part)
		}
	}
	if len(context.userTypes) != 0 || len(context.userTypeIdentities) != 0 {
		t.Fatalf("failed cross-project cycle import leaked declarations: types=%v identities=%v", context.userTypes, context.userTypeIdentities)
	}
}


func TestImportReferencedUserTypeGraphCanRetryAfterDependencyIsAdded(t *testing.T) {
	library, err := project.New("RetryUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{RETRY-UDT-LIBRARY}"
	if _, err := library.AddModule(&ast.Module{
		Name: "RootTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "RootRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Late", Type: &ast.TypeReference{Name: "LateLeaf"}}},
			},
		},
	}, "RootTypes.bas"); err != nil {
		t.Fatalf("add root UDT: %v", err)
	}

	consumer, err := project.New("RetryUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{RETRY-UDT-CONSUMER}"
	if err := consumer.AddProjectReference("RetryLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}

	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "RetryLib", "RootTypes", "RootRecord"); err == nil {
		t.Fatal("expected first import to fail while LateLeaf is missing")
	}
	if len(context.userTypes) != 0 || len(context.userTypeIdentities) != 0 {
		t.Fatalf("failed first attempt leaked declarations: types=%v identities=%v", context.userTypes, context.userTypeIdentities)
	}

	if _, err := library.AddModule(&ast.Module{
		Name: "LateTypes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "LateLeaf",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "LateTypes.bas"); err != nil {
		t.Fatalf("add previously missing dependency: %v", err)
	}

	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "RetryLib", "RootTypes", "RootRecord"); err != nil {
		t.Fatalf("retry graph import after adding missing dependency: %v", err)
	}
	if context.lookupUserType("RootRecord") == nil || context.lookupUserType("LateLeaf") == nil {
		t.Fatalf("successful retry did not register complete graph: types=%v", context.userTypes)
	}
	if got, want := context.userTypeIdentity("LateLeaf"), library.Identity()+".latetypes.lateleaf"; got != want {
		t.Fatalf("retried LateLeaf identity = %q, want %q", got, want)
	}
}


// Multiple aliases to the same referenced project must resolve to the same
// declaration identity. Importing the same graph through both aliases is
// idempotent and must not duplicate or replace the runtime declaration.
func TestReferencedUDTGraphImportIsIdempotentAcrossAliases(t *testing.T) {
	library, err := project.New("AliasedUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{ALIASED-UDT-LIBRARY}"
	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "SharedLeaf",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "SharedRoot",
				Fields: []*ast.VariableDeclarator{{Name: "Leaf", Type: &ast.TypeReference{Name: "SharedLeaf"}}},
			},
		},
	}, "Types.bas"); err != nil {
		t.Fatalf("add library UDT declarations: %v", err)
	}

	consumer, err := project.New("AliasedUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{ALIASED-UDT-CONSUMER}"
	if err := consumer.AddProjectReference("PrimaryAlias", library); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("SecondaryAlias", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "PrimaryAlias", "Types", "SharedRoot"); err != nil {
		t.Fatalf("import graph through primary alias: %v", err)
	}

	rootDeclaration := context.lookupUserType("SharedRoot")
	leafDeclaration := context.lookupUserType("SharedLeaf")
	rootIdentity := library.Identity() + ".types.sharedroot"
	leafIdentity := library.Identity() + ".types.sharedleaf"
	if context.userTypeIdentity("SharedRoot") != rootIdentity || context.userTypeIdentity("SharedLeaf") != leafIdentity {
		t.Fatalf("unexpected imported identities: root=%q leaf=%q", context.userTypeIdentity("SharedRoot"), context.userTypeIdentity("SharedLeaf"))
	}
	registeredTypeCount := len(context.userTypes)
	registeredIdentityCount := len(context.userTypeIdentities)

	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "SecondaryAlias", "Types", "SharedRoot"); err != nil {
		t.Fatalf("re-import identical graph through secondary alias: %v", err)
	}
	if context.lookupUserType("SharedRoot") != rootDeclaration || context.lookupUserType("SharedLeaf") != leafDeclaration {
		t.Fatal("idempotent import replaced an existing UDT declaration")
	}
	if len(context.userTypes) != registeredTypeCount || len(context.userTypeIdentities) != registeredIdentityCount {
		t.Fatalf("idempotent import changed registry sizes: types %d -> %d, identities %d -> %d",
			registeredTypeCount, len(context.userTypes), registeredIdentityCount, len(context.userTypeIdentities))
	}
	if context.userTypeIdentity("SharedRoot") != rootIdentity || context.userTypeIdentity("SharedLeaf") != leafIdentity {
		t.Fatal("idempotent import changed declaration identities")
	}
}


// A diamond-shaped dependency graph reaches SharedRecord through two paths.
// The graph walker must import it once, keyed by declaration identity rather
// than by the path used to reach it.
func TestReferencedUDTGraphImportDeduplicatesDiamondDependency(t *testing.T) {
	library, err := project.New("DiamondUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{DIAMOND-UDT-LIBRARY}"
	declaration := func(name string, fields ...*ast.VariableDeclarator) ast.Declaration {
		return &ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: name, Fields: fields}
	}
	field := func(name, typeName string) *ast.VariableDeclarator {
		return &ast.VariableDeclarator{Name: name, Type: &ast.TypeReference{Name: typeName}}
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			declaration("SharedRecord", field("Value", "Long")),
			declaration("LeftRecord", field("Shared", "SharedRecord")),
			declaration("RightRecord", field("Shared", "SharedRecord")),
			declaration("RootRecord", field("Left", "LeftRecord"), field("Right", "RightRecord")),
		},
	}, "Types.bas"); err != nil {
		t.Fatalf("add diamond UDT declarations: %v", err)
	}

	consumer, err := project.New("DiamondUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{DIAMOND-UDT-CONSUMER}"
	if err := consumer.AddProjectReference("DiamondLib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := context.ImportReferencedUserTypeGraphFromResolver(resolver, "DiamondLib", "Types", "RootRecord"); err != nil {
		t.Fatalf("import diamond dependency graph: %v", err)
	}

	want := map[string]string{
		"RootRecord": library.Identity() + ".types.rootrecord",
		"LeftRecord": library.Identity() + ".types.leftrecord",
		"RightRecord": library.Identity() + ".types.rightrecord",
		"SharedRecord": library.Identity() + ".types.sharedrecord",
	}
	if len(context.userTypes) != len(want) || len(context.userTypeIdentities) != len(want) {
		t.Fatalf("diamond graph registered duplicate or missing declarations: types=%d identities=%d, want %d",
			len(context.userTypes), len(context.userTypeIdentities), len(want))
	}
	for name, identity := range want {
		if context.lookupUserType(name) == nil {
			t.Errorf("diamond graph did not register %s", name)
		}
		if got := context.userTypeIdentity(name); got != identity {
			t.Errorf("%s identity = %q, want %q", name, got, identity)
		}
	}

	left := context.lookupUserType("LeftRecord")
	right := context.lookupUserType("RightRecord")
	if left == nil || right == nil || len(left.Fields) != 1 || len(right.Fields) != 1 {
		t.Fatal("diamond branch declarations were not imported with their fields")
	}
	if got := context.userTypeIdentity(left.Fields[0].Type.Name); got != want["SharedRecord"] {
		t.Errorf("left branch SharedRecord identity = %q, want %q", got, want["SharedRecord"])
	}
	if got := context.userTypeIdentity(right.Fields[0].Type.Name); got != want["SharedRecord"] {
		t.Errorf("right branch SharedRecord identity = %q, want %q", got, want["SharedRecord"])
	}
}
