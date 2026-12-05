package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByVal interface parameter owns a local interface-reference slot. Passing
// that slot ByRef must not expose the caller's interface variable for rebinding.
func TestNestedByRefRebindingOfForwardedByValInterfaceKeepsCallerView(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IForwardedByValView", Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: "ForwardedByValViewImplementation",
		Kind: ast.ClassModule,
		Implements: []string{"IForwardedByValView"},
	}
	interfaceParameter := func(name string, passing ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "IForwardedByValView", IsObject: true},
			Passing: passing,
		}
	}
	helpers := &ast.Module{
		Name: "ForwardedByValViewHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearInterfaceByRef",
				Parameters: []*ast.Parameter{interfaceParameter("value", ast.ByRef)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardInterfaceByVal",
				Parameters: []*ast.Parameter{
					interfaceParameter("value", ast.ByVal),
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"ClearInterfaceByRef value\n" +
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
		"Dim target As IForwardedByValView\n" +
			"Dim wasCleared As Boolean\n" +
			"Set target = New ForwardedByValViewImplementation",
	)); err != nil {
		t.Fatalf("initialize caller interface view: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardInterfaceByVal target, wasCleared")); err != nil {
		t.Fatalf("forward ByVal interface slot to nested ByRef: %v", err)
	}

	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read outer interface slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer interface slot cleared = %v, %v; want True", got, boolErr)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface view: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller interface view kind = %s; want Object", target.Kind())
	}
	object, err := target.Object()
	if err != nil {
		t.Fatalf("read caller interface object: %v", err)
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller interface object %T does not expose its VBA class name", object)
	}
	if got := provider.VBATypeName(); got != "ForwardedByValViewImplementation" {
		t.Fatalf("caller interface view resolves to %q; want original implementation", got)
	}
}
