//go:build windows && amd64

package runtime

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"
)

// NativeAutomationUnknownReference owns one IUnknown interface reference.
// Wrapper pins prevent Release from racing active calls, but do not provide COM
// apartment marshaling or make the underlying object agile. Callers must use
// and close the reference in a COM-permitted apartment context.
// It intentionally exposes no Invoke method: IUnknown and IDispatch have
// different vtable contracts even though they share QueryInterface/AddRef/Release.
type NativeAutomationUnknownReference struct {
	mu sync.Mutex
	pointer uintptr
	closed bool
	closing bool
	activeCalls int
	registered bool
	registering bool
}

// NewNativeAutomationUnknownReference acquires an owned IUnknown reference
// from a borrowed interface pointer.
func NewNativeAutomationUnknownReference(borrowed uintptr) (*NativeAutomationUnknownReference, error) {
	if err := addRefNativeAutomationInterface(borrowed); err != nil {
		return nil, fmt.Errorf("IUnknown::AddRef: %w", err)
	}
	return &NativeAutomationUnknownReference{pointer: borrowed}, nil
}

// AdoptNativeAutomationUnknownReference takes ownership of an existing
// IUnknown reference without calling AddRef.
func AdoptNativeAutomationUnknownReference(owned uintptr) (*NativeAutomationUnknownReference, error) {
	if owned == 0 { return nil, fmt.Errorf("IUnknown pointer is NULL") }
	vtable := *(*uintptr)(unsafe.Pointer(owned))
	if vtable == 0 { return nil, fmt.Errorf("IUnknown vtable pointer is NULL") }
	return &NativeAutomationUnknownReference{pointer: owned}, nil
}

// Pointer returns the current pointer for diagnostics. Do not retain it across Close.
func (reference *NativeAutomationUnknownReference) Pointer() uintptr {
	if reference == nil { return 0 }
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed || reference.closing { return 0 }
	return reference.pointer
}

// AddRefPointer returns a separately owned IUnknown reference.
func (reference *NativeAutomationUnknownReference) AddRefPointer() (uintptr, error) {
	if reference == nil { return 0, fmt.Errorf("nil IUnknown reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return 0, fmt.Errorf("IUnknown reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	if err := addRefNativeAutomationInterface(pointer); err != nil { return 0, err }
	return pointer, nil
}

// Register transfers cleanup responsibility to an Automation call scope.
func (reference *NativeAutomationUnknownReference) Register(scope *AutomationResourceScope) error {
	if reference == nil {
		return fmt.Errorf("nil IUnknown reference")
	}
	if scope == nil {
		return fmt.Errorf("nil Automation resource scope")
	}
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return fmt.Errorf("IUnknown reference is closed")
	}
	if reference.registering || reference.registered {
		reference.mu.Unlock()
		return fmt.Errorf("COM reference is already registered with an Automation resource scope")
	}
	// Reserve the single ownership transfer before calling Own. Own may run
	// the callback synchronously when scope is already closed, so do not hold
	// the wrapper mutex across it.
	reference.registering = true
	reference.mu.Unlock()

	_, err := scope.Own(reference.closeFromScope)

	reference.mu.Lock()
	reference.registering = false
	// A failed late registration can still leave a retryable cleanup callback
	// inside the closed scope. Retain the scope association while the wrapper
	// remains live; a successful immediate cleanup has already closed it.
	if !reference.closed && reference.pointer != 0 {
		reference.registered = true
	}
	reference.mu.Unlock()
	return err
}

// Close releases exactly the reference owned by this wrapper. Registration
// in progress returns ErrNativeAutomationReferenceRegistrationInProgress;
// concurrent or re-entrant calls return ErrNativeAutomationReferenceCloseInProgress.
func (reference *NativeAutomationUnknownReference) Close() error {
	return reference.close(false)
}

// closeFromScope is used only after the resource scope has accepted the
// cleanup callback. Unlike a direct Close call, it may run while Register is
// still returning from Own: the cleanup obligation is already attached.
func (reference *NativeAutomationUnknownReference) closeFromScope() error {
	return reference.close(true)
}

func (reference *NativeAutomationUnknownReference) close(registeredCleanup bool) error {
	if reference == nil {
		return nil
	}
	reference.mu.Lock()
	if reference.closed {
		reference.mu.Unlock()
		return nil
	}
	if reference.registering && !registeredCleanup {
		reference.mu.Unlock()
		return ErrNativeAutomationReferenceRegistrationInProgress
	}
	if reference.closing || reference.activeCalls > 0 {
		reference.mu.Unlock()
		return ErrNativeAutomationReferenceCloseInProgress
	}
	pointer := reference.pointer
	if pointer == 0 {
		reference.closed = true
		reference.mu.Unlock()
		return nil
	}
	// Never hold the wrapper mutex while invoking native Release. COM object
	// destruction can call back into Go and re-enter this wrapper.
	reference.closing = true
	reference.mu.Unlock()

	err := runNativeAutomationCallback("IUnknown::Release", func() error {
		return releaseNativeAutomationInterface(pointer)
	})

	// Always reopen the wrapper after a failed or panicking Release. The
	// pointer remains owned and Close must be able to retry the exact lease.
	reference.mu.Lock()
	if err == nil {
		reference.pointer = 0
		reference.closed = true
	}
	reference.closing = false
	reference.mu.Unlock()
	runtime.KeepAlive(reference)
	return err
}

// CloneAutomationObjectReference returns a separately owned IUnknown wrapper.
func (reference *NativeAutomationUnknownReference) CloneAutomationObjectReference() (Object, error) {
	if reference == nil {
		return nil, fmt.Errorf("nil IUnknown reference")
	}
	pointer, err := reference.AddRefPointer()
	if err != nil {
		return nil, err
	}
	clone, err := AdoptNativeAutomationUnknownReference(pointer)
	if err != nil {
		return nil, cleanupNativeAutomationReferenceAfterFailure(pointer, fmt.Errorf("adopt cloned IUnknown reference: %w", err))
	}
	return clone, nil
}

// isNativeAutomationUnknownReference marks this wrapper for Automation round-tripping.
func (*NativeAutomationUnknownReference) isNativeAutomationUnknownReference() {}


// QueryInterfaceUnknown requests IID_IUnknown and returns a separately owned
// IUnknown wrapper. The caller must Close the returned wrapper.
func (reference *NativeAutomationUnknownReference) QueryInterfaceUnknown() (*NativeAutomationUnknownReference, error) {
	if reference == nil { return nil, fmt.Errorf("nil IUnknown reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return nil, fmt.Errorf("IUnknown reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDUnknown)
	if err != nil { return nil, err }
	return &NativeAutomationUnknownReference{pointer: result}, nil
}

// QueryInterfaceDispatch explicitly requests IID_IDispatch. It does not assume
// that every IUnknown supports dispatch; unsupported interfaces return HRESULT.
func (reference *NativeAutomationUnknownReference) QueryInterfaceDispatch() (*NativeAutomationDispatchReference, error) {
	if reference == nil { return nil, fmt.Errorf("nil IUnknown reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return nil, fmt.Errorf("IUnknown reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDDispatch)
	if err != nil { return nil, err }
	return &NativeAutomationDispatchReference{pointer: result}, nil
}
