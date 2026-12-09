package runtime

import (
	"strings"
	"testing"
)

type nilCloneAutomationReference struct{}

func (*nilCloneAutomationReference) CloneAutomationObjectReference() (Object, error) {
	var clone *nilCloneAutomationReference
	return clone, nil
}

func (*nilCloneAutomationReference) Close() error { return nil }

func TestCloneOwnedAutomationValueRejectsTypedNilCloneResult(t *testing.T) {
	source := &nilCloneAutomationReference{}
	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: source,
	})
	if err == nil || !strings.Contains(err.Error(), "nil clone") {
		t.Fatalf("clone error = %v, want explicit nil-clone contract error", err)
	}
}

func TestCloneOwnedAutomationValueRejectsSourceWrapperAsClone(t *testing.T) {
	source := &partialAutomationCloneRetryObject{name: "source"}
	source.returnClone = source

	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTDispatch,
		Value: source,
	})
	if err == nil || !strings.Contains(err.Error(), "source wrapper") {
		t.Fatalf("clone error = %v, want independent-wrapper contract error", err)
	}
	if source.state != nil {
		t.Fatalf("unexpected test state: %#v", source.state)
	}
}
