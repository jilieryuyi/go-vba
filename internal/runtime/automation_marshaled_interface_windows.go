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
	nativeCOMCoMarshalInterThreadInterfaceInStream = nativeCOMOle32.NewProc("CoMarshalInterThreadInterfaceInStream")
	nativeCOMCoGetInterfaceAndReleaseStream = nativeCOMOle32.NewProc("CoGetInterfaceAndReleaseStream")
	nativeCOMCoReleaseMarshalData = nativeCOMOle32.NewProc("CoReleaseMarshalData")
)

var (
	nativeCOMMarshalCall = func(iid, unknown, streamOut uintptr) uintptr {
		hr, _, _ := syscall.SyscallN(nativeCOMCoMarshalInterThreadInterfaceInStream.Addr(), iid, unknown, streamOut)
		return hr
	}
	nativeCOMUnmarshalCall = func(stream, iid, resultOut uintptr) uintptr {
		hr, _, _ := syscall.SyscallN(nativeCOMCoGetInterfaceAndReleaseStream.Addr(), stream, iid, resultOut)
		return hr
	}
	nativeCOMReleaseMarshalDataCall = func(stream uintptr) uintptr {
		hr, _, _ := syscall.SyscallN(nativeCOMCoReleaseMarshalData.Addr(), stream)
		return hr
	}
)

var (
	ErrNativeAutomationMarshaledInterfaceConsumed = errors.New("marshaled COM interface has already been consumed")
	ErrNativeAutomationMarshaledInterfaceClosed = errors.New("marshaled COM interface is closed")
)

// NativeAutomationMarshaledInterface owns the one-shot IStream returned by
// CoMarshalInterThreadInterfaceInStream. It is a transport token, not a COM
// interface pointer. Unmarshal consumes the stream exactly once.
type NativeAutomationMarshaledInterface struct {
	mu sync.Mutex
	stream uintptr
	iid NativeAutomationInterfaceID
	consumed bool
	closed bool
	closing bool
	marshalDataReleased bool
}

// cleanupNativeAutomationMarshaledLeaseAfterFailure releases valid marshal
// data before releasing its stream. The lease's Close state makes either step
// retryable without repeating a successful CoReleaseMarshalData.
func cleanupNativeAutomationMarshaledLeaseAfterFailure(stream uintptr, cause error, priorRelease *NativeAutomationReferenceCleanupError) error {
	lease := &NativeAutomationMarshaledInterface{stream: stream}
	var leaseCleanup AutomationResourceScope
	_, ownErr := leaseCleanup.Own(lease.Close)
	if ownErr != nil {
		return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, ownErr), Cleanup: &leaseCleanup}
	}
	leaseErr := leaseCleanup.Close()
	var pendingLeaseCleanup *NativeAutomationReferenceCleanupError
	if leaseErr != nil {
		pendingLeaseCleanup = &NativeAutomationReferenceCleanupError{Cause: leaseErr, Cleanup: &leaseCleanup}
	}
	if priorRelease == nil {
		if pendingLeaseCleanup != nil {
			return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, leaseErr), Cleanup: &leaseCleanup}
		}
		return cause
	}

	// The temporary AddRef Release was already attempted once before this
	// function. If the stream rollback also remains pending, compose both
	// obligations so a later retry releases the temporary reference first,
	// then retries CoReleaseMarshalData and finally IStream::Release.
	if pendingLeaseCleanup == nil {
		return priorRelease
	}
	var combined AutomationResourceScope
	// AutomationResourceScope closes in reverse registration order.
	if _, err := combined.Own(pendingLeaseCleanup.RetryCleanup); err != nil {
		return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, leaseErr, err), Cleanup: &combined}
	}
	if _, err := combined.Own(priorRelease.RetryCleanup); err != nil {
		return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, leaseErr, err), Cleanup: &combined}
	}
	return &NativeAutomationReferenceCleanupError{Cause: errors.Join(cause, leaseErr), Cleanup: &combined}
}

