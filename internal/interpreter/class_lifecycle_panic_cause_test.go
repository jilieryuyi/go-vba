package interpreter

import (
	"errors"
	"strings"
	"testing"
)

func TestClassInitializePanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("initializer panic cause")
	err := invokeClassInitialize(func() error {
		panic(cause)
	})
	if !errors.Is(err, cause) {
		t.Fatalf("initialize error = %v, want errors.Is original panic cause", err)
	}
	var panicErr *classLifecyclePanicError
	if !errors.As(err, &panicErr) || panicErr.lifecycle != "Class_Initialize" {
		t.Fatalf("initialize error type = %T (%v), want typed Class_Initialize panic", err, err)
	}
	if !strings.Contains(err.Error(), "Class_Initialize panicked") {
		t.Fatalf("initialize error = %v, want lifecycle diagnostic", err)
	}
}

func TestClassTerminatePanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("terminator panic cause")
	err := invokeClassTerminate(nil, func() error {
		panic(cause)
	})
	if !errors.Is(err, cause) {
		t.Fatalf("terminate error = %v, want errors.Is original panic cause", err)
	}
	var panicErr *classLifecyclePanicError
	if !errors.As(err, &panicErr) || panicErr.lifecycle != "Class_Terminate" {
		t.Fatalf("terminate error type = %T (%v), want typed Class_Terminate panic", err, err)
	}
	if !strings.Contains(err.Error(), "Class_Terminate panicked") {
		t.Fatalf("terminate error = %v, want lifecycle diagnostic", err)
	}
}

func TestClassLifecycleBoundariesContainNilPanic(t *testing.T) {
	t.Run("Class_Initialize", func(t *testing.T) {
		err := invokeClassInitialize(func() error {
			panic(nil)
		})
		if err == nil || !strings.Contains(err.Error(), "Class_Initialize panicked") {
			t.Fatalf("initialize error = %v, want contained nil panic", err)
		}
		var panicErr *classLifecyclePanicError
		if !errors.As(err, &panicErr) || panicErr.lifecycle != "Class_Initialize" {
			t.Fatalf("initialize error type = %T, want Class_Initialize panic", err)
		}
	})
	t.Run("Class_Terminate", func(t *testing.T) {
		err := invokeClassTerminate(nil, func() error {
			panic(nil)
		})
		if err == nil || !strings.Contains(err.Error(), "Class_Terminate panicked") {
			t.Fatalf("terminate error = %v, want contained nil panic", err)
		}
		var panicErr *classLifecyclePanicError
		if !errors.As(err, &panicErr) || panicErr.lifecycle != "Class_Terminate" {
			t.Fatalf("terminate error type = %T, want Class_Terminate panic", err)
		}
	})
}

func TestClassLifecycleBoundariesDoNotReportPanicOnNormalReturn(t *testing.T) {
	if err := invokeClassInitialize(func() error { return nil }); err != nil {
		t.Fatalf("normal initialize returned error: %v", err)
	}
	if err := invokeClassTerminate(nil, func() error { return nil }); err != nil {
		t.Fatalf("normal terminate returned error: %v", err)
	}
}
