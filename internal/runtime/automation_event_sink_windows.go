//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	nativeCOMSOK = uintptr(0)
	nativeCOMEFail = uintptr(0x80004005)
	nativeCOMENoInterface = uintptr(0x80004002)
	nativeCOMENotImpl = uintptr(0x80004001)
	nativeCOMEInvalidArg = uintptr(0x80070057)
	nativeCOMDispETypeMismatch = uintptr(0x80020005)
	nativeCOMDispEUnknownName = uintptr(0x80020006)
	nativeCOMDispEParamNotFound = uintptr(0x80020004)
	nativeCOMMemCommitReserve = 0x3000
	nativeCOMPageReadWrite = 0x04
	nativeCOMMemRelease = 0x8000
	nativeCOMEOutOfMemory = uintptr(0x8007000E)
)

// nativeEventScode reinterprets a COM error constant as the signed 32-bit
// value stored in EXCEPINFO.SCODE.
func nativeEventScode(code uintptr) int32 { return int32(uint32(code)) }

var (
	nativeEventKernel32 = syscall.NewLazyDLL("kernel32.dll")
	nativeEventVirtualAlloc = nativeEventKernel32.NewProc("VirtualAlloc")
	nativeEventVirtualFree = nativeEventKernel32.NewProc("VirtualFree")
	nativeEventSOKernel32 = syscall.NewLazyDLL("oleaut32.dll")
	nativeEventSysStringLen = nativeEventSOKernel32.NewProc("SysStringLen")
	nativeEventSysFreeString = nativeEventSOKernel32.NewProc("SysFreeString")
	nativeEventSysAllocStringLen = nativeEventSOKernel32.NewProc("SysAllocStringLen")
	nativeEventSysReAllocStringLen = nativeEventSOKernel32.NewProc("SysReAllocStringLen")
)

type nativeEventEXCEPINFO struct {
	WCode uint16
	Reserved uint16
	Source unsafe.Pointer
	Description unsafe.Pointer
	HelpFile unsafe.Pointer
	HelpContext uint32
	ReservedPointer uintptr
	DeferredFillIn uintptr
	Scode int32
}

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
	Decimal string
	Value Variant
	ByReference bool
	Reference DispatchReference
}

type NativeAutomationEventCall struct {
	DISPID int32
	LCID uint32
	Flags uint16
	NamedArgumentDispIDs []int32
	Arguments []NativeAutomationEventArgument
}

// NativeAutomationEventParameter carries typelib-derived metadata for one
// outgoing event parameter. Direction uses typelib's "in", "out", or "inout".
type NativeAutomationEventParameter struct {
	Name string
	DISPID int32
	Direction string
	// ByReference preserves the type library's ByRef contract independently of COM [in]/[out] flags.
	ByReference bool
	Optional bool
	ParameterType string
	HasDefault bool
	Default Variant
}

func normalizeNativeAutomationEventParameterDirection(direction string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(direction))
	switch normalized {
	case "", "in", "out", "inout":
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported direction %q", direction)
	}
}

// AutomationArguments adapts the native Invoke snapshot to the runtime's
// metadata-aware event contract. References remain borrowed and usable only
// until the native Invoke handler returns.
func (call NativeAutomationEventCall) AutomationArguments(parameters []NativeAutomationEventParameter) (mapped []AutomationEventArgument, returnErr error) {
	// By-value arguments acquire independent COM references. If a later
	// parameter fails validation, release every clone already acquired before
	// returning so a malformed event cannot leak earlier arguments.
	var ownedClones []Variant
	completed := false
	defer func() {
		if completed { return }
		var cleanupErr error
		for i := len(ownedClones)-1; i >= 0; i-- {
			cleanupErr = errors.Join(cleanupErr, CloseAutomationVariantObjects(ownedClones[i]))
		}
		returnErr = errors.Join(returnErr, cleanupErr)
	}()
	// This adapter is also public and may be called without constructing a
	// NativeAutomationEventSink first. Validate and canonicalize its own
	// metadata snapshot instead of relying on constructor-only validation.
	normalizedParameters := append([]NativeAutomationEventParameter(nil), parameters...)
	defaults := make([]Variant, len(normalizedParameters))
	for i := range normalizedParameters {
		parameter := &normalizedParameters[i]
		direction, err := normalizeNativeAutomationEventParameterDirection(parameter.Direction)
		if err != nil {
			return nil, fmt.Errorf("event DISPID %d parameter %q: %w", call.DISPID, parameter.Name, err)
		}
		parameter.Direction = direction
		if !parameter.HasDefault {
			continue
		}
		if variantContainsObjectReference(parameter.Default) {
			return nil, fmt.Errorf("event DISPID %d parameter %q has an unsupported object-reference default", call.DISPID, parameter.Name)
		}
		defaults[i] = parameter.Default.Clone()
	}
	parameters = normalizedParameters
	if len(call.Arguments) > len(parameters) {
		return nil, fmt.Errorf("event DISPID %d supplied %d arguments, metadata declares %d", call.DISPID, len(call.Arguments), len(parameters))
	}
	if len(call.NamedArgumentDispIDs) > len(call.Arguments) {
		return nil, fmt.Errorf("event DISPID %d has %d named DISPIDs for %d arguments", call.DISPID, len(call.NamedArgumentDispIDs), len(call.Arguments))
	}
	// ITypeInfo::GetIDsOfNames assigns parameter DISPIDs by formal
	// argument ordinal: first parameter is 0, second is 1, and so on. Metadata
	// that leaves DISPIDs at the zero value is therefore still unambiguous for
	// positional mapping; a duplicate only becomes a problem when a caller
	// supplies that DISPID as a named argument.
	parameterIndexes := make(map[int32]int, len(parameters))
	ambiguous := make(map[int32]struct{}, len(parameters))
	for index, parameter := range parameters {
		if _, exists := parameterIndexes[parameter.DISPID]; exists {
			ambiguous[parameter.DISPID] = struct{}{}
			continue
		}
		parameterIndexes[parameter.DISPID] = index
	}
	assigned := make([]int, len(parameters))
	for i := range assigned { assigned[i] = -1 }
	for argumentIndex, dispid := range call.NamedArgumentDispIDs {
		if _, exists := ambiguous[dispid]; exists {
			return nil, fmt.Errorf("event DISPID %d metadata assigns parameter DISPID %d to more than one parameter, so it cannot be used as a named argument", call.DISPID, dispid)
		}
		parameterIndex, exists := parameterIndexes[dispid]
		if !exists {
			return nil, fmt.Errorf("event DISPID %d supplied unknown named parameter DISPID %d", call.DISPID, dispid)
		}
		if assigned[parameterIndex] >= 0 {
			return nil, fmt.Errorf("event DISPID %d supplied parameter %q more than once", call.DISPID, parameters[parameterIndex].Name)
		}
		assigned[parameterIndex] = argumentIndex
	}
	positionalIndex := len(call.NamedArgumentDispIDs)
	for parameterIndex := range parameters {
		if assigned[parameterIndex] >= 0 { continue }
		if positionalIndex < len(call.Arguments) {
			assigned[parameterIndex] = positionalIndex
			positionalIndex++
		}
	}
	if positionalIndex != len(call.Arguments) {
		return nil, fmt.Errorf("event DISPID %d has %d unassigned positional arguments", call.DISPID, len(call.Arguments)-positionalIndex)
	}
	result := make([]AutomationEventArgument, len(parameters))
	for i, metadata := range parameters {
		direction := metadata.Direction
		if direction == "" { direction = "in" }
		argumentIndex := assigned[i]
		if argumentIndex >= 0 {
			argument := call.Arguments[argumentIndex]
			// Automation represents an omitted optional argument in an
			// otherwise-present argument list as VT_ERROR/DISP_E_PARAMNOTFOUND.
			// Normalize it to VBA's Missing sentinel just like a trailing
			// argument omitted from DISPPARAMS entirely.
			if argument.VARTYPE == AutomationVTError &&
				int32(binary.LittleEndian.Uint32(argument.Scalar[:4])) == nativeEventScode(nativeCOMDispEParamNotFound) {
				if !metadata.Optional {
					return nil, fmt.Errorf("event DISPID %d marked required parameter %q as missing", call.DISPID, metadata.Name)
				}
				value := Missing()
				missing := true
				if metadata.HasDefault {
					value = defaults[i].Clone()
					missing = false
				}
				result[i] = AutomationEventArgument{
					Name: metadata.Name,
					Value: value,
					Missing: missing,
					Direction: direction,
					Optional: true,
					ParameterType: metadata.ParameterType,
					HasDefault: metadata.HasDefault,
					Default: defaults[i].Clone(),
				}
				continue
			}
			if metadata.ByReference && !argument.ByReference {
				return nil, fmt.Errorf("event DISPID %d parameter %q requires a ByRef VARIANTARG", call.DISPID, metadata.Name)
			}
			if metadata.Direction == "" && argument.ByReference { direction = "inout" }
			argumentValue := argument.Value
			if !argument.ByReference {
				// A by-value event argument must own its object references:
				// the callback snapshot borrows them from the native VARIANTARG,
				// which becomes invalid as soon as Invoke returns.
				owned, err := CloneOwnedObjectReferences(argument.Value)
				if err != nil { return nil, fmt.Errorf("event DISPID %d by-value argument %q: %w", call.DISPID, metadata.Name, err) }
				ownedClones = append(ownedClones, owned)
				argumentValue = owned
			}
			result[i] = AutomationEventArgument{
				Name: metadata.Name,
				Value: argumentValue,
				ByReference: argument.ByReference,
				Direction: direction,
				Optional: metadata.Optional,
				ParameterType: metadata.ParameterType,
				HasDefault: metadata.HasDefault,
				Default: defaults[i].Clone(),
				Reference: argument.Reference,
			}
			continue
		}
		if !metadata.Optional {
			return nil, fmt.Errorf("event DISPID %d omitted required parameter %q at index %d", call.DISPID, metadata.Name, i)
		}
		value := Missing()
		missing := true
		if metadata.HasDefault {
			value = defaults[i].Clone()
			missing = false
		}
		result[i] = AutomationEventArgument{
			Name: metadata.Name,
			Value: value,
			Missing: missing,
			Direction: direction,
			Optional: true,
			ParameterType: metadata.ParameterType,
			HasDefault: metadata.HasDefault,
			Default: defaults[i].Clone(),
		}
	}
	completed = true // ownership of by-value clones transfers to the returned arguments
	return result, nil
}

// NativeAutomationEventMember describes one outgoing dispinterface member.
// Member and parameter DISPIDs are kept together so the same metadata can drive
// name lookup and conversion into the VBA event argument frame.
type NativeAutomationEventMember struct {
	Name string
	DISPID int32
	Parameters []NativeAutomationEventParameter
}

// Arguments maps a native Invoke call to this event's declared VBA argument
// order, applying named arguments, optional defaults and ByRef lifetimes.
func (member NativeAutomationEventMember) Arguments(call NativeAutomationEventCall) ([]AutomationEventArgument, error) {
	if call.DISPID != member.DISPID {
		return nil, fmt.Errorf("event metadata DISPID %d does not match Invoke DISPID %d", member.DISPID, call.DISPID)
	}
	return call.AutomationArguments(member.Parameters)
}

