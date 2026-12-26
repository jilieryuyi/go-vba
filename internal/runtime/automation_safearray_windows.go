//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"sync"
	"unsafe"
)

var (
	procSafeArrayCreate     = oleaut32Variant.NewProc("SafeArrayCreate")
	procSafeArrayDestroy    = oleaut32Variant.NewProc("SafeArrayDestroy")
	procSafeArrayPutElement = oleaut32Variant.NewProc("SafeArrayPutElement")
	procSafeArrayAccessData = oleaut32Variant.NewProc("SafeArrayAccessData")
	procSafeArrayUnaccessData = oleaut32Variant.NewProc("SafeArrayUnaccessData")
	procSafeArrayGetElement = oleaut32Variant.NewProc("SafeArrayGetElement")
	procSafeArrayGetDim     = oleaut32Variant.NewProc("SafeArrayGetDim")
	procSafeArrayGetLBound  = oleaut32Variant.NewProc("SafeArrayGetLBound")
	procSafeArrayGetUBound  = oleaut32Variant.NewProc("SafeArrayGetUBound")
	procGetCurrentThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		hr, _, _ := procSafeArrayDestroy.Call(pointer)
		return hr
	}
	safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
		dimensions, _, _ := procSafeArrayGetDim.Call(pointer)
		return dimensions, 0
	}
	safeArrayGetLBoundCall = func(pointer uintptr, dimension uintptr, lower unsafe.Pointer) uintptr {
		hr, _, _ := procSafeArrayGetLBound.Call(pointer, dimension, uintptr(lower))
		return hr
	}
	safeArrayGetUBoundCall = func(pointer uintptr, dimension uintptr, upper unsafe.Pointer) uintptr {
		hr, _, _ := procSafeArrayGetUBound.Call(pointer, dimension, uintptr(upper))
		return hr
	}
	safeArrayGetElementCall = func(pointer uintptr, indices unsafe.Pointer, value unsafe.Pointer) uintptr {
		hr, _, _ := procSafeArrayGetElement.Call(pointer, uintptr(indices), uintptr(value))
		return hr
	}
	safeArrayPutElementCall = func(pointer uintptr, indices unsafe.Pointer, value unsafe.Pointer) uintptr {
		hr, _, _ := procSafeArrayPutElement.Call(pointer, uintptr(indices), uintptr(value))
		return hr
	}
	safeArrayCreateCall = func(vartype, dimensions uintptr, bounds unsafe.Pointer) (uintptr, error) {
		pointer, _, callErr := procSafeArrayCreate.Call(vartype, dimensions, uintptr(bounds))
		if pointer == 0 && callErr != syscall.Errno(0) {
			return 0, fmt.Errorf("SafeArrayCreate: %w", callErr)
		}
		return pointer, nil
	}
)

type nativeSAFEARRAYBOUND struct {
	elements uint32
	lower    int32
}

// NativeAutomationSafeArray owns a SAFEARRAY(VARIANT). The portable value
// model uses row-major element order; COM bounds are translated at the edge.
type NativeAutomationSafeArray struct {
	pointer       uintptr
	closed        bool
	closing       bool
	activeReads   int
	readDrain     chan struct{}
	closeWait              bool
	closeDone              chan struct{}
	closeCallbackThreadID uint32
	resource               *AutomationResource
	closeMu                sync.Mutex
	cleanupMu              sync.Mutex
	cleanupRetrying        bool
	pendingScopes          []*AutomationResourceScope
	readThreads            map[uint32]int
}

func clearTemporaryNativeVariant(value *nativeVARIANTARGLayout, label string) error {
	if value == nil {
		return nil
	}
	var clearErr error
	callbackErr := runNativeAutomationCallback("VariantClear "+label, func() error {
		hr := variantClearCall(unsafe.Pointer(value))
		if int32(uint32(hr)) < 0 {
			clearErr = fmt.Errorf("VariantClear %s failed with HRESULT %#x", label, uint32(hr))
		}
		return nil
	})
	runtime.KeepAlive(value)
	return errors.Join(clearErr, callbackErr)
}

func (array *NativeAutomationSafeArray) retainVariantCleanup(scope *AutomationResourceScope) {
	if array == nil || scope == nil {
		return
	}
	array.cleanupMu.Lock()
	array.pendingScopes = append(array.pendingScopes, scope)
	array.cleanupMu.Unlock()
}

