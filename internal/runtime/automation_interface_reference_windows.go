//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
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
	var count uintptr
	callErr := runNativeAutomationCallback("IUnknown::AddRef", func() error {
		count = nativeCOMAddRefCall(addRef, pointer)
		return nil
	})
	runtime.KeepAlive(pointer)
	if callErr != nil {
		return callErr
	}
	if count == 0 {
		return fmt.Errorf("IUnknown::AddRef returned zero")
	}
	return nil
}

// releaseNativeAutomationInterface checks that Release is callable before
// invoking it. A lookup failure or Go panic leaves the wrapper's ownership
// obligation retryable. The native Release call itself is never made under a
// wrapper mutex.
func releaseNativeAutomationInterface(pointer uintptr) error {
	if pointer == 0 {
		return nil
	}
	defer runtime.KeepAlive(pointer)
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return fmt.Errorf("COM interface vtable pointer is NULL during Release")
	}
	release := *(*uintptr)(unsafe.Pointer(vtable + 2*unsafe.Sizeof(uintptr(0))))
	if release == 0 {
		return fmt.Errorf("IUnknown::Release vtable entry is NULL")
	}
	return runNativeAutomationCallback("IUnknown::Release", func() error {
		nativeCOMReleaseCall(release, pointer)
		return nil
	})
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
	var hr uintptr
	// QueryInterface may synchronously re-enter Go through a COM callback.
	// Keep both Go-backed ABI buffers pinned until the native call returns.
	var pinner runtime.Pinner
	pinner.Pin(&iid)
	pinner.Pin(&result)
	defer pinner.Unpin()
	callErr := runNativeAutomationCallback("IUnknown::QueryInterface", func() error {
		hr = nativeCOMQueryInterfaceCall(query, pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&result)))
		return nil
	})
	runtime.KeepAlive(iid)
	runtime.KeepAlive(pointer)
	if callErr != nil {
		if result == 0 {
			return 0, callErr
		}
		return 0, cleanupNativeAutomationQueryInterfaceOutput(result, callErr)
	}
	if int32(uint32(hr)) < 0 {
		queryErr := fmt.Errorf("IUnknown::QueryInterface failed: HRESULT %#x", uint32(hr))
		if result == 0 {
			return 0, queryErr
		}
		return 0, cleanupNativeAutomationQueryInterfaceOutput(result, queryErr)
	}
	if result == 0 {
		return 0, fmt.Errorf("IUnknown::QueryInterface succeeded with NULL interface")
	}
	return result, nil
}

// cleanupNativeAutomationQueryInterfaceOutput releases a non-NULL interface
// pointer produced before a QueryInterface callback failed or panicked. If
// Release cannot complete, the cleanup scope retains the exact obligation.
func cleanupNativeAutomationQueryInterfaceOutput(result uintptr, cause error) error {
	var cleanup AutomationResourceScope
	_, ownErr := cleanup.Own(func() error {
		return releaseNativeAutomationInterface(result)
	})
	if ownErr != nil {
		return &NativeAutomationQueryInterfaceError{
			Cause: errors.Join(cause, fmt.Errorf("retain unexpected QueryInterface output: %w", ownErr)),
			Cleanup: &cleanup,
		}
	}
	if cleanupErr := cleanup.Close(); cleanupErr != nil {
		return &NativeAutomationQueryInterfaceError{
			Cause: errors.Join(cause, fmt.Errorf("release unexpected QueryInterface output: %w", cleanupErr)),
			Cleanup: &cleanup,
		}
	}
	return cause
}


// ErrNativeAutomationReferenceCloseInProgress is returned when Close is
// re-entered or called concurrently while the same wrapper is releasing its
// reference. Callers that own a cleanup scope must retain the obligation and
// retry after the active Close attempt finishes.
var ErrNativeAutomationReferenceCloseInProgress = errors.New("COM reference Close is already in progress")

// ErrNativeAutomationReferenceRegistrationInProgress is returned when Close
// races with Register before the cleanup obligation has been attached to a scope.
var ErrNativeAutomationReferenceRegistrationInProgress = errors.New("COM reference scope registration is already in progress")

