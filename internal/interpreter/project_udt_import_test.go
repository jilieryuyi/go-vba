package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestImportReferencedPublicUserTypePreservesDeclarationIdentity(t *testing.T) {
	declaration := &ast.UserTypeDeclaration{Name: "Record"}
	resolved := semantic.ResolvedType{
		Name:            "Record",
		Kind:            semantic.UserDefinedType,
		ProjectIdentity: "guid:{library-a}",
		ModuleName:      "Types",
		Symbol: &semantic.Symbol{
			Name:            "Record",
			Kind:            semantic.UserTypeSymbol,
			Node:             declaration,
			Access:           ast.PublicAccess,
			ModuleName:       "Types",
			ProjectIdentity: "guid:{library-a}",
		},
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserType(resolved); err != nil {
		t.Fatalf("ImportReferencedUserType() error = %v", err)
	}
	if got := context.lookupUserType("record"); got != declaration {
		t.Fatalf("lookupUserType() = %p, want imported declaration %p", got, declaration)
	}
	wantIdentity := "guid:{library-a}.types.record"
	if got := context.userTypeIdentity("Record"); got != wantIdentity {
		t.Fatalf("userTypeIdentity() = %q, want %q", got, wantIdentity)
	}
}

func TestImportReferencedUserTypeRejectsPrivateAndConflictingDeclarations(t *testing.T) {
	newResolved := func(access ast.AccessModifier, projectID string) semantic.ResolvedType {
		declaration := &ast.UserTypeDeclaration{Name: "Record"}
		return semantic.ResolvedType{
			Name:            "Record",
			Kind:            semantic.UserDefinedType,
			ProjectIdentity: projectID,
			ModuleName:      "Types",
			Symbol: &semantic.Symbol{
				Name:            "Record",
				Kind:            semantic.UserTypeSymbol,
				Node:             declaration,
				Access:           access,
				ModuleName:       "Types",
				ProjectIdentity: projectID,
			},
		}
	}
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.ImportReferencedUserType(newResolved(ast.PrivateAccess, "guid:{library-a}")); err == nil {
		t.Fatal("expected private UDT import to fail")
	}
	if err := context.ImportReferencedUserType(newResolved(ast.PublicAccess, "guid:{library-a}")); err != nil {
		t.Fatalf("first public import: %v", err)
	}
	err := context.ImportReferencedUserType(newResolved(ast.PublicAccess, "guid:{library-b}"))
	if err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("conflicting same-name import error = %v", err)
	}
}

func TestImportReferencedUserTypeMustPrecedeModuleRegistration(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.RegisterModule(&ast.Module{Name: "Consumer"}); err != nil {
		t.Fatalf("RegisterModule() error = %v", err)
	}
	declaration := &ast.UserTypeDeclaration{Name: "Record"}
	resolved := semantic.ResolvedType{
		Name: "Record", Kind: semantic.UserDefinedType,
		ProjectIdentity: "guid:{library-a}", ModuleName: "Types",
		Symbol: &semantic.Symbol{
			Name: "Record", Kind: semantic.UserTypeSymbol, Node: declaration,
			Access: ast.PublicAccess, ModuleName: "Types",
			ProjectIdentity: "guid:{library-a}",
		},
	}
	if err := context.ImportReferencedUserType(resolved); err == nil {
		t.Fatal("expected import after module registration to fail")
	}
}
