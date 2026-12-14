package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestUDTArrayFieldAssignmentRejectsForeignNestedIdentityAtomically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFieldIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Leaf", Type: udtType("LeafRecord")},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: udtType("ItemRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: udtType("ContainerRecord")},
				{Name: "sourceItems", Type: udtType("ItemRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", "{FOREIGN-PROJECT}.leafrecord",
		map[string]runtime.Variant{"Value": runtime.Long(17)},
	)
	item := runtime.UserDefinedValueWithIdentity(
		"ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Leaf": leaf},
	)
	foreignArray, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}}, item,
	)
	if err != nil {
		t.Fatalf("construct foreign nested UDT array: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("sourceItems")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an unsafe legacy/host boundary that bypasses the typed
	// assignment cell; the receiving UDT field must still validate the graph.
	sourceCell.value = foreignArray.Clone()

	err = ctx.ExecuteModule(module.Name, parseStatementsForContext("target.Items = sourceItems"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("whole UDT array field assignment error = %v, want ErrUDTTypeMismatch", err)
	}

	target, err := state.variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	items, err := target.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := items.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 0 {
		t.Fatalf("failed assignment allocated target.Items with bounds %v", bounds)
	}
	defaultItem, err := items.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	defaultIdentity, err := defaultItem.UserDefinedTypeIdentity()
	if err != nil || defaultIdentity != ctx.userTypeIdentity("ItemRecord") {
		t.Fatalf("target.Items default identity = %q, %v; want %q", defaultIdentity, err, ctx.userTypeIdentity("ItemRecord"))
	}
}

func TestUDTArrayFieldAssignmentAcceptsMatchingNestedIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFieldValidIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Leaf", Type: udtType("LeafRecord")},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: udtType("ItemRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: udtType("ContainerRecord")},
				{Name: "sourceItems", Type: udtType("ItemRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(23)},
	)
	item := runtime.UserDefinedValueWithIdentity(
		"ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Leaf": leaf},
	)
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, item)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("sourceItems")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(items, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("target.Items = sourceItems")); err != nil {
		t.Fatalf("assign matching UDT array field: %v", err)
	}
	target, err := state.variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := target.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	value, err := stored.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	leafValue, err := value.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	leafIdentity, err := leafValue.UserDefinedTypeIdentity()
	if err != nil || leafIdentity != ctx.userTypeIdentity("LeafRecord") {
		t.Fatalf("stored nested identity = %q, %v", leafIdentity, err)
	}
	leafNumber, err := leafValue.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := leafNumber.Int64(); err != nil || got != 23 {
		t.Fatalf("stored nested value = %d, %v; want 23", got, err)
	}
}


