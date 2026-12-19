package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/byref_nested_duplicate_alias_test.go
// Re-forwarding aliased ByRef parameters through another procedure must not
// split the original caller location into independent parameter temporaries.
func TestDuplicateByRefAliasesSurviveNestedProcedureForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedByRefAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementFirst", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "left = left + 1"),
			procedure("IncrementSecond", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "right = right + 10"),
			procedure("ForwardAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "IncrementFirst first, second\nIncrementSecond first, second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatalf("declare caller variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAliases value, value")); err != nil {
		t.Fatalf("forward aliased ByRef parameters: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatalf("read caller variable: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("caller value = %v (%v), want 12 after nested alias writes", got, numberErr)
	}
}

// Source: internal/interpreter/byref_nested_udt_array_element_field_refresh_test.go
// Refresh must compose across both proxy layers: a UDT array element and a
// dynamic-array field nested inside that element. A later argument Erases the
// field after the first argument has already captured its ByRef location.
func TestByRefNestedUDTArrayElementFieldRefreshesAfterLaterArgumentErasesIt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "ArrayRecord"}
	module := &ast.Module{
		Name: "ByRefNestedUDTArrayElementFieldRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ArrayRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items",
					Type: longType,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records",
				Type: containerType,
				IsArray: true,
				// Dynamic array: the scenario sizes it with ReDim.
				Dimensions: []*ast.ArrayBound{{}},
			}}},
			procedure("EraseNestedFieldAndReturn", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "values",
				Type: longType,
				Passing: ast.ByRef,
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}, longType, "Erase values\nEraseNestedFieldAndReturn = 7"),
			procedure("RebuildNestedFieldAsTwoDimensional", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "target",
					Type: longType,
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}, {}},
				},
				{Name: "trigger", Type: longType, Passing: ast.ByVal},
			}, nil, "ReDim target(0 To 1, 0 To 1)\ntarget(1, 1) = trigger * 6"),
			procedure("RunNestedScenario", ast.FunctionProcedure, nil, longType,
				"ReDim records(0 To 0)\n"+
					"ReDim records(0).Items(0 To 3)\n"+
					"records(0).Items(3) = 99\n"+
					"RebuildNestedFieldAsTwoDimensional records(0).Items, EraseNestedFieldAndReturn(records(0).Items)\n"+
					"RunNestedScenario = records(0).Items(1, 1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunNestedScenario()"))
	if err != nil {
		t.Fatalf("run nested UDT-array-element field refresh scenario: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunNestedScenario() = %v (%v), want 42 after nested field rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/byref_nested_udt_parent_replacement_test.go
// Duplicate ByRef l-values into a nested UDT must remain aliases to the
// caller's storage path when a later argument replaces the intermediate field.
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
				{Name: "alias", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + 1\nalias = alias + amount\nAddToReplacedNestedField = alias"),
			procedure("ReplaceIntermediateUDTAndReturn", ast.FunctionProcedure, nil, longType,
				"source.Payload = replacement\nReplaceIntermediateUDTAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := func(value int32) runtime.Variant {
		return runtime.UserDefinedValueWithIdentity(
			"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
			map[string]runtime.Variant{"Value": runtime.Long(int32(value))},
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

	// `source` is module-scoped, so the call must be evaluated with the module
	// as the active scope rather than from the root context.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	got, err := ctx.Evaluate(parseExpressionForContext(
		"AddToReplacedNestedField(source.Payload.Value, source.Payload.Value, ReplaceIntermediateUDTAndReturn())",
	))
	if err != nil {
		t.Fatalf("invoke after replacing intermediate UDT: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 14 {
		t.Fatalf("result = %v (%v), want 14 after the first alias increments 7 to 8 and the second alias adds 6", got, numberErr)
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
	if number, numberErr := value.Int64(); numberErr != nil || number != 14 {
		t.Fatalf("source.Payload.Value = %v (%v), want 14 after both aliased ByRef writes", value, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/byref_nested_udt_scalar_refresh_order_test.go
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
