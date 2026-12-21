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

var (
	nativeCOMFindConnectionPointCall = func(function, container, iid, result uintptr) uintptr {
		hr, _, _ := syscall.SyscallN(function, container, iid, result)
		return hr
	}
	nativeCOMAdviseCall = func(function, connectionPoint, sink, cookieOut uintptr) uintptr {
		hr, _, _ := syscall.SyscallN(function, connectionPoint, sink, cookieOut)
		return hr
	}
	nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
		hr, _, _ := syscall.SyscallN(function, connectionPoint, cookie)
		return hr
	}
)

var (
	NativeAutomationIIDConnectionPointContainer = NativeAutomationInterfaceID{
		Data1: 0xB196B284, Data2: 0xBAB4, Data3: 0x101A,
		Data4: [8]byte{0xB6, 0x9C, 0x00, 0xAA, 0x00, 0x34, 0x1D, 0x07},
	}
	NativeAutomationIIDConnectionPoint = NativeAutomationInterfaceID{
		Data1: 0xB196B286, Data2: 0xBAB4, Data3: 0x101A,
		Data4: [8]byte{0xB6, 0x9C, 0x00, 0xAA, 0x00, 0x34, 0x1D, 0x07},
	}
)

var (
	ErrNativeAutomationConnectionPointClosed = errors.New("COM connection point is closed")
	ErrNativeAutomationConnectionPointHasSubscriptions = errors.New("COM connection point still has active event subscriptions")
	ErrNativeAutomationEventSubscriptionClosed = errors.New("COM event subscription is closed")
)

// NativeAutomationConnectionPoint owns an IConnectionPoint reference.
// All native methods and Close must run in an apartment permitted by COM.
type NativeAutomationConnectionPoint struct {
	mu sync.Mutex
	pointer uintptr
	outgoingIID NativeAutomationInterfaceID
	closed bool
	closing bool
	activeSubscriptions int
}

// NativeAutomationAdviseError retains a cookie returned alongside a failed
// Advise HRESULT. RetryCleanup must run in the source apartment.
type NativeAutomationAdviseError struct {
	Cause error
	Subscription *NativeAutomationEventSubscription
}

func (err *NativeAutomationAdviseError) Error() string {
	if err == nil { return "<nil>" }
	return fmt.Sprintf("%v (failed Advise returned a cleanup cookie)", err.Cause)
}
func (err *NativeAutomationAdviseError) Unwrap() error { if err == nil { return nil }; return err.Cause }
func (err *NativeAutomationAdviseError) RetryCleanup() error {
	if err == nil || err.Subscription == nil { return nil }
	return err.Subscription.Unadvise()
}

// NativeAutomationEventSubscription owns one successful Advise cookie.
// The connection point keeps its sink alive until Unadvise succeeds.
type NativeAutomationEventSubscription struct {
	mu sync.Mutex
	connectionPoint *NativeAutomationConnectionPoint
	cookie uint32
	closed bool
	unadvising bool
}

// nativeAutomationConnectionPointSource is any owned COM wrapper that can
// QueryInterface for IConnectionPointContainer. Both the IDispatch and the
// generic interface wrappers satisfy it.
type nativeAutomationConnectionPointSource interface {
	QueryInterface(iid NativeAutomationInterfaceID) (*NativeAutomationInterfaceReference, error)
}