type NativeAutomationEventHandler func(NativeAutomationEventCall) error

type NativeAutomationEventSink struct {
	mu sync.Mutex
	pointer uintptr
	closed bool
	closing bool
	activeReleases int
	outstandingReferences int
	pendingReleases []uintptr
	handler NativeAutomationEventHandler
}

// NativeAutomationEventSinkLease represents one specific temporary COM reference.
// Unlike a raw interface pointer, each lease has its own identity, so a duplicate
// Release cannot accidentally consume a different outstanding AddRef.
type NativeAutomationEventSinkLease struct {
	mu sync.Mutex
	sink *NativeAutomationEventSink
	pointer uintptr
	released bool
}

type nativeAutomationEventSinkState struct {
	freeMu sync.Mutex
	vtableFreed bool
	objectFreed bool
	pointer uintptr
	objectStorage unsafe.Pointer
	apartment *NativeAutomationSTA
	vtable uintptr
	vtableStorage unsafe.Pointer
	refs atomic.Uint32
	handler NativeAutomationEventHandler
	outgoingIID nativeCOMGUID
	nameIDs map[string]int32
	members map[int32]NativeAutomationEventMember
	parameterNameIDs map[int32]map[string]int32
}

var nativeAutomationEventSinks = struct {
	sync.RWMutex
	items map[uintptr]*nativeAutomationEventSinkState
}{items: make(map[uintptr]*nativeAutomationEventSinkState)}


// NativeAutomationEventSinkAllocationCleanupError retains native allocations
// when construction fails and VirtualFree cannot complete. RetryCleanup may be
// called after the original allocation failure without repeating allocation.
type NativeAutomationEventSinkAllocationCleanupError struct {
	Cause error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationEventSinkAllocationCleanupError) Error() string {
	if err == nil { return "<nil>" }
	return fmt.Sprintf("%v (event sink allocation cleanup remains pending)", err.Cause)
}
func (err *NativeAutomationEventSinkAllocationCleanupError) Unwrap() error {
	if err == nil { return nil }
	return err.Cause
}
func (err *NativeAutomationEventSinkAllocationCleanupError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil { return nil }
	return err.Cleanup.Close()
}

func cleanupNativeAutomationEventSinkAllocations(objectStorage, vtableStorage unsafe.Pointer, cause error) error {
	var cleanup AutomationResourceScope
	var retainErr error
	// The object contains a pointer to its vtable. Model that dependency
	// explicitly: the object allocation may be freed only after the vtable
	// allocation has been released successfully. A failed vtable free must
	// leave the object pending for the next cleanup attempt.
	var vtableResource *AutomationResource
	if vtableStorage != nil {
		var err error
		vtableResource, err = cleanup.Own(func() error { return nativeEventFreeCall(vtableStorage) })
		if err != nil {
			retainErr = errors.Join(retainErr, err)
		}
	}
	if objectStorage != nil {
		var err error
		if vtableResource != nil {
			_, err = cleanup.OwnAfter(
				func() error { return nativeEventFreeCall(objectStorage) },
				vtableResource,
			)
		} else {
			_, err = cleanup.Own(func() error { return nativeEventFreeCall(objectStorage) })
		}
		if err != nil {
			retainErr = errors.Join(retainErr, err)
		}
	}
	cleanupErr := cleanup.Close()
	if joined := errors.Join(retainErr, cleanupErr); joined != nil {
		return &NativeAutomationEventSinkAllocationCleanupError{
			Cause: errors.Join(cause, joined), Cleanup: &cleanup,
		}
	}
	return cause
}

func nativeEventAlloc(size uintptr) (unsafe.Pointer, error) {
	address, _, callErr := nativeEventVirtualAlloc.Call(0, size, nativeCOMMemCommitReserve, nativeCOMPageReadWrite)
	if address == 0 {
		if callErr != syscall.Errno(0) { return nil, fmt.Errorf("VirtualAlloc: %w", callErr) }
		return nil, errors.New("VirtualAlloc returned NULL")
	}
	// Keep the VirtualAlloc result typed for Go-side memory access.
	return unsafe.Pointer(address), nil
}

func nativeEventFree(pointer unsafe.Pointer) error {
	if pointer == nil { return nil }
	result, _, callErr := nativeEventVirtualFree.Call(uintptr(pointer), 0, nativeCOMMemRelease)
	if result == 0 {
		if callErr != syscall.Errno(0) { return fmt.Errorf("VirtualFree: %w", callErr) }
		return errors.New("VirtualFree failed")
	}
	return nil
}

var nativeEventFreeCall = nativeEventFree

// Keep allocation injectable so partial-construction cleanup can be tested
// without depending on operating-system allocation failures.
var nativeEventAllocCall = nativeEventAlloc

func nativeEventState(this uintptr) *nativeAutomationEventSinkState {
	nativeAutomationEventSinks.RLock()
	state := nativeAutomationEventSinks.items[this]
	nativeAutomationEventSinks.RUnlock()
	return state
}

// nativeEventAcquireState pins the sink while a COM entry point is using its
// Go metadata or invoking user code. The temporary reference prevents a
// concurrent final Release from unregistering and freeing the native object.
func nativeEventAcquireState(this uintptr) *nativeAutomationEventSinkState {
	nativeAutomationEventSinks.Lock()
	state := nativeAutomationEventSinks.items[this]
	if state == nil {
		nativeAutomationEventSinks.Unlock()
		return nil
	}
	currentRefs := state.refs.Load()
	if currentRefs == 0 || currentRefs == ^uint32(0) {
		nativeAutomationEventSinks.Unlock()
		return nil
	}
	state.refs.Add(1)
	nativeAutomationEventSinks.Unlock()
	return state
}

func nativeEventQueryInterface(this, iidPointer, resultPointer uintptr) uintptr {
	var hr uintptr
	if err := runNativeAutomationCallback("IDispatch::QueryInterface", func() error {
		hr = nativeEventQueryInterfaceCore(this, iidPointer, resultPointer)
		return nil
	}); err != nil {
		return nativeCOMEFail
	}
	return hr
}

func nativeEventQueryInterfaceCore(this, iidPointer, resultPointer uintptr) uintptr {
	if resultPointer == 0 { return nativeCOMEFail }
	*(*uintptr)(unsafe.Pointer(resultPointer)) = 0
	if iidPointer == 0 { return nativeCOMENoInterface }
	iid := *(*nativeCOMGUID)(unsafe.Pointer(iidPointer))
	// QueryInterface must acquire the returned reference in the same critical
	// section as registry lookup. Otherwise a final Release can remove and free
	// the object between the lookup and AddRef, yielding S_OK without ownership.
	nativeAutomationEventSinks.Lock()
	defer nativeAutomationEventSinks.Unlock()
	state := nativeAutomationEventSinks.items[this]
	if state == nil {
		return nativeCOMENoInterface
	}
	if iid != nativeCOMIIDUnknown && iid != nativeCOMIIDDispatch && (state.outgoingIID == (nativeCOMGUID{}) || iid != state.outgoingIID) {
		return nativeCOMENoInterface
	}
	currentRefs := state.refs.Load()
	// A zero-reference identity is already disconnected from COM even if
	// its allocations remain registered for a later VirtualFree retry.
	if currentRefs == 0 {
		return nativeCOMENoInterface
	}
	if currentRefs == ^uint32(0) {
		return nativeCOMEFail
	}
	state.refs.Add(1)
	*(*uintptr)(unsafe.Pointer(resultPointer)) = this
	return nativeCOMSOK
}

// AddRef and Release must change the reference count while holding the
// registry lock. Looking up the state and changing its atomic counter in
// separate critical sections permits a final Release to free the native
// object while a concurrent AddRef is still acquiring it.
func nativeEventAddRef(this uintptr) uintptr {
	var count uintptr
	if err := runNativeAutomationCallback("IUnknown::AddRef (event sink)", func() error {
		count = nativeEventAddRefCore(this)
		return nil
	}); err != nil {
		return 0
	}
	return count
}

func nativeEventAddRefCore(this uintptr) uintptr {
	nativeAutomationEventSinks.Lock()
	defer nativeAutomationEventSinks.Unlock()
	state := nativeAutomationEventSinks.items[this]
	if state == nil {
		return 0
	}
	currentRefs := state.refs.Load()
	if currentRefs == 0 || currentRefs == ^uint32(0) {
		return 0
	}
	count := state.refs.Add(1)
	return uintptr(count)
}

func nativeEventRelease(this uintptr) uintptr {
	var count uintptr
	if err := runNativeAutomationCallback("IUnknown::Release (event sink)", func() error {
		var err error
		count, err = nativeEventReleaseCore(this)
		return err
	}); err != nil {
		return 0
	}
	return count
}

// nativeEventReleaseChecked preserves callback panic/error information for
// ownership boundaries that must be retryable. The COM vtable wrapper keeps
// the ABI-compatible zero return on failure; Go owners must not discard it.
// nativeEventSinkOwnerReleaseCall is the checked release boundary used by
// the Go-owned initial reference. Keeping it injectable permits deterministic
// tests of the retry path without corrupting the COM registry.
var nativeEventSinkOwnerReleaseCall = nativeEventReleaseChecked

// nativeEventSinkTemporaryReleaseCall is the checked boundary for temporary
// AddRefPointer leases. It is injectable for deterministic retry tests.
var nativeEventSinkTemporaryReleaseCall = nativeEventReleaseChecked

func nativeEventReleaseChecked(this uintptr) (count uintptr, err error) {
	err = runNativeAutomationCallback("IUnknown::Release (event sink)", func() error {
		var releaseErr error
		count, releaseErr = nativeEventReleaseCore(this)
		return releaseErr
	})
	return count, err
}

func nativeEventReleaseCore(this uintptr) (uintptr, error) {
	nativeAutomationEventSinks.Lock()
	state := nativeAutomationEventSinks.items[this]
	if state == nil {
		nativeAutomationEventSinks.Unlock()
		return 0, nil
	}
	count := state.refs.Load()
	if count > 1 {
		remaining := state.refs.Add(^uint32(0))
		nativeAutomationEventSinks.Unlock()
		return uintptr(remaining), nil
	}
	if count == 1 {
		state.refs.Store(0)
	}
	// A zero reference count means the COM identity is dead. Keep its state
	// registered until both VirtualFree calls succeed so the Go owner can
	// retry a partial final-release cleanup without double-freeing memory.
	nativeAutomationEventSinks.Unlock()
	if err := nativeEventFreeSinkState(state); err != nil {
		return 0, err
	}
	return 0, nil
}

// RetryNativeAutomationEventSinkCleanup retries final native allocations whose
// last COM Release was performed by a callback pin after the Go owner had
// already closed. Such callbacks cannot return a retryable error to the owner;
// their zero-reference state remains registered until both VirtualFree calls
// complete, making it discoverable here.
func RetryNativeAutomationEventSinkCleanup() error {
	nativeAutomationEventSinks.RLock()
	pending := make([]*nativeAutomationEventSinkState, 0)
	for _, state := range nativeAutomationEventSinks.items {
		if state != nil && state.refs.Load() == 0 {
			pending = append(pending, state)
		}
	}
	nativeAutomationEventSinks.RUnlock()

	var result error
	for _, state := range pending {
		if err := nativeEventFreeSinkState(state); err != nil {
			result = errors.Join(result, fmt.Errorf("retry final event sink cleanup %#x: %w", state.pointer, err))
		}
	}
	return result
}

