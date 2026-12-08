package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestArrayTransactionPreflightReleasesSnapshotForInvalidTargetKind(t *testing.T) {
	for _, operation := range []string{
		"ReDim objectValue(0 To 1)",
		"Erase objectValue",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected non-array target to be rejected")
			}
			if gotClones, gotReleases := state.clones-beforeClones, state.releases-beforeReleases; gotClones != 1 || gotReleases != 1 {
				t.Fatalf("invalid target snapshot ownership delta: AddRef=%d Release=%d, want 1 each", gotClones, gotReleases)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}
