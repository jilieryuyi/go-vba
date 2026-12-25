package interpreter

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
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

func TestRetryContextCleanupContainsPanicNilWithPanicNilCompatibility(t *testing.T) {
	const helperEnv = "GOVBA_INTERPRETER_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		err := retryContextCleanup(func() error { panic(nil) })
		var panicErr *InterpreterCallbackPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("cleanup error = %T (%v), want InterpreterCallbackPanicError", err, err)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRetryContextCleanupContainsPanicNilWithPanicNilCompatibility$")
	env := os.Environ()
	found := false
	for i, entry := range env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			env[i] = "GODEBUG=panicnil=1"
			found = true
			break
		}
	}
	if !found {
		env = append(env, "GODEBUG=panicnil=1")
	}
	cmd.Env = append(env, helperEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("panicnil compatibility subprocess failed: %v\\n%s", err, output)
	}
}

func TestInterpreterCallbackPanicErrorFormatsNilPayload(t *testing.T) {
	err := interpreterCallbackPanic("host callback panicked", nil)
	if message := err.Error(); !strings.Contains(message, "<nil>") {
		t.Fatalf("panic diagnostic = %q, want explicit nil payload", message)
	}
}

type panicNilCloneObject struct{}

func (panicNilCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	panic(nil)
}

type panicNilReleaseObject struct{}

type panicNilReleaseLease struct{}

func (panicNilReleaseObject) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return panicNilReleaseLease{}, nil
}

func (panicNilReleaseLease) Close() error {
	panic(nil)
}

func TestObjectReferenceCallbacksContainPanicNil(t *testing.T) {
	_, cloneErr := cloneOwnedObjectReferencesSafely(runtime.ObjectValue(panicNilCloneObject{}))
	var clonePanic *InterpreterCallbackPanicError
	if !errors.As(cloneErr, &clonePanic) {
		t.Fatalf("clone error = %T (%v), want InterpreterCallbackPanicError", cloneErr, cloneErr)
	}
	if clonePanic.Operation != "COM object AddRef callback panicked" {
		t.Fatalf("clone panic operation = %q", clonePanic.Operation)
	}

	ownedRelease, ownedReleaseErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(panicNilReleaseObject{}))
	if ownedReleaseErr != nil {
		t.Fatalf("clone release callback fixture: %v", ownedReleaseErr)
	}
	releaseErr := closeOwnedObjectReferencesSafely(ownedRelease)
	var releasePanic *InterpreterCallbackPanicError
	if !errors.As(releaseErr, &releasePanic) {
		t.Fatalf("release error = %T (%v), want InterpreterCallbackPanicError", releaseErr, releaseErr)
	}
	if releasePanic.Operation != "COM object Release callback panicked" {
		t.Fatalf("release panic operation = %q", releasePanic.Operation)
	}
}

func TestObjectReferenceCallbacksContainPanicNilWithPanicNilCompatibility(t *testing.T) {
	const helperEnv = "GOVBA_OBJECT_REFERENCE_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		_, cloneErr := cloneOwnedObjectReferencesSafely(runtime.ObjectValue(panicNilCloneObject{}))
		var clonePanic *InterpreterCallbackPanicError
		if !errors.As(cloneErr, &clonePanic) {
			t.Fatalf("clone error = %T (%v), want InterpreterCallbackPanicError", cloneErr, cloneErr)
		}
		ownedRelease, ownedReleaseErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(panicNilReleaseObject{}))
		if ownedReleaseErr != nil {
			t.Fatalf("clone release callback fixture: %v", ownedReleaseErr)
		}
		releaseErr := closeOwnedObjectReferencesSafely(ownedRelease)
		var releasePanic *InterpreterCallbackPanicError
		if !errors.As(releaseErr, &releasePanic) {
			t.Fatalf("release error = %T (%v), want InterpreterCallbackPanicError", releaseErr, releaseErr)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestObjectReferenceCallbacksContainPanicNilWithPanicNilCompatibility$")
	env := os.Environ()
	found := false
	for i, entry := range env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			env[i] = "GODEBUG=panicnil=1"
			found = true
			break
		}
	}
	if !found {
		env = append(env, "GODEBUG=panicnil=1")
	}
	cmd.Env = append(env, helperEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("panicnil compatibility subprocess failed: %v\\n%s", err, output)
	}
}
