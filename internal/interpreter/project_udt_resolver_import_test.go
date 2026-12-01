package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestImportReferencedUserTypeFromResolverInstantiatesSourceIdentity(t *testing.T) {
	library, err := project.New("SharedTypes")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{SHARED-TYPES-GUID}"
	_, err = library.AddModule(&ast.Module{
		Name: "Types",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess,
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("DataLib", library); err != nil {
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
	if err := context.ImportReferencedUserTypeFromResolver(resolver, "DataLib", "Types", "Record"); err != nil {
		t.Fatalf("ImportReferencedUserTypeFromResolver() error = %v", err)
	}
	module := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "item", Type: &ast.TypeReference{Name: "Record"}},
			}},
		},
	}
	if err := context.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule() error = %v", err)
	}
	value, err := context.modules["main"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.UserDefinedKind {
		t.Fatalf("imported UDT default kind = %s, want UserDefined", value.Kind())
	}
	identity, err := value.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	want := library.Identity() + ".types.record"
	if identity != want {
		t.Fatalf("UDT identity = %q, want source project identity %q", identity, want)
	}
}

func TestImportReferencedUserTypeFromResolverPreservesResolutionErrors(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	_, err = library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Hidden"},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserTypeFromResolver(resolver, "Missing", "Types", "Hidden"); !errors.Is(err, semantic.ErrUnknownProjectReference) {
		t.Fatalf("unknown alias error = %v", err)
	}
	if err := context.ImportReferencedUserTypeFromResolver(resolver, "Lib", "Types", "Hidden"); !errors.Is(err, semantic.ErrUnknownReferencedMember) {
		t.Fatalf("private UDT error = %v", err)
	}
	if err := context.ImportReferencedUserTypeFromResolver(resolver, "Lib", "MissingModule", "Hidden"); !errors.Is(err, semantic.ErrUnknownReferencedModule) {
		t.Fatalf("unknown module error = %v", err)
	}
	if err := context.ImportReferencedUserTypeFromResolver(resolver, "Lib", "Types", "Missing"); !errors.Is(err, semantic.ErrUnknownReferencedMember) {
		t.Fatalf("unknown type error = %v", err)
	}
	if err := context.ImportReferencedUserTypeFromResolver(nil, "Lib", "Types", "Hidden"); err == nil || !strings.Contains(err.Error(), "resolver is nil") {
		t.Fatalf("nil resolver error = %v", err)
	}
}
