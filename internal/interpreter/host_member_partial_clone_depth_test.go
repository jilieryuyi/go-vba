package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type partialHostCloneState struct {
	cloneCalls int
	releases   int
	failAt     int
}

type partialHostCloneObject struct {
	state  *partialHostCloneState
	closed bool
}

func (o *partialHostCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls++
	clone := &partialHostCloneObject{state: o.state}
	if o.state.cloneCalls == o.state.failAt {
		// A Host may have acquired a reference before discovering an error.
		// Returning both values requires the runtime to roll back the partial
		// acquisition rather than dropping the non-nil clone.
		return clone, errPartialHostCloneFailure
	}
	return clone, nil
}

func (o *partialHostCloneObject) Close() error {
	if o.closed {
		return nil
	}
	o.closed = true
	o.state.releases++
	return nil
}

// Every nested Host result-retention boundary must roll back a partially
// acquired clone when AddRef returns (clone, error), not only when it returns
// (nil, error). This is the failure shape used by adapters that can acquire a
// reference before a later native operation reports failure.
func TestNestedHostMemberPartialCloneFailureAtEveryDepthRollsBackOwnership(t *testing.T) {
	for failAt := 1; failAt <= 4; failAt++ {
		t.Run(fmt.Sprintf("boundary_%d", failAt), func(t *testing.T) {
			const depth = 4
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			state := &partialHostCloneState{failAt: failAt}
			var invoke func(int) (runtime.Variant, error)
			invoke = func(level int) (runtime.Variant, error) {
				return ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
					if level == depth-1 {
						return runtime.ObjectValue(&partialHostCloneObject{state: state}), nil
					}
					return invoke(level + 1)
				})
			}

			_, err := invoke(0)
			if err == nil || !errors.Is(err, errPartialHostCloneFailure) {
				t.Fatalf("nested Host error = %v, want partial AddRef failure", err)
			}
			if state.cloneCalls != failAt {
				t.Fatalf("AddRef attempts = %d, want %d", state.cloneCalls, failAt)
			}
			if state.releases != failAt {
				t.Fatalf("released partial/intermediate references = %d, want %d", state.releases, failAt)
			}
			if len(ctx.pendingVariantCleanup) != 0 || len(ctx.pendingCloneCleanup) != 0 {
				t.Fatalf("pending cleanup after successful rollback: variants=%d clone=%d",
					len(ctx.pendingVariantCleanup), len(ctx.pendingCloneCleanup))
			}
			if closeErr := ctx.Close(); closeErr != nil {
				t.Fatalf("context Close after rollback: %v", closeErr)
			}
			if state.releases != failAt {
				t.Errorf("Release count after Close = %d, want %d (no duplicate cleanup)",
					state.releases, failAt)
			}
		})
	}
}

var errPartialHostCloneFailure = errors.New("simulated partial AddRef failure")