func nativeEventFreeSinkState(state *nativeAutomationEventSinkState) error {
	if state == nil {
		return nil
	}
	// Concurrent retry callers must not queue behind an active native free.
	// The active pass owns both allocations and publishes the final registry
	// removal; an overlapping caller must not start a second free epoch.
	if !state.freeMu.TryLock() {
		return nil
	}
	defer state.freeMu.Unlock()
	// Retry callers snapshot the registry before taking freeMu. A concurrent
	// retry may therefore arrive here with a stale state pointer after the
	// winning pass has already freed both allocations and unregistered it.
	// Revalidate identity under the per-state gate before invoking native free.
	nativeAutomationEventSinks.RLock()
	registered := nativeAutomationEventSinks.items[state.pointer] == state
	nativeAutomationEventSinks.RUnlock()
	if !registered {
		return nil
	}
	if !state.vtableFreed {
		if err := nativeEventFreeCall(state.vtableStorage); err != nil {
			return fmt.Errorf("free event sink vtable: %w", err)
		}
		state.vtableFreed = true
		state.vtableStorage = nil
	}
	if !state.objectFreed {
		if err := nativeEventFreeCall(state.objectStorage); err != nil {
			return fmt.Errorf("free event sink object: %w", err)
		}
		state.objectFreed = true
		state.objectStorage = nil
	}
	nativeAutomationEventSinks.Lock()
	if nativeAutomationEventSinks.items[state.pointer] == state {
		delete(nativeAutomationEventSinks.items, state.pointer)
	}
	nativeAutomationEventSinks.Unlock()
	return nil
}

func nativeEventGetTypeInfoCount(this, count uintptr) uintptr {
	var hr uintptr
	if err := runNativeAutomationCallback("IDispatch::GetTypeInfoCount", func() error {
		hr = nativeEventGetTypeInfoCountCore(this, count)
		return nil
	}); err != nil {
		return nativeCOMEFail
	}
	return hr
}

func nativeEventGetTypeInfoCountCore(this, count uintptr) uintptr {
	if count == 0 { return nativeCOMEFail }
	*(*uint32)(unsafe.Pointer(count)) = 0
	return nativeCOMSOK
}

func nativeEventGetTypeInfo(this, index, lcid, result uintptr) uintptr {
	var hr uintptr
	if err := runNativeAutomationCallback("IDispatch::GetTypeInfo", func() error {
		hr = nativeEventGetTypeInfoCore(this, index, lcid, result)
		return nil
	}); err != nil {
		return nativeCOMEFail
	}
	return hr
}

func nativeEventGetTypeInfoCore(this, index, lcid, result uintptr) uintptr {
	if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
	return nativeCOMENotImpl
}

func nativeEventGetIDsOfNames(this, iid, names, count, lcid, dispids uintptr) uintptr {
	var hr uintptr
	if err := runNativeAutomationCallback("IDispatch::GetIDsOfNames", func() error {
		hr = nativeEventGetIDsOfNamesCore(this, iid, names, count, lcid, dispids)
		return nil
	}); err != nil {
		return nativeCOMEFail
	}
	return hr
}

func nativeEventGetIDsOfNamesCore(this, iid, names, count, lcid, dispids uintptr) uintptr {
	if count == 0 || count > 1<<16 || names == 0 || dispids == 0 { return nativeCOMEInvalidArg }
	if iid != 0 && *(*nativeCOMGUID)(unsafe.Pointer(iid)) != (nativeCOMGUID{}) { return nativeCOMENoInterface }
	state := nativeEventAcquireState(this)
	if state == nil { return nativeCOMEFail }
	defer nativeEventRelease(this)
	namePointers := unsafe.Slice((*unsafe.Pointer)(unsafe.Pointer(names)), int(count))
	ids := unsafe.Slice((*int32)(unsafe.Pointer(dispids)), int(count))
	// Initialize caller memory before resolving anything so every
	// unresolved entry is DISPID_UNKNOWN. A NULL name pointer is malformed
	// input rather than an ordinary unknown name; reject it before publishing
	// any partial result so stale caller values cannot survive that failure.
	for index := range ids { ids[index] = -1 }
	for _, namePointer := range namePointers {
		if namePointer == nil { return nativeCOMDispEUnknownName }
	}
	// Publish each successfully resolved name as it is processed. IDispatch
	// callers may use the valid prefix even when a later non-NULL name is
	// unknown; the unresolved and remaining entries stay DISPID_UNKNOWN.
	for index, namePointer := range namePointers {
		units := make([]uint16, 0, 32)
		for offset := uintptr(0); offset < 1<<16; offset++ {
			unit := *(*uint16)(unsafe.Add(namePointer, offset*2))
			if unit == 0 { break }
			units = append(units, unit)
			if offset == (1<<16)-1 { return nativeCOMDispEUnknownName }
		}
		name := strings.ToLower(string(utf16.Decode(units)))
		var id int32
		var ok bool
		if len(state.members) != 0 && index > 0 {
			parameterIDs, exists := state.parameterNameIDs[ids[0]]
			if !exists { return nativeCOMDispEUnknownName }
			id, ok = parameterIDs[name]
		} else {
			id, ok = state.nameIDs[name]
		}
		if !ok { return nativeCOMDispEUnknownName }
		ids[index] = id
	}
	return nativeCOMSOK
}

// Aliased VT_BYREF arguments may be represented by distinct Go wrappers that
// point at the same caller-owned native storage. Per-wrapper locks alone do
// not protect that shared memory, so serialize native reads/writes separately.
var nativeAutomationEventByRefMemoryMu sync.RWMutex

type nativeAutomationEventByRefCleanupEntry struct {
	reference *nativeAutomationEventByRefReference
	apartment *NativeAutomationSTA
}

var nativeAutomationEventByRefCleanupQueue = struct {
	sync.Mutex
	items    []nativeAutomationEventByRefCleanupEntry
	inFlight map[*nativeAutomationEventByRefReference]struct{}
}{}

// enqueueNativeAutomationEventByRefCleanup retains callback-scoped COM leases
// whose Release failed. The native Invoke stack is ending, so the reference
// must remain reachable until the owning apartment retries the cleanup.
func enqueueNativeAutomationEventByRefCleanup(reference *nativeAutomationEventByRefReference) {
	if reference == nil { return }
	nativeAutomationEventByRefCleanupQueue.Lock()
	if _, retrying := nativeAutomationEventByRefCleanupQueue.inFlight[reference]; retrying {
		nativeAutomationEventByRefCleanupQueue.Unlock()
		return
	}
	for _, pending := range nativeAutomationEventByRefCleanupQueue.items {
		if pending.reference == reference {
			nativeAutomationEventByRefCleanupQueue.Unlock()
			return
		}
	}
	nativeAutomationEventByRefCleanupQueue.items = appendNativeAutomationEventByRefCleanupUnique(
		nativeAutomationEventByRefCleanupQueue.items,
		nativeAutomationEventByRefCleanupEntry{reference: reference, apartment: reference.apartment},
	)
	nativeAutomationEventByRefCleanupQueue.Unlock()
}

// appendNativeAutomationEventByRefCleanupUnique prevents a reference from
// being queued twice when a new failure is enqueued while an earlier retry is
// still processing that same reference.
func appendNativeAutomationEventByRefCleanupUnique(
	items []nativeAutomationEventByRefCleanupEntry,
	entry nativeAutomationEventByRefCleanupEntry,
) []nativeAutomationEventByRefCleanupEntry {
	for _, item := range items {
		if item.reference == entry.reference {
			return items
		}
	}
	return append(items, entry)
}

// RetryNativeAutomationEventByRefCleanup retries failed callback-scoped COM
// resource releases on the owning STA. Call it before tearing down that STA.
func RetryNativeAutomationEventByRefCleanup(apartment *NativeAutomationSTA) error {
	if apartment == nil { return errors.New("nil COM event cleanup STA") }
	return apartment.Do(func() error { return retryNativeAutomationEventByRefCleanupOnSTA(apartment) })
}

func retryNativeAutomationEventByRefCleanupOnSTA(apartment *NativeAutomationSTA) error {
	nativeAutomationEventByRefCleanupQueue.Lock()
	var pending []nativeAutomationEventByRefCleanupEntry
	remaining := nativeAutomationEventByRefCleanupQueue.items[:0]
	if nativeAutomationEventByRefCleanupQueue.inFlight == nil {
		nativeAutomationEventByRefCleanupQueue.inFlight = make(map[*nativeAutomationEventByRefReference]struct{})
	}
	for _, item := range nativeAutomationEventByRefCleanupQueue.items {
		if item.apartment == apartment {
			pending = append(pending, item)
			nativeAutomationEventByRefCleanupQueue.inFlight[item.reference] = struct{}{}
		} else {
			remaining = append(remaining, item)
		}
	}
	nativeAutomationEventByRefCleanupQueue.items = remaining
	nativeAutomationEventByRefCleanupQueue.Unlock()

	var result error
	var failed []nativeAutomationEventByRefCleanupEntry
	for _, item := range pending {
		if err := closeNativeAutomationEventByRefCleanupReference(item.reference); err != nil {
			result = errors.Join(result, err)
			failed = append(failed, item)
		}
	}

	nativeAutomationEventByRefCleanupQueue.Lock()
	for _, item := range pending {
		delete(nativeAutomationEventByRefCleanupQueue.inFlight, item.reference)
	}
	for _, item := range failed {
		nativeAutomationEventByRefCleanupQueue.items = appendNativeAutomationEventByRefCleanupUnique(
			nativeAutomationEventByRefCleanupQueue.items,
			item,
		)
	}
	nativeAutomationEventByRefCleanupQueue.Unlock()
	return result
}

// closeNativeAutomationEventByRefCleanupReference converts a panic from a
// retained resource's cleanup callback into a retryable error. The queue must
// never lose ownership merely because a COM Release wrapper panicked.
func closeNativeAutomationEventByRefCleanupReference(reference *nativeAutomationEventByRefReference) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("retry COM event ByRef cleanup panicked: %v", recovered)
		}
	}()
	return reference.close()
}

func pendingNativeAutomationEventByRefCleanupCount() int {
	nativeAutomationEventByRefCleanupQueue.Lock()
	defer nativeAutomationEventByRefCleanupQueue.Unlock()
	return len(nativeAutomationEventByRefCleanupQueue.items)
}

func pendingNativeAutomationEventByRefCleanupCountForApartment(apartment *NativeAutomationSTA) int {
	if apartment == nil {
		return 0
	}
	nativeAutomationEventByRefCleanupQueue.Lock()
	defer nativeAutomationEventByRefCleanupQueue.Unlock()
	count := 0
	for _, item := range nativeAutomationEventByRefCleanupQueue.items {
		if item.apartment == apartment {
			count++
		}
	}
	for reference := range nativeAutomationEventByRefCleanupQueue.inFlight {
		if reference != nil && reference.apartment == apartment {
			count++
		}
	}
	return count
}

