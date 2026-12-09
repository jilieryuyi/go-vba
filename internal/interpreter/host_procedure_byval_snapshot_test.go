package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type hostByValArraySnapshotReference struct {
	value runtime.Variant
	reads int
	writes int
}

func (r *hostByValArraySnapshotReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value, nil
}

func (r *hostByValArraySnapshotReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value
	return nil
}

// Host-owned mutable Variant payloads must be cloned at the ByVal boundary.
// A callee may mutate its local array, but must not mutate the adapter's value
// merely because Read returned a Variant sharing the same backing storage.
func TestHostProcedureByValArrayClonesHostReadSnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValArraySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Overwrite", ast.SubProcedure, []*ast.Parameter{{
				Name: "values",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
				Dimensions: []*ast.ArrayBound{{}},
			}}, nil, "values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(10))
	if err != nil {
		t.Fatal(err)
	}
	reference := &hostByValArraySnapshotReference{value: array}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostByValArraySnapshot", "Overwrite", []HostCallArgument{{
		Value: runtime.Empty(), Reference: reference,
	}})
	if err != nil {
		t.Fatalf("invoke ByVal procedure: %v", err)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read adapter-owned array: %v", err)
	}
	if number, convErr := got.Int64(); convErr != nil || number != 10 {
		t.Fatalf("adapter array element = %v, %v; want 10 (ByVal callee must mutate only its clone)", got, convErr)
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/0 for ByVal snapshot", reference.reads, reference.writes)
	}
}
