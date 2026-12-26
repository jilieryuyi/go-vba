package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
	"strings"
	"github.com/jilieryuyi/go-vba/internal/project"
)

// ---- Consolidated from udt_array_test.go ----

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

	clonesBefore := objectState.clones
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
	if gotLive := objectState.clones; gotLive != clonesBefore {
		t.Fatalf("rejected getter changed live object ownership: before=%d after=%d; want unchanged", clonesBefore, gotLive)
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
	if err := runtime.CloseOwnedObjectReferences(returnedItem); err != nil {
		t.Fatalf("release returned UDT element snapshot: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release subsequent getter result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if objectState.clones != 0 {
		t.Fatalf("object references remain after teardown: outstanding=%d (Release calls=%d)", objectState.clones, objectState.releases)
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

	// ExecuteModule restores the root scope; observedSnapshot belongs to
	// the module's declared variable environment.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
	}()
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


// ---- Consolidated from udt_byval_test.go ----

// Source: internal/interpreter/udt_byval_nested_array_field_isolation_test.go
// A ByVal UDT snapshot must recursively isolate dynamic arrays nested inside
// another UDT. Scalar-only nested-field tests do not exercise array storage
// replacement and element mutation through the staged UDT copy.
func TestByValUDTParameterNestedArrayFieldMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "SnapshotArrayLeaf"}
	containerType := &ast.TypeReference{Name: "SnapshotArrayContainer"}
	module := &ast.Module{
		Name: "ByValUDTNestedArrayFieldIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "SnapshotArrayLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Values", Type: longType, IsArray: true},
			}},
			&ast.UserTypeDeclaration{Name: "SnapshotArrayContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: leafType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
				{Name: "observed", Type: longType},
			}},
			procedure("MutateNestedArraySnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: containerType, Passing: ast.ByVal},
			}, nil, "record.Payload.Values(0) = record.Payload.Values(0) + 100\nobserved = record.Payload.Values(0)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	values, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(0),
	)
	if err != nil {
		t.Fatalf("construct nested array: %v", err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil {
		t.Fatalf("initialize nested array: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"SnapshotArrayLeaf", ctx.userTypeIdentity("SnapshotArrayLeaf"),
		map[string]runtime.Variant{"Values": values},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"SnapshotArrayContainer", ctx.userTypeIdentity("SnapshotArrayContainer"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	sourceCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateNestedArraySnapshot source")); err != nil {
		t.Fatalf("invoke ByVal UDT mutator: %v", err)
	}

	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedArray, err := payload.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	storedElement, err := storedArray.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := storedElement.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("source.Payload.Values(0) = %v, %v; want caller value 7 unchanged", storedElement, valueErr)
	}

	observedCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("observed")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := observedCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 107 {
		t.Fatalf("observed = %v, %v; want callee-local snapshot value 107", observed, observedErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/udt_byval_nested_field_isolation_test.go
// ByVal UDT parameters must receive an independent value snapshot: mutating a
// nested field in the callee must not mutate the caller's UDT storage.
func TestByValUDTParameterNestedFieldMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "SnapshotContainer"}
	module := &ast.Module{
		Name: "ByValUDTNestedFieldIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "SnapshotLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "SnapshotContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "SnapshotLeaf"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
				{Name: "observed", Type: longType},
			}},
			procedure("MutateSnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: containerType, Passing: ast.ByVal},
			}, nil, "record.Payload.Value = record.Payload.Value + 100\nobserved = record.Payload.Value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"SnapshotLeaf", ctx.userTypeIdentity("SnapshotLeaf"),
		map[string]runtime.Variant{"Value": runtime.Long(7)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"SnapshotContainer", ctx.userTypeIdentity("SnapshotContainer"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateSnapshot source")); err != nil {
		t.Fatalf("invoke ByVal UDT mutator: %v", err)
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("source.Payload.Value = %v, %v; want caller value 7 unchanged", value, valueErr)
	}

	observedCell, err := state.variables.findVariable("observed")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := observedCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 107 {
		t.Fatalf("observed = %v, %v; want callee-local snapshot value 107", observed, observedErr)
	}
}

// Source: internal/interpreter/udt_byval_nested_typed_object_array_isolation_test.go
// A ByVal nested UDT snapshot must own an independent object-array container:
// replacing a local element with Nothing cannot clear the caller's element.
func TestByValNestedUDTTypedObjectArrayElementReplacementIsIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	className := "NestedArrayLeaseObject"
	classModule := &ast.Module{Name: className, Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register object class: %v", err)
	}

	objectType := &ast.TypeReference{Name: className, IsObject: true}
	recordType := &ast.TypeReference{Name: "ObjectArrayRecord"}
	module := &ast.Module{
		Name: "ByValNestedTypedObjectArrayIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ObjectArrayRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: objectType, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: recordType},
			}},
			procedure("ClearNestedObjectArrayElement", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: recordType, Passing: ast.ByVal},
			}, nil, "Set record.Items(0) = Nothing"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 0)\n"+
			"Set source.Items(0) = New "+className,
	)); err != nil {
		t.Fatalf("initialize nested object array: %v", err)
	}

	moduleState := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleState == nil || moduleState.variables == nil {
		t.Fatal("registered module variable environment is unavailable")
	}
	readCallerObject := func() (runtime.Variant, error) {
		source, sourceErr := moduleState.variables.Get("source")
		if sourceErr != nil {
			return runtime.Variant{}, sourceErr
		}
		items, fieldErr := source.Field("Items")
		if fieldErr != nil {
			return runtime.Variant{}, fieldErr
		}
		return items.ArrayAt([]int64{0})
	}
	before, err := readCallerObject()
	if err != nil {
		t.Fatalf("read caller object before ByVal call: %v", err)
	}
	if before.Kind() != runtime.ObjectKind {
		t.Fatalf("initial source.Items(0) kind = %s; want Object", before.Kind())
	}
	beforeObject, err := before.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := beforeObject.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != className {
		t.Fatalf("initial object type = %T; want %s", beforeObject, className)
	}
	if err := runtime.CloseOwnedObjectReferences(before); err != nil {
		t.Fatalf("release initial object snapshot: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ClearNestedObjectArrayElement source")); err != nil {
		t.Fatalf("invoke ByVal nested object-array mutator: %v", err)
	}
	after, err := readCallerObject()
	if err != nil {
		t.Fatalf("read caller object after ByVal call: %v", err)
	}
	if after.Kind() != runtime.ObjectKind {
		t.Fatalf("caller source.Items(0) kind = %s; want Object (ByVal replacement must remain local)", after.Kind())
	}
	afterObject, err := after.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := afterObject.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != className {
		t.Fatalf("caller object type after ByVal call = %T; want %s", afterObject, className)
	}
	if err := runtime.CloseOwnedObjectReferences(after); err != nil {
		t.Fatalf("release resulting object snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/udt_byval_object_identity_test.go
type udtByValHostCounter struct {
	calls int
}

func (c *udtByValHostCounter) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Increment") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	if len(arguments) != 0 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	c.calls++
	return runtime.Long(int32(c.calls)), nil
}

func TestByValVariantUDTClonesValuesButPreservesHostObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.UserDefinedValue("Payload", map[string]runtime.Variant{
		"Count": runtime.Long(3),
		"Ref":   runtime.ObjectValue(counter),
	})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{
		Name: "UDTByValObjectIdentity",
		Declarations: []ast.Declaration{
			procedure("TouchPayload", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "item.Count = item.Count + 1: item.Ref.Increment"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("TouchPayload(payload)")); err != nil {
		t.Fatalf("call ByVal Variant with UDT payload: %v", err)
	}

	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 3 {
		t.Fatalf("caller payload.Count = %d, want 3 (ByVal value copy)", n)
	}
	ref, err := got.Field("Ref")
	if err != nil {
		t.Fatal(err)
	}
	object, err := ref.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("caller UDT field no longer references the original host object")
	}
	if counter.calls != 1 {
		t.Fatalf("host object Increment calls = %d, want 1 (reference identity preserved)", counter.calls)
	}
}


func TestByValVariantUDTPreservesAliasedHostObjectFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.UserDefinedValue("Payload", map[string]runtime.Variant{
		"Left":  runtime.ObjectValue(counter),
		"Right": runtime.ObjectValue(counter),
		"Count": runtime.Long(4),
	})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "UDTByValAliasedHostObjects",
		Declarations: []ast.Declaration{
			procedure("TouchAliasedPayload", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "item.Left.Increment: item.Right.Increment: item.Count = 100"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("TouchAliasedPayload(payload)")); err != nil {
		t.Fatalf("call ByVal Variant with aliased host object fields: %v", err)
	}

	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"Left", "Right"} {
		value, fieldErr := got.Field(field)
		if fieldErr != nil {
			t.Fatalf("read caller field %s: %v", field, fieldErr)
		}
		object, objectErr := value.Object()
		if objectErr != nil {
			t.Fatalf("read caller object %s: %v", field, objectErr)
		}
		if object != counter {
			t.Fatalf("caller field %s lost original host object identity", field)
		}
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 4 {
		t.Fatalf("caller payload.Count = %d, want 4 (ByVal UDT value must be isolated)", n)
	}
	if counter.calls != 2 {
		t.Fatalf("shared host object Increment calls = %d, want 2 (alias identity must be preserved)", counter.calls)
	}
}

func TestByValVariantArrayIsolatedFromCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	values := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Long(10), runtime.Long(20)}, 0)
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByValVariantArrayIsolation",
		Declarations: []ast.Declaration{
			procedure("ChangeArray", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "items(0) = 99: items(1) = 88"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ChangeArray(values)")); err != nil {
		t.Fatalf("call ByVal Variant array parameter: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20} {
		value, err := got.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		number, err := value.Int64()
		if err != nil || number != want {
			t.Fatalf("caller values(%d) = %d, %v; want %d (ByVal isolation)", index, number, err, want)
		}
	}
}


func TestByValVariantArrayDeepCopiesNestedUDTAndPreservesHostObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(7),
		"Ref":   runtime.ObjectValue(counter),
	})
	values := runtime.ArrayWithLowerBound([]runtime.Variant{record}, 0)
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByValVariantArrayNestedUDT",
		Declarations: []ast.Declaration{
			procedure("ChangeNestedRecord", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "items(0).Count = 99: items(0).Ref.Increment"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ChangeNestedRecord(values)")); err != nil {
		t.Fatalf("call ByVal Variant array with nested UDT: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	callerRecord, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := callerRecord.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, numberErr := count.Int64(); numberErr != nil || n != 7 {
		t.Fatalf("caller values(0).Count = %v, %v; want 7 (nested UDT value isolation)", count, numberErr)
	}
	ref, err := callerRecord.Field("Ref")
	if err != nil {
		t.Fatal(err)
	}
	object, err := ref.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("nested UDT copy changed the host object reference identity")
	}
	if counter.calls != 1 {
		t.Fatalf("nested UDT host object calls = %d, want 1", counter.calls)
	}
}


func TestByRefVariantArrayForwardsNestedUDTMutationAcrossProcedureFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	values := runtime.Array([]runtime.Variant{
		runtime.UserDefinedValue("Record", map[string]runtime.Variant{
			"Count": runtime.Long(5),
		}),
	})
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	variantByRef := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Passing: ast.ByRef,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		}
	}
	module := &ast.Module{
		Name: "ByRefVariantArrayNestedUDTForwarding",
		Declarations: []ast.Declaration{
			procedure("MutateNestedRecord", ast.SubProcedure,
				[]*ast.Parameter{variantByRef("items")}, nil,
				"items(0).Count = items(0).Count + 10"),
			procedure("ForwardNestedRecord", ast.SubProcedure,
				[]*ast.Parameter{variantByRef("items")}, nil,
				"MutateNestedRecord items"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardNestedRecord(values)")); err != nil {
		t.Fatalf("forward ByRef Variant array through two procedure frames: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	record, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := count.Int64(); numberErr != nil || number != 15 {
		t.Fatalf("caller values(0).Count = %v, %v; want 15 after nested ByRef forwarding", count, numberErr)
	}
}


func TestByRefUDTFieldInsideVariantArrayElementWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	values := runtime.Array([]runtime.Variant{
		runtime.UserDefinedValue("Record", map[string]runtime.Variant{
			"Count": runtime.Long(12),
		}),
	})
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByRefUDTFieldInsideVariantArray",
		Declarations: []ast.Declaration{
			procedure("IncrementField", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "value", Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Long"},
				}}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("IncrementField values(0).Count")); err != nil {
		t.Fatalf("pass nested UDT field as ByRef argument: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	record, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := count.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("caller values(0).Count = %v, %v; want 13 after ByRef field write-back", count, numberErr)
	}
}


// ---- Consolidated from udt_cross_module_identity_test.go ----

func TestCrossModulePrivateUDTByValAndByRefParametersRejectSameNamedForeignType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{
		Name: "CallerModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
		},
	}
	second := &ast.Module{
		Name: "CalleeModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("AcceptByVal", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("Record")}}, nil, ""),
			procedure("AcceptByRef", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("Record")}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatal(err)
	}

	for _, call := range []string{"CalleeModule.AcceptByVal(item)", "CalleeModule.AcceptByRef(item)"} {
		if err := ctx.ExecuteModule("CallerModule", parseStatementsForContext(call)); err == nil {
			t.Errorf("%s accepted a same-named UDT from a different Private declaration", call)
		}
	}
}

