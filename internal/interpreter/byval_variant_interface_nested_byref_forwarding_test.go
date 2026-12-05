package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Variant assigned from an interface variable must retain the same object
// identity. Passing it ByVal and then forwarding it ByRef isolates only the
// local Variant slot, not the caller's Variant or the interface variable.
func TestNestedByRefRebindingOfForwardedByValVariantInterfaceKeepsCallerView(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IVariantForwardedView", Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: "VariantForwardedViewImplementation",
		Kind: ast.ClassModule,
		Implements: []string{"IVariantForwardedView"},
	}
	variantParameter := func(name string, passing ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: passing,
		}
	}
	helpers := &ast.Module{
		Name: "VariantInterfaceForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearVariantInterfaceByRef",
				Parameters: []*ast.Parameter{variantParameter("value", ast.ByRef)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardVariantInterfaceByVal",
				Parameters: []*ast.Parameter{
					variantParameter("value", ast.ByVal),
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"ClearVariantInterfaceByRef value\n" +
						"If value Is Nothing Then\n" +
						"    wasCleared = True\n" +
						"Else\n" +
						"    wasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementation}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim view As IVariantForwardedView\n" +
			"Dim payload As Variant\n" +
			"Dim wasCleared As Boolean\n" +
			"Set view = New VariantForwardedViewImplementation\n" +
			"Set payload = view",
	)); err != nil {
		t.Fatalf("initialize caller interface and Variant view: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardVariantInterfaceByVal payload, wasCleared")); err != nil {
		t.Fatalf("forward ByVal Variant interface slot to nested ByRef: %v", err)
	}

	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read outer Variant slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer Variant slot cleared = %v, %v; want True", got, boolErr)
	}
	identity, err := ctx.Evaluate(parseExpressionForContext("payload Is view"))
	if err != nil {
		t.Fatalf("compare caller Variant and interface identity: %v", err)
	}
	if got, boolErr := identity.Bool(); boolErr != nil || !got {
		t.Fatalf("caller payload Is view = %v, %v; want True", got, boolErr)
	}

	payload, err := ctx.Evaluate(parseExpressionForContext("payload"))
	if err != nil {
		t.Fatalf("read caller Variant: %v", err)
	}
	if payload.Kind() != runtime.ObjectKind {
		t.Fatalf("caller payload kind = %s; want Object", payload.Kind())
	}
	object, err := payload.Object()
	if err != nil {
		t.Fatalf("read caller Variant object: %v", err)
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller Variant object %T does not expose VBA class identity", object)
	}
	if got := provider.VBATypeName(); got != "VariantForwardedViewImplementation" {
		t.Fatalf("caller Variant resolves to %q; want original implementation", got)
	}
}
