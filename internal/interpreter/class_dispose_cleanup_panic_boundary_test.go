package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type directDisposePanicState struct {
	attempts int
}

type directDisposePanicObject struct {
	state *directDisposePanicState
	closed bool
}

func (o *directDisposePanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &directDisposePanicObject{state: o.state}, nil
}

func (o *directDisposePanicObject) Close() error {
	if o == nil || o.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 {
		panic(nil)
	}
	o.closed = true
	return nil
}

func TestReleaseObjectContainsCleanupPanicAndAllowsRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &directDisposePanicState{}
	fields := NewChildEnvironment(ctx.projectEnvironment())
	if err := fields.Declare("resource", runtime.ObjectValue(&directDisposePanicObject{state: state}), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "DirectDisposePanicProbe"}},
		fields: fields,
		initialized: true,
		staticLocals: make(map[string]*Environment),
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	ctx.registerClassInstance(instance)
	value := runtime.ObjectValue(instance)

	firstErr := ctx.ReleaseObject(value)
	if firstErr == nil {
		t.Fatal("first ReleaseObject succeeded despite cleanup panic")
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first ReleaseObject error = %T (%v), want InterpreterCallbackPanicError", firstErr, firstErr)
	}
	if state.attempts != 1 {
		t.Fatalf("cleanup attempts after panic = %d, want 1", state.attempts)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed after cleanup panic")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after cleanup panic = %d, want 1", got)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject retry: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("cleanup attempts after retry = %d, want 2", state.attempts)
	}
	if !instance.isDisposed() {
		t.Fatal("instance not disposed after successful cleanup retry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
