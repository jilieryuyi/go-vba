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
// Active native calls are pinned against Close so the pointer cannot be
// released while Invoke, QueryInterface, or AddRef is using it. This pin and
// the wrapper mutex protect Go-side lifetime only: they do not initialize COM,
// marshal an interface between apartments, or make an apartment-threaded
// object agile. The caller must initialize/use/release the interface in a
// permitted apartment context (or marshal it through COM before crossing
// threads). AutomationResourceScope cleanup runs on the thread that closes
// the scope; callers must therefore close apartment-bound references there.
var nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
	count, _, _ := syscall.SyscallN(function, pointer)
	return count
}

type NativeAutomationDispatchReference struct {
	mu      sync.Mutex
	pointer uintptr
	closed  bool
	closing bool
	activeCalls int
	activeInvocations int
	invokeCond *sync.Cond
	registered bool
	registering bool
}


// addRefNativeAutomationDispatch duplicates one borrowed IDispatch reference.
func addRefNativeAutomationDispatch(pointer uintptr) error {
	return addRefNativeAutomationInterface(pointer)
}

// releaseNativeAutomationDispatch releases one owned IDispatch reference.
func releaseNativeAutomationDispatch(pointer uintptr) error {
	return releaseNativeAutomationInterface(pointer)
}

// NewNativeAutomationDispatchReference acquires an owned reference by calling
// IUnknown::AddRef on a borrowed IDispatch pointer.
func NewNativeAutomationDispatchReference(borrowed uintptr) (*NativeAutomationDispatchReference, error) {
	if err := addRefNativeAutomationInterface(borrowed); err != nil {
		return nil, fmt.Errorf("IUnknown::AddRef: %w", err)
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

// Invoke executes one synchronous IDispatch call while pinning the interface
// against concurrent Close. The supplied resource scope remains owned by the
// caller. The caller must invoke this on a thread/apartment permitted by COM;
// the pin does not provide cross-apartment marshaling.
func (reference *NativeAutomationDispatchReference) Invoke(call AutomationInvokeCall, scope *AutomationResourceScope) (Variant, error) {
	if reference == nil {
		return Variant{}, fmt.Errorf("nil IDispatch reference")
	}
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return Variant{}, fmt.Errorf("IDispatch reference is closed")
	}
	pointer := reference.pointer
	if reference.invokeCond == nil {
		reference.invokeCond = sync.NewCond(&reference.mu)
	}
	reference.activeInvocations++
	reference.mu.Unlock()

	// Invoke can call back into the host and re-enter this wrapper. Keep the
	// native reference pinned without holding mu across the callback. Close
	// prevents new invocations and waits for all admitted invocations to drain.
	// The defer also releases the pin if host-side code panics during Invoke.
	defer func() {
		reference.mu.Lock()
		reference.activeInvocations--
		if reference.invokeCond != nil {
			reference.invokeCond.Broadcast()
		}
		reference.mu.Unlock()
		runtime.KeepAlive(reference)
	}()
	return InvokeNativeAutomationDispatch(pointer, call, scope)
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
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return fmt.Errorf("IDispatch reference is closed")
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


func (reference *NativeAutomationDispatchReference) AddRefPointer() (uintptr, error) {
	if reference == nil { return 0, fmt.Errorf("nil IDispatch reference") }
	reference.mu.Lock()
	if reference.closed || reference.closing || reference.pointer == 0 {
		reference.mu.Unlock()
		return 0, fmt.Errorf("IDispatch reference is closed")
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
	if err := addRefNativeAutomationDispatch(pointer); err != nil { return 0, err }
	return pointer, nil
}

// Pointer returns the currently owned pointer for diagnostics only. The
// pointer must not be retained across Close or used for unsynchronized calls.
// It is not an apartment-neutral handle and does not grant permission to use
// the interface from another OS thread.
func (reference *NativeAutomationDispatchReference) Pointer() uintptr {
	if reference == nil {
		return 0
	}
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if reference.closed || reference.closing {
		return 0
	}
	return reference.pointer
}

// Close releases the owned COM reference with IUnknown::Release on the
// calling thread. For apartment-bound objects, the caller must arrange for
// Close (including resource-scope cleanup) to run in a permitted apartment.
// A failed Release lookup leaves the reference retryable. Registration in
// progress returns ErrNativeAutomationReferenceRegistrationInProgress. Close
// seals admission and waits for already-running Invoke calls to finish; calls
// racing with an active AddRef/QueryInterface or another Close remain retryable.
func (reference *NativeAutomationDispatchReference) Close() error {
	return reference.close(false)
}

// closeFromScope is used only after the resource scope has accepted the
// cleanup callback. Unlike a direct Close call, it may run while Register is
// still returning from Own: the cleanup obligation is already attached.
func (reference *NativeAutomationDispatchReference) closeFromScope() error {
	return reference.close(true)
}

func (reference *NativeAutomationDispatchReference) close(registeredCleanup bool) error {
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
	// Seal admission before waiting so no new Invoke can extend the drain.
	// QueryInterface/AddRef use activeCalls and remain fail-fast above: unlike
	// Invoke, they do not own a long-running dispatch callback that Close must
	// join as part of ordinary invocation teardown.
	reference.closing = true
	if reference.invokeCond == nil && reference.activeInvocations > 0 {
		reference.invokeCond = sync.NewCond(&reference.mu)
	}
	for reference.activeInvocations > 0 {
		reference.invokeCond.Wait()
	}
	pointer := reference.pointer
	if pointer == 0 {
		reference.closed = true
		reference.mu.Unlock()
		return nil
	}
	// Never hold the wrapper mutex while invoking native Release. COM object
	// destruction can call back into Go and re-enter this wrapper.
	reference.mu.Unlock()

	err := releaseNativeAutomationInterface(pointer)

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


// QueryInterfaceUnknown requests IID_IUnknown and returns a separately owned
// IUnknown wrapper. The caller must Close the returned wrapper.

// CloneAutomationObjectReference returns a separately owned IDispatch wrapper.
func (reference *NativeAutomationDispatchReference) CloneAutomationObjectReference() (Object, error) {
	if reference == nil {
		return nil, fmt.Errorf("nil IDispatch reference")
	}
	pointer, err := reference.AddRefPointer()
	if err != nil {
		return nil, err
	}
	clone, err := AdoptNativeAutomationDispatchReference(pointer)
	if err != nil {
		return nil, cleanupNativeAutomationReferenceAfterFailure(pointer, fmt.Errorf("adopt cloned IDispatch reference: %w", err))
	}
	return clone, nil
}

func (reference *NativeAutomationDispatchReference) QueryInterfaceUnknown() (*NativeAutomationUnknownReference, error) {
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
	result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDUnknown)
	if err != nil { return nil, err }
	return &NativeAutomationUnknownReference{pointer: result}, nil
}

// QueryInterfaceDispatch requests IID_IDispatch and returns a separately owned
// IDispatch wrapper. The caller must Close the returned wrapper.
func (reference *NativeAutomationDispatchReference) QueryInterfaceDispatch() (*NativeAutomationDispatchReference, error) {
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
	result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDDispatch)
	if err != nil { return nil, err }
	return &NativeAutomationDispatchReference{pointer: result}, nil
}
