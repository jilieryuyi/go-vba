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
	if _, err := ctx.Evaluate(parseExpressionForContext("holder.Value")); err != nil {
		t.Fatalf("Property Get after releasing prior result: %v", err)
	}
	// The second Evaluate result is caller-owned as well; close it explicitly.
	second, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatalf("evaluate Property Get again: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(second); err != nil {
		t.Fatalf("release second Property Get result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("Property Get object references unbalanced after teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
