package runtime

import (
	"strings"
	"testing"
)

func TestCloneOwnedAutomationValueRejectsTypedNilOwnedReference(t *testing.T) {
	var reference *partialAutomationCloneRetryObject

	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: reference,
	})
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue accepted a typed nil owned reference")
	}
	if !strings.Contains(err.Error(), "nil owned reference") {
		t.Fatalf("error = %v, want explicit typed-nil diagnostic", err)
	}
}

func TestCloneOwnedAutomationValueRejectsNestedTypedNilOwnedReference(t *testing.T) {
	var reference *partialAutomationCloneRetryObject
	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTDispatch,
			Value: reference,
		}},
	})
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue accepted a nested typed nil owned reference")
	}
	if !strings.Contains(err.Error(), "nil owned reference") {
		t.Fatalf("error = %v, want explicit typed-nil diagnostic", err)
	}
}
