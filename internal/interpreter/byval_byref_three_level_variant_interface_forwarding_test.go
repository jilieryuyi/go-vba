package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Variant containing an implemented interface view is copied through
// ByVal frames as a value, while its object identity remains stable. Nested
// ByRef rebinding must stop at the outer local Variant slot.
func TestThreeLevelMixedByValByRefVariantInterfaceForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const contractName = "IThreeLevelVariantView"
	const implementationName = "ThreeLevelVariantViewImplementation"
	contract := &ast.Module{Name: contractName, Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: implementationName,
		Kind: ast.ClassModule,
		Implements: []string{contractName},
	}
	variantParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelVariantInterfaceHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerClearVariantInterfaceByVal",
				Parameters: []*ast.Parameter{variantParam("value", ast.ByVal)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleForwardVariantInterfaceByRef",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerClearVariantInterfaceByVal value\n" +
						"If value Is Nothing Then\n" +
						"    innerWasIsolated = False\n" +
						"Else\n" +
						"    innerWasIsolated = True\n" +
						"End If\n" +
						"Set value = Nothing",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "OuterForwardVariantInterfaceByVal",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "outerWasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleForwardVariantInterfaceByRef value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    outerWasCleared = True\n" +
						"Else\n" +
						"    outerWasCleared = False\n" +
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
		"Dim view As " + contractName + "\n" +
			"Dim payload As Variant\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Dim outerWasCleared As Boolean\n" +
			"Set view = New " + implementationName + "\n" +
			"Set payload = view",
	)); err != nil {
		t.Fatalf("initialize caller Variant interface: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardVariantInterfaceByVal payload, innerWasIsolated, outerWasCleared")); err != nil {
		t.Fatalf("execute three-level Variant interface forwarding: %v", err)
	}
	for _, check := range []struct {
		name string
		want bool
	}{
		{name: "innerWasIsolated", want: true},
		{name: "outerWasCleared", want: true},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(check.name))
		if err != nil {
			t.Fatalf("read %s: %v", check.name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != check.want {
			t.Fatalf("%s = %v, %v; want %t", check.name, got, boolErr, check.want)
		}
	}
	identity, err := ctx.Evaluate(parseExpressionForContext("payload Is view"))
	if err != nil {
		t.Fatalf("compare caller Variant and interface identity: %v", err)
	}
	if got, boolErr := identity.Bool(); boolErr != nil || !got {
		t.Fatalf("payload Is view = %v, %v; want True", got, boolErr)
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
	if got := provider.VBATypeName(); got != implementationName {
		t.Fatalf("caller Variant resolves to %q; want %s", got, implementationName)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
