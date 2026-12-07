package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type environmentCloseReentrantState struct {
	closeCalls int
	nestedErr  error
}

type environmentCloseReentrantObject struct {
	state    *environmentCloseReentrantState
	onClose  func()
}

func (o *environmentCloseReentrantObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloseReentrantObject{state: o.state, onClose: o.onClose}, nil
}

func (o *environmentCloseReentrantObject) Close() error {
	o.state.closeCalls++
	if o.onClose != nil {
		callback := o.onClose
		o.onClose = nil
		callback()
	}
	return nil
}

func TestEnvironmentCloseRejectsReentrantCloseFromReleaseCallback(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		state.nestedErr = env.Close()
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("outer Close: %v", err)
	}
	if !errors.Is(state.nestedErr, ErrEnvironmentClosing) {
		t.Fatalf("nested Close error = %v, want ErrEnvironmentClosing", state.nestedErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("object Close calls = %d, want exactly 1", state.closeCalls)
	}
	if !env.closed || env.closing {
		t.Fatalf("environment lifecycle after Close: closed=%v closing=%v, want true/false", env.closed, env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close after teardown: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("object Close calls after idempotent Close = %d, want 1", state.closeCalls)
	}
}