type nativeAutomationEventByRefReference struct {
	mu sync.RWMutex
	pointer unsafe.Pointer
	base AutomationVARTYPE
	active bool
	scopesMu sync.Mutex
	scopes []*AutomationResourceScope
	apartment *NativeAutomationSTA
}

// nativeEventVARIANTUnion returns the 16-byte union area of the VARIANT cell at
// pointer. The union starts at offset 8 because the leading 8 bytes hold vt,
// wReserved1-3 and a 4-byte padding slot in the Windows/amd64 VARIANT layout.
func nativeEventVARIANTUnion(pointer unsafe.Pointer) []byte {
	return unsafe.Slice((*byte)(pointer), 24)[8:]
}

func newNativeAutomationEventByRefReference(pointer unsafe.Pointer, base AutomationVARTYPE) (*nativeAutomationEventByRefReference, error) {
	if pointer == nil { return nil, errors.New("NULL VT_BYREF target") }
	switch base {
	case AutomationVTBool, AutomationVTI1, AutomationVTUI1, AutomationVTI2, AutomationVTUI2,
		AutomationVTI4, AutomationVTUI4, AutomationVTI8, AutomationVTUI8,
		AutomationVTR4, AutomationVTR8, AutomationVTError, AutomationVTCurrency,
		AutomationVTDate, AutomationVTDecimal, AutomationVTBSTR, AutomationVTVariant,
		AutomationVTArray | AutomationVTVariant, AutomationVTDispatch, AutomationVTUnknown:
	default:
		return nil, fmt.Errorf("event VT_BYREF base VARTYPE %#x is not yet supported", base)
	}
	reference := &nativeAutomationEventByRefReference{pointer:pointer, base:base, active:true}
	return reference, nil
}

func (reference *nativeAutomationEventByRefReference) retainScope(scope *AutomationResourceScope) {
	if reference == nil || scope == nil { return }
	reference.scopesMu.Lock()
	reference.scopes = append(reference.scopes, scope)
	reference.scopesMu.Unlock()
}

func (reference *nativeAutomationEventByRefReference) validateLocked() error {
	if reference == nil || !reference.active || reference.pointer == nil { return errors.New("COM event ByRef reference is outside its Invoke callback lifetime") }
	return nil
}

func (reference *nativeAutomationEventByRefReference) Read() (Variant, error) {
	if reference == nil { return Variant{}, errors.New("nil COM event ByRef reference") }
	reference.mu.RLock()
	defer reference.mu.RUnlock()
	if err := reference.validateLocked(); err != nil { return Variant{}, err }
	nativeAutomationEventByRefMemoryMu.RLock()
	defer nativeAutomationEventByRefMemoryMu.RUnlock()
	var value AutomationValue
	switch reference.base {
	case AutomationVTDispatch, AutomationVTUnknown:
		interfacePointer := uintptr(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))
		if interfacePointer == 0 { return Nothing(), nil }
		scope := &AutomationResourceScope{}
		reference.retainScope(scope)
		if reference.base == AutomationVTDispatch {
			owned, err := NewNativeAutomationDispatchReference(interfacePointer)
			if err != nil { return Variant{}, err }
			if _, err := scope.Own(owned.Close); err != nil { return Variant{}, err }
			return ObjectValue(owned), nil
		}
		owned, err := NewNativeAutomationUnknownReference(interfacePointer)
		if err != nil { return Variant{}, err }
		if _, err := scope.Own(owned.Close); err != nil { return Variant{}, err }
		return ObjectValue(owned), nil
	case AutomationVTBool:
		value = AutomationValue{VARTYPE: AutomationVTBool, Value: binary.LittleEndian.Uint16(unsafe.Slice((*byte)(reference.pointer), 2)) != 0}
	case AutomationVTI1:
		value = AutomationValue{VARTYPE: AutomationVTI1, Value: int8(*(*uint8)(reference.pointer))}
	case AutomationVTUI1:
		value = AutomationValue{VARTYPE: AutomationVTUI1, Value: *(*uint8)(reference.pointer)}
	case AutomationVTI2:
		value = AutomationValue{VARTYPE: AutomationVTI2, Value: int16(binary.LittleEndian.Uint16(unsafe.Slice((*byte)(reference.pointer), 2)))}
	case AutomationVTUI2:
		value = AutomationValue{VARTYPE: AutomationVTUI2, Value: binary.LittleEndian.Uint16(unsafe.Slice((*byte)(reference.pointer), 2))}
	case AutomationVTI4, AutomationVTError:
		value = AutomationValue{VARTYPE: reference.base, Value: int32(binary.LittleEndian.Uint32(unsafe.Slice((*byte)(reference.pointer), 4)))}
	case AutomationVTUI4:
		value = AutomationValue{VARTYPE: AutomationVTUI4, Value: binary.LittleEndian.Uint32(unsafe.Slice((*byte)(reference.pointer), 4))}
	case AutomationVTI8, AutomationVTCurrency:
		value = AutomationValue{VARTYPE: reference.base, Value: int64(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))}
	case AutomationVTUI8:
		value = AutomationValue{VARTYPE: AutomationVTUI8, Value: binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8))}
	case AutomationVTR4:
		value = AutomationValue{VARTYPE: AutomationVTR4, Value: math.Float32frombits(binary.LittleEndian.Uint32(unsafe.Slice((*byte)(reference.pointer), 4)))}
	case AutomationVTR8:
		value = AutomationValue{VARTYPE: AutomationVTR8, Value: math.Float64frombits(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))}
	case AutomationVTDate:
		date := math.Float64frombits(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))
		converted, err := automationOLEDateToTime(date)
		if err != nil { return Variant{}, err }
		value = AutomationValue{VARTYPE: AutomationVTDate, Value: converted}
	case AutomationVTDecimal:
		decimal, err := readNativeAutomationDecimal(reference.pointer)
		if err != nil { return Variant{}, err }
		value = AutomationValue{VARTYPE: AutomationVTDecimal, Value: decimal}
	case AutomationVTArray | AutomationVTVariant:
		arrayPointer := uintptr(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))
		scope := &AutomationResourceScope{}
		// Retain the scope before decoding so partially acquired interface
		// references remain reachable if an element fails to decode.
		reference.retainScope(scope)
		array, err := automationValueFromNativeSafeArray(arrayPointer, scope)
		if err != nil { return Variant{}, err }
		return AutomationValueToVariant(array)
	case AutomationVTVariant:
		// reference.pointer names a complete VARIANT, so the union starts at
		// offset 8 (after vt/reserved) rather than at the pointer itself.
		payloadType := AutomationVARTYPE(binary.LittleEndian.Uint16(unsafe.Slice((*byte)(reference.pointer), 2)))
		union := nativeEventVARIANTUnion(reference.pointer)
		if payloadType == (AutomationVTArray | AutomationVTVariant) {
			arrayPointer := uintptr(binary.LittleEndian.Uint64(union[:8]))
			scope := &AutomationResourceScope{}
			reference.retainScope(scope)
			array, err := automationValueFromNativeSafeArray(arrayPointer, scope)
			if err != nil { return Variant{}, err }
			return AutomationValueToVariant(array)
		}
		if payloadType == AutomationVTDispatch || payloadType == AutomationVTUnknown {
			interfacePointer := uintptr(binary.LittleEndian.Uint64(union[:8]))
			if interfacePointer == 0 { return Nothing(), nil }
			scope := &AutomationResourceScope{}
			reference.retainScope(scope)
			if payloadType == AutomationVTDispatch {
				owned, err := NewNativeAutomationDispatchReference(interfacePointer)
				if err != nil { return Variant{}, err }
				if _, err := scope.Own(owned.Close); err != nil { return Variant{}, err }
				return ObjectValue(owned), nil
			}
			owned, err := NewNativeAutomationUnknownReference(interfacePointer)
			if err != nil { return Variant{}, err }
			if _, err := scope.Own(owned.Close); err != nil { return Variant{}, err }
			return ObjectValue(owned), nil
		}
		argument, err := copyNativeAutomationEventArgument(reference.pointer)
		if err != nil { return Variant{}, err }
		payload, ok := automationEventArgumentPayload(argument)
		if !ok { return Variant{}, fmt.Errorf("unsupported event ByRef VARIANT payload VARTYPE %#x", argument.VARTYPE) }
		value = AutomationValue{VARTYPE: argument.VARTYPE, Value: payload}
	case AutomationVTBSTR:
		bstr := *(*unsafe.Pointer)(reference.pointer)
		length, _, _ := nativeEventSysStringLen.Call(uintptr(bstr))
		if length > uintptr(^uint(0)>>1) { return Variant{}, errors.New("event ByRef BSTR exceeds Go int limit") }
		units := make([]uint16, int(length))
		if length != 0 { copy(units, unsafe.Slice((*uint16)(bstr), int(length))) }
		value = AutomationValue{VARTYPE: AutomationVTBSTR, Value: AutomationBSTR{Units: units}.String()}
	default:
		return Variant{}, fmt.Errorf("unsupported event ByRef VARTYPE %#x", reference.base)
	}
	return AutomationValueToVariant(value)
}

func coerceNativeEventByRefValue(base AutomationVARTYPE, value AutomationValue) (AutomationValue, error) {
	if value.VARTYPE == base { return value, nil }
	switch base {
	case AutomationVTI1:
		if value.VARTYPE == AutomationVTI2 {
			n := int64(value.Value.(int16))
			if n >= math.MinInt8 && n <= math.MaxInt8 { return AutomationValue{VARTYPE: base, Value: int8(n)}, nil }
		}
	case AutomationVTUI2:
		if value.VARTYPE == AutomationVTI4 {
			n := int64(value.Value.(int32))
			if n >= 0 && n <= math.MaxUint16 { return AutomationValue{VARTYPE: base, Value: uint16(n)}, nil }
		}
	case AutomationVTUI4:
		if value.VARTYPE == AutomationVTI8 {
			n := value.Value.(int64)
			if n >= 0 && uint64(n) <= math.MaxUint32 { return AutomationValue{VARTYPE: base, Value: uint32(n)}, nil }
		}
	case AutomationVTUI8:
		if value.VARTYPE == AutomationVTDecimal {
			rational, ok := new(big.Rat).SetString(value.Value.(string))
			if ok && rational.IsInt() && rational.Sign() >= 0 && rational.Num().BitLen() <= 64 {
				return AutomationValue{VARTYPE: base, Value: rational.Num().Uint64()}, nil
			}
		}
	case AutomationVTUnknown:
		if value.VARTYPE == AutomationVTDispatch && value.Value == nil {
			return AutomationValue{VARTYPE: base}, nil
		}
	}
	return AutomationValue{}, fmt.Errorf("event ByRef target requires VARTYPE %#x, got %#x", base, value.VARTYPE)
}

