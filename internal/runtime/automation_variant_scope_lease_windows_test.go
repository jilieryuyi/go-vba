//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// A native VARIANT may be borrowed from a call scope rather than decoded by
// Invoke itself. The scope lease must cover BSTR length/payload reads so a
// concurrent Close cannot VariantClear the source while it is being copied.
func TestNativeVariantDecodeHoldsScopeLeaseAcrossBorrowedPayloadRead(t *testing.T) {
	originalLength := nativeBSTRLenCall
	originalClear := variantClearCall
	defer func() {
		nativeBSTRLenCall = originalLength
		variantClearCall = originalClear
	}()

	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("borrowed-payload"))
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

	entered := make(chan struct{})
	continueRead := make(chan struct{})
	var clearCalls atomic.Int32
	nativeBSTRLenCall = func(value uintptr) uintptr {
		close(entered)
		<-continueRead
		return originalLength(value)
	}
	variantClearCall = func(address uintptr) uintptr {
		clearCalls.Add(1)
		return originalClear(address)
	}

	var scope AutomationResourceScope
	if _, err := scope.Own(result.Clear); err != nil {
		t.Fatal(err)
	}
	decodeDone := make(chan struct {
		value AutomationValue
		err   error
	}, 1)
	go func() {
		value, decodeErr := automationValueFromNativeVariantWithScope(&result.layout, &scope)
		decodeDone <- struct {
			value AutomationValue
			err   error
		}{value: value, err: decodeErr}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("decoder did not enter the borrowed BSTR read")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	select {
	case err := <-closeDone:
		t.Fatalf("scope.Close completed during active decode: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	if got := clearCalls.Load(); got != 0 {
		t.Fatalf("VariantClear calls during active decode = %d, want 0", got)
	}

	close(continueRead)
	select {
	case decoded := <-decodeDone:
		if decoded.err != nil {
			t.Fatalf("decode borrowed VARIANT: %v", decoded.err)
		}
		if decoded.value.Value != "borrowed-payload" {
			t.Fatalf("decoded BSTR = %#v", decoded.value.Value)
		}
	case <-time.After(time.Second):
		t.Fatal("decoder did not finish after releasing read barrier")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("scope.Close after decode: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scope.Close did not finish after decode released its lease")
	}
	if got := clearCalls.Load(); got != 1 {
		t.Fatalf("VariantClear calls = %d, want exactly 1", got)
	}
	if result.initialized {
		t.Fatal("source VARIANT remains initialized after scope close")
	}
	runtime.KeepAlive(result)
	runtime.KeepAlive(unsafe.Pointer(pointer))
}
