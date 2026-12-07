//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"testing"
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
	if _, err := scope.Own(result.Clear); err != nil {
		t.Fatal(err)
	}
	releaseOuter, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}

	closeResult := make(chan error, 1)
	go func() { closeResult <- scope.Close() }()
	if err := <-closeResult; err == nil {
		t.Fatal("Close completed while an outer scope lease was active")
	}

	// A new top-level lease is no longer admitted after Close starts.
	if releaseUnexpected, err := scope.BeginUse(); err == nil {
		releaseUnexpected()
		t.Fatal("BeginUse unexpectedly admitted a new user after Close started")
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
	if !result.initialized {
		t.Fatal("source VARIANT was cleared while outer lease remained active")
	}

	releaseOuter()
	if err := scope.Close(); err != nil {
		t.Fatalf("Close after outer lease release: %v", err)
	}
	if result.initialized {
		t.Fatal("source VARIANT remains initialized after final Close")
	}
}
