package interpreter

import (
	"errors"
	"strings"
	"testing"
)

type panickingClassLifecycleError struct {
	cause error
}

func (e *panickingClassLifecycleError) Error() string {
	panic("injected Class lifecycle error formatter panic")
}

func (e *panickingClassLifecycleError) Unwrap() error {
	return e.cause
}

func TestPreserveClassLifecycleErrorCachesSafeMessageAndPreservesCause(t *testing.T) {
	cause := errors.New("underlying Host cleanup failure")
	hostErr := &panickingClassLifecycleError{cause: cause}
	aggregate := errors.Join(errors.New("first cleanup failure"), hostErr)

	wrapped := preserveClassLifecycleError(aggregate)
	if wrapped == nil {
		t.Fatal("preserveClassLifecycleError returned nil")
	}
	message := wrapped.Error()
	if !strings.Contains(message, "error formatter panicked") {
		t.Fatalf("safe lifecycle message = %q, want formatter-panic fallback", message)
	}
	// Repeated formatting must use the cached diagnostic and never call the
	// hostile Host formatter again.
	if got := wrapped.Error(); got != message {
		t.Fatalf("lifecycle error message changed: first %q, second %q", message, got)
	}
	if !errors.Is(wrapped, cause) {
		t.Fatal("safe lifecycle wrapper lost errors.Is access to the Host cause")
	}
	var recovered *panickingClassLifecycleError
	if !errors.As(wrapped, &recovered) || recovered != hostErr {
		t.Fatal("safe lifecycle wrapper lost errors.As access to the original Host error")
	}
}

func TestPreserveClassLifecycleErrorNil(t *testing.T) {
	if got := preserveClassLifecycleError(nil); got != nil {
		t.Fatalf("preserveClassLifecycleError(nil) = %v, want nil", got)
	}
}
