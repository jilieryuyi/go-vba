//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	oleaut32Variant  = syscall.NewLazyDLL("oleaut32.dll")
	procVariantClear = oleaut32Variant.NewProc("VariantClear")
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		hr, _, _ := procVariantClear.Call(uintptr(pointer))
		return hr
	}
)

// nativeVARIANTARGLayout is the 24-byte Windows/amd64 VARIANT ABI layout.
type nativeVARIANTARGLayout struct {
	vt        uint16
	reserved  [3]uint16
	alignment uint64
	unionTail [8]byte
}

func (value *nativeVARIANTARGLayout) unionBytes() []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(&value.alignment)), 16)
}

// NativeAutomationVariantArg owns one native VARIANTARG.
type NativeAutomationVariantArg struct {
	layout      nativeVARIANTARGLayout
	mu          sync.Mutex
	initialized bool
	closing     bool
}

// BuildNativeAutomationVariantArg converts a validated scalar, BSTR, or native COM reference.
// BSTR ownership transfers to VariantClear and is tied to scope lifetime.
func BuildNativeAutomationVariantArg(value AutomationValue, scope *AutomationResourceScope) (*NativeAutomationVariantArg, error) {
	if scope == nil {
		return nil, fmt.Errorf("nil Automation resource scope")
	}
	result := &NativeAutomationVariantArg{initialized: true}
	if err := populateNativeAutomationVariantArg(value, &result.layout); err != nil {
		return nil, err
	}
	if _, err := scope.Own(result.Clear); err != nil {
		// Own attempts cleanup immediately when the scope is already closed.
		// A failed late registration remains retained by the scope for retry;
		// clearing here would issue a second VariantClear for the same VARIANT.
		return nil, err
	}
	return result, nil
}

func populateNativeAutomationVariantArg(value AutomationValue, layout *nativeVARIANTARGLayout) error {
	if err := value.Validate(); err != nil {
		return err
	}
	if value.VARTYPE&AutomationVTByRef != 0 || value.VARTYPE&AutomationVTArray != 0 {
		return fmt.Errorf("native VARIANTARG marshalling does not yet support VARTYPE %#x", value.VARTYPE)
	}
	if value.VARTYPE == AutomationVTDecimal {
		if err := writeNativeAutomationDecimal(unsafe.Pointer(layout), value.Value.(string)); err != nil { return err }
		binary.LittleEndian.PutUint16(unsafe.Slice((*byte)(unsafe.Pointer(layout)), 2), uint16(AutomationVTDecimal))
		return nil
	}
	layout.vt = uint16(value.VARTYPE)
	union := layout.unionBytes()
	switch value.VARTYPE {
	case AutomationVTEmpty, AutomationVTNull:
	case AutomationVTError, AutomationVTI4:
		binary.LittleEndian.PutUint32(union[:4], uint32(value.Value.(int32)))
	case AutomationVTBool:
		var raw uint16
		if value.Value.(bool) {
			raw = 0xffff
		}
		binary.LittleEndian.PutUint16(union[:2], raw)
	case AutomationVTUI1:
		union[0] = value.Value.(uint8)
	case AutomationVTI2:
		binary.LittleEndian.PutUint16(union[:2], uint16(value.Value.(int16)))
	case AutomationVTI8, AutomationVTCurrency:
		binary.LittleEndian.PutUint64(union, uint64(value.Value.(int64)))
	case AutomationVTR4:
		binary.LittleEndian.PutUint32(union[:4], math.Float32bits(value.Value.(float32)))
	case AutomationVTR8:
		binary.LittleEndian.PutUint64(union, math.Float64bits(value.Value.(float64)))
	case AutomationVTDate:
		date, err := automationTimeToOLEDate(value.Value.(time.Time))
		if err != nil {
			return err
		}
		binary.LittleEndian.PutUint64(union, math.Float64bits(date))
	case AutomationVTBSTR:
		bstr, err := AutomationValueToBSTR(value)
		if err != nil {
			return err
		}
		native, err := AllocNativeAutomationBSTR(bstr)
		if err != nil {
			return err
		}
		ptr, err := native.TransferToVariant()
		if err != nil {
			_ = native.Close()
			return err
		}
		binary.LittleEndian.PutUint64(union, uint64(ptr))
	case AutomationVTDispatch:
		if value.Value == nil {
			break
		}
		reference, ok := value.Value.(*NativeAutomationDispatchReference)
		if !ok {
			return fmt.Errorf("VT_DISPATCH native marshalling requires *NativeAutomationDispatchReference, got %T", value.Value)
		}
		pointer, err := reference.AddRefPointer()
		if err != nil {
			return fmt.Errorf("VT_DISPATCH AddRef: %w", err)
		}
		binary.LittleEndian.PutUint64(union, uint64(pointer))
	case AutomationVTUnknown:
		if value.Value == nil {
			break
		}
		reference, ok := value.Value.(*NativeAutomationUnknownReference)
		if !ok {
			return fmt.Errorf("VT_UNKNOWN native marshalling requires *NativeAutomationUnknownReference, got %T", value.Value)
		}
		pointer, err := reference.AddRefPointer()
		if err != nil {
			return fmt.Errorf("VT_UNKNOWN AddRef: %w", err)
		}
		binary.LittleEndian.PutUint64(union, uint64(pointer))
	default:
		return fmt.Errorf("native VARIANTARG marshalling does not support VARTYPE %#x", value.VARTYPE)
	}
	return nil
}

