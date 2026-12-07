package interpreter

import (
	"errors"
	"strings"
	"testing"
)

type panickingInterpreterStringer struct{}

func (panickingInterpreterStringer) String() string {
	panic("String method panicked")
}

func TestInterpreterCallbackPanicFormattingCannotRepanic(t *testing.T) {
	err := interpreterCallbackPanic("host callback panicked", panickingInterpreterStringer{})
	message := err.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("panic diagnostic = %q, want safe formatting fallback", message)
	}
}

func TestRetryContextCleanupContainsPanicNil(t *testing.T) {
	err := retryContextCleanup(func() error {
		panic(nil)
	})
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("cleanup error = %T (%v), want InterpreterCallbackPanicError", err, err)
	}
	if panicErr.Operation != "context cleanup callback panicked" {
		t.Fatalf("panic operation = %q", panicErr.Operation)
	}
}

func TestInvokeContextCleanupContainsPanicNil(t *testing.T) {
	err := invokeContextCleanup("resource", func(string) error {
		panic(nil)
	})
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("cleanup error = %T (%v), want InterpreterCallbackPanicError", err, err)
	}
}

func TestCallHostAdapterWriteContainsPanicNil(t *testing.T) {
	err := callHostAdapterWrite("write-back", func() error {
		panic(nil)
	})
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("adapter error = %T (%v), want HostArgumentAdapterPanicError", err, err)
	}
	if panicErr.Operation != "write-back" {
		t.Fatalf("adapter operation = %q, want write-back", panicErr.Operation)
	}
}

func TestHostPanicErrorsFormatHostilePayloadSafely(t *testing.T) {
	tests := []struct {
		name string
		err error
	}{
		{"capability", &HostArgumentCapabilityPanicError{Capability: "identity", Value: panickingInterpreterStringer{}}},
		{"adapter", &HostArgumentAdapterPanicError{Operation: "write", Value: panickingInterpreterStringer{}}},
		{"invocation", &HostArgumentInvocationPanicError{Value: panickingInterpreterStringer{}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if message := test.err.Error(); !strings.Contains(message, "formatting panicked") {
				t.Fatalf("panic diagnostic = %q, want safe formatting fallback", message)
			}
		})
	}
}
