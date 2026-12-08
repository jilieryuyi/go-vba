package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type activationPanicPayloadState struct {
	attempts int
	releases int
	payload  any
	panicNil bool
}

type activationPanicPayloadObject struct {
	state *activationPanicPayloadState
}

func (*activationPanicPayloadObject) VBATypeName() string { return "ActivationPanicPayload" }

func (o *activationPanicPayloadObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &activationPanicPayloadObject{state: o.state}, nil
}

func (o *activationPanicPayloadObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		if o.state.panicNil {
			panic(nil)
		}
		panic(o.state.payload)
	}
	o.state.releases++
	return nil
}

func TestContextClosePreservesNonErrorActivationCleanupPanicPayload(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	payload := struct {
		Operation string
		Code      int
	}{Operation: "native Release", Code: 17}
	state := &activationPanicPayloadState{payload: payload}

	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(&activationPanicPayloadObject{state: state}), false); err != nil {
		t.Fatalf("declare activation object: %v", err)
	}
	ctx.pendingFrameCleanup = []*Environment{frame}

	err := ctx.Close()
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first Close error = %T (%v), want InterpreterCallbackPanicError", err, err)
	}
	if panicErr.Value != payload {
		t.Fatalf("preserved panic payload = %#v, want %#v", panicErr.Value, payload)
	}
	if state.attempts != 1 || state.releases != 0 {
		t.Fatalf("first cleanup attempts/releases = %d/%d, want 1/0", state.attempts, state.releases)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1", len(ctx.pendingFrameCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry the failed Release: %v", err)
	}
	if state.attempts != 2 || state.releases != 1 || len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("final cleanup attempts/releases/pending = %d/%d/%d, want 2/1/0", state.attempts, state.releases, len(ctx.pendingFrameCleanup))
	}
}

func TestContextCloseContainsNilActivationCleanupPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &activationPanicPayloadState{panicNil: true}

	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(&activationPanicPayloadObject{state: state}), false); err != nil {
		t.Fatalf("declare activation object: %v", err)
	}
	ctx.pendingFrameCleanup = []*Environment{frame}

	err := ctx.Close()
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Close error = %T (%v), want InterpreterCallbackPanicError for panic(nil)", err, err)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after panic(nil): %v", err)
	}
	if state.attempts != 2 || state.releases != 1 {
		t.Fatalf("cleanup attempts/releases = %d/%d, want 2/1", state.attempts, state.releases)
	}
}