// FindConnectionPoint queries IConnectionPointContainer and requests the
// outgoing event IID. The returned connection point owns its COM reference.
func findNativeAutomationConnectionPoint(source nativeAutomationConnectionPointSource, outgoingIID NativeAutomationInterfaceID) (*NativeAutomationConnectionPoint, error) {
	if source == nil { return nil, errors.New("nil COM event source reference") }
	container, err := source.QueryInterface(NativeAutomationIIDConnectionPointContainer)
	if err != nil { return nil, fmt.Errorf("query IConnectionPointContainer: %w", err) }
	pointer := container.Pointer()
	if pointer == 0 {
		return nil, errors.Join(errors.New("IConnectionPointContainer reference is closed"), container.Close())
	}
	// pointer and vtable are COM-owned addresses returned by QueryInterface;
	// they are foreign ABI memory, not Go allocations. Keep them opaque as uintptr.
	// The retained connection-point reference protects this COM-owned object
	// and vtable while Unadvise is in flight; both addresses stay opaque.
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return nil, errors.Join(errors.New("IConnectionPointContainer vtable is NULL"), container.Close())
	}
	// IConnectionPointContainer: IUnknown[0..2], EnumConnectionPoints[3],
	// FindConnectionPoint[4].
	// The vtable slot is likewise a foreign COM function address.
	find := *(*uintptr)(unsafe.Pointer(vtable + 4*unsafe.Sizeof(uintptr(0))))
	if find == 0 {
		return nil, errors.Join(errors.New("IConnectionPointContainer::FindConnectionPoint entry is NULL"), container.Close())
	}
	iid := nativeCOMGUID(outgoingIID)
	var result uintptr
	var hr uintptr
	// iid and result are Go-owned call-frame values; their addresses are
	// passed only synchronously through the syscall ABI and remain live here.
	callErr := runNativeAutomationCallback("IConnectionPointContainer::FindConnectionPoint", func() error {
		hr = nativeCOMFindConnectionPointCall(find, pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&result)))
		return nil
	})
	runtime.KeepAlive(source)
	runtime.KeepAlive(container)
	runtime.KeepAlive(iid)
	var operationErr error
	if callErr != nil {
		operationErr = callErr
	} else if int32(uint32(hr)) < 0 {
		operationErr = fmt.Errorf("IConnectionPointContainer::FindConnectionPoint failed: HRESULT %#x", uint32(hr))
	} else if result == 0 {
		operationErr = errors.New("FindConnectionPoint succeeded with NULL IConnectionPoint")
	}
	closeErr := container.Close()
	if operationErr != nil || closeErr != nil {
		var cleanup AutomationResourceScope
		var retainErr error
		if result != 0 {
			if _, ownErr := cleanup.Own(func() error { return releaseNativeAutomationInterface(result) }); ownErr != nil {
				retainErr = errors.Join(retainErr, ownErr)
			}
		}
		if closeErr != nil {
			if _, ownErr := cleanup.Own(container.Close); ownErr != nil {
				retainErr = errors.Join(retainErr, ownErr)
			}
		}
		cleanupErr := cleanup.Close()
		cause := errors.Join(operationErr, closeErr, retainErr, cleanupErr)
		if cleanupErr != nil || retainErr != nil {
			return nil, &NativeAutomationReferenceCleanupError{Cause: cause, Cleanup: &cleanup}
		}
		return nil, cause
	}
	return &NativeAutomationConnectionPoint{pointer: result, outgoingIID: outgoingIID}, nil
}

// FindConnectionPoint runs lookup on this STA.
func (apartment *NativeAutomationSTA) FindConnectionPoint(source nativeAutomationConnectionPointSource, outgoingIID NativeAutomationInterfaceID) (*NativeAutomationConnectionPoint, error) {
	if apartment == nil { return nil, errors.New("nil source STA") }
	var result *NativeAutomationConnectionPoint
	err := apartment.Do(func() error {
		var err error
		result, err = findNativeAutomationConnectionPoint(source, outgoingIID)
		return err
	})
	if err != nil { return nil, err }
	return result, nil
}

// FindConnectionPoint runs lookup on this MTA.
func (apartment *NativeAutomationMTA) FindConnectionPoint(source nativeAutomationConnectionPointSource, outgoingIID NativeAutomationInterfaceID) (*NativeAutomationConnectionPoint, error) {
	if apartment == nil { return nil, errors.New("nil source MTA") }
	var result *NativeAutomationConnectionPoint
	err := apartment.Do(func() error {
		var err error
		result, err = findNativeAutomationConnectionPoint(source, outgoingIID)
		return err
	})
	if err != nil { return nil, err }
	return result, nil
}