// destroyTransferredEventByRefSafeArray cleans a replacement descriptor
// after the caller's previous SAFEARRAY could not be destroyed. A failed
// immediate destroy remains owned by the construction scope for retry.
func destroyTransferredEventByRefSafeArray(scope *AutomationResourceScope, pointer uintptr) error {
	if pointer == 0 { return nil }
	resource, ownErr := scope.Own(func() error {
		if err := procSafeArrayDestroy.Find(); err != nil { return err }
		var destroyErr error
		callbackErr := runNativeAutomationCallback("SafeArrayDestroy failed event ByRef replacement", func() error {
			hr := safeArrayDestroyCall(pointer)
			if int32(uint32(hr)) < 0 {
				destroyErr = fmt.Errorf("SafeArrayDestroy failed event ByRef replacement failed with HRESULT %#x", uint32(hr))
			}
			return nil
		})
		return errors.Join(destroyErr, callbackErr)
	})
	if ownErr != nil { return errors.Join(ownErr, scope.Close()) }
	return errors.Join(resource.Close(), scope.Close())
}

// cleanupNativeEventByRefVariantReplacement retains failed cleanup on the
// ByRef reference so close() can retry it on every event-dispatch exit path.
func cleanupNativeEventByRefVariantReplacement(reference *nativeAutomationEventByRefReference, temporary *NativeAutomationVariantArg) error {
	if temporary == nil || !temporary.initialized { return nil }
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(temporary.Clear)
	if err != nil { return errors.Join(err, temporary.Clear()) }
	if err := resource.Close(); err != nil {
		reference.retainScope(scope)
		return errors.Join(err, scope.Close())
	}
	return scope.Close()
}

func (reference *nativeAutomationEventByRefReference) Write(value Variant) error {
	if reference == nil { return errors.New("nil COM event ByRef reference") }
	reference.mu.Lock()
	defer reference.mu.Unlock()
	if err := reference.validateLocked(); err != nil { return err }
	nativeAutomationEventByRefMemoryMu.Lock()
	defer nativeAutomationEventByRefMemoryMu.Unlock()
	encoded, err := VariantToAutomationValue(value)
	if err != nil { return err }
	// A VT_VARIANT|VT_BYREF points to a complete VARIANT cell and may change
	// payload type. Typed unsigned/narrow pointers use VBA's promoted Variant
	// representation and are range-checked before narrowing.
	if reference.base != AutomationVTVariant {
		encoded, err = coerceNativeEventByRefValue(reference.base, encoded)
		if err != nil { return err }
	}
	switch reference.base {
	case AutomationVTDispatch, AutomationVTUnknown:
		var replacement uintptr
		if encoded.Value != nil {
			if reference.base == AutomationVTDispatch {
				if encoded.VARTYPE != AutomationVTDispatch { return fmt.Errorf("event ByRef target requires VT_DISPATCH, got %#x", encoded.VARTYPE) }
				source, ok := encoded.Value.(*NativeAutomationDispatchReference)
				if !ok { return fmt.Errorf("VT_DISPATCH event ByRef requires *NativeAutomationDispatchReference, got %T", encoded.Value) }
				replacement, err = source.AddRefPointer()
			} else {
				if encoded.VARTYPE != AutomationVTUnknown { return fmt.Errorf("event ByRef target requires VT_UNKNOWN, got %#x", encoded.VARTYPE) }
				source, ok := encoded.Value.(*NativeAutomationUnknownReference)
				if !ok { return fmt.Errorf("VT_UNKNOWN event ByRef requires *NativeAutomationUnknownReference, got %T", encoded.Value) }
				replacement, err = source.AddRefPointer()
			}
			if err != nil { return err }
		} else if encoded.VARTYPE != reference.base && !(reference.base == AutomationVTUnknown && encoded.VARTYPE == AutomationVTDispatch) {
			return fmt.Errorf("event ByRef target requires VARTYPE %#x, got %#x", reference.base, encoded.VARTYPE)
		}
		current := uintptr(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))
		if current != 0 {
			var releaseErr error
			releaseErr = runNativeAutomationCallback("release previous event ByRef interface", func() error {
				if reference.base == AutomationVTDispatch { return releaseNativeAutomationByRefDispatchCall(current) }
				return releaseNativeAutomationByRefUnknownCall(current)
			})
			if releaseErr != nil {
				if replacement != 0 { return cleanupNativeAutomationReferenceAfterFailure(replacement, fmt.Errorf("release previous event ByRef interface: %w", releaseErr)) }
				return fmt.Errorf("release previous event ByRef interface: %w", releaseErr)
			}
		}
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(reference.pointer), 8), uint64(replacement))
	case AutomationVTArray | AutomationVTVariant:
		if encoded.VARTYPE != (AutomationVTArray | AutomationVTVariant) {
			return fmt.Errorf("event ByRef target requires SAFEARRAY(VARIANT), got VARTYPE %#x", encoded.VARTYPE)
		}
		scope := &AutomationResourceScope{}
		array, err := BuildNativeAutomationSafeArray(encoded, scope)
		if err != nil { return errors.Join(err, scope.Close()) }
		// Transfer the replacement before destroying the caller's current
		// array. If transfer fails (for example, because its scope is in use),
		// the caller's VARIANT must continue to reference its still-live value.
		transferred, err := array.TransferToVariant()
		if err != nil { return errors.Join(err, scope.Close()) }
		current := uintptr(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(reference.pointer), 8)))
		if current != 0 {
			if err := procSafeArrayDestroy.Find(); err != nil {
				return errors.Join(err, destroyTransferredEventByRefSafeArray(scope, transferred))
			}
			var destroyErr error
			callbackErr := runNativeAutomationCallback("SafeArrayDestroy event ByRef target", func() error {
				hr := safeArrayDestroyCall(current)
				if int32(uint32(hr)) < 0 {
					destroyErr = fmt.Errorf("SafeArrayDestroy event ByRef target failed with HRESULT %#x", uint32(hr))
				}
				return nil
			})
			if err := errors.Join(destroyErr, callbackErr); err != nil {
				return errors.Join(err, destroyTransferredEventByRefSafeArray(scope, transferred))
			}
		}
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(reference.pointer), 8), uint64(transferred))
		if err := scope.Close(); err != nil { return err }
	case AutomationVTBool:
		bytes := unsafe.Slice((*byte)(reference.pointer), 2)
		clear(bytes)
		if encoded.Value.(bool) { binary.LittleEndian.PutUint16(bytes, 0xffff) }
	case AutomationVTI1:
		*(*uint8)(reference.pointer) = uint8(encoded.Value.(int8))
	case AutomationVTUI1:
		*(*uint8)(reference.pointer) = encoded.Value.(uint8)
	case AutomationVTI2:
		binary.LittleEndian.PutUint16(unsafe.Slice((*byte)(reference.pointer), 2), uint16(encoded.Value.(int16)))
	case AutomationVTUI2:
		binary.LittleEndian.PutUint16(unsafe.Slice((*byte)(reference.pointer), 2), encoded.Value.(uint16))
	case AutomationVTI4, AutomationVTError:
		binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(reference.pointer), 4), uint32(encoded.Value.(int32)))
	case AutomationVTUI4:
		binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(reference.pointer), 4), encoded.Value.(uint32))
	case AutomationVTI8, AutomationVTCurrency:
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(reference.pointer), 8), uint64(encoded.Value.(int64)))
	case AutomationVTUI8:
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(reference.pointer), 8), encoded.Value.(uint64))
	case AutomationVTR4:
		binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(reference.pointer), 4), math.Float32bits(encoded.Value.(float32)))
	case AutomationVTR8:
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(reference.pointer), 8), math.Float64bits(encoded.Value.(float64)))
	case AutomationVTDate:
		date, err := automationTimeToOLEDate(encoded.Value.(time.Time))
		if err != nil { return err }
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(reference.pointer), 8), math.Float64bits(date))
	case AutomationVTDecimal:
		if err := writeNativeAutomationDecimal(reference.pointer, encoded.Value.(string)); err != nil { return err }
	case AutomationVTVariant:
		var replacement nativeVARIANTARGLayout
		if encoded.VARTYPE&AutomationVTArray != 0 {
			if encoded.VARTYPE != (AutomationVTArray | AutomationVTVariant) {
				return fmt.Errorf("event ByRef VARIANT does not support array VARTYPE %#x", encoded.VARTYPE)
			}
			scope := &AutomationResourceScope{}
			array, err := BuildNativeAutomationSafeArray(encoded, scope)
			if err != nil { return errors.Join(err, scope.Close()) }
			pointer, err := array.TransferToVariant()
			if err != nil { return errors.Join(err, scope.Close()) }
			replacement.vt = uint16(encoded.VARTYPE)
			binary.LittleEndian.PutUint64(replacement.unionBytes(), uint64(pointer))
			if err := scope.Close(); err != nil {
				temporary := &NativeAutomationVariantArg{layout: replacement, initialized: true}
				return errors.Join(err, cleanupNativeEventByRefVariantReplacement(reference, temporary))
			}
		} else if err := populateNativeAutomationVariantArg(encoded, &replacement); err != nil {
			temporary := &NativeAutomationVariantArg{layout: replacement, initialized: replacement.vt != uint16(AutomationVTEmpty)}
			return errors.Join(err, cleanupNativeEventByRefVariantReplacement(reference, temporary))
		}
		temporary := &NativeAutomationVariantArg{layout: replacement, initialized: replacement.vt != uint16(AutomationVTEmpty)}
		if err := procVariantClear.Find(); err != nil {
			return errors.Join(err, cleanupNativeEventByRefVariantReplacement(reference, temporary))
		}
		var clearErr error
		callbackErr := runNativeAutomationCallback("VariantClear event ByRef target", func() error {
			hr := variantClearCall(reference.pointer)
			if int32(uint32(hr)) < 0 {
				clearErr = fmt.Errorf("VariantClear event ByRef target failed with HRESULT %#x", uint32(hr))
			}
			return nil
		})
		if err := errors.Join(clearErr, callbackErr); err != nil {
			return errors.Join(err, cleanupNativeEventByRefVariantReplacement(reference, temporary))
		}
		// Publish the fully initialized replacement only after the old value
		// has been cleared; ownership transfers with this byte copy.
		copy(unsafe.Slice((*byte)(reference.pointer), 24), unsafe.Slice((*byte)(unsafe.Pointer(&replacement)), 24))
	case AutomationVTBSTR:
		bstr, err := VariantToAutomationBSTR(value)
		if err != nil { return err }
		if err := nativeEventSysReAllocStringLen.Find(); err != nil { return err }
		var source uintptr
		if len(bstr.Units) != 0 { source = uintptr(unsafe.Pointer(&bstr.Units[0])) }
		result, _, callErr := nativeEventSysReAllocStringLen.Call(uintptr(reference.pointer), source, uintptr(uint32(len(bstr.Units))))
		runtime.KeepAlive(bstr.Units)
		if result == 0 {
			if callErr != syscall.Errno(0) { return fmt.Errorf("SysReAllocStringLen: %w", callErr) }
			return errors.New("SysReAllocStringLen failed")
		}
	default:
		return fmt.Errorf("unsupported event ByRef VARTYPE %#x", reference.base)
	}
	return nil
}

