package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"strings"
	"testing"
)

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

	before, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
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
	after, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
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
