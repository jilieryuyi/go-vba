package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A later target can fail during preflight, before the transaction reaches
// bound evaluation or replacement staging. Snapshots acquired for earlier
// targets must still be released on every such exit.
func TestArrayTransactionPreflightReleasesEarlierSnapshots(t *testing.T) {
	for _, operation := range []string{
		"ReDim first(0 To 2), objectValue(0 To 1)",
		"Erase first, objectValue",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := `
Dim first()
ReDim first(0 To 1)
Set first(0) = objectValue
Set first(1) = objectValue
`
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize array: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected later non-array target to be rejected")
			}
			cloneDelta := state.clones - beforeClones
			releaseDelta := state.releases - beforeReleases
			if cloneDelta == 0 {
				t.Fatal("preflight did not acquire an owned snapshot for the earlier array")
			}
			if releaseDelta != cloneDelta {
				t.Fatalf("preflight snapshot ownership delta: AddRef=%d Release=%d, want balanced", cloneDelta, releaseDelta)
			}

			array, err := ctx.Evaluate(parseExpressionForContext("first"))
			if err != nil {
				t.Fatalf("read original array: %v", err)
			}
			bounds, err := array.ArrayBounds()
			if err != nil {
				t.Fatalf("read original bounds: %v", err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("array bounds after rejected transaction = %#v, want original 0 To 1", bounds)
			}
			if err := runtime.CloseOwnedObjectReferences(array); err != nil {
				t.Fatalf("close array snapshot: %v", err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object references unbalanced after context teardown: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

func TestArrayTransactionPreflightReleasesSnapshotOnDuplicateTarget(t *testing.T) {
	for _, operation := range []string{
		"ReDim first(0 To 1), first(0 To 2)",
		"Erase first, first",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := `
Dim first()
ReDim first(0 To 1)
Set first(0) = objectValue
`
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize array: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected duplicate target to be rejected")
			}
			cloneDelta := state.clones - beforeClones
			releaseDelta := state.releases - beforeReleases
			if cloneDelta == 0 || releaseDelta != cloneDelta {
				t.Fatalf("duplicate-target snapshot ownership delta: AddRef=%d Release=%d, want positive balanced counts", cloneDelta, releaseDelta)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object references unbalanced after context teardown: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}
