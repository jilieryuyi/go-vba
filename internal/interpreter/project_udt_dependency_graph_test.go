package interpreter

import (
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
