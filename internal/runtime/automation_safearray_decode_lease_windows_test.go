//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func TestNativeAutomationSafeArrayDecodeHoldsScopeLeaseAcrossAllElements(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
		*(*int32)(unsafe.Pointer(output)) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
		*(*int32)(unsafe.Pointer(output)) = 1
		return 0
	}
	secondElementEntered := make(chan struct{})
	continueSecondElement := make(chan struct{})
	var getCalls atomic.Int32
	safeArrayGetElementCall = func(_ uintptr, indices, output uintptr) uintptr {
		index := *(*int32)(unsafe.Pointer(indices))
		if index == 1 {
			close(secondElementEntered)
			<-continueSecondElement
		}
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(output))
		layout.vt = uint16(AutomationVTI4)
		binary.LittleEndian.PutUint32(layout.unionBytes()[:4], uint32(10+index))
		getCalls.Add(1)
		return 0
	}
	var temporaryClears atomic.Int32
	variantClearCall = func(pointer uintptr) uintptr {
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
		if layout.vt != uint16(AutomationVTI4) {
			t.Errorf("temporary VARTYPE=%#x, want VT_I4", layout.vt)
		}
		temporaryClears.Add(1)
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	var scope AutomationResourceScope
	var sourceClears atomic.Int32
	if _, err := scope.Own(func() error {
		sourceClears.Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	decodeDone := make(chan error, 1)
	go func() {
		value, err := automationValueFromNativeSafeArray(0xCAFE, &scope)
		if err == nil {
			items := value.Value.([]AutomationValue)
			if len(items) != 2 || items[0].Value != int32(10) || items[1].Value != int32(11) {
				err = fmt.Errorf("decoded elements = %#v, want [10 11]", items)
			}
		}
		decodeDone <- err
	}()
	select {
	case <-secondElementEntered:
	case <-time.After(time.Second):
		t.Fatal("decoder did not reach second SAFEARRAY element")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)
	if got := sourceClears.Load(); got != 0 {
		t.Fatalf("source VARIANT cleanup ran during element decode: %d", got)
	}
	if got := temporaryClears.Load(); got != 0 {
		t.Fatalf("temporary element cleanup ran during active decode: %d", got)
	}

	close(continueSecondElement)
	select {
	case err := <-decodeDone:
		if err != nil {
			t.Fatalf("decode SAFEARRAY: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("SAFEARRAY decode did not finish after releasing second element")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("scope Close after decode lease release: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scope Close did not resume after SAFEARRAY decode finished")
	}
	if got := getCalls.Load(); got != 2 {
		t.Fatalf("SafeArrayGetElement calls=%d, want 2", got)
	}
	if got := temporaryClears.Load(); got != 2 {
		t.Fatalf("temporary VariantClear calls=%d, want 2", got)
	}
	if got := sourceClears.Load(); got != 1 {
		t.Fatalf("source VARIANT cleanup calls=%d, want 1", got)
	}
}
