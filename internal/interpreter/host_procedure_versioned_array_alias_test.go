package interpreter

import (
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing the same versioned Host array to two ByRef parameters must produce
// one coherent VBA working location and one atomic Host compare-and-write.
// Both parameter names must observe ReDim and element writes through the alias.
func TestHostProcedureVersionedArrayDuplicateByRefAliasesShareOneCommit(t *testing.T) {
	const moduleName = "HostVersionedArrayDuplicateAliases"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAliases", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"),
				arrayParameter("second"),
			}, nil, "ReDim Preserve first(-1 To 2): first(2) = 40: second(2) = second(2) + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &versionedHostArrayTestReference{
		identity: "one-host-array-location",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: initialBounds,
			ElementTypeIdentity: "host-long-alias-test-v1",
		},
		version: "v1",
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "MutateAliases", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host array parameters: %v", err)
	}

	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	if !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host array metadata bounds = %#v; want %#v", storage.metadata.Bounds, wantBounds)
	}
	got, err := storage.value.ArrayAt([]int64{2})
	if err != nil {
		t.Fatalf("read aliased ReDim element: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("Host array element 2 = %v, %v; want 42 after both aliases mutate one working copy", got, numberErr)
	}
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 || storage.legacyReads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d; want 1/1/0/0",
			storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("Host array version = %q; want v1-next", storage.version)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		if argument.Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated argument %d kind = %s; want Array", index+1, argument.Value.Kind())
		}
		bounds, boundsErr := argument.Value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
			t.Fatalf("updated argument %d bounds = %#v, %v; want %#v", index+1, bounds, boundsErr, wantBounds)
		}
	}
}
