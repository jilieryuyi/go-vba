package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
	"errors"
)

// ---- Consolidated from property_get_test.go ----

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
	if state.clones != 3 {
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
	if state.clones != 0 {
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
	if live := state.clones; live != 2 {
		t.Fatalf("live object references after failed getter = %d (AddRef=%d Release=%d); want source + class field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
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
	if live := state.clones; live != 2 {
		t.Fatalf("live host-object references after chained getter failure = %d (AddRef=%d Release=%d); want source + inner field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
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
	if live := state.clones; live != 2 {
		t.Fatalf("live object references after indexed setter failure = %d (AddRef=%d Release=%d); want source + factory field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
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
	if live := state.clones; live != 3 {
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
	if live := state.clones; live != 3 {
		t.Fatalf("live references after releasing readback temporary = %d; want three durable owners", live)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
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
	if live := oldState.clones; live != 3 {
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
	if live := oldState.clones; live != 1 {
		t.Fatalf("old object live references after replacement = %d (AddRef=%d Release=%d); want source only", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones; live != 3 {
		t.Fatalf("new object live references after replacement = %d (AddRef=%d Release=%d); want source + factory + sink", live, newState.clones, newState.releases)
	}

	if err := ctx.Close(); err != nil { t.Fatalf("close evaluation context: %v", err) }
	if oldState.clones != 0 {
		t.Fatalf("old object references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != 0 {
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
	if live := state.clones; live != 2 {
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
	if state.clones != 0 { t.Fatalf("object references unbalanced: AddRef=%d Release=%d", state.clones, state.releases) }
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
	if live := state.clones; live != 2 {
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
	if state.clones != 0 {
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

	if live := originalState.clones; live != 2 {
		t.Fatalf("original references after normal setter return = %d (AddRef=%d Release=%d); want source + factory field", live, originalState.clones, originalState.releases)
	}
	if live := replacementState.clones; live != 1 {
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
	if originalState.clones != 0 {
		t.Fatalf("original object references unbalanced: AddRef=%d Release=%d", originalState.clones, originalState.releases)
	}
	if replacementState.clones != 0 {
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
	if live := originalState.clones; live != 2 {
		t.Fatalf("original references after error unwind = %d (AddRef=%d Release=%d); want source + factory field", live, originalState.clones, originalState.releases)
	}
	if live := replacementState.clones; live != 1 {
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
	if originalState.clones != 0 {
		t.Fatalf("original object references unbalanced: AddRef=%d Release=%d", originalState.clones, originalState.releases)
	}
	if replacementState.clones != 0 {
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
	beforeLet := state.clones
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("assign UDT through Property Let: %v", err)
	}
	// The UDT has three nested object leaves. Property Let must leave one
	// additional independently owned graph in the class field.
	assertOutstanding := func(stage string, want int) {
		t.Helper()
		if state.clones != want {
			t.Fatalf("%s: outstanding object references = %d, want %d (successful Releases=%d)", stage, state.clones, want, state.releases)
		}
	}
	assertOutstanding("after Property Let", beforeLet+3)
	afterLet := state.clones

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
	if err := runtime.CloseOwnedObjectReferences(arrayItem); err != nil {
		t.Fatalf("release UDT array item inspection snapshot: %v", err)
	}
	assertOutstanding("after first Property Get", afterLet+3)

	// The returned UDT owns its nested object reference independently of the
	// source variable and the class field.
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release returned UDT: %v", err)
	}
	assertOutstanding("after releasing first Property Get result", afterLet)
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
	if err := runtime.CloseOwnedObjectReferences(againItem); err != nil {
		t.Fatalf("release subsequent UDT array item inspection snapshot: %v", err)
	}
	assertOutstanding("after second Property Get", afterLet+3)
	if err := runtime.CloseOwnedObjectReferences(again); err != nil {
		t.Fatalf("release subsequent UDT: %v", err)
	}
	assertOutstanding("after releasing second Property Get result", afterLet)

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	assertOutstanding("after Context.Close", 0)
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
	if live := state.clones; live != 6 {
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
	if state.clones != 0 {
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
	if live := oldState.clones; live != 0 {
		t.Fatalf("displaced UDT object references remain live = %d (AddRef=%d Release=%d); want 0", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones; live != 6 {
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
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if oldState.clones != 0 {
		t.Fatalf("displaced UDT references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != 0 {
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
	if live := state.clones; live != 6 {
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
	if state.clones != 0 {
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
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("release returned array element snapshot: %v", err)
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
	if err := runtime.CloseOwnedObjectReferences(againElement); err != nil {
		t.Fatalf("release subsequent array element snapshot: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(again); err != nil {
		t.Fatalf("release subsequent array result: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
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
	if live := state.clones; live != 3 {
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
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("release assigned array element snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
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
	if live := oldState.clones; live != 0 {
		t.Fatalf("displaced array object references remain live = %d (AddRef=%d Release=%d); want 0", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones; live != 3 {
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
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("release replacement array element snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if oldState.clones != 0 {
		t.Fatalf("displaced object references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != 0 {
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
	if live := state.clones; live != 3 {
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
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("release destination element snapshot: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("array assignment/error recovery references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
	}
}


// ---- Consolidated from property_let_test.go ----

// Source: internal/interpreter/property_let_byref_error_semantics_test.go
// A runtime error after a Property Let body has started does not roll back
// writes through ByRef index parameters. The final value parameter is runtime
// ByVal even when its declaration says ByRef.
func TestPropertyLetByRefChangesRemainVisibleWhenSetterReturnsError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "FailingByRefPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nnewValue = newValue + 2\nMissingSetterContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New FailingByRefPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(indexValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected the setter's unresolved continuation call to fail")
	}
	for name, want := range map[string]int64{"indexValue": 5, "sourceValue": 10} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s after setter error: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because completed ByRef writes are not rolled back", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/property_let_byref_test.go
func TestClassPropertyLetByRefValueParameterDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByRef Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = sourceValue")); err != nil {
		t.Fatalf("assign Property Let with ByRef value argument: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	sourceNumber, err := source.Int64()
	if err != nil || sourceNumber != 10 {
		t.Fatalf("sourceValue = %v, %v; want 10 because the Property Let value parameter is runtime ByVal", source, err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	storedNumber, err := stored.Int64()
	if err != nil || storedNumber != 11 {
		t.Fatalf("item.Value = %v, %v; want 11", stored, err)
	}
}

func TestClassPropertyLetByRefUDTArrayParameterWritesBackNestedFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyLetUDTArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: outerType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}

	classModule := &ast.Module{
		Name: "ByRefUDTArrayPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: outerType, Passing: ast.ByRef,
					IsArray: true, Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("newItems(0).Inner.Value = newItems(0).Inner.Value + 5"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefUDTArrayPropertyHolder"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext("records(0).Inner.Value = 12")); err != nil {
		t.Fatalf("initialize source array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = records")); err != nil {
		t.Fatalf("invoke Property Let with ByRef UDT array: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("records(0).Inner.Value"))
	if err != nil {
		t.Fatalf("read caller nested field after Property Let: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 17 {
		t.Fatalf("records(0).Inner.Value = %v, %v; want 17 after ByRef write-back", got, err)
	}
}

func TestClassPropertyLetByRefUDTArrayRejectsForeignNestedIdentityBeforeMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyLetUDTArrayIdentitySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: outerType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}
	classModule := &ast.Module{
		Name: "ByRefUDTArrayIdentityPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{},
	}
	classModule.Declarations = []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.PropertyLetProcedure,
			Name: "Items",
			Parameters: []*ast.Parameter{{
				Name: "newItems", Type: outerType, Passing: ast.ByRef,
				IsArray: true, Dimensions: []*ast.ArrayBound{{}},
			}},
			Body: parseStatementsForContext("newItems(0).Inner.Value = 777"),
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefUDTArrayIdentityPropertyHolder"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext("records(0).Inner.Value = 12")); err != nil {
		t.Fatalf("initialize source array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(standard.Name)]
	arrayCell, err := state.variables.findVariable("records")
	if err != nil {
		t.Fatalf("find source array cell: %v", err)
	}
	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(99)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	// Build an untyped Variant array so the test can model corrupted
	// storage that predates the declared UDT-array invariant. SetArrayAt on
	// the declared array correctly rejects this value immediately, which
	// would test the mutation guard rather than the Property Let preflight.
	arrayCell.value = runtime.Array([]runtime.Variant{foreignOuter})

	err = ctx.Execute(parseStatementsForContext("holder.Items = records"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("Property Let with foreign nested UDT array error = %v, want ErrUDTTypeMismatch", err)
	}

	after, err := arrayCell.currentValue()
	if err != nil {
		t.Fatalf("read source array after rejected assignment: %v", err)
	}
	element, err := after.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read source array element: %v", err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatalf("read nested UDT after rejected assignment: %v", err)
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatalf("read nested field after rejected assignment: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 99 {
		t.Fatalf("source nested value after rejected Property Let = %v, %v; want unchanged 99 (setter body must not run)", value, err)
	}
}

func TestClassPropertyLetByRefMultidimensionalUDTArrayAfterPreserve(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyLetPreservedUDTArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: outerType, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}
	classModule := &ast.Module{
		Name: "PreservedUDTArrayPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: outerType, Passing: ast.ByRef,
					IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}},
				}},
				Body: parseStatementsForContext(
					"newItems(0, 1).Inner.Value = newItems(0, 1).Inner.Value + 5\n" +
						"newItems(1, 3).Inner.Value = newItems(1, 3).Inner.Value + 5",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PreservedUDTArrayPropertyHolder"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext(
		"ReDim records(0 To 1, 1 To 2)\n" +
			"records(0, 1).Inner.Value = 12\n" +
			"records(1, 2).Inner.Value = 20\n" +
			"ReDim Preserve records(0 To 1, 1 To 3)",
	)); err != nil {
		t.Fatalf("initialize and preserve multidimensional UDT array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = records")); err != nil {
		t.Fatalf("pass preserved multidimensional UDT array through Property Let: %v", err)
	}

	for _, check := range []struct {
		expression string
		want       int64
	}{
		{expression: "records(0, 1).Inner.Value", want: 17},
		{expression: "records(1, 2).Inner.Value", want: 20},
		{expression: "records(1, 3).Inner.Value", want: 5},
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(check.expression))
		if err != nil {
			t.Fatalf("evaluate %s after Property Let: %v", check.expression, err)
		}
		number, err := got.Int64()
		if err != nil || number != check.want {
			t.Fatalf("%s = %v, %v; want %d", check.expression, got, err, check.want)
		}
	}
}


// A scalar Property Let value parameter is runtime ByVal even when declared
// ByRef. Passing a nested UDT field must therefore not alias the caller's field.
func TestClassPropertyLetByRefVariantArrayNestedUDTFieldDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ByRefPropertyLetVariantArrayField",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("newValue = newValue + 3"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefPropertyLetVariantArrayField"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	values := runtime.Array([]runtime.Variant{
		runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(14)}),
	})
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("holder.Value = values(0).Count")); err != nil {
		t.Fatalf("assign Property Let with nested UDT field ByRef: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("values(0).Count"))
	if err != nil {
		t.Fatalf("read caller nested field: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 14 {
		t.Fatalf("values(0).Count = %v, %v; want 14 because the Property Let value parameter is runtime ByVal", got, numberErr)
	}
}


// Property Let value parameters are already runtime ByVal; parentheses do not
// change the caller-storage boundary.
func TestClassPropertyLetParenthesizedByRefValueDoesNotMutateCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ParenthesizedPropertyLetByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertyLetByRef"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("holder.Value = (sourceValue)")); err != nil {
		t.Fatalf("assign Property Let with parenthesized ByRef actual: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := source.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("sourceValue = %v, %v; want 10 because parentheses force ByVal", source, numberErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := stored.Int64(); numberErr != nil || number != 11 {
		t.Fatalf("holder.Value = %v, %v; want 11 from mutation of the temporary", stored, numberErr)
	}
}


func TestClassPropertyLetByRefNumericValueParameterUsesLetCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefNumericPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("newValue = 2.5\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register numeric ByRef Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefNumericPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("assign numeric ByRef Property Let: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := stored.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("item.Value = %v, %v; want 2 after Long Let-coercion", stored, valueErr)
	}
}

// Source: internal/interpreter/property_let_byval_test.go
func TestClassPropertyLetByValValueParameterDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByValPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByVal Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = sourceValue")); err != nil {
		t.Fatalf("assign Property Let with ByVal value argument: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	sourceNumber, err := source.Int64()
	if err != nil || sourceNumber != 10 {
		t.Fatalf("sourceValue = %v, %v; want 10 because ByVal must not write back", source, err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	storedNumber, err := stored.Int64()
	if err != nil || storedNumber != 11 {
		t.Fatalf("item.Value = %v, %v; want 11", stored, err)
	}
}


// Property Let must also evaluate a ByVal value expression once. This is the
// scalar counterpart to the Property Set object-value regression.
func TestPropertyLetByValValueExpressionEvaluatedOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetByValSingleEvaluation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "calls", Type: longType},
				{Name: "sourceValue", Type: longType},
				{Name: "stored", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "NextValue",
				ReturnType: longType,
				Body: parseStatementsForContext("calls = calls + 1\nNextValue = sourceValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetByValSingleEvaluation"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.sourceValue = 10")); err != nil {
		t.Fatalf("initialize source value: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = item.NextValue()")); err != nil {
		t.Fatalf("assign Property Let from function result: %v", err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.calls"))
	if err != nil {
		t.Fatalf("read function call count: %v", err)
	}
	if got, intErr := calls.Int64(); intErr != nil || got != 1 {
		t.Fatalf("item.calls = %v, %v; want 1 because the ByVal value expression must be evaluated once", calls, intErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read stored Property Let value: %v", err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 11 {
		t.Fatalf("item.Value = %v, %v; want 11 after mutating the ByVal parameter", stored, intErr)
	}
}


func TestClassPropertyLetByValNumericParameterUsesLetCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByValNumericPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = 2.5\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register numeric ByVal Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValNumericPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("assign numeric ByVal Property Let: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := stored.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("item.Value = %v, %v; want 2 after Long Let-coercion in ByVal parameter cell", stored, valueErr)
	}
}

// Source: internal/interpreter/property_let_optional_byref_accessor_handler_test.go
// A Property Let accessor owns its error handler. A nested procedure mutates
// the forwarded Optional Variant ByRef argument and raises; Resume Next must
// continue in the accessor, without leaking its handler into the caller.
func TestPropertyLetOptionalByRefAccessorOwnHandlerPreservesStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetOptionalByRefAccessorHandler",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mCaptured", Type: variantType},
				{Name: "mHandledNumber", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenRaise",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext(
					"target = target + 1\nmCaptured = target\n" +
						"Err.Raise 723, \"property.let.nested\", \"nested mutation failed\"",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"On Error GoTo Handler\n" +
						"MutateThenRaise index\n" +
						"mCaptured = index\n" +
						"GoTo Done\n" +
						"Handler:\nmHandledNumber = Err.Number\nResume Next\n" +
						"Done:",
				),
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
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetOptionalByRefAccessorHandler"))
	if err != nil {
		t.Fatalf("create class: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"observed": runtime.Long(0),
		"mCapturedAfterOmitted": runtime.Long(0),
		"callerAfterOmitted": runtime.Long(0),
		"mCapturedAfterSupplied": runtime.Long(0),
		"handlerAfterCall": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"item.Value = 1\n" +
			"mCapturedAfterOmitted = item.Captured\n" +
			"callerAfterOmitted = callerValue\n" +
			"handlerAfterCall = item.HandledNumber\n" +
			"item.Value(callerValue) = 1\n" +
			"mCapturedAfterSupplied = item.Captured\n" +
			"handlerAfterCall = item.HandledNumber",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("accessor-local handler should consume nested failures: %v", err)
	}

	for name, want := range map[string]int64{
		"mCapturedAfterOmitted": 11,
		"callerAfterOmitted": 30,
		"mCapturedAfterSupplied": 31,
		"callerValue": 31,
		"handlerAfterCall": 723,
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
		t.Fatal("Property Let handler state leaked into caller")
	}
}

// Source: internal/interpreter/property_let_optional_byref_nested_forwarding_test.go
// A defaulted Optional ByRef parameter has local storage, and forwarding it
// through another ByRef procedure must preserve that local boundary. A
// supplied argument, in contrast, must continue to reach caller storage.
func TestPropertyLetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefNestedForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Advance index\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefNestedForwarding"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("invoke with omitted default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default after nested ByRef forwarding = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 30 {
		t.Fatalf("callerIndex after omitted default forwarding = %v (%v), want unchanged 30", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=callerIndex) = 1")); err != nil {
		t.Fatalf("invoke with supplied ByRef variable: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 31 {
		t.Fatalf("callerIndex after supplied nested ByRef forwarding = %v (%v), want 31", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 31 {
		t.Fatalf("mCaptured supplied value after nested ByRef forwarding = %v (%v), want 31", mCaptured, convErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_let_optional_byref_variant_default_test.go
// A declared Optional Variant default is a local callee value even when the
// parameter is ByRef. A supplied argument must retain normal ByRef aliasing.
func TestPropertyLetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertyLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertyLet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("invoke Property Let with omitted Optional Variant default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=indexValue) = 1")); err != nil {
		t.Fatalf("invoke Property Let with supplied Optional ByRef Variant: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 21 {
		t.Fatalf("mCaptured supplied ByRef value = %v (%v), want 21", mCaptured, convErr)
	}
}

// Source: internal/interpreter/property_let_optional_byref_variant_missing_test.go
// Property Let must preserve the Missing sentinel for an omitted Optional
// Variant ByRef index. Explicit Empty and Nothing are supplied values, not
// omission, and must therefore make IsMissing return False.
func TestPropertyLetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefVariantPropertyLetMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "omitted", Type: booleanType,
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = omitted"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("omitted = IsMissing(index)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantPropertyLetMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("emptyValue", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("nothingValue", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		stmt string
		want bool
	}{
		{name: "omitted", stmt: "item.Value = 1", want: true},
		{name: "named omitted placeholder", stmt: "item.Value(index:=) = 1", want: true},
		{name: "explicit Empty", stmt: "item.Value(index:=emptyValue) = 1", want: false},
		{name: "explicit Nothing", stmt: "item.Value(index:=nothingValue) = 1", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ctx.Execute(parseStatementsForContext(tc.stmt)); err != nil {
				t.Fatalf("%s: %v", tc.stmt, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("item.WasOmitted"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("WasOmitted = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

// Source: internal/interpreter/property_let_set_resume_next_byref_integration_test.go
// Caller Resume Next must catch both value and object property setter errors.
// Completed ByRef writes inside each accessor remain visible, while execution
// advances to the next caller statement and does not leak accessor frames.
func TestPropertyLetAndSetByRefErrorsFlowThroughCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	forwarders := &ast.Module{
		Name: "PropertyLetSetResumeNextForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateLetArgumentsThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "newValue", Type: variantType, Passing: ast.ByRef},
			}, nil,
				"index = index + 1\n"+
					"newValue = newValue + 2\n"+
					"Err.Raise 781, \"property.let.resume.next\", \"Property Let failed\""),
			procedure("MutateSetArgumentsThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "newValue", Type: variantType, Passing: ast.ByRef},
			}, nil,
				"index = index + 1\n"+
					"Set newValue = Nothing\n"+
					"Err.Raise 782, \"property.set.resume.next\", \"Property Set failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register ByRef forwarders: %v", err)
	}
	module := &ast.Module{
		Name: "PropertyLetSetResumeNextHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateLetArgumentsThenFail index, newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateSetArgumentsThenFail index, newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetSetResumeNextHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"letIndex": runtime.Long(10),
		"letValue": runtime.Long(20),
		"setIndex": runtime.Long(30),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"afterLet": runtime.Long(0),
		"afterSet": runtime.Long(0),
		"letErr": runtime.Long(0),
		"setErr": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"holder.Item(letIndex) = letValue\n" +
			"letErr = Err.Number\n" +
			"afterLet = afterLet + 1\n" +
			"Set holder.Child(setIndex) = sourceObject\n" +
			"setErr = Err.Number\n" +
			"afterSet = afterSet + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Let and Set failures: %v", err)
	}

	for name, want := range map[string]int64{
		"letIndex": 11,
		"letValue": 20,
		"setIndex": 31,
		"letErr": 781,
		"setErr": 782,
		"afterLet": 1,
		"afterSet": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s; want Nothing because the declared ByRef Property Set value replacement survives the setter error", source.Kind())
	}
	assertErrMetadata(t, ctx, 782, "Property Set failed", "property.set.resume.next")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after Property Let/Set failures")
	}
}


// Duplicate caller locations must remain one alias even when the property
// accessor forwards them through another procedure frame before raising.
func TestPropertyLetNestedForwardingPreservesDuplicateByRefAliasOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	forwarders := &ast.Module{
		Name: "DuplicatePropertyLetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateDuplicateIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 783, \"property.let.duplicate.alias\", \"Duplicate alias setter failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register duplicate-alias forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "DuplicatePropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateDuplicateIndicesThenFail first, second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Let class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New DuplicatePropertyLetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"holder.Item(sharedIndex, sharedIndex) = 1\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle duplicate-alias forwarded setter error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116; both forwarded formals must alias the same caller cell before caller continuation", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 783 {
		t.Fatalf("capturedError = %v (%v), want 783", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 783, "Duplicate alias setter failed", "property.let.duplicate.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after duplicate-alias Property Let failure")
	}
}


// Property Set's implicit assigned-object parameter is ByVal in this
// signature. Duplicate indexed ByRef arguments must still alias through a
// nested call, while the assigned object remains isolated from that alias
// forwarding and the caller's Resume Next handles the raised error.
func TestPropertySetNestedDuplicateByRefIndicesResumeNextKeepsAssignedObjectIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "DuplicatePropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateDuplicateSetIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 784, \"property.set.duplicate.alias\", \"Duplicate alias Property Set failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register duplicate-alias Property Set forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "DuplicatePropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateDuplicateSetIndicesThenFail first, second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New DuplicatePropertySetHolder"))
	if err != nil {
		t.Fatalf("create Property Set holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	sourceObject := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(sourceObject)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child(sharedIndex, sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle duplicate-alias Property Set error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116 after both indexed ByRef aliases and caller continuation", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 784 {
		t.Fatalf("capturedError = %v (%v), want 784", captured, valueErr)
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	actual, valueErr := assigned.Object()
	if valueErr != nil || actual != sourceObject {
		t.Fatalf("sourceObject identity = %v (%v), want original object %p; implicit Property Set value is ByVal", actual, valueErr, sourceObject)
	}
	assertErrMetadata(t, ctx, 784, "Duplicate alias Property Set failed", "property.set.duplicate.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after duplicate-alias Property Set failure")
	}
}


// Parentheses around the first indexed actual force a temporary slot. The
// second actual remains a true ByRef alias; nested forwarding must preserve
// that distinction rather than accidentally merging the two locations.
func TestPropertySetNestedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "ParenthesizedPropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateParenthesizedAndAliasedThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "temporary", Type: longType, Passing: ast.ByRef},
				{Name: "actual", Type: longType, Passing: ast.ByRef},
			}, nil,
				"temporary = temporary + 1\n"+
					"actual = actual + 10\n"+
					"Err.Raise 785, \"property.set.parenthesized.alias\", \"Parenthesized alias boundary failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register parenthesized Property Set forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "ParenthesizedPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "temporary", Type: longType, Passing: ast.ByRef},
					{Name: "actual", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateParenthesizedAndAliasedThenFail temporary, actual"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertySetHolder"))
	if err != nil {
		t.Fatalf("create Property Set holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child((sharedIndex), sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle parenthesized Property Set error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 115 {
		t.Fatalf("sharedIndex = %v (%v), want 115; only the unparenthesized second actual may write through", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 785 {
		t.Fatalf("capturedError = %v (%v), want 785", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 785, "Parenthesized alias boundary failed", "property.set.parenthesized.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after parenthesized Property Set failure")
	}
}


// Named arguments reorder the accessor's formal mapping, and the accessor
// reorders them again while forwarding. Both actuals intentionally identify
// the same caller cell; name-based binding must not split that alias.
func TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "NamedReorderedPropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateNamedDuplicateIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 786, \"property.set.named.alias\", \"Named reordered alias failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register named-reordered forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "NamedReorderedPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateNamedDuplicateIndicesThenFail(second:=second, first:=first)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NamedReorderedPropertySetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child(second:=sharedIndex, first:=sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle named-reordered Property Set failure: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116 after named/reordered alias forwarding", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 786 {
		t.Fatalf("capturedError = %v (%v), want 786", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 786, "Named reordered alias failed", "property.set.named.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after named-reordered Property Set failure")
	}
}


// Property Let has a distinct setter dispatch path from Property Set. Keep
// its parenthesized temporary separate from the true caller ByRef cell even
// after named arguments are reordered through another procedure frame.
func TestPropertyLetNestedNamedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	forwarders := &ast.Module{
		Name: "NamedParenthesizedPropertyLetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateNamedLetIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 787, \"property.let.named.parenthesized\", \"Named parenthesized Let failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register named Property Let forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "NamedParenthesizedPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateNamedLetIndicesThenFail(second:=second, first:=first)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Let class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NamedParenthesizedPropertyLetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"holder.Item(second:=(sharedIndex), first:=sharedIndex) = 1\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle named Property Let failure: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 106 {
		t.Fatalf("sharedIndex = %v (%v), want 106; parenthesized temporary must not write through", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 787 {
		t.Fatalf("capturedError = %v (%v), want 787", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 787, "Named parenthesized Let failed", "property.let.named.parenthesized")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after named Property Let failure")
	}
}


// ---- Consolidated from property_paramarray_test.go ----

func TestClassPropertyGetParamArrayCollectsTrailingArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	classModule := &ast.Module{
		Name: "ParamArrayProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				},
				ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
				Body: parseStatementsForContext("Value = values(1)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Property Get with ParamArray: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParamArrayProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value(10, 20, 30)"))
	if err != nil {
		t.Fatalf("invoke Property Get with ParamArray arguments: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 20 {
		t.Fatalf("item.Value(10, 20, 30) = %v, %v; want 20", got, err)
	}
}

func TestClassPropertyGetRejectsNonFinalParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	classModule := &ast.Module{
		Name: "InvalidParamArrayProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
					{Name: "other", Type: variantType, Passing: ast.ByVal},
				},
				ReturnType: variantType,
				Body: parseStatementsForContext("Value = 0"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err == nil {
		t.Fatal("RegisterClassModule succeeded with a non-final Property Get ParamArray")
	}
}


// ---- Consolidated from property_set_test.go ----

// Source: internal/interpreter/property_set_byref_error_semantics_test.go
func TestPropertySetByRefChangesRemainVisibleWhenSetterReturnsError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "FailingByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				// VBA ByRef parameters alias caller storage. A later runtime
				// error does not roll back assignments already performed.
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing\nMissingSetterContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New FailingByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected the setter's unresolved continuation call to fail")
	}

	index, evalErr := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 5 {
		t.Fatalf("indexValue = %v, %v; want 5 because completed ByRef writes remain visible after a later setter error", index, numberErr)
	}

	source, evalErr := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("sourceObject kind = %s; want Nothing because the completed ByRef object replacement is not rolled back", source.Kind())
	}
}

// Source: internal/interpreter/property_set_byref_forwarding_test.go
// Property Set's index and object value are both ByRef-capable parameters.
// Forwarding either one through another procedure must retain the original
// caller storage rather than binding a temporary accessor-local copy.
func TestIndexedPropertySetForwardsByRefArgumentsToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	classModule := &ast.Module{
		Name: "IndexedSetByRefForwarding",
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
				Kind: ast.SubProcedure,
				Name: "ClearObject",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: variantType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("Advance index\nClearObject newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetByRefForwarding"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Item(indexValue) = sourceObject")); err != nil {
		t.Fatalf("execute indexed Property Set: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := index.Int64(); valueErr != nil || value != 8 {
		t.Fatalf("caller indexValue = %v, %v; want 8", index, valueErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("caller sourceObject kind = %s; want Nothing after forwarded ByRef object replacement", source.Kind())
	}
}

// Source: internal/interpreter/property_set_byref_test.go
func TestClassPropertySetByRefIndexAndObjectValueWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "ByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByRef Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject")); err != nil {
		t.Fatalf("assign Property Set with ByRef index and object value: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	indexNumber, err := index.Int64()
	if err != nil || indexNumber != 5 {
		t.Fatalf("indexValue = %v, %v; want 5 after ByRef index write-back", index, err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("sourceObject kind = %s; want Nothing after Property Set ByRef replacement", source.Kind())
	}
}


// Parentheses around a Property Set value argument force a temporary just as
// they do for ordinary ByRef procedure arguments and Property Let values.
func TestClassPropertySetParenthesizedByRefValueDoesNotMutateCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant"}
	classModule := &ast.Module{
		Name: "ParenthesizedPropertySetByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertySetByRef"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = (sourceObject)")); err != nil {
		t.Fatalf("assign Property Set with parenthesized ByRef actual: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because parentheses force ByVal", source.Kind())
	}
}

// Source: internal/interpreter/property_set_byref_validation_test.go
func TestPropertySetByRefObjectTypeMismatchDoesNotExecuteSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExpectedPropertyChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register expected child class: %v", err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "ExpectedPropertyChild"}
	holderModule := &ast.Module{
		Name: "TypedByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	holder, err := ctx.Evaluate(parseExpressionForContext("New TypedByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected incompatible ByRef object declaration type to be rejected")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because setter must not execute after value type validation fails", index, numberErr)
	}
}

func TestPropertySetByRefConstantValueDoesNotExecuteSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	holderModule := &ast.Module{
		Name: "ConstantByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	holder, err := ctx.Evaluate(parseExpressionForContext("New ConstantByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareConstant("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected a constant expression to be rejected for a ByRef property value")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because setter must not execute after constant ByRef validation fails", index, numberErr)
	}
}

// A failed ByRef object-value binding must not enter the setter, write back
// earlier ByRef index arguments, or leak the evaluated host-object temporary.
func TestPropertySetByRefObjectBindingFailurePreservesIndexAndReleasesObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExpectedOwnedPropertyChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register expected child class: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "ExpectedOwnedPropertyChild"}
	holderModule := &ast.Module{
		Name: "OwnedByRefBindingFailureHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New OwnedByRefBindingFailureHolder"))
	if err != nil { t.Fatalf("create holder: %v", err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(19)); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected incompatible ByRef object type to reject setter binding")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil { t.Fatalf("read index: %v", err) }
	if got, valueErr := index.Int64(); valueErr != nil || got != 19 {
		t.Fatalf("indexValue = %v, %v; want 19 because failed value binding must not execute setter", index, valueErr)
	}
	if live := state.clones; live != 1 {
		t.Fatalf("live source-object references after failed binding = %d; want source variable only (Release calls=%d)", live, state.releases)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close evaluation context: %v", err) }
	if state.clones != 0 {
		t.Fatalf("failed binding left %d outstanding object references after context close (Release calls=%d)", state.clones, state.releases)
	}
}

// Resume Next after a failed indexed Property Set value binding must leave
// the next invocation free to bind a valid object and execute exactly once.
func TestPropertySetByRefBindingFailureResumeNextAllowsValidRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "RetryExpectedPropertyChild", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register expected class: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "RetryExpectedPropertyChild"}
	holderModule := &ast.Module{
		Name: "ResumeAfterByRefSetBindingFailure",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mCalls", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("mCalls = mCalls + 1\nindex = index + 1"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Calls", ReturnType: longType, Body: parseStatementsForContext("Calls = mCalls")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil { t.Fatalf("register holder: %v", err) }
	// A ByRef object parameter aliases caller storage, so the caller cell must
	// carry the parameter's declared object type. A `Dim x As <Class>` cell
	// records that declaration; an untyped host cell does not.
	slotModule := &ast.Module{
		Name: "ResumeAfterByRefSetBindingFailureSlot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access:    ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "RetryExpectedPropertyChild"}}},
			},
		},
	}
	if err := ctx.RegisterModule(slotModule); err != nil {
		t.Fatalf("register slot module: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ResumeAfterByRefSetBindingFailure"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set ResumeAfterByRefSetBindingFailureSlot.Value = New RetryExpectedPropertyChild")); err != nil {
		t.Fatalf("seed typed slot: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("wrongObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare wrong object: %v", err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(30)); err != nil { t.Fatal(err) }
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set holder.Child(indexValue) = wrongObject\n" +
			"Set holder.Child(indexValue) = ResumeAfterByRefSetBindingFailureSlot.Value",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue into valid setter call: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil { t.Fatalf("read index: %v", err) }
	if got, valueErr := index.Int64(); valueErr != nil || got != 31 {
		t.Fatalf("indexValue = %v, %v; want 31 (only valid setter invocation executes)", index, valueErr)
	}
	mCalls, err := ctx.Evaluate(parseExpressionForContext("holder.Calls"))
	if err != nil { t.Fatalf("read setter mCalls: %v", err) }
	if got, valueErr := mCalls.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("setter mCalls = %v, %v; want 1", mCalls, valueErr)
	}
	if live := state.clones; live != 1 {
		t.Fatalf("wrong object live references after Resume Next = %d; want source variable only (Release calls=%d)", live, state.releases)
	}
	assertProcedureFrameRestored(t, ctx)
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if state.clones != 0 {
		t.Fatalf("wrong object references remain after context close: outstanding=%d (Release calls=%d)", state.clones, state.releases)
	}
}

// Source: internal/interpreter/property_set_byval_isolation_test.go
func TestPropertySetByValArgumentsDoNotWriteBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "ByValPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject")); err != nil {
		t.Fatalf("assign Property Set with ByVal arguments: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because ByVal index mutation must remain local", index, numberErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because ByVal Variant reassignment must not replace caller storage", source.Kind())
	}
}


// A ByVal Property Set value expression is evaluated by the assignment
// evaluator exactly once. The function call below mutates class state, so a
// second evaluation would be observable even though the setter receives a
// cloned value.
func TestPropertySetByValValueExpressionEvaluatedOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertySetByValSingleEvaluation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "calls", Type: longType},
				{Name: "source", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "CreateObject",
				ReturnType: objectType,
				Body: parseStatementsForContext("calls = calls + 1\nSet CreateObject = source"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertySetByValSingleEvaluation"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.source = sourceObject")); err != nil {
		t.Fatalf("initialize source object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.Child = item.CreateObject()")); err != nil {
		t.Fatalf("assign Property Set from function result: %v", err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.calls"))
	if err != nil {
		t.Fatalf("read function call count: %v", err)
	}
	if got, intErr := calls.Int64(); intErr != nil || got != 1 {
		t.Fatalf("item.calls = %v, %v; want 1 because the ByVal value expression must be evaluated once", calls, intErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because setter-local ByVal assignment must not write back", source.Kind())
	}
}

// Source: internal/interpreter/property_set_mixed_byval_byref_object_test.go
// A Property Set accessor has an implicit assigned-value parameter. Verify
// that its ByVal index object owns a local reference slot while its ByRef
// assigned-value parameter still aliases the caller's variable.
func TestPropertySetMixedByValByRefObjectParametersKeepSlotsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderClass := &ast.Module{
		Name: "MixedPropertySetObjectHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "indexObject", Type: objectType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set indexObject = Nothing: Set newValue = Nothing",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderClass); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New MixedPropertySetObjectHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("assignedObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"Set holder.Child(indexObject) = assignedObject",
	)); err != nil {
		t.Fatalf("invoke mixed Property Set accessor: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexObject"))
	if err != nil {
		t.Fatalf("read caller index object: %v", err)
	}
	if index.Kind() != runtime.ObjectKind {
		t.Fatalf("caller indexObject kind = %s; want Object because ByVal setter slot is local", index.Kind())
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("assignedObject"))
	if err != nil {
		t.Fatalf("read caller assigned object: %v", err)
	}
	if assigned.Kind() != runtime.NothingKind {
		t.Fatalf("caller assignedObject kind = %s; want Nothing after ByRef setter parameter replacement", assigned.Kind())
	}
}

// Source: internal/interpreter/property_set_optional_byref_nested_forwarding_test.go
// Property Set index forwarding must keep omitted defaults local while a
// supplied ByRef variable remains connected to caller storage.
func TestPropertySetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalSetNestedByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Advance index\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalSetNestedByRefForwarding"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child = child")); err != nil { t.Fatalf("set with omitted default: %v", err) }
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil { t.Fatal(err) }
	if got, e := mCaptured.Int64(); e != nil || got != 11 { t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, e) }
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 30 { t.Fatalf("callerIndex = %v (%v), want 30", caller, e) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(index:=callerIndex) = child")); err != nil {
		t.Fatalf("set with supplied ByRef variable: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 31 { t.Fatalf("callerIndex after supplied forwarding = %v (%v), want 31", caller, e) }
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil { t.Fatal(err) }
	if got, e := mCaptured.Int64(); e != nil || got != 31 { t.Fatalf("mCaptured supplied value = %v (%v), want 31", mCaptured, e) }
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_set_optional_byref_variant_default_test.go
// An omitted Optional Variant ByRef default in Property Set is local to the
// accessor. Explicitly supplying a variable must preserve ByRef write-back.
func TestPropertySetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertySet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertySet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Child = child")); err != nil {
		t.Fatalf("invoke Property Set with omitted Optional Variant default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(index:=indexValue) = child")); err != nil {
		t.Fatalf("invoke Property Set with supplied Optional ByRef Variant: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 21 {
		t.Fatalf("mCaptured supplied ByRef value = %v (%v), want 21", mCaptured, convErr)
	}
}

// Source: internal/interpreter/property_set_optional_byref_variant_missing_test.go
// Property Set must preserve an omitted Optional Variant ByRef index as
// Missing, while explicit Empty and Nothing remain supplied values.
func TestPropertySetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantPropertySetMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "omitted", Type: booleanType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = omitted"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("omitted = IsMissing(index)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Set: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantPropertySetMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("emptyValue", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("nothingValue", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		stmt string
		want bool
	}{
		{name: "omitted", stmt: "Set item.Child = sourceObject", want: true},
		{name: "named omitted placeholder", stmt: "Set item.Child(index:=) = sourceObject", want: true},
		{name: "explicit Empty", stmt: "Set item.Child(index:=emptyValue) = sourceObject", want: false},
		{name: "explicit Nothing", stmt: "Set item.Child(index:=nothingValue) = sourceObject", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ctx.Execute(parseStatementsForContext(tc.stmt)); err != nil {
				t.Fatalf("%s: %v", tc.stmt, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("item.WasOmitted"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("WasOmitted = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

// Source: internal/interpreter/property_set_optional_default_test.go
func TestClassPropertySetOptionalIndexDefaultIsApplied(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalSetIndexHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedObject", Type: objectType},
				{Name: "indexValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
				},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = storedObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("indexValue = index\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "StoredIndex",
				ReturnType: longType,
				Body: parseStatementsForContext("StoredIndex = indexValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Get/Set with Optional default index: %v", err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New OptionalSetIndexHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatalf("assign while omitting Property Set Optional index: %v", err)
	}
	// The host API can express an omitted optional slot explicitly with Missing.
	// It must apply the declaration default just like an entirely omitted slot.
	holderObject, err := holder.Object()
	if err != nil {
		t.Fatal(err)
	}
	holderInstance, ok := holderObject.(*classInstance)
	if !ok {
		t.Fatalf("holder instance type = %T", holderObject)
	}
	if err := holderInstance.SetMemberWithArguments("Child", []runtime.Variant{runtime.Missing()}, child); err != nil {
		t.Fatalf("host Property Set with Missing Optional index: %v", err)
	}
	indexValue, err := ctx.Evaluate(parseExpressionForContext("holder.StoredIndex()"))
	if err != nil {
		t.Fatalf("read index captured by Property Set: %v", err)
	}
	index, err := indexValue.Int64()
	if err != nil || index != 5 {
		t.Fatalf("stored index = %v, %v; want default 5", indexValue, err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read object through Property Get: %v", err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Property Get returned %T, want *testHostObject", object)
	}
}

// Source: internal/interpreter/property_set_resume_recreates_getter_object_test.go
// Bare Resume must re-evaluate an object-valued Property Get. The factory
// retains the first result so the first and second object instances can both
// be inspected after the failed setter frame has unwound.
func TestPropertySetResumeRecreatesObjectReturnedByNestedPropertyGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childModule := &ast.Module{
		Name: "ResumeRetryObjectChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	factoryModule := &ast.Module{
		Name: "ResumeRetryObjectFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "getAttempts", Type: longType},
				{Name: "mFirstCreated", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n" +
						"Set Value = New ResumeRetryObjectChild\n" +
						"Value.Value = getAttempts\n" +
						"If getAttempts = 1 Then Set mFirstCreated = Value",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "FirstCreated",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set FirstCreated = mFirstCreated"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "ResumeRetryObjectSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "mStored", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 758, \"object.resume.retry\", \"retry object Property Set\"\n" +
						"Set mStored = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mStored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = setAttempts"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}

	factory, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryObjectFactory"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryObjectSink"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"factory": factory,
		"sink": sink,
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Set sink.Child = factory.Value\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the object-valued Property Set: %v", err)
	}

	for name, want := range map[string]int64{
		"captured": 758,
		"continued": 1,
		"factory.Attempts": 2,
		"sink.Attempts": 2,
		"factory.FirstCreated.Value": 1,
		"sink.Child.Value": 2,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	assertErrClearedAfterResume(t, ctx, 758, "retry object Property Set")
	assertProcedureFrameRestoredWithErrorLabel(t, ctx, "Failed")
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after object-valued Property Set Resume retry")
	}
}


// ---- Consolidated from property_setter_test.go ----

// Source: internal/interpreter/property_setter_binding_atomicity_test.go
func TestPropertyLetByRefBindingFailureDoesNotPartiallyWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AtomicPropertyBindingHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicPropertyBindingHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Item(indexValue) = sourceValue")); err == nil {
		t.Fatal("expected ByRef value argument type mismatch")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	number, err := index.Int64()
	if err != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because argument binding must fail before setter execution", index, err)
	}
}


// Structural validation for a Property Let signature must run before any
// supplied index expression is evaluated. A missing required index must not
// trigger side effects in an earlier index expression.
func TestPropertyLetMissingRequiredIndexDoesNotEvaluateSuppliedIndices(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
	}}); err != nil {
		t.Fatal(err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "RequiredIndexPreflightHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByVal},
					{Name: "columnIndex", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New RequiredIndexPreflightHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(NextIndex()) = 9"))
	if err == nil {
		t.Fatal("expected missing required property index error")
	}
	if !errors.Is(err, runtime.ErrArgumentNotOptional) {
		t.Fatalf("error = %v, want ErrArgumentNotOptional", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("property index expression ran before required-index preflight: sequence = %d, want 0", got)
	}
}


// Unknown named Property Let index arguments must be rejected by the shared
// slot planner before any supplied index expression is evaluated.
func TestPropertyLetUnknownNamedIndexDoesNotEvaluateAnyIndexExpression(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "UnknownNamedLetPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New UnknownNamedLetPreflight"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("holder.Item(NextIndex(), missing:=NextIndex()) = 9"))
	if err == nil { t.Fatal("expected unknown named Property Let index error") }
	if !errors.Is(err, runtime.ErrNamedArgumentNotFound) {
		t.Fatalf("error = %v, want ErrNamedArgumentNotFound", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("invalid Property Let evaluated an index expression: sequence = %d, want 0", got)
	}
}

// Property Set must share the same side-effect-free named-slot preflight as
// Property Let, including when the final value is an object expression.
func TestPropertySetUnknownNamedIndexDoesNotEvaluateIndexOrValueExpressions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
		procedure("NextObject", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Object", IsObject: true},
			"sequence = sequence + 1\nSet NextObject = Nothing"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "UnknownNamedSetPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New UnknownNamedSetPreflight"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(NextIndex(), missing:=NextIndex()) = NextObject()"))
	if err == nil { t.Fatal("expected unknown named Property Set index error") }
	if !errors.Is(err, runtime.ErrNamedArgumentNotFound) {
		t.Fatalf("error = %v, want ErrNamedArgumentNotFound", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("invalid Property Set evaluated index/value expressions: sequence = %d, want 0", got)
	}
}


// Duplicate named slots and positional arguments after a named slot are
// structural errors. Neither Property Let nor Property Set may evaluate any
// supplied expression while rejecting these call shapes.
func TestIndexedPropertySetterInvalidArgumentOrderingDoesNotEvaluateExpressions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
		procedure("NextObject", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Object", IsObject: true},
			"sequence = sequence + 1\nSet NextObject = Nothing"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "SetterArgumentOrderingPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New SetterArgumentOrderingPreflight"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	cases := []struct {
		name string
		stmt string
		want error
	}{
		{
			name: "Let duplicate named index",
			stmt: "holder.Item(row:=NextIndex(), ROW:=NextIndex()) = 9",
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "Let positional after named index",
			stmt: "holder.Item(row:=NextIndex(), NextIndex()) = 9",
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "Set duplicate named index",
			stmt: "Set holder.Child(index:=NextIndex(), INDEX:=NextIndex()) = NextObject()",
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "Set positional after named index",
			stmt: "Set holder.Child(index:=NextIndex(), NextIndex()) = NextObject()",
			want: runtime.ErrWrongNumberOfArguments,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ctx.Execute(parseStatementsForContext(tc.stmt))
			if err == nil { t.Fatal("expected structural argument binding error") }
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want errors.Is(_, %v)", err, tc.want)
			}
			sequence, resolveErr := ctx.Resolve("sequence")
			if resolveErr != nil { t.Fatal(resolveErr) }
			if got, _ := sequence.Int64(); got != 0 {
				t.Fatalf("invalid setter call evaluated an argument expression: sequence = %d, want 0", got)
			}
		})
	}
}

// The final setter value parameter is supplied only by the assignment RHS;
// even a matching named argument must not expose that internal slot.
func TestPropertySetterRejectsNamedImplicitValueBeforeEvaluatingAnything(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextSetterValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextSetterValue = sequence"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ImplicitSetterValueNotNamed",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New ImplicitSetterValueNotNamed"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("holder.Item(newValue:=NextSetterValue()) = NextSetterValue()"))
	if err == nil { t.Fatal("expected implicit setter value parameter to be rejected as a named index") }
	if !errors.Is(err, runtime.ErrNamedArgumentNotFound) {
		t.Fatalf("error = %v, want ErrNamedArgumentNotFound", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("invalid named setter value evaluated an expression: sequence = %d, want 0", got)
	}
}

// Source: internal/interpreter/property_setter_error_handler_test.go
// Property Let errors must unwind to the caller's Resume Next handler while
// preserving both Err metadata and writes already made through ByRef aliases.
func TestPropertyLetByRefErrorResumesCallerAndPreservesErrState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetResumeNextHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"index = index + 1\nnewValue = newValue + 2\n" +
						"Err.Raise 721, \"property.let\", \"Property Let failed\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetResumeNextHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(4),
		"sourceValue": runtime.Long(10),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"holder.Item(indexValue) = sourceValue\n" +
			"continued = continued + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Let error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 5, "sourceValue": 10, "continued": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 721, "Property Let failed", "property.let")
	assertProcedureFrameRestored(t, ctx)
}

// Property Set follows the same caller-handler propagation contract. The
// ByRef object replacement is observable even though the setter then raises.
func TestPropertySetByRefErrorResumesCallerAndPreservesErrState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "PropertySetResumeNextHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"index = index + 1\nSet newValue = Nothing\n" +
						"Err.Raise 722, \"property.set\", \"Property Set failed\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertySetResumeNextHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(8),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set holder.Child(indexValue) = sourceObject\n" +
			"continued = continued + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Set error: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := index.Int64(); got != 9 {
		t.Errorf("indexValue = %v, want 9", index)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s, want Nothing because the declared ByRef Property Set value replacement survives the setter error", source.Kind())
	}
	continued, err := ctx.Evaluate(parseExpressionForContext("continued"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := continued.Int64(); got != 1 {
		t.Errorf("continued = %v, want 1", continued)
	}
	assertErrMetadata(t, ctx, 722, "Property Set failed", "property.set")
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/property_setter_multi_index_atomicity_test.go
// A setter with several ByRef index parameters must not start executing when
// binding its final ByRef value parameter fails. In particular, none of the
// earlier index aliases may be modified as a side effect of the failed call.
func TestPropertyLetMultipleByRefIndicesRemainUnchangedWhenValueBindingFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AtomicMultiIndexPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByRef},
					{Name: "columnIndex", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("rowIndex = rowIndex + 1\ncolumnIndex = columnIndex + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicMultiIndexPropertyHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]int32{"rowValue": 3, "columnValue": 8} {
		if err := ctx.DeclareVariable(name, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(rowValue, columnValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected final ByRef value argument type mismatch")
	}
	for name, want := range map[string]int64{"rowValue": 3, "columnValue": 8} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", name, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because failed binding must not execute the setter", name, value, intErr, want)
		}
	}
}


// Property Set uses object assignment semantics for its final value argument.
// A scalar value must be rejected before the setter runs, without partially
// writing back any earlier ByRef index arguments.
func TestPropertySetMultipleByRefIndicesRemainUnchangedWhenValueBindingFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	module := &ast.Module{
		Name: "AtomicMultiIndexPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByRef},
					{Name: "columnIndex", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("rowIndex = rowIndex + 1\ncolumnIndex = columnIndex + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicMultiIndexPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]int32{"rowValue": 3, "columnValue": 8} {
		if err := ctx.DeclareVariable(name, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not an object")); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(rowValue, columnValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected Property Set object value argument type mismatch")
	}
	for name, want := range map[string]int64{"rowValue": 3, "columnValue": 8} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", name, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because failed binding must not execute the setter", name, value, intErr, want)
		}
	}
}

// Source: internal/interpreter/property_setter_signature_test.go
func TestValidatePropertySetterSignature(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}

	tests := []struct {
		name       string
		procedure  *ast.ProcedureDeclaration
		wantError  bool
		wantIndexes int
	}{
		{
			name: "valid scalar setter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantIndexes: 1,
		},
		{
			name: "valid optional Variant index",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
			},
			wantIndexes: 1,
		},
		{
			name: "required index follows Optional index",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "optionalIndex", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "requiredIndex", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "ParamArray index is not supported",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "indices", Type: variantType, Passing: ast.ByVal, ParamArray: true},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "invalid value passing mode",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: variantType, Passing: ast.PassingMode(2)},
				},
			},
			wantError: true,
		},
		{
			name: "Optional value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, Optional: true},
				},
			},
			wantError: true,
		},
		{
			name: "ByVal array value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, IsArray: true},
				},
			},
			wantError: true,
		},
		{
			name: "empty value parameter name",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: " ", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "default expression on required value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, Default: parseExpressionForContext("1")},
				},
			},
			wantError: true,
		},
		{
			name: "wrong procedure kind",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "NotASetter",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			indexes, value, err := validatePropertySetterSignature(test.procedure)
			if (err != nil) != test.wantError {
				t.Fatalf("validatePropertySetterSignature() error = %v, wantError %v", err, test.wantError)
			}
			if test.wantError {
				return
			}
			if len(indexes) != test.wantIndexes {
				t.Fatalf("index parameter count = %d, want %d", len(indexes), test.wantIndexes)
			}
			if value == nil || value.Name != "newValue" {
				t.Fatalf("value parameter = %#v, want newValue", value)
			}
		})
	}
}

func TestValidatePropertySetterSignatureRejectsNilAndMissingValue(t *testing.T) {
	if _, _, err := validatePropertySetterSignature(nil); err == nil {
		t.Fatal("expected nil setter to be rejected")
	}
	if _, _, err := validatePropertySetterSignature(&ast.ProcedureDeclaration{
		Kind: ast.PropertySetProcedure,
		Name: "Empty",
	}); err == nil {
		t.Fatal("expected setter without a value parameter to be rejected")
	}
}


func TestValidatePropertySetterSignatureRejectsDuplicateIndexAndValueName(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure,
		Name: "Item",
		Parameters: []*ast.Parameter{
			{Name: "index", Type: longType, Passing: ast.ByVal},
			{Name: "INDEX", Type: longType, Passing: ast.ByVal},
		},
	}
	if _, _, err := validatePropertySetterSignature(procedure); err == nil {
		t.Fatal("expected duplicate index/value parameter name to be rejected")
	}
}


// ---- Consolidated from nested_property_accessor_handler_isolation_test.go ----

// Nested property accessors own independent handlers. A handled getter error
// must not consume the setter's handler, and a handled setter error must not
// consume the caller's handler.
func TestNestedPropertyAccessorHandlersRemainIsolatedAcrossThreeFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	innerModule := &ast.Module{
		Name: "NestedHandlerInnerProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext(
					"On Error GoTo GetterFailed\n" +
						"Err.Raise 754, \"inner.get\", \"inner getter failure\"\n" +
						"Value = 17\n" +
						"GoTo GetterDone\n" +
						"GetterFailed:\n" +
						"innerError = Err.Number\n" +
						"Err.Clear\n" +
						"Resume Next\n" +
					"GetterDone:",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "NestedHandlerOuterProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"On Error GoTo SetterFailed\n" +
						"observed = inner.Value\n" +
						"clearedInnerNumber = Err.Number\n" +
						"afterInner = afterInner + 1\n" +
						"Err.Raise 755, \"outer.let\", \"outer setter failure\"\n" +
						"afterOuter = afterOuter + 1\n" +
						"GoTo SetterDone\n" +
						"SetterFailed:\n" +
						"outerError = Err.Number\n" +
						"Err.Clear\n" +
						"Resume Next\n" +
						"SetterDone:\n" +
						"On Error GoTo 0\n" +
						"Err.Raise 756, \"outer.after.handler\", \"failure after setter handler\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	callerModule := &ast.Module{
		Name: "NestedHandlerCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("RunNestedPropertyHandlers", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerFailed\n"+
					"outer.Item = 1\n"+
					"continued = 1\n"+
					"GoTo Done\n"+
					"CallerFailed:\n"+
					"callerError = Err.Number\n"+
					"callerErrorSource = Err.Source\n"+
					"callerErrorDescription = Err.Description\n"+
					"Resume Next\n"+
					"Done:"),
		},
	}
	if err := ctx.RegisterModule(callerModule); err != nil {
		t.Fatalf("register caller module: %v", err)
	}

	inner, err := ctx.Evaluate(parseExpressionForContext("New NestedHandlerInnerProperty"))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New NestedHandlerOuterProperty"))
	if err != nil {
		t.Fatal(err)
	}
	initial := map[string]runtime.Variant{
		"inner": inner,
		"outer": outer,
		"innerError": runtime.Long(0),
		"outerError": runtime.Long(0),
		"callerError": runtime.Long(0),
		"callerErrorSource": runtime.String(""),
		"callerErrorDescription": runtime.String(""),
		"clearedInnerNumber": runtime.Long(int32(-1)),
		"observed": runtime.Long(int32(-1)),
		"afterInner": runtime.Long(0),
		"afterOuter": runtime.Long(0),
		"continued": runtime.Long(0),
	}
	for name, value := range initial {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunNestedPropertyHandlers")); err != nil {
		t.Fatalf("each activation should handle only its own error: %v", err)
	}

	for name, want := range map[string]int64{
		"innerError": 754,
		"outerError": 755,
		"callerError": 756,
		"clearedInnerNumber": 0,
		"observed": 17,
		"afterInner": 1,
		"afterOuter": 1,
		"continued": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	assertErrClearedAfterResume(t, ctx, 756, "failure after setter handler")
	for name, want := range map[string]string{
		"callerErrorSource": "outer.after.handler",
		"callerErrorDescription": "failure after setter handler",
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("nested accessor/caller handler state leaked after completion")
	}
}


// ---- Consolidated from nested_property_get_failure_setter_dispatch_test.go ----

// A failed nested Property Get used as an indexed setter argument must stop
// evaluation before either the outer Property Let or Property Set is entered.
func TestNestedPropertyGetFailurePreventsOuterIndexedSetterDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}

	innerModule := &ast.Module{
		Name: "NestedSetterIndexGetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Index",
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByRef}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"position = position + 1\n" +
						"Err.Raise 753, \"nested.index.get\", \"nested index getter failed\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "NestedSetterDispatchTarget",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "letCallCount", Type: longType},
				{Name: "setCallCount", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("letCallCount = letCallCount + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("setCallCount = setCallCount + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "LetCalls",
				ReturnType: longType,
				Body: parseStatementsForContext("LetCalls = letCallCount"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "SetCalls",
				ReturnType: longType,
				Body: parseStatementsForContext("SetCalls = setCallCount"),
			},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	inner, err := ctx.Evaluate(parseExpressionForContext("New NestedSetterIndexGetter"))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New NestedSetterDispatchTarget"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"inner": inner,
		"outer": outer,
		"indexValue": runtime.Long(10),
		"sourceValue": runtime.Long(20),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"outer.Item(inner.Index(indexValue)) = sourceValue\n" +
			"continued = continued + 1\n" +
			"Set outer.Child(inner.Index(indexValue)) = sourceObject\n" +
			"continued = continued + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle nested getter failures: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := index.Int64(); valueErr != nil || got != 12 {
		t.Errorf("indexValue = %v, %v; want 12 because both completed getter ByRef writes survive", index, valueErr)
	}
	for name, want := range map[string]int64{"continued": 2} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for _, name := range []string{"outer.LetCalls", "outer.SetCalls"} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
			t.Errorf("%s = %v, %v; want 0: outer setter must not run after index getter failure", name, value, valueErr)
		}
	}
	assertErrMetadata(t, ctx, 753, "nested index getter failed", "nested.index.get")
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from nested_property_get_resume_retry_test.go ----

// Bare Resume retries the complete failed assignment statement, including
// re-evaluation of a nested indexed Property Get used by the setter index.
func TestNestedPropertyGetReevaluatesWhenOuterPropertyLetIsResumed(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	innerModule := &ast.Module{
		Name: "ResumeRetryNestedGetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "getAttempts", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByRef}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n" +
						"position = position + 1\n" +
						"Value = position",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = getAttempts"),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "ResumeRetryOuterSetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "storedIndex", Type: longType},
				{Name: "storedValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 757, \"nested.resume.retry\", \"retry outer setter\"\n" +
						"storedIndex = position\n" +
						"storedValue = newValue",
				),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Attempts", ReturnType: longType, Body: parseStatementsForContext("Attempts = setAttempts")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = storedValue")},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	inner, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryNestedGetter"))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryOuterSetter"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"inner": inner,
		"outer": outer,
		"indexValue": runtime.Long(0),
		"sourceValue": runtime.Long(42),
		"captured": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"outer.Item(inner.Value(indexValue)) = sourceValue\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"capturedSource = Err.Source\n" +
			"capturedDescription = Err.Description\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the complete nested indexed assignment: %v", err)
	}

	for name, want := range map[string]int64{
		"indexValue": 2,
		"sourceValue": 42,
		"captured": 757,
		"continued": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]int64{
		"inner.Attempts": 2,
		"outer.Attempts": 2,
		"outer.Index": 2,
		"outer.Value": 42,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 757, "retry outer setter")
	for name, want := range map[string]string{
		"capturedSource": "nested.resume.retry",
		"capturedDescription": "retry outer setter",
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithErrorLabel(t, ctx, "Failed")
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after nested Property Get Resume retry")
	}
}

func TestClassPropertyLetByRefValueParameterChecksNumericRangeBeforeRounding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetByRefNumericRangeHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedValue", Type: longType},
				{Name: "callCount", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Calls",
				ReturnType: longType,
				Body: parseStatementsForContext("Calls = callCount"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Stored",
				ReturnType: longType,
				Body: parseStatementsForContext("Stored = storedValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("callCount = callCount + 1\nstoredValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetByRefNumericRangeHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Double(2147483647.1)); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("item.Value = sourceValue"))
	var runtimeErr *runtime.RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Number != runtime.ErrNumberOverflow {
		t.Fatalf("Property Let assignment error = %v, want VBA Overflow (error 6)", err)
	}
	for expression, want := range map[string]int64{"item.Calls": 0, "item.Stored": 0} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil {
			t.Fatalf("read %s after rejected assignment: %v", expression, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because overflow must be detected before the setter body runs", expression, value, valueErr, want)
		}
	}
	got, evalErr := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if number, valueErr := got.Float64(); valueErr != nil || number != 2147483647.1 {
		t.Fatalf("sourceValue = %v, %v; want unchanged Double value", got, valueErr)
	}
}

type propertySetterHostArgumentReference struct {
	value runtime.Variant
	reads int
	writes int
}

func (r *propertySetterHostArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *propertySetterHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostNamedPropertyLetTreatsFinalByRefValueAsByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostNamedPropertyLetByValValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nnewValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New HostNamedPropertyLetByValValue"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	object, err := instance.Object()
	if err != nil {
		t.Fatal(err)
	}
	class, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("instance object type = %T, want *classInstance", object)
	}

	indexReference := &propertySetterHostArgumentReference{value: runtime.Long(3)}
	valueReference := &propertySetterHostArgumentReference{value: runtime.Long(10)}
	_, err = class.AssignPropertyWithNamedArguments("Value", []HostCallArgument{
		{Name: "index", Value: runtime.Long(3), Reference: indexReference},
		{Name: "newValue", Value: runtime.Long(10), Reference: valueReference},
	}, ast.LetAssignment)
	if err != nil {
		t.Fatalf("assign named Property Let: %v", err)
	}
	if got, valueErr := indexReference.value.Int64(); valueErr != nil || got != 4 {
		t.Errorf("ByRef index = %v, %v; want 4", indexReference.value, valueErr)
	}
	if indexReference.reads != 1 || indexReference.writes != 1 {
		t.Errorf("ByRef index callbacks = reads %d, writes %d; want one read and one write", indexReference.reads, indexReference.writes)
	}
	if got, valueErr := valueReference.value.Int64(); valueErr != nil || got != 10 {
		t.Errorf("final Property Let value reference = %v, %v; want unchanged 10", valueReference.value, valueErr)
	}
	if valueReference.reads != 0 || valueReference.writes != 0 {
		t.Errorf("final Property Let value callbacks = reads %d, writes %d; want no access to caller storage", valueReference.reads, valueReference.writes)
	}
	storedValue, evalErr := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 11 {
		t.Errorf("stored value = %v, %v; want 11 from the local ByVal value", storedValue, valueErr)
	}
}

func TestHostNamedPropertySetTreatsFinalByRefValueAsByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object"}
	sourceModule := &ast.Module{Name: "HostNamedPropertySetSource", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(sourceModule); err != nil {
		t.Fatalf("register source class: %v", err)
	}
	module := &ast.Module{
		Name: "HostNamedPropertySetByValValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing\nSet stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New HostNamedPropertySetByValValue"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New HostNamedPropertySetSource"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := instance.Object()
	if err != nil {
		t.Fatal(err)
	}
	class, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("instance object type = %T, want *classInstance", object)
	}
	indexReference := &propertySetterHostArgumentReference{value: runtime.Long(6)}
	valueReference := &propertySetterHostArgumentReference{value: source.Clone()}
	_, err = class.AssignPropertyWithNamedArguments("Child", []HostCallArgument{
		{Name: "newValue", Value: source.Clone(), Reference: valueReference},
		{Name: "index", Value: runtime.Long(6), Reference: indexReference},
	}, ast.SetAssignment)
	if err != nil {
		t.Fatalf("assign named Property Set: %v", err)
	}
	if got, valueErr := indexReference.value.Int64(); valueErr != nil || got != 7 {
		t.Errorf("ByRef index = %v, %v; want 7", indexReference.value, valueErr)
	}
	if indexReference.reads != 1 || indexReference.writes != 1 {
		t.Errorf("ByRef index callbacks = reads %d, writes %d; want one read and one write", indexReference.reads, indexReference.writes)
	}
	if valueReference.value.Kind() != runtime.ObjectKind {
		t.Errorf("final Property Set value reference kind = %s; want original Object reference", valueReference.value.Kind())
	}
	if valueReference.reads != 0 || valueReference.writes != 0 {
		t.Errorf("final Property Set value callbacks = reads %d, writes %d; want no access to caller storage", valueReference.reads, valueReference.writes)
	}
	storedValue, evalErr := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if storedValue.Kind() != runtime.NothingKind {
		t.Errorf("stored Property Set value kind = %s; want Nothing from the local ByVal value", storedValue.Kind())
	}
}

func TestHostNamedPropertyLetOptionalMissingIndexKeepsFinalValueByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostNamedOptionalSetterIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType},
				{Name: "storedValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = storedValue")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nstoredIndex = index\nnewValue = newValue + 1\nstoredValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New HostNamedOptionalSetterIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	object, err := instance.Object()
	if err != nil {
		t.Fatal(err)
	}
	class, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("instance object type = %T, want *classInstance", object)
	}
	readLong := func(expression string) int64 {
		t.Helper()
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", expression, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil {
			t.Fatalf("convert %s value %v: %v", expression, value, intErr)
		}
		return got
	}
	for _, tc := range []struct {
		name string
		indexArgument *HostCallArgument
		inputValue int32
		wantIndex int64
		wantValue int64
	}{
		{name: "optional index omitted by name", inputValue: 10, wantIndex: 6, wantValue: 11},
		{name: "optional index explicitly Missing", indexArgument: &HostCallArgument{Name: "index", Value: runtime.Missing()}, inputValue: 20, wantIndex: 6, wantValue: 21},
	} {
		t.Run(tc.name, func(t *testing.T) {
			valueReference := &propertySetterHostArgumentReference{value: runtime.Long(tc.inputValue)}
			args := make([]HostCallArgument, 0, 2)
			if tc.indexArgument != nil {
				args = append(args, *tc.indexArgument)
			}
			args = append(args, HostCallArgument{Name: "newValue", Value: runtime.Long(tc.inputValue), Reference: valueReference})
			_, callErr := class.AssignPropertyWithNamedArguments("Value", args, ast.LetAssignment)
			if callErr != nil {
				t.Fatalf("assign named Property Let: %v", callErr)
			}
			if valueReference.reads != 0 || valueReference.writes != 0 {
				t.Errorf("final value reference callbacks = reads %d, writes %d; want no access", valueReference.reads, valueReference.writes)
			}
			if got, valueErr := valueReference.value.Int64(); valueErr != nil || got != int64(tc.inputValue) {
				t.Errorf("caller final value = %v, %v; want unchanged %d", valueReference.value, valueErr, tc.inputValue)
			}
			if got := readLong("item.Index"); got != tc.wantIndex {
				t.Errorf("stored index = %d, want %d", got, tc.wantIndex)
			}
			if got := readLong("item.Value"); got != tc.wantValue {
				t.Errorf("stored value = %d, want %d", got, tc.wantValue)
			}
		})
	}
}

func TestHostNamedPropertySetOptionalMissingIndexKeepsFinalValueByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	sourceModule := &ast.Module{Name: "HostNamedOptionalPropertySetSource", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(sourceModule); err != nil {
		t.Fatalf("register source class: %v", err)
	}
	module := &ast.Module{
		Name: "HostNamedOptionalPropertySet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType},
				{Name: "stored", Type: objectType},
			}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: objectType, Body: parseStatementsForContext("Set Child = stored")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nstoredIndex = index\nSet newValue = Nothing\nSet stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New HostNamedOptionalPropertySet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New HostNamedOptionalPropertySetSource"))
	if err != nil {
		t.Fatal(err)
	}
	// Variant.Clone preserves the object identity but deliberately does not
	// acquire an owned reference. Keep the source alive across every subtest
	// with a Context-owned variable; otherwise the first ByVal activation
	// releases its last managed reference and later subtests reuse a disposed
	// class instance.
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatalf("retain source object for subtests: %v", err)
	}
	object, err := instance.Object()
	if err != nil {
		t.Fatal(err)
	}
	class, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("instance object type = %T, want *classInstance", object)
	}
	readIndex := func() int64 {
		t.Helper()
		value, evalErr := ctx.Evaluate(parseExpressionForContext("item.Index"))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil {
			t.Fatal(intErr)
		}
		return got
	}
	for _, tc := range []struct {
		name string
		missingIndex bool
		suppliedIndex bool
		aliasFinalReference bool
		wantIndex int64
		wantIndexReference int64
	}{
		{name: "optional index omitted by name", wantIndex: 6},
		{name: "optional index explicitly Missing", missingIndex: true, wantIndex: 6},
		{name: "optional ByRef index supplied after final value", suppliedIndex: true, wantIndex: 9, wantIndexReference: 9},
		{name: "final ByVal value shares index Host identity", suppliedIndex: true, aliasFinalReference: true, wantIndex: 9, wantIndexReference: 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var indexReference *propertySetterHostArgumentReference
			if tc.suppliedIndex {
				indexReference = &propertySetterHostArgumentReference{value: runtime.Long(8)}
			}
			valueReference := &propertySetterHostArgumentReference{value: source.Clone()}
			if tc.aliasFinalReference {
				valueReference = indexReference
			}
			args := []HostCallArgument{{Name: "newValue", Value: source.Clone(), Reference: valueReference}}
			if tc.missingIndex {
				args = append(args, HostCallArgument{Name: "index", Value: runtime.Missing()})
			} else if tc.suppliedIndex {
				args = append(args, HostCallArgument{Name: "index", Value: runtime.Long(8), Reference: indexReference})
			}
			_, callErr := class.AssignPropertyWithNamedArguments("Child", args, ast.SetAssignment)
			if callErr != nil {
				t.Fatalf("assign named Property Set: %v", callErr)
			}
			if tc.aliasFinalReference {
				if valueReference.reads != 1 || valueReference.writes != 1 {
					t.Errorf("shared Host reference callbacks = reads %d, writes %d; want exactly the index's one read/write", valueReference.reads, valueReference.writes)
				}
			} else {
				if valueReference.reads != 0 || valueReference.writes != 0 {
					t.Errorf("final value reference callbacks = reads %d, writes %d; want no access", valueReference.reads, valueReference.writes)
				}
				if valueReference.value.Kind() != runtime.ObjectKind {
					t.Errorf("caller final value kind = %s, want unchanged Object", valueReference.value.Kind())
				}
			}
			if got := readIndex(); got != tc.wantIndex {
				t.Errorf("stored index = %d, want %d", got, tc.wantIndex)
			}
			if indexReference != nil {
				if got, valueErr := indexReference.value.Int64(); valueErr != nil || got != tc.wantIndexReference {
					t.Errorf("Optional ByRef index reference = %v, %v; want %d", indexReference.value, valueErr, tc.wantIndexReference)
				}
				if indexReference.reads != 1 || indexReference.writes != 1 {
					t.Errorf("Optional ByRef index callbacks = reads %d, writes %d; want one read and one write", indexReference.reads, indexReference.writes)
				}
			}
			stored, getErr := ctx.Evaluate(parseExpressionForContext("item.Child"))
			if getErr != nil {
				t.Fatal(getErr)
			}
			if stored.Kind() != runtime.NothingKind {
				t.Errorf("stored Property Set value kind = %s, want Nothing", stored.Kind())
			}
		})
	}
}

