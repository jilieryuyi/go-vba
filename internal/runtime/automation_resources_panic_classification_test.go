package runtime

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAutomationResourceCleanupPanicHasStableClassificationAndRetry(t *testing.T) {
	panicCause := errors.New("native Release panic")
	attempts := 0
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = scope.Close()
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want cleanup-panic classification", err)
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after panicking cleanup")
	}
	if got := len(scope.resources); got != 1 {
		t.Fatalf("pending resources = %d, want 1", got)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !resource.isDone() {
		t.Fatal("resource not marked done after successful retry")
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceCleanupNonErrorPanicHasStableClassification(t *testing.T) {
	const payload = "unexpected native cleanup state"
	err := runAutomationResourceCleanup(func() error {
		panic(payload)
	})
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("cleanup error = %v, want cleanup-panic classification", err)
	}
	var panicErr *AutomationResourceCleanupPanicError
	if !errors.As(err, &panicErr) || panicErr.Value != payload {
		t.Fatalf("cleanup panic payload was not preserved: %#v", panicErr)
	}
	if err == nil || err.Error() == "" {
		t.Fatal("cleanup panic should produce a descriptive error")
	}
}

func TestAutomationResourceCleanupPanicNilIsClassified(t *testing.T) {
	const helperEnv = "GOVBA_RESOURCE_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		err := runAutomationResourceCleanup(func() error {
			panic(nil)
		})
		if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
			t.Fatalf("panic(nil) error = %v, want cleanup-panic classification", err)
		}
		var panicErr *AutomationResourceCleanupPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("panic(nil) error %T does not expose AutomationResourceCleanupPanicError", err)
		}
		if panicErr.Value != nil {
			t.Fatalf("GODEBUG=panicnil=1 should preserve nil payload, got %#v", panicErr.Value)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestAutomationResourceCleanupPanicNilIsClassified$")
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
		t.Fatalf("panicnil compatibility subprocess failed: %v\n%s", err, output)
	}
}


type panickingAutomationCleanupStringer struct{}

func (panickingAutomationCleanupStringer) String() string { panic("cleanup String panic") }

func TestAutomationResourceCleanupPanicErrorFormattingCannotRepanic(t *testing.T) {
	err := &AutomationResourceCleanupPanicError{Value: panickingAutomationCleanupStringer{}}
	message := err.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("cleanup panic diagnostic = %q, want safe formatting fallback", message)
	}
}
