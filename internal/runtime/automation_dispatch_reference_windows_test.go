//go:build windows && amd64

package runtime

import "testing"

func TestNativeAutomationDispatchReferenceRejectsNullPointers(t *testing.T) {
	if _, err := NewNativeAutomationDispatchReference(0); err == nil {
		t.Fatal("constructor accepted NULL borrowed pointer")
	}
	if _, err := AdoptNativeAutomationDispatchReference(0); err == nil {
		t.Fatal("adopt accepted NULL owned pointer")
	}
	var reference *NativeAutomationDispatchReference
	if got := reference.Pointer(); got != 0 {
		t.Fatalf("nil reference pointer = %#x, want zero", got)
	}
	if err := reference.Close(); err != nil {
		t.Fatalf("closing nil reference: %v", err)
	}
	if _, err := reference.Invoke(AutomationInvokeCall{}, nil); err == nil {
		t.Fatal("nil reference Invoke unexpectedly succeeded")
	}
}

func TestNativeAutomationDispatchReferenceRequiresScopeForRegistration(t *testing.T) {
	reference := &NativeAutomationDispatchReference{}
	if err := reference.Register(nil); err == nil {
		t.Fatal("Register accepted nil scope")
	}
	if err := reference.Register(&AutomationResourceScope{}); err == nil {
		t.Fatal("Register accepted an uninitialized zero-value reference")
	}
}