// MarshalDispatchReference marshals a separately AddRef'd IDispatch pointer
// from this apartment. The temporary AddRef is released before Do returns;
// the marshaling stream owns the transport obligation thereafter.
func marshalNativeAutomationPointer(pointer uintptr, iid NativeAutomationInterfaceID) (*NativeAutomationMarshaledInterface, error) {
	if pointer == 0 { return nil, errors.New("nil COM interface pointer") }
	// The COM call receives these Go-owned buffers as uintptr values. Pin
	// both for the entire callback window: tests and host shims may re-enter Go
	// and trigger GC before writing the native output buffer.
	guid := new(nativeCOMGUID)
	*guid = nativeCOMGUID(iid)
	stream := new(uintptr)
	var pin runtime.Pinner
	pin.Pin(guid)
	pin.Pin(stream)
	defer pin.Unpin()
	var hr uintptr
	callErr := runNativeAutomationCallback("CoMarshalInterThreadInterfaceInStream", func() error {
		hr = nativeCOMMarshalCall(uintptr(unsafe.Pointer(guid)), pointer, uintptr(unsafe.Pointer(stream)))
		return nil
	})
	runtime.KeepAlive(guid)
	runtime.KeepAlive(stream)
	marshalErr := callErr
	if marshalErr == nil && int32(uint32(hr)) < 0 {
		marshalErr = fmt.Errorf("CoMarshalInterThreadInterfaceInStream failed: HRESULT %#x", uint32(hr))
	} else if marshalErr == nil && *stream == 0 {
		marshalErr = errors.New("CoMarshalInterThreadInterfaceInStream succeeded with NULL IStream")
	}
	temporaryReleaseErr := releaseNativeAutomationInterface(pointer)
	var temporaryReleaseCleanup *NativeAutomationReferenceCleanupError
	if temporaryReleaseErr != nil {
		// Release has already been attempted. Retain its obligation without an
		// inline retry; if marshaling also needs rollback, combine both cleanup
		// steps into one ordered retry scope below.
		temporaryReleaseErr = retainNativeAutomationReferenceReleaseAfterFailure(pointer, temporaryReleaseErr)
		errors.As(temporaryReleaseErr, &temporaryReleaseCleanup)
	}
	if marshalErr != nil {
		var streamCleanup *NativeAutomationReferenceCleanupError
		if *stream != 0 {
			// A failed HRESULT does not establish valid marshal data, so only
			// release the unexpected IStream output; do not call
			// CoReleaseMarshalData on an unsuccessful marshal operation.
			marshalErr = cleanupNativeAutomationReferenceAfterFailure(*stream, marshalErr)
			errors.As(marshalErr, &streamCleanup)
		}
		if temporaryReleaseCleanup != nil && streamCleanup != nil {
			// Both independently acquired references failed to release. Keep
			// both obligations reachable from one RetryCleanup entry point.
			// Scope close is LIFO: register the stream first so the temporary
			// AddRef is retried before the unexpected stream output.
			var combined AutomationResourceScope
			_, streamOwnErr := combined.Own(streamCleanup.RetryCleanup)
			_, temporaryOwnErr := combined.Own(temporaryReleaseCleanup.RetryCleanup)
			cause := errors.Join(marshalErr, temporaryReleaseErr, streamOwnErr, temporaryOwnErr)
			return nil, &NativeAutomationReferenceCleanupError{Cause: cause, Cleanup: &combined}
		}
		return nil, errors.Join(marshalErr, temporaryReleaseErr)
	}
	if temporaryReleaseErr != nil {
		// The stream contains valid marshal data, so release the marshal data
		// before releasing IStream. Close remembers which step completed and
		// retains the remaining obligation if either native operation fails.
		return nil, cleanupNativeAutomationMarshaledLeaseAfterFailure(*stream, temporaryReleaseErr, temporaryReleaseCleanup)
	}
	return &NativeAutomationMarshaledInterface{stream: *stream, iid: iid}, nil
}

