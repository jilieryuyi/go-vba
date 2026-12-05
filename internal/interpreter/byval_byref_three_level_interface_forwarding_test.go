package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A typed interface view follows the same frame-slot rules as Object: the
// inner ByVal clear is local, while the middle ByRef clear aliases the outer
// ByVal slot but must not rebind the caller's interface variable.
func TestThreeLevelMixedByValByRefInterfaceForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const contractName = "IThreeLevelForwardedView"
	const implementationName = "ThreeLevelForwardedViewImplementation"
	contract := &ast.Module{Name: contractName, Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: implementationName,
		Kind: ast.ClassModule,
		Implements: []string{contractName},
	}
	interfaceParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: contractName, IsObject: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelInterfaceForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerClearInterfaceByVal",
				Parameters: []*ast.Parameter{interfaceParam("value", ast.ByVal)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleForwardInterfaceByRef",
				Parameters: []*ast.Parameter{
					interfaceParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerClearInterfaceByVal value\n" +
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
				Name: "OuterForwardInterfaceByVal",
				Parameters: []*ast.Parameter{
					interfaceParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "outerWasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleForwardInterfaceByRef value, innerWasIsolated\n" +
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
		"Dim target As " + contractName + "\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Dim outerWasCleared As Boolean\n" +
			"Set target = New " + implementationName,
	)); err != nil {
		t.Fatalf("initialize caller interface view: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardInterfaceByVal target, innerWasIsolated, outerWasCleared")); err != nil {
		t.Fatalf("execute three-level interface forwarding: %v", err)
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
	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface view: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller interface kind = %s; want Object", target.Kind())
	}
	object, err := target.Object()
	if err != nil {
		t.Fatalf("read caller interface object: %v", err)
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller interface object %T does not expose VBA class identity", object)
	}
	if got := provider.VBATypeName(); got != implementationName {
		t.Fatalf("caller interface resolves to %q; want %s", got, implementationName)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
