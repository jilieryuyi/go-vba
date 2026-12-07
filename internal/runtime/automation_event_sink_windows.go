//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	nativeCOMSOK = uintptr(0)
	nativeCOMEFail = uintptr(0x80004005)
	nativeCOMENoInterface = uintptr(0x80004002)
	nativeCOMENotImpl = uintptr(0x80004001)
	nativeCOMDispETypeMismatch = uintptr(0x80020005)
	nativeCOMMemCommitReserve = 0x3000
	nativeCOMPageReadWrite = 0x04
	nativeCOMMemRelease = 0x8000
)

var (
	nativeEventKernel32 = syscall.NewLazyDLL("kernel32.dll")
	nativeEventVirtualAlloc = nativeEventKernel32.NewProc("VirtualAlloc")
	nativeEventVirtualFree = nativeEventKernel32.NewProc("VirtualFree")
	nativeEventSOKernel32 = syscall.NewLazyDLL("oleaut32.dll")
	nativeEventSysStringLen = nativeEventSOKernel32.NewProc("SysStringLen")
)

type nativeEventDISPPARAMS struct {
	Args uintptr
	NamedArgs uintptr
	ArgCount uint32
	NamedArgCount uint32
}

type NativeAutomationEventArgument struct {
	VARTYPE AutomationVARTYPE
	Scalar [16]byte
	String AutomationBSTR
}

type NativeAutomationEventCall struct {
	DISPID int32
	LCID uint32
	Flags uint16
	Arguments []NativeAutomationEventArgument
}

type NativeAutomationEventHandler func(NativeAutomationEventCall) error

type NativeAutomationEventSink struct {
	mu sync.Mutex
	pointer uintptr
	closed bool
	handler NativeAutomationEventHandler
}

type nativeAutomationEventSinkState struct {
	pointer uintptr
	vtable uintptr
	refs atomic.Uint32
	handler NativeAutomationEventHandler
	outgoingIID nativeCOMGUID
}

var nativeAutomationEventSinks = struct {
	sync.RWMutex
	items map[uintptr]*nativeAutomationEventSinkState
}{items: make(map[uintptr]*nativeAutomationEventSinkState)}

func nativeEventAlloc(size uintptr) (uintptr, error) {
	pointer, _, callErr := nativeEventVirtualAlloc.Call(0, size, nativeCOMMemCommitReserve, nativeCOMPageReadWrite)
	if pointer == 0 {
		if callErr != syscall.Errno(0) { return 0, fmt.Errorf("VirtualAlloc: %w", callErr) }
		return 0, errors.New("VirtualAlloc returned NULL")
	}
	return pointer, nil
}

func nativeEventFree(pointer uintptr) error {
	if pointer == 0 { return nil }
	result, _, callErr := nativeEventVirtualFree.Call(pointer, 0, nativeCOMMemRelease)
	if result == 0 {
		if callErr != syscall.Errno(0) { return fmt.Errorf("VirtualFree: %w", callErr) }
		return errors.New("VirtualFree failed")
	}
	return nil
}

func nativeEventState(this uintptr) *nativeAutomationEventSinkState {
	nativeAutomationEventSinks.RLock()
	state := nativeAutomationEventSinks.items[this]
	nativeAutomationEventSinks.RUnlock()
	return state
}

func nativeEventQueryInterface(this, iidPointer, resultPointer uintptr) uintptr {
	if resultPointer == 0 { return nativeCOMEFail }
	*(*uintptr)(unsafe.Pointer(resultPointer)) = 0
	state := nativeEventState(this)
	if state == nil || iidPointer == 0 { return nativeCOMENoInterface }
	iid := *(*nativeCOMGUID)(unsafe.Pointer(iidPointer))
	if iid != nativeCOMIIDUnknown && iid != nativeCOMIIDDispatch && (state.outgoingIID == (nativeCOMGUID{}) || iid != state.outgoingIID) { return nativeCOMENoInterface }
	*(*uintptr)(unsafe.Pointer(resultPointer)) = this
	return nativeEventAddRef(this)
}

func nativeEventAddRef(this uintptr) uintptr {
	state := nativeEventState(this)
	if state == nil { return 0 }
	return uintptr(state.refs.Add(1))
}

func nativeEventRelease(this uintptr) uintptr {
	state := nativeEventState(this)
	if state == nil { return 0 }
	remaining := state.refs.Add(^uint32(0))
	if remaining != 0 { return uintptr(remaining) }
	nativeAutomationEventSinks.Lock()
	delete(nativeAutomationEventSinks.items, this)
	nativeAutomationEventSinks.Unlock()
	_ = nativeEventFree(state.vtable)
	_ = nativeEventFree(state.pointer)
	return 0
}