func (array *NativeAutomationSafeArray) retryVariantCleanups() error {
	if array == nil {
		return nil
	}
	array.cleanupMu.Lock()
	if array.cleanupRetrying {
		array.cleanupMu.Unlock()
		return ErrAutomationResourceCleanupInProgress
	}
	array.cleanupRetrying = true
	pending := array.pendingScopes
	array.pendingScopes = nil
	array.cleanupMu.Unlock()

	for {
		var result error
		var failed []*AutomationResourceScope
		for i := len(pending) - 1; i >= 0; i-- {
			if err := pending[i].Close(); err != nil {
				result = errors.Join(result, fmt.Errorf("temporary VARIANT cleanup %d: %w", i, err))
				failed = append(failed, pending[i])
			}
		}
		for left, right := 0, len(failed)-1; left < right; left, right = left+1, right-1 {
			failed[left], failed[right] = failed[right], failed[left]
		}

		array.cleanupMu.Lock()
		if len(failed) != 0 {
			array.pendingScopes = append(failed, array.pendingScopes...)
		}
		if result != nil {
			array.cleanupRetrying = false
			array.cleanupMu.Unlock()
			return result
		}
		pending = array.pendingScopes
		array.pendingScopes = nil
		if len(pending) == 0 {
			array.cleanupRetrying = false
			array.cleanupMu.Unlock()
			return nil
		}
		array.cleanupMu.Unlock()
	}
}

// nativeSafeArrayBounds converts portable bounds to the reversed
// SAFEARRAYBOUND order expected by SafeArrayCreate.
func nativeSafeArrayBounds(portable []ArrayBound) ([]nativeSAFEARRAYBOUND, error) {
	if len(portable) == 0 {
		return nil, fmt.Errorf("SAFEARRAY requires at least one dimension")
	}
	if len(portable) > maxArrayDimensions {
		return nil, fmt.Errorf("SAFEARRAY rank %d exceeds runtime limit of %d dimensions", len(portable), maxArrayDimensions)
	}
	if _, err := arrayElementCount(portable); err != nil {
		return nil, fmt.Errorf("invalid SAFEARRAY bounds: %w", err)
	}
	bounds := make([]nativeSAFEARRAYBOUND, len(portable))
	for i := range portable {
		bound := portable[len(portable)-1-i]
		if bound.Lower < -2147483648 || bound.Lower > 2147483647 ||
			bound.Upper < -2147483648 || bound.Upper > 2147483647 {
			return nil, fmt.Errorf("SAFEARRAY bound %d cannot be represented by Windows LONG", len(portable)-1-i)
		}
		// Check ordering before unsigned subtraction. Reversed extreme LONG
		// endpoints can otherwise wrap to a small, apparently valid count.
		if bound.Upper < bound.Lower {
			return nil, fmt.Errorf("SAFEARRAY bound %d has upper limit below lower limit", len(portable)-1-i)
		}
		count := uint64(bound.Upper) - uint64(bound.Lower) + 1
		if count == 0 || count > uint64(^uint32(0)) {
			return nil, fmt.Errorf("SAFEARRAY bound %d element count cannot be represented by Windows ULONG", len(portable)-1-i)
		}
		bounds[i] = nativeSAFEARRAYBOUND{elements: uint32(count), lower: int32(bound.Lower)}
	}
	return bounds, nil
}

