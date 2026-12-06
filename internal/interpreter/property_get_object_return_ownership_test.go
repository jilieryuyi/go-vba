package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertyGetObjectReturnTransfersOwnedReferenceToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "PropertyGetOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = sourceObject")); err != nil {
		t.Fatalf("set holder property: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatalf("evaluate Property Get: %v", err)
	}
	if returned.Kind() != runtime.ObjectKind {
		t.Fatalf("Property Get result kind = %v, want Object", returned.Kind())
	}
	if state.clones != state.releases+3 {
		t.Fatalf("reference counts immediately after getter: AddRef=%d Release=%d; want three live owners (source, field, caller)", state.clones, state.releases)
	}
	object, err := returned.Object()
	if err != nil {
		t.Fatalf("read returned object: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("Property Get returned %T, want environment-owned object", object)
	}

	// Closing the caller-owned Property Get result must not invalidate the
	// source variable or the object's reference retained by the holder field.
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release caller's Property Get result: %v", err)
	}
	again, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatalf("Property Get after releasing prior result: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(again); err != nil {
		t.Fatalf("release subsequent Property Get result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("Property Get object references unbalanced after teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

func TestPropertyGetErrorReleasesLocallyAcquiredObjectReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "PropertyGetErrorCleanupHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext(
					"Dim temporary As Object\n" +
						"Set temporary = mValue\n" +
						"Err.Raise 754, \"property.get.cleanup\", \"getter failed after acquiring object\"",
				),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetErrorCleanupHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Nothing()); err != nil {
		t.Fatalf("declare observed: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatalf("declare continued: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = sourceObject")); err != nil {
		t.Fatalf("set holder property: %v", err)
	}

	// The getter acquires a local reference, then raises a VBA error before
	// assigning its return slot. Resume Next must receive the error only after
	// the procedure frame has released that local reference.
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set observed = holder.Value\n" +
			"continued = 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle getter failure: %v", err)
	}
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("caller continuation marker = %v, %v; want 1", got, valueErr)
	}
	assertErrMetadata(t, ctx, 754, "getter failed after acquiring object", "property.get.cleanup")
	assertProcedureFrameRestored(t, ctx)

	// Only the source variable and class field may still own references. The
	// temporary acquired by the failed getter must already have been released.
	if live := state.clones - state.releases; live != 2 {
		t.Fatalf("live object references after failed getter = %d (AddRef=%d Release=%d); want source + class field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object references unbalanced after failed getter teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

func TestOuterPropertyGetErrorReleasesInnerGetterTemporary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	innerModule := &ast.Module{
		Name: "ChainedGetterInner",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "ChainedGetterOuter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mInner", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext(
					"Dim temporary As Object\n" +
						"Set temporary = mInner.Value\n" +
						"Err.Raise 755, \"property.get.outer\", \"outer getter failed after inner getter\"",
				),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Inner",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mInner = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	inner, err := ctx.Evaluate(parseExpressionForContext("New ChainedGetterInner"))
	if err != nil {
		t.Fatalf("create inner instance: %v", err)
	}
	if err := ctx.DeclareVariable("inner", inner); err != nil {
		t.Fatalf("declare inner: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set inner.Value = sourceObject")); err != nil {
		t.Fatalf("set inner value: %v", err)
	}

	outer, err := ctx.Evaluate(parseExpressionForContext("New ChainedGetterOuter"))
	if err != nil {
		t.Fatalf("create outer instance: %v", err)
	}
	if err := ctx.DeclareVariable("outer", outer); err != nil {
		t.Fatalf("declare outer: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set outer.Inner = inner")); err != nil {
		t.Fatalf("set outer inner instance: %v", err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Nothing()); err != nil {
		t.Fatalf("declare observed: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatalf("declare continued: %v", err)
	}

	// The inner getter returns an owned host-object temporary. The outer getter
	// stores it in a local variable and then raises. Unwinding the outer frame
	// must release that temporary without disturbing the inner field.
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set observed = outer.Value\n" +
			"continued = 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle outer getter failure: %v", err)
	}
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("caller continuation marker = %v, %v; want 1", got, valueErr)
	}
	assertErrMetadata(t, ctx, 755, "outer getter failed after inner getter", "property.get.outer")
	assertProcedureFrameRestored(t, ctx)

	// The host object is still owned by the source variable and inner field.
	// Neither the failed outer getter nor its local temporary may retain it.
	if live := state.clones - state.releases; live != 2 {
		t.Fatalf("live host-object references after chained getter failure = %d (AddRef=%d Release=%d); want source + inner field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("chained getter object references unbalanced after teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// An object-valued Property Get used as the value of an indexed Property Set
// remains a temporary argument lease. If the setter raises before retaining
// it, unwinding must release that lease while preserving the getter's field.
func TestIndexedPropertySetFailureReleasesPropertyGetObjectTemporary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}

	factoryModule := &ast.Module{
		Name: "IndexedSetterGetterObjectFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = value"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedSetterObjectFailureSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"Err.Raise 757, \"indexed.setter.object\", \"indexed Property Set rejected object\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetterGetterObjectFactory"))
	if err != nil {
		t.Fatalf("create factory: %v", err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetterObjectFailureSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if err := ctx.DeclareVariable("factory", factory); err != nil {
		t.Fatalf("declare factory: %v", err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatalf("declare sink: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatalf("declare continuation marker: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = sourceObject")); err != nil {
		t.Fatalf("initialize getter field: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set sink.Child(1) = factory.Value\n" +
			"continued = 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle indexed setter error: %v", err)
	}
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("caller continuation marker = %v, %v; want 1", got, valueErr)
	}
	assertErrMetadata(t, ctx, 757, "indexed Property Set rejected object", "indexed.setter.object")
	assertProcedureFrameRestored(t, ctx)

	// Source variable and factory field remain the only owners. The Getter
	// result and setter's ByVal parameter must both be gone after the error.
	if live := state.clones - state.releases; live != 2 {
		t.Fatalf("live object references after indexed setter failure = %d (AddRef=%d Release=%d); want source + factory field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("indexed Property Set failure left unbalanced object references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// A successful indexed Property Set must retain its own reference to an
// object-valued Property Get result. Releasing the expression temporary must
// not invalidate the object stored by the indexed property.
func TestIndexedPropertySetRetainsPropertyGetObjectAfterTemporaryRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}

	factoryModule := &ast.Module{
		Name: "IndexedSetterSuccessObjectFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = value"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedSetterObjectSuccessSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mStored", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mStored = newValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mStored"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetterSuccessObjectFactory"))
	if err != nil {
		t.Fatalf("create factory: %v", err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetterObjectSuccessSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if err := ctx.DeclareVariable("factory", factory); err != nil {
		t.Fatalf("declare factory: %v", err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatalf("declare sink: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = sourceObject")); err != nil {
		t.Fatalf("initialize getter field: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set sink.Child(1) = factory.Value")); err != nil {
		t.Fatalf("indexed Property Set should retain getter result: %v", err)
	}

	// The expression result and setter parameter are temporary; the indexed
	// sink now owns a third durable reference alongside source and factory.
	if live := state.clones - state.releases; live != 3 {
		t.Fatalf("live references after successful indexed Property Set = %d (AddRef=%d Release=%d); want source + factory + sink", live, state.clones, state.releases)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("sink.Child(1)"))
	if err != nil {
		t.Fatalf("read object retained by indexed Property Set: %v", err)
	}
	if stored.Kind() != runtime.ObjectKind {
		t.Fatalf("indexed Property Get result kind = %s, want Object", stored.Kind())
	}
	object, err := stored.Object()
	if err != nil {
		t.Fatalf("read retained object: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("indexed Property Get returned %T, want environment-owned object", object)
	}
	if err := runtime.CloseOwnedObjectReferences(stored); err != nil {
		t.Fatalf("release indexed Property Get result: %v", err)
	}
	if live := state.clones - state.releases; live != 3 {
		t.Fatalf("live references after releasing readback temporary = %d; want three durable owners", live)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("successful indexed Property Set left unbalanced object references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Replacing an indexed property's existing object must release the displaced
// value while retaining the new Property Get result independently.
func TestIndexedPropertySetReplacementReleasesDisplacedObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	factoryModule := &ast.Module{
		Name: "IndexedReplacementObjectFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = value")},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedReplacementObjectSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mStored", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mStored = newValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType, Body: parseStatementsForContext("Set Child = mStored"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	oldState, newState := &environmentOwnedObjectState{}, &environmentOwnedObjectState{}
	for name, state := range map[string]*environmentOwnedObjectState{"oldObject": oldState, "newObject": newState} {
		if err := ctx.DeclareVariable(name, runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedReplacementObjectFactory"))
	if err != nil { t.Fatalf("create factory: %v", err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedReplacementObjectSink"))
	if err != nil { t.Fatalf("create sink: %v", err) }
	if err := ctx.DeclareVariable("factory", factory); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = oldObject\nSet sink.Child(1) = factory.Value")); err != nil {
		t.Fatalf("store initial indexed object: %v", err)
	}
	if live := oldState.clones - oldState.releases; live != 3 {
		t.Fatalf("old object owners before replacement = %d; want source + factory + sink", live)
	}
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = newObject")); err != nil {
		t.Fatalf("replace factory value: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set sink.Child(1) = factory.Value")); err != nil {
		t.Fatalf("replace indexed object: %v", err)
	}

	// The old object is now owned only by its source variable. The new object
	// is owned by its source, factory field, and indexed sink field.
	if live := oldState.clones - oldState.releases; live != 1 {
		t.Fatalf("old object live references after replacement = %d (AddRef=%d Release=%d); want source only", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones - newState.releases; live != 3 {
		t.Fatalf("new object live references after replacement = %d (AddRef=%d Release=%d); want source + factory + sink", live, newState.clones, newState.releases)
	}

	if err := ctx.Close(); err != nil { t.Fatalf("close evaluation context: %v", err) }
	if oldState.clones != oldState.releases {
		t.Fatalf("old object references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != newState.releases {
		t.Fatalf("new object references unbalanced: AddRef=%d Release=%d", newState.clones, newState.releases)
	}
}

// An object-valued Property Get used as an indexed Property Set's ByRef value
// must remain a temporary argument: a nested ByRef consumer may clear it and
// raise an error, but must not corrupt the property's backing field or leak
// the getter result during Resume Next unwinding.
func TestIndexedPropertySetGetterTemporaryNestedByRefErrorUnwinds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	factoryModule := &ast.Module{
		Name: "IndexedByRefGetterTemporaryFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	helpers := &ast.Module{
		Name: "IndexedByRefGetterTemporaryHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ClearAndRaiseIndexedValue",
				Parameters: []*ast.Parameter{{Name: "target", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set target = Nothing\nErr.Raise 761, \"indexed.property.set.byref\", \"nested setter consumer failed\""),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedByRefGetterTemporarySink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "newValue", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("ClearAndRaiseIndexedValue newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil { t.Fatalf("register classes: %v", err) }
	if err := ctx.RegisterModule(helpers); err != nil { t.Fatalf("register helpers: %v", err) }
	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil { t.Fatal(err) }
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefGetterTemporaryFactory"))
	if err != nil { t.Fatalf("create factory: %v", err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefGetterTemporarySink"))
	if err != nil { t.Fatalf("create sink: %v", err) }
	if err := ctx.DeclareVariable("factory", factory); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = sourceObject")); err != nil { t.Fatalf("initialize factory: %v", err) }
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set sink.Child(1) = factory.Value\n" +
			"continued = 1",
	)); err != nil { t.Fatalf("Resume Next should handle nested ByRef setter error: %v", err) }
	if value, resolveErr := ctx.Resolve("continued"); resolveErr == nil {
		if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
			t.Fatalf("continued = %v, %v; want 1", value, valueErr)
		}
	} else {
		t.Fatalf("resolve continuation marker: %v", resolveErr)
	}
	assertErrMetadata(t, ctx, 761, "nested setter consumer failed", "indexed.property.set.byref")
	assertProcedureFrameRestored(t, ctx)
	if live := state.clones - state.releases; live != 2 {
		t.Fatalf("live object references after nested setter failure = %d (AddRef=%d Release=%d); want source + factory field only", live, state.clones, state.releases)
	}
	if err := ctx.Execute(parseStatementsForContext("continued = 2")); err != nil {
		t.Fatalf("execute after recovered setter error: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("factory.Value"))
	if err != nil { t.Fatalf("read factory property after setter failure: %v", err) }
	if value.Kind() != runtime.ObjectKind { t.Fatalf("factory.Value kind = %s; want Object", value.Kind()) }
	if err := runtime.CloseOwnedObjectReferences(value); err != nil { t.Fatalf("release factory getter result: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if state.clones != state.releases { t.Fatalf("object references unbalanced: AddRef=%d Release=%d", state.clones, state.releases) }
}

// Clearing a Property Get temporary through a nested ByRef call on the normal
// return path must not clear the property's backing field or leak the
// temporary argument reference.
func TestIndexedPropertySetGetterTemporaryNestedByRefNormalReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	factoryModule := &ast.Module{
		Name: "IndexedByRefNormalFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	helpers := &ast.Module{
		Name: "IndexedByRefNormalHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ClearIndexedValue",
				Parameters: []*ast.Parameter{{Name: "target", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedByRefNormalSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "newValue", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("ClearIndexedValue newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatal(err)
	}
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefNormalFactory"))
	if err != nil {
		t.Fatalf("create factory: %v", err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefNormalSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if err := ctx.DeclareVariable("factory", factory); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = sourceObject")); err != nil {
		t.Fatalf("initialize factory: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set sink.Child(1) = factory.Value")); err != nil {
		t.Fatalf("execute indexed setter with nested ByRef clear: %v", err)
	}
	if live := state.clones - state.releases; live != 2 {
		t.Fatalf("live object references after normal setter return = %d (AddRef=%d Release=%d); want source + factory field only", live, state.clones, state.releases)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("factory.Value"))
	if err != nil {
		t.Fatalf("read factory property after nested ByRef clear: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("factory.Value kind = %s; want Object; nested ByRef clear must affect only the getter temporary", value.Kind())
	}
	if err := runtime.CloseOwnedObjectReferences(value); err != nil {
		t.Fatalf("release factory getter result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("normal nested ByRef return left unbalanced references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Replacing a Property Get temporary through a nested ByRef call on the
// normal return path must update only the temporary slot. The property's
// backing field must retain its original object and the replacement must not
// escape the temporary argument's lifetime.
func TestIndexedPropertySetGetterTemporaryNestedByRefReplacementNormalReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	factoryModule := &ast.Module{
		Name: "IndexedByRefReplaceFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	helpers := &ast.Module{
		Name: "IndexedByRefReplaceHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceIndexedValue",
				Parameters: []*ast.Parameter{{Name: "target", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set target = replacementObject"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedByRefReplaceSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "newValue", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("ReplaceIndexedValue newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	originalState := &environmentOwnedObjectState{}
	replacementState := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: originalState})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if err := ctx.DeclareVariable("replacementObject", runtime.ObjectValue(&environmentOwnedObject{state: replacementState})); err != nil {
		t.Fatalf("declare replacement object: %v", err)
	}
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefReplaceFactory"))
	if err != nil {
		t.Fatalf("create factory: %v", err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefReplaceSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if err := ctx.DeclareVariable("factory", factory); err != nil {
		t.Fatalf("declare factory: %v", err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatalf("declare sink: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = sourceObject")); err != nil {
		t.Fatalf("initialize factory: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set sink.Child(1) = factory.Value")); err != nil {
		t.Fatalf("execute indexed setter with nested ByRef replacement: %v", err)
	}

	if live := originalState.clones - originalState.releases; live != 2 {
		t.Fatalf("original references after normal setter return = %d (AddRef=%d Release=%d); want source + factory field", live, originalState.clones, originalState.releases)
	}
	if live := replacementState.clones - replacementState.releases; live != 1 {
		t.Fatalf("replacement references after normal setter return = %d (AddRef=%d Release=%d); want source only", live, replacementState.clones, replacementState.releases)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("factory.Value"))
	if err != nil {
		t.Fatalf("read factory property after nested ByRef replacement: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read factory property object: %v", err)
	}
	owned, ok := object.(*environmentOwnedObject)
	if !ok || owned.state != originalState {
		t.Fatalf("factory.Value object = %T; want original backing object", object)
	}
	if err := runtime.CloseOwnedObjectReferences(value); err != nil {
		t.Fatalf("release factory getter result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if originalState.clones != originalState.releases {
		t.Fatalf("original object references unbalanced: AddRef=%d Release=%d", originalState.clones, originalState.releases)
	}
	if replacementState.clones != replacementState.releases {
		t.Fatalf("replacement object references unbalanced: AddRef=%d Release=%d", replacementState.clones, replacementState.releases)
	}
}

// A replacement made through a nested ByRef Property Set argument must be
// released when that nested call raises and the caller handles the error.
func TestIndexedPropertySetGetterTemporaryNestedByRefReplacementErrorUnwinds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	factoryModule := &ast.Module{
		Name: "IndexedByRefReplaceErrorFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	helpers := &ast.Module{
		Name: "IndexedByRefReplaceErrorHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{Name: "target", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set target = replacementObject\nErr.Raise 762, \"property.set.byref.replace\", \"nested replacement failed\""),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "IndexedByRefReplaceErrorSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "newValue", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("ReplaceThenFail newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	originalState := &environmentOwnedObjectState{}
	replacementState := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: originalState})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if err := ctx.DeclareVariable("replacementObject", runtime.ObjectValue(&environmentOwnedObject{state: replacementState})); err != nil {
		t.Fatalf("declare replacement object: %v", err)
	}
	factory, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefReplaceErrorFactory"))
	if err != nil {
		t.Fatalf("create factory: %v", err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefReplaceErrorSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if err := ctx.DeclareVariable("factory", factory); err != nil {
		t.Fatalf("declare factory: %v", err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatalf("declare sink: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatalf("declare continuation marker: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set factory.Value = sourceObject")); err != nil {
		t.Fatalf("initialize factory: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set sink.Child(1) = factory.Value\n" +
			"continued = 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle nested replacement failure: %v", err)
	}
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("caller continuation marker = %v, %v; want 1", value, valueErr)
	}
	assertErrMetadata(t, ctx, 762, "nested replacement failed", "property.set.byref.replace")
	assertProcedureFrameRestored(t, ctx)
	if live := originalState.clones - originalState.releases; live != 2 {
		t.Fatalf("original references after error unwind = %d (AddRef=%d Release=%d); want source + factory field", live, originalState.clones, originalState.releases)
	}
	if live := replacementState.clones - replacementState.releases; live != 1 {
		t.Fatalf("replacement references after error unwind = %d (AddRef=%d Release=%d); want source only", live, replacementState.clones, replacementState.releases)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("factory.Value"))
	if err != nil {
		t.Fatalf("read factory property after nested ByRef error: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read factory property object: %v", err)
	}
	owned, ok := object.(*environmentOwnedObject)
	if !ok || owned.state != originalState {
		t.Fatalf("factory.Value object = %T; want original backing object", object)
	}
	if err := runtime.CloseOwnedObjectReferences(value); err != nil {
		t.Fatalf("release factory getter result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if originalState.clones != originalState.releases {
		t.Fatalf("original object references unbalanced: AddRef=%d Release=%d", originalState.clones, originalState.releases)
	}
	if replacementState.clones != replacementState.releases {
		t.Fatalf("replacement object references unbalanced: AddRef=%d Release=%d", replacementState.clones, replacementState.releases)
	}
}
