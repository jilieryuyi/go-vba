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
	consumed bool
	closed bool
}

// MarshalDispatchReference marshals a separately AddRef'd IDispatch pointer
// from this apartment. The temporary AddRef is released before Do returns;
// the marshaling stream owns the transport obligation thereafter.
func (apartment *NativeAutomationSTA) MarshalDispatchReference(reference *NativeAutomationDispatchReference) (*NativeAutomationMarshaledInterface, error) {
	if apartment == nil { return nil, errors.New("nil source STA") }
	var lease *NativeAutomationMarshaledInterface
	err := apartment.Do(func() error {
		if reference == nil { return errors.New("nil IDispatch reference") }
		pointer, err := reference.AddRefPointer()
		if err != nil { return err }
		defer func() { _ = releaseNativeAutomationInterface(pointer) }()
		var stream uintptr
		hr := nativeCOMMarshalCall(uintptr(unsafe.Pointer(&nativeCOMIIDDispatch)), pointer, uintptr(unsafe.Pointer(&stream)))
		runtime.KeepAlive(reference)
		if int32(uint32(hr)) < 0 {
			marshalErr := fmt.Errorf("CoMarshalInterThreadInterfaceInStream failed: HRESULT %#x", uint32(hr))
			if stream != 0 {
				marshalErr = errors.Join(marshalErr, releaseNativeAutomationInterface(stream))
			}
			return marshalErr
		}
		if stream == 0 { return errors.New("CoMarshalInterThreadInterfaceInStream succeeded with NULL IStream") }
		lease = &NativeAutomationMarshaledInterface{stream: stream}
		return nil
	})
	if err != nil { return nil, err }
	return lease, nil
}

// MarshalDispatchReference is also available from an MTA source apartment.
func (apartment *NativeAutomationMTA) MarshalDispatchReference(reference *NativeAutomationDispatchReference) (*NativeAutomationMarshaledInterface, error) {
	if apartment == nil { return nil, errors.New("nil source MTA") }
	var lease *NativeAutomationMarshaledInterface
	err := apartment.Do(func() error {
		if reference == nil { return errors.New("nil IDispatch reference") }
		pointer, err := reference.AddRefPointer()
		if err != nil { return err }
		defer func() { _ = releaseNativeAutomationInterface(pointer) }()
		var stream uintptr
		hr := nativeCOMMarshalCall(uintptr(unsafe.Pointer(&nativeCOMIIDDispatch)), pointer, uintptr(unsafe.Pointer(&stream)))
		runtime.KeepAlive(reference)
		if int32(uint32(hr)) < 0 {
			marshalErr := fmt.Errorf("CoMarshalInterThreadInterfaceInStream failed: HRESULT %#x", uint32(hr))
			if stream != 0 { marshalErr = errors.Join(marshalErr, releaseNativeAutomationInterface(stream)) }
			return marshalErr
		}
		if stream == 0 { return errors.New("CoMarshalInterThreadInterfaceInStream succeeded with NULL IStream") }
		lease = &NativeAutomationMarshaledInterface{stream: stream}
		return nil
	})
	if err != nil { return nil, err }
	return lease, nil
}

// UnmarshalDispatchReference consumes the lease on the destination apartment.
// CoGetInterfaceAndReleaseStream releases the stream on both success and
// failure. A returned wrapper owns the newly unmarshaled IDispatch reference.
func (apartment *NativeAutomationSTA) UnmarshalDispatchReference(lease *NativeAutomationMarshaledInterface) (*NativeAutomationDispatchReference, error) {
	if apartment == nil { return nil, errors.New("nil destination STA") }
	var reference *NativeAutomationDispatchReference
	err := apartment.Do(func() error {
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
	if lease.closed || lease.stream == 0 { lease.mu.Unlock(); return 0, ErrNativeAutomationMarshaledInterfaceClosed }
	stream := lease.stream
	lease.stream = 0
	lease.consumed = true
	lease.mu.Unlock()

	var result uintptr
	hr := nativeCOMUnmarshalCall(stream, uintptr(unsafe.Pointer(&nativeCOMIIDDispatch)), uintptr(unsafe.Pointer(&result)))
	runtime.KeepAlive(lease)
	if int32(uint32(hr)) < 0 {
		err := fmt.Errorf("CoGetInterfaceAndReleaseStream failed: HRESULT %#x", uint32(hr))
		if result != 0 { err = errors.Join(err, releaseNativeAutomationInterface(result)) }
		return 0, err
	}
	if result == 0 { return 0, errors.New("CoGetInterfaceAndReleaseStream succeeded with NULL IDispatch") }
	return result, nil
}

// Close releases an unconsumed marshaling stream. Call it from the apartment
// context that owns the stream if the lease is abandoned before unmarshaling.
// After unmarshal, the lease is consumed and Close is a no-op.
func (lease *NativeAutomationMarshaledInterface) Close() error {
	if lease == nil { return nil }
	lease.mu.Lock()
	if lease.closed || lease.consumed || lease.stream == 0 {
		lease.closed = true
		lease.mu.Unlock()
		return nil
	}
	stream := lease.stream
	lease.stream = 0
	lease.closed = true
	lease.mu.Unlock()
	err := releaseNativeAutomationInterface(stream)
	runtime.KeepAlive(lease)
	return err
}

// Consumed reports whether the one-shot stream has been passed to COM for
// unmarshaling. The stream is considered consumed even when unmarshaling fails.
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