// BuildNativeAutomationSafeArray creates and populates a native SAFEARRAY.
// Element values are copied by SafeArrayPutElement; the array owns its copies.
// Nested construction scopes are registered with the parent before allocation,
// so every failure path remains covered by the parent's cleanup transaction.
func BuildNativeAutomationSafeArray(value AutomationValue, scope *AutomationResourceScope) (*NativeAutomationSafeArray, error) {
	if scope == nil {
		return nil, fmt.Errorf("nil Automation resource scope")
	}
	if err := value.Validate(); err != nil {
		return nil, err
	}
	if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
		return nil, fmt.Errorf("SAFEARRAY builder requires VT_ARRAY|VT_VARIANT, got %#x", value.VARTYPE)
	}
	items := value.Value.([]AutomationValue)
	if len(value.Bounds) == 0 {
		return &NativeAutomationSafeArray{}, nil
	}
	bounds, err := nativeSafeArrayBounds(value.Bounds)
	if err != nil {
		return nil, err
	}
	// Keep the complete recursive construction transaction alive. Nested
	// descriptors and temporary VARIANTs are registered into this same scope;
	// Close must not begin cleanup between their allocation and registration.
	releaseUse, err := scope.BeginUse()
	if err != nil {
		// A close request is a terminal admission boundary. Do not wait for
		// cleanup callbacks here: they may be waiting on the caller that is
		// attempting this construction, and no allocation has begun.
		return nil, fmt.Errorf("begin SAFEARRAY construction scope use: %w", err)
	}
	defer releaseUse()
	if err := procSafeArrayCreate.Find(); err != nil {
		return nil, err
	}
	var pointer uintptr
	var createErr error
	callbackErr := runNativeAutomationCallback("SafeArrayCreate", func() error {
		pointer, createErr = safeArrayCreateCall(uintptr(AutomationVTVariant), uintptr(uint16(len(bounds))), unsafe.Pointer(&bounds[0]))
		return createErr
	})
	runtime.KeepAlive(bounds)
	if callbackErr != nil {
		if pointer == 0 {
			return nil, callbackErr
		}
		// A provider may return both a descriptor and an error. Once a
		// non-NULL descriptor is returned, ownership must still be recorded
		// so the caller's scope can destroy it even though construction failed.
		orphan := &NativeAutomationSafeArray{pointer: pointer}
		resource, ownErr := scope.Own(orphan.Close)
		if ownErr == nil {
			orphan.resource = resource
		}
		return nil, errors.Join(callbackErr, ownErr)
	}
	if pointer == 0 {
		return nil, fmt.Errorf("SafeArrayCreate returned NULL")
	}
	result := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(result.Close)
	if err != nil {
		// Own already attempted cleanup. If that cleanup failed, the scope
		// retains the resource for a later Close retry; retrying here would
		// invoke SafeArrayDestroy twice in the same construction path.
		return nil, err
	}
	result.resource = resource
	for flatIndex, item := range items {
		indices := safeArrayIndices(flatIndex, value.Bounds)
		var native nativeVARIANTARGLayout
		if item.VARTYPE&AutomationVTArray != 0 {
			// A VARIANT element may itself contain a SAFEARRAY. Build the
			// nested descriptor recursively, then transfer it into the
			// temporary VARIANT. SafeArrayPutElement performs VariantCopy;
			// clearing the temporary below releases our original nested
			// descriptor while the outer array retains its independent copy.
			if item.VARTYPE != AutomationVTArray|AutomationVTVariant {
				return nil, fmt.Errorf("marshal SAFEARRAY element %d: unsupported nested array VARTYPE %#x", flatIndex, item.VARTYPE)
			}
			// Build the nested descriptor in a short-lived child scope. The
			// outer construction holds a lease on its scope, and Disown
			// correctly rejects ownership changes while that scope is in use.
			// Isolating the nested descriptor lets us transfer it into this
			// temporary VARIANT without weakening the parent scope's lease.
			nestedScope := &AutomationResourceScope{}
			// Register the child scope before allocating anything inside it.
			// On recursive construction or transfer failure, the parent LIFO
			// close pass releases child resources before the outer descriptor.
			if _, ownErr := scope.Own(nestedScope.Close); ownErr != nil {
				return nil, fmt.Errorf("retain nested SAFEARRAY scope %d: %w", flatIndex, ownErr)
			}
			nested, err := BuildNativeAutomationSafeArray(item, nestedScope)
			if err != nil {
				// The parent already owns nestedScope.Close for a later retry,
				// but attempt child cleanup now so a failed recursive build does
				// not leave its descriptor alive until the parent is closed.
				closeErr := nestedScope.Close()
				return nil, errors.Join(
					fmt.Errorf("marshal nested SAFEARRAY element %d: %w", flatIndex, err),
					func() error {
						if closeErr == nil { return nil }
						return fmt.Errorf("close failed nested SAFEARRAY scope %d: %w", flatIndex, closeErr)
					}(),
				)
			}
			nestedPointer, err := nested.TransferToVariant()
			if err != nil {
				return nil, fmt.Errorf("transfer nested SAFEARRAY element %d: %w", flatIndex, err)
			}
			if err := nestedScope.Close(); err != nil {
				// Transfer has already moved the descriptor into native.
				// Clear it before returning so ownership is not abandoned.
				native.vt = uint16(item.VARTYPE)
				binary.LittleEndian.PutUint64(native.unionBytes(), uint64(nestedPointer))
				_, retainErr := scope.Own(func() error {
					return clearTemporaryNativeVariant(&native, fmt.Sprintf("nested SAFEARRAY element %d", flatIndex))
				})
				return nil, errors.Join(
					fmt.Errorf("close nested SAFEARRAY construction scope: %w", err),
					retainErr,
				)
			}
			native.vt = uint16(item.VARTYPE)
			binary.LittleEndian.PutUint64(native.unionBytes(), uint64(nestedPointer))
		} else if err := populateNativeAutomationVariantArg(item, &native); err != nil {
			return nil, fmt.Errorf("marshal SAFEARRAY element %d: %w", flatIndex, err)
		}
		temporary, ownErr := scope.Own(func() error {
			return clearTemporaryNativeVariant(&native, fmt.Sprintf("temporary SAFEARRAY element %d", flatIndex))
		})
		if ownErr != nil {
			// Own already attempted cleanup for a closed scope. A failed
			// late registration remains retained by the scope for a later
			// Close retry; clearing here would retry the same VARIANT twice.
			return nil, ownErr
		}
		var hr uintptr
		putErr := runNativeAutomationCallback("SafeArrayPutElement", func() error {
			hr = safeArrayPutElementCall(pointer, unsafe.Pointer(&indices[0]), unsafe.Pointer(&native))
			if int32(uint32(hr)) < 0 {
				return fmt.Errorf("SafeArrayPutElement element %d failed with HRESULT %#x", flatIndex, uint32(hr))
			}
			return nil
		})
		runtime.KeepAlive(indices)
		runtime.KeepAlive(&native)
		clearErr := temporary.Close()
		if putErr != nil || clearErr != nil {
			return nil, errors.Join(putErr, clearErr)
		}
	}
	return result, nil
}