func nativeEventGetTypeInfoCount(this, count uintptr) uintptr {
	if count == 0 { return nativeCOMEFail }
	*(*uint32)(unsafe.Pointer(count)) = 0
	return nativeCOMSOK
}

func nativeEventGetTypeInfo(this, index, lcid, result uintptr) uintptr {
	if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
	return nativeCOMENotImpl
}

func nativeEventGetIDsOfNames(this, iid, names, count, lcid, dispids uintptr) uintptr {
	return nativeCOMENotImpl
}

func copyNativeAutomationEventArgument(pointer uintptr) (NativeAutomationEventArgument, error) {
	var result NativeAutomationEventArgument
	if pointer == 0 { return result, errors.New("NULL event VARIANTARG") }
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(pointer)), 24)
	result.VARTYPE = AutomationVARTYPE(binary.LittleEndian.Uint16(bytes[:2]))
	switch result.VARTYPE {
	case AutomationVTEmpty, AutomationVTNull, AutomationVTI1, AutomationVTUI1,
		AutomationVTI2, AutomationVTUI2, AutomationVTI4, AutomationVTUI4,
		AutomationVTI8, AutomationVTUI8, AutomationVTR4, AutomationVTR8,
		AutomationVTBool, AutomationVTError, AutomationVTDate, AutomationVTCurrency:
		copy(result.Scalar[:], bytes[8:24])
	case AutomationVTDecimal:
		// DECIMAL overlays the full VARIANT, including the leading reserved
		// and scale/sign fields; it does not use the ordinary union offset.
		copy(result.Scalar[:], bytes[:16])
	case AutomationVTBSTR:
		bstr := uintptr(binary.LittleEndian.Uint64(bytes[8:16]))
		if bstr != 0 {
			length, _, _ := nativeEventSysStringLen.Call(bstr)
			if length > uintptr(^uint(0)>>1) { return result, errors.New("event BSTR exceeds Go int limit") }
			units := make([]uint16, int(length))
			if length != 0 { copy(units, unsafe.Slice((*uint16)(unsafe.Pointer(bstr)), int(length))) }
			result.String = AutomationBSTR{Units: units}
		}
	default:
		return result, fmt.Errorf("event argument VARTYPE %#x is not yet supported for safe snapshotting", result.VARTYPE)
	}
	return result, nil
}

func nativeEventInvoke(this, dispid, iid, lcid, flags, params, result, exception, argErr uintptr) (hr uintptr) {
	defer func() {
		if recover() != nil { hr = nativeCOMEFail }
	}()
	state := nativeEventState(this)
	if state == nil || state.handler == nil { return nativeCOMEFail }
	if iid != 0 {
		requested := *(*nativeCOMGUID)(unsafe.Pointer(iid))
		if requested != (nativeCOMGUID{}) { return nativeCOMENoInterface }
	}
	var call NativeAutomationEventCall
	call.DISPID = int32(dispid)
	call.LCID = uint32(lcid)
	call.Flags = uint16(flags)
	if params != 0 {
		layout := (*nativeEventDISPPARAMS)(unsafe.Pointer(params))
		if layout.ArgCount > 1<<20 { return nativeCOMEFail }
		call.Arguments = make([]NativeAutomationEventArgument, int(layout.ArgCount))
		for i := uint32(0); i < layout.ArgCount; i++ {
			// COM stores rgvarg in reverse formal-parameter order.
			offset := uintptr(layout.ArgCount-1-i) * unsafe.Sizeof(nativeVARIANTARGLayout{})
			argument, err := copyNativeAutomationEventArgument(layout.Args+offset)
			if err != nil { return nativeCOMDispETypeMismatch }
			call.Arguments[i] = argument
		}
	}
	if err := state.handler(call); err != nil { return nativeCOMEFail }
	runtime.KeepAlive(state)
	return nativeCOMSOK
}

var (
	nativeEventQueryInterfaceCallback = syscall.NewCallback(nativeEventQueryInterface)
	nativeEventAddRefCallback = syscall.NewCallback(nativeEventAddRef)
	nativeEventReleaseCallback = syscall.NewCallback(nativeEventRelease)
	nativeEventGetTypeInfoCountCallback = syscall.NewCallback(nativeEventGetTypeInfoCount)
	nativeEventGetTypeInfoCallback = syscall.NewCallback(nativeEventGetTypeInfo)
	nativeEventGetIDsOfNamesCallback = syscall.NewCallback(nativeEventGetIDsOfNames)
	nativeEventInvokeCallback = syscall.NewCallback(nativeEventInvoke)
)