func TestCrossModulePrivateUDTFunctionReturnCannotAssignToSameNamedCallerType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "ReturnCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "target", Type: udtType("Record")}}},
		},
	}
	callee := &ast.Module{
		Name: "ReturnCallee",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Label", "String")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: udtType("Record")}}},
			procedure("BuildRecord", ast.FunctionProcedure, nil, udtType("Record"), "BuildRecord = source"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("ReturnCaller", parseStatementsForContext("target = ReturnCallee.BuildRecord()")); err == nil {
		t.Fatal("same-named Private UDT Function result must not assign across module declarations")
	}
}

func TestCrossModulePublicUDTByValParameterAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "PublicByValTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("SharedRecord")}}},
		},
	}
	consumer := &ast.Module{
		Name: "PublicByValConsumer",
		Declarations: []ast.Declaration{
			procedure("IncrementCopy", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("SharedRecord")}}, nil,
				"value.Value = value.Value + 1"),
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("PublicByValTypes", parseStatementsForContext("item.Value = 8: PublicByValConsumer.IncrementCopy(item)")); err != nil {
		t.Fatalf("Public UDT ByVal call should share declaration identity: %v", err)
	}
	item, err := ctx.modules["publicbyvaltypes"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	value, err := item.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 8 {
		t.Fatalf("ByVal mutation leaked into caller: item.Value = %d, want 8", got)
	}
}

func TestCrossModulePublicUDTByRefParameterAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "PublicTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("SharedRecord")}}},
		},
	}
	consumer := &ast.Module{
		Name: "Consumer",
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("SharedRecord")}}, nil,
				"value.Value = value.Value + 1"),
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("PublicTypes", parseStatementsForContext("item.Value = 4: Consumer.Increment(item)")); err != nil {
		t.Fatalf("Public UDT ByRef call should share declaration identity: %v", err)
	}
	item, err := ctx.modules["publictypes"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	value, err := item.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 5 {
		t.Fatalf("item.Value = %d, want 5", got)
	}
}

func TestCrossModulePrivateUDTVariantFunctionReturnCannotAssignToSameNamedCallerType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "VariantReturnCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: udtType("Record"),
			}}},
		},
	}
	callee := &ast.Module{
		Name: "VariantReturnCallee",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{
				udtField("Label", "String"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("Record"),
			}}},
			procedure("BuildVariantRecord", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildVariantRecord = source"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"target = VariantReturnCallee.BuildVariantRecord()",
	))
	if err == nil {
		t.Fatal("Variant Function result containing a foreign same-named Private UDT must not assign to caller's UDT")
	}
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assignment error = %v, want ErrUDTTypeMismatch", err)
	}
}


// A Variant result may carry an array whose elements are UDT values. The
// Variant return type must not erase the element declaration identity before
// the receiving module applies its own strongly typed array constraint.
func TestCrossModulePrivateUDTVariantArrayFunctionReturnRejectsSameNamedForeignElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "VariantArrayCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	callee := &ast.Module{
		Name: "VariantArrayCallee",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Label", "String")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("Record"), IsArray: true,
			}}},
			procedure("BuildRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildRecords = source"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatalf("register callee: %v", err)
	}
	if err := ctx.ExecuteModule(callee.Name, parseStatementsForContext(
		"ReDim source(0 To 0)\nsource(0).Label = \"foreign\"",
	)); err != nil {
		t.Fatalf("initialize callee array: %v", err)
	}

	if err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"ReDim target(5 To 5)\ntarget(5).Value = 17",
	)); err != nil {
		t.Fatalf("initialize destination array: %v", err)
	}
	err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"target = VariantArrayCallee.BuildRecords()",
	))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign Variant-returned foreign UDT array = %v, want ErrUDTTypeMismatch", err)
	}
	targetCell, err := ctx.modules[normalizeIdentifier(caller.Name)].variables.findVariable("target")
	if err != nil {
		t.Fatal(err)
	}
	target, err := targetCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if target.Kind() != runtime.ArrayKind || !target.IsArrayAllocated() {
		t.Fatalf("failed foreign-array assignment changed destination allocation: kind=%s allocated=%v", target.Kind(), target.IsArrayAllocated())
	}
	preserved, err := target.ArrayAt([]int64{5})
	if err != nil {
		t.Fatalf("destination array lost original bounds: %v", err)
	}
	preservedValue, err := preserved.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := preservedValue.Int64(); got != 17 {
		t.Fatalf("failed foreign-array assignment changed destination element: got %d, want 17", got)
	}
}


// Property Get must preserve the declaration identity of UDT array elements
// even when the property itself is declared As Variant.
func TestCrossModulePrivateUDTVariantPropertyGetArrayRejectsSameNamedForeignElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "VariantPropertyArrayCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	source := &ast.Module{
		Name: "VariantPropertyArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Label", "String")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	provider := &ast.Module{
		Name: "VariantPropertyArrayProvider",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mRecords", Type: &ast.TypeReference{Name: "Variant"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Items",
				ReturnType: &ast.TypeReference{Name: "Variant"},
				Body: parseStatementsForContext("Items = mRecords"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("mRecords = newItems"),
			},
		},
	}
	for _, module := range []*ast.Module{caller, source} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module %s: %v", module.Name, err)
		}
	}
	if err := ctx.RegisterClassModule(provider); err != nil {
		t.Fatalf("register Property Get provider: %v", err)
	}
	if err := ctx.ExecuteModule(source.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\nrecords(0).Label = \"foreign\"",
	)); err != nil {
		t.Fatalf("initialize source UDT array: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New VariantPropertyArrayProvider"))
	if err != nil {
		t.Fatalf("create property provider: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare property provider: %v", err)
	}
	// The source array belongs to the source module's scope. Execute the
	// Property Let there so the unqualified module variable resolves correctly.
	if err := ctx.ExecuteModule(source.Name, parseStatementsForContext("holder.Items = records")); err != nil {
		t.Fatalf("store source array in Variant property: %v", err)
	}

	if err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"ReDim target(7 To 7)\ntarget(7).Value = 23",
	)); err != nil {
		t.Fatalf("initialize Property Get destination array: %v", err)
	}
	err = ctx.ExecuteModule(caller.Name, parseStatementsForContext("target = holder.Items"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign Variant Property Get foreign UDT array = %v, want ErrUDTTypeMismatch", err)
	}
	targetCell, err := ctx.modules[normalizeIdentifier(caller.Name)].variables.findVariable("target")
	if err != nil {
		t.Fatal(err)
	}
	target, err := targetCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if target.Kind() != runtime.ArrayKind || !target.IsArrayAllocated() {
		t.Fatalf("failed Property Get assignment changed destination allocation: kind=%s allocated=%v", target.Kind(), target.IsArrayAllocated())
	}
	preserved, err := target.ArrayAt([]int64{7})
	if err != nil {
		t.Fatalf("Property Get assignment changed destination bounds: %v", err)
	}
	preservedValue, err := preserved.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := preservedValue.Int64(); got != 23 {
		t.Fatalf("failed Property Get assignment changed destination element: got %d, want 23", got)
	}
}


// A Variant return must not reject an array when both modules resolve the
// element type to the same public UDT declaration.
func TestCrossModulePublicUDTVariantArrayFunctionReturnAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "SharedVariantArrayProvider",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: udtType("SharedRecord"), IsArray: true},
			}},
			procedure("BuildSharedRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildSharedRecords = source"),
		},
	}
	consumer := &ast.Module{
		Name: "SharedVariantArrayConsumer",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: udtType("SharedRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatalf("register provider: %v", err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatalf("register consumer: %v", err)
	}
	if err := ctx.ExecuteModule(provider.Name, parseStatementsForContext(
		"ReDim source(2 To 2)\nsource(2).Value = 42",
	)); err != nil {
		t.Fatalf("initialize shared UDT array: %v", err)
	}
	if err := ctx.ExecuteModule(consumer.Name, parseStatementsForContext(
		"target = SharedVariantArrayProvider.BuildSharedRecords()",
	)); err != nil {
		t.Fatalf("assign shared public UDT array through Variant return: %v", err)
	}
	target, err := ctx.modules[normalizeIdentifier(consumer.Name)].variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	if !target.IsArrayAllocated() {
		t.Fatal("target array should be allocated after successful assignment")
	}
	value, err := target.ArrayAt([]int64{2})
	if err != nil {
		t.Fatalf("read copied element at preserved lower bound: %v", err)
	}
	field, err := value.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := field.Int64(); got != 42 {
		t.Fatalf("copied Value = %d, want 42", got)
	}
}


// ---- Consolidated from udt_declaration_identity_test.go ----

func TestRegisterModuleAssignsDistinctIdentitiesToSameNamedPrivateUDTs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	modules := []*ast.Module{
		{
			Name: "FirstModule",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
			},
		},
		{
			Name: "SecondModule",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
			},
		},
	}
	for _, module := range modules {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register %s: %v", module.Name, err)
		}
	}

	first, err := ctx.modules["firstmodule"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.modules["secondmodule"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	firstIdentity, err := first.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	secondIdentity, err := second.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if firstIdentity == secondIdentity {
		t.Fatalf("same-named Private UDT declarations share identity %q", firstIdentity)
	}
	if firstIdentity != "firstmodule.record" || secondIdentity != "secondmodule.record" {
		t.Fatalf("unexpected declaration identities: %q and %q", firstIdentity, secondIdentity)
	}
}

func TestPublicUDTIdentityBelongsToDeclaringModule(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	declaration := &ast.UserTypeDeclaration{
		Name:   "SharedRecord",
		Access: ast.PublicAccess,
		Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
	}
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TypesModule",
		Declarations: []ast.Declaration{
			declaration,
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: udtType("SharedRecord")}}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterModule(&ast.Module{
		Name: "ConsumerModule",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "copy", Type: udtType("SharedRecord")}}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	source, err := ctx.modules["typesmodule"].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	copy, err := ctx.modules["consumermodule"].variables.Get("copy")
	if err != nil {
		t.Fatal(err)
	}
	sourceIdentity, _ := source.UserDefinedTypeIdentity()
	copyIdentity, _ := copy.UserDefinedTypeIdentity()
	if sourceIdentity != "typesmodule.sharedrecord" || copyIdentity != sourceIdentity {
		t.Fatalf("Public UDT identities = %q and %q; both must belong to TypesModule", sourceIdentity, copyIdentity)
	}
}

func TestSameNamedUDTsInDifferentProjectsHaveDistinctRuntimeIdentities(t *testing.T) {
	newProjectContext := func(guid string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		model, err := project.New("SharedProject")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Common",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{
					Name: "Record", Access: ast.PrivateAccess,
					Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
				},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		value, err := ctx.modules["common"].variables.Get("item")
		if err != nil {
			t.Fatal(err)
		}
		return ctx, value
	}

	first, firstValue := newProjectContext("{PROJECT-A}")
	second, secondValue := newProjectContext("{PROJECT-B}")
	firstIdentity, _ := firstValue.UserDefinedTypeIdentity()
	secondIdentity, _ := secondValue.UserDefinedTypeIdentity()
	if firstIdentity == secondIdentity {
		t.Fatalf("same-named UDTs in separate projects share identity %q", firstIdentity)
	}
	if firstIdentity != "guid:{project-a}.common.record" || secondIdentity != "guid:{project-b}.common.record" {
		t.Fatalf("project-scoped UDT identities = %q and %q", firstIdentity, secondIdentity)
	}
	if err := first.SetProjectIdentity("guid:changed"); !errors.Is(err, ErrProjectIdentityImmutable) {
		t.Fatalf("changing project identity after registration = %v, want ErrProjectIdentityImmutable", err)
	}
	if err := second.SetProjectIdentity("guid:changed"); !errors.Is(err, ErrProjectIdentityImmutable) {
		t.Fatalf("changing second project identity after registration = %v, want ErrProjectIdentityImmutable", err)
	}
}


func TestRegisterVBAUDTLayoutRejectsDeclaredFieldTypeMismatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "Types",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{udtField("Count", "Long")},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Double and Long happen to occupy the same number of bytes in this
	// codec, but they are not interchangeable VBA field declarations.
	wrong, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Count", Kind: runtime.DoubleKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(wrong); err == nil {
		t.Fatal("expected a same-width but different declared field type to be rejected")
	}

	correct, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Count", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(correct); err != nil {
		t.Fatalf("register matching layout: %v", err)
	}
}

func TestRegisterVBAUDTLayoutRejectsArrayShapeMismatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "ArrayTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{{
					Name: "Values", Type: udtType("Long"), IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Values", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err == nil {
		t.Fatal("expected scalar layout for declared array field to be rejected")
	}
}


