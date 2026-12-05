package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Interface projection must not erase the concrete class declaration identity.
// Assigning an interface view back to a variable typed as its concrete class is
// legal when the underlying object is that class.
func TestInterfaceViewPreservesConcreteClassIdentityForAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IIdentityProjection", Kind: ast.ClassModule}
	concrete := &ast.Module{
		Name: "IdentityProjectionClass",
		Kind: ast.ClassModule,
		Implements: []string{"IIdentityProjection"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{concrete, contract}); err != nil {
		t.Fatalf("register interface identity fixtures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim projected As IIdentityProjection
Dim restored As IdentityProjectionClass
Set projected = New IdentityProjectionClass
Set restored = projected
`)); err != nil {
		t.Fatalf("assign interface view back to concrete class variable: %v", err)
	}

	projected, err := ctx.Evaluate(parseExpressionForContext("projected"))
	if err != nil {
		t.Fatalf("read projected reference: %v", err)
	}
	restored, err := ctx.Evaluate(parseExpressionForContext("restored"))
	if err != nil {
		t.Fatalf("read restored reference: %v", err)
	}
	projectedObject, err := projected.Object()
	if err != nil {
		t.Fatal(err)
	}
	restoredObject, err := restored.Object()
	if err != nil {
		t.Fatal(err)
	}
	if identityOf(t, projectedObject) != identityOf(t, restoredObject) {
		t.Fatalf("concrete identity changed across interface projection: %q != %q", identityOf(t, projectedObject), identityOf(t, restoredObject))
	}
	if _, ok := projectedObject.(runtime.ObjectTypeProvider); !ok {
		t.Fatalf("projected object %T lost ObjectTypeProvider", projectedObject)
	}
}

func identityOf(t *testing.T, object runtime.Object) string {
	t.Helper()
	provider, ok := object.(interface{ VBATypeIdentity() string })
	if !ok {
		t.Fatalf("object %T does not expose VBATypeIdentity", object)
	}
	return provider.VBATypeIdentity()
}