func safeArrayIndices(flat int, bounds []ArrayBound) []int32 {
	// Portable bounds are ordered left-to-right (most significant first),
	// while SafeArrayGetElement/PutElement require rgIndices[0] to contain
	// the right-most (least significant) dimension.
	indices := make([]int32, len(bounds))
	remaining := flat
	for dimension := len(bounds) - 1; dimension >= 0; dimension-- {
		width := int(bounds[dimension].Upper - bounds[dimension].Lower + 1)
		offset := 0
		if width > 0 {
			offset = remaining % width
			remaining /= width
		}
		indices[len(bounds)-1-dimension] = int32(bounds[dimension].Lower + int64(offset))
	}
	return indices
}

// TransferToVariant transfers destruction responsibility to VariantClear.
func (array *NativeAutomationSafeArray) TransferToVariant() (uintptr, error) {
	if array == nil {
		return 0, fmt.Errorf("SAFEARRAY is nil or closed")
	}
	// VariantClear may invoke arbitrary COM code. Keep the transfer owner on
	// one OS thread so a callback that re-enters Close is recognized.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	array.closeMu.Lock()
	if array.closed || array.closing {
		array.closeMu.Unlock()
		return 0, fmt.Errorf("SAFEARRAY is nil, closed, closing, or in use")
	}
	if array.pointer == 0 {
		array.closed = true
		array.closeMu.Unlock()
		return 0, nil
	}
	if array.resource == nil {
		array.closeMu.Unlock()
		return 0, fmt.Errorf("SAFEARRAY is not registered with an Automation resource scope")
	}
	// Reserve the descriptor against new readers while existing Element calls
	// finish. Transfer must serialize, not fail spuriously, with an in-flight
	// read that already holds a native descriptor pin.
	array.closing = true
	array.closeWait = true
	array.closeDone = make(chan struct{})
	if array.activeReads > 0 && array.readThreads[nativeAutomationCurrentThreadID()] > 0 {
		array.closing = false
		array.closeWait = false
		close(array.closeDone)
		array.closeDone = nil
		array.closeMu.Unlock()
		return 0, fmt.Errorf("SAFEARRAY is in use by the current COM callback")
	}
	var drained <-chan struct{}
	if array.activeReads > 0 {
		drained = array.readDrain
	}
	array.closeMu.Unlock()
	if drained != nil {
		<-drained
	}

	// Element may have retained failed temporary-VARIANT cleanup while its
	// read pin was active. Drain those obligations before detaching the
	// descriptor; otherwise the wrapper could be abandoned with live native
	// references that VariantClear cannot reach.
	array.closeMu.Lock()
	array.closeCallbackThreadID = nativeAutomationCurrentThreadID()
	array.closeMu.Unlock()
	cleanupErr := array.retryVariantCleanups()

	array.closeMu.Lock()
	array.closeCallbackThreadID = 0
	if cleanupErr != nil {
		array.closing = false
		array.closeWait = false
		if array.closeDone != nil {
			close(array.closeDone)
			array.closeDone = nil
		}
		array.closeMu.Unlock()
		return 0, cleanupErr
	}
	if array.closed || array.pointer == 0 {
		array.closing = false
		array.closeWait = false
		if array.closeDone != nil {
			close(array.closeDone)
			array.closeDone = nil
		}
		array.closeMu.Unlock()
		return 0, fmt.Errorf("SAFEARRAY is nil, closed, closing, or in use")
	}
	if err := array.resource.Disown(); err != nil {
		array.closing = false
		array.closeWait = false
		if array.closeDone != nil {
			close(array.closeDone)
			array.closeDone = nil
		}
		array.closeMu.Unlock()
		return 0, err
	}
	pointer := array.pointer
	array.pointer = 0
	array.closed = true
	array.closing = false
	array.closeWait = false
	if array.closeDone != nil {
		close(array.closeDone)
		array.closeDone = nil
	}
	array.closeMu.Unlock()
	return pointer, nil
}