// Advise registers sink for the outgoing event interface. COM takes its own
// reference to sink when Advise succeeds; the caller retains its initial ref.
func (point *NativeAutomationConnectionPoint) Advise(sink uintptr) (*NativeAutomationEventSubscription, error) {
	if point == nil { return nil, errors.New("nil IConnectionPoint") }
	if sink == 0 { return nil, errors.New("nil COM event sink") }
	point.mu.Lock()
	if point.closed || point.closing || point.pointer == 0 {
		point.mu.Unlock()
		return nil, ErrNativeAutomationConnectionPointClosed
	}
	pointer := point.pointer
	// Reserve an active operation before dropping the lock. Close must not
	// release the connection point while Advise is inside COM.
	point.activeSubscriptions++
	point.mu.Unlock()
	reservationActive := true
	rollbackReservation := func() {
		if !reservationActive { return }
		point.mu.Lock()
		if point.activeSubscriptions > 0 { point.activeSubscriptions-- }
		point.mu.Unlock()
		reservationActive = false
	}
	defer rollbackReservation()
	// The connection-point object and its vtable are COM-owned foreign ABI memory.
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 { rollbackReservation(); return nil, errors.New("IConnectionPoint vtable is NULL") }
	// IConnectionPoint: IUnknown[0..2], GetConnectionInterface[3],
	// GetConnectionPointContainer[4], Advise[5], Unadvise[6].
	// This slot is a native COM code address, not a Go function pointer.
	advise := *(*uintptr)(unsafe.Pointer(vtable + 5*unsafe.Sizeof(uintptr(0))))
	if advise == 0 { rollbackReservation(); return nil, errors.New("IConnectionPoint::Advise entry is NULL") }
	var cookie uint32
	var hr uintptr
	// cookie is Go-owned synchronous output storage; keep its address within
	// this call frame rather than retaining it in COM state.
	callErr := runNativeAutomationCallback("IConnectionPoint::Advise", func() error {
		hr = nativeCOMAdviseCall(advise, pointer, sink, uintptr(unsafe.Pointer(&cookie)))
		return nil
	})
	runtime.KeepAlive(point)
	runtime.KeepAlive(sink)
	if callErr != nil {
		cause := callErr
		if cookie != 0 {
			reservationActive = false
			return nil, &NativeAutomationAdviseError{
				Cause: cause,
				Subscription: &NativeAutomationEventSubscription{connectionPoint: point, cookie: cookie},
			}
		}
		return nil, cause
	}
	if int32(uint32(hr)) < 0 {
		cause := fmt.Errorf("IConnectionPoint::Advise failed: HRESULT %#x", uint32(hr))
		if cookie != 0 {
			reservationActive = false // The returned cleanup subscription now owns the reservation.
			return nil, &NativeAutomationAdviseError{
				Cause: cause,
				Subscription: &NativeAutomationEventSubscription{connectionPoint: point, cookie: cookie},
			}
		}
		rollbackReservation()
		return nil, cause
	}
	if cookie == 0 { rollbackReservation(); return nil, errors.New("IConnectionPoint::Advise succeeded with zero cookie") }
	reservationActive = false // Transfer the reservation to the live subscription.
	return &NativeAutomationEventSubscription{connectionPoint: point, cookie: cookie}, nil
}