// MarshalDispatchReference marshals a separately AddRef'd IDispatch pointer
// from this apartment. The temporary AddRef is released before Do returns.
func (apartment *NativeAutomationSTA) MarshalDispatchReference(reference *NativeAutomationDispatchReference) (*NativeAutomationMarshaledInterface, error) {
	if apartment == nil { return nil, errors.New("nil source STA") }
	var lease *NativeAutomationMarshaledInterface
	err := apartment.Do(func() error {
		var err error
		if reference == nil { return errors.New("nil IDispatch reference") }
		pointer, err := reference.AddRefPointer()
		if err != nil { return err }
		lease, err = marshalNativeAutomationPointer(pointer, NativeAutomationInterfaceID(nativeCOMIIDDispatch))
		runtime.KeepAlive(reference)
		return err
	})
	if err != nil { return nil, err }
	return lease, nil
}

// MarshalDispatchReference is also available from an MTA source apartment.
func (apartment *NativeAutomationMTA) MarshalDispatchReference(reference *NativeAutomationDispatchReference) (*NativeAutomationMarshaledInterface, error) {
	if apartment == nil { return nil, errors.New("nil source MTA") }
	var lease *NativeAutomationMarshaledInterface
	err := apartment.Do(func() error {
		var err error
		if reference == nil { return errors.New("nil IDispatch reference") }
		pointer, err := reference.AddRefPointer()
		if err != nil { return err }
		lease, err = marshalNativeAutomationPointer(pointer, NativeAutomationInterfaceID(nativeCOMIIDDispatch))
		runtime.KeepAlive(reference)
		return err
	})
	if err != nil { return nil, err }
	return lease, nil
}

// MarshalInterfaceReference transports an arbitrary queried interface IID
// from this STA. The resulting lease records that IID for destination unmarshal.
func (apartment *NativeAutomationSTA) MarshalInterfaceReference(reference *NativeAutomationInterfaceReference) (*NativeAutomationMarshaledInterface, error) {
	if apartment == nil { return nil, errors.New("nil source STA") }
	var lease *NativeAutomationMarshaledInterface
	err := apartment.Do(func() error {
		if reference == nil { return errors.New("nil COM interface reference") }
		iid := reference.IID()
		pointer, err := reference.AddRefPointer()
		if err != nil { return err }
		lease, err = marshalNativeAutomationPointer(pointer, iid)
		runtime.KeepAlive(reference)
		return err
	})
	if err != nil { return nil, err }
	return lease, nil
}

// MarshalInterfaceReference is also available from an MTA source apartment.
func (apartment *NativeAutomationMTA) MarshalInterfaceReference(reference *NativeAutomationInterfaceReference) (*NativeAutomationMarshaledInterface, error) {
	if apartment == nil { return nil, errors.New("nil source MTA") }
	var lease *NativeAutomationMarshaledInterface
	err := apartment.Do(func() error {
		if reference == nil { return errors.New("nil COM interface reference") }
		iid := reference.IID()
		pointer, err := reference.AddRefPointer()
		if err != nil { return err }
		lease, err = marshalNativeAutomationPointer(pointer, iid)
		runtime.KeepAlive(reference)
		return err
	})
	if err != nil { return nil, err }
	return lease, nil
}

// UnmarshalInterfaceReference consumes a marshaled arbitrary-IID lease on this STA.
func (apartment *NativeAutomationSTA) UnmarshalInterfaceReference(lease *NativeAutomationMarshaledInterface) (*NativeAutomationInterfaceReference, error) {
	if apartment == nil { return nil, errors.New("nil destination STA") }
	var reference *NativeAutomationInterfaceReference
	err := apartment.Do(func() error {
		pointer, err := consumeNativeAutomationMarshaledInterface(lease)
		if err != nil { return err }
		if pointer == 0 { return errors.New("unmarshaled COM interface is NULL") }
		vtable := *(*uintptr)(unsafe.Pointer(pointer))
		if vtable == 0 { return cleanupNativeAutomationReferenceAfterFailure(pointer, errors.New("unmarshaled COM interface has NULL vtable")) }
		reference = &NativeAutomationInterfaceReference{pointer:pointer, iid:lease.IID()}
		return nil
	})
	if err != nil { return nil, err }
	return reference, nil
}

