package interpreter

import (
"errors"
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/runtime"
"github.com/jilieryuyi/go-vba/internal/semantic"
"reflect"
"strings"
"testing"
)

func TestHostProcedureRepeatedReDimPreserveCommitsFinalArrayMetadataOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRepeatedReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeTwice", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: ReDim Preserve values(-1 To 5): values(5) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "repeated-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayRepeatedReDim", "ResizeTwice", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke procedure with repeated ReDim Preserve: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot and one final commit", storage.reads, storage.writes)
	}

	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 5}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host arguments = %#v, want one array value", updated)
	}
	updatedBounds, updatedBoundsErr := updated[0].Value.ArrayBounds()
	if updatedBoundsErr != nil || !reflect.DeepEqual(updatedBounds, wantBounds) {
		t.Fatalf("updated argument bounds = %#v, %v; want %#v", updatedBounds, updatedBoundsErr, wantBounds)
	}

	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44, 5: 66} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestHostProcedureRepeatedReDimPreserveRollsBackAfterLaterArgumentWriteFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRepeatedReDimRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeTwiceThenTouch", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: ReDim Preserve values(-1 To 5): values(5) = 66: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for index, number := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		if err := value.SetArrayAt([]int64{index}, runtime.Long(int32(number))); err != nil {
			t.Fatalf("initialize element %d: %v", index, err)
		}
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "repeated-redim-rollback-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}
	writeFailure := errors.New("marker write failed after repeated ReDim")
	events := make([]string, 0, 1)
	marker := &transactionalHostScalarReference{
		identity: "repeated-redim-rollback-marker",
		value: runtime.Long(5),
		failAt: map[int]error{1: writeFailure},
		events: &events,
		name: "marker",
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayRepeatedReDimRollback", "ResizeTwiceThenTouch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil {
		t.Fatal("expected later marker write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v; want marker failure at argument 2", writeErr)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("rollback state = %#v; successful compensation must leave storage consistent", writeErr)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("Host array reads/writes = %d/%d, want one snapshot and commit plus rollback", storage.reads, storage.writes)
	}
	if marker.writes != 2 {
		t.Fatalf("marker writes = %d, want the failed write plus one compensating write", marker.writes)
	}
	assertHostArrayRestored(t, storage)
	if !reflect.DeepEqual(storage.metadata, initialMetadata) {
		t.Fatalf("restored Host metadata = %#v, want %#v", storage.metadata, initialMetadata)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker value = %d, want original 5", got)
	}
}


func TestHostProcedureMultiDimensionalReDimPreserveChangesOnlyLastDimension(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayMultiDimensionalReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("GrowLastDimension", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}}},
			}, nil, "ReDim Preserve values(0 To 1, 1 To 4): values(1, 4) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 1, Upper: 2}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{0, 1}, 11},
		{[]int64{0, 2}, 12},
		{[]int64{1, 1}, 21},
		{[]int64{1, 2}, 22},
	} {
		if err := value.SetArrayAt(item.index, runtime.Long(int32(item.value))); err != nil {
			t.Fatalf("initialize element %v: %v", item.index, err)
		}
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-2d-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "multidimensional-redim-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayMultiDimensionalReDim", "GrowLastDimension", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke multidimensional ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 1, Upper: 4}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{0, 1}, 11},
		{[]int64{0, 2}, 12},
		{[]int64{1, 1}, 21},
		{[]int64{1, 2}, 22},
		{[]int64{1, 4}, 66},
	} {
		got, getErr := storage.value.ArrayAt(item.index)
		if getErr != nil {
			t.Fatalf("read element %v: %v", item.index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != item.value {
			t.Fatalf("element %v = %v, %v; want %d", item.index, got, numberErr, item.value)
		}
	}
	if len(updated) != 1 {
		t.Fatalf("updated arguments = %d, want 1", len(updated))
	}
}

func TestHostProcedureMultiDimensionalReDimPreserveRejectsNonFinalDimensionChange(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayInvalidMultiDimensionalReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("GrowFirstDimension", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}}},
			}, nil, "ReDim Preserve values(0 To 2, 1 To 2)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 1, Upper: 2}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1, 2}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-2d-invalid-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "invalid-multidimensional-redim-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayInvalidMultiDimensionalReDim", "GrowFirstDimension", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err == nil {
		t.Fatal("expected ReDim Preserve to reject changing a non-final dimension")
	}
	if storage.reads != 1 || storage.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot and no write", storage.reads, storage.writes)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, initialBounds) {
		t.Fatalf("Host bounds after rejected ReDim = %#v, %v; want %#v", gotBounds, boundsErr, initialBounds)
	}
	if !reflect.DeepEqual(storage.metadata, initialMetadata) {
		t.Fatalf("Host metadata changed after rejected ReDim: got %#v, want %#v", storage.metadata, initialMetadata)
	}
	got, getErr := storage.value.ArrayAt([]int64{1, 2})
	if getErr != nil {
		t.Fatalf("read original element: %v", getErr)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 22 {
		t.Fatalf("original element = %v, %v; want 22", got, numberErr)
	}
}