// Unadvise removes the event sink. A failing HRESULT leaves the cookie active
// so the same operation can be retried without losing the COM ownership edge.
func (subscription *NativeAutomationEventSubscription) Unadvise() error {
	if subscription == nil { return nil }
	subscription.mu.Lock()
	if subscription.closed {
		subscription.mu.Unlock()
		return nil
	}
	if subscription.unadvising {
		subscription.mu.Unlock()
		return errors.New("COM event subscription Unadvise is already in progress")
	}
	point := subscription.connectionPoint
	cookie := subscription.cookie
	if point == nil || cookie == 0 {
		subscription.closed = true
		subscription.mu.Unlock()
		return nil
	}
	subscription.unadvising = true
	subscription.mu.Unlock()
	completed := false
	defer func() {
		if !completed {
			subscription.mu.Lock()
			subscription.unadvising = false
			subscription.mu.Unlock()
		}
	}()

	point.mu.Lock()
	if point.closed || point.closing || point.pointer == 0 {
		point.mu.Unlock()
		subscription.mu.Lock()
		subscription.unadvising = false
		subscription.mu.Unlock()
		return ErrNativeAutomationConnectionPointClosed
	}
	pointer := point.pointer
	point.mu.Unlock()
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		subscription.mu.Lock()
		subscription.unadvising = false
		subscription.mu.Unlock()
		return errors.New("IConnectionPoint vtable is NULL")
	}
	// Unadvise is another foreign COM code address read from the native vtable.
	unadvise := *(*uintptr)(unsafe.Pointer(vtable + 6*unsafe.Sizeof(uintptr(0))))
	if unadvise == 0 {
		subscription.mu.Lock()
		subscription.unadvising = false
		subscription.mu.Unlock()
		return errors.New("IConnectionPoint::Unadvise entry is NULL")
	}
	var hr uintptr
	callErr := runNativeAutomationCallback("IConnectionPoint::Unadvise", func() error {
		hr = nativeCOMUnadviseCall(unadvise, pointer, uintptr(cookie))
		return nil
	})
	runtime.KeepAlive(subscription)
	if callErr != nil {
		return callErr
	}
	if int32(uint32(hr)) < 0 {
		subscription.mu.Lock()
		subscription.unadvising = false
		subscription.mu.Unlock()
		return fmt.Errorf("IConnectionPoint::Unadvise failed: HRESULT %#x", uint32(hr))
	}
	point.mu.Lock()
	if point.activeSubscriptions > 0 { point.activeSubscriptions-- }
	point.mu.Unlock()
	subscription.mu.Lock()
	subscription.closed = true
	subscription.cookie = 0
	subscription.connectionPoint = nil
	subscription.unadvising = false
	subscription.mu.Unlock()
	completed = true
	return nil
}

// Close is an alias for Unadvise.
func (subscription *NativeAutomationEventSubscription) Close() error {
	return subscription.Unadvise()
}

// Cookie returns the current Advise cookie, or zero after successful Unadvise.
func (subscription *NativeAutomationEventSubscription) Cookie() uint32 {
	if subscription == nil { return 0 }
	subscription.mu.Lock()
	defer subscription.mu.Unlock()
	return subscription.cookie
}

// Close releases the connection point reference after every subscription has
// been removed. It is retryable when the native Release call fails.
func (point *NativeAutomationConnectionPoint) Close() error {
	if point == nil { return nil }
	point.mu.Lock()
	if point.closed { point.mu.Unlock(); return nil }
	if point.activeSubscriptions != 0 {
		point.mu.Unlock()
		return ErrNativeAutomationConnectionPointHasSubscriptions
	}
	if point.closing { point.mu.Unlock(); return errors.New("IConnectionPoint Close is already in progress") }
	pointer := point.pointer
	if pointer == 0 { point.closed = true; point.mu.Unlock(); return nil }
	point.closing = true
	point.mu.Unlock()
	err := releaseNativeAutomationInterface(pointer)
	point.mu.Lock()
	if err == nil {
		point.pointer = 0
		point.closed = true
	}
	point.closing = false
	point.mu.Unlock()
	runtime.KeepAlive(point)
	return err
}

// CloseConnectionPoint closes the reference on this STA.
func (apartment *NativeAutomationSTA) CloseConnectionPoint(point *NativeAutomationConnectionPoint) error {
	if apartment == nil { return errors.New("nil source STA") }
	return apartment.Do(func() error { return point.Close() })
}

// CloseConnectionPoint closes the reference on this MTA.
func (apartment *NativeAutomationMTA) CloseConnectionPoint(point *NativeAutomationConnectionPoint) error {
	if apartment == nil { return errors.New("nil source MTA") }
	return apartment.Do(func() error { return point.Close() })
}

// AdviseConnectionPoint registers an event sink on this STA.
func (apartment *NativeAutomationSTA) AdviseConnectionPoint(point *NativeAutomationConnectionPoint, sink uintptr) (*NativeAutomationEventSubscription, error) {
	if apartment == nil { return nil, errors.New("nil source STA") }
	var subscription *NativeAutomationEventSubscription
	err := apartment.Do(func() error {
		var err error
		subscription, err = point.Advise(sink)
		return err
	})
	if err != nil { return subscription, err }
	return subscription, nil
}