// UnmarshalInterfaceReference is also available from an MTA destination apartment.
func (apartment *NativeAutomationMTA) UnmarshalInterfaceReference(lease *NativeAutomationMarshaledInterface) (*NativeAutomationInterfaceReference, error) {
	if apartment == nil { return nil, errors.New("nil destination MTA") }
	var reference *NativeAutomationInterfaceReference
	err := apartment.Do(func() error {
		pointer, err := consumeNativeAutomationMarshaledInterface(lease)
		if err != nil { return err }
		if pointer == 0 { return errors.New("unmarshaled COM interface is NULL") }
		vtable := *(*uintptr)(unsafe.Pointer(pointer))
		if vtable == 0 { return cleanupNativeAutomationReferenceAfterFailure(pointer, errors.New("unmarshaled COM interface has NULL vtable")) }
		reference = &NativeAutomationInterfaceReference{pointer:pointer, iid:lease.IID()}
		return nil
	})
	if err != nil { return nil, err }
	return reference, nil
}

// UnmarshalDispatchReference consumes the lease on the destination apartment.
// CoGetInterfaceAndReleaseStream releases the stream on both success and
// failure. A returned wrapper owns the newly unmarshaled IDispatch reference.
func (apartment *NativeAutomationSTA) UnmarshalDispatchReference(lease *NativeAutomationMarshaledInterface) (*NativeAutomationDispatchReference, error) {
	if apartment == nil { return nil, errors.New("nil destination STA") }
	var reference *NativeAutomationDispatchReference
	err := apartment.Do(func() error {
		if lease == nil || lease.IID() != NativeAutomationInterfaceID(nativeCOMIIDDispatch) { return errors.New("marshaled interface IID is not IID_IDispatch") }
		pointer, err := consumeNativeAutomationMarshaledInterface(lease)
		if err != nil { return err }
		reference, err = AdoptNativeAutomationDispatchReference(pointer)
		if err != nil { return cleanupNativeAutomationReferenceAfterFailure(pointer, fmt.Errorf("adopt unmarshaled IDispatch: %w", err)) }
		return nil
	})
	if err != nil { return nil, err }
	return reference, nil
}

// UnmarshalDispatchReference is also available from an MTA destination apartment.
func (apartment *NativeAutomationMTA) UnmarshalDispatchReference(lease *NativeAutomationMarshaledInterface) (*NativeAutomationDispatchReference, error) {
	if apartment == nil { return nil, errors.New("nil destination MTA") }
	var reference *NativeAutomationDispatchReference
	err := apartment.Do(func() error {
		if lease == nil || lease.IID() != NativeAutomationInterfaceID(nativeCOMIIDDispatch) { return errors.New("marshaled interface IID is not IID_IDispatch") }
		pointer, err := consumeNativeAutomationMarshaledInterface(lease)
		if err != nil { return err }
		reference, err = AdoptNativeAutomationDispatchReference(pointer)
		if err != nil { return cleanupNativeAutomationReferenceAfterFailure(pointer, fmt.Errorf("adopt unmarshaled IDispatch: %w", err)) }
		return nil
	})
	if err != nil { return nil, err }
	return reference, nil
}

