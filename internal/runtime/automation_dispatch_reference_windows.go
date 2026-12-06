//go:build windows && amd64

package runtime

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// NativeAutomationDispatchReference owns one IDispatch interface reference.
// Calls are serialized against Close so the pointer cannot be released while
// Invoke is using it. COM apartment initialization and thread affinity remain
// the caller's responsibility.
var nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
	count, _, _ := syscall.SyscallN(function, pointer)
	return count
}

type NativeAutomationDispatchReference struct {
	mu      sync.Mutex
	pointer uintptr
	closed  bool
}


// addRefNativeAutomationDispatch duplicates one borrowed IDispatch reference.
func addRefNativeAutomationDispatch(pointer uintptr) error {
	if pointer == 0 { return fmt.Errorf("IDispatch pointer is NULL") }
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 { return fmt.Errorf("IDispatch vtable pointer is NULL") }
	addRef := *(*uintptr)(unsafe.Pointer(vtable + unsafe.Sizeof(uintptr(0))))
	if addRef == 0 { return fmt.Errorf("IUnknown::AddRef vtable entry is NULL") }
	count := nativeCOMAddRefCall(addRef, pointer)
	runtime.KeepAlive(pointer)
	if count == 0 { return fmt.Errorf("IUnknown::AddRef returned zero") }
	return nil
}

// releaseNativeAutomationDispatch releases one owned IDispatch reference.
func releaseNativeAutomationDispatch(pointer uintptr) error {
	if pointer == 0 { return nil }
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 { return fmt.Errorf("IDispatch vtable pointer is NULL during Release") }
	release := *(*uintptr)(unsafe.Pointer(vtable + 2*unsafe.Sizeof(uintptr(0))))
	if release == 0 { return fmt.Errorf("IUnknown::Release vtable entry is NULL") }
	syscall.SyscallN(release, pointer)
	runtime.KeepAlive(pointer)
	return nil
}

// NewNativeAutomationDispatchReference acquires an owned reference by calling
// IUnknown::AddRef on a borrowed IDispatch pointer.
func NewNativeAutomationDispatchReference(borrowed uintptr) (*NativeAutomationDispatchReference, error) {
	if borrowed == 0 {
		return nil, fmt.Errorf("IDispatch pointer is NULL")
	}
	vtable := *(*uintptr)(unsafe.Pointer(borrowed))
	if vtable == 0 {
		return nil, fmt.Errorf("IDispatch vtable pointer is NULL")
	}
	addRef := *(*uintptr)(unsafe.Pointer(vtable + unsafe.Sizeof(uintptr(0))))
	if addRef == 0 {
		return nil, fmt.Errorf("IUnknown::AddRef vtable entry is NULL")
	}
	count := nativeCOMAddRefCall(addRef, borrowed)
	runtime.KeepAlive(borrowed)
	if count == 0 {
		return nil, fmt.Errorf("IUnknown::AddRef returned zero")
	}
	return &NativeAutomationDispatchReference{pointer: borrowed}, nil
}

// AdoptNativeAutomationDispatchReference takes ownership of an existing
// reference without calling AddRef. The caller must not release it elsewhere.
func AdoptNativeAutomationDispatchReference(owned uintptr) (*NativeAutomationDispatchReference, error) {
	if owned == 0 {
		return nil, fmt.Errorf("IDispatch pointer is NULL")
	}
	vtable := *(*uintptr)(unsafe.Pointer(owned))
	if vtable == 0 {
		return nil, fmt.Errorf("IDispatch vtable pointer is NULL")
	}
	return &NativeAutomationDispatchReference{pointer: owned}, nil
}

// Invoke executes one synchronous IDispatch call while retaining the interface
// lock. The supplied resource scope remains owned by the caller.
func (reference *NativeAutomationDispatchReference) Invoke(call AutomationInvokeCall, scope *AutomationResourceScope) (Variant, error) {
	if reference == nil {
		return Variant{}, fmt.Errorf("nil IDispatch reference")
	}
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed || reference.pointer == 0 {
		return Variant{}, fmt.Errorf("IDispatch reference is closed")
	}
	result, err := InvokeNativeAutomationDispatch(reference.pointer, call, scope)
	runtime.KeepAlive(reference)
	return result, err
}

// Register ties this owned interface reference to an Automation call scope.
// Scope closure releases it in reverse resource-registration order.
func (reference *NativeAutomationDispatchReference) Register(scope *AutomationResourceScope) error {
	if reference == nil {
		return fmt.Errorf("nil IDispatch reference")
	}
	if scope == nil {
		return fmt.Errorf("nil Automation resource scope")
	}
	reference.mu.Lock()
	closed := reference.closed || reference.pointer == 0
	reference.mu.Unlock()
	if closed {
		return fmt.Errorf("IDispatch reference is closed")
	}
	_, err := scope.Own(reference.Close)
	return err
}


func (reference *NativeAutomationDispatchReference) AddRefPointer() (uintptr, error) {
	if reference == nil { return 0, fmt.Errorf("nil IDispatch reference") }
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed || reference.pointer == 0 { return 0, fmt.Errorf("IDispatch reference is closed") }
	if err := addRefNativeAutomationDispatch(reference.pointer); err != nil { return 0, err }
	runtime.KeepAlive(reference)
	return reference.pointer, nil
}

// Pointer returns the currently owned pointer for diagnostics only. The
// pointer must not be retained across Close or used for unsynchronized calls.
func (reference *NativeAutomationDispatchReference) Pointer() uintptr {
	if reference == nil {
		return 0
	}
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed {
		return 0
	}
	return reference.pointer
}

// Close releases the owned COM reference with IUnknown::Release. Repeated
// calls are harmless. A failed Release lookup leaves the reference retryable.
func (reference *NativeAutomationDispatchReference) Close() error {
	if reference == nil {
		return nil
	}
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed {
		return nil
	}
	vtable := *(*uintptr)(unsafe.Pointer(reference.pointer))
	if vtable == 0 {
		return fmt.Errorf("IDispatch vtable pointer is NULL during Release")
	}
	release := *(*uintptr)(unsafe.Pointer(vtable + 2*unsafe.Sizeof(uintptr(0))))
	if release == 0 {
		return fmt.Errorf("IUnknown::Release vtable entry is NULL")
	}
	pointer := reference.pointer
	reference.pointer = 0
	reference.closed = true
	syscall.SyscallN(release, pointer)
	runtime.KeepAlive(reference)
	return nil
}