func TestSameNamedUDTArrayElementsRejectValuesFromDifferentProjects(t *testing.T) {
	newContext := func(t *testing.T, guid string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		model, err := project.New("SharedProject")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Common",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "item", Type: udtType("Record")},
					{Name: "items", Type: udtType("Record"), IsArray: true},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		if err := ctx.ExecuteModule("Common", parseStatementsForContext("item.Value = 17: ReDim items(0 To 0): items(0) = item")); err != nil {
			t.Fatal(err)
		}
		value, err := ctx.modules["common"].variables.Get("item")
		if err != nil {
			t.Fatal(err)
		}
		return ctx, value
	}
	first, firstValue := newContext(t, "{ARRAY-UDT-PROJECT-A}")
	_, secondValue := newContext(t, "{ARRAY-UDT-PROJECT-B}")
	// ExecuteModule restores the root environment on return. Resolve this
	// module-level array element under its owning module scope explicitly.
	previousVariables, previousModule := first.Variables, first.currentModule
	first.Variables = first.modules[normalizeIdentifier("Common")].variables
	first.currentModule = first.modules[normalizeIdentifier("Common")]
	defer func() {
		first.Variables, first.currentModule = previousVariables, previousModule
	}()
	element, err := first.resolveLValue(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if err := element.assignValue(firstValue, ast.LetAssignment); err != nil {
		t.Fatalf("assign same-project UDT array element: %v", err)
	}
	if err := element.assignValue(secondValue, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign same-named foreign-project UDT array element = %v, want ErrUDTTypeMismatch", err)
	}
	stored, err := first.modules["common"].variables.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	arrayElement, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := arrayElement.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity, _ := firstValue.UserDefinedTypeIdentity()
	if identity != wantIdentity {
		t.Fatalf("stored UDT array element identity = %q, want %q", identity, wantIdentity)
	}
}

func TestUDTArrayFieldBulkAssignmentRejectsForeignProjectElements(t *testing.T) {
	newValue := func(t *testing.T, guid string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		model, err := project.New("ArrayFieldProject")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Types",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		value := runtime.UserDefinedValueWithIdentity("Record", ctx.userTypeIdentity("Record"), map[string]runtime.Variant{
			"Value": runtime.Long(0),
		})
		return ctx, value
	}
	first, firstValue := newValue(t, "{ARRAY-FIELD-PROJECT-A}")
	_, secondValue := newValue(t, "{ARRAY-FIELD-PROJECT-B}")
	identity := first.userTypeIdentity("Record")

	sameProject := runtime.ArrayWithLowerBound([]runtime.Variant{firstValue}, 0)
	if err := validateUDTArrayElementIdentities(first, sameProject, "Record", identity); err != nil {
		t.Fatalf("same-project UDT array assignment: %v", err)
	}

	foreignProject := runtime.ArrayWithLowerBound([]runtime.Variant{secondValue}, 0)
	if err := validateUDTArrayElementIdentities(first, foreignProject, "Record", identity); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign-project UDT array assignment = %v, want ErrUDTTypeMismatch", err)
	}
}

func TestUDTArrayFieldAssignmentRejectsForeignProjectThroughLValue(t *testing.T) {
	model, err := project.New("UDTArrayFieldOwner")
	if err != nil {
		t.Fatal(err)
	}
	model.GUID = "{UDT-ARRAY-FIELD-OWNER}"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ArrayFieldOwner",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "Holder", Fields: []*ast.VariableDeclarator{{
				Name: "Items", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	recordIdentity := ctx.userTypeIdentity("Record")
	holder := runtime.UserDefinedValueWithIdentity("Holder", ctx.userTypeIdentity("Holder"), map[string]runtime.Variant{
		"Items": runtime.UnallocatedArrayWithDefault(runtime.UserDefinedValueWithIdentity("Record", recordIdentity, map[string]runtime.Variant{"Value": runtime.Long(0)})),
	})
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	ownRecord := runtime.UserDefinedValueWithIdentity("Record", recordIdentity, map[string]runtime.Variant{"Value": runtime.Long(1)})
	ownArray := runtime.ArrayWithLowerBound([]runtime.Variant{ownRecord}, 0)
	if err := ctx.DeclareVariable("ownItems", ownArray); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = ownItems")); err != nil {
		t.Fatalf("assign same-project UDT array field: %v", err)
	}

	foreignRecord := runtime.UserDefinedValueWithIdentity("Record", "another-project.record", map[string]runtime.Variant{"Value": runtime.Long(2)})
	foreignArray := runtime.ArrayWithLowerBound([]runtime.Variant{foreignRecord}, 0)
	if err := ctx.DeclareVariable("foreignItems", foreignArray); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = foreignItems")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("cross-project UDT array field assignment = %v, want ErrUDTTypeMismatch", err)
	}
	foreignEmpty := runtime.UnallocatedArrayWithDefault(foreignRecord)
	if err := ctx.DeclareVariable("foreignEmptyItems", foreignEmpty); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = foreignEmptyItems")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("unallocated cross-project UDT array field assignment = %v, want ErrUDTTypeMismatch", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Items(0).Value"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 1 {
		t.Fatalf("failed assignment modified existing UDT array field: got %v, want 1", got)
	}
}


func TestUDTArrayParameterIdentityValidationChecksEveryElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	model, err := project.New("UDTArrayParameterOwner")
	if err != nil {
		t.Fatal(err)
	}
	model.GUID = "{UDT-ARRAY-PARAMETER-OWNER}"
	if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ArrayParameterOwner",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	own := runtime.UserDefinedValueWithIdentity("Record", ctx.userTypeIdentity("Record"), map[string]runtime.Variant{
		"Value": runtime.Long(1),
	})
	foreign := runtime.UserDefinedValueWithIdentity("Record", "{FOREIGN-UDT-DECLARATION}", map[string]runtime.Variant{
		"Value": runtime.Long(2),
	})
	mixed := runtime.ArrayWithLowerBound([]runtime.Variant{own, foreign}, 0)
	if err := validateUDTArrayElementIdentities(ctx, mixed, "Record", ctx.userTypeIdentity("Record")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("mixed-identity UDT array validation = %v, want ErrUDTTypeMismatch", err)
	}
	valid := runtime.ArrayWithLowerBound([]runtime.Variant{own, own}, 0)
	if err := validateUDTArrayElementIdentities(ctx, valid, "Record", ctx.userTypeIdentity("Record")); err != nil {
		t.Fatalf("same-identity UDT array validation: %v", err)
	}
}


func TestUDTArrayIdentitySurvivesReDimPreserveAndErase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayLifecycle",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "items", Type: udtType("Record"), IsArray: true}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	initialCell, err := ctx.modules[normalizeIdentifier("UDTArrayLifecycle")].variables.findVariable("items")
	if err != nil {
		t.Fatal(err)
	}
	initialArray, err := initialCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	initialDefault, err := initialArray.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	wantName, err := initialDefault.UserDefinedTypeName()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity, err := initialDefault.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("UDTArrayLifecycle", parseStatementsForContext(`
ReDim items(0 To 0)
items(0).Value = 41
ReDim Preserve items(0 To 1)
Erase items
`)); err != nil {
		t.Fatalf("execute UDT array lifecycle: %v", err)
	}
	cell, err := ctx.modules[normalizeIdentifier("UDTArrayLifecycle")].variables.findVariable("items")
	if err != nil {
		t.Fatal(err)
	}
	array, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if array.Kind() != runtime.ArrayKind {
		t.Fatalf("Erased array kind = %s, want Array", array.Kind())
	}
	if array.IsArrayAllocated() {
		t.Fatal("Erase should leave the dynamic array unallocated")
	}
	defaultValue, err := array.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	name, nameErr := defaultValue.UserDefinedTypeName()
	identity, identityErr := defaultValue.UserDefinedTypeIdentity()
	if nameErr != nil || identityErr != nil {
		t.Fatalf("read erased array UDT default: name error=%v, identity error=%v", nameErr, identityErr)
	}
	if name != wantName || identity != wantIdentity {
		t.Fatalf("erased array default identity = %s (%s), want %s (%s)", name, identity, wantName, wantIdentity)
	}
}


func TestNestedUDTIdentityGraphRejectsForeignProjectFieldAndArrayElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTIdentityGraph",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
				{Name: "Items", Type: udtType("InnerRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previous := ctx.currentModule
	ctx.currentModule = ctx.modules[normalizeIdentifier("NestedUDTIdentityGraph")]
	defer func() { ctx.currentModule = previous }()

	innerIdentity := ctx.userTypeIdentity("InnerRecord")
	outerIdentity := ctx.userTypeIdentity("OuterRecord")
	ownInner := runtime.UserDefinedValueWithIdentity("InnerRecord", innerIdentity, map[string]runtime.Variant{"Value": runtime.Long(1)})
	foreignInner := runtime.UserDefinedValueWithIdentity("InnerRecord", "{FOREIGN-PROJECT}.innerrecord", map[string]runtime.Variant{"Value": runtime.Long(2)})
	ownItems := runtime.ArrayWithLowerBound([]runtime.Variant{ownInner}, 0)
	foreignItems := runtime.ArrayWithLowerBound([]runtime.Variant{foreignInner}, 0)
	validOuter := runtime.UserDefinedValueWithIdentity("OuterRecord", outerIdentity, map[string]runtime.Variant{
		"Inner": ownInner,
		"Items": ownItems,
	})
	if err := validateUDTValueIdentityGraph(ctx, validOuter, "OuterRecord", outerIdentity); err != nil {
		t.Fatalf("valid nested UDT graph rejected: %v", err)
	}

	foreignFieldOuter := runtime.UserDefinedValueWithIdentity("OuterRecord", outerIdentity, map[string]runtime.Variant{
		"Inner": foreignInner,
		"Items": ownItems,
	})
	if err := validateUDTValueIdentityGraph(ctx, foreignFieldOuter, "OuterRecord", outerIdentity); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign nested UDT field = %v, want ErrUDTTypeMismatch", err)
	}

	foreignArrayOuter := runtime.UserDefinedValueWithIdentity("OuterRecord", outerIdentity, map[string]runtime.Variant{
		"Inner": ownInner,
		"Items": foreignItems,
	})
	if err := validateUDTValueIdentityGraph(ctx, foreignArrayOuter, "OuterRecord", outerIdentity); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign nested UDT array element = %v, want ErrUDTTypeMismatch", err)
	}
}

// A failed cross-project UDT assignment through the language execution path
// must preserve the destination's prior value and declaration identity.
func TestTypedUDTVariableRejectsForeignIdentityWithoutMutation(t *testing.T) {
	newContext := func(t *testing.T, guid string) *EvaluationContext {
		t.Helper()
		model, err := project.New("TypedUDTAssignment")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Types",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{
					Name: "Record",
					Access: ast.PrivateAccess,
					Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
				},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "target", Type: udtType("Record")},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		return ctx
	}

	owner := newContext(t, "{TYPED-UDT-ASSIGNMENT-OWNER}")
	foreign := newContext(t, "{TYPED-UDT-ASSIGNMENT-FOREIGN}")
	if err := owner.ExecuteModule("Types", parseStatementsForContext("target.Value = 41")); err != nil {
		t.Fatalf("initialize typed destination: %v", err)
	}
	foreignValue := runtime.UserDefinedValueWithIdentity(
		"Record", foreign.userTypeIdentity("Record"),
		map[string]runtime.Variant{"Value": runtime.Long(99)},
	)
	if err := owner.DeclareVariable("foreignRecord", foreignValue); err != nil {
		t.Fatalf("declare foreign source value: %v", err)
	}

	err := owner.ExecuteModule("Types", parseStatementsForContext("target = foreignRecord"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign foreign-project UDT = %v, want ErrUDTTypeMismatch", err)
	}
	stored, err := owner.modules[normalizeIdentifier("Types")].variables.Get("target")
	if err != nil {
		t.Fatalf("read destination after rejected assignment: %v", err)
	}
	value, err := stored.Field("Value")
	if err != nil {
		t.Fatalf("read retained destination field: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("failed assignment changed target.Value = %v, %v; want 41", value, valueErr)
	}
	identity, err := stored.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatalf("read retained destination identity: %v", err)
	}
	if want := owner.userTypeIdentity("Record"); identity != want {
		t.Fatalf("failed assignment changed target identity = %q, want %q", identity, want)
	}
}


// ---- Consolidated from udt_member_execution_test.go ----

func TestUDTFieldExpressionReadAndAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(4),
		"Name":  runtime.String("before"),
	})
	if err := ctx.DeclareVariable("record", record); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Count = 9: record.Name = \"after\"")); err != nil {
		t.Fatalf("assign UDT fields: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("record.count"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 9 {
		t.Fatalf("record.Count = %d, want 9", n)
	}
	name, err := ctx.Evaluate(parseExpressionForContext("record.NAME"))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := name.Text(); text != "after" {
		t.Fatalf("record.Name = %q, want after", text)
	}
}

func TestFixedLengthStringUDTFieldsAndArrayElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "FixedStringUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Code", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}},
					{Name: "Names", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
				{Name: "codes", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("FixedStringUDT", parseStatementsForContext(
		"record.Code = \"ABCDE\"\n" +
			"record.Names(1) = \"X\"\n" +
			"record.Names(2) = \"LONG\"\n" +
			"codes(1) = \"WIDE\"",
	)); err != nil {
		t.Fatalf("assign fixed-length UDT fields: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	record, err := state.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	code, err := record.Field("Code")
	if err != nil {
		t.Fatal(err)
	}
	if actual, err := code.Text(); err != nil || actual != "ABC" {
		t.Fatalf("record.Code = %q, %v; want %q", actual, err, "ABC")
	}
	names, err := record.Field("Names")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []string{"X ", "LO"} {
		element, err := names.ArrayAt([]int64{int64(index + 1)})
		if err != nil {
			t.Fatalf("record.Names(%d): %v", index+1, err)
		}
		if actual, err := element.Text(); err != nil || actual != want {
			t.Fatalf("record.Names(%d) = %q, %v; want %q", index+1, actual, err, want)
		}
	}
	codes, err := state.variables.Get("codes")
	if err != nil {
		t.Fatal(err)
	}
	first, err := codes.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("codes(1): %v", err)
	}
	if actual, err := first.Text(); err != nil || actual != "WI" {
		t.Fatalf("codes(1) = %q, %v; want %q", actual, err, "WI")
	}
}

func TestNestedUDTFieldAssignmentWritesBackThroughParents(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	customer := runtime.UserDefinedValue("Customer", map[string]runtime.Variant{
		"Name": runtime.String("old"),
	})
	order := runtime.UserDefinedValue("Order", map[string]runtime.Variant{
		"Customer": customer,
	})
	if err := ctx.DeclareVariable("order", order); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("order.Customer.Name = \"new\"")); err != nil {
		t.Fatalf("nested assignment: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("order.customer.name"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Text(); value != "new" {
		t.Fatalf("nested field = %q, want new", value)
	}
}

func TestUDTFieldAssignmentRejectsSetAndUnknownField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(1)})
	if err := ctx.DeclareVariable("record", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set record.Count = Nothing")); err == nil {
		t.Fatal("expected Set assignment to UDT value field to fail")
	}
	if err := ctx.Execute(parseStatementsForContext("record.Missing = 2")); err == nil {
		t.Fatal("expected unknown UDT field assignment to fail")
	}
}