// NewNativeAutomationEventSink creates an IUnknown/IDispatch-compatible sink.
// Its COM object and vtable live in VirtualAlloc memory, never in the Go heap.
// The handler is called synchronously on the COM caller's thread; use an STA
// executor callback to enter the VBA runtime without blocking unrelated locks.
func NewNativeAutomationEventSink(handler NativeAutomationEventHandler) (*NativeAutomationEventSink, error) {
	return newNativeAutomationEventSink(nativeCOMGUID{}, handler)
}

// NewNativeAutomationEventSinkForInterface creates a sink that also answers
// QueryInterface for the outgoing dispinterface IID requested by the source
// connection point. Pass the same IID used by FindConnectionPoint.
func NewNativeAutomationEventSinkForInterface(outgoingIID NativeAutomationInterfaceID, handler NativeAutomationEventHandler) (*NativeAutomationEventSink, error) {
	return newNativeAutomationEventSink(nativeCOMGUID(outgoingIID), handler)
}

func newNativeAutomationEventSink(outgoingIID nativeCOMGUID, handler NativeAutomationEventHandler) (*NativeAutomationEventSink, error) {
	if handler == nil { return nil, errors.New("nil COM event handler") }
	if outgoingIID == nativeCOMIIDUnknown || outgoingIID == nativeCOMIIDDispatch { return nil, errors.New("outgoing event IID must be a custom interface IID") }
	object, err := nativeEventAlloc(24)
	if err != nil { return nil, err }
	vtable, err := nativeEventAlloc(7 * unsafe.Sizeof(uintptr(0)))
	if err != nil { _ = nativeEventFree(object); return nil, err }
	slots := unsafe.Slice((*uintptr)(unsafe.Pointer(vtable)), 7)
	slots[0] = nativeEventQueryInterfaceCallback
	slots[1] = nativeEventAddRefCallback
	slots[2] = nativeEventReleaseCallback
	slots[3] = nativeEventGetTypeInfoCountCallback
	slots[4] = nativeEventGetTypeInfoCallback
	slots[5] = nativeEventGetIDsOfNamesCallback
	slots[6] = nativeEventInvokeCallback
	*(*uintptr)(unsafe.Pointer(object)) = vtable
	state := &nativeAutomationEventSinkState{pointer: object, vtable: vtable, handler: handler, outgoingIID: outgoingIID}
	state.refs.Store(1)
	nativeAutomationEventSinks.Lock()
	nativeAutomationEventSinks.items[object] = state
	nativeAutomationEventSinks.Unlock()
	return &NativeAutomationEventSink{pointer: object, handler: handler}, nil
}

// Pointer returns the native IDispatch pointer for synchronous Advise use.
func (sink *NativeAutomationEventSink) Pointer() uintptr {
	if sink == nil { return 0 }
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.closed { return 0 }
	return sink.pointer
}

// SupportsOutgoingInterface reports whether this sink accepts the given
// connection-point outgoing IID in QueryInterface.
func (sink *NativeAutomationEventSink) SupportsOutgoingInterface(iid NativeAutomationInterfaceID) bool {
	if sink == nil { return false }
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.closed || sink.pointer == 0 { return false }
	state := nativeEventState(sink.pointer)
	return state != nil && state.outgoingIID == nativeCOMGUID(iid)
}

// AddRefPointer pins the native sink across an apartment handoff or Advise call.
// The caller must balance the returned pointer with ReleasePointer.
func (sink *NativeAutomationEventSink) AddRefPointer() (uintptr, error) {
	if sink == nil { return 0, errors.New("nil COM event sink") }
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.closed || sink.pointer == 0 { return 0, errors.New("COM event sink is closed") }
	if nativeEventAddRef(sink.pointer) == 0 { return 0, errors.New("COM event sink AddRef failed") }
	return sink.pointer, nil
}

// ReleasePointer releases a temporary reference returned by AddRefPointer.
func (sink *NativeAutomationEventSink) ReleasePointer(pointer uintptr) {
	if pointer == 0 { return }
	nativeEventRelease(pointer)
	runtime.KeepAlive(sink)
}

// Close releases the sink's initial COM reference. An active connection point
// subscription holds its own AddRef until Unadvise succeeds.
func (sink *NativeAutomationEventSink) Close() error {
	if sink == nil { return nil }
	sink.mu.Lock()
	if sink.closed { sink.mu.Unlock(); return nil }
	pointer := sink.pointer
	sink.closed = true
	sink.pointer = 0
	sink.mu.Unlock()
	nativeEventRelease(pointer)
	runtime.KeepAlive(sink)
	return nil
}