// NativeAutomationReferenceCleanupError reports a failed operation whose
// compensating Release also failed. The cleanup scope retains the owned
// reference so callers can retry it without repeating the original operation.
type NativeAutomationReferenceCleanupError struct {
	Cause error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationReferenceCleanupError) Error() string {
	if err == nil { return "<nil>" }
	return fmt.Sprintf("%v (COM reference cleanup remains pending)", err.Cause)
}

func (err *NativeAutomationReferenceCleanupError) Unwrap() error {
	if err == nil { return nil }
	return err.Cause
}

// RetryCleanup retries the compensating Release without repeating the failed operation.
func (err *NativeAutomationReferenceCleanupError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil { return nil }
	return err.Cleanup.Close()
}

// retainNativeAutomationReferenceReleaseAfterFailure records a Release that
// has already been attempted and failed. Unlike cleanupNativeAutomationReferenceAfterFailure,
// it deliberately does not close the new scope immediately: callers coordinating
// multiple COM cleanup obligations decide when and in what order to retry it.
func retainNativeAutomationReferenceReleaseAfterFailure(pointer uintptr, cause error) error {
	var cleanup AutomationResourceScope
	_, ownErr := cleanup.Own(func() error { return releaseNativeAutomationInterface(pointer) })
	if ownErr != nil {
		return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, ownErr), Cleanup: &cleanup}
	}
	return &NativeAutomationReferenceCleanupError{Cause: cause, Cleanup: &cleanup}
}

// cleanupNativeAutomationReferenceAfterFailure discharges an AddRef acquired
// for an operation that could not complete. A failed Release stays retryable.
func cleanupNativeAutomationReferenceAfterFailure(pointer uintptr, cause error) error {
	var cleanup AutomationResourceScope
	_, ownErr := cleanup.Own(func() error { return releaseNativeAutomationInterface(pointer) })
	if ownErr != nil {
		return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, ownErr), Cleanup: &cleanup}
	}
	if cleanupErr := cleanup.Close(); cleanupErr != nil {
		return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, cleanupErr), Cleanup: &cleanup}
	}
	return cause
}

// NativeAutomationQueryInterfaceError reports a failed QueryInterface whose
// server also returned an unexpected non-NULL pointer that could not be
// released. Cleanup retains that exact Release obligation for a later retry.
type NativeAutomationQueryInterfaceError struct {
	Cause error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationQueryInterfaceError) Error() string {
	if err == nil { return "<nil>" }
	if err.Cleanup != nil { return fmt.Sprintf("%v (unexpected interface Release remains pending)", err.Cause) }
	return err.Cause.Error()
}

func (err *NativeAutomationQueryInterfaceError) Unwrap() error {
	if err == nil { return nil }
	return err.Cause
}

// RetryCleanup retries only the unexpected interface pointer Release.
func (err *NativeAutomationQueryInterfaceError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil { return nil }
	return err.Cleanup.Close()
}

// NativeAutomationInterfaceID is the binary COM GUID used by QueryInterface.
type NativeAutomationInterfaceID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// NativeAutomationInterfaceReference owns one reference to an arbitrary COM
// interface. It deliberately exposes no interface-specific methods; callers
// must use a typed wrapper after explicitly querying a known IID. Its mutex
// protects wrapper lifetime, not COM apartment affinity or cross-thread
// marshaling. QueryInterface, AddRefPointer, and Close must be performed in a
// COM-permitted apartment context; Close and resource-scope cleanup execute
// on the calling thread.
type NativeAutomationInterfaceReference struct {
	mu sync.Mutex
	pointer uintptr
	closed bool
	closing bool
	activeCalls int
	activeCond *sync.Cond
	iid NativeAutomationInterfaceID
	registered bool
	registering bool
}