func (reference *nativeAutomationEventByRefReference) DispatchReferenceIdentity() any {
	if reference == nil { return nil }
	reference.mu.RLock()
	defer reference.mu.RUnlock()
	if !reference.active { return nil }
	return uintptr(reference.pointer)
}

func (reference *nativeAutomationEventByRefReference) AutomationEventReferenceIdentity() any {
	return reference.DispatchReferenceIdentity()
}

func (reference *nativeAutomationEventByRefReference) close() error {
	if reference == nil { return nil }
	reference.mu.Lock()
	reference.active = false
	reference.pointer = nil
	reference.mu.Unlock()
	reference.scopesMu.Lock()
	scopes := reference.scopes
	reference.scopes = nil
	reference.scopesMu.Unlock()
	var result error
	var failed []*AutomationResourceScope
	for i := len(scopes)-1; i >= 0; i-- {
		if err := scopes[i].Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close event ByRef snapshot scope: %w", err))
			failed = append(failed, scopes[i])
		}
	}
	if len(failed) != 0 {
		for left, right := 0, len(failed)-1; left < right; left, right = left+1, right-1 { failed[left], failed[right] = failed[right], failed[left] }
		reference.scopesMu.Lock()
		reference.scopes = append(failed, reference.scopes...)
		reference.scopesMu.Unlock()
	}
	return result
}

func copyNativeAutomationEventByRefArgument(pointer unsafe.Pointer) (NativeAutomationEventArgument, *nativeAutomationEventByRefReference, error) {
	var result NativeAutomationEventArgument
	if pointer == nil { return result, nil, errors.New("NULL event VARIANTARG") }
	bytes := unsafe.Slice((*byte)(pointer),24)
	vt := AutomationVARTYPE(binary.LittleEndian.Uint16(bytes[:2]))
	base := vt &^ AutomationVTByRef
	if vt&AutomationVTByRef == 0 { return result, nil, errors.New("event argument is not VT_BYREF") }
	target := *(*unsafe.Pointer)(unsafe.Pointer(&bytes[8]))
	reference, err := newNativeAutomationEventByRefReference(target,base)
	if err != nil { return result,nil,err }
	value, err := reference.Read()
	if err != nil {
		// Return the reference even when snapshot conversion fails. Read may
		// have acquired interface/SAFEARRAY element leases before discovering
		// a later malformed element. Invoke owns the reference and performs
		// the final close (and queues any failed release) on every exit path.
		return result, reference, err
	}
	result.VARTYPE = vt
	result.Value = value
	result.ByReference = true
	result.Reference = reference
	return result,reference,nil
}

// automationOLEDateToTime reverses the wall-clock OLE DATE encoding used
// by automationTimeToOLEDate. Negative values use a negative day component
// and a positive fractional magnitude.
func automationOLEDateToTime(value float64) (time.Time, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= float64(minOLEDateDay)-1 || value >= float64(maxOLEDateDay)+1 {
		return time.Time{}, fmt.Errorf("OLE DATE %v is outside the supported range", value)
	}
	day := math.Trunc(value)
	if value < 0 && value != day { day = math.Ceil(value) }
	fraction := math.Abs(value - day)
	epoch := time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)
	result := epoch.AddDate(0, 0, int(day))
	result = result.Add(time.Duration(math.Round(fraction * float64(24*time.Hour))))
	return result, nil
}

func automationEventArgumentPayload(argument NativeAutomationEventArgument) (any, bool) {
	switch argument.VARTYPE {
	case AutomationVTEmpty, AutomationVTNull:
		return nil, true
	case AutomationVTBool:
		return binary.LittleEndian.Uint16(argument.Scalar[:2]) != 0, true
	case AutomationVTI1:
		return int8(argument.Scalar[0]), true
	case AutomationVTUI1:
		return argument.Scalar[0], true
	case AutomationVTI2:
		return int16(binary.LittleEndian.Uint16(argument.Scalar[:2])), true
	case AutomationVTUI2:
		return binary.LittleEndian.Uint16(argument.Scalar[:2]), true
	case AutomationVTI4:
		return int32(binary.LittleEndian.Uint32(argument.Scalar[:4])), true
	case AutomationVTUI4:
		return binary.LittleEndian.Uint32(argument.Scalar[:4]), true
	case AutomationVTI8, AutomationVTCurrency:
		return int64(binary.LittleEndian.Uint64(argument.Scalar[:8])), true
	case AutomationVTUI8:
		return binary.LittleEndian.Uint64(argument.Scalar[:8]), true
	case AutomationVTR4:
		return math.Float32frombits(binary.LittleEndian.Uint32(argument.Scalar[:4])), true
	case AutomationVTR8:
		return math.Float64frombits(binary.LittleEndian.Uint64(argument.Scalar[:8])), true
	case AutomationVTDate:
		value, err := automationOLEDateToTime(math.Float64frombits(binary.LittleEndian.Uint64(argument.Scalar[:8])))
		return value, err == nil
	case AutomationVTDecimal:
		return argument.Decimal, argument.Decimal != ""
	case AutomationVTError:
		return int32(binary.LittleEndian.Uint32(argument.Scalar[:4])), true
	case AutomationVTBSTR:
		return argument.String, true
	default:
		return nil, false
	}
}

func copyNativeAutomationEventArgument(pointer unsafe.Pointer) (NativeAutomationEventArgument, error) {
	var result NativeAutomationEventArgument
	if pointer == nil { return result, errors.New("NULL event VARIANTARG") }
	bytes := unsafe.Slice((*byte)(pointer), 24)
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
		decimal, err := readNativeAutomationDecimal(pointer)
		if err != nil { return result, err }
		result.Decimal = decimal
	case AutomationVTBSTR:
		bstr := *(*unsafe.Pointer)(unsafe.Pointer(&bytes[8]))
		if bstr != nil {
			length, _, _ := nativeEventSysStringLen.Call(uintptr(bstr))
			if length > uintptr(^uint(0)>>1) { return result, errors.New("event BSTR exceeds Go int limit") }
			units := make([]uint16, int(length))
			if length != 0 { copy(units, unsafe.Slice((*uint16)(bstr), int(length))) }
			result.String = AutomationBSTR{Units: units}
		}
	default:
		return result, fmt.Errorf("event argument VARTYPE %#x is not yet supported for safe snapshotting", result.VARTYPE)
	}
	return result, nil
}

// nativeEventSetExceptionInfo fills caller-owned EXCEPINFO fields. The BSTR
// description is transferred to COM, which is responsible for freeing it.
func nativeEventSetExceptionInfo(pointer uintptr, description string) {
	if pointer == 0 { return }
	defer func() { _ = recover() }()
	info := (*nativeEventEXCEPINFO)(unsafe.Pointer(pointer))
	*info = nativeEventEXCEPINFO{Scode: nativeEventScode(nativeCOMEFail)}
	if description == "" { description = "GoVBA event handler failed" }
	units := utf16.Encode([]rune(description))
	if len(units) == 0 { return }
	bstr, _, _ := nativeEventSysAllocStringLen.Call(uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)))
	if bstr != 0 { info.Description = unsafe.Pointer(bstr) }
	runtime.KeepAlive(units)
}

// nativeEventSetExceptionInfoFromError exports the VBA-facing error
// metadata through COM EXCEPINFO. The caller owns the EXCEPINFO storage and
// COM owns any BSTRs transferred into it.
func nativeEventSetExceptionInfoFromError(pointer uintptr, err error) uintptr {
	if pointer == 0 {
		return nativeCOMEInvalidArg
	}
	var hr uintptr
	callbackErr := runNativeAutomationCallback("native Automation EXCEPINFO conversion", func() error {
		hr = nativeEventSetExceptionInfoFromErrorCore(pointer, err)
		return nil
	})
	if callbackErr != nil {
		return nativeCOMEFail
	}
	return hr
}

func nativeEventSetExceptionInfoFromErrorCore(pointer uintptr, err error) (hr uintptr) {
	_ = nativeEventRetryPendingExceptionBSTRCleanup()
	if pointer == 0 {
		return nativeCOMEInvalidArg
	}
	info := (*nativeEventEXCEPINFO)(unsafe.Pointer(pointer))
	*info = nativeEventEXCEPINFO{Scode: nativeEventScode(nativeCOMEFail)}
	if err == nil {
		return nativeCOMSOK
	}

	mapped := MapError(err)
	description := err.Error()
	var source, helpFile string
	var helpContext uint32
	if mapped != nil {
		if mapped.Description != "" { description = mapped.Description }
		source, helpFile = mapped.Source, mapped.HelpFile
		if mapped.HelpContext > 0 { helpContext = uint32(mapped.HelpContext) }
	}
	var automationError *AutomationExceptionError
	if errors.As(err, &automationError) && automationError != nil {
		if automationError.Info.WCode != 0 { info.WCode = automationError.Info.WCode }
		if automationError.Info.SCODE != 0 {
			info.Scode = automationError.Info.SCODE
		} else if automationError.Info.InvokeHRESULT != 0 {
			info.Scode = automationError.Info.InvokeHRESULT
		}
		// The captured EXCEPINFO payload is authoritative when re-exporting
		// EXCEPINFO: it holds the server's own strings and help context, which
		// error mapping may have replaced with VBA-facing text.
		if automationError.Info.Description != "" { description = automationError.Info.Description }
		if automationError.Info.Source != "" { source = automationError.Info.Source }
		if automationError.Info.HelpFile != "" { helpFile = automationError.Info.HelpFile }
		if automationError.Info.HelpContext != 0 { helpContext = automationError.Info.HelpContext }
	}
	info.HelpContext = helpContext

	// Allocate into locals first. EXCEPINFO owns none of these strings until
	// the complete set has been allocated and transferred atomically.
	allocated := make([]uintptr, 0, 3)
	allocate := func(value string) (uintptr, bool) {
		if value == "" { return 0, true }
		pointer := nativeEventAllocateBSTRForException(value)
		if pointer == 0 { return 0, false }
		allocated = append(allocated, pointer)
		return pointer, true
	}
	var ok bool
	var sourcePointer, helpFilePointer, descriptionPointer uintptr
	sourcePointer, ok = allocate(source); if !ok { goto allocationFailed }; info.Source = unsafe.Pointer(sourcePointer)
	helpFilePointer, ok = allocate(helpFile); if !ok { goto allocationFailed }; info.HelpFile = unsafe.Pointer(helpFilePointer)
	descriptionPointer, ok = allocate(description); if !ok { goto allocationFailed }; info.Description = unsafe.Pointer(descriptionPointer)
	return nativeCOMSOK

allocationFailed:
	_ = nativeEventReleaseExceptionBSTRs(allocated)
	*info = nativeEventEXCEPINFO{Scode: nativeEventScode(nativeCOMEOutOfMemory)}
	return nativeCOMEOutOfMemory
}

// nativeEventAllocateBSTR returns a COM-owned BSTR, or zero if allocation
// fails. Empty strings are represented by a NULL BSTR.
var nativeEventAllocateBSTRForException = nativeEventAllocateBSTR
var nativeEventFreeBSTRForException = func(pointer uintptr) error {
	return nativeSysFreeStringCall(pointer)
}

var nativeEventPendingExceptionBSTRCleanup struct {
	mu     sync.Mutex
	scopes []*AutomationResourceScope
}

