package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errPartialCloneAfterAcquire = errors.New("partial clone failed after acquiring reference")
var errTransientPartialCloneRelease = errors.New("transient partial-clone Release failure")

type retryPartialCloneState struct {
	cloneCalls int
	releases   int
	failAt     int
	failClose  int
}

type retryPartialCloneObject struct {
	state  *retryPartialCloneState
	closed bool
}

func (o *retryPartialCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls++
	clone := &retryPartialCloneObject{state: o.state}
	if o.state.cloneCalls == o.state.failAt {
		return clone, errPartialCloneAfterAcquire
	}
	return clone, nil
}

func (o *retryPartialCloneObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.failClose > 0 {
		o.state.failClose--
		return errTransientPartialCloneRelease
	}
	o.closed = true
	o.state.releases++
	return nil
}

// A failed Release while rolling back a partially acquired clone must remain
// owned by EvaluationContext and be retried by Close, including when the
// failure occurs in an outer nested Host result-retention boundary.
func TestNestedHostPartialCloneRollbackReleaseFailureRetriesOnContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &retryPartialCloneState{
		failAt:    2, // inner retain succeeds; outer retain returns clone + error
		failClose: 1, // rollback of the partial outer clone fails once
	}

	var invoke func(int) (runtime.Variant, error)
	invoke = func(level int) (runtime.Variant, error) {
		return ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
			if level == 1 {
				return runtime.ObjectValue(&retryPartialCloneObject{state: state}), nil
			}
			return invoke(level + 1)
		})
	}

	_, err := invoke(0)
	if err == nil || !errors.Is(err, errPartialCloneAfterAcquire) {
		t.Fatalf("nested invocation error = %v, want partial clone failure", err)
	}
	if state.cloneCalls != 2 {
		t.Fatalf("AddRef attempts = %d, want 2", state.cloneCalls)
	}
	if state.releases != 2 {
		t.Fatalf("successful Releases before context Close = %d, want 2 (raw + inner retained)", state.releases)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup entries = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending variant cleanup entries = %d, want 0", len(ctx.pendingVariantCleanup))
	}

	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close should retry partial clone Release: %v", closeErr)
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after Close = %d, want 0", len(ctx.pendingCloneCleanup))
	}
	if state.releases != 3 {
		t.Fatalf("successful Releases after retry = %d, want 3", state.releases)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("second context Close: %v", closeErr)
	}
	if state.releases != 3 {
		t.Fatalf("Release count after repeated Close = %d, want 3", state.releases)
	}
}
