package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestReDimReleasesEarlierStagedSnapshotsWhenLaterBoundEvaluationFails(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim first(), second()
ReDim first(0 To 1), second(0 To 1)
Set first(0) = objectValue
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("initialize arrays: %v", err)
	}
	beforeClones, beforeReleases := state.clones, state.releases

	err := ctx.Execute(parseStatementsForContext("ReDim Preserve first(0 To 2), second(0 To 1 / 0)"))
	if err == nil {
		t.Fatal("expected later bound evaluation to fail")
	}
	if state.clones <= beforeClones {
		t.Fatalf("first target was not staged before later bound failed: AddRef before=%d after=%d", beforeClones, state.clones)
	}
	if state.releases <= beforeReleases {
		t.Fatalf("temporary staged object references were not released: Release before=%d after=%d", beforeReleases, state.releases)
	}
	for _, name := range []string{"first", "second"} {
		value, readErr := ctx.Evaluate(parseExpressionForContext(name))
		if readErr != nil {
			t.Fatalf("read %s: %v", name, readErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil {
			t.Fatalf("read %s bounds: %v", name, boundsErr)
		}
		if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
			t.Fatalf("%s bounds after failed transaction = %#v, want original 0 To 1", name, bounds)
		}
		if closeErr := runtime.CloseOwnedObjectReferences(value); closeErr != nil {
			t.Fatalf("close %s snapshot: %v", name, closeErr)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object references unbalanced after failed transaction: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
