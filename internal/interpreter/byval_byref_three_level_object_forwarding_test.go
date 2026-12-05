package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exercise a three-frame mixed chain: caller -> ByVal outer -> ByRef middle
// -> ByVal inner. The innermost ByVal clear is local to that frame; the middle
// ByRef clear aliases the outer ByVal slot; neither rebinding reaches caller.
func TestThreeLevelMixedByValByRefObjectForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ThreeLevelForwardedObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}
	objectParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Object", IsObject: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerByValMutateAndClear",
				Parameters: []*ast.Parameter{objectParam("value", ast.ByVal)},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleByRefForward",
				Parameters: []*ast.Parameter{
					objectParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerByValMutateAndClear value\n" +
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
				Name: "OuterByValForward",
				Parameters: []*ast.Parameter{
					objectParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleByRefForward value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    wasCleared = True\n" +
						"Else\n" +
						"    wasCleared = False\n" +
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
		"Dim target As Object\n" +
			"Dim wasCleared As Boolean\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Set target = New ThreeLevelForwardedObject\n" +
			"target.Value = 20",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterByValForward target, innerWasIsolated, wasCleared")); err != nil {
		t.Fatalf("execute three-level mixed forwarding: %v", err)
	}

	isolated, err := ctx.Evaluate(parseExpressionForContext("innerWasIsolated"))
	if err != nil {
		t.Fatalf("read inner ByVal isolation result: %v", err)
	}
	if got, boolErr := isolated.Bool(); boolErr != nil || !got {
		t.Fatalf("middle ByRef slot remained bound after inner ByVal clear = %v, %v; want True", got, boolErr)
	}
	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read outer slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer ByVal slot cleared = %v, %v; want True", got, boolErr)
	}
	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s; want Object", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object mutation: %v", err)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 21 {
		t.Fatalf("target.Value = %v, %v; want 21", value, numberErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
