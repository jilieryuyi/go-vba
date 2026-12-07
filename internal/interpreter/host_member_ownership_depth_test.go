package interpreter

import (
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failure at each nesting boundary must roll back every reference acquired
// by the inner boundaries, not only the result owned by the failing boundary.
func TestNestedHostMemberRetentionFailureAtEveryDepthRollsBackOwnership(t *testing.T) {
	for failAt := 1; failAt <= 4; failAt++ {
		t.Run(fmt.Sprintf("boundary_%d", failAt), func(t *testing.T) {
			const depth = 4
			argumentStates := make([]*environmentOwnedObjectState, depth)
			arguments := make([]runtime.Variant, depth)
			for i := range argumentStates {
				argumentStates[i] = &environmentOwnedObjectState{}
				argument, err := runtime.CloneOwnedObjectReferences(
					runtime.ObjectValue(&environmentOwnedObject{state: argumentStates[i]}),
				)
				if err != nil {
					t.Fatalf("clone argument %d: %v", i+1, err)
				}
				arguments[i] = argument
			}

			resultState := &failOnCloneCallState{failAt: failAt}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			var invoke func(int) (runtime.Variant, error)
			invoke = func(level int) (runtime.Variant, error) {
				return ctx.invokeHostMemberCall([]runtime.Variant{arguments[level]}, func() (runtime.Variant, error) {
					if level == depth-1 {
						return runtime.ObjectValue(&failOnCloneCallObject{state: resultState}), nil
					}
					return invoke(level + 1)
				})
			}

			_, err := invoke(0)
			if err == nil {
				t.Fatal("nested Host invocation succeeded; want injected AddRef failure")
			}
			if resultState.cloneCalls != failAt {
				t.Fatalf("AddRef attempts = %d, want %d", resultState.cloneCalls, failAt)
			}
			// The raw result and each successfully retained intermediate result
			// must be released exactly once when any enclosing retain fails.
			if resultState.releases != failAt {
				t.Fatalf("result Releases = %d, want %d", resultState.releases, failAt)
			}
			for i, state := range argumentStates {
				if state.releases != 1 {
					t.Errorf("argument %d Releases = %d, want 1", i+1, state.releases)
				}
			}
			if len(ctx.pendingVariantCleanup) != 0 || len(ctx.pendingCloneCleanup) != 0 {
				t.Fatalf("pending cleanup after rollback: variants=%d clone=%d",
					len(ctx.pendingVariantCleanup), len(ctx.pendingCloneCleanup))
			}
			if closeErr := ctx.Close(); closeErr != nil {
				t.Fatalf("context Close after rollback: %v", closeErr)
			}
			if resultState.releases != failAt {
				t.Errorf("result Releases after Close = %d, want %d (no duplicate cleanup)",
					resultState.releases, failAt)
			}
			for i, state := range argumentStates {
				if state.releases != 1 {
					t.Errorf("argument %d Releases after Close = %d, want 1", i+1, state.releases)
				}
			}
		})
	}
}
