package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByRef l-value into a nested UDT must remain attached to the caller's
// storage path when a later argument replaces the intermediate UDT field.
func TestByRefNestedUDTFieldTracksIntermediateParentReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefNestedUDTParentReplacement",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"}},
				{Name: "replacement", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			procedure("AddToReplacedNestedField", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToReplacedNestedField = target"),
			procedure("ReplaceIntermediateUDTAndReturn", ast.FunctionProcedure, nil, longType,
				"source.Payload = replacement\nReplaceIntermediateUDTAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := func(value int64) runtime.Variant {
		return runtime.UserDefinedValueWithIdentity(
			"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
			map[string]runtime.Variant{"Value": runtime.Long(value)},
		)
	}
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": leaf(1)},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	replacementCell, err := state.variables.findVariable("replacement")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source: %v", err)
	}
	if err := replacementCell.assignValue(leaf(7), ast.LetAssignment); err != nil {
		t.Fatalf("initialize replacement: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext(
		"AddToReplacedNestedField(source.Payload.Value, ReplaceIntermediateUDTAndReturn())",
	))
	if err != nil {
		t.Fatalf("invoke after replacing intermediate UDT: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from replacement value 7 plus 6", got, numberErr)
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
