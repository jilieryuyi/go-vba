package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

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
	assertProcedureFrameRestored(t, ctx)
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
	assertProcedureFrameRestored(t, ctx)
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

	before, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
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
	after, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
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
