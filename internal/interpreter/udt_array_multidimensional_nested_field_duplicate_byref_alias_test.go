package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Multidimensional indexing must not detach a nested UDT field from the
// array's backing storage when the same field is supplied to multiple ByRef
// parameters and forwarded through another procedure.
func TestDuplicateNestedUDTMultidimensionalArrayFieldByRefAliasesSurviveForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "ContainerRecord"}
	module := &ast.Module{
		Name: "DuplicateNestedUDTMultidimensionalArrayAliases",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: containerType, IsArray: true,
				Dimensions: []*ast.ArrayBound{
					{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("1")},
					{Lower: parseExpressionForContext("-1"), Upper: parseExpressionForContext("0")},
				},
			}}},
			procedure("MutateMultidimensionalAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
			procedure("ForwardMultidimensionalAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateMultidimensionalAliases left, right"),
			procedure("ForwardOuterMultidimensionalAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "outerLeft", Type: longType, Passing: ast.ByRef},
				{Name: "outerRight", Type: longType, Passing: ast.ByRef},
			}, nil, "ForwardMultidimensionalAliases outerLeft, outerRight"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(2)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{
		{Lower: 1, Upper: 1},
		{Lower: -1, Upper: 0},
	}, container)
	if err != nil {
		t.Fatalf("create multidimensional UDT array: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	arrayCell, err := state.variables.findVariable("records")
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayCell.assignValue(array, ast.LetAssignment); err != nil {
		t.Fatalf("assign UDT array: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ForwardOuterMultidimensionalAliases records(1, 0).Payload.Value, records(1, 0).Payload.Value",
	)); err != nil {
		t.Fatalf("forward duplicate nested multidimensional UDT array-field aliases: %v", err)
	}

	storedArray, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedContainer, err := storedArray.ArrayAt([]int64{1, 0})
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedContainer.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("records(1, 0).Payload.Value = %v, %v; want 6 after both aliases observe each other's writes", value, valueErr)
	}
}
