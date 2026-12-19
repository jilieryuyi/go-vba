package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/property_get_byref_forwarding_test.go
// Property Get index arguments are ordinary VBA procedure parameters: a ByRef
// index must alias the caller's l-value, including when forwarded to another
// procedure from inside the accessor.
func TestIndexedPropertyGetForwardsByRefArgumentToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Advance",
				Parameters: []*ast.Parameter{{
					Name: "position", Type: longType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("position = position + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("Advance index\nItem = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefForwarding"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("item.Item(indexValue)"))
	if err != nil {
		t.Fatalf("evaluate indexed Property Get: %v", err)
	}
	if value, valueErr := got.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("Property Get result = %v, %v; want 41", got, valueErr)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := index.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("caller indexValue = %v, %v; want 41 after forwarded ByRef mutation", index, valueErr)
	}
}


// ByRef index writes performed by a Property Get remain visible when a later
// statement in the accessor raises an error. The failed read does not roll
// back mutations that have already happened through the caller's alias.
func TestIndexedPropertyGetByRefWritebackSurvivesAccessorError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefErrorWriteback",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("index = index + 1\nMissingGetContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefErrorWriteback"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("item.Item(indexValue)")); err == nil {
		t.Fatal("expected Property Get continuation error")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatalf("read caller index after failed Property Get: %v", err)
	}
	if got, convErr := index.Int64(); convErr != nil || got != 41 {
		t.Fatalf("indexValue = %v, %v; want 41 because completed ByRef writes are not rolled back by a later accessor error", index, convErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// A named omitted Optional slot must not shift a later named ByRef Property
// Get index. The later argument must still alias caller storage.
func TestIndexedPropertyGetNamedOmissionPreservesLaterByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "NamedOmissionByRefPropertyGet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Optional: true, Default: parseExpressionForContext("6"), Passing: ast.ByVal},
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("0"), Passing: ast.ByRef},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("index = index + row\nItem = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedOmissionByRefPropertyGet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("indexValue", runtime.Long(10)); err != nil { t.Fatal(err) }

	got, err := ctx.Evaluate(parseExpressionForContext("item.Item(row:=, index:=indexValue)"))
	if err != nil { t.Fatalf("evaluate named omitted Property Get: %v", err) }
	if value, valueErr := got.Int64(); valueErr != nil || value != 16 {
		t.Fatalf("Property Get result = %v, %v; want 16", got, valueErr)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil { t.Fatal(err) }
	if value, valueErr := index.Int64(); valueErr != nil || value != 16 {
		t.Fatalf("caller indexValue = %v, %v; want 16 after ByRef mutation", index, valueErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_get_byref_resume_next_error_test.go
// A Property Get accessor failure must be handled by the caller's active
// On Error Resume Next, while already completed ByRef index writes stay visible.
func TestIndexedPropertyGetByRefAccessorErrorFlowsThroughResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefResumeNext",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("index = index + 1\nMissingGetContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	callerModule := &ast.Module{
		Name: "IndexedGetByRefResumeNextCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ReadItem", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"observed = item.Item(indexValue)\n"+
					"capturedNumber = Err.Number\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(callerModule); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefResumeNext"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": instance,
		"indexValue": runtime.Long(40),
		"observed": runtime.Long(int32(-1)),
		"capturedNumber": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ReadItem")); err != nil {
		t.Fatalf("On Error Resume Next should handle Property Get accessor failure: %v", err)
	}

	for name, want := range map[string]int64{
		"indexValue": 41,
		"observed": -1,
		"continued": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	captured, err := ctx.Resolve("capturedNumber")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Errorf("captured Err.Number = %v, %v; want a non-zero accessor error", captured, numberErr)
	}

	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after Resume Next")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_get_object_identity_test.go
// Property Get returning an object must preserve the referenced instance.
// Mutating a public member through the returned property value must therefore
// be observable when the same child is read through its original variable.
func TestPropertyGetObjectResultPreservesInstanceIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childModule := &ast.Module{
		Name: "PropertyGetIdentityChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	holderModule := &ast.Module{
		Name: "PropertyGetIdentityHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, holderModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	child, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetIdentityChild"))
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetIdentityHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatalf("store child through Property Set: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Child.Value = 73")); err != nil {
		t.Fatalf("mutate child through Property Get result: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("child.Value"))
	if err != nil {
		t.Fatalf("read original child: %v", err)
	}
	if value, convErr := runtime.Convert(got, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := value.Int64(); number != 73 {
		t.Fatalf("original child.Value = %v; want 73; Property Get must preserve object identity", got)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_get_object_return_ownership_test.go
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

// Source: internal/interpreter/property_get_optional_byref_nested_forwarding_test.go
// Property Get must retain the local-vs-caller storage distinction when an
// Optional ByRef default is forwarded through another ByRef procedure.
func TestPropertyGetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalGetNestedByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
				ReturnType: variantType,
				Body: parseStatementsForContext("Advance index\nmCaptured = index\nValue = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalGetNestedByRefForwarding"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil { t.Fatal(err) }

	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatalf("get with omitted default: %v", err) }
	if got, e := value.Int64(); e != nil || got != 11 { t.Fatalf("omitted result = %v (%v), want 11", value, e) }
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 30 { t.Fatalf("callerIndex = %v (%v), want 30", caller, e) }

	value, err = ctx.Evaluate(parseExpressionForContext("item.Value(callerIndex)"))
	if err != nil { t.Fatalf("get with supplied ByRef variable: %v", err) }
	if got, e := value.Int64(); e != nil || got != 31 { t.Fatalf("supplied result = %v (%v), want 31", value, e) }
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 31 { t.Fatalf("callerIndex after supplied forwarding = %v (%v), want 31", caller, e) }
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_get_optional_byref_variant_default_test.go
// Property Get follows the same Optional Variant ByRef default rule as Let
// and Set: omitted defaults are local, supplied variables remain aliased.
func TestPropertyGetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertyGet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: variantType, Optional: true,
					Default: parseExpressionForContext("10"), Passing: ast.ByRef,
				}},
				ReturnType: variantType,
				Body: parseStatementsForContext("index = index + 1\nValue = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertyGet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("invoke Property Get with omitted Optional Variant default: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 11 {
		t.Fatalf("omitted default result = %v (%v), want 11", value, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	value, err = ctx.Evaluate(parseExpressionForContext("item.Value(indexValue)"))
	if err != nil {
		t.Fatalf("invoke Property Get with supplied Optional ByRef Variant: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 21 {
		t.Fatalf("supplied ByRef result = %v (%v), want 21", value, convErr)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
}

// Source: internal/interpreter/property_get_parenthesized_byref_error_unwind_test.go
// Parenthesizing a ByRef actual forces an argument temporary in VBA. A
// recursive indexed Property Get may mutate that temporary before failing,
// but those writes must not escape into the caller's storage cell.
func TestIndexedPropertyGetParenthesizedByRefTemporaryStaysIsolatedOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ParenthesizedIndexedGetByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.PropertyGetProcedure,
			Name: "Item",
			Parameters: []*ast.Parameter{{
				Name: "index", Type: longType, Passing: ast.ByRef,
			}},
			ReturnType: longType,
			Body: parseStatementsForContext(
				"AdvanceParenthesizedIndex index, 3\n"+
					"Item = index",
			),
		}},
	}
	helpers := &ast.Module{
		Name: "ParenthesizedIndexedGetHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AdvanceParenthesizedIndex", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"index = index + 1\n"+
					"If depth > 1 Then AdvanceParenthesizedIndex index, depth - 1\n"+
					"If depth = 1 Then Err.Raise 7, \"parenthesized.index.deepest\", \"temporary Property Get index failure\""),
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register recursive helper: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedIndexedGetByRef"))
	if err != nil {
		t.Fatalf("create Property Get instance: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": instance,
		"indexValue": runtime.Long(40),
		"observed": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	caller := &ast.Module{
		Name: "ParenthesizedIndexedGetCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ReadIndexedValue", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"observed = item.Item((indexValue))\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReadIndexedValue")); err != nil {
		t.Fatalf("caller Resume Next should handle recursive accessor error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 40,
		"observed": -1,
		"continued": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 7, "temporary Property Get index failure", "parenthesized.index.deepest")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive Property Get unwind")
	}
}

// Source: internal/interpreter/property_get_recursive_byref_error_unwind_test.go
// A ByRef index enters through an indexed Property Get, is forwarded through
// recursive procedure activations, and is mutated before the deepest frame
// raises. Resume Next at the caller must observe the completed writes without
// leaking the accessor's execution or error-handler frame.
func TestIndexedPropertyGetByRefIndexSurvivesRecursiveErrorUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "RecursiveIndexedGetByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"AdvanceRecursiveIndex index, 3\n" +
						"Item = index",
				),
			},
		},
	}
	helpers := &ast.Module{
		Name: "RecursiveIndexedGetByRefHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AdvanceRecursiveIndex", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"index = index + 1\n"+
					"If depth > 1 Then AdvanceRecursiveIndex index, depth - 1\n"+
					"If depth = 1 Then Err.Raise 7, \"recursive.index.deepest\", \"recursive Property Get index failure\""),
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register recursive helper: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New RecursiveIndexedGetByRef"))
	if err != nil {
		t.Fatalf("create Property Get instance: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": instance,
		"indexValue": runtime.Long(40),
		"observed": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	caller := &ast.Module{
		Name: "RecursiveIndexedGetByRefCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ReadIndexedValue", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"observed = item.Item(indexValue)\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("ReadIndexedValue")); err != nil {
		t.Fatalf("caller Resume Next should handle recursive accessor error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 43,
		"observed": -1,
		"continued": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 7, "recursive Property Get index failure", "recursive.index.deepest")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive Property Get unwind")
	}
}

// Source: internal/interpreter/property_get_set_optional_byref_accessor_handler_test.go
// Property Get and Property Set must keep their own On Error handler while a
// nested call mutates a forwarded Optional Variant ByRef argument and fails.
func TestPropertyGetAndSetOptionalByRefAccessorOwnHandler(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	tests := []struct {
		name         string
		kind         ast.ProcedureKind
		property     string
		returnType   *ast.TypeReference
		parameters   []*ast.Parameter
		omittedCall  string
		suppliedCall string
		body         string
	}{
		{
			name: "Property Get", kind: ast.PropertyGetProcedure, property: "Value",
			returnType:   variantType,
			parameters:   []*ast.Parameter{{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
			omittedCall:  "observed = item.Value",
			suppliedCall: "observed = item.Value(callerValue)",
			body:         "On Error GoTo Handler\nMutateThenRaise index\nValue = mCaptured\nExit Property\nHandler:\nmHandledNumber = Err.Number\nResume Next",
		},
		{
			name: "Property Set", kind: ast.PropertySetProcedure, property: "Child",
			parameters: []*ast.Parameter{
				{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
				{Name: "newValue", Type: objectType, Passing: ast.ByVal},
			},
			omittedCall:  "Set item.Child = child",
			suppliedCall: "Set item.Child(index:=callerValue) = child",
			body:         "On Error GoTo Handler\nMutateThenRaise index\nExit Property\nHandler:\nmHandledNumber = Err.Number\nResume Next",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			module := &ast.Module{
				Name: "OptionalByRefAccessorOwnHandler",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
						{Name: "mCaptured", Type: variantType},
						{Name: "mHandledNumber", Type: longType},
					}},
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure, Name: "MutateThenRaise",
						Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
						Body:       parseStatementsForContext("target = target + 1\nmCaptured = target\nErr.Raise 723, \"property.accessor.nested\", \"nested mutation failed\""),
					},
					&ast.ProcedureDeclaration{
						Kind: tt.kind, Name: tt.property, ReturnType: tt.returnType,
						Parameters: tt.parameters, Body: parseStatementsForContext(tt.body),
					},
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
						Body: parseStatementsForContext("Captured = mCaptured"),
					},
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyGetProcedure, Name: "HandledNumber", ReturnType: longType,
						Body: parseStatementsForContext("HandledNumber = mHandledNumber"),
					},
				},
			}
			if err := ctx.RegisterClassModule(module); err != nil {
				t.Fatalf("register class: %v", err)
			}
			instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefAccessorOwnHandler"))
			if err != nil {
				t.Fatalf("create class: %v", err)
			}
			if err := ctx.DeclareVariable("item", instance); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			for name, value := range map[string]runtime.Variant{
				"omittedCaptured":    runtime.Long(0),
				"callerAfterOmitted": runtime.Long(0),
				"suppliedCaptured":   runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}

			program := parseStatementsForContext(
				tt.omittedCall + "\n" +
					"omittedCaptured = item.Captured\n" +
					"callerAfterOmitted = callerValue\n" +
					tt.suppliedCall + "\n" +
					"suppliedCaptured = item.Captured",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("accessor handler should consume nested errors: %v", err)
			}

			for name, want := range map[string]int64{
				"omittedCaptured":    11,
				"callerAfterOmitted": 30,
				"suppliedCaptured":   31,
				"callerValue":        31,
				"item.HandledNumber": 723,
			} {
				value, readErr := ctx.Evaluate(parseExpressionForContext(name))
				if readErr != nil {
					t.Fatalf("read %s: %v", name, readErr)
				}
				if got, convErr := value.Int64(); convErr != nil || got != want {
					t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
				}
			}
			assertProcedureFrameRestoredWithoutHandler(t, ctx)
			if ctx.resumeState.handlerActive {
				t.Fatal("accessor handler state leaked into caller")
			}
		})
	}
}

