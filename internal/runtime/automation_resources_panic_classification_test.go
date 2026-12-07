package runtime

import (
	"errors"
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
	err := runAutomationResourceCleanup(func() error {
		panic("unexpected native cleanup state")
	})
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("cleanup error = %v, want cleanup-panic classification", err)
	}
	if err == nil || err.Error() == "" {
		t.Fatal("cleanup panic should produce a descriptive error")
	}
}
