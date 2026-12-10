package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
