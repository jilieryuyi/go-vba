//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

func TestNativeAutomationSafeArrayElementRetainsCopiedInterfaceAfterSourceDestroy(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldDestroy, oldClear := safeArrayGetElementCall, safeArrayDestroyCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, safeArrayDestroyCall, variantClearCall = oldGet, oldDestroy, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	for _, test := range []struct {
		name string
		vt AutomationVARTYPE
	}{
		{name: "dispatch", vt: AutomationVTDispatch},
		{name: "unknown", vt: AutomationVTUnknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			// A minimal fake COM object: only IUnknown's three vtable slots
			// are consumed by the reference wrappers.
			var vtable [3]uintptr
			var object [2]uintptr
			object[0] = uintptr(unsafe.Pointer(&vtable[0]))
			interfacePointer := uintptr(unsafe.Pointer(&object[0]))
			refCount := 1 // the source SAFEARRAY's original element reference
			vtable[1], vtable[2] = 1, 2
			nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
				if function != 1 || pointer != interfacePointer {
					t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer)
				}
				refCount++
				return uintptr(refCount)
			}
			nativeCOMReleaseCall = func(function, pointer uintptr) {
				if function != 2 || pointer != interfacePointer {
					t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer)
				}
				refCount--
				if refCount < 0 {
					t.Fatalf("COM reference count underflow: %d", refCount)
				}
			}

			array := &NativeAutomationSafeArray{pointer: 0x7788}
			safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
			safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
				*(*int32)(unsafe.Pointer(output)) = 0
				return 0
			}
			safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
				*(*int32)(unsafe.Pointer(output)) = 0
				return 0
			}
			safeArrayGetElementCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
				// SafeArrayGetElement returns an independently owned VARIANT copy.
				refCount++
				layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(output))
				layout.vt = uint16(test.vt)
				binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
				// Simulate COM AddRef re-entering Close during the native copy.
				if err := array.Close(); err != ErrAutomationResourceCleanupInProgress {
					t.Fatalf("reentrant Close error=%v, want cleanup-in-progress", err)
				}
				return 0
			}
			safeArrayDestroyCall = func(pointer uintptr) uintptr {
				if pointer != 0x7788 {
					t.Fatalf("destroy pointer=%#x, want %#x", pointer, uintptr(0x7788))
				}
				refCount-- // source SAFEARRAY releases its original interface ref
				return 0
			}
			variantClearCall = func(pointer uintptr) uintptr {
				layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
				if layout.vt == uint16(test.vt) {
					refCount-- // temporary VariantCopy reference
				}
				*layout = nativeVARIANTARGLayout{}
				return 0
			}

			value, err := array.ElementWithScope(0, nil)
			if err != nil {
				t.Fatalf("ElementWithScope: %v", err)
			}
			if value.VARTYPE != test.vt {
				t.Fatalf("decoded VARTYPE=%#x, want %#x", value.VARTYPE, test.vt)
			}
			reference, ok := value.Value.(interface {
				Pointer() uintptr
				Close() error
			})
			if !ok {
				t.Fatalf("decoded value type=%T, want owned COM interface wrapper", value.Value)
			}
			if !array.closed || array.pointer != 0 || array.closing || array.activeReads != 0 {
				t.Fatalf("source array not destroyed: pointer=%#x closed=%v closing=%v activeReads=%d", array.pointer, array.closed, array.closing, array.activeReads)
			}
			if got := reference.Pointer(); got != interfacePointer {
				t.Fatalf("copied interface pointer=%#x, want %#x", got, interfacePointer)
			}
			if refCount != 1 {
				t.Fatalf("reference count after source destroy and temporary clear=%d, want 1 owned by decoded value", refCount)
			}
			if err := reference.Close(); err != nil {
				t.Fatalf("close decoded interface: %v", err)
			}
			if refCount != 0 {
				t.Fatalf("reference count after decoded value close=%d, want 0", refCount)
			}
		})
	}
}
