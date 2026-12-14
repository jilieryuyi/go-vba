package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Refresh must compose through multiple UDT field proxies. The first argument
// resolves the leaf scalar; evaluating the later ByVal argument mutates that
// same leaf through the owning root value before the callee frame is created.
func TestByRefNestedUDTScalarFieldRefreshesAfterLaterArgumentMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefNestedUDTScalarFieldRefreshOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"},
			}}},
			procedure("AddToNestedByRefField", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToNestedByRefField = target"),
			procedure("MutateNestedUDTFieldAndReturn", ast.FunctionProcedure, nil, longType,
				"source.Payload.Value = 7\nMutateNestedUDTFieldAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(1)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize nested UDT: %v", err)
	}

	// `source` is module-scoped, so the call must be evaluated with the module
	// as the active scope rather than from the root context.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	got, err := ctx.Evaluate(parseExpressionForContext(
		"AddToNestedByRefField(source.Payload.Value, MutateNestedUDTFieldAndReturn())",
	))
	if err != nil {
		t.Fatalf("invoke procedure after later argument mutates nested UDT field: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from refreshed nested field value 7 plus 6", got, numberErr)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("source.Payload.Value = %v (%v), want 13 after ByRef write-through", value, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