// Source: internal/interpreter/property_get_udt_object_ownership_test.go
func TestPropertyGetUDTTransfersNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Record",
				ReturnType: variantType,
				Body: parseStatementsForContext("Record = mRecord"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyLetProcedure,
				Name: "Record",
				Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("mRecord = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	nested := runtime.UserDefinedValueWithIdentity("NestedRecord", "property-get-nested-udt-ownership", map[string]runtime.Variant{
		"Grandchild": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	item := runtime.UserDefinedValueWithIdentity("OwnershipItem", "property-get-array-item-ownership", map[string]runtime.Variant{
		"ItemObject": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	items := runtime.ArrayWithLowerBound([]runtime.Variant{item}, 1)
	record := runtime.UserDefinedValueWithIdentity("OwnershipRecord", "property-get-udt-ownership", map[string]runtime.Variant{
		"Marker": runtime.Long(23),
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: state}),
		"Nested": nested,
		"Items": items,
	})
	if err := ctx.DeclareVariable("sourceRecord", record); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("assign UDT through Property Let: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("holder.Record"))
	if err != nil {
		t.Fatalf("evaluate UDT-valued Property Get: %v", err)
	}
	fields, err := returned.Fields()
	if err != nil {
		t.Fatalf("read returned UDT fields: %v", err)
	}
	if marker, err := fields["Marker"].Int64(); err != nil || marker != 23 {
		t.Fatalf("returned UDT marker = %d, err=%v; want 23", marker, err)
	}
	object, err := fields["Child"].Object()
	if err != nil {
		t.Fatalf("read nested object from returned UDT: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("returned UDT child has type %T, want environment-owned object", object)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read nested UDT: %v", err)
	}
	if _, err := nestedFields["Grandchild"].Object(); err != nil {
		t.Fatalf("read object from nested UDT: %v", err)
	}
	arrayItem, err := fields["Items"].ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read UDT array item at its non-zero lower bound: %v", err)
	}
	arrayItemFields, err := arrayItem.Fields()
	if err != nil {
		t.Fatalf("read UDT array item fields: %v", err)
	}
	if _, err := arrayItemFields["ItemObject"].Object(); err != nil {
		t.Fatalf("read object from UDT array item: %v", err)
	}

	// The returned UDT owns its nested object reference independently of the
	// source variable and the class field.
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release returned UDT: %v", err)
	}
	again, err := ctx.Evaluate(parseExpressionForContext("holder.Record"))
	if err != nil {
		t.Fatalf("read Property Get after releasing previous UDT: %v", err)
	}
	againFields, err := again.Fields()
	if err != nil {
		t.Fatalf("read subsequent UDT fields: %v", err)
	}
	if _, err := againFields["Child"].Object(); err != nil {
		t.Fatalf("subsequent UDT object reference is invalid: %v", err)
	}
	againNested, err := againFields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read subsequent nested UDT: %v", err)
	}
	if _, err := againNested["Grandchild"].Object(); err != nil {
		t.Fatalf("subsequent nested UDT object reference is invalid: %v", err)
	}
	againItem, err := againFields["Items"].ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read subsequent UDT array item: %v", err)
	}
	againItemFields, err := againItem.Fields()
	if err != nil {
		t.Fatalf("read subsequent UDT array item fields: %v", err)
	}
	if _, err := againItemFields["ItemObject"].Object(); err != nil {
		t.Fatalf("subsequent UDT array object reference is invalid: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(again); err != nil {
		t.Fatalf("release subsequent UDT: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("nested UDT object references unbalanced after teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Assigning a UDT-valued Property Get directly into a local Variant must
// retain every nested object reference independently of the getter temporary.
func TestPropertyGetUDTAssignmentRetainsNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTAssignmentOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Record", ReturnType: variantType, Body: parseStatementsForContext("Record = mRecord")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Record", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mRecord = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &environmentOwnedObjectState{}
	nested := runtime.UserDefinedValueWithIdentity("AssignmentNested", "property-get-assignment-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	record := runtime.UserDefinedValueWithIdentity("AssignmentRecord", "property-get-assignment-record", map[string]runtime.Variant{
		"Marker": runtime.Long(31),
		"Nested": nested,
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	if err := ctx.DeclareVariable("sourceRecord", record); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	if err := ctx.DeclareVariable("copied", runtime.Empty()); err != nil {
		t.Fatalf("declare destination Variant: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTAssignmentOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("initialize holder UDT property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("copied = holder.Record")); err != nil {
		t.Fatalf("assign Property Get result to local Variant: %v", err)
	}
	if live := state.clones - state.releases; live != 6 {
		t.Fatalf("live nested references after direct UDT assignment = %d (AddRef=%d Release=%d); want source + property + local Variant ownership for two object leaves", live, state.clones, state.releases)
	}
	copied, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read assigned local Variant after getter temporary cleanup: %v", err)
	}
	fields, err := copied.Fields()
	if err != nil {
		t.Fatalf("read assigned UDT fields: %v", err)
	}
	if _, err := fields["Direct"].Object(); err != nil {
		t.Fatalf("read direct object field: %v", err)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read nested UDT field: %v", err)
	}
	if _, err := nestedFields["Child"].Object(); err != nil {
		t.Fatalf("read nested object field: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(copied); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("direct UDT Property Get assignment left unbalanced references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Replacing a local Variant containing a UDT must release all displaced
// nested object leaves before the Property Get result becomes its new value.
func TestPropertyGetUDTAssignmentReleasesDisplacedNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTReplaceOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Record", ReturnType: variantType, Body: parseStatementsForContext("Record = mRecord")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Record", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mRecord = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	oldState := &environmentOwnedObjectState{}
	newState := &environmentOwnedObjectState{}
	oldNested := runtime.UserDefinedValueWithIdentity("OldNested", "property-get-udt-replace-old-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: oldState}),
	})
	oldRecord := runtime.UserDefinedValueWithIdentity("OldRecord", "property-get-udt-replace-old", map[string]runtime.Variant{
		"Nested": oldNested,
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: oldState}),
	})
	newNested := runtime.UserDefinedValueWithIdentity("NewNested", "property-get-udt-replace-new-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: newState}),
	})
	newRecord := runtime.UserDefinedValueWithIdentity("NewRecord", "property-get-udt-replace-new", map[string]runtime.Variant{
		"Nested": newNested,
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: newState}),
	})
	if err := ctx.DeclareVariable("sourceRecord", newRecord); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	if err := ctx.DeclareVariable("copied", oldRecord); err != nil {
		t.Fatalf("declare pre-existing destination UDT: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTReplaceOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("initialize holder UDT property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("copied = holder.Record")); err != nil {
		t.Fatalf("replace destination UDT from Property Get: %v", err)
	}
	if live := oldState.clones - oldState.releases; live != 0 {
		t.Fatalf("displaced UDT object references remain live = %d (AddRef=%d Release=%d); want 0", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones - newState.releases; live != 6 {
		t.Fatalf("replacement UDT object references = %d (AddRef=%d Release=%d); want source + property + destination for two leaves", live, newState.clones, newState.releases)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read replacement UDT: %v", err)
	}
	fields, err := result.Fields()
	if err != nil {
		t.Fatalf("read replacement UDT fields: %v", err)
	}
	if _, err := fields["Direct"].Object(); err != nil {
		t.Fatalf("read replacement direct object: %v", err)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read replacement nested UDT: %v", err)
	}
	if _, err := nestedFields["Child"].Object(); err != nil {
		t.Fatalf("read replacement nested object: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if oldState.clones != oldState.releases {
		t.Fatalf("displaced UDT references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != newState.releases {
		t.Fatalf("replacement UDT references unbalanced: AddRef=%d Release=%d", newState.clones, newState.releases)
	}
}

// A handled VBA error after assignment must not release the destination's
// newly retained object graph or restore the displaced value.
func TestPropertyGetUDTAssignmentSurvivesSubsequentResumeNextError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTResumeNextOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Record", ReturnType: variantType, Body: parseStatementsForContext("Record = mRecord")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Record", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mRecord = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &environmentOwnedObjectState{}
	nested := runtime.UserDefinedValueWithIdentity("ResumeNextNested", "property-get-resume-next-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	record := runtime.UserDefinedValueWithIdentity("ResumeNextRecord", "property-get-resume-next-record", map[string]runtime.Variant{
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: state}),
		"Nested": nested,
	})
	if err := ctx.DeclareVariable("sourceRecord", record); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	if err := ctx.DeclareVariable("copied", runtime.Empty()); err != nil {
		t.Fatalf("declare destination Variant: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTResumeNextOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("initialize holder UDT property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\ncopied = holder.Record\nErr.Raise 778")); err != nil {
		t.Fatalf("execute assignment and handled follow-up error: %v", err)
	}
	if live := state.clones - state.releases; live != 6 {
		t.Fatalf("live UDT object references after handled error = %d (AddRef=%d Release=%d); want source + property + destination for two leaves", live, state.clones, state.releases)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read destination after handled error: %v", err)
	}
	fields, err := result.Fields()
	if err != nil {
		t.Fatalf("read destination UDT fields: %v", err)
	}
	if _, err := fields["Direct"].Object(); err != nil {
		t.Fatalf("read direct destination object after handled error: %v", err)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read nested destination UDT after handled error: %v", err)
	}
	if _, err := nestedFields["Child"].Object(); err != nil {
		t.Fatalf("read nested destination object after handled error: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("UDT assignment/error recovery references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Source: internal/interpreter/property_get_variant_array_object_ownership_test.go
func TestPropertyGetVariantArrayTransfersNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetArrayOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValues", Type: variantType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Values",
				ReturnType: variantType,
				Body: parseStatementsForContext("Values = mValues"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyLetProcedure,
				Name: "Values",
				Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("mValues = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.Long(17),
		runtime.ObjectValue(&environmentOwnedObject{state: state}),
	}, 0)
	if err := ctx.DeclareVariable("sourceArray", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetArrayOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Values = sourceArray")); err != nil {
		t.Fatalf("assign array through Property Let: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("holder.Values"))
	if err != nil {
		t.Fatalf("evaluate array-valued Property Get: %v", err)
	}
	if !returned.IsArrayAllocated() {
		t.Fatalf("Property Get result is not an allocated array: kind=%s", returned.Kind())
	}
	element, err := returned.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read returned object element: %v", err)
	}
	object, err := element.Object()
	if err != nil {
		t.Fatalf("read object from returned array: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("returned array element has type %T, want environment-owned object", object)
	}

	// The returned Variant array owns its nested object reference independently.
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release returned array: %v", err)
	}
	// Re-reading the property proves that releasing the previous array result
	// did not consume the references held by the source array or class field.
	again, err := ctx.Evaluate(parseExpressionForContext("holder.Values"))
	if err != nil {
		t.Fatalf("read Property Get after releasing previous array: %v", err)
	}
	againElement, err := again.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read object from subsequent result: %v", err)
	}
	if _, err := againElement.Object(); err != nil {
		t.Fatalf("subsequent array object reference is invalid: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(again); err != nil {
		t.Fatalf("release subsequent array result: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("nested array object references unbalanced after teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Assigning an array-valued Property Get directly into a local Variant must
// transfer an independent ownership lease before the getter temporary is
// released at the expression boundary.
func TestPropertyGetVariantArrayAssignmentRetainsNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetArrayAssignmentOwnershipHolder",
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
	state := &environmentOwnedObjectState{}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.Long(29),
		runtime.ObjectValue(&environmentOwnedObject{state: state}),
	}, 0)
	if err := ctx.DeclareVariable("sourceArray", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}
	if err := ctx.DeclareVariable("copied", runtime.Empty()); err != nil {
		t.Fatalf("declare destination Variant: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetArrayAssignmentOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Values = sourceArray")); err != nil {
		t.Fatalf("initialize holder array property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("copied = holder.Values")); err != nil {
		t.Fatalf("assign Property Get result to local Variant: %v", err)
	}
	if live := state.clones - state.releases; live != 3 {
		t.Fatalf("live references after direct assignment = %d (AddRef=%d Release=%d); want source + property field + local Variant", live, state.clones, state.releases)
	}
	copied, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read assigned local Variant after getter temporary cleanup: %v", err)
	}
	if !copied.IsArrayAllocated() {
		t.Fatalf("assigned local Variant is not an allocated array: kind=%s", copied.Kind())
	}
	element, err := copied.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read assigned array object element: %v", err)
	}
	if _, err := element.Object(); err != nil {
		t.Fatalf("assigned array object reference is invalid: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(copied); err != nil {
		t.Fatalf("release borrowed inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("direct Property Get assignment left unbalanced object references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Replacing an already-owned Variant array with a Property Get result must
// release the displaced array's nested object references exactly once.
func TestPropertyGetVariantArrayAssignmentReleasesDisplacedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetArrayReplaceOwnershipHolder",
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
	oldState := &environmentOwnedObjectState{}
	newState := &environmentOwnedObjectState{}
	oldArray := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.ObjectValue(&environmentOwnedObject{state: oldState})}, 0)
	newArray := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.ObjectValue(&environmentOwnedObject{state: newState})}, 0)
	if err := ctx.DeclareVariable("sourceArray", newArray); err != nil {
		t.Fatalf("declare source array: %v", err)
	}
	if err := ctx.DeclareVariable("copied", oldArray); err != nil {
		t.Fatalf("declare pre-existing destination array: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetArrayReplaceOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Values = sourceArray")); err != nil {
		t.Fatalf("initialize holder array property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("copied = holder.Values")); err != nil {
		t.Fatalf("replace destination array from Property Get: %v", err)
	}
	if live := oldState.clones - oldState.releases; live != 0 {
		t.Fatalf("displaced array object references remain live = %d (AddRef=%d Release=%d); want 0", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones - newState.releases; live != 3 {
		t.Fatalf("replacement array object references = %d (AddRef=%d Release=%d); want source + property + destination", live, newState.clones, newState.releases)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read replacement array: %v", err)
	}
	element, err := result.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read replacement array element: %v", err)
	}
	if _, err := element.Object(); err != nil {
		t.Fatalf("replacement array object is invalid: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if oldState.clones != oldState.releases {
		t.Fatalf("displaced object references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != newState.releases {
		t.Fatalf("replacement object references unbalanced: AddRef=%d Release=%d", newState.clones, newState.releases)
	}
}

// A later VBA error must not unwind a completed aggregate assignment or
// invalidate the destination's independently retained nested object.
func TestPropertyGetVariantArrayAssignmentSurvivesSubsequentResumeNextError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetArrayResumeNextOwnershipHolder",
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
	state := &environmentOwnedObjectState{}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.ObjectValue(&environmentOwnedObject{state: state})}, 1)
	if err := ctx.DeclareVariable("sourceArray", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}
	if err := ctx.DeclareVariable("copied", runtime.Empty()); err != nil {
		t.Fatalf("declare destination Variant: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetArrayResumeNextOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Values = sourceArray")); err != nil {
		t.Fatalf("initialize holder array property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\ncopied = holder.Values\nErr.Raise 777")); err != nil {
		t.Fatalf("execute assignment and handled follow-up error: %v", err)
	}
	if live := state.clones - state.releases; live != 3 {
		t.Fatalf("live array object references after handled error = %d (AddRef=%d Release=%d); want source + property + destination", live, state.clones, state.releases)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read destination after handled error: %v", err)
	}
	element, err := result.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read destination object element after handled error: %v", err)
	}
	if _, err := element.Object(); err != nil {
		t.Fatalf("destination object invalid after handled error: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("array assignment/error recovery references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