func TestHostProcedureThreeDimensionalReDimPreserveKeepsNonZeroLowerBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayThreeDimensionalReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("GrowLastDimension", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}, {}, {}}},
			}, nil, "ReDim Preserve values(-1 To 0, 2 To 3, -2 To 1): values(0, 3, 1) = 631"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
		{Lower: -2, Upper: 0},
	}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{-1, 2, -2}, 122},
		{[]int64{0, 3, 0}, 330},
	} {
		if err := value.SetArrayAt(item.index, runtime.Long(int32(item.value))); err != nil {
			t.Fatalf("initialize element %v: %v", item.index, err)
		}
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-3d-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "three-dimensional-redim-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayThreeDimensionalReDim", "GrowLastDimension", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke three-dimensional ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
		{Lower: -2, Upper: 1},
	}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for _, item := range []struct {
		index []int64
		value int64
	}{
		{[]int64{-1, 2, -2}, 122},
		{[]int64{0, 3, 0}, 330},
		{[]int64{0, 3, 1}, 631},
	} {
		got, getErr := storage.value.ArrayAt(item.index)
		if getErr != nil {
			t.Fatalf("read element %v: %v", item.index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != item.value {
			t.Fatalf("element %v = %v, %v; want %d", item.index, got, numberErr, item.value)
		}
	}
}


func TestHostProcedureReDimPreserveRetainsUDTElementDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayUDTPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			procedure("GrowRecords", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: udtType("Record"), Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 2): values(2).Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("UDT declaration identity is empty")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	value, err := runtime.ArrayWithBounds(initialBounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	first := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(11),
	})
	if err := value.SetArrayAt([]int64{-1}, first); err != nil {
		t.Fatalf("initialize UDT element: %v", err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: defaultValue,
		Bounds: initialBounds,
		ElementTypeIdentity: identity,
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "udt-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayUDTPreserve", "GrowRecords", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke UDT array ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 0, 1: 0, 2: 99} {
		element, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read UDT element %d: %v", index, getErr)
		}
		gotIdentity, identityErr := element.UserDefinedTypeIdentity()
		if identityErr != nil || gotIdentity != identity {
			t.Fatalf("element %d UDT identity = %q, %v; want %q", index, gotIdentity, identityErr, identity)
		}
		field, fieldErr := element.Field("Value")
		if fieldErr != nil {
			t.Fatalf("read UDT field at %d: %v", index, fieldErr)
		}
		got, numberErr := field.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("element %d Value = %d, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestHostProcedureReDimPreserveRetainsEnumElementDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayEnumPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Name: "Mode",
				Access: ast.PublicAccess,
				Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "current", Type: &ast.TypeReference{Name: "Mode"}},
			}},
			procedure("GrowModes", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 2): values(2) = 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	cell, err := ctx.modules["hostarrayenumpreserve"].variables.findVariable("current")
	if err != nil {
		t.Fatal(err)
	}
	enumDefault, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	enumName, identity, ok := enumDefault.EnumType()
	if !ok || !strings.EqualFold(enumName, "Mode") || identity == "" {
		t.Fatalf("Enum declaration metadata = %q, %q, %v", enumName, identity, ok)
	}
	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	value, err := runtime.ArrayWithBounds(initialBounds, enumDefault)
	if err != nil {
		t.Fatal(err)
	}
	first, err := runtime.Long(1).WithEnumType(enumName, identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, first); err != nil {
		t.Fatalf("initialize Enum element: %v", err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: enumDefault,
		Bounds: initialBounds,
		ElementTypeIdentity: identity,
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "enum-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayEnumPreserve", "GrowModes", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke Enum array ReDim Preserve: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	for index, want := range map[int64]int64{-1: 1, 0: 0, 1: 0, 2: 2} {
		element, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Enum element %d: %v", index, getErr)
		}
		gotName, gotIdentity, tagged := element.EnumType()
		if !tagged || !strings.EqualFold(gotName, enumName) || gotIdentity != identity {
			t.Fatalf("element %d Enum identity = %q/%q/%v; want %q", index, gotName, gotIdentity, tagged, identity)
		}
		got, numberErr := element.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("element %d = %d, %v; want %d", index, got, numberErr, want)
		}
	}
}