// AdviseConnectionPoint registers an event sink on this MTA.
func (apartment *NativeAutomationMTA) AdviseConnectionPoint(point *NativeAutomationConnectionPoint, sink uintptr) (*NativeAutomationEventSubscription, error) {
	if apartment == nil { return nil, errors.New("nil source MTA") }
	var subscription *NativeAutomationEventSubscription
	err := apartment.Do(func() error {
		var err error
		subscription, err = point.Advise(sink)
		return err
	})
	if err != nil { return subscription, err }
	return subscription, nil
}

// AdviseEventSink registers a native IDispatch event sink on this STA.
func (apartment *NativeAutomationSTA) AdviseEventSink(point *NativeAutomationConnectionPoint, sink *NativeAutomationEventSink) (*NativeAutomationEventSubscription, error) {
	if apartment == nil { return nil, errors.New("nil source STA") }
	if point == nil { return nil, errors.New("nil IConnectionPoint") }
	if sink == nil { return nil, errors.New("nil COM event sink") }
	if !sink.SupportsOutgoingInterface(point.outgoingIID) { return nil, errors.New("COM event sink does not support the connection point outgoing IID") }
	lease, err := sink.AcquireLease()
	if err != nil { return nil, err }
	pointer := lease.Pointer()
	subscription, adviseErr := apartment.AdviseConnectionPoint(point, pointer)
	releaseErr := lease.Release()
	if adviseErr != nil || releaseErr != nil {
		return subscription, errors.Join(adviseErr, releaseErr)
	}
	return subscription, nil
}

// AdviseEventSink registers a native IDispatch event sink on this MTA.
func (apartment *NativeAutomationMTA) AdviseEventSink(point *NativeAutomationConnectionPoint, sink *NativeAutomationEventSink) (*NativeAutomationEventSubscription, error) {
	if apartment == nil { return nil, errors.New("nil source MTA") }
	if point == nil { return nil, errors.New("nil IConnectionPoint") }
	if sink == nil { return nil, errors.New("nil COM event sink") }
	if !sink.SupportsOutgoingInterface(point.outgoingIID) { return nil, errors.New("COM event sink does not support the connection point outgoing IID") }
	lease, err := sink.AcquireLease()
	if err != nil { return nil, err }
	pointer := lease.Pointer()
	subscription, adviseErr := apartment.AdviseConnectionPoint(point, pointer)
	releaseErr := lease.Release()
	if adviseErr != nil || releaseErr != nil {
		return subscription, errors.Join(adviseErr, releaseErr)
	}
	return subscription, nil
}

// UnadviseEventSubscription removes a sink on this STA.
func (apartment *NativeAutomationSTA) UnadviseEventSubscription(subscription *NativeAutomationEventSubscription) error {
	if apartment == nil { return errors.New("nil source STA") }
	return apartment.Do(func() error { return subscription.Unadvise() })
}

// UnadviseEventSubscription removes a sink on this MTA.
func (apartment *NativeAutomationMTA) UnadviseEventSubscription(subscription *NativeAutomationEventSubscription) error {
	if apartment == nil { return errors.New("nil source MTA") }
	return apartment.Do(func() error { return subscription.Unadvise() })
}

 
// RetryAdviseCleanup retries a failed Advise cleanup on the source STA. The
// cleanup subscription is carried by NativeAutomationAdviseError because
// Advise may return a cookie even when the HRESULT indicates failure.
func (apartment *NativeAutomationSTA) RetryAdviseCleanup(adviseErr *NativeAutomationAdviseError) error {
	if apartment == nil { return errors.New("nil source STA") }
	if adviseErr == nil || adviseErr.Subscription == nil { return nil }
	return apartment.UnadviseEventSubscription(adviseErr.Subscription)
}

// RetryAdviseCleanup retries a failed Advise cleanup on the source MTA.
func (apartment *NativeAutomationMTA) RetryAdviseCleanup(adviseErr *NativeAutomationAdviseError) error {
	if apartment == nil { return errors.New("nil source MTA") }
	if adviseErr == nil || adviseErr.Subscription == nil { return nil }
	return apartment.UnadviseEventSubscription(adviseErr.Subscription)
}
