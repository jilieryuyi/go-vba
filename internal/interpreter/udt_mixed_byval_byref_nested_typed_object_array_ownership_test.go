package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing the same nested UDT value through ByVal and ByRef must create two
// distinct storage views while retaining the shared object until its final
// owning slot is replaced.
func TestMixedByValAndByRefNestedUDTTypedObjectArrayOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var original *classInstance
	if err := ctx.RegisterBuiltinFunction("OriginalDisposed", func([]runtime.Variant) (runtime.Variant, error) {
		if original == nil {
			return runtime.Empty(), errors.New("original object has not been initialized")
		}
		return runtime.Boolean(original.isDisposed()), nil
	}); err != nil {
		t.Fatalf("register disposal probe: %v", err)
	}
	className := "MixedNestedArrayLeaseObject"
	if err := ctx.RegisterClassModule(&ast.Module{Name: className, Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register object class: %v", err)
	}

	recordType := &ast.TypeReference{Name: "MixedNestedObjectArrayRecord"}
	module := &ast.Module{
		Name: "MixedNestedObjectArrayPassing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: recordType.Name, Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: &ast.TypeReference{Name: className, IsObject: true}, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: recordType}, {Name: "observedDisposed", Type: &ast.TypeReference{Name: "Boolean"}}}},
			procedure("ReplaceMixedNestedObjectArray", ast.SubProcedure, []*ast.Parameter{
				{Name: "snapshot", Type: recordType, Passing: ast.ByVal},
				{Name: "writable", Type: recordType, Passing: ast.ByRef},
			}, nil,
				"Set writable.Items(0) = New "+className+"\n"+
					"observedDisposed = OriginalDisposed()\n"+
					"Set snapshot.Items(0) = Nothing"),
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
		t.Fatalf("read original object: %v", err)
	}
	beforeObject, err := before.Object()
	if err != nil {
		t.Fatalf("extract original object: %v", err)
	}
	original, ok = beforeObject.(*classInstance)
	if !ok {
		t.Fatalf("original object type = %T, want *classInstance", beforeObject)
	}
	if err := runtime.CloseOwnedObjectReferences(before); err != nil {
		t.Fatalf("release original inspection snapshot: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReplaceMixedNestedObjectArray source, source",
	)); err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef procedure: %v", err)
	}
	if original.isDisposed() {
		t.Fatal("ByVal snapshot failed to retain the original after ByRef replaced the caller slot")
	}
	observedCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("observedDisposed")
	if err != nil {
		t.Fatalf("read in-call disposal observation: %v", err)
	}
	observed, err := observedCell.Bool()
	if err != nil {
		t.Fatalf("decode in-call disposal observation: %v", err)
	}
	if observed {
		t.Fatal("original object was disposed before the ByVal snapshot released its slot")
	}
	if !original.isDisposed() {
		t.Fatal("original object remains alive after both the ByVal snapshot and ByRef caller slot released it")
	}

	after, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read replacement object: %v", err)
	}
	if after.Kind() != runtime.ObjectKind {
		t.Fatalf("replacement element kind = %s, want Object", after.Kind())
	}
	afterObject, err := after.Object()
	if err != nil {
		t.Fatalf("extract replacement object: %v", err)
	}
	replacement, ok := afterObject.(*classInstance)
	if !ok {
		t.Fatalf("replacement object type = %T, want *classInstance", afterObject)
	}
	if replacement == original {
		t.Fatal("ByRef writeback did not replace the caller's original object")
	}
	if replacement.isDisposed() {
		t.Fatal("replacement object was disposed while still stored by the caller")
	}
	if err := runtime.CloseOwnedObjectReferences(after); err != nil {
		t.Fatalf("release replacement inspection snapshot: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after teardown = %d, want 0", got)
	}
}
