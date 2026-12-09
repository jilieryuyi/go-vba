package govba

import (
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