// nativeEventReleaseExceptionBSTRs frees a partial EXCEPINFO allocation set.
// Failed frees remain owned by a retained scope and are retried by the next
// event error conversion or an explicit retry.
func nativeEventReleaseExceptionBSTRs(pointers []uintptr) error {
	var cleanup AutomationResourceScope
	for _, pointer := range pointers {
		if pointer == 0 {
			continue
		}
		current := pointer
		if _, err := cleanup.Own(func() error {
			return runNativeAutomationCallback("Event Sink SysFreeString", func() error {
				return nativeEventFreeBSTRForException(current)
			})
		}); err != nil {
			return err
		}
	}
	if err := cleanup.Close(); err != nil {
		nativeEventPendingExceptionBSTRCleanup.mu.Lock()
		nativeEventPendingExceptionBSTRCleanup.scopes = append(nativeEventPendingExceptionBSTRCleanup.scopes, &cleanup)
		nativeEventPendingExceptionBSTRCleanup.mu.Unlock()
		return err
	}
	return nil
}

// nativeEventRetryPendingExceptionBSTRCleanup retries failed partial-output
// frees while keeping any still-pending scope globally reachable.
func nativeEventRetryPendingExceptionBSTRCleanup() error {
	nativeEventPendingExceptionBSTRCleanup.mu.Lock()
	defer nativeEventPendingExceptionBSTRCleanup.mu.Unlock()
	var result error
	pending := nativeEventPendingExceptionBSTRCleanup.scopes[:0]
	for _, scope := range nativeEventPendingExceptionBSTRCleanup.scopes {
		if err := scope.Close(); err != nil {
			result = errors.Join(result, err)
		}
		if scope.Status().OwnedResources != 0 {
			pending = append(pending, scope)
		}
	}
	nativeEventPendingExceptionBSTRCleanup.scopes = pending
	return result
}

func nativeEventAllocateBSTR(value string) uintptr {
	if value == "" {
		return 0
	}
	units := utf16.Encode([]rune(value))
	if len(units) == 0 {
		return 0
	}
	bstr, _, _ := nativeEventSysAllocStringLen.Call(uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)))
	runtime.KeepAlive(units)
	return bstr
}

func nativeEventInvoke(this, dispid, iid, lcid, flags, params, result, exception, argErr uintptr) uintptr {
	var hr uintptr
	callbackErr := runNativeAutomationCallback("GoVBA event sink Invoke", func() error {
		hr = nativeEventInvokeCore(this, dispid, iid, lcid, flags, params, result, exception, argErr)
		return nil
	})
	if callbackErr != nil {
		var panicErr *NativeAutomationCallbackPanicError
		if errors.As(callbackErr, &panicErr) {
			nativeEventSetExceptionInfo(exception, fmt.Sprintf("GoVBA event sink panic: %v", panicErr.Value))
		} else {
			nativeEventSetExceptionInfo(exception, fmt.Sprintf("GoVBA event sink panic: %v", callbackErr))
		}
		return nativeCOMEFail
	}
	return hr
}

func nativeEventInvokeCore(this, dispid, iid, lcid, flags, params, result, exception, argErr uintptr) (hr uintptr) {
	state := nativeEventAcquireState(this)
	if state == nil { return nativeCOMEFail }
	defer nativeEventRelease(this)
	// Register before touching caller-owned ByRef arguments. Close uses the
	// same apartment mutex to close admission, so it either observes this
	// callback lease or the callback is rejected before it can create cleanup
	// obligations tied to the apartment.
	if state.apartment != nil {
		if !state.apartment.beginEventCallback() {
			return nativeCOMEFail
		}
		defer state.apartment.endEventCallback()
	}
	if state.handler == nil { return nativeCOMEFail }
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
		if layout.ArgCount > 1<<20 || layout.NamedArgCount > layout.ArgCount { return nativeCOMEFail }
		if layout.ArgCount != 0 && layout.Args == 0 { return nativeCOMEInvalidArg }
		if layout.NamedArgCount != 0 {
			if layout.NamedArgs == 0 { return nativeCOMEFail }
			call.NamedArgumentDispIDs = append([]int32(nil), unsafe.Slice((*int32)(unsafe.Pointer(layout.NamedArgs)), int(layout.NamedArgCount))...)
		}
		call.Arguments = make([]NativeAutomationEventArgument, int(layout.ArgCount))
		references := make([]*nativeAutomationEventByRefReference, 0)
		defer func() {
			for _, reference := range references {
				if err := reference.close(); err != nil {
					enqueueNativeAutomationEventByRefCleanup(reference)
					hr = nativeCOMEFail
				}
			}
		}()
		args := unsafe.Pointer(layout.Args)
		for i := uint32(0); i < layout.ArgCount; i++ {
			// COM stores named arguments first in rgvarg, followed by
			// positional arguments in reverse formal-parameter order.
			rawIndex := i
			if i >= layout.NamedArgCount { rawIndex = layout.ArgCount - 1 - (i - layout.NamedArgCount) }
			offset := uintptr(rawIndex) * unsafe.Sizeof(nativeVARIANTARGLayout{})
			var argument NativeAutomationEventArgument
			var err error
			raw := unsafe.Add(args, offset)
			vt := AutomationVARTYPE(*(*uint16)(raw))
			if vt&AutomationVTByRef != 0 {
				var reference *nativeAutomationEventByRefReference
				argument, reference, err = copyNativeAutomationEventByRefArgument(raw)
				if reference != nil { reference.apartment = state.apartment; references = append(references,reference) }
			} else {
				argument, err = copyNativeAutomationEventArgument(raw)
				if err == nil {
					if payload, supported := automationEventArgumentPayload(argument); supported {
						argument.Value, err = AutomationValueToVariant(AutomationValue{VARTYPE:argument.VARTYPE,Value:payload})
					} else {
						err = fmt.Errorf("event argument VARTYPE %#x cannot yet be converted to a VBA Variant", argument.VARTYPE)
					}
				}
			}
			if err != nil {
				if argErr != 0 { *(*uint32)(unsafe.Pointer(argErr)) = rawIndex }
				return nativeCOMDispETypeMismatch
			}
			call.Arguments[i] = argument
		}
	}
	if err := state.handler(call); err != nil {
		// EXCEPINFO is optional output: COM permits a NULL pExcepInfo when
		// the caller does not want exception details. Only a genuine fill
		// failure may replace the Invoke result; a NULL pointer is not one.
		if exception != 0 {
			if exceptionHR := nativeEventSetExceptionInfoFromError(exception, err); exceptionHR != nativeCOMSOK { return exceptionHR }
		}
		return nativeCOMEFail
	}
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

func (sink *NativeAutomationEventSink) setApartment(apartment *NativeAutomationSTA) error {
	if sink == nil { return errors.New("nil COM event sink") }
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.closed || sink.closing || sink.pointer == 0 { return errors.New("COM event sink is closed or closing") }
	nativeAutomationEventSinks.Lock()
	state := nativeAutomationEventSinks.items[sink.pointer]
	if state == nil {
		nativeAutomationEventSinks.Unlock()
		return errors.New("COM event sink state is unavailable")
	}
	state.apartment = apartment
	nativeAutomationEventSinks.Unlock()
	return nil
}

// NewNativeAutomationEventSink creates an IUnknown/IDispatch-compatible sink.
// Its COM object and vtable live in VirtualAlloc memory, never in the Go heap.
// The handler is called synchronously on the COM caller's thread; use an STA
// executor callback to enter the VBA runtime without blocking unrelated locks.
func NewNativeAutomationEventSink(handler NativeAutomationEventHandler) (*NativeAutomationEventSink, error) {
	return newNativeAutomationEventSink(nativeCOMGUID{}, handler, nil, nil)
}

// NewNativeAutomationEventSinkForInterface creates a sink that also answers
// QueryInterface for the outgoing dispinterface IID requested by the source
// connection point. Pass the same IID used by FindConnectionPoint.
func NewNativeAutomationEventSinkForInterface(outgoingIID NativeAutomationInterfaceID, handler NativeAutomationEventHandler) (*NativeAutomationEventSink, error) {
	// IID_NULL names no interface, so it can never identify an outgoing
	// dispinterface; NewNativeAutomationEventSink intentionally passes the zero
	// GUID when the sink only needs IID_IUnknown/IID_IDispatch.
	if outgoingIID == (NativeAutomationInterfaceID{}) { return nil, errors.New("outgoing event IID must be a non-zero custom interface IID") }
	return newNativeAutomationEventSink(nativeCOMGUID(outgoingIID), handler, nil, nil)
}

// NewNativeAutomationEventSinkWithNameIDs enables IDispatch::GetIDsOfNames
// for a caller-supplied outgoing dispinterface name table. Names are matched
// case-insensitively; callers supply member and parameter names with their DISPIDs.
func NewNativeAutomationEventSinkWithNameIDs(outgoingIID NativeAutomationInterfaceID, handler NativeAutomationEventHandler, nameIDs map[string]int32) (*NativeAutomationEventSink, error) {
	if outgoingIID == (NativeAutomationInterfaceID{}) { return nil, errors.New("outgoing event IID must be a non-zero custom interface IID") }
	return newNativeAutomationEventSink(nativeCOMGUID(outgoingIID), handler, nameIDs, nil)
}

// NewNativeAutomationEventSinkWithMetadata builds a sink from outgoing
// dispinterface metadata. Event and parameter names are exposed through
// GetIDsOfNames; member parameter metadata can be passed to
// NativeAutomationEventCall.AutomationArguments when constructing the VBA frame.
func NewNativeAutomationEventSinkWithMetadata(outgoingIID NativeAutomationInterfaceID, handler NativeAutomationEventHandler, members []NativeAutomationEventMember) (*NativeAutomationEventSink, error) {
	if outgoingIID == (NativeAutomationInterfaceID{}) { return nil, errors.New("outgoing event IID must be a non-zero custom interface IID") }
	nameIDs := make(map[string]int32)
	memberByID := make(map[int32]NativeAutomationEventMember, len(members))
	for _, member := range members {
		name := strings.TrimSpace(member.Name)
		if name == "" { return nil, errors.New("event member name cannot be empty") }
		if _, exists := memberByID[member.DISPID]; exists { return nil, fmt.Errorf("duplicate event DISPID %d", member.DISPID) }
		if _, exists := nameIDs[strings.ToLower(name)]; exists { return nil, fmt.Errorf("duplicate event name %q", name) }
		member.Name = name
		member.Parameters = append([]NativeAutomationEventParameter(nil), member.Parameters...)
		memberByID[member.DISPID] = member
		nameIDs[strings.ToLower(name)] = member.DISPID
		parameterNames := make(map[string]struct{})
		parameterIDs := make(map[int32]struct{})
		for parameterIndex := range member.Parameters {
			parameter := &member.Parameters[parameterIndex]
			direction, directionErr := normalizeNativeAutomationEventParameterDirection(parameter.Direction)
			if directionErr != nil {
				return nil, fmt.Errorf("event %q parameter %q: %w", name, parameter.Name, directionErr)
			}
			parameter.Direction = direction
			if parameter.HasDefault && variantContainsObjectReference(parameter.Default) {
				return nil, fmt.Errorf("event %q parameter %q has an unsupported object-reference default", name, parameter.Name)
			}
			if parameter.HasDefault {
				parameter.Default = parameter.Default.Clone()
			} else {
				// An unset default is semantically absent; do not retain or
				// clone an irrelevant borrowed object reference.
				parameter.Default = Variant{}
			}
			parameterName := strings.TrimSpace(parameter.Name)
			if _, exists := parameterIDs[parameter.DISPID]; exists { return nil, fmt.Errorf("event %q has duplicate parameter DISPID %d", name, parameter.DISPID) }
			parameterIDs[parameter.DISPID] = struct{}{}
			if parameterName == "" { return nil, fmt.Errorf("event %q has an empty parameter name", name) }
			key := strings.ToLower(parameterName)
			if _, exists := parameterNames[key]; exists { return nil, fmt.Errorf("event %q has duplicate parameter name %q", name, parameterName) }
			parameterNames[key] = struct{}{}
			// Keep the copied metadata canonical so lookup indexes and the
			// parameter metadata later exposed to callers use the same name.
			parameter.Name = parameterName
		}
		memberByID[member.DISPID] = member
	}
	return newNativeAutomationEventSink(nativeCOMGUID(outgoingIID), handler, nameIDs, memberByID)
}

