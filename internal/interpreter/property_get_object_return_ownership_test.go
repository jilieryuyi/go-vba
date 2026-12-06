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
