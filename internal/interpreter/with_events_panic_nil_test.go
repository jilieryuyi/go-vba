package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestInvokeHostEventCallbackContainsPanicNil(t *testing.T) {
	err := invokeHostEventCallback(func() error {
		panic(nil)
	})
	if err == nil {
		t.Fatal("host event callback panic(nil) returned nil error")
	}
	if !strings.Contains(err.Error(), "host event callback panic") {
		t.Fatalf("host callback panic error = %v, want host event diagnostic", err)
	}
}

func TestInvokeEventHandlerContainsPanicNil(t *testing.T) {
	err := invokeEventHandler(func([]runtime.Variant) error {
		panic(nil)
	}, nil)
	if err == nil {
		t.Fatal("event handler panic(nil) returned nil error")
	}
	if !strings.Contains(err.Error(), "event handler panic") {
		t.Fatalf("event handler panic error = %v, want handler diagnostic", err)
	}
}

func TestEventCallbackHelpersPreserveReturnedErrors(t *testing.T) {
	want := errors.New("handler returned error")
	if err := invokeHostEventCallback(func() error { return want }); !errors.Is(err, want) {
		t.Fatalf("host callback returned error = %v, want original error", err)
	}
	if err := invokeEventHandler(func([]runtime.Variant) error { return want }, nil); !errors.Is(err, want) {
		t.Fatalf("event handler returned error = %v, want original error", err)
	}
}
