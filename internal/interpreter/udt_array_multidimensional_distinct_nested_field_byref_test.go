package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Distinct nested fields in the same multidimensional UDT array must retain
// distinct ByRef storage identities while being forwarded through a call frame.
func TestDistinctNestedUDTMultidimensionalArrayFieldsRemainSeparateByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DistinctNestedUDTMultidimensionalArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "ContainerRecord"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{
					{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("1")},
					{Lower: parseExpressionForContext("-1"), Upper: parseExpressionForContext("0")},
				},
			}}},
			procedure("MutateDistinctFields", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = second + 10"),
			procedure("ForwardDistinctFields", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateDistinctFields left, right"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	makeContainer := func(initial int64) runtime.Variant {
		leaf := runtime.UserDefinedValueWithIdentity(
			"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
			map[string]runtime.Variant{"Value": runtime.Long(int32(initial))},
		)
		return runtime.UserDefinedValueWithIdentity(
			"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
			map[string]runtime.Variant{"Payload": leaf},
		)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{
		{Lower: 1, Upper: 1},
		{Lower: -1, Upper: 0},
	}, makeContainer(2))
	if err != nil {
		t.Fatalf("create multidimensional UDT array: %v", err)
	}
	if err := array.SetArrayAt([]int64{1, 0}, makeContainer(5)); err != nil {
		t.Fatalf("initialize second UDT array element: %v", err)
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
		"ForwardDistinctFields records(1, -1).Payload.Value, records(1, 0).Payload.Value",
	)); err != nil {
		t.Fatalf("forward distinct nested multidimensional UDT fields: %v", err)
	}

	storedArray, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		index []int64
		want  int64
	}{
		{[]int64{1, -1}, 3},
		{[]int64{1, 0}, 15},
	} {
		container, readErr := storedArray.ArrayAt(tc.index)
		if readErr != nil {
			t.Fatalf("read array element %v: %v", tc.index, readErr)
		}
		leaf, readErr := container.Field("Payload")
		if readErr != nil {
			t.Fatalf("read nested Payload at %v: %v", tc.index, readErr)
		}
		value, readErr := leaf.Field("Value")
		if readErr != nil {
			t.Fatalf("read nested Value at %v: %v", tc.index, readErr)
		}
		got, readErr := value.Int64()
		if readErr != nil || got != tc.want {
			t.Fatalf("records%v.Payload.Value = %d, %v; want %d", tc.index, got, readErr, tc.want)
		}
	}
}