// Pointer returns the ABI address for a synchronous native call.
func (value *NativeAutomationVariantArg) Pointer() uintptr {
	if value == nil {
		return 0
	}
	return uintptr(unsafe.Pointer(&value.layout))
}

func (value *NativeAutomationVariantArg) VARTYPE() uint16 {
	if value == nil {
		return 0
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	// VariantClear mutates the native layout outside the mutex so callbacks
	// can safely re-enter Clear. Do not expose a concurrently-mutated VARTYPE.
	if value.closing {
		return 0
	}
	return value.layout.vt
}

// Clear invokes VariantClear and releases owned native resources.
func (value *NativeAutomationVariantArg) Clear() error {
	if value == nil {
		return nil
	}
	value.mu.Lock()
	if !value.initialized {
		value.mu.Unlock()
		return nil
	}
	if value.closing {
		value.mu.Unlock()
		return ErrAutomationResourceCleanupInProgress
	}
	value.closing = true
	value.mu.Unlock()

	var clearErr error
	if err := procVariantClear.Find(); err != nil {
		clearErr = err
	} else {
		var hr uintptr
		clearErr = runNativeAutomationCallback("VariantClear", func() error {
			hr = variantClearCall(unsafe.Pointer(&value.layout))
			if int32(uint32(hr)) < 0 {
				return fmt.Errorf("VariantClear failed with HRESULT %#x", uint32(hr))
			}
			return nil
		})
	}
	runtime.KeepAlive(value)
	value.mu.Lock()
	if clearErr == nil {
		value.initialized = false
	}
	value.closing = false
	value.mu.Unlock()
	return clearErr
}

// NativeAutomationVariantArgBuffer owns a contiguous rgvarg-compatible array.
type NativeAutomationVariantArgBuffer struct {
	layouts           []nativeVARIANTARGLayout
	elementInitialized []bool
	mu                sync.Mutex
	initialized       bool
	closing           bool
}

// BuildNativeAutomationVariantArgBuffer creates a contiguous native argument
// array in the caller-supplied COM rgvarg order.
func BuildNativeAutomationVariantArgBuffer(values []AutomationValue, scope *AutomationResourceScope) (*NativeAutomationVariantArgBuffer, error) {
	if scope == nil {
		return nil, fmt.Errorf("nil Automation resource scope")
	}
	// Keep the complete multi-slot build transaction alive. Individual
	// SAFEARRAYs use child scopes below so their ownership can be transferred
	// while this parent lease prevents concurrent scope cleanup.
	releaseUse, err := scope.BeginUse()
	if err != nil {
		// A fully closed scope cannot grant a lease, but Own deliberately
		// supports late registrations by immediately running their cleanup.
		// Still marshal the complete buffer so that this path follows the
		// same ownership-transfer and VariantClear semantics as other late
		// registrations. A scope that is actively closing must not be used.
		status := scope.Status()
		if !status.CloseRequested || status.Closing {
			return nil, fmt.Errorf("begin VARIANTARG buffer construction scope use: %w", err)
		}
		releaseUse = func() {}
	}
	defer releaseUse()

	buffer := &NativeAutomationVariantArgBuffer{
		layouts:            make([]nativeVARIANTARGLayout, len(values)),
		elementInitialized: make([]bool, len(values)),
		initialized:        true,
	}
	for i := range buffer.elementInitialized {
		// A zero-value VARIANT is VT_EMPTY and is safe to clear, including
		// slots not reached if a later argument fails to marshal.
		buffer.elementInitialized[i] = true
	}
	// Do not publish the cleanup callback until every slot has reached its
	// final marshalled state. Own may clean synchronously for a closed scope
	// or race with a concurrent Close as soon as the callback is attached.
	cleanupAfterBuildFailure := func(cause error) error {
		if _, ownErr := scope.Own(buffer.Clear); ownErr != nil {
			// Own already attempted immediate cleanup for a closed scope; if
			// it failed, the scope retained the callback for a later retry.
			return errors.Join(cause, ownErr)
		}
		return errors.Join(cause, buffer.Clear())
	}
	for i := range values {
		if values[i].VARTYPE&AutomationVTArray != 0 {
			nestedScope := &AutomationResourceScope{}
			array, err := BuildNativeAutomationSafeArray(values[i], nestedScope)
			if err != nil {
				closeErr := nestedScope.Close()
				if closeErr != nil {
					// A failed child-scope cleanup remains retryable only while
					// the scope itself stays reachable. Transfer that obligation
					// to the caller's durable scope before discarding the child.
					_, retainErr := scope.Own(nestedScope.Close)
					err = errors.Join(err, closeErr, retainErr)
				} else {
					err = errors.Join(err, closeErr)
				}
			}
			if err == nil {
				var pointer uintptr
				pointer, err = array.TransferToVariant()
				if err == nil {
					err = nestedScope.Close()
					if err != nil {
						// Transfer succeeded, but the child scope may still
						// own temporary resources whose cleanup must be retried.
						_, retainErr := scope.Own(nestedScope.Close)
						err = errors.Join(err, retainErr)
					}
				} else {
					transferErr := fmt.Errorf("transfer nested SAFEARRAY to VARIANTARG %d: %w", i, err)
					closeErr := nestedScope.Close()
					if closeErr != nil {
						// Preserve the failed child cleanup in the durable
						// caller scope so a later Close can retry it.
						_, retainErr := scope.Own(nestedScope.Close)
						err = errors.Join(transferErr, closeErr, retainErr)
					} else {
						err = transferErr
					}
				}
				if err == nil {
					buffer.layouts[i].vt = uint16(values[i].VARTYPE)
					binary.LittleEndian.PutUint64(buffer.layouts[i].unionBytes(), uint64(pointer))
				} else if pointer != 0 {
					// Transfer succeeded but the child scope did not finish
					// cleanly. Retain the pointer as a temporary VARIANT so
					// the common partial-build cleanup can retry VariantClear.
					buffer.layouts[i].vt = uint16(values[i].VARTYPE)
					binary.LittleEndian.PutUint64(buffer.layouts[i].unionBytes(), uint64(pointer))
				}
			}
			if err != nil {
				return nil, cleanupAfterBuildFailure(fmt.Errorf("marshal native VARIANTARG %d: %w", i, err))
			}
			continue
		}
		if err := populateNativeAutomationVariantArg(values[i], &buffer.layouts[i]); err != nil {
			return nil, cleanupAfterBuildFailure(fmt.Errorf("marshal native VARIANTARG %d: %w", i, err))
		}
	}
	if _, err := scope.Own(buffer.Clear); err != nil {
		return nil, err
	}
	return buffer, nil
}
// Pointer returns the first VARIANTARG address, or zero for an empty rgvarg.
func (buffer *NativeAutomationVariantArgBuffer) Pointer() uintptr {
	if buffer == nil || len(buffer.layouts) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&buffer.layouts[0]))
}