func newNativeAutomationEventSink(outgoingIID nativeCOMGUID, handler NativeAutomationEventHandler, nameIDs map[string]int32, members map[int32]NativeAutomationEventMember) (*NativeAutomationEventSink, error) {
	if handler == nil { return nil, errors.New("nil COM event handler") }
	if outgoingIID == nativeCOMIIDUnknown || outgoingIID == nativeCOMIIDDispatch { return nil, errors.New("outgoing event IID must be a custom interface IID") }
	// Validate all fallible metadata before allocating native memory.
	normalizedNames := make(map[string]int32, len(nameIDs))
	for name, id := range nameIDs {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" { return nil, errors.New("event name cannot be empty") }
		if _, exists := normalizedNames[key]; exists {
			return nil, fmt.Errorf("duplicate event or parameter name %q", name)
		}
		normalizedNames[key] = id
	}
	parameterNameIDs := make(map[int32]map[string]int32, len(members))
	for memberID, member := range members {
		parameterIDs := make(map[string]int32, len(member.Parameters))
		for _, parameter := range member.Parameters {
			parameterIDs[strings.ToLower(parameter.Name)] = parameter.DISPID
		}
		parameterNameIDs[memberID] = parameterIDs
	}
	var objectStorage unsafe.Pointer
	objectAllocErr := runNativeAutomationCallback("allocate native event sink object", func() error {
		var err error
		objectStorage, err = nativeEventAllocCall(24)
		return err
	})
	if objectAllocErr != nil {
		return nil, cleanupNativeAutomationEventSinkAllocations(objectStorage, nil, objectAllocErr)
	}
	var vtableStorage unsafe.Pointer
	vtableAllocErr := runNativeAutomationCallback("allocate native event sink vtable", func() error {
		var err error
		vtableStorage, err = nativeEventAllocCall(7 * unsafe.Sizeof(uintptr(0)))
		return err
	})
	if vtableAllocErr != nil {
		return nil, cleanupNativeAutomationEventSinkAllocations(objectStorage, vtableStorage, vtableAllocErr)
	}
	object := uintptr(objectStorage)
	vtable := uintptr(vtableStorage)
	slots := unsafe.Slice((*uintptr)(vtableStorage), 7)
	slots[0] = nativeEventQueryInterfaceCallback
	slots[1] = nativeEventAddRefCallback
	slots[2] = nativeEventReleaseCallback
	slots[3] = nativeEventGetTypeInfoCountCallback
	slots[4] = nativeEventGetTypeInfoCallback
	slots[5] = nativeEventGetIDsOfNamesCallback
	slots[6] = nativeEventInvokeCallback
	*(*uintptr)(objectStorage) = vtable
	state := &nativeAutomationEventSinkState{
		pointer: object, objectStorage: objectStorage, vtable: vtable, vtableStorage: vtableStorage,
		handler: handler, outgoingIID: outgoingIID, nameIDs: normalizedNames,
		members: members, parameterNameIDs: parameterNameIDs,
	}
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
	if sink.closed || sink.closing || sink.pointer == 0 { return 0 }
	// A failed final Release may leave a retryable registry entry after the
	// COM reference count has reached zero. Its native vtable may already be
	// partially freed, so never expose that address as a callable interface.
	state := nativeEventState(sink.pointer)
	if state == nil || state.refs.Load() == 0 { return 0 }
	return sink.pointer
}

// SupportsOutgoingInterface reports whether this sink accepts the given
// connection-point outgoing IID in QueryInterface.
func (sink *NativeAutomationEventSink) SupportsOutgoingInterface(iid NativeAutomationInterfaceID) bool {
	if sink == nil { return false }
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.closed || sink.closing || sink.pointer == 0 { return false }
	state := nativeEventState(sink.pointer)
	return state != nil && state.refs.Load() != 0 && state.outgoingIID == nativeCOMGUID(iid)
}

// AddRefPointer pins the native sink across an apartment handoff or Advise call.
// The caller must balance the returned pointer with ReleasePointer.
func (sink *NativeAutomationEventSink) AddRefPointer() (uintptr, error) {
	if sink == nil { return 0, errors.New("nil COM event sink") }
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.closed || sink.closing || sink.pointer == 0 { return 0, errors.New("COM event sink is closed or closing") }
	if nativeEventAddRef(sink.pointer) == 0 { return 0, errors.New("COM event sink AddRef failed") }
	sink.outstandingReferences++
	return sink.pointer, nil
}

// AcquireLease acquires a temporary COM reference with an independently tracked
// identity. Prefer this API when ownership can be passed across callbacks or
// goroutines; the legacy AddRefPointer/ReleasePointer pair cannot distinguish
// two leases that share the same COM interface pointer.
func (sink *NativeAutomationEventSink) AcquireLease() (*NativeAutomationEventSinkLease, error) {
	pointer, err := sink.AddRefPointer()
	if err != nil { return nil, err }
	return &NativeAutomationEventSinkLease{sink: sink, pointer: pointer}, nil
}

// Pointer returns the interface pointer owned by this lease, or zero after
// Release has been attempted. The pointer is borrowed; callers must not release
// it independently.
func (lease *NativeAutomationEventSinkLease) Pointer() uintptr {
	if lease == nil { return 0 }
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.released { return 0 }
	return lease.pointer
}

// Release relinquishes this exact lease. A failed native Release is transferred
// to the sink's retry queue, so the lease is considered consumed and cannot be
// used to decrement another outstanding reference.
func (lease *NativeAutomationEventSinkLease) Release() error {
	if lease == nil { return errors.New("nil COM event sink lease") }
	lease.mu.Lock()
	if lease.released {
		lease.mu.Unlock()
		return errors.New("COM event sink lease has already been released")
	}
	lease.released = true
	sink, pointer := lease.sink, lease.pointer
	lease.pointer = 0
	lease.mu.Unlock()
	if sink == nil { return errors.New("COM event sink lease has no owner") }
	return sink.ReleasePointer(pointer)
}

// ReleasePointer releases a temporary reference returned by AddRefPointer.
// A failed release is retained by the sink and retried by Close; callers must
// propagate the error so teardown does not silently report success.
func (sink *NativeAutomationEventSink) ReleasePointer(pointer uintptr) error {
	if pointer == 0 { return nil }
	if sink == nil { return errors.New("nil COM event sink while releasing temporary reference") }
	sink.mu.Lock()
	if pointer != sink.pointer {
		sink.mu.Unlock()
		return errors.New("temporary COM event sink reference does not belong to this sink")
	}
	if sink.outstandingReferences == 0 {
		sink.mu.Unlock()
		return errors.New("COM event sink has no outstanding temporary reference to release")
	}
	// Reserve this lease before dropping the lock. Concurrent duplicate
	// ReleasePointer calls cannot consume the same AddRef twice.
	sink.outstandingReferences--
	sink.activeReleases++
	sink.mu.Unlock()

	_, releaseErr := nativeEventSinkTemporaryReleaseCall(pointer)
	sink.mu.Lock()
	if releaseErr != nil {
		// Every entry represents a distinct AddRef, even when multiple
		// references share the same interface pointer.
		sink.pendingReleases = append(sink.pendingReleases, pointer)
	}
	sink.activeReleases--
	sink.mu.Unlock()
	runtime.KeepAlive(sink)
	if releaseErr != nil {
		return fmt.Errorf("release temporary COM event sink reference: %w", releaseErr)
	}
	return nil
}

// Close releases the sink's initial COM reference. An active connection point
// subscription holds its own AddRef until Unadvise succeeds.
func (sink *NativeAutomationEventSink) Close() error {
	if sink == nil { return nil }
	sink.mu.Lock()
	if sink.closed { sink.mu.Unlock(); return nil }
	if sink.closing {
		sink.mu.Unlock()
		return errors.New("COM event sink Close is already in progress")
	}
	if sink.activeReleases != 0 || sink.outstandingReferences != 0 {
		sink.mu.Unlock()
		return errors.New("COM event sink still has outstanding temporary references")
	}
	pointer := sink.pointer
	if pointer == 0 {
		sink.closed = true
		sink.mu.Unlock()
		return nil
	}
	sink.closing = true
	sink.mu.Unlock()

	// Drain failed temporary-reference releases before dropping the initial
	// owner reference. If any retry fails, keep the wrapper open and retryable.
	for {
		sink.mu.Lock()
		if len(sink.pendingReleases) == 0 {
			sink.mu.Unlock()
			break
		}
		pendingPointer := sink.pendingReleases[0]
		sink.mu.Unlock()

		if _, err := nativeEventSinkTemporaryReleaseCall(pendingPointer); err != nil {
			sink.mu.Lock()
			sink.closing = false
			sink.mu.Unlock()
			runtime.KeepAlive(sink)
			return fmt.Errorf("retry temporary COM event sink reference release: %w", err)
		}
		// Remove only the reference whose Release just succeeded. If a later
		// release fails, already-released entries must not be decremented twice.
		sink.mu.Lock()
		if len(sink.pendingReleases) != 0 {
			sink.pendingReleases = sink.pendingReleases[1:]
		}
		sink.mu.Unlock()
	}

	if err := nativeEventRetryPendingExceptionBSTRCleanup(); err != nil {
		sink.mu.Lock()
		sink.closing = false
		sink.mu.Unlock()
		runtime.KeepAlive(sink)
		return fmt.Errorf("retry pending EXCEPINFO BSTR cleanup: %w", err)
	}

	_, releaseErr := nativeEventSinkOwnerReleaseCall(pointer)
	sink.mu.Lock()
	if releaseErr == nil {
		sink.closed = true
		sink.pointer = 0
	}
	sink.closing = false
	sink.mu.Unlock()
	runtime.KeepAlive(sink)
	if releaseErr != nil {
		return fmt.Errorf("release COM event sink initial reference: %w", releaseErr)
	}
	return nil
}
