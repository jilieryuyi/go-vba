package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// ReDim Preserve and Erase must operate on the actual nested UDT array field,
// preserving retained elements and releasing removed object references.
func TestNestedUDTTypedObjectArrayReDimPreserveAndEraseOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	className := "NestedResizeArrayObject"
	if err := ctx.RegisterClassModule(&ast.Module{Name: className, Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	recordType := &ast.TypeReference{Name: "NestedResizeArrayRecord"}
	module := &ast.Module{
		Name: "NestedTypedObjectArrayResize",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: recordType.Name, Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: &ast.TypeReference{Name: className, IsObject: true}, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: recordType}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 1)\n"+
			"Set source.Items(0) = New "+className+"\n"+
			"Set source.Items(1) = New "+className,
	)); err != nil {
		t.Fatalf("initialize nested typed object array: %v", err)
	}

	readInstance := func(index int64) *classInstance {
		t.Helper()
		source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
		if err != nil {
			t.Fatal(err)
		}
		items, err := source.Field("Items")
		if err != nil {
			t.Fatal(err)
		}
		value, err := items.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("source.Items(%d): %v", index, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read object source.Items(%d): %v", index, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("source.Items(%d) has type %T, want *classInstance", index, object)
		}
		return instance
	}

	kept := readInstance(0)
	removed := readInstance(1)
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim Preserve source.Items(0 To 0)")); err != nil {
		t.Fatalf("ReDim Preserve nested array field: %v", err)
	}
	if kept.isDisposed() {
		t.Fatal("ReDim Preserve disposed the retained element")
	}
	if !removed.isDisposed() {
		t.Fatal("ReDim Preserve shrink did not release the removed element")
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Erase source.Items")); err != nil {
		t.Fatalf("Erase nested array field: %v", err)
	}
	if !kept.isDisposed() {
		t.Fatal("Erase did not release the last retained element")
	}
	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	erased, err := source.Field("Items")
	if err != nil {
		t.Fatalf("read erased nested array: %v", err)
	}
	if erased.Kind() != runtime.ArrayKind || erased.IsArrayAllocated() {
		t.Fatalf("nested dynamic array after Erase: kind=%s allocated=%v; want unallocated array", erased.Kind(), erased.IsArrayAllocated())
	}
	if err := runtime.CloseOwnedObjectReferences(erased); err != nil {
		t.Fatalf("release erased array snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after teardown = %d; want 0", got)
	}
}
