package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// Arrays and UDT fields are value containers, but object members inside them
// still represent independently owned Automation references. Replacing a
// nested reference graph must release the old graph, preserve failed releases
// for retry, and release the replacement graph exactly once at scope exit.
func TestEnvironmentReplacesNestedObjectReferenceGraphAndRetriesFailedRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	oldArray := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.ObjectValue(&environmentOwnedObject{state: state}),
		runtime.ObjectValue(&environmentOwnedObject{state: state}),
	}, 0)
	newUDT := runtime.UserDefinedValue("Container", map[string]runtime.Variant{
		"Items": runtime.ArrayWithLowerBound([]runtime.Variant{
			runtime.ObjectValue(&environmentOwnedObject{state: state}),
			runtime.ObjectValue(&environmentOwnedObject{state: state}),
		}, 1),
	})

	env := NewEnvironment()
	if err := env.Declare("payload", oldArray, false); err != nil {
		t.Fatalf("declare original object array: %v", err)
	}
	cell, err := env.findVariable("payload")
	if err != nil {
		t.Fatal(err)
	}
	if state.clones != 2 {
		t.Fatalf("initial nested AddRef count = %d, want 2", state.clones)
	}

	// The replacement is committed after acquiring its references. One old
	// array element deliberately fails Release while the other closes successfully.
	// The failed Release remains outstanding; the successful one decrements the
	// live clone count, so the new graph (2) plus one pending old reference = 3.
	if err := cell.assignValue(newUDT, ast.LetAssignment); err == nil {
		t.Fatal("expected one failed Release while replacing the array with a UDT")
	}
	if state.clones != 3 {
		t.Fatalf("outstanding references after replacement = %d, want 3 (new graph + failed old Release)", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("successful old-graph Releases before retry = %d, want 1", state.releases)
	}
	if len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("pending object graphs = %d, want 1 failed old graph", len(cell.pendingObjectCleanup))
	}

	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retry old nested graph cleanup: %v", err)
	}
	if len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("pending object graphs after retry = %d, want 0", len(cell.pendingObjectCleanup))
	}
	if state.releases != 2 {
		t.Fatalf("old graph Releases after retry = %d, want 2", state.releases)
	}

	current, err := cell.currentValue()
	if err != nil {
		t.Fatalf("read replacement UDT: %v", err)
	}
	if name, nameErr := current.UserDefinedTypeName(); nameErr != nil || name != "Container" {
		t.Fatalf("replacement value type = %q, err = %v; want Container", name, nameErr)
	}
	items, err := current.Field("Items")
	if err != nil {
		t.Fatalf("read nested array field: %v", err)
	}
	if bounds, boundsErr := items.ArrayBounds(); boundsErr != nil || len(bounds) != 1 || bounds[0].Lower != 1 {
		t.Fatalf("nested array bounds = %v, err = %v; want lower bound 1", bounds, boundsErr)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("close environment with replacement UDT: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("total nested object Releases = %d, want 4", state.releases)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("second environment Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("repeated Close released nested references twice: %d", state.releases)
	}
}