// Pointer returns the SAFEARRAY pointer for a synchronous Automation call.
func (array *NativeAutomationSafeArray) Pointer() uintptr {
	if array == nil { return 0 }
	array.closeMu.Lock()
	defer array.closeMu.Unlock()
	if array.closed || array.closing { return 0 }
	return array.pointer
}

// readNativeSafeArrayBounds returns bounds in the portable model's dimension
// order. SAFEARRAY APIs number dimensions from the rightmost dimension.
func readNativeSafeArrayBounds(pointer uintptr) ([]ArrayBound, error) {
	if pointer == 0 {
		return nil, fmt.Errorf("nil SAFEARRAY pointer")
	}
	var dims uintptr
	if err := runNativeAutomationCallback("SafeArrayGetDim", func() error {
		dims, _ = safeArrayGetDimCall(pointer)
		return nil
	}); err != nil {
		return nil, err
	}
	if dims == 0 {
		return nil, fmt.Errorf("SafeArrayGetDim returned zero dimensions")
	}
	if dims > uintptr(maxArrayDimensions) {
		return nil, fmt.Errorf("SafeArrayGetDim returned invalid dimension count %d (maximum %d)", dims, maxArrayDimensions)
	}
	bounds := make([]ArrayBound, int(dims))
	for dimension := uint32(1); dimension <= uint32(dims); dimension++ {
		var lower, upper int32
		var hr1 uintptr
		if err := runNativeAutomationCallback("SafeArrayGetLBound", func() error {
			hr1 = safeArrayGetLBoundCall(pointer, uintptr(dimension), unsafe.Pointer(&lower))
			return nil
		}); err != nil {
			return nil, fmt.Errorf("SafeArrayGetLBound dimension %d: %w", dimension, err)
		}
		if int32(uint32(hr1)) < 0 {
			return nil, fmt.Errorf("SafeArrayGetLBound dimension %d failed with HRESULT %#x", dimension, uint32(hr1))
		}
		var hr2 uintptr
		if err := runNativeAutomationCallback("SafeArrayGetUBound", func() error {
			hr2 = safeArrayGetUBoundCall(pointer, uintptr(dimension), unsafe.Pointer(&upper))
			return nil
		}); err != nil {
			return nil, fmt.Errorf("SafeArrayGetUBound dimension %d: %w", dimension, err)
		}
		if int32(uint32(hr2)) < 0 {
			return nil, fmt.Errorf("SafeArrayGetUBound dimension %d failed with HRESULT %#x", dimension, uint32(hr2))
		}
		if upper < lower {
			return nil, fmt.Errorf("SAFEARRAY dimension %d has invalid bounds %d..%d", dimension, lower, upper)
		}
		bounds[len(bounds)-int(dimension)] = ArrayBound{Lower: int64(lower), Upper: int64(upper)}
	}
	return bounds, nil
}

