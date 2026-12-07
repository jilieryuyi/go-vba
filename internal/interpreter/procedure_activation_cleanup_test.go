package interpreter

import (
	"errors"
	"testing"
)

func TestCloseProcedureActivationWithPreservesCleanupError(t *testing.T) {
	want := errors.New("release failed")
	err := closeProcedureActivationWith(func() error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("cleanup error = %v, want wrapped %v", err, want)
	}
}

func TestCloseProcedureActivationWithContainsNonNilPanic(t *testing.T) {
	payload := errors.New("cleanup panic payload")
	err := closeProcedureActivationWith(func() error { panic(payload) })
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("cleanup error = %T (%v), want InterpreterCallbackPanicError", err, err)
	}
	if !errors.Is(err, payload) {
		t.Fatalf("cleanup error = %v, want original panic payload discoverable", err)
	}
	if panicErr.Value != payload {
		t.Fatalf("panic payload = %#v, want %#v", panicErr.Value, payload)
	}
}

func TestCloseProcedureActivationWithContainsPanicNil(t *testing.T) {
	err := closeProcedureActivationWith(func() error { panic(nil) })
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("cleanup error = %T (%v), want InterpreterCallbackPanicError", err, err)
	}
	if panicErr.Value == nil {
		t.Fatal("panic(nil) payload was not retained by the completion-state boundary")
	}
}

func TestCloseProcedureActivationWithNilCallback(t *testing.T) {
	if err := closeProcedureActivationWith(nil); err != nil {
		t.Fatalf("nil cleanup callback error = %v, want nil", err)
	}
}
