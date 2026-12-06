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


// A nested UDT field remains caller-owned when a Host panic unwinds a
// procedure that received the field through multiple ByRef frames.
func TestNestedUDTFieldByRefMutationSurvivesHostPanicUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicAfterUDTMutation", func([]runtime.Variant) (runtime.Variant, error) {
		panic("host panic after UDT ByRef mutation")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "LeafRecord"}
	module := &ast.Module{
		Name: "NestedUDTByRefPanicUnwind",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{{
				Name: "Value", Type: longType,
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "record", Type: leafType,
			}}},
			procedure("MutateUDTThenPanic", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Type: longType, Passing: ast.ByRef,
			}}, nil, "item = item + 5\nPanicAfterUDTMutation()"),
			procedure("ForwardUDTThenPanic", ast.SubProcedure, []*ast.Parameter{{
				Name: "target", Type: longType, Passing: ast.ByRef,
			}}, nil, "MutateUDTThenPanic target"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("record.Value = 2")); err != nil {
		t.Fatalf("initialize UDT field: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardUDTThenPanic record.Value"))
	}()
	if recovered != "host panic after UDT ByRef mutation" {
		t.Fatalf("recovered panic = %#v, want original Host panic", recovered)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
	record, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("record")
	if err != nil {
		t.Fatalf("read caller UDT after panic: %v", err)
	}
	value, err := record.Field("Value")
	if err != nil {
		t.Fatalf("read caller UDT field after panic: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("caller record.Value = %v, %v; want 7 (ByRef write committed before panic)", value, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after panic: %v", err)
	}
}
