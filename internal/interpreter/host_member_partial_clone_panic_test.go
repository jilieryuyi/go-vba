package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errPartialClonePanicOnce = errors.New("simulated native Release panic")

type panicPartialCloneState struct {
	cloneCalls int
	releases   int
	failAt     int
	panicClose bool
}

type panicPartialCloneObject struct {
	state  *panicPartialCloneState
	closed bool
}

func (o *panicPartialCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls++
	clone := &panicPartialCloneObject{state: o.state}
	if o.state.cloneCalls == o.state.failAt {
		return clone, errPartialCloneAfterAcquire
	}
	return clone, nil
}

func (o *panicPartialCloneObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.panicClose {
		o.state.panicClose = false
		panic(errPartialClonePanicOnce)
	}
	o.closed = true
	o.state.releases++
	return nil
}

// A native Release panic during rollback must not lose the partially acquired
// reference. The runtime converts it into retryable cleanup state, and a later
// EvaluationContext.Close completes the release without double-closing siblings.
func TestNestedHostPartialCloneRollbackReleasePanicRemainsRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &panicPartialCloneState{
		failAt:     2, // inner retain succeeds; outer retain returns clone + error
		panicClose: true,
	}

	var invoke func(int) (runtime.Variant, error)
	invoke = func(level int) (runtime.Variant, error) {
		return ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
			if level == 1 {
				return runtime.ObjectValue(&panicPartialCloneObject{state: state}), nil
			}
			return invoke(level + 1)
		})
	}

	_, err := invoke(0)
	if err == nil || !errors.Is(err, errPartialCloneAfterAcquire) {
		t.Fatalf("nested invocation error = %v, want partial clone failure", err)
	}
	if !strings.Contains(err.Error(), errPartialClonePanicOnce.Error()) {
		t.Fatalf("nested invocation error = %v, want rollback Release panic context", err)
	}
	if state.cloneCalls != 2 {
		t.Fatalf("AddRef attempts = %d, want 2", state.cloneCalls)
	}
	if state.releases != 2 {
		t.Fatalf("successful Releases before retry = %d, want 2 (raw + inner retained)", state.releases)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup entries = %d, want 1", len(ctx.pendingCloneCleanup))
	}

	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close should retry panicked partial-clone Release: %v", closeErr)
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d, want 0", len(ctx.pendingCloneCleanup))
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
