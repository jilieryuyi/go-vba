package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/udt_array_element_byval_snapshot_test.go
// Passing a complete UDT array element ByVal must isolate nested value-field
// writes from the array element stored by the caller.
func TestByValUDTArrayElementNestedMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leaf := runtime.UserDefinedValue("ArraySnapshotLeaf", map[string]runtime.Variant{
		"Value": runtime.Long(11),
	})
	record := runtime.UserDefinedValue("ArraySnapshotRecord", map[string]runtime.Variant{
		"Payload": leaf,
	})
	if err := ctx.DeclareVariable("records", runtime.Array([]runtime.Variant{record})); err != nil {
		t.Fatalf("declare records: %v", err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatalf("declare observed: %v", err)
	}

	module := &ast.Module{
		Name: "ByValUDTArrayElementNestedMutation",
		Declarations: []ast.Declaration{
			procedure("MutateArrayRecordSnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Passing: ast.ByVal},
			}, nil, "record.Payload.Value = record.Payload.Value + 100\nobserved = record.Payload.Value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateArrayRecordSnapshot records(0)")); err != nil {
		t.Fatalf("invoke ByVal UDT array-element mutator: %v", err)
	}

	values, err := ctx.Variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	callerRecord, err := values.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	callerPayload, err := callerRecord.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	callerValue, err := callerPayload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := callerValue.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("records(0).Payload.Value = %v, %v; want caller value 11 unchanged", callerValue, valueErr)
	}

	observed, err := ctx.Variables.Get("observed")
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 111 {
		t.Fatalf("observed = %v, %v; want callee-local snapshot value 111", observed, observedErr)
	}
}

// Source: internal/interpreter/udt_array_element_nested_field_mixed_passing_test.go
// A nested UDT field reached through an array element must retain its caller
// storage identity for duplicate ByRef arguments, while a ByVal field argument
// is an isolated scalar snapshot.
func TestUDTArrayElementNestedFieldMixedByRefAndByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leaf := runtime.UserDefinedValue("ArrayLeaf", map[string]runtime.Variant{
		"Value": runtime.Long(3),
	})
	record := runtime.UserDefinedValue("ArrayRecord", map[string]runtime.Variant{
		"Payload": leaf,
	})
	if err := ctx.DeclareVariable("records", runtime.Array([]runtime.Variant{record})); err != nil {
		t.Fatalf("declare records: %v", err)
	}
	if err := ctx.DeclareVariable("observedSnapshot", runtime.Long(0)); err != nil {
		t.Fatalf("declare observedSnapshot: %v", err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "UDTArrayElementNestedFieldMixedPassing",
		Declarations: []ast.Declaration{
			procedure("MutateArrayFieldAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "snapshot", Type: longType, Passing: ast.ByVal},
			}, nil, "first = first + 1\nsnapshot = snapshot + 100\nobservedSnapshot = snapshot\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"MutateArrayFieldAliases records(0).Payload.Value, records(0).Payload.Value, records(0).Payload.Value",
	)); err != nil {
		t.Fatalf("invoke mixed arguments from UDT array element: %v", err)
	}

	values, err := ctx.Variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	arrayRecord, err := values.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	arrayPayload, err := arrayRecord.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	arrayValue, err := arrayPayload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := arrayValue.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("records(0).Payload.Value = %v, %v; want 8 after duplicate ByRef writes", arrayValue, valueErr)
	}

	observed, err := ctx.Variables.Get("observedSnapshot")
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 103 {
		t.Fatalf("observedSnapshot = %v, %v; want isolated ByVal value 103", observed, observedErr)
	}
}

// Source: internal/interpreter/udt_array_field_identity_test.go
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

// Source: internal/interpreter/udt_array_multidimensional_distinct_nested_field_byref_test.go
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

// Source: internal/interpreter/udt_array_multidimensional_nested_field_duplicate_byref_alias_test.go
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

// Source: internal/interpreter/udt_array_multidimensional_nested_field_mixed_passing_test.go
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

// Source: internal/interpreter/udt_array_nested_field_duplicate_byref_alias_test.go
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
	array := runtime.Array([]runtime.Variant{container})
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
