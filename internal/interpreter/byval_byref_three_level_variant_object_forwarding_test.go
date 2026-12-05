package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Variant copies its value container across ByVal boundaries while preserving
// an object reference held by that value. A deeper ByRef alias may clear the
// outer local Variant slot, but must not reach the caller's Variant.
func TestThreeLevelMixedByValByRefVariantObjectForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const className = "ThreeLevelVariantObject"
	objectClass := &ast.Module{
		Name: className,
		Kind: ast.ClassModule,
		Declarations: []*ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}
	variantParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelVariantForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []*ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerClearVariantByVal",
				Parameters: []*ast.Parameter{variantParam("value", ast.ByVal)},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleForwardVariantByRef",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerClearVariantByVal value\n" +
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
				Name: "OuterForwardVariantByVal",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "outerWasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleForwardVariantByRef value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    outerWasCleared = True\n" +
						"Else\n" +
						"    outerWasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim payload As Variant\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Dim outerWasCleared As Boolean\n" +
			"Set payload = New " + className + "\n" +
			"payload.Value = 30",
	)); err != nil {
		t.Fatalf("initialize caller Variant: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardVariantByVal payload, innerWasIsolated, outerWasCleared")); err != nil {
		t.Fatalf("execute three-level Variant forwarding: %v", err)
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
	payload, err := ctx.Evaluate(parseExpressionForContext("payload"))
	if err != nil {
		t.Fatalf("read caller Variant: %v", err)
	}
	if payload.Kind() != runtime.ObjectKind {
		t.Fatalf("caller payload kind = %s; want Object", payload.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("payload.Value"))
	if err != nil {
		t.Fatalf("read shared object field: %v", err)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 31 {
		t.Fatalf("payload.Value = %v, %v; want 31", value, numberErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