func TestUDTDynamicArrayFieldReDimPreserveEraseLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module with dynamic UDT array field: %v", err)
	}
	if err := ctx.DeclareVariable("record", runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Items": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})); err != nil {
		t.Fatal(err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("record.Items"))
	if err != nil {
		t.Fatal(err)
	}
	if initial.IsArrayAllocated() {
		t.Fatal("UDT dynamic array field must begin unallocated")
	}
	source := `
ReDim record.Items(1 To 2)
record.Items(1) = 11
record.Items(2) = 22
ReDim Preserve record.Items(1 To 4)
record.Items(4) = 44
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("ReDim and Preserve UDT dynamic array field: %v", err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"record.Items(1)", 11},
		{"record.Items(2)", 22},
		{"record.Items(4)", 44},
		{"LBound(record.Items)", 1},
		{"UBound(record.Items)", 4},
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if evalErr != nil {
			t.Fatalf("%s: %v", tc.expression, evalErr)
		}
		number, convertErr := runtime.Convert(value, runtime.LongKind)
		if convertErr != nil {
			t.Fatalf("%s conversion: %v", tc.expression, convertErr)
		}
		got, _ := number.Int64()
		if got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Erase record.Items")); err != nil {
		t.Fatalf("Erase UDT dynamic array field: %v", err)
	}
	erased, err := ctx.Evaluate(parseExpressionForContext("record.Items"))
	if err != nil {
		t.Fatal(err)
	}
	if erased.IsArrayAllocated() {
		t.Fatal("Erase must return UDT dynamic array field to unallocated state")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim record.Items(0 To 1)\nrecord.Items(0) = 7")); err != nil {
		t.Fatalf("ReDim after Erase: %v", err)
	}
	reused, err := ctx.Evaluate(parseExpressionForContext("record.Items(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reused.Int64(); got != 7 {
		t.Fatalf("reallocated UDT array field value = %v, want 7", reused)
	}
}

func TestUDTFixedArrayFieldRejectsReDimAndEraseResets(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTFixedArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "FixedRecord",
				Fields: []*ast.VariableDeclarator{
					{
						Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
						Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}},
					},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	fixedItems, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("record", runtime.UserDefinedValue("FixedRecord", map[string]runtime.Variant{
		"Items": fixedItems,
	})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Items(1) = 9")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim record.Items(1 To 3)")); err == nil {
		t.Fatal("ReDim must reject a fixed UDT array field")
	}
	if err := ctx.Execute(parseStatementsForContext("Erase record.Items")); err != nil {
		t.Fatalf("Erase fixed UDT array field: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("record.Items(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("fixed UDT array field after Erase = %v, want 0", value)
	}
}

func TestNestedUDTDynamicArrayFieldLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "LineItem",
				Fields: []*ast.VariableDeclarator{
					{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "Invoice",
				Fields: []*ast.VariableDeclarator{
					{Name: "Item", Type: &ast.TypeReference{Name: "LineItem"}},
				},
			},
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{
					{Name: "invoice", Type: &ast.TypeReference{Name: "Invoice"}},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT declarations: %v", err)
	}
	lineItem := runtime.UserDefinedValue("LineItem", map[string]runtime.Variant{
		"Values": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})
	if err := ctx.DeclareVariable("invoice", runtime.UserDefinedValue("Invoice", map[string]runtime.Variant{
		"Item": lineItem,
	})); err != nil {
		t.Fatalf("declare invoice UDT value: %v", err)
	}

	initial, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values"))
	if err != nil {
		t.Fatalf("read nested dynamic array field: %v", err)
	}
	if initial.IsArrayAllocated() {
		t.Fatal("nested dynamic UDT array field must begin unallocated")
	}

	source := `
ReDim invoice.Item.Values(2 To 3)
invoice.Item.Values(2) = 12
invoice.Item.Values(3) = 13
ReDim Preserve invoice.Item.Values(2 To 5)
invoice.Item.Values(5) = 15
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute nested UDT array lifecycle: %v", err)
	}

	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"invoice.Item.Values(2)", 12},
		{"invoice.Item.Values(3)", 13},
		{"invoice.Item.Values(5)", 15},
		{"LBound(invoice.Item.Values)", 2},
		{"UBound(invoice.Item.Values)", 5},
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if evalErr != nil {
			t.Fatalf("%s: %v", tc.expression, evalErr)
		}
		number, convertErr := runtime.Convert(value, runtime.LongKind)
		if convertErr != nil {
			t.Fatalf("%s conversion: %v", tc.expression, convertErr)
		}
		got, convertErr := number.Int64()
		if convertErr != nil || got != tc.want {
			t.Fatalf("%s = %v, want %d (conversion error: %v)", tc.expression, value, tc.want, convertErr)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Erase invoice.Item.Values")); err != nil {
		t.Fatalf("erase nested dynamic array field: %v", err)
	}
	erased, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values"))
	if err != nil {
		t.Fatalf("read erased nested array: %v", err)
	}
	if erased.IsArrayAllocated() {
		t.Fatal("Erase must return nested dynamic UDT array field to unallocated state")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim invoice.Item.Values(0 To 1): invoice.Item.Values(0) = 7")); err != nil {
		t.Fatalf("reallocate nested dynamic array field: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("reallocated nested array element = %v, want 7", value)
	}
}

