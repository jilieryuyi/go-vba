//go:build windows && amd64

package runtime

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// Native COM interface references share the first three IUnknown vtable slots.
// Keep this primitive interface-neutral; higher-level wrappers decide which
// additional capabilities (such as IDispatch::Invoke) are available.
var nativeCOMReleaseCall = func(function, pointer uintptr) {
	syscall.SyscallN(function, pointer)
}

func addRefNativeAutomationInterface(pointer uintptr) error {
	if pointer == 0 {
		return fmt.Errorf("COM interface pointer is NULL")
	}
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return fmt.Errorf("COM interface vtable pointer is NULL")
	}
	addRef := *(*uintptr)(unsafe.Pointer(vtable + unsafe.Sizeof(uintptr(0))))
	if addRef == 0 {
		return fmt.Errorf("IUnknown::AddRef vtable entry is NULL")
	}
	count := nativeCOMAddRefCall(addRef, pointer)
	runtime.KeepAlive(pointer)
	if count == 0 {
		return fmt.Errorf("IUnknown::AddRef returned zero")
	}
	return nil
}

// releaseNativeAutomationInterface checks that Release is callable before
// invoking it. A lookup failure leaves ownership with the caller for retry.
func releaseNativeAutomationInterface(pointer uintptr) error {
	if pointer == 0 {
		return nil
	}
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return fmt.Errorf("COM interface vtable pointer is NULL during Release")
	}
	release := *(*uintptr)(unsafe.Pointer(vtable + 2*unsafe.Sizeof(uintptr(0))))
	if release == 0 {
		return fmt.Errorf("IUnknown::Release vtable entry is NULL")
	}
	nativeCOMReleaseCall(release, pointer)
	runtime.KeepAlive(pointer)
	return nil
}


type nativeCOMGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var nativeCOMIIDUnknown = nativeCOMGUID{Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
var nativeCOMIIDDispatch = nativeCOMGUID{Data1: 0x00020400, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}

var nativeCOMQueryInterfaceCall = func(function, pointer, iid, result uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(function, pointer, iid, result)
	return hr
}

func queryNativeAutomationInterface(pointer uintptr, iid nativeCOMGUID) (uintptr, error) {
	if pointer == 0 {
		return 0, fmt.Errorf("COM interface pointer is NULL")
	}
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return 0, fmt.Errorf("COM interface vtable pointer is NULL")
	}
	query := *(*uintptr)(unsafe.Pointer(vtable))
	if query == 0 {
		return 0, fmt.Errorf("IUnknown::QueryInterface vtable entry is NULL")
	}
	var result uintptr
	hr := nativeCOMQueryInterfaceCall(query, pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&result)))
	runtime.KeepAlive(iid)
	runtime.KeepAlive(pointer)
	if int32(uint32(hr)) < 0 {
		if result != 0 {
			_ = releaseNativeAutomationInterface(result)
		}
		return 0, fmt.Errorf("IUnknown::QueryInterface failed: HRESULT %#x", uint32(hr))
	}
	if result == 0 {
		return 0, fmt.Errorf("IUnknown::QueryInterface succeeded with NULL interface")
	}
	return result, nil
}
