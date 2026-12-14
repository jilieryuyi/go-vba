package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A later argument mutates an array element after the earlier ByRef argument
// has captured its l-value. The callee must observe the element's current value.
func TestByRefArrayElementRefreshesAfterLaterArgumentMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefArrayElementRefreshOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: longType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("AddToByRefTarget", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToByRefTarget = target"),
			procedure("MutateArrayElementAndReturn", ast.FunctionProcedure, nil, longType,
				"values(0) = 7\nMutateArrayElementAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("values(0) = 1")); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}
	// The ByRef l-value is module-scoped, so the call must be evaluated with
	// the module as the active scope rather than from the root context.
	state := ctx.modules[normalizeIdentifier(module.Name)]
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	got, err := ctx.Evaluate(parseExpressionForContext("AddToByRefTarget(values(0), MutateArrayElementAndReturn())"))
	ctx.Variables, ctx.currentModule = previousVariables, previousModule
	if err != nil {
		t.Fatalf("invoke procedure after later argument mutates array element: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from refreshed value 7 plus 6", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// UDT field proxies must refresh for the same reason as array-element proxies:
// later argument evaluation can change the field before the callee activation.
func TestByRefUDTScalarFieldRefreshesAfterLaterArgumentMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefUDTScalarFieldRefreshOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "CounterRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "counter", Type: &ast.TypeReference{Name: "CounterRecord"},
			}}},
			procedure("AddToByRefField", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToByRefField = target"),
			procedure("MutateUDTFieldAndReturn", ast.FunctionProcedure, nil, longType,
				"counter.Value = 7\nMutateUDTFieldAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	// `counter` is module-scoped, so the call must be evaluated with the
	// module as the active scope rather than from the root context.
	state := ctx.modules[normalizeIdentifier(module.Name)]
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	got, err := ctx.Evaluate(parseExpressionForContext("AddToByRefField(counter.Value, MutateUDTFieldAndReturn())"))
	ctx.Variables, ctx.currentModule = previousVariables, previousModule
	if err != nil {
		t.Fatalf("invoke procedure after later argument mutates UDT field: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from refreshed field value 7 plus 6", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