func TestByRefUDTArrayFieldPreservesNestedIdentityAndWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFieldByRefIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Leaf", Type: udtType("LeafRecord")},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: udtType("ItemRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: udtType("ContainerRecord")},
			}},
			procedure("UpdateItems", ast.SubProcedure, []*ast.Parameter{{
				Name: "items", Passing: ast.ByRef, Type: udtType("ItemRecord"),
				IsArray: true, Dimensions: []*ast.ArrayBound{{}},
			}}, nil, "items(0).Leaf.Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(`
ReDim target.Items(0 To 0)
target.Items(0).Leaf.Value = 11
UpdateItems target.Items
`)); err != nil {
		t.Fatalf("pass nested UDT array field ByRef: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	target, err := state.variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	items, err := target.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	item, err := items.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := item.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := leaf.UserDefinedTypeIdentity()
	if err != nil || identity != ctx.userTypeIdentity("LeafRecord") {
		t.Fatalf("ByRef writeback nested identity = %q, %v; want %q", identity, err, ctx.userTypeIdentity("LeafRecord"))
	}
	value, err := leaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 99 {
		t.Fatalf("ByRef writeback nested value = %d, %v; want 99", got, err)
	}
}

// Rejection must preserve an already allocated destination array, not merely
// leave an unallocated field untouched.
func TestUDTArrayFieldAssignmentRejectsForeignNestedIdentityWithoutReplacingExistingArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFieldIdentityPreserveExisting",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Leaf", Type: udtType("LeafRecord")}}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{{Name: "Items", Type: udtType("ItemRecord"), IsArray: true}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: udtType("ContainerRecord")},
				{Name: "sourceItems", Type: udtType("ItemRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim target.Items(2 To 2)\ntarget.Items(2).Leaf.Value = 314")); err != nil {
		t.Fatalf("initialize existing destination array: %v", err)
	}

	foreignLeaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", "{FOREIGN-PROJECT}.leafrecord",
		map[string]runtime.Variant{"Value": runtime.Long(17)},
	)
	item := runtime.UserDefinedValueWithIdentity(
		"ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Leaf": foreignLeaf},
	)
	foreignArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, item)
	if err != nil {
		t.Fatalf("construct foreign nested UDT array: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("sourceItems")
	if err != nil {
		t.Fatal(err)
	}
	// Model a legacy/host value that bypassed source-cell type validation.
	sourceCell.value = foreignArray.Clone()

	err = ctx.ExecuteModule(module.Name, parseStatementsForContext("target.Items = sourceItems"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("whole UDT array field assignment = %v, want ErrUDTTypeMismatch", err)
	}

	target, err := state.variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := target.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := stored.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0].Lower != 2 || bounds[0].Upper != 2 {
		t.Fatalf("failed assignment changed destination bounds: got %v, want [{2 2}]", bounds)
	}
	retained, err := stored.ArrayAt([]int64{2})
	if err != nil {
		t.Fatalf("read retained destination element: %v", err)
	}
	leaf, err := retained.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	value, err := leaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 314 {
		t.Fatalf("failed assignment changed retained nested value = %v, %v; want 314", value, valueErr)
	}
}

// A Property Get returning a Variant-wrapped UDT array must pass through the
// same nested declaration-identity validation as a direct array assignment.
func TestUDTArrayFieldPropertyGetRejectsForeignNestedIdentityWithoutMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "UDTArrayPropertyGetIdentityHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValues", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Values", ReturnType: variantType, Body: parseStatementsForContext("Values = mValues")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Values", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mValues = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register Property Get holder: %v", err)
	}
	module := &ast.Module{
		Name: "UDTArrayPropertyGetIdentityTarget",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Leaf", Type: udtType("LeafRecord")}}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{{Name: "Items", Type: udtType("ItemRecord"), IsArray: true}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "target", Type: udtType("ContainerRecord")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register target UDT module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim target.Items(3 To 3)\ntarget.Items(3).Leaf.Value = 271")); err != nil {
		t.Fatalf("initialize destination: %v", err)
	}

	foreignLeaf := runtime.UserDefinedValueWithIdentity("LeafRecord", "{FOREIGN-PROJECT}.leafrecord", map[string]runtime.Variant{"Value": runtime.Long(19)})
	item := runtime.UserDefinedValueWithIdentity("ItemRecord", ctx.userTypeIdentity("ItemRecord"), map[string]runtime.Variant{"Leaf": foreignLeaf})
	foreignArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, item)
	if err != nil {
		t.Fatalf("construct foreign nested array: %v", err)
	}
	if err := ctx.DeclareVariable("incoming", foreignArray); err != nil {
		t.Fatalf("declare incoming Variant array: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New UDTArrayPropertyGetIdentityHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Values = incoming")); err != nil {
		t.Fatalf("store incoming array in Variant property: %v", err)
	}

	err = ctx.ExecuteModule(module.Name, parseStatementsForContext("target.Items = holder.Values"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign Property Get array to typed UDT field = %v, want ErrUDTTypeMismatch", err)
	}
	target, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := target.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := stored.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0].Lower != 3 || bounds[0].Upper != 3 {
		t.Fatalf("failed Property Get assignment changed destination bounds: %v", bounds)
	}
	retained, err := stored.ArrayAt([]int64{3})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := retained.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	value, err := leaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 271 {
		t.Fatalf("failed Property Get assignment changed retained nested value = %v, %v; want 271", value, valueErr)
	}
}

// A rejected Property Get array assignment must release the getter's temporary
// object-reference graph while leaving the source property's graph usable.
func TestUDTArrayFieldPropertyGetRejectedAssignmentBalancesNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "UDTArrayPropertyGetOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValues", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Values", ReturnType: variantType, Body: parseStatementsForContext("Values = mValues")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Values", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mValues = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	module := &ast.Module{
		Name: "UDTArrayPropertyGetOwnershipTarget",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{udtField("Value", "Long"), {Name: "Child", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Leaf", Type: udtType("LeafRecord")}}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{{Name: "Items", Type: udtType("ItemRecord"), IsArray: true}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "target", Type: udtType("ContainerRecord")}, {Name: "continued", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register target module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim target.Items(4 To 4)\ntarget.Items(4).Leaf.Value = 808")); err != nil {
		t.Fatalf("initialize destination: %v", err)
	}

	objectState := &environmentOwnedObjectState{}
	foreignLeaf := runtime.UserDefinedValueWithIdentity("LeafRecord", "{FOREIGN-PROJECT}.leafrecord", map[string]runtime.Variant{
		"Value": runtime.Long(29),
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: objectState}),
	})
	item := runtime.UserDefinedValueWithIdentity("ItemRecord", ctx.userTypeIdentity("ItemRecord"), map[string]runtime.Variant{"Leaf": foreignLeaf})
	incomingArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, item)
	if err != nil {
		t.Fatalf("construct object-bearing foreign array: %v", err)
	}
	if err := ctx.DeclareVariable("incoming", incomingArray); err != nil {
		t.Fatalf("declare incoming Variant array: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New UDTArrayPropertyGetOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Values = incoming")); err != nil {
		t.Fatalf("store incoming array: %v", err)
	}

	clonesBefore, releasesBefore := objectState.clones, objectState.releases
	err = ctx.ExecuteModule(module.Name, parseStatementsForContext("On Error Resume Next\ntarget.Items = holder.Values\ncontinued = 1"))
	if err != nil {
		t.Fatalf("Resume Next should handle rejected Property Get assignment: %v", err)
	}
	continued, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("continued")
	if err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	}
	if got, valueErr := continued.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("continuation marker = %v, %v; want 1", continued, valueErr)
	}
	errNumber, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number after rejected assignment: %v", err)
	}
	if number, numberErr := errNumber.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("Err.Number after rejected assignment = %v, %v; want nonzero", errNumber, numberErr)
	}
	if gotClones, gotReleases := objectState.clones-clonesBefore, objectState.releases-releasesBefore; gotClones != gotReleases {
		t.Fatalf("rejected getter left temporary object references unbalanced: AddRef delta=%d Release delta=%d", gotClones, gotReleases)
	}

	// The source property's stored graph must remain usable after the rejected
	// assignment has cleaned up the getter result.
	returned, err := ctx.Evaluate(parseExpressionForContext("holder.Values"))
	if err != nil {
		t.Fatalf("read source property after rejection: %v", err)
	}
	returnedItem, err := returned.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read returned array item: %v", err)
	}
	leaf, err := returnedItem.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	child, err := leaf.Field("Child")
	if err != nil {
		t.Fatal(err)
	}
	object, err := child.Object()
	if err != nil {
		t.Fatalf("source property nested object became invalid: %v", err)
	}
	if owned, ok := object.(*environmentOwnedObject); !ok || owned.state != objectState {
		t.Fatalf("source property nested object = %T, want original owned object", object)
	}
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release subsequent getter result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if objectState.clones != objectState.releases {
		t.Fatalf("object references unbalanced after teardown: AddRef=%d Release=%d", objectState.clones, objectState.releases)
	}
}