// Len returns the total number of elements represented by the SAFEARRAY.
// It returns zero when the native descriptor cannot be read or its size
// cannot be represented by the current Go architecture.
func (array *NativeAutomationSafeArray) Len() int {
	if array == nil {
		return 0
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	readThreadID := nativeAutomationCurrentThreadID()
	array.closeMu.Lock()
	if array.pointer == 0 || array.closed || array.closing {
		array.closeMu.Unlock()
		return 0
	}
	if array.activeReads == 0 {
		array.readDrain = make(chan struct{})
	}
	array.activeReads++
	if array.readThreads == nil {
		array.readThreads = make(map[uint32]int)
	}
	array.readThreads[readThreadID]++
	pointer := array.pointer
	array.closeMu.Unlock()

	bounds, boundsErr := readNativeSafeArrayBounds(pointer)
	var total int
	if boundsErr == nil {
		total, boundsErr = arrayElementCount(bounds)
	}
	if releaseErr := array.releaseRead(); releaseErr != nil {
		return 0
	}
	if boundsErr != nil {
		return 0
	}
	return total
}

// Element copies one VARIANT element using row-major coordinates.
func (array *NativeAutomationSafeArray) Element(flatIndex int) (AutomationValue, error) {
	return array.ElementWithScope(flatIndex, nil)
}

// ElementWithScope copies one VARIANT element and registers its temporary
// native cleanup with scope. When scope is nil, cleanup is attempted locally
// and retained by the SAFEARRAY if it fails.
func (array *NativeAutomationSafeArray) ElementWithScope(flatIndex int, scope *AutomationResourceScope) (AutomationValue, error) {
	return array.elementWithScope(flatIndex, scope, true)
}

func nativeAutomationCurrentThreadID() uint32 {
	id, _, _ := procGetCurrentThreadID.Call()
	return uint32(id)
}

// elementWithScope optionally acquires its own scope lease. Bulk decoders hold
// one outer lease across the complete traversal and disable per-element lease
// acquisition so a Close that begins between elements cannot reject the next
// read while the outer lease is still protecting the source VARIANT.
func (array *NativeAutomationSafeArray) elementWithScope(flatIndex int, scope *AutomationResourceScope, acquireScopeLease bool) (AutomationValue, error) {
	if array == nil {
		return AutomationValue{}, fmt.Errorf("SAFEARRAY is nil or closed")
	}
	// Keep this operation on one OS thread so a COM callback that re-enters
	// Close can be distinguished from an independent goroutine waiting for
	// the read to finish.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	readThreadID := nativeAutomationCurrentThreadID()

	// The source SAFEARRAY is commonly borrowed from a scope-owned VARIANT.
	// Keep every resource in that scope alive until this element has been
	// copied, decoded, and its temporary cleanup has been registered.
	var releaseScopeUse func()
	if scope != nil && acquireScopeLease {
		var err error
		releaseScopeUse, err = scope.BeginUse()
		if err != nil {
			// Wait out an in-flight close pass before deciding whether a late
			// element cleanup can be registered safely. A scope with retained
			// failed resources is not a fully closed scope.
			waitErr := scope.WaitForClose()
			status := scope.Status()
			if waitErr != nil || !status.CleanupComplete {
				return AutomationValue{}, errors.Join(
					fmt.Errorf("begin SAFEARRAY element scope use: %w", err),
					waitErr,
				)
			}
			releaseScopeUse = func() {}
		}
		defer releaseScopeUse()
	}

	// Pin the descriptor while native bounds/copy operations run, but do not
	// hold closeMu across them: SafeArrayGetElement may VariantCopy interface
	// values and invoke arbitrary COM AddRef implementations.
	array.closeMu.Lock()
	if array.closed || array.closing || array.pointer == 0 {
		array.closeMu.Unlock()
		return AutomationValue{}, fmt.Errorf("SAFEARRAY is nil or closed")
	}
	if array.activeReads == 0 {
		array.readDrain = make(chan struct{})
	}
	array.activeReads++
	if array.readThreads == nil {
		array.readThreads = make(map[uint32]int)
	}
	array.readThreads[readThreadID]++
	pointer := array.pointer
	array.closeMu.Unlock()

	bounds, boundsErr := readNativeSafeArrayBounds(pointer)
	if boundsErr != nil {
		return AutomationValue{}, errors.Join(boundsErr, array.releaseRead())
	}
	total, countErr := arrayElementCount(bounds)
	if countErr != nil {
		return AutomationValue{}, errors.Join(fmt.Errorf("invalid SAFEARRAY bounds: %w", countErr), array.releaseRead())
	}
	if flatIndex < 0 || flatIndex >= total {
		return AutomationValue{}, errors.Join(fmt.Errorf("SAFEARRAY element index %d is out of range", flatIndex), array.releaseRead())
	}
	indices := safeArrayIndices(flatIndex, bounds)
	var native nativeVARIANTARGLayout
	var hr uintptr
	callErr := runNativeAutomationCallback("SafeArrayGetElement", func() error {
		hr = safeArrayGetElementCall(pointer, unsafe.Pointer(&indices[0]), unsafe.Pointer(&native))
		if int32(uint32(hr)) < 0 {
			return fmt.Errorf("SafeArrayGetElement failed with HRESULT %#x", uint32(hr))
		}
		return nil
	})
	runtime.KeepAlive(indices)
	if callErr != nil {
		// A normal failed HRESULT guarantees no owned output VARIANT. A
		// recovered Go panic leaves the output buffer indeterminate. Keep the
		// parent descriptor pinned until that buffer has been cleared: a COM
		// callback may have re-entered Close while GetElement was in flight.
		var panicErr *NativeAutomationCallbackPanicError
		var cleanupErr error
		if errors.As(callErr, &panicErr) {
			cleanupScope := &AutomationResourceScope{}
			if _, ownErr := cleanupScope.Own(func() error {
				return clearTemporaryNativeVariant(&native, "panicked SAFEARRAY element read")
			}); ownErr != nil {
				cleanupErr = ownErr
			} else if closeErr := cleanupScope.Close(); closeErr != nil {
				if scope != nil {
					// automationValueFromNativeSafeArray uses a short-lived
					// descriptor wrapper. Keep failed element cleanup reachable
					// from the caller's durable scope, not that wrapper.
					_, retainErr := scope.Own(cleanupScope.Close)
					cleanupErr = errors.Join(closeErr, retainErr)
				} else {
					array.retainVariantCleanup(cleanupScope)
					cleanupErr = closeErr
				}
			}
		}
		readErr := array.releaseRead()
		return AutomationValue{}, errors.Join(callErr, cleanupErr, readErr)
	}
	// Register and decode the independent element copy before releasing the
	// parent read pin. If deferred parent destruction fails, do not abandon a
	// successfully copied VARIANT without first arranging its cleanup.
	cleanupScope := scope
	localScope := false
	if cleanupScope == nil {
		cleanupScope = &AutomationResourceScope{}
		localScope = true
	}
	if _, ownErr := cleanupScope.Own(func() error {
		return clearTemporaryNativeVariant(&native, "SAFEARRAY element")
	}); ownErr != nil {
		// Own attempts cleanup immediately when the scope is already closed.
		// Do not clear the same VARIANT a second time here.
		readErr := array.releaseRead()
		return AutomationValue{}, errors.Join(ownErr, readErr)
	}
	value, decodeErr := automationValueFromNativeVariantWithScopeLease(&native, cleanupScope, false)
	var clearErr error
	if localScope {
		clearErr = cleanupScope.Close()
		if clearErr != nil {
			array.retainVariantCleanup(cleanupScope)
		}
	}
	readErr := array.releaseRead()
	return value, errors.Join(decodeErr, clearErr, readErr)
}

// releaseRead drops a native descriptor pin. If Close was requested by a
// reentrant COM callback while the read was active, the final reader performs
// the deferred destruction after SafeArrayGetElement has returned.
func (array *NativeAutomationSafeArray) releaseRead() error {
	array.closeMu.Lock()
	if array.activeReads > 0 {
		array.activeReads--
	}
	threadID := nativeAutomationCurrentThreadID()
	if count := array.readThreads[threadID]; count > 1 {
		array.readThreads[threadID] = count - 1
	} else if count == 1 {
		delete(array.readThreads, threadID)
	}
	if array.activeReads == 0 && array.readDrain != nil {
		close(array.readDrain)
		array.readDrain = nil
	}
	finish := array.closing && !array.closeWait && array.activeReads == 0 && array.pointer != 0
	pointer := array.pointer
	array.closeMu.Unlock()
	if finish {
		return array.finishClose(pointer)
	}
	return nil
}

// Close destroys the owned SAFEARRAY exactly once.
func (array *NativeAutomationSafeArray) Close() error {
	if array == nil {
		return nil
	}
	// Keep the close owner on a stable OS thread so a COM callback that
	// re-enters Close can be distinguished from an independent caller.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	threadID := nativeAutomationCurrentThreadID()
	for {
		array.closeMu.Lock()
		if array.closed || array.pointer == 0 {
			array.closeMu.Unlock()
			return array.retryVariantCleanups()
		}
		if array.closing {
			if array.closeCallbackThreadID == threadID || array.readThreads[threadID] > 0 {
				array.closeMu.Unlock()
				return ErrAutomationResourceCleanupInProgress
			}
			done := array.closeDone
			array.closeMu.Unlock()
			if done == nil {
				return ErrAutomationResourceCleanupInProgress
			}
			<-done
			// The preceding attempt may have failed and retained ownership.
			// Re-enter Close to retry it rather than reporting false success.
			continue
		}
		array.closing = true
		array.closeWait = true
		array.closeDone = make(chan struct{})
		if array.activeReads > 0 && array.readThreads[threadID] > 0 {
			// A COM callback re-entered Close on the thread that owns the active
			// Element read. Defer destruction to releaseRead to avoid deadlock.
			array.closeWait = false
			array.closeMu.Unlock()
			return ErrAutomationResourceCleanupInProgress
		}
		pointer := array.pointer
		var drained <-chan struct{}
		if array.activeReads > 0 {
			drained = array.readDrain
		}
		array.closeMu.Unlock()
		if drained != nil {
			<-drained
		}
		return array.finishClose(pointer)
	}
}

// finishClose performs all potentially reentrant native cleanup without
// holding closeMu. closing reserves the pointer until the attempt commits.
func (array *NativeAutomationSafeArray) finishClose(pointer uintptr) error {
	// Only callbacks executing on this thread may treat a concurrent Close as
	// reentrant. Independent callers always wait on closeDone.
	array.closeMu.Lock()
	array.closeCallbackThreadID = nativeAutomationCurrentThreadID()
	array.closeMu.Unlock()
	// A temporary VARIANT may still own nested SAFEARRAY/interface references.
	// Do not destroy the parent descriptor until every such temporary has been
	// cleared successfully; otherwise a failed clear can leave ownership split
	// across a destroyed parent and a retryable temporary.
	if cleanupErr := array.retryVariantCleanups(); cleanupErr != nil {
		array.closeMu.Lock()
		array.closing = false
		array.closeWait = false
		array.closeCallbackThreadID = 0
		if array.closeDone != nil {
			close(array.closeDone)
			array.closeDone = nil
		}
		array.closeMu.Unlock()
		return cleanupErr
	}

	var destroyErr error
	callbackErr := runNativeAutomationCallback("SafeArrayDestroy", func() error {
		hr := safeArrayDestroyCall(pointer)
		if int32(uint32(hr)) < 0 {
			destroyErr = fmt.Errorf("SafeArrayDestroy failed with HRESULT %#x", uint32(hr))
		}
		return nil
	})
	if callbackErr != nil {
		destroyErr = errors.Join(destroyErr, callbackErr)
	}

	array.closeMu.Lock()
	if destroyErr == nil && array.pointer == pointer {
		array.pointer = 0
		array.closed = true
	}
	array.closing = false
	array.closeWait = false
	array.closeCallbackThreadID = 0
	if array.closeDone != nil {
		close(array.closeDone)
		array.closeDone = nil
	}
	array.closeMu.Unlock()
	return destroyErr
}

// NativeSAFEARRAYBoundSize reports the Windows SAFEARRAYBOUND ABI size.
func NativeSAFEARRAYBoundSize() uintptr { return unsafe.Sizeof(nativeSAFEARRAYBOUND{}) }