func consumeNativeAutomationMarshaledInterface(lease *NativeAutomationMarshaledInterface) (uintptr, error) {
	if lease == nil { return 0, errors.New("nil marshaled COM interface lease") }
	lease.mu.Lock()
	if lease.consumed { lease.mu.Unlock(); return 0, ErrNativeAutomationMarshaledInterfaceConsumed }
	if lease.closing { lease.mu.Unlock(); return 0, errors.New("marshaled COM interface close is in progress") }
	if lease.closed || lease.stream == 0 { lease.mu.Unlock(); return 0, ErrNativeAutomationMarshaledInterfaceClosed }
	stream := lease.stream
	lease.stream = 0
	lease.consumed = true
	lease.mu.Unlock()

	guid := new(nativeCOMGUID)
	*guid = nativeCOMGUID(lease.iid)
	result := new(uintptr)
	var pin runtime.Pinner
	pin.Pin(guid)
	pin.Pin(result)
	defer pin.Unpin()
	hr := nativeCOMUnmarshalCall(stream, uintptr(unsafe.Pointer(guid)), uintptr(unsafe.Pointer(result)))
	runtime.KeepAlive(guid)
	runtime.KeepAlive(result)
	runtime.KeepAlive(lease)
	if int32(uint32(hr)) < 0 {
		err := fmt.Errorf("CoGetInterfaceAndReleaseStream failed: HRESULT %#x", uint32(hr))
		if *result != 0 {
			// COM returned an unexpected owned interface despite failure. Keep
			// the Release obligation retryable if native cleanup itself fails.
			return 0, cleanupNativeAutomationReferenceAfterFailure(*result, err)
		}
		return 0, err
	}
	if *result == 0 { return 0, errors.New("CoGetInterfaceAndReleaseStream succeeded with NULL COM interface") }
	return *result, nil
}

// Close releases marshal data and the stream for an unconsumed lease.
// It must run in the source apartment. Prefer CloseMarshaledInterface so the
// owning executor enforces that apartment affinity.
func (lease *NativeAutomationMarshaledInterface) Close() error {
	if lease == nil { return nil }
	lease.mu.Lock()
	if lease.closed || lease.consumed || lease.stream == 0 {
		lease.closed = true
		lease.mu.Unlock()
		return nil
	}
	if lease.closing {
		lease.mu.Unlock()
		return errors.New("marshaled COM interface close is already in progress")
	}
	lease.closing = true
	stream := lease.stream
	marshalDataReleased := lease.marshalDataReleased
	lease.mu.Unlock()

	if !marshalDataReleased {
		var hr uintptr
		if callErr := runNativeAutomationCallback("CoReleaseMarshalData", func() error {
			hr = nativeCOMReleaseMarshalDataCall(stream)
			return nil
		}); callErr != nil {
			lease.mu.Lock()
			lease.closing = false
			lease.mu.Unlock()
			runtime.KeepAlive(lease)
			return callErr
		}
		if int32(uint32(hr)) < 0 {
			lease.mu.Lock()
			lease.closing = false
			lease.mu.Unlock()
			runtime.KeepAlive(lease)
			return fmt.Errorf("CoReleaseMarshalData failed: HRESULT %#x", uint32(hr))
		}
		lease.mu.Lock()
		lease.marshalDataReleased = true
		lease.mu.Unlock()
	}
	releaseErr := releaseNativeAutomationInterface(stream)
	lease.mu.Lock()
	if releaseErr == nil {
		lease.stream = 0
		lease.closed = true
	}
	lease.closing = false
	lease.mu.Unlock()
	runtime.KeepAlive(lease)
	return releaseErr
}

// Consumed reports whether the one-shot stream has been passed to COM for
// unmarshaling. The stream is considered consumed even when unmarshaling fails.
func (lease *NativeAutomationMarshaledInterface) IID() NativeAutomationInterfaceID {
	if lease == nil { return NativeAutomationInterfaceID{} }
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.iid
}

func (lease *NativeAutomationMarshaledInterface) Consumed() bool {
	if lease == nil { return false }
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.consumed
}

// CloseMarshaledInterface releases an abandoned stream on its source STA.
func (apartment *NativeAutomationSTA) CloseMarshaledInterface(lease *NativeAutomationMarshaledInterface) error {
	if apartment == nil { return errors.New("nil source STA") }
	return apartment.Do(func() error { return lease.Close() })
}

// CloseMarshaledInterface releases an abandoned stream on its source MTA.
func (apartment *NativeAutomationMTA) CloseMarshaledInterface(lease *NativeAutomationMarshaledInterface) error {
	if apartment == nil { return errors.New("nil source MTA") }
	return apartment.Do(func() error { return lease.Close() })
}
