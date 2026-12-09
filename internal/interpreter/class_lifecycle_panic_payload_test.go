package interpreter

import (
	"strings"
	"testing"
)

type panickingLifecyclePanicStringer struct{}

func (panickingLifecyclePanicStringer) String() string {
	panic("panic payload String method panicked")
}

func TestClassLifecycleBoundariesContainPanickingPanicPayloadFormatter(t *testing.T) {
	initializeErr := invokeClassInitialize(func() error {
		panic(panickingLifecyclePanicStringer{})
	})
	if initializeErr == nil {
		t.Fatal("Class_Initialize panic was not converted to an error")
	}
	if message := initializeErr.Error(); !strings.Contains(message, "Class_Initialize panicked") ||
		!strings.Contains(message, "panic value formatting panicked") {
		t.Fatalf("Class_Initialize error = %q, want safe panic-formatting diagnostic", message)
	}

	terminateErr := invokeClassTerminate(nil, func() error {
		panic(panickingLifecyclePanicStringer{})
	})
	if terminateErr == nil {
		t.Fatal("Class_Terminate panic was not converted to an error")
	}
	if message := terminateErr.Error(); !strings.Contains(message, "Class_Terminate panicked") ||
		!strings.Contains(message, "panic value formatting panicked") {
		t.Fatalf("Class_Terminate error = %q, want safe panic-formatting diagnostic", message)
	}
}
