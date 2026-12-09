package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRegisterClassModulesRollsBackPublishedDependencyAfterLaterFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	contract := &ast.Module{
		Name: "IRegistrationContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:   ast.SubProcedure,
				Name:   "Run",
				Access: ast.PublicAccess,
			},
		},
	}
	// The implementation is ordered after its dependency, but deliberately
	// omits the required private _IRegistrationContract_Run member. This makes
	// the second registration fail after the interface has been published.
	implementation := &ast.Module{
		Name:      "BrokenRegistrationWorker",
		Kind:      ast.ClassModule,
		Implements: []string{"IRegistrationContract"},
	}

	err := ctx.RegisterClassModules([]*ast.Module{implementation, contract})
	if !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("RegisterClassModules error = %v, want ErrInvalidInterfaceImplementation", err)
	}
	if got := ctx.classes[normalizeIdentifier(contract.Name)]; got != nil {
		t.Fatal("failed class batch left its dependency in the name registry")
	}
	identityKey := classDefinitionIdentityKey("", contract.Name)
	if got := ctx.classesByIdentity[identityKey]; got != nil {
		t.Fatal("failed class batch left its dependency in the identity registry")
	}

	// Re-registering the dependency proves rollback removed both publication
	// indexes, rather than merely hiding the class from one lookup path.
	if err := ctx.RegisterClassModules([]*ast.Module{contract}); err != nil {
		t.Fatalf("register contract after batch rollback: %v", err)
	}
	if ctx.classes[normalizeIdentifier(contract.Name)] == nil ||
		ctx.classesByIdentity[identityKey] == nil {
		t.Fatal("successful retry did not publish the class in both registries")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
