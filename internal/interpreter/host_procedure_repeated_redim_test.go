package interpreter

import (
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostProcedureRepeatedReDimPreserveCommitsFinalArrayMetadataOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRepeatedReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeTwice", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: ReDim Preserve values(-1 To 5): values(5) = 66"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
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
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "repeated-redim-preserve-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayRepeatedReDim", "ResizeTwice", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke procedure with repeated ReDim Preserve: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want one snapshot and one final commit", storage.reads, storage.writes)
	}

	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 5}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host arguments = %#v, want one array value", updated)
	}
	updatedBounds, updatedBoundsErr := updated[0].Value.ArrayBounds()
	if updatedBoundsErr != nil || !reflect.DeepEqual(updatedBounds, wantBounds) {
		t.Fatalf("updated argument bounds = %#v, %v; want %#v", updatedBounds, updatedBoundsErr, wantBounds)
	}

	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44, 5: 66} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}
