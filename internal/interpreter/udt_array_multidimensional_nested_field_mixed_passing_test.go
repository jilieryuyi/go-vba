package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A nested UDT field reached through a multidimensional array element must
// retain its ByRef identity through forwarding, while a ByVal argument remains
// an isolated snapshot even when all three arguments originate at one l-value.
func TestMultidimensionalUDTArrayNestedFieldMixedByRefAndByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "ContainerRecord"}
	module := &ast.Module{
		Name: "MultidimensionalUDTArrayNestedFieldMixedPassing",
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
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "observedSnapshot", Type: longType,
			}}},
			procedure("MutateMultidimensionalNestedField", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "snapshot", Type: longType, Passing: ast.ByVal},
			}, nil, "first = first + 1\nsnapshot = snapshot + 100\nobservedSnapshot = snapshot\nsecond = first + second"),
			procedure("ForwardMultidimensionalNestedField", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
				{Name: "copy", Type: longType, Passing: ast.ByVal},
			}, nil, "MutateMultidimensionalNestedField left, right, copy"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(3)},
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

	call := "ForwardMultidimensionalNestedField records(1, -1).Payload.Value, records(1, -1).Payload.Value, records(1, -1).Payload.Value"
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(call)); err != nil {
		t.Fatalf("invoke mixed ByRef/ByVal forwarding: %v", err)
	}

	storedArray, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedContainer, err := storedArray.ArrayAt([]int64{1, -1})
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("records(1, -1).Payload.Value = %v, %v; want 8 after aliased ByRef writes", value, valueErr)
	}

	snapshot, err := ctx.Evaluate(parseExpressionForContext("observedSnapshot"))
	if err != nil {
		t.Fatal(err)
	}
	if got, snapshotErr := snapshot.Int64(); snapshotErr != nil || got != 103 {
		t.Fatalf("observedSnapshot = %v, %v; want isolated ByVal value 103", snapshot, snapshotErr)
	}
}
