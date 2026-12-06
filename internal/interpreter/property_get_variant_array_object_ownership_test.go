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
