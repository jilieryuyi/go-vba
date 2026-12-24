//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"testing"
	"time"
)

// Nested decode work must reuse an already-held scope lease. Once Close has
// started, BeginUse correctly rejects new top-level users, but it must not
// invalidate work that is still protected by an outer lease.
func TestNativeVariantNestedDecodeReusesOuterScopeLeaseDuringClose(t *testing.T) {
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("nested-lease"))
	if err != nil {
		t.Fatal(err)
	}
	pointer, err := native.TransferToVariant()
	if err != nil {
		t.Fatal(err)
	}
	result := &NativeAutomationVariantArg{initialized: true}
	result.layout.vt = uint16(AutomationVTBSTR)
	binary.LittleEndian.PutUint64(result.layout.unionBytes(), uint64(pointer))

	var scope AutomationResourceScope
	resource, err := scope.Own(result.Clear)
	if err != nil {
		t.Fatal(err)
	}
	releaseOuter, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}

	closeResult := make(chan error, 1)
	go func() { closeResult <- scope.Close() }()

	// Close waits for active users. Wait until it has entered the closing
	// state by probing BeginUse; release any probe lease acquired before the
	// transition so the test itself cannot delay Close.
	deadline := time.After(time.Second)
	closing := false
	for !closing {
		select {
		case err := <-closeResult:
			t.Fatalf("Close completed while an outer scope lease was active: %v", err)
		case <-deadline:
			t.Fatal("Close did not enter its closing state")
		default:
		}
		releaseProbe, probeErr := scope.BeginUse()
		if probeErr != nil {
			closing = true
			break
		}
		releaseProbe()
		time.Sleep(time.Millisecond)
	}

	// The internal nested path is safe because the caller's outer lease still
	// prevents VariantClear from invalidating the borrowed source.
	value, err := automationValueFromNativeVariantWithScopeLease(&result.layout, &scope, false)
	if err != nil {
		t.Fatalf("decode under existing outer lease: %v", err)
	}
	if value.Value != "nested-lease" {
		t.Fatalf("decoded value = %#v", value.Value)
	}
	result.mu.Lock()
	initializedDuringLease := result.initialized
	result.mu.Unlock()
	if !initializedDuringLease {
		t.Fatal("source VARIANT was cleared while outer lease remained active")
	}

	releaseOuter()
	// Observe the original Close attempt that was waiting for the outer lease.
	// A concurrent Close call is deliberately non-blocking while that pass is
	// active, so it is not a completion barrier for the pending VariantClear.
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("Close after outer lease release: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after outer lease release")
	}
	if err := resource.WaitForClose(); err != nil {
		t.Fatalf("VARIANT resource close attempt: %v", err)
	}
	result.mu.Lock()
	initialized := result.initialized
	result.mu.Unlock()
	status := scope.Status()
	if initialized || !resource.isDone() || !status.CleanupComplete {
		t.Fatalf("source VARIANT cleanup incomplete after final Close (initialized=%v resourceDone=%v scopeStatus=%+v)", initialized, resource.isDone(), status)
	}
	if got := result.layout.vt; got != uint16(AutomationVTEmpty) {
		t.Fatalf("VariantClear left source VARTYPE %#x, want VT_EMPTY", got)
	}
}
