package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A nested UDT field reached through a UDT array element must retain its
// caller-side storage identity when the same l-value is passed ByRef twice.
func TestDuplicateNestedUDTArrayFieldByRefAliasesSurviveForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "ContainerRecord"}
	module := &ast.Module{
		Name: "DuplicateNestedUDTArrayFieldAliases",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: containerType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("MutateNestedArrayAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
			procedure("ForwardNestedArrayAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateNestedArrayAliases left, right"),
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
	array, err := runtime.NewArrayWithBoundsAndDefault(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.UserDefinedValueWithIdentity("ContainerRecord", ctx.userTypeIdentity("ContainerRecord"), map[string]runtime.Variant{
			"Payload": runtime.UserDefinedValueWithIdentity("LeafRecord", ctx.userTypeIdentity("LeafRecord"), map[string]runtime.Variant{"Value": runtime.Long(0)}),
		}),
	)
	if err != nil {
		t.Fatalf("create UDT array: %v", err)
	}
	if err := array.SetArrayAt([]int64{0}, container); err != nil {
		t.Fatalf("initialize UDT array element: %v", err)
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
		"ForwardNestedArrayAliases records(0).Payload.Value, records(0).Payload.Value",
	)); err != nil {
		t.Fatalf("forward duplicate nested UDT array-field aliases: %v", err)
	}

	storedArray, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedContainer, err := storedArray.ArrayAt([]int64{0})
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
		t.Fatalf("records(0).Payload.Value = %v, %v; want 6 after both aliases observe each other's writes", value, valueErr)
	}
}