// QueryInterface requests an arbitrary IID and returns a separately owned
// interface reference. The returned wrapper does not assume IDispatch support.
func (reference *NativeAutomationDispatchReference) QueryInterface(iid NativeAutomationInterfaceID) (*NativeAutomationInterfaceReference, error) {
	if reference == nil { return nil, fmt.Errorf("nil IDispatch reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return nil, fmt.Errorf("IDispatch reference is closed")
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
	result, err := queryNativeAutomationInterface(pointer, nativeCOMGUID(iid))
	if err != nil { return nil, err }
	return &NativeAutomationInterfaceReference{pointer: result, iid: iid}, nil
}

// QueryInterface requests an arbitrary IID and returns a separately owned
// interface reference. The returned wrapper does not assume IDispatch support.
func (reference *NativeAutomationUnknownReference) QueryInterface(iid NativeAutomationInterfaceID) (*NativeAutomationInterfaceReference, error) {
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
	result, err := queryNativeAutomationInterface(pointer, nativeCOMGUID(iid))
	if err != nil { return nil, err }
	return &NativeAutomationInterfaceReference{pointer: result, iid: iid}, nil
}

// Pointer returns the current interface pointer for synchronous use only.
func (reference *NativeAutomationInterfaceReference) Pointer() uintptr {
	if reference == nil { return 0 }
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed || reference.closing { return 0 }
	return reference.pointer
}

// IID returns the IID requested when this reference was created.
func (reference *NativeAutomationInterfaceReference) IID() NativeAutomationInterfaceID {
	if reference == nil { return NativeAutomationInterfaceID{} }
	reference.mu.Lock()
	defer reference.mu.Unlock()
	return reference.iid
}

// AddRefPointer returns another independently owned reference.
func (reference *NativeAutomationInterfaceReference) AddRefPointer() (uintptr, error) {
	if reference == nil { return 0, fmt.Errorf("nil COM interface reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return 0, fmt.Errorf("COM interface reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		if reference.activeCalls == 0 && reference.activeCond != nil {
			reference.activeCond.Broadcast()
		}
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	if err := addRefNativeAutomationInterface(pointer); err != nil { return 0, err }
	return pointer, nil
}

// Register transfers cleanup responsibility to an Automation resource scope.
func (reference *NativeAutomationInterfaceReference) Register(scope *AutomationResourceScope) error {
	if reference == nil {
		return fmt.Errorf("nil COM interface reference")
	}
	if scope == nil {
		return fmt.Errorf("nil Automation resource scope")
	}
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return fmt.Errorf("COM interface reference is closed")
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

// Close releases exactly the reference owned by this wrapper. Release runs
// without the wrapper mutex. Registration in progress returns
// ErrNativeAutomationReferenceRegistrationInProgress; active native calls and
// concurrent or re-entrant Close attempts return
// ErrNativeAutomationReferenceCloseInProgress so cleanup owners can retry.
func (reference *NativeAutomationInterfaceReference) Close() error {
	return reference.close(false)
}

// closeFromScope is used only after the resource scope has accepted the
// cleanup callback. Unlike a direct Close call, it may run while Register is
// still returning from Own: the cleanup obligation is already attached.
func (reference *NativeAutomationInterfaceReference) closeFromScope() error {
	return reference.close(true)
}

func (reference *NativeAutomationInterfaceReference) close(registeredCleanup bool) error {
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
	if reference.activeCond == nil {
		reference.activeCond = sync.NewCond(&reference.mu)
	}
	// A QueryInterface callback may re-enter Close on the same wrapper while
	// the outer QueryInterface is waiting for that callback to return. Waiting
	// for activeCalls here would deadlock the callback and its caller. Match
	// the typed wrappers: report a retryable in-progress state and leave the
	// reference untouched until the active operation drains.
	if reference.activeCalls > 0 {
		reference.mu.Unlock()
		return ErrNativeAutomationReferenceCloseInProgress
	}
	// A second Close cannot wait for the in-flight native Release: Release
	// may synchronously call back into this wrapper on the same thread. Waiting
	// here would deadlock that callback against the outer Close. Report a
	// retryable state to both concurrent and re-entrant callers instead.
	if reference.closing {
		reference.mu.Unlock()
		return ErrNativeAutomationReferenceCloseInProgress
	}
	reference.closing = true
	for reference.activeCalls > 0 {
		reference.activeCond.Wait()
	}
	pointer := reference.pointer
	if pointer == 0 {
		reference.closed = true
		reference.closing = false
		reference.activeCond.Broadcast()
		reference.mu.Unlock()
		return nil
	}
	// Never hold the wrapper mutex while invoking native Release.
	reference.mu.Unlock()

	err := releaseNativeAutomationInterface(pointer)

	reference.mu.Lock()
	if err == nil {
		reference.pointer = 0
		reference.closed = true
	}
	reference.closing = false
	reference.activeCond.Broadcast()
	reference.mu.Unlock()
	runtime.KeepAlive(reference)
	return err
}

// QueryInterface requests another IID from this interface and returns a
// separately owned generic reference. This allows arbitrary interface views
// to be queried repeatedly without assuming that the current IID is dispatch.
func (reference *NativeAutomationInterfaceReference) QueryInterface(iid NativeAutomationInterfaceID) (*NativeAutomationInterfaceReference, error) {
	if reference == nil { return nil, fmt.Errorf("nil COM interface reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return nil, fmt.Errorf("COM interface reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		if reference.activeCalls == 0 && reference.activeCond != nil {
			reference.activeCond.Broadcast()
		}
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	result, err := queryNativeAutomationInterface(pointer, nativeCOMGUID(iid))
	if err != nil { return nil, err }
	return &NativeAutomationInterfaceReference{pointer: result, iid: iid}, nil
}

// QueryInterfaceUnknown explicitly requests IID_IUnknown and returns a
// separately owned typed wrapper. The caller must Close the returned wrapper.
func (reference *NativeAutomationInterfaceReference) QueryInterfaceUnknown() (*NativeAutomationUnknownReference, error) {
	if reference == nil { return nil, fmt.Errorf("nil COM interface reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return nil, fmt.Errorf("COM interface reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		if reference.activeCalls == 0 && reference.activeCond != nil {
			reference.activeCond.Broadcast()
		}
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDUnknown)
	if err != nil { return nil, err }
	return &NativeAutomationUnknownReference{pointer: result}, nil
}

// QueryInterfaceDispatch explicitly requests IID_IDispatch and returns a
// separately owned dispatch wrapper. The caller must Close the returned wrapper.
func (reference *NativeAutomationInterfaceReference) QueryInterfaceDispatch() (*NativeAutomationDispatchReference, error) {
	if reference == nil { return nil, fmt.Errorf("nil COM interface reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return nil, fmt.Errorf("COM interface reference is closed")
	}
	pointer := reference.pointer
	reference.activeCalls++
	reference.mu.Unlock()
	defer func() {
		reference.mu.Lock()
		reference.activeCalls--
		if reference.activeCalls == 0 && reference.activeCond != nil {
			reference.activeCond.Broadcast()
		}
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDDispatch)
	if err != nil { return nil, err }
	return &NativeAutomationDispatchReference{pointer: result}, nil
}

// isNativeAutomationUnknownReference marks arbitrary COM interface pointers
// for VARIANT transport as VT_UNKNOWN. A custom IID is not implicitly an
// IDispatch pointer; callers must explicitly QueryInterfaceDispatch before
// invoking dispatch members.

// CloneAutomationObjectReference duplicates this wrapper's owned COM reference.
// The clone preserves the exact queried IID and remains interface-neutral.
func (reference *NativeAutomationInterfaceReference) CloneAutomationObjectReference() (Object, error) {
	if reference == nil {
		return nil, fmt.Errorf("nil COM interface reference")
	}
	iid := reference.IID()
	pointer, err := reference.AddRefPointer()
	if err != nil {
		return nil, err
	}
	return &NativeAutomationInterfaceReference{pointer: pointer, iid: iid}, nil
}
func (*NativeAutomationInterfaceReference) isNativeAutomationUnknownReference() {}
