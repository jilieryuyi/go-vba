package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
