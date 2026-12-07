package runtime

import (
	"errors"
	"testing"
)

type partialAutomationCloseOnlyObject struct {
	calls int
	fail bool
}

func (object *partialAutomationCloseOnlyObject) Close() error {
	object.calls++
	if object.fail {
		return errors.New("close-only partial clone release failed")
	}
	return nil
}

type partialAutomationCloneProvider struct {
	partial Object
	cause error
}

func (provider *partialAutomationCloneProvider) CloneAutomationObjectReference() (Object, error) {
	return provider.partial, provider.cause
}

func (provider *partialAutomationCloneProvider) Close() error { return nil }

func TestCloneOwnedAutomationValueRetainsMalformedPartialCloneCleanup(t *testing.T) {
	cause := errors.New("provider failed after creating malformed wrapper")
	partial := &partialAutomationCloseOnlyObject{fail: true}
	provider := &partialAutomationCloneProvider{partial: partial, cause: cause}
	value := AutomationValue{VARTYPE: AutomationVTUnknown, Value: provider}

	_, err := CloneOwnedAutomationValue(value)
	if !errors.Is(err, cause) {
		t.Fatalf("clone error = %v, want provider cause", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("clone error type = %T, want *AutomationCloneError", err)
	}
	if cloneErr.Cleanup == nil {
		t.Fatal("failed cleanup for malformed partial clone was not retained")
	}
	if partial.calls != 1 {
		t.Fatalf("immediate Close attempts = %d, want 1", partial.calls)
	}

	partial.fail = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("Close attempts after retry = %d, want 2", partial.calls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("Close attempts after idempotent retry = %d, want 2", partial.calls)
	}
}
