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
