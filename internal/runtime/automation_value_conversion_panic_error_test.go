package runtime

import (
	"strings"
	"testing"
)

type automationConversionPanicStringer struct{}

func (automationConversionPanicStringer) String() string {
	panic("secondary formatting panic")
}

func TestAutomationValueConversionPanicErrorSafelyFormatsPanicPayload(t *testing.T) {
	err := (&AutomationValueConversionPanicError{
		Value: automationConversionPanicStringer{},
	}).Error()
	if !strings.Contains(err, "formatting panicked") {
		t.Fatalf("Error() = %q, want safe formatting-panic description", err)
	}
	if !strings.Contains(err, "automationConversionPanicStringer") {
		t.Fatalf("Error() = %q, want original panic payload type", err)
	}
}
