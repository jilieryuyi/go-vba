package govba

import (
	"errors"
	"strings"
	"testing"
)

type panickingHostArgumentPanicStringer struct{}

func (panickingHostArgumentPanicStringer) String() string {
	panic("injected panic while formatting Host panic value")
}

func TestSafePublicHostPanicMessageContainsStringerPanic(t *testing.T) {
	message := safePublicHostPanicMessage(panickingHostArgumentPanicStringer{})
	if !strings.Contains(message, "Host callback panic value formatter panicked") {
		t.Fatalf("message = %q, want stable formatter-panic fallback", message)
	}
}

func TestSafePublicHostPanicMessageFormatsOrdinaryValues(t *testing.T) {
	message := safePublicHostPanicMessage("descriptor callback failed")
	if message != "descriptor callback failed" {
		t.Fatalf("message = %q, want original panic text", message)
	}
}

type panickingHostArgumentError struct {
	cause error
}

func (e panickingHostArgumentError) Error() string {
	panic("injected panic while formatting Host error")
}

func TestSafePublicHostErrorMessageContainsFormatterPanic(t *testing.T) {
	message := safePublicHostErrorMessage(panickingHostArgumentError{})
	if message != "Host callback error formatter panicked" {
		t.Fatalf("message = %q, want stable formatter-panic fallback", message)
	}
}

func TestPublicHostCallbackErrorPreservesCause(t *testing.T) {
	sentinel := errors.New("descriptor sentinel")
	hostErr := panickingHostArgumentError{cause: sentinel}
	wrapped := &publicHostCallbackError{
		message: safePublicHostErrorMessage(hostErr),
		cause: hostErr,
	}
	if !errors.Is(wrapped, sentinel) {
		t.Fatal("wrapped descriptor error does not preserve errors.Is cause")
	}
	if got := wrapped.Error(); got != "Host callback error formatter panicked" {
		t.Fatalf("Error() = %q, want stable fallback", got)
	}
}