func (buffer *NativeAutomationVariantArgBuffer) Len() int {
	if buffer == nil {
		return 0
	}
	return len(buffer.layouts)
}

// Clear releases all initialized elements in reverse order.
func (buffer *NativeAutomationVariantArgBuffer) Clear() error {
	if buffer == nil {
		return nil
	}
	buffer.mu.Lock()
	if !buffer.initialized {
		buffer.mu.Unlock()
		return nil
	}
	if buffer.closing {
		buffer.mu.Unlock()
		return ErrAutomationResourceCleanupInProgress
	}
	buffer.closing = true
	buffer.mu.Unlock()

	var result error
	if err := procVariantClear.Find(); err != nil {
		result = err
	} else {
		for i := len(buffer.layouts) - 1; i >= 0; i-- {
			buffer.mu.Lock()
			initialized := buffer.elementInitialized[i]
			buffer.mu.Unlock()
			if !initialized {
				continue
			}
			var hr uintptr
			clearErr := runNativeAutomationCallback(fmt.Sprintf("VariantClear argument %d", i), func() error {
				hr = variantClearCall(unsafe.Pointer(&buffer.layouts[i]))
				if int32(uint32(hr)) < 0 {
					return fmt.Errorf("VariantClear argument %d failed with HRESULT %#x", i, uint32(hr))
				}
				return nil
			})
			runtime.KeepAlive(buffer)
			if clearErr != nil {
				result = errors.Join(result, clearErr)
				continue
			}
			buffer.mu.Lock()
			buffer.elementInitialized[i] = false
			buffer.mu.Unlock()
		}
	}
	buffer.mu.Lock()
	if result == nil {
		buffer.initialized = false
	}
	buffer.closing = false
	buffer.mu.Unlock()
	return result
}

func NativeAutomationVariantArgSize() uintptr {
	return unsafe.Sizeof(nativeVARIANTARGLayout{})
}

const (
	minOLEDateDay = -657434 // 0100-01-01
	maxOLEDateDay = 2958465 // 9999-12-31
)

// automationTimeToOLEDate converts a wall-clock timestamp to an OLE DATE.
// OLE DATE stores the day offset in the integral part and the time of day in
// the fractional part. For dates before the epoch, both parts are negative.
func automationTimeToOLEDate(value time.Time) (float64, error) {
	year, month, day := value.Date()
	epoch := time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)
	date := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	days := date.Unix()/86400 - epoch.Unix()/86400
	if days < minOLEDateDay || days > maxOLEDateDay {
		return 0, fmt.Errorf("date %s is outside the OLE DATE range", date.Format("2006-01-02"))
	}
	fraction := float64(value.Hour()*3600+value.Minute()*60+value.Second())/86400 +
		float64(value.Nanosecond())/86400e9
	if days < 0 {
		return float64(days) - fraction, nil
	}
	return float64(days) + fraction, nil
}