func TestNestedUDTDynamicMultidimensionalArrayPreserveLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTMultiArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Grid",
				Fields: []*ast.VariableDeclarator{
					{Name: "Cells", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "Document",
				Fields: []*ast.VariableDeclarator{
					{Name: "Grid", Type: &ast.TypeReference{Name: "Grid"}},
				},
			},
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{
					{Name: "doc", Type: &ast.TypeReference{Name: "Document"}},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT declarations: %v", err)
	}
	grid := runtime.UserDefinedValue("Grid", map[string]runtime.Variant{
		"Cells": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})
	if err := ctx.DeclareVariable("doc", runtime.UserDefinedValue("Document", map[string]runtime.Variant{
		"Grid": grid,
	})); err != nil {
		t.Fatalf("declare document UDT value: %v", err)
	}

	source := `
ReDim doc.Grid.Cells(1 To 2, -1 To 1)
doc.Grid.Cells(1, -1) = 11
doc.Grid.Cells(1, 1) = 12
doc.Grid.Cells(2, 0) = 20
ReDim Preserve doc.Grid.Cells(1 To 2, -1 To 3)
doc.Grid.Cells(2, 3) = 23
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute nested multidimensional Preserve: %v", err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"doc.Grid.Cells(1, -1)", 11},
		{"doc.Grid.Cells(1, 1)", 12},
		{"doc.Grid.Cells(2, 0)", 20},
		{"doc.Grid.Cells(2, 3)", 23},
		{"LBound(doc.Grid.Cells, 1)", 1},
		{"UBound(doc.Grid.Cells, 1)", 2},
		{"LBound(doc.Grid.Cells, 2)", -1},
		{"UBound(doc.Grid.Cells, 2)", 3},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		number, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			t.Fatalf("%s conversion: %v", tc.expression, err)
		}
		got, _ := number.Int64()
		if got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim Preserve doc.Grid.Cells(1 To 3, -1 To 3)")); err == nil {
		t.Fatal("Preserve must reject changing a non-final dimension through nested UDT fields")
	}
}

func TestNestedUDTDynamicArrayFieldPassedWholeByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "LineItem", Fields: []*ast.VariableDeclarator{
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		&ast.UserTypeDeclaration{Name: "Invoice", Fields: []*ast.VariableDeclarator{
			udtField("Item", "LineItem"),
		}},
		procedure("AddToArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "values(0) = values(0) + 3"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT and procedure declarations: %v", err)
	}
	lineItem := runtime.UserDefinedValue("LineItem", map[string]runtime.Variant{
		"Values": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})
	invoice := runtime.UserDefinedValue("Invoice", map[string]runtime.Variant{"Item": lineItem})
	if err := ctx.DeclareVariable("invoice", invoice); err != nil {
		t.Fatal(err)
	}
	source := "ReDim invoice.Item.Values(0 To 1)\ninvoice.Item.Values(0) = 7\nAddToArray invoice.Item.Values"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("pass nested UDT array field ByRef: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 10 {
		t.Fatalf("nested UDT array field element = %v, want 10", got)
	}
}


// ---- Consolidated from udt_nested_test.go ----

// Source: internal/interpreter/udt_nested_array_mixed_byref_byval_forwarding_test.go
// A nested UDT containing an array is passed simultaneously as ByRef and
// ByVal, then both parameters are forwarded through another procedure frame.
// The caller must observe only the ByRef mutation.
func TestMixedByRefAndByValNestedUDTArrayForwardingAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MixedNestedUDTByRefByValForwarding",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
				{Name: "Children", Type: udtType("LeafRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateInner", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: udtType("ContainerRecord")},
				{Name: "snapshot", Passing: ast.ByVal, Type: udtType("ContainerRecord")},
			}, nil, "target.Count = target.Count + 1: " +
				"target.Children(0).Value = target.Children(0).Value + 1: " +
				"snapshot.Count = snapshot.Count + 100: " +
				"snapshot.Children(0).Value = snapshot.Children(0).Value + 100"),
			procedure("ForwardMixed", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Passing: ast.ByRef, Type: udtType("ContainerRecord")},
				{Name: "copy", Passing: ast.ByVal, Type: udtType("ContainerRecord")},
			}, nil, "MutateInner left, copy"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"source.Count = 10\n" +
			"ReDim source.Children(0 To 0)\n" +
			"source.Children(0).Value = 20\n" +
			"ForwardMixed source, source",
	)); err != nil {
		t.Fatalf("forward mixed nested UDT parameters: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	count, err := source.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 11 {
		t.Fatalf("caller Count = %v, %v; want 11 (ByRef write only)", count, err)
	}
	children, err := source.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 21 {
		t.Fatalf("caller Children(0).Value = %v, %v; want 21 (ByVal nested array mutation must not write back)", value, err)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// ByVal must clone nested arrays deeply at the parameter boundary. Mutating a
// nested array element in the callee must not mutate the caller's UDT value.
func TestByValNestedUDTArrayParameterDoesNotShareNestedArrayStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValNestedUDTArrayStorageIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Children", Type: udtType("LeafRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateCopy", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("ContainerRecord"),
			}}, nil, "item.Children(0).Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Children(0 To 0)\n" +
			"source.Children(0).Value = 7\n" +
			"MutateCopy source",
	)); err != nil {
		t.Fatalf("invoke ByVal nested UDT array procedure: %v", err)
	}
	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	children, err := source.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 7 {
		t.Fatalf("caller Children(0).Value = %v, %v; want 7 after ByVal nested mutation", value, err)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/udt_nested_dynamic_array_mixed_byref_byval_test.go
// Passing one nested UDT value simultaneously ByRef and ByVal must keep the
// writable alias and the isolated snapshot independent, including the dynamic
// array stored one UDT level below the parameter.
func TestNestedUDTDynamicArrayMixedByRefByValKeepsWritebackAndIsolation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leafType := &ast.TypeReference{Name: "MixedArrayLeaf"}
	containerType := &ast.TypeReference{Name: "MixedArrayContainer"}
	module := &ast.Module{
		Name: "NestedUDTMixedDynamicArrayPassing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "MixedArrayLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			}},
			&ast.UserTypeDeclaration{Name: "MixedArrayContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: leafType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
				{Name: "observed", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("MutateMixedNestedArray", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: containerType, Passing: ast.ByRef},
				{Name: "snapshot", Type: containerType, Passing: ast.ByVal},
			}, nil,
				"target.Payload.Values(0) = target.Payload.Values(0) + 10\n"+
					"snapshot.Payload.Values(0) = snapshot.Payload.Values(0) + 100\n"+
					"observed = snapshot.Payload.Values(0)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	values, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(0),
	)
	if err != nil {
		t.Fatalf("construct nested array: %v", err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil {
		t.Fatalf("initialize nested array: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"MixedArrayLeaf", ctx.userTypeIdentity("MixedArrayLeaf"),
		map[string]runtime.Variant{"Values": values},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"MixedArrayContainer", ctx.userTypeIdentity("MixedArrayContainer"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateMixedNestedArray source, source")); err != nil {
		t.Fatalf("invoke mixed ByRef/ByVal procedure: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedArray, err := payload.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	storedElement, err := storedArray.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := storedElement.Int64(); valueErr != nil || got != 17 {
		t.Fatalf("caller nested array element = %v, %v; want 17 (ByRef write-through only)", storedElement, valueErr)
	}

	observedCell, err := state.variables.findVariable("observed")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := observedCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := observed.Int64(); valueErr != nil || got != 107 {
		t.Fatalf("callee snapshot observation = %v, %v; want 107", observed, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/udt_nested_field_duplicate_byref_alias_test.go
// A nested UDT field is a storage proxy, not a detached field value. Passing
// the same nested field twice ByRef must preserve its alias through forwarding.
func TestDuplicateNestedUDTFieldByRefAliasesSurviveForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DuplicateNestedUDTFieldAliases",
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
			procedure("MutateNestedAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
			procedure("ForwardNestedAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateNestedAliases left, right"),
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
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize nested UDT: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ForwardNestedAliases source.Payload.Value, source.Payload.Value",
	)); err != nil {
		t.Fatalf("forward duplicate nested UDT field aliases: %v", err)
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("source.Payload.Value = %v, %v; want 6 after both aliases observe each other's writes", value, valueErr)
	}
}

// Source: internal/interpreter/udt_nested_field_mixed_byref_byval_test.go
// Repeated ByRef arguments must remain aliases even when a ByVal snapshot of
// the same nested UDT field is present in the call.
func TestNestedUDTFieldByRefAliasesRemainLiveBesideByValSnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NestedUDTFieldMixedAliasSnapshot",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "SnapshotLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "SnapshotContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "SnapshotLeaf"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "SnapshotContainer"}},
				{Name: "observedSnapshot", Type: longType},
			}},
			procedure("MutateMixedNestedAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "snapshot", Type: longType, Passing: ast.ByVal},
			}, nil, "first = first + 1\nsnapshot = snapshot + 100\nobservedSnapshot = snapshot\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"SnapshotLeaf", ctx.userTypeIdentity("SnapshotLeaf"),
		map[string]runtime.Variant{"Value": runtime.Long(2)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"SnapshotContainer", ctx.userTypeIdentity("SnapshotContainer"),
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

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"MutateMixedNestedAliases source.Payload.Value, source.Payload.Value, source.Payload.Value",
	)); err != nil {
		t.Fatalf("invoke mixed nested UDT aliases: %v", err)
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("source.Payload.Value = %v, %v; want 6 after aliased writes", value, valueErr)
	}

	snapshotCell, err := state.variables.findVariable("observedSnapshot")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := snapshotCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, snapshotErr := snapshot.Int64(); snapshotErr != nil || got != 102 {
		t.Fatalf("observedSnapshot = %v, %v; want 102 from the isolated ByVal copy", snapshot, snapshotErr)
	}
}

// Source: internal/interpreter/udt_nested_typed_object_array_byref_writeback_test.go
// A nested typed object-array element is a real ByRef storage location even
// when reached through a UDT field. Replacing it in a forwarded callee must
// update the caller's array slot.
func TestByRefNestedUDTTypedObjectArrayElementReplacementWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	className := "NestedByRefArrayObject"
	if err := ctx.RegisterClassModule(&ast.Module{Name: className, Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register object class: %v", err)
	}

	recordType := &ast.TypeReference{Name: "NestedByRefObjectArrayRecord"}
	objectType := &ast.TypeReference{Name: className, IsObject: true}
	module := &ast.Module{
		Name: "NestedTypedObjectArrayByRefWriteback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: recordType.Name, Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: objectType, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: recordType},
			}},
			procedure("ClearNestedObjectArrayByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: recordType, Passing: ast.ByRef},
			}, nil, "Set record.Items(0) = Nothing"),
			procedure("ForwardClearNestedObjectArrayByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "item", Type: recordType, Passing: ast.ByRef},
			}, nil, "ClearNestedObjectArrayByRef item"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 0)\n"+
			"Set source.Items(0) = New "+className,
	)); err != nil {
		t.Fatalf("initialize nested typed object array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	readSourceElement := func() (runtime.Variant, error) {
		record, err := state.variables.Get("source")
		if err != nil {
			return runtime.Variant{}, err
		}
		items, err := record.Field("Items")
		if err != nil {
			return runtime.Variant{}, err
		}
		return items.ArrayAt([]int64{0})
	}
	before, err := readSourceElement()
	if err != nil {
		t.Fatalf("read caller element before call: %v", err)
	}
	beforeObject, err := before.Object()
	if err != nil {
		t.Fatalf("read original object: %v", err)
	}
	original, ok := beforeObject.(*classInstance)
	if !ok {
		t.Fatalf("original nested array object type = %T, want *classInstance", beforeObject)
	}
	if original.isDisposed() {
		t.Fatal("original nested array object is disposed before ByRef call")
	}
	if err := runtime.CloseOwnedObjectReferences(before); err != nil {
		t.Fatalf("release original element snapshot: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardClearNestedObjectArrayByRef source")); err != nil {
		t.Fatalf("forward ByRef nested object-array replacement: %v", err)
	}
	after, err := readSourceElement()
	if err != nil {
		t.Fatalf("read caller element after call: %v", err)
	}
	if after.Kind() != runtime.NothingKind {
		t.Fatalf("caller source.Items(0) kind = %s; want Nothing after ByRef writeback", after.Kind())
	}
	if !original.isDisposed() {
		t.Fatal("replacing the caller's final nested array reference did not dispose the old object")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("registered class instances after teardown = %d; want 0", len(ctx.classInstances))
	}
}

// Source: internal/interpreter/udt_nested_typed_object_array_redim_erase_ownership_test.go
// ReDim Preserve and Erase must operate on the actual nested UDT array field,
// preserving retained elements and releasing removed object references.
func TestNestedUDTTypedObjectArrayReDimPreserveAndEraseOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	className := "NestedResizeArrayObject"
	if err := ctx.RegisterClassModule(&ast.Module{Name: className, Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	recordType := &ast.TypeReference{Name: "NestedResizeArrayRecord"}
	module := &ast.Module{
		Name: "NestedTypedObjectArrayResize",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: recordType.Name, Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: &ast.TypeReference{Name: className, IsObject: true}, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: recordType}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 1)\n"+
			"Set source.Items(0) = New "+className+"\n"+
			"Set source.Items(1) = New "+className,
	)); err != nil {
		t.Fatalf("initialize nested typed object array: %v", err)
	}

	readInstance := func(index int64) *classInstance {
		t.Helper()
		source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
		if err != nil {
			t.Fatal(err)
		}
		items, err := source.Field("Items")
		if err != nil {
			t.Fatal(err)
		}
		value, err := items.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("source.Items(%d): %v", index, err)
		}
		defer func() {
			if closeErr := runtime.CloseOwnedObjectReferences(value); closeErr != nil {
				t.Errorf("release source.Items(%d) snapshot: %v", index, closeErr)
			}
		}()
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read object source.Items(%d): %v", index, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("source.Items(%d) has type %T, want *classInstance", index, object)
		}
		return instance
	}

	kept := readInstance(0)
	removed := readInstance(1)
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim Preserve source.Items(0 To 0)")); err != nil {
		t.Fatalf("ReDim Preserve nested array field: %v", err)
	}
	if kept.isDisposed() {
		t.Fatal("ReDim Preserve disposed the retained element")
	}
	if !removed.isDisposed() {
		t.Fatal("ReDim Preserve shrink did not release the removed element")
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Erase source.Items")); err != nil {
		t.Fatalf("Erase nested array field: %v", err)
	}
	if !kept.isDisposed() {
		t.Fatal("Erase did not release the last retained element")
	}
	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	erased, err := source.Field("Items")
	if err != nil {
		t.Fatalf("read erased nested array: %v", err)
	}
	if erased.Kind() != runtime.ArrayKind || erased.IsArrayAllocated() {
		t.Fatalf("nested dynamic array after Erase: kind=%s allocated=%v; want unallocated array", erased.Kind(), erased.IsArrayAllocated())
	}
	if err := runtime.CloseOwnedObjectReferences(erased); err != nil {
		t.Fatalf("release erased array snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after teardown = %d; want 0", got)
	}
}


// ---- Consolidated from udt_parameter_execution_test.go ----

func TestByRefUDTParameterMutatesCallerValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Name", Type: &ast.TypeReference{Name: "String"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("UpdateRecord", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}}, nil, "item.Count = item.Count + 1: item.Name = \"updated\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("UDTByRef", parseStatementsForContext(`
record.Count = 4
record.Name = "before"
UpdateRecord(record)
`)); err != nil {
		t.Fatalf("call ByRef UDT procedure: %v", err)
	}

	got, err := ctx.modules[normalizeIdentifier("UDTByRef")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 5 {
		t.Fatalf("record.Count = %d, want 5", n)
	}
	name, err := got.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := name.Text(); value != "updated" {
		t.Fatalf("record.Name = %q, want updated", value)
	}
}

func TestByRefUDTParameterCanBeForwardedAcrossCallFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardUDTByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "target.Count = target.Count + 1"),
			procedure("Forward", ast.SubProcedure,
				[]*ast.Parameter{{Name: "source", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "Increment(source)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("ForwardUDTByRef", parseStatementsForContext(`
record.Count = 10
Forward(record)
`)); err != nil {
		t.Fatalf("forward ByRef UDT parameter: %v", err)
	}

	got, err := ctx.modules[normalizeIdentifier("ForwardUDTByRef")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 11 {
		t.Fatalf("record.Count = %d, want 11", n)
	}
}

func TestHostInjectedUDTValueDoesNotImplyVBADeclaredUDTType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(1)})
	if err := ctx.DeclareVariable("record", value); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "HostInjectedUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
			procedure("Touch", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "item.Count = item.Count + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Touch(record)")); err == nil {
		t.Fatal("host-injected value without VBA declaration metadata must not satisfy a typed ByRef UDT parameter")
	}
}


func TestByRefUDTArrayParameterMutatesCallerElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}},
			}}},
			procedure("IncrementRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "items(1).Count = items(1).Count + 10: items(2).Count = items(2).Count + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayByRef", parseStatementsForContext(`
records(1).Count = 3
records(2).Count = 7
IncrementRecords records
`)); err != nil {
		t.Fatalf("call ByRef UDT array procedure: %v", err)
	}
	records, err := ctx.modules[normalizeIdentifier("UDTArrayByRef")].variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{1: 13, 2: 27} {
		item, err := records.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		count, err := item.Field("Count")
		if err != nil {
			t.Fatal(err)
		}
		got, err := count.Int64()
		if err != nil || got != want {
			t.Fatalf("records(%d).Count = %d, %v; want %d", index, got, err, want)
		}
	}
}

func TestByRefUDTArrayParameterRejectsDifferentElementType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayTypeMismatch",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "RecordA", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.UserTypeDeclaration{Name: "RecordB", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "RecordB"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("1")}},
			}}},
			procedure("ConsumeRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "RecordA"}, IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "items(0).Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	err := ctx.ExecuteModule("UDTArrayTypeMismatch", parseStatementsForContext("ConsumeRecords(records)"))
	if err == nil {
		t.Fatal("expected ByRef UDT array element type mismatch")
	}
}


func TestByRefUDTArrayParameterRejectsUnallocatedForeignProjectArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayProjectBoundary",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
			procedure("ConsumeRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"},
					IsArray: true, Dimensions: []*ast.ArrayBound{{}},
				}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	foreignRecord := runtime.UserDefinedValueWithIdentity(
		"Record", "another-project.record",
		map[string]runtime.Variant{"Value": runtime.Long(0)},
	)
	foreignArray := runtime.UnallocatedArrayWithDefault(foreignRecord)
	if err := ctx.DeclareVariable("foreignItems", foreignArray); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext("ConsumeRecords(foreignItems)"))
	if err == nil {
		t.Fatal("expected unallocated foreign-project UDT array to be rejected by typed ByRef parameter")
	}
}


func TestByValUDTParameterRejectsForeignNestedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValNestedIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("OuterRecord"),
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	var consume *ast.ProcedureDeclaration
	for _, declaration := range module.Declarations {
		if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "Consume" {
			consume = candidate
			break
		}
	}
	if consume == nil {
		t.Fatal("Consume procedure not registered")
	}
	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(7)},
	)
	outer := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	_, err := ctx.invokeProcedureDeclaration(consume, state, []procedureArgument{{value: outer}})
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("ByVal nested foreign UDT argument error = %v, want ErrUDTTypeMismatch", err)
	}
}

func TestByRefUDTParameterRejectsForeignNestedDeclaration(t *testing.T) {
	for _, forcedByVal := range []bool{false, true} {
		name := "ByRef alias"
		if forcedByVal {
			name = "parenthesized ByRef argument"
		}
		t.Run(name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "ByRefNestedIdentity",
				Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
						udtField("Value", "Long"),
					}},
					&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
						{Name: "Inner", Type: udtType("InnerRecord")},
					}},
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
						Name: "item", Type: udtType("OuterRecord"),
					}}},
					procedure("Consume", ast.SubProcedure, []*ast.Parameter{{
						Name: "target", Passing: ast.ByRef, Type: udtType("OuterRecord"),
					}}, nil, ""),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			state := ctx.modules[normalizeIdentifier(module.Name)]
			var consume *ast.ProcedureDeclaration
			for _, declaration := range module.Declarations {
				if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "Consume" {
					consume = candidate
					break
				}
			}
			if consume == nil {
				t.Fatal("Consume procedure not registered")
			}

			foreignInner := runtime.UserDefinedValueWithIdentity(
				"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
				map[string]runtime.Variant{"Value": runtime.Long(7)},
			)
			outer := runtime.UserDefinedValueWithIdentity(
				"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
				map[string]runtime.Variant{"Inner": foreignInner},
			)

			var argument procedureArgument
			if forcedByVal {
				argument = procedureArgument{value: outer, forcedByVal: true}
			} else {
				cell, err := state.variables.findVariable("item")
				if err != nil {
					t.Fatalf("find declared UDT cell: %v", err)
				}
				// Simulate a corrupted/foreign value entering through an unsafe host
				// boundary while preserving the caller cell's declared outer identity.
				cell.value = outer
				argument = procedureArgument{cell: cell, value: outer}
			}

			_, err := ctx.invokeProcedureDeclaration(consume, state, []procedureArgument{argument})
			if !errors.Is(err, ErrUDTTypeMismatch) {
				t.Fatalf("nested foreign UDT argument error = %v, want ErrUDTTypeMismatch", err)
			}
		})
	}
}

func TestUDTArrayElementAssignmentRejectsForeignNestedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayNestedIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("OuterRecord"), IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(7)},
	)
	outer := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	state := ctx.modules[normalizeIdentifier(module.Name)]
	ctx.Variables, ctx.currentModule = state.variables, state
	cell, err := ctx.resolveLValue(parseExpressionForContext("records(0)"))
	if err != nil {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
		t.Fatalf("resolve UDT array element: %v", err)
	}
	err = cell.assignValue(outer, ast.LetAssignment)
	ctx.Variables, ctx.currentModule = previousVariables, previousModule
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("nested foreign UDT array element assignment error = %v, want ErrUDTTypeMismatch", err)
	}

	records, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	element, err := records.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := inner.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if identity != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("failed assignment changed array element identity to %q", identity)
	}
}

func TestMultidimensionalUDTArrayPreserveRetainsNestedIdentityAndRejectsForeignElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MultiDimensionalUDTPreserveIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				// A dynamic array has no declaration-time bounds; ReDim below
				// establishes its rank before Preserve resizes the second bound.
				Name: "records", Type: udtType("OuterRecord"), IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(`
ReDim records(0 To 1, 0 To 1)
records(1, 1).Inner.Value = 42
ReDim Preserve records(0 To 1, 0 To 2)
`)); err != nil {
		t.Fatalf("initialize and preserve multidimensional UDT array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	records, err := state.variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	defaultValue, err := records.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	defaultIdentity, err := defaultValue.UserDefinedTypeIdentity()
	if err != nil || defaultIdentity != ctx.userTypeIdentity("OuterRecord") {
		t.Fatalf("preserved array default identity = %q, %v; want %q", defaultIdentity, err, ctx.userTypeIdentity("OuterRecord"))
	}

	preserved, err := records.ArrayAt([]int64{1, 1})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := preserved.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	innerIdentity, err := inner.UserDefinedTypeIdentity()
	if err != nil || innerIdentity != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("preserved nested identity = %q, %v; want %q", innerIdentity, err, ctx.userTypeIdentity("InnerRecord"))
	}

	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(9)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	// The statement execution above restored the root scope; resolve the
	// module-owned array element with the same module scope active.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables = state.variables
	ctx.currentModule = state
	defer func() {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
	}()
	element, err := ctx.resolveLValue(parseExpressionForContext("records(1, 2)"))
	if err != nil {
		t.Fatalf("resolve newly preserved multidimensional element: %v", err)
	}
	if err := element.assignValue(foreignOuter, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign nested value assignment after Preserve = %v, want ErrUDTTypeMismatch", err)
	}
	unchanged, err := records.ArrayAt([]int64{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	unchangedInner, err := unchanged.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	unchangedIdentity, err := unchangedInner.UserDefinedTypeIdentity()
	if err != nil || unchangedIdentity != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("rejected write changed new element nested identity = %q, %v", unchangedIdentity, err)
	}
}

func TestByRefUDTArrayParameterRejectsForeignNestedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefUDTArrayNestedIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("OuterRecord"), IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("ConsumeRecords", ast.SubProcedure, []*ast.Parameter{{
				Name: "items", Passing: ast.ByRef, Type: udtType("OuterRecord"),
				IsArray: true, Dimensions: []*ast.ArrayBound{{}},
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("records(0).Inner.Value = 1")); err != nil {
		t.Fatalf("initialize valid UDT array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	arrayCell, err := state.variables.findVariable("records")
	if err != nil {
		t.Fatalf("find declared array: %v", err)
	}
	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(99)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	// Bypass the normal array setter deliberately: this test models a
	// corrupted/foreign payload already present in storage and verifies that
	// the ByRef binder rejects it before exposing the array to the callee.
	corrupted, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		foreignOuter,
	)
	if err != nil {
		t.Fatalf("construct foreign nested UDT array payload: %v", err)
	}
	arrayCell.value = corrupted

	var consume *ast.ProcedureDeclaration
	for _, declaration := range module.Declarations {
		if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "ConsumeRecords" {
			consume = candidate
			break
		}
	}
	if consume == nil {
		t.Fatal("ConsumeRecords procedure not registered")
	}
	_, err = ctx.invokeProcedureDeclaration(consume, state, []procedureArgument{{
		cell: arrayCell, value: arrayCell.value,
	}})
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("ByRef UDT array with foreign nested declaration = %v, want ErrUDTTypeMismatch", err)
	}
}


func TestByValUDTParameterDeepCopiesNestedUDTArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValNestedUDTArrayIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
				{Name: "Children", Type: udtType("LeafRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateCopy", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("ContainerRecord"),
			}}, nil, "item.Count = 200: item.Children(0).Value = 300"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(`
source.Count = 10
ReDim source.Children(0 To 0)
source.Children(0).Value = 20
MutateCopy source
`)); err != nil {
		t.Fatalf("invoke ByVal UDT procedure: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	count, err := source.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 10 {
		t.Fatalf("caller Count = %d, %v; want 10 after ByVal mutation", got, err)
	}
	children, err := source.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 20 {
		t.Fatalf("caller nested array value = %d, %v; want 20 after ByVal mutation", got, err)
	}
	identity, err := child.UserDefinedTypeIdentity()
	if err != nil || identity != ctx.userTypeIdentity("LeafRecord") {
		t.Fatalf("caller nested array identity = %q, %v; want declared identity %q", identity, err, ctx.userTypeIdentity("LeafRecord"))
	}
}


func TestByValUDTParameterClonesVariantArrayPayload(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValUDTVariantArrayIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateVariantCopy", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("ContainerRecord"),
			}}, nil, "item.Payload(0).Value = 300"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateVariantCopy source")); err != nil {
		t.Fatalf("invoke ByVal UDT with Variant array payload: %v", err)
	}

	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 20 {
		t.Fatalf("caller Variant array payload value = %d, %v; want 20", got, err)
	}
	identity, err := storedLeaf.UserDefinedTypeIdentity()
	if err != nil || identity != ctx.userTypeIdentity("LeafRecord") {
		t.Fatalf("caller Variant array nested identity = %q, %v; want %q", identity, err, ctx.userTypeIdentity("LeafRecord"))
	}
}


func TestByRefVariantUDTFieldAliasesNestedArrayStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTFieldAlias",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutatePayload", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload(0).Value = 777"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutatePayload source.Payload")); err != nil {
		t.Fatalf("invoke ByRef Variant UDT field: %v", err)
	}

	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 777 {
		t.Fatalf("caller Variant field after ByRef mutation = %d, %v; want 777", got, err)
	}
}


func TestByRefScalarParameterStillRejectsArrayArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefScalarRejectsArrayArgument",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("ConsumeLong", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ConsumeLong values"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef Long receiving array = %v, want ErrUnsupportedArgument", err)
	}
}


func TestByRefVariantUDTFieldReplacesArrayAndKeepsAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTFieldArrayReplacement",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: udtType("ContainerRecord")},
				{Name: "replacement", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			procedure("ReplacePayload", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload = replacement: payload(0) = 999"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	replacement, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	replacementCell, err := state.variables.findVariable("replacement")
	if err != nil {
		t.Fatal(err)
	}
	if err := replacementCell.assignValue(replacement, ast.LetAssignment); err != nil {
		t.Fatalf("initialize replacement array: %v", err)
	}
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReplacePayload source.Payload")); err != nil {
		t.Fatalf("replace ByRef Variant UDT field: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	if payload.Kind() != runtime.ArrayKind {
		t.Fatalf("caller Variant field kind = %s, want Array", payload.Kind())
	}
	value, err := payload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 999 {
		t.Fatalf("caller replacement array element = %d, %v; want 999", got, err)
	}
}


func TestByRefVariantUDTFieldCanBeReassignedToScalar(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTFieldScalarReplacement",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: udtType("ContainerRecord")}}},
			procedure("ReplacePayloadWithScalar", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload = 123"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReplacePayloadWithScalar source.Payload")); err != nil {
		t.Fatalf("replace ByRef Variant field with scalar: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := payload.Int64(); err != nil || got != 123 {
		t.Fatalf("caller Variant field = %d, %v; want 123", got, err)
	}
}


// A typed UDT array can be forwarded as two aliases and one ByVal snapshot.
// The nested procedure must mutate the caller through both aliases while
// keeping the ByVal array's field updates local to the callee.
func TestMixedByRefUDTArrayAliasesAndByValSnapshotAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MixedUDTArrayParameterForwarding",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Lower: parseExpressionForContext("1"),
					Upper: parseExpressionForContext("2"),
				}},
			}}},
			procedure("MutateInner", ast.SubProcedure,
				[]*ast.Parameter{
					{Name: "left", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "right", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "snapshot", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				}, nil,
				"left(1).Count = left(1).Count + 1: " +
					"right(2).Count = right(2).Count + 2: " +
					"snapshot(1).Count = snapshot(1).Count + 100: " +
					"snapshot(2).Count = snapshot(2).Count + 200"),
			procedure("Forward", ast.SubProcedure,
				[]*ast.Parameter{
					{Name: "first", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "copy", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				}, nil, "MutateInner first, second, copy"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"records(1).Count = 10\n" +
			"records(2).Count = 20\n" +
			"Forward records, records, records",
	)); err != nil {
		t.Fatalf("forward mixed UDT array parameters: %v", err)
	}
	records, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{1: 11, 2: 22} {
		record, err := records.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read records(%d): %v", index, err)
		}
		count, err := record.Field("Count")
		if err != nil {
			t.Fatalf("read records(%d).Count: %v", index, err)
		}
		if got, err := count.Int64(); err != nil || got != want {
			t.Fatalf("records(%d).Count = %v, %v; want %d after mixed UDT array forwarding", index, got, err, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// ---- Consolidated from udt_registration_test.go ----

func udtType(name string) *ast.TypeReference {
	return &ast.TypeReference{Name: name}
}

func udtField(name, typeName string) *ast.VariableDeclarator {
	return &ast.VariableDeclarator{Name: name, Type: udtType(typeName)}
}

func TestRegisterModuleInitializesDeclaredUDTVariables(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{
				udtField("X", "Long"), udtField("Y", "Double"), udtField("Label", "String"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "origin", Type: udtType("Point")},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	value, err := ctx.modules["udtmodule"].variables.Get("origin")
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.UserDefinedKind {
		t.Fatalf("origin kind = %s, want UserDefined", value.Kind())
	}
	if name, err := value.UserDefinedTypeName(); err != nil || name != "Point" {
		t.Fatalf("UDT type = %q, %v; want Point", name, err)
	}
	for field, want := range map[string]runtime.Kind{
		"X": runtime.LongKind, "Y": runtime.DoubleKind, "Label": runtime.StringKind,
	} {
		got, err := value.Field(field)
		if err != nil {
			t.Fatal(err)
		}
		if got.Kind() != want {
			t.Errorf("origin.%s kind = %s, want %s", field, got.Kind(), want)
		}
	}
	if err := ctx.ExecuteModule("UDTModule", parseStatementsForContext("origin.X = 42: origin.Label = \"zero\"")); err != nil {
		t.Fatalf("execute UDT field writes: %v", err)
	}
	value, _ = ctx.modules["udtmodule"].variables.Get("origin")
	x, _ := value.Field("x")
	if n, _ := x.Int64(); n != 42 {
		t.Fatalf("origin.X = %d, want 42", n)
	}
}

func TestRegisterModuleInitializesNestedUDTDefaults(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Address", Fields: []*ast.VariableDeclarator{udtField("Zip", "Long")}},
			&ast.UserTypeDeclaration{Name: "Person", Fields: []*ast.VariableDeclarator{
				udtField("Name", "String"), udtField("Home", "Address"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "person", Type: udtType("Person")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT module: %v", err)
	}
	person, err := ctx.modules["nestedudt"].variables.Get("person")
	if err != nil {
		t.Fatal(err)
	}
	home, err := person.Field("Home")
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := home.UserDefinedTypeName(); name != "Address" {
		t.Fatalf("Home type = %q, want Address", name)
	}
	zip, _ := home.Field("Zip")
	if n, _ := zip.Int64(); n != 0 {
		t.Fatalf("Home.Zip = %d, want zero default", n)
	}
}

func TestRegisterModuleRejectsInvalidUDTAndRollsBackRegistry(t *testing.T) {
	tests := []struct {
		name  string
		field *ast.VariableDeclarator
	}{
		{name: "unknown field type", field: udtField("Value", "MissingType")},
		{name: "recursive value type", field: udtField("Next", "Node")},
		{name: "dimensions on scalar field", field: &ast.VariableDeclarator{Name: "Items", Type: udtType("Long"), Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "InvalidUDT", Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Node", Fields: []*ast.VariableDeclarator{test.field}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "value", Type: udtType("Node")}}},
			}}
			if err := ctx.RegisterModule(module); err == nil {
				t.Fatal("expected invalid UDT registration to fail")
			}
			if _, exists := ctx.userTypes["node"]; exists {
				t.Fatal("failed module registration leaked UDT into registry")
			}
			if _, exists := ctx.modules["invalidudt"]; exists {
				t.Fatal("failed module registration leaked module")
			}
		})
	}
}

func TestRegisterModuleRejectsDuplicateUDTName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{Name: "First", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("ID", "Long")}},
	}}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	second := &ast.Module{Name: "Second", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "record", Fields: []*ast.VariableDeclarator{udtField("Name", "String")}},
	}}
	if err := ctx.RegisterModule(second); err == nil {
		t.Fatal("expected case-insensitive duplicate UDT name to fail")
	}
}

func TestDeclaredUDTFieldAssignmentsApplyTypeConversion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "TypedUDT", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{
			udtField("X", "Long"), udtField("Caption", "String"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "point", Type: udtType("Point")}}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("TypedUDT", parseStatementsForContext("point.X = \"27\"")); err != nil {
		t.Fatalf("convert string to declared Long field: %v", err)
	}
	point, _ := ctx.modules["typedudt"].variables.Get("point")
	x, _ := point.Field("X")
	if x.Kind() != runtime.LongKind {
		t.Fatalf("Point.X kind = %s, want Long", x.Kind())
	}
	if n, _ := x.Int64(); n != 27 {
		t.Fatalf("Point.X = %d, want 27", n)
	}
	if err := ctx.ExecuteModule("TypedUDT", parseStatementsForContext("point.X = \"not-a-number\"")); err == nil {
		t.Fatal("expected invalid conversion into Long field to fail")
	}
	point, _ = ctx.modules["typedudt"].variables.Get("point")
	x, _ = point.Field("X")
	if n, _ := x.Int64(); n != 27 {
		t.Fatalf("failed assignment changed Point.X to %d; want 27", n)
	}
}

func TestDeclaredUDTFieldRejectsWrongNestedUDTType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedTypedUDT", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Address", Fields: []*ast.VariableDeclarator{udtField("Zip", "Long")}},
		&ast.UserTypeDeclaration{Name: "Person", Fields: []*ast.VariableDeclarator{udtField("Home", "Address")}},
		&ast.UserTypeDeclaration{Name: "Company", Fields: []*ast.VariableDeclarator{udtField("Code", "Long")}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "person", Type: udtType("Person")},
			{Name: "company", Type: udtType("Company")},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("NestedTypedUDT", parseStatementsForContext("person.Home = company")); err == nil {
		t.Fatal("expected assigning a different UDT type to fail")
	}
}

func TestRegisterModuleInitializesAndExecutesFixedArrayUDTFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Grid", Fields: []*ast.VariableDeclarator{
				{
					Name: "Values", Type: udtType("Long"), IsArray: true,
					Dimensions: []*ast.ArrayBound{{
						Lower: parseExpressionForContext("2"),
						Upper: parseExpressionForContext("4"),
					}},
				},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "grid", Type: udtType("Grid")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT with fixed array field: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayFields", parseStatementsForContext("grid.Values(2) = 17: grid.Values(4) = 29")); err != nil {
		t.Fatalf("assign UDT array elements: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayFields", parseStatementsForContext("grid.Values(2) = \"31\"")); err != nil {
		t.Fatalf("convert value assigned to typed UDT array element: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayFields", parseStatementsForContext("grid.Values(2) = \"invalid\"")); err == nil {
		t.Fatal("expected invalid value assigned to typed UDT array element to fail")
	}
	value, err := ctx.modules["udtarrayfields"].variables.Get("grid")
	if err != nil {
		t.Fatal(err)
	}
	values, err := value.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := values.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 2, Upper: 4}) {
		t.Fatalf("array bounds = %#v, want [2 To 4]", bounds)
	}
	for index, want := range map[int64]int64{2: 31, 3: 0, 4: 29} {
		got, err := values.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != want {
			t.Errorf("Values(%d) = %d, want %d", index, number, want)
		}
	}
}

func TestRegisterModuleSupportsDynamicUDTArrayFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "DynamicUDTArray", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{
			Name: "Values", Type: udtType("Long"), IsArray: true,
		}}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT with dynamic array field: %v", err)
	}
	if _, exists := ctx.userTypes["record"]; !exists {
		t.Fatal("registered UDT definition is missing")
	}
	value, err := ctx.modules["dynamicudtarray"].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	array, err := value.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic UDT array field must be initially unallocated")
	}
}

func TestUDTArrayFieldElementCanBePassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Grid", Fields: []*ast.VariableDeclarator{{
				Name: "Values", Type: udtType("Long"), IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Lower: parseExpressionForContext("1"),
					Upper: parseExpressionForContext("3"),
				}},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "grid", Type: udtType("Grid")}}},
			procedure("IncrementValue", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: udtType("Long")}},
				nil, "item = item + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("UDTArrayByRef", parseStatementsForContext("grid.Values(2) = 40: IncrementValue grid.Values(2)")); err != nil {
		t.Fatalf("pass UDT array element ByRef: %v", err)
	}
	ctx.procedures[normalizeIdentifier("IncrementText")] = procedure("IncrementText", ast.SubProcedure,
		[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: udtType("String")}}, nil, `item = item & "x"`)
	if _, err := ctx.Evaluate(parseExpressionForContext("IncrementText(grid.Values(2))")); err == nil {
		t.Fatal("expected ByRef String parameter to reject Long array element")
	}
	grid, err := ctx.modules["udtarraybyref"].variables.Get("grid")
	if err != nil {
		t.Fatal(err)
	}
	values, _ := grid.Field("Values")
	got, err := values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 41 {
		t.Fatalf("ByRef UDT array element = %d, want 41", number)
	}
}

func TestRegisterModuleInitializesMultidimensionalUDTArrayFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTMatrix",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Matrix", Fields: []*ast.VariableDeclarator{{
				Name: "Cells", Type: udtType("Long"), IsArray: true,
				Dimensions: []*ast.ArrayBound{
					{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")},
					{Lower: parseExpressionForContext("3"), Upper: parseExpressionForContext("4")},
				},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "matrix", Type: udtType("Matrix")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("UDTMatrix", parseStatementsForContext("matrix.Cells(2, 4) = 56")); err != nil {
		t.Fatalf("assign multidimensional UDT array element: %v", err)
	}
	matrix, _ := ctx.modules["udtmatrix"].variables.Get("matrix")
	cells, _ := matrix.Field("Cells")
	bounds, err := cells.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 2 || bounds[0] != (runtime.ArrayBound{Lower: 1, Upper: 2}) || bounds[1] != (runtime.ArrayBound{Lower: 3, Upper: 4}) {
		t.Fatalf("matrix bounds = %#v, want [1 To 2, 3 To 4]", bounds)
	}
	got, err := cells.ArrayAt([]int64{2, 4})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 56 {
		t.Fatalf("matrix.Cells(2, 4) = %d, want 56", number)
	}
}

func TestRegisterModuleValidatesUnusedUDTDeclarations(t *testing.T) {
	tests := []struct {
		name  string
		types []*ast.UserTypeDeclaration
		want  string
	}{
		{
			name: "unknown field type",
			types: []*ast.UserTypeDeclaration{{
				Name:   "UnusedRecord",
				Fields: []*ast.VariableDeclarator{udtField("Payload", "MissingRecord")},
			}},
			want: "references unknown type",
		},
		{
			name: "duplicate field names",
			types: []*ast.UserTypeDeclaration{{
				Name:   "DuplicateFields",
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long"), udtField("value", "String")},
			}},
			want: "duplicate field",
		},
		{
			name: "recursive value type",
			types: []*ast.UserTypeDeclaration{
				{Name: "First", Fields: []*ast.VariableDeclarator{udtField("Next", "Second")}},
				{Name: "Second", Fields: []*ast.VariableDeclarator{udtField("Previous", "First")}},
			},
			want: "recursive VBA UDT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.RegisterModule(&ast.Module{Name: "InvalidTypes", Declarations: []ast.Declaration{
				test.types[0],
				func() ast.Declaration {
					if len(test.types) > 1 {
						return test.types[1]
					}
					return nil
				}(),
			}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("RegisterModule error = %v, want containing %q", err, test.want)
			}
			if ctx.modules["invalidtypes"] != nil {
				t.Fatal("failed UDT validation must not register the module")
			}
			if len(ctx.userTypes) != 0 {
				t.Fatal("failed UDT validation must not publish any types")
			}
		})
	}
}

func TestRegisterModuleValidatesForwardDeclaredNestedUDTGraph(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardUDTGraph",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Envelope", Fields: []*ast.VariableDeclarator{udtField("Body", "Payload")}},
			&ast.UserTypeDeclaration{Name: "Payload", Fields: []*ast.VariableDeclarator{udtField("Count", "Long")}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register forward-declared UDT graph: %v", err)
	}
	if _, ok := ctx.userTypes["envelope"]; !ok {
		t.Fatal("Envelope declaration was not committed")
	}
	if _, ok := ctx.userTypes["payload"]; !ok {
		t.Fatal("Payload declaration was not committed")
	}
}
func TestRegisterModulesIsolatesSameNamedPrivateUDTs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{Name: "FirstTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("FirstValue", "Long"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "firstRecord", Type: udtType("Record")}}},
	}}
	second := &ast.Module{Name: "SecondTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("SecondValue", "String"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "secondRecord", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatalf("register first module: %v", err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatalf("register second module with same-named private UDT: %v", err)
	}
	firstType := ctx.modules["firsttypes"].userTypes["record"]
	secondType := ctx.modules["secondtypes"].userTypes["record"]
	if firstType == nil || secondType == nil || firstType == secondType {
		t.Fatalf("module UDT identities were not isolated: first=%p second=%p", firstType, secondType)
	}
	if _, exported := ctx.userTypes["record"]; exported {
		t.Fatal("Private UDT must not enter the project-wide public type registry")
	}
	if err := ctx.ExecuteModule("FirstTypes", parseStatementsForContext("firstRecord.FirstValue = 17")); err != nil {
		t.Fatalf("execute first module with private Record: %v", err)
	}
	if err := ctx.ExecuteModule("SecondTypes", parseStatementsForContext("secondRecord.SecondValue = \"private\"")); err != nil {
		t.Fatalf("execute second module with private Record: %v", err)
	}
	firstValue, err := ctx.modules["firsttypes"].variables.Get("firstRecord")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstValue.Field("FirstValue"); err != nil {
		t.Fatalf("first module Record shape was not preserved: %v", err)
	}
	if _, err := firstValue.Field("SecondValue"); err == nil {
		t.Fatal("first module unexpectedly resolved the second module's private field")
	}
	secondValue, err := ctx.modules["secondtypes"].variables.Get("secondRecord")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secondValue.Field("SecondValue"); err != nil {
		t.Fatalf("second module Record shape was not preserved: %v", err)
	}
	if _, err := secondValue.Field("FirstValue"); err == nil {
		t.Fatal("second module unexpectedly resolved the first module's private field")
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "NoPrivateAccess", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: udtType("Record")}}},
	}}); err == nil {
		t.Fatal("module without its own declaration must not resolve another module's Private UDT")
	}
}

func TestRegisterModuleImportsPublicUDTIntoModuleTypeScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &ast.Module{Name: "SharedTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "SharedRecord", Fields: []*ast.VariableDeclarator{
			udtField("Value", "Long"),
		}},
	}}
	consumer := &ast.Module{Name: "Consumer", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: udtType("SharedRecord")}}},
	}}
	if err := ctx.RegisterModule(library); err != nil {
		t.Fatalf("register public type module: %v", err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatalf("register consumer of public UDT: %v", err)
	}
	if ctx.modules["consumer"].userTypes["sharedrecord"] == nil {
		t.Fatal("consumer module did not receive public UDT in its type scope")
	}
	if err := ctx.ExecuteModule("Consumer", parseStatementsForContext("record.Value = 23")); err != nil {
		t.Fatalf("execute consumer using public UDT: %v", err)
	}
}

func TestModulePrivateUDTShadowsProjectPublicUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{Name: "PublicDefinitions", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("PublicValue", "Long"),
		}},
	}}); err != nil {
		t.Fatalf("register public Record: %v", err)
	}
	privateModule := &ast.Module{Name: "PrivateDefinitions", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("PrivateValue", "String"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "privateRecord", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(privateModule); err != nil {
		t.Fatalf("register private shadowing Record: %v", err)
	}
	consumer := &ast.Module{Name: "PublicConsumer", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "publicRecord", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatalf("register consumer of public Record: %v", err)
	}
	privateType := ctx.modules["privatedefinitions"].userTypes["record"]
	publicType := ctx.modules["publicconsumer"].userTypes["record"]
	if privateType == nil || publicType == nil || privateType == publicType {
		t.Fatalf("private shadow did not preserve separate declarations: private=%p public=%p", privateType, publicType)
	}
	if err := ctx.ExecuteModule("PrivateDefinitions", parseStatementsForContext("privateRecord.PrivateValue = \"local\"")); err != nil {
		t.Fatalf("execute private Record module: %v", err)
	}
	if err := ctx.ExecuteModule("PublicConsumer", parseStatementsForContext("publicRecord.PublicValue = 42")); err != nil {
		t.Fatalf("execute public Record consumer: %v", err)
	}
}


// ---- Consolidated from udt_return_execution_test.go ----

func TestByValNestedUDTFunctionReturnIsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	inner := &ast.UserTypeDeclaration{
		Name: "InnerRecord",
		Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		},
	}
	outer := &ast.UserTypeDeclaration{
		Name: "OuterRecord",
		Fields: []*ast.VariableDeclarator{
			{Name: "Inner", Type: &ast.TypeReference{Name: "InnerRecord"}},
			{Name: "Label", Type: &ast.TypeReference{Name: "String"}},
		},
	}
	module := &ast.Module{
		Name: "UDTReturns",
		Declarations: []ast.Declaration{
			inner,
			outer,
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "OuterRecord"}},
				{Name: "result", Type: &ast.TypeReference{Name: "OuterRecord"}},
			}},
			procedure("CopyRecord", ast.FunctionProcedure,
				[]*ast.Parameter{{
					Name: "value", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "OuterRecord"},
				}},
				&ast.TypeReference{Name: "OuterRecord"},
				"CopyRecord = value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}

	if err := ctx.ExecuteModule("UDTReturns", parseStatementsForContext(`
source.Inner.Count = 12
source.Label = "original"
result = CopyRecord(source)
result.Inner.Count = 99
result.Label = "changed"
`)); err != nil {
		t.Fatalf("execute UDT copy/return chain: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier("UDTReturns")].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	result, err := ctx.modules[normalizeIdentifier("UDTReturns")].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}

	assertUDTLongField := func(value runtime.Variant, path []string, want int64) {
		t.Helper()
		for _, field := range path {
			value, err = value.Field(field)
			if err != nil {
				t.Fatalf("read UDT field %s: %v", field, err)
			}
		}
		got, convertErr := runtime.Convert(value, runtime.LongKind)
		if convertErr != nil {
			t.Fatalf("convert UDT field: %v", convertErr)
		}
		number, _ := got.Int64()
		if number != want {
			t.Fatalf("UDT field %v = %d, want %d", path, number, want)
		}
	}
	assertUDTLongField(source, []string{"Inner", "Count"}, 12)
	assertUDTLongField(result, []string{"Inner", "Count"}, 99)

	sourceIdentity, err := source.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	outerIdentity, err := result.UserDefinedTypeIdentity()
	if err != nil || outerIdentity != sourceIdentity {
		t.Fatalf("returned outer UDT identity = %q, err = %v; want %q", outerIdentity, err, sourceIdentity)
	}
	sourceInner, err := source.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	sourceInnerIdentity, err := sourceInner.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}

	sourceLabel, err := source.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := sourceLabel.Text(); label != "original" {
		t.Fatalf("source.Label = %q, want original", label)
	}
	resultLabel, err := result.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := resultLabel.Text(); label != "changed" {
		t.Fatalf("result.Label = %q, want changed", label)
	}

	typeName, err := result.UserDefinedTypeName()
	if err != nil || typeName != "OuterRecord" {
		t.Fatalf("result UDT type = %q, err = %v", typeName, err)
	}
	innerValue, err := result.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	innerIdentity, err := innerValue.UserDefinedTypeIdentity()
	if err != nil || innerIdentity != sourceInnerIdentity {
		t.Fatalf("returned nested UDT identity = %q, err = %v; want %q", innerIdentity, err, sourceInnerIdentity)
	}
}

func TestUDTFunctionReturnRejectsWrongDeclaredType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTReturnTypeGuard",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "FirstRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "SecondRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "wrong", Type: &ast.TypeReference{Name: "SecondRecord"}},
			}},
			procedure("BuildFirst", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "FirstRecord"},
				"BuildFirst = wrong"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT return guard module: %v", err)
	}
	err := ctx.ExecuteModule("UDTReturnTypeGuard", parseStatementsForContext("BuildFirst()"))
	if err == nil {
		t.Fatal("expected assignment of a different UDT type to fail")
	}
}

func TestVariantFunctionReturnsUDTArrayAndPreservesNestedIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	module := &ast.Module{
		Name: "VariantUDTArrayFunctionReturn",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: outerType, IsArray: true},
				{Name: "result", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\n" +
			"records(0).Inner.Value = 41\n" +
			"result = GetRecords()\n" +
			"result(0).Inner.Value = 73",
	)); err != nil {
		t.Fatalf("execute Variant function array return: %v", err)
	}
	result, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	element, err := result.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read returned UDT array element: %v", err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	got, err := value.Int64()
	if err != nil || got != 73 {
		t.Fatalf("returned nested value = %v, %v; want 73", value, err)
	}
}


func TestVariantFunctionArrayReturnCanBePassedToByValArrayParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantArrayReturnArgument",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records",
				Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			}}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"records = Array(11, 22)",
	)); err != nil {
		t.Fatalf("initialize returned array: %v", err)
	}
	returned, err := ctx.Evaluate(parseExpressionForContext("GetRecords()"))
	if err != nil {
		t.Fatalf("evaluate array-returning function: %v", err)
	}
	if returned.Kind() != runtime.ArrayKind || !returned.IsArrayAllocated() {
		t.Fatalf("function result = %s, allocated=%t; want allocated array", returned.Kind(), returned.IsArrayAllocated())
	}
	consumer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateReturnedArray",
		Parameters: []*ast.Parameter{{
			Name: "items",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByVal,
			IsArray: true,
		}},
		Body: parseStatementsForContext("items(0) = 99"),
	}
	if _, err := ctx.invokeProcedureDeclaration(consumer, nil, []procedureArgument{{value: returned}}); err != nil {
		t.Fatalf("pass function result to ByVal array parameter: %v", err)
	}
	first, err := returned.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := first.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("ByVal parameter mutation changed function result element to %v, %v; want 11", first, valueErr)
	}
}

func TestVariantFunctionArrayReturnCanBeAssignedThenPassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantArrayReturnByRef",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
				{Name: "result", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"records = Array(11, 22)\nresult = GetRecords()",
	)); err != nil {
		t.Fatalf("assign function array result: %v", err)
	}
	moduleContext := ctx.modules[normalizeIdentifier(module.Name)]
	cell, err := moduleContext.variables.findVariable("result")
	if err != nil {
		t.Fatal(err)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	consumer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateReturnedArrayByRef",
		Parameters: []*ast.Parameter{{
			Name: "items",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByRef,
			IsArray: true,
		}},
		Body: parseStatementsForContext("items(1) = 77"),
	}
	if _, err := ctx.invokeProcedureDeclaration(consumer, nil, []procedureArgument{{
		cell: cell, value: value,
	}}); err != nil {
		t.Fatalf("pass assigned function result to ByRef array parameter: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	element, err := got.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := element.Int64(); numberErr != nil || number != 77 {
		t.Fatalf("ByRef mutation of returned array element = %v, %v; want 77", element, numberErr)
	}
}

// A Variant-returning function may return a typed UDT array. Passing that
// result directly to a strongly typed ByVal array parameter must preserve the
// element declaration identity while keeping the caller's array independent.
func TestVariantFunctionUDTArrayReturnCanBePassedToByValUDTArrayParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	recordType := &ast.TypeReference{Name: "TransferRecord"}
	module := &ast.Module{
		Name: "VariantUDTArrayByValBoundary",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "TransferRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: recordType, IsArray: true},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT array module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(3 To 3)\nrecords(3).Value = 41",
	)); err != nil {
		t.Fatalf("initialize source UDT array: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("GetRecords()"))
	if err != nil {
		t.Fatalf("evaluate Variant UDT array return: %v", err)
	}
	if returned.Kind() != runtime.ArrayKind || !returned.IsArrayAllocated() {
		t.Fatalf("function result = %s, allocated=%t; want allocated UDT array", returned.Kind(), returned.IsArrayAllocated())
	}

	consumer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateTypedRecords",
		Parameters: []*ast.Parameter{{
			Name: "items",
			Type: &ast.TypeReference{Name: "TransferRecord"},
			Passing: ast.ByVal,
			IsArray: true,
		}},
		Body: parseStatementsForContext("items(3).Value = 99"),
	}
	if _, err := ctx.invokeProcedureDeclaration(consumer, nil, []procedureArgument{{value: returned}}); err != nil {
		t.Fatalf("pass Variant function result to typed ByVal UDT array parameter: %v", err)
	}

	element, err := returned.ArrayAt([]int64{3})
	if err != nil {
		t.Fatalf("read returned UDT array element: %v", err)
	}
	identity, err := element.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatalf("read returned UDT identity: %v", err)
	}
	wantIdentity := ctx.userTypeIdentity("TransferRecord")
	if identity != wantIdentity {
		t.Fatalf("returned UDT identity = %q, want %q", identity, wantIdentity)
	}
	value, err := element.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("ByVal parameter mutation changed returned UDT value to %v, %v; want 41", value, valueErr)
	}
}

// Assigning a Variant-returned UDT array to a typed UDT array must retain its
// declared element identity so it can subsequently cross a typed ByRef call.
func TestVariantFunctionUDTArrayReturnCanBeAssignedThenPassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantUDTArrayByRefBoundary",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "TransferRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: &ast.TypeReference{Name: "TransferRecord"}, IsArray: true},
				{Name: "result", Type: &ast.TypeReference{Name: "TransferRecord"}, IsArray: true},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
			procedure("IncrementRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Type: &ast.TypeReference{Name: "TransferRecord"},
					Passing: ast.ByRef, IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "items(5).Value = items(5).Value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(5 To 5)\nrecords(5).Value = 18\nresult = GetRecords()\nIncrementRecords result",
	)); err != nil {
		t.Fatalf("execute Variant UDT array return/ByRef chain: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	result, err := state.variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	element, err := result.ArrayAt([]int64{5})
	if err != nil {
		t.Fatalf("read ByRef-mutated UDT array element: %v", err)
	}
	identity, err := element.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if want := ctx.userTypeIdentity("TransferRecord"); identity != want {
		t.Fatalf("ByRef UDT element identity = %q, want %q", identity, want)
	}
	value, err := element.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 19 {
		t.Fatalf("ByRef UDT array element value = %v, %v; want 19", value, valueErr)
	}

	records, err := state.variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	sourceElement, err := records.ArrayAt([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	sourceValue, err := sourceElement.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := sourceValue.Int64(); valueErr != nil || got != 18 {
		t.Fatalf("ByRef mutation escaped assigned array and changed source to %v, %v; want 18", sourceValue, valueErr)
	}
}

// Variant return and assignment must preserve the bounds and nested declaration
// identities of a multidimensional UDT array, while producing an independent
// destination array value.
func TestVariantFunctionMultidimensionalNestedUDTArrayReturnPreservesShapeAndIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantMultiDimNestedUDTReturn",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "InnerRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "OuterRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Inner", Type: &ast.TypeReference{Name: "InnerRecord"}},
					{Name: "Label", Type: &ast.TypeReference{Name: "String"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "OuterRecord"}, IsArray: true},
				{Name: "target", Type: &ast.TypeReference{Name: "OuterRecord"}, IsArray: true},
			}},
			procedure("BuildRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"BuildRecords = source"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT array module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source(2 To 3, 4 To 5)\nsource(3, 5).Inner.Value = 73\nsource(3, 5).Label = \"source\"\ntarget = BuildRecords()",
	)); err != nil {
		t.Fatalf("initialize and assign Variant-returned multidimensional array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	source, err := state.variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	target, err := state.variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range [][]int64{{2, 4}, {3, 5}} {
		sourceElement, sourceErr := source.ArrayAt(index)
		targetElement, targetErr := target.ArrayAt(index)
		if sourceErr != nil || targetErr != nil {
			t.Fatalf("read source/target element at %v: %v / %v", index, sourceErr, targetErr)
		}
		sourceIdentity, sourceErr := sourceElement.UserDefinedTypeIdentity()
		targetIdentity, targetErr := targetElement.UserDefinedTypeIdentity()
		wantOuter := ctx.userTypeIdentity("OuterRecord")
		if sourceErr != nil || targetErr != nil || sourceIdentity != wantOuter || targetIdentity != wantOuter {
			t.Fatalf("outer identities at %v = %q (%v), %q (%v); want %q", index, sourceIdentity, sourceErr, targetIdentity, targetErr, wantOuter)
		}
	}
	targetElement, err := target.ArrayAt([]int64{3, 5})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := targetElement.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	if got, innerErr := inner.UserDefinedTypeIdentity(); innerErr != nil || got != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("nested UDT identity = %q, %v; want %q", got, innerErr, ctx.userTypeIdentity("InnerRecord"))
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 73 {
		t.Fatalf("nested value = %v, %v; want 73", value, valueErr)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"target(3, 5).Inner.Value = 99\ntarget(3, 5).Label = \"target\"",
	)); err != nil {
		t.Fatalf("mutate assigned target array: %v", err)
	}
	sourceElement, err := source.ArrayAt([]int64{3, 5})
	if err != nil {
		t.Fatal(err)
	}
	sourceInner, err := sourceElement.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	sourceValue, err := sourceInner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := sourceValue.Int64(); valueErr != nil || got != 73 {
		t.Fatalf("target mutation changed source nested value to %v, %v; want 73", sourceValue, valueErr)
	}
	sourceLabel, err := sourceElement.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sourceLabel.Text(); got != "source" {
		t.Fatalf("target mutation changed source label to %q; want source", got)
	}
}
