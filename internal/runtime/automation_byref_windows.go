//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	ole32ByRef = syscall.NewLazyDLL("ole32.dll")
	procCoTaskMemAlloc = ole32ByRef.NewProc("CoTaskMemAlloc")
	procCoTaskMemFree = ole32ByRef.NewProc("CoTaskMemFree")
	freeNativeAutomationBSTRCall = func(pointer uintptr) error {
		if err := procSysFreeString.Find(); err != nil { return err }
		procSysFreeString.Call(pointer)
		return nil
	}
	releaseNativeAutomationByRefDispatchCall = releaseNativeAutomationDispatch
	releaseNativeAutomationByRefUnknownCall = releaseNativeAutomationInterface
)

// NativeAutomationByRefArgument owns native storage for one VT_BYREF argument.
// Scalar cells, BSTR pointer cells, and full VARIANT cells are synchronized after Invoke.
type NativeAutomationByRefArgument struct {
	cell AutomationReference
	ownedCell *AutomationOwnedReferenceCell
	base AutomationVARTYPE
	pointer uintptr
	storage unsafe.Pointer // typed view of the CoTaskMem allocation; never round-trip through uintptr
	variantCell bool
	initialDispatchPointer uintptr
	initialUnknownPointer uintptr
	dispatchSynced bool
	syncComplete bool
	writebackComplete bool
	pendingDispatchValue *AutomationValue
	pendingDispatchCellWritten bool
	// pendingValue retains the adopted native output across failed caller
	// writeback. pendingCellValue is an independent clone published into a
	// non-owning AutomationReferenceCell while that writeback remains pending.
	pendingValue *AutomationValue
	pendingCellValue *AutomationValue
	pendingCellWritten bool
	scope *AutomationResourceScope
	writeback func(Variant) error
	operationMu sync.Mutex
	operation bool
}

func validateNativeAutomationByRefDescriptor(value AutomationValue, scope *AutomationResourceScope) error {
	if scope == nil {
		return fmt.Errorf("nil Automation resource scope")
	}
	if value.VARTYPE&AutomationVTByRef == 0 || value.Reference == nil {
		return fmt.Errorf("native ByRef builder requires a VT_BYREF reference descriptor")
	}
	if value.Value != nil || len(value.Bounds) != 0 {
		return fmt.Errorf("native ByRef descriptor must store its payload only in the reference cell")
	}
	base := value.VARTYPE &^ AutomationVTByRef
	if err := validateAutomationByRefBaseType(base); err != nil {
		return err
	}
	if base != AutomationVTVariant && base != AutomationVTDecimal && base != AutomationVTBSTR &&
		base != AutomationVTDispatch && base != AutomationVTUnknown &&
		base != (AutomationVTArray|AutomationVTVariant) && !nativeAutomationByRefScalarSupported(base) {
		return fmt.Errorf("native VT_BYREF VARTYPE %#x is not supported", base)
	}
	// Validate the full descriptor before taking the construction snapshot.
	// For VT_BYREF this reads and validates the current reference value and
	// releases any independently-owned snapshot, including partial values
	// returned alongside a read error. The builder then takes its own snapshot
	// for native initialization.
	if err := value.Validate(); err != nil {
		return fmt.Errorf("invalid native ByRef descriptor: %w", err)
	}
	return nil
}

func BuildNativeAutomationByRefArgument(value AutomationValue, scope *AutomationResourceScope) (*NativeAutomationByRefArgument, error) {
	if err := validateNativeAutomationByRefDescriptor(value, scope); err != nil {
		return nil, err
	}
	initial, _, err := readAutomationReferenceSnapshot(value.Reference)
	if err != nil { return nil, err }
	result, buildErr := buildNativeAutomationByRefArgument(value, scope, &initial)
	if _, independentlyOwned := value.Reference.(interface{ ownsAutomationReferenceSnapshots() }); independentlyOwned {
		// Route snapshot cleanup through the reference cell. A failed native
		// Release must remain reachable from the cell's retry queue because
		// this builder returns no snapshot owner to its caller.
		cleanupErr := closeAutomationReferenceSnapshot(value.Reference, initial)
		if cleanupErr != nil {
			if result != nil { cleanupErr = errors.Join(cleanupErr, result.Close()) }
			return nil, errors.Join(buildErr, fmt.Errorf("release initial owned ByRef snapshot: %w", cleanupErr))
		}
	}
	return result, buildErr
}

// BuildNativeAutomationByRefArgumentUninitialized allocates a zeroed native
// cell without reading or marshaling the caller's current value. It is used
// for pure [out] parameters, whose native storage is output-only on entry.
func BuildNativeAutomationByRefArgumentUninitialized(value AutomationValue, scope *AutomationResourceScope) (*NativeAutomationByRefArgument, error) {
	return buildNativeAutomationByRefArgument(value, scope, nil)
}

func buildNativeAutomationByRefArgument(value AutomationValue, scope *AutomationResourceScope, initial *AutomationValue) (*NativeAutomationByRefArgument, error) {
	if err := validateNativeAutomationByRefDescriptor(value, scope); err != nil {
		return nil, err
	}
	// Keep the scope alive for the complete allocation/registration/initial
	// marshal transaction. Registering the allocation before initialization
	// is necessary for cleanup retry, but without this lease a concurrent
	// Close could free the cell between Own and writeNative.
	releaseUse, err := scope.BeginUse()
	if err != nil {
		return nil, fmt.Errorf("begin ByRef construction scope use: %w", err)
	}
	defer releaseUse()

	base := value.VARTYPE &^ AutomationVTByRef
	if initial != nil {
		if err := initial.Validate(); err != nil { return nil, err }
		if base != AutomationVTVariant && initial.VARTYPE != base {
			return nil, fmt.Errorf("ByRef cell contains VARTYPE %#x, want %#x", initial.VARTYPE, base)
		}
	}
	// VARIANT is 24 bytes on Windows/amd64; scalar cells use an eight-byte
	// allocation to cover the largest supported scalar payload.
	size := uintptr(8)
	if base == AutomationVTVariant { size = unsafe.Sizeof(nativeVARIANTARGLayout{}) }
	if base == AutomationVTDecimal { size = 16 }
	if err := procCoTaskMemAlloc.Find(); err != nil { return nil, err }
	pointer, _, callErr := procCoTaskMemAlloc.Call(size)
	if pointer == 0 {
		if callErr != syscall.Errno(0) { return nil, fmt.Errorf("CoTaskMemAlloc: %w", callErr) }
		return nil, fmt.Errorf("CoTaskMemAlloc returned NULL")
	}
	result := &NativeAutomationByRefArgument{cell:value.Reference, base:base, pointer:pointer, storage:unsafe.Pointer(pointer), variantCell:base == AutomationVTVariant, scope:scope}
	clear(unsafe.Slice((*byte)(result.storage), int(size)))
	// Register the allocation before marshaling the initial value. Some
	// VARIANT payloads own BSTR/interface references; if initialization or
	// its compensating VariantClear fails, the scope must retain the owner
	// rather than losing the only retry path with CoTaskMemFree.
	if _, err := scope.Own(result.Close); err != nil {
		// Own already attempted cleanup for a closed scope. A failed late
		// registration remains retained for a later scope.Close retry.
		return nil, err
	}
	if initial != nil {
		if err := result.writeNative(*initial); err != nil {
			return nil, errors.Join(err, result.Close())
		}
	}
	return result, nil
}

func nativeAutomationByRefScalarSupported(value AutomationVARTYPE) bool {
	switch value {
	case AutomationVTI1, AutomationVTUI1, AutomationVTI2, AutomationVTUI2,
		AutomationVTI4, AutomationVTUI4, AutomationVTI8, AutomationVTUI8,
		AutomationVTError, AutomationVTDecimal, AutomationVTBool, AutomationVTR4, AutomationVTR8, AutomationVTDate, AutomationVTCurrency:
		return true
	default:
		return false
	}
}

func (argument *NativeAutomationByRefArgument) writeNative(value AutomationValue) error {
	if argument == nil || argument.pointer == 0 { return fmt.Errorf("native ByRef storage is closed") }
	if argument.base == (AutomationVTArray|AutomationVTVariant) {
		if value.VARTYPE != argument.base { return fmt.Errorf("native ByRef storage expects SAFEARRAY(VARIANT), got %#x", value.VARTYPE) }
		// The caller may already hold a lease on argument.scope (initial
		// ByRef construction and Sync both do). Build and transfer in a child
		// scope so Disown never attempts to move a resource out of an active
		// parent scope.
		nestedScope := &AutomationResourceScope{}
		array, err := BuildNativeAutomationSafeArray(value, nestedScope)
		if err != nil { return err }
		pointer, err := array.TransferToVariant()
		if err != nil { return errors.Join(err, nestedScope.Close()) }
		if err := nestedScope.Close(); err != nil {
			cleanupErr := runNativeAutomationCallback("SafeArrayDestroy staged ByRef array", func() error {
				hr := safeArrayDestroyCall(pointer)
				if int32(uint32(hr)) < 0 { return fmt.Errorf("SafeArrayDestroy staged ByRef array failed with HRESULT %#x", uint32(hr)) }
				return nil
			})
			if cleanupErr != nil {
				_, retainErr := argument.scope.Own(func() error {
					return runNativeAutomationCallback("SafeArrayDestroy retained ByRef array", func() error {
						hr := safeArrayDestroyCall(pointer)
						if int32(uint32(hr)) < 0 { return fmt.Errorf("SafeArrayDestroy retained ByRef array failed with HRESULT %#x", uint32(hr)) }
						return nil
					})
				})
				cleanupErr = errors.Join(cleanupErr, retainErr)
			}
			return errors.Join(err, cleanupErr)
		}
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(argument.storage), 8), uint64(pointer))
		return nil
	}
	if argument.base == AutomationVTUnknown {
		var unknownPointer uintptr
		if value.VARTYPE != AutomationVTUnknown { return fmt.Errorf("native ByRef storage expects VT_UNKNOWN, got %#x", value.VARTYPE) }
		if value.Value != nil {
			reference, ok := value.Value.(*NativeAutomationUnknownReference)
			if !ok { return fmt.Errorf("VT_UNKNOWN ByRef requires *NativeAutomationUnknownReference, got %T", value.Value) }
			acquiredPointer, err := reference.AddRefPointer()
			if err != nil { return fmt.Errorf("acquire VT_UNKNOWN ByRef source reference: %w", err) }
			unknownPointer = acquiredPointer
			argument.initialUnknownPointer = acquiredPointer
		}
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(argument.storage), 8), uint64(unknownPointer))
		return nil
	}
	if argument.base == AutomationVTDispatch {
		var dispatchPointer uintptr
		if value.VARTYPE != AutomationVTDispatch { return fmt.Errorf("native ByRef storage expects VT_DISPATCH, got %#x", value.VARTYPE) }
		if value.Value != nil {
			reference, ok := value.Value.(*NativeAutomationDispatchReference)
			if !ok { return fmt.Errorf("VT_DISPATCH ByRef requires *NativeAutomationDispatchReference, got %T", value.Value) }
			acquiredPointer, err := reference.AddRefPointer()
			if err != nil { return fmt.Errorf("acquire VT_DISPATCH ByRef source reference: %w", err) }
			dispatchPointer = acquiredPointer
			argument.initialDispatchPointer = dispatchPointer
		}
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(argument.storage), 8), uint64(dispatchPointer))
		return nil
	}
	if argument.base == AutomationVTDecimal {
		if value.VARTYPE != AutomationVTDecimal { return fmt.Errorf("native ByRef storage expects VT_DECIMAL, got %#x", value.VARTYPE) }
		return writeNativeAutomationDecimal(argument.storage, value.Value.(string))
	}
	if argument.base == AutomationVTBSTR {
		bstr, err := AutomationValueToBSTR(value)
		if err != nil { return err }
		native, err := AllocNativeAutomationBSTR(bstr)
		if err != nil { return err }
		pointer, err := native.TransferToVariant()
		if err != nil { _ = native.Close(); return err }
		binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(argument.storage), 8), uint64(pointer))
		return nil
	}
	if argument.base == AutomationVTVariant {
		layout := (*nativeVARIANTARGLayout)(argument.storage)
		if value.VARTYPE == AutomationVTVariant {
			// The portable marker denotes an empty VARIANT. The allocation is
			// zeroed on initial construction; when replacing a non-empty cell,
			// clear its owned payload before publishing the empty state.
			if layout.vt == uint16(AutomationVTEmpty) { return nil }
			if err := argument.clearVariantCell(); err != nil { return err }
			*layout = nativeVARIANTARGLayout{}
			return nil
		}
		if value.VARTYPE&AutomationVTArray != 0 {
			if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
				return fmt.Errorf("native ByRef VARIANT does not support array VARTYPE %#x", value.VARTYPE)
			}
			// Construct and transfer in an isolated scope: this method can run
			// while the owning ByRef scope already has an active use lease.
			nestedScope := &AutomationResourceScope{}
			array, err := BuildNativeAutomationSafeArray(value, nestedScope)
			if err != nil { return err }
			pointer, err := array.TransferToVariant()
			if err != nil { return errors.Join(err, nestedScope.Close()) }
			if err := nestedScope.Close(); err != nil {
				replacement := nativeVARIANTARGLayout{vt: uint16(value.VARTYPE)}
				binary.LittleEndian.PutUint64(replacement.unionBytes(), uint64(pointer))
				_, retainErr := argument.scope.Own(func() error {
					return clearTemporaryNativeVariant(&replacement, "ByRef array replacement after child-scope close failure")
				})
				return errors.Join(err, retainErr)
			}

			var replacement nativeVARIANTARGLayout
			replacement.vt = uint16(value.VARTYPE)
			binary.LittleEndian.PutUint64(replacement.unionBytes(), uint64(pointer))
			temporary, ownErr := argument.scope.Own(func() error {
				// This temporary can only own a SAFEARRAY(VARIANT). Destroy
				// the descriptor directly so cleanup has a precise, retryable
				// owner and does not require a second generic VariantClear path.
				return clearTemporaryNativeArrayVariant(&replacement, "ByRef array replacement VARIANT")
			})
			if ownErr != nil { return ownErr }
			// The replacement is fully marshalled and scope-owned before the
			// original cell is cleared. A clear failure leaves the old value
			// intact and the staged array available for retryable cleanup.
			if err := argument.clearVariantCell(); err != nil { return err }
			*layout = replacement
			replacement = nativeVARIANTARGLayout{}
			return temporary.Close()
		}
		// Marshal the replacement into independently owned temporary storage
		// before clearing the caller's current VARIANT. A conversion/AddRef/BSTR
		// failure must not destroy the original value.
		releaseUse, err := argument.scope.BeginUse()
		if err != nil {
			return fmt.Errorf("begin ByRef VARIANT replacement scope use: %w", err)
		}
		defer releaseUse()

		var replacement nativeVARIANTARGLayout
		if err := populateNativeAutomationVariantArg(value, &replacement); err != nil {
			return err
		}
		temporary, ownErr := argument.scope.Own(func() error {
			return clearTemporaryNativeVariant(&replacement, "ByRef replacement VARIANT")
		})
		if ownErr != nil {
			return ownErr
		}
		if err := argument.clearVariantCell(); err != nil {
			// Keep the fully marshalled replacement scope-owned for retryable
			// cleanup. The original cell remains available when VariantClear
			// reports failure.
			return err
		}
		*layout = replacement
		replacement = nativeVARIANTARGLayout{}
		// The scope lease prevents concurrent cleanup until the temporary has
		// been zeroed and its now-empty cleanup obligation is discharged.
		return temporary.Close()
	}
	if value.VARTYPE != argument.base { return fmt.Errorf("native ByRef storage expects VARTYPE %#x, got %#x", argument.base, value.VARTYPE) }
	bytes := unsafe.Slice((*byte)(argument.storage), 8)
	for i := range bytes { bytes[i] = 0 }
	switch argument.base {
	case AutomationVTI1: bytes[0] = byte(value.Value.(int8))
	case AutomationVTUI2: binary.LittleEndian.PutUint16(bytes, value.Value.(uint16))
	case AutomationVTUI4: binary.LittleEndian.PutUint32(bytes, value.Value.(uint32))
	case AutomationVTUI8: binary.LittleEndian.PutUint64(bytes, value.Value.(uint64))
	case AutomationVTI2: binary.LittleEndian.PutUint16(bytes, uint16(value.Value.(int16)))
	case AutomationVTError: binary.LittleEndian.PutUint32(bytes, uint32(value.Value.(int32)))
	case AutomationVTI4: binary.LittleEndian.PutUint32(bytes, uint32(value.Value.(int32)))
	case AutomationVTI8, AutomationVTCurrency: binary.LittleEndian.PutUint64(bytes, uint64(value.Value.(int64)))
	case AutomationVTUI1: bytes[0] = value.Value.(uint8)
	case AutomationVTBool:
		if value.Value.(bool) { binary.LittleEndian.PutUint16(bytes, 0xffff) }
	case AutomationVTR4: binary.LittleEndian.PutUint32(bytes, math.Float32bits(value.Value.(float32)))
	case AutomationVTR8: binary.LittleEndian.PutUint64(bytes, math.Float64bits(value.Value.(float64)))
	case AutomationVTDate:
		date, err := automationTimeToOLEDate(value.Value.(time.Time)); if err != nil { return err }
		binary.LittleEndian.PutUint64(bytes, math.Float64bits(date))
	default: return fmt.Errorf("unsupported native ByRef VARTYPE %#x", argument.base)
	}
	return nil
}

func (argument *NativeAutomationByRefArgument) readNative() (AutomationValue, error) {
	if argument == nil || argument.pointer == 0 { return AutomationValue{}, fmt.Errorf("native ByRef storage is closed") }
	if argument.base == (AutomationVTArray|AutomationVTVariant) {
		pointer := uintptr(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(argument.storage), 8)))
		// Element reads create temporary native VARIANTs. Register their
		// cleanup in the Invoke call scope so they are cleared before the
		// ByRef storage (and its SAFEARRAY) is destroyed.
		return automationValueFromNativeSafeArrayWithScopeLease(pointer, argument.scope, false)
	}
	if argument.base == AutomationVTUnknown {
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		pointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if pointer == 0 { return AutomationValue{VARTYPE: AutomationVTUnknown}, nil }
		if argument.initialUnknownPointer != 0 && pointer == argument.initialUnknownPointer {
			reference, err := AdoptNativeAutomationUnknownReference(pointer)
			if err != nil {
				if releaseErr := releaseNativeAutomationByRefUnknownCall(pointer); releaseErr != nil { return AutomationValue{}, errors.Join(err, releaseErr) }
				binary.LittleEndian.PutUint64(bytes, 0)
				return AutomationValue{}, err
			}
			binary.LittleEndian.PutUint64(bytes, 0)
			return AutomationValue{VARTYPE: AutomationVTUnknown, Value: reference}, nil
		}
		// The native ByRef cell owns the output reference returned by the
		// callee. Adopt that lease into the pending Go wrapper and clear the
		// cell; later publication into an owned reference cell takes exactly
		// one independent clone. AddRef here as well would create a redundant
		// third lease across the pending value, published cell, and caller.
		reference, err := AdoptNativeAutomationUnknownReference(pointer)
		if err != nil {
			// Keep the native cell retryable until its original output lease has
			// been successfully released.
			if releaseErr := releaseNativeAutomationByRefUnknownCall(pointer); releaseErr != nil {
				return AutomationValue{}, errors.Join(fmt.Errorf("adopt ByRef IUnknown output: %w", err), fmt.Errorf("release rejected ByRef IUnknown output: %w", releaseErr))
			}
			binary.LittleEndian.PutUint64(bytes, 0)
			return AutomationValue{}, fmt.Errorf("adopt ByRef IUnknown output: %w", err)
		}
		binary.LittleEndian.PutUint64(bytes, 0)
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: reference}, nil
	}
	if argument.base == AutomationVTDispatch {
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		pointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if pointer == 0 { return AutomationValue{VARTYPE:AutomationVTDispatch}, nil }
		if argument.initialDispatchPointer != 0 && pointer == argument.initialDispatchPointer {
			reference, err := AdoptNativeAutomationDispatchReference(pointer)
			if err != nil {
				if releaseErr := releaseNativeAutomationByRefDispatchCall(pointer); releaseErr != nil { return AutomationValue{}, errors.Join(err, releaseErr) }
				binary.LittleEndian.PutUint64(bytes, 0)
				return AutomationValue{}, err
			}
			binary.LittleEndian.PutUint64(bytes, 0)
			return AutomationValue{VARTYPE:AutomationVTDispatch, Value:reference}, nil
		}
		reference, err := AdoptNativeAutomationDispatchReference(pointer)
		if err != nil {
			// Do not discard the caller-owned pointer until the compensating
			// Release succeeds. A failed Release leaves the cell retryable.
			if releaseErr := releaseNativeAutomationByRefDispatchCall(pointer); releaseErr != nil {
				return AutomationValue{}, errors.Join(err, fmt.Errorf("release rejected ByRef IDispatch pointer: %w", releaseErr))
			}
			binary.LittleEndian.PutUint64(bytes, 0)
			return AutomationValue{}, err
		}
		binary.LittleEndian.PutUint64(bytes, 0)
		return AutomationValue{VARTYPE:AutomationVTDispatch, Value:reference}, nil
	}
	if argument.base == AutomationVTDecimal {
		decimal, err := readNativeAutomationDecimal(argument.storage)
		if err != nil { return AutomationValue{}, err }
		return AutomationValue{VARTYPE:AutomationVTDecimal, Value:decimal}, nil
	}
	if argument.base == AutomationVTBSTR {
		// Load the native BSTR pointer through its typed pointer slot. The
		// storage is a BSTR* allocated for this argument, so retaining the
		// pointer type avoids an unsafe uintptr-to-pointer round trip.
		bstr := *(*unsafe.Pointer)(argument.storage)
		text, err := copyNativeBSTR(bstr)
		if err != nil { return AutomationValue{}, err }
		value := AutomationValue{VARTYPE: AutomationVTBSTR, Value: text}
		if err := value.Validate(); err != nil { return AutomationValue{}, err }
		return value, nil
	}
	if argument.base == AutomationVTVariant {
		// Nested SAFEARRAY elements decoded from a replacement VARIANT
		// must share the call scope for deterministic temporary cleanup.
		return automationValueFromNativeVariantWithScopeLease((*nativeVARIANTARGLayout)(argument.storage), argument.scope, false)
	}
	bytes := unsafe.Slice((*byte)(argument.storage), 8)
	value := AutomationValue{VARTYPE:argument.base}
	switch argument.base {
	case AutomationVTI1: value.Value = int8(bytes[0])
	case AutomationVTUI2: value.Value = binary.LittleEndian.Uint16(bytes)
	case AutomationVTUI4: value.Value = binary.LittleEndian.Uint32(bytes)
	case AutomationVTUI8: value.Value = binary.LittleEndian.Uint64(bytes)
	case AutomationVTI2: value.Value = int16(binary.LittleEndian.Uint16(bytes))
	case AutomationVTError: value.Value = int32(binary.LittleEndian.Uint32(bytes))
	case AutomationVTI4: value.Value = int32(binary.LittleEndian.Uint32(bytes))
	case AutomationVTI8, AutomationVTCurrency: value.Value = int64(binary.LittleEndian.Uint64(bytes))
	case AutomationVTUI1: value.Value = bytes[0]
	case AutomationVTBool: value.Value = int16(binary.LittleEndian.Uint16(bytes)) != 0
	case AutomationVTR4: value.Value = math.Float32frombits(binary.LittleEndian.Uint32(bytes))
	case AutomationVTR8: value.Value = math.Float64frombits(binary.LittleEndian.Uint64(bytes))
	case AutomationVTDate:
		date, err := oleDateToAutomationTime(math.Float64frombits(binary.LittleEndian.Uint64(bytes)))
		if err != nil { return AutomationValue{}, err }; value.Value = date
	default: return AutomationValue{}, fmt.Errorf("unsupported native ByRef VARTYPE %#x", argument.base)
	}
	if err := value.Validate(); err != nil { return AutomationValue{}, err }
	return value, nil
}

// Sync copies the native value back into the shared reference cell.
// writeNativeAutomationByRefCallback contains panics from callbacks installed
// through SetWriteback. The dispatch builder normally installs an already
// guarded host adapter, but SetWriteback is public and may be used directly.
func writeNativeAutomationByRefCallback(writeback func(Variant) error, value Variant) (err error) {
	if writeback == nil { return nil }
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{
				Operation: "NativeAutomationByRef.Writeback",
				Value: recover(),
			}
		}
	}()
	err = writeback(value)
	completed = true
	return err
}

func (argument *NativeAutomationByRefArgument) beginOperation(name string) (func(), error) {
	if argument == nil { return nil, fmt.Errorf("nil native ByRef argument") }
	argument.operationMu.Lock()
	if argument.operation {
		argument.operationMu.Unlock()
		return nil, ErrAutomationResourceCleanupInProgress
	}
	argument.operation = true
	argument.operationMu.Unlock()
	return func() {
		argument.operationMu.Lock()
		argument.operation = false
		argument.operationMu.Unlock()
	}, nil
}

func (argument *NativeAutomationByRefArgument) Sync() error {
	release, err := argument.beginOperation("Sync")
	if err != nil { return err }
	if argument == nil || argument.scope == nil {
		release()
		return fmt.Errorf("native ByRef argument has no resource scope")
	}
	releaseUse, err := argument.scope.BeginUse()
	if err != nil {
		release()
		return fmt.Errorf("begin ByRef sync scope use: %w", err)
	}
	// Release the operation gate before the scope lease. A concurrent
	// scope.Close may be waiting for this lease and immediately invokes the
	// argument cleanup callback when it is released; that callback must not
	// observe this Sync operation as still busy.
	defer releaseUse()
	defer release()
	return argument.sync()
}

func (argument *NativeAutomationByRefArgument) sync() error {
	if argument == nil || argument.cell == nil { return fmt.Errorf("native ByRef argument has no reference cell") }
	if argument.syncComplete { return nil }

	// A successful readNative for VT_DISPATCH transfers the callee's owned
	// interface pointer out of the native cell. Keep that reference in Go
	// until both the shared cell and any original-storage writeback succeed.
	// Otherwise a failed cell/writeback operation would make a later Sync
	// reread NULL and silently lose the interface value.
	if argument.base == AutomationVTDispatch {
		if argument.dispatchSynced { return nil }
		if argument.pendingDispatchValue == nil {
			value, err := argument.readNative()
			if err != nil { return err }
			argument.pendingDispatchValue = &value
		}
		value := *argument.pendingDispatchValue
		if !argument.pendingDispatchCellWritten {
			if err := writeAutomationReference(argument.cell, value); err != nil { return err }
			argument.pendingDispatchCellWritten = true
		}
		if argument.writeback != nil {
			converted, err := AutomationValueToVariant(value)
			if err == nil { err = writeNativeAutomationByRefCallback(argument.writeback, converted) }
			if err != nil {
				// The host rejected publication. Roll back the independently
				// owned staging-cell clone and release the adopted native output
				// now, rather than retaining two unreachable references until
				// the enclosing scope eventually closes.
				var cleanupErr error
				if argument.pendingDispatchValue != nil {
					cleanupErr = closeNativeAutomationDispatchValue(*argument.pendingDispatchValue)
				}
				if cleanupErr == nil && argument.pendingDispatchCellWritten {
					cleanupErr = writeAutomationReference(argument.cell, AutomationValue{VARTYPE: AutomationVTDispatch})
				}
				if cleanupErr == nil {
					argument.pendingDispatchValue = nil
					argument.pendingDispatchCellWritten = false
					argument.dispatchSynced = true
					argument.syncComplete = true
				}
				return errors.Join(err, cleanupErr)
			}
		}
		// The caller's Variant reference receives this wrapper through Writeback;
		// the owned staging cell has already cloned its own independent copy.
		argument.pendingDispatchValue = nil
		argument.pendingDispatchCellWritten = false
		argument.dispatchSynced = true
		argument.syncComplete = true
		return nil
	}

	if argument.pendingValue == nil {
		value, err := argument.readNative()
		if err != nil { return err }
		argument.pendingValue = &value
	}
	value := *argument.pendingValue
	if !argument.pendingCellWritten {
		if err := writeAutomationReference(argument.cell, value); err != nil { return err }
		argument.pendingCellWritten = true
	}
	if argument.writeback != nil {
		converted, err := AutomationValueToVariant(value)
		if err == nil { err = writeNativeAutomationByRefCallback(argument.writeback, converted) }
		if err != nil {
			// The native output wrapper remains owned by pendingValue. A
			// non-owning reference cell must receive a separate COM lease while
			// caller writeback is pending, otherwise cleanup of pendingValue
			// would leave the published cell pointing at a closed wrapper.
			if argument.pendingCellValue == nil && argument.pendingCellWritten {
				cellValue, cloneErr := CloneOwnedAutomationValue(value)
				if cloneErr != nil { return errors.Join(err, fmt.Errorf("retain failed ByRef cell publication: %w", cloneErr)) }
				if writeErr := writeAutomationReference(argument.cell, cellValue); writeErr != nil {
					return errors.Join(err, writeErr, closeAutomationValueReferences(cellValue))
				}
				argument.pendingCellValue = &cellValue
			}
			return err
		}
	}
	// The caller's Variant storage receives the decoded wrapper through
	// writeback. The owned staging cell keeps its own independent clone.
	argument.pendingValue = nil
	argument.pendingCellWritten = false
	argument.syncComplete = true
	return nil
}


func closeNativeAutomationDispatchValue(value AutomationValue) error {
	if value.VARTYPE != AutomationVTDispatch || value.Value == nil { return nil }
	reference, ok := value.Value.(*NativeAutomationDispatchReference)
	if !ok { return nil }
	return reference.Close()
}

// SetWriteback attaches the original VBA storage writer to this native cell.
func (argument *NativeAutomationByRefArgument) SetWriteback(write func(Variant) error) {
	if argument != nil { argument.writeback = write }
}

func (argument *NativeAutomationByRefArgument) Pointer() uintptr {
	if argument == nil || argument.pointer == 0 { return 0 }
	return argument.pointer
}

func (argument *NativeAutomationByRefArgument) VARTYPE() AutomationVARTYPE {
	if argument == nil { return 0 }
	return argument.base | AutomationVTByRef
}

// clearTemporaryNativeArrayVariant releases a temporary VARIANT whose
// only supported payload is an owned SAFEARRAY(VARIANT). Keeping the pointer
// and VARTYPE intact on failure makes the scope cleanup safely retryable.
func clearTemporaryNativeArrayVariant(value *nativeVARIANTARGLayout, label string) error {
	if value == nil || value.vt == uint16(AutomationVTEmpty) {
		return nil
	}
	if value.vt != uint16(AutomationVTArray|AutomationVTVariant) {
		return fmt.Errorf("clear %s: unexpected temporary VARTYPE %#x", label, value.vt)
	}
	pointer := uintptr(binary.LittleEndian.Uint64(value.unionBytes()))
	if pointer == 0 {
		*value = nativeVARIANTARGLayout{}
		return nil
	}
	if err := procSafeArrayDestroy.Find(); err != nil {
		return err
	}
	var destroyErr error
	callbackErr := runNativeAutomationCallback("SafeArrayDestroy "+label, func() error {
		hr := safeArrayDestroyCall(pointer)
		if int32(uint32(hr)) < 0 {
			destroyErr = fmt.Errorf("SafeArrayDestroy %s failed with HRESULT %#x", label, uint32(hr))
		}
		return nil
	})
	if err := errors.Join(destroyErr, callbackErr); err != nil {
		return err
	}
	*value = nativeVARIANTARGLayout{}
	return nil
}

func (argument *NativeAutomationByRefArgument) clearVariantCell() error {
	if argument == nil || !argument.variantCell || argument.pointer == 0 { return nil }
	if err := procVariantClear.Find(); err != nil { return err }
	layout := (*nativeVARIANTARGLayout)(argument.storage)
	var clearErr error
	callbackErr := runNativeAutomationCallback("VariantClear ByRef VARIANT", func() error {
		hr := variantClearCall(unsafe.Pointer(layout))
		if int32(uint32(hr)) < 0 { clearErr = fmt.Errorf("VariantClear ByRef VARIANT failed with HRESULT %#x", uint32(hr)) }
		return nil
	})
	runtime.KeepAlive(argument)
	return errors.Join(clearErr, callbackErr)
}

func (argument *NativeAutomationByRefArgument) Close() error {
	release, err := argument.beginOperation("Close")
	if err != nil {
		if argument == nil { return nil }
		return err
	}
	defer release()
	return argument.close()
}

func (argument *NativeAutomationByRefArgument) close() error {
	if argument == nil { return nil }
	if argument.pointer == 0 {
		if argument.ownedCell != nil {
			return errors.Join(argument.ownedCell.Close(), argument.ownedCell.RetryCleanup())
		}
		return nil
	}
	if argument.pendingDispatchValue != nil {
		if err := closeNativeAutomationDispatchValue(*argument.pendingDispatchValue); err != nil { return err }
		if argument.pendingDispatchCellWritten {
			if err := writeAutomationReference(argument.cell, AutomationValue{VARTYPE: AutomationVTDispatch}); err != nil { return err }
		}
		argument.pendingDispatchValue = nil
		argument.pendingDispatchCellWritten = false
	}
	if argument.pendingValue != nil {
		if argument.pendingCellWritten {
			zero, err := zeroAutomationByRefValue(argument.base)
			if err != nil { return err }
			if err := writeAutomationReference(argument.cell, zero); err != nil { return err }
			argument.pendingCellWritten = false
		}
		// Release the cell's independent clone first. Keep each exact owner
		// reachable until its own Release has completed so Close can retry.
		if argument.pendingCellValue != nil {
			if err := runAutomationResourceCleanup(func() error { return closeAutomationValueReferences(*argument.pendingCellValue) }); err != nil { return err }
			argument.pendingCellValue = nil
		}
		// A decoded array or VARIANT may contain several independently
		// AddRef'd interfaces. Keep the pending graph until every Release
		// succeeds so the resource scope can retry this Close safely.
		if err := runAutomationResourceCleanup(func() error { return closeAutomationValueReferences(*argument.pendingValue) }); err != nil { return err }
		argument.pendingValue = nil
	}
	if err := procCoTaskMemFree.Find(); err != nil { return err }
	if argument.base == (AutomationVTArray|AutomationVTVariant) {
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		arrayPointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if arrayPointer != 0 {
			if err := procSafeArrayDestroy.Find(); err != nil { return err }
			var destroyErr error
			callbackErr := runNativeAutomationCallback("SafeArrayDestroy ByRef", func() error {
				hr := safeArrayDestroyCall(arrayPointer)
				if int32(uint32(hr)) < 0 { destroyErr = fmt.Errorf("SafeArrayDestroy ByRef failed with HRESULT %#x", uint32(hr)) }
				return nil
			})
			if err := errors.Join(destroyErr, callbackErr); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	}
	if argument.base == AutomationVTUnknown {
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		unknown := uintptr(binary.LittleEndian.Uint64(bytes))
		if unknown != 0 {
			if err := runNativeAutomationCallback("IUnknown::Release ByRef", func() error { return releaseNativeAutomationByRefUnknownCall(unknown) }); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	}
	if argument.base == AutomationVTDispatch {
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		dispatch := uintptr(binary.LittleEndian.Uint64(bytes))
		if dispatch != 0 {
			if err := runNativeAutomationCallback("IDispatch::Release ByRef", func() error { return releaseNativeAutomationByRefDispatchCall(dispatch) }); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	}
	if argument.base == AutomationVTBSTR {
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		bstr := uintptr(binary.LittleEndian.Uint64(bytes))
		if bstr != 0 {
			// Keep the pointer in the cell until SysFreeString has actually
			// been invoked. A failed lookup must leave Close retryable.
			if err := runNativeAutomationCallback("SysFreeString ByRef", func() error { return freeNativeAutomationBSTRCall(bstr) }); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	}
	if err := argument.clearVariantCell(); err != nil { return err }
	pointer := argument.pointer
	argument.pointer = 0
	argument.storage = nil
	procCoTaskMemFree.Call(pointer)
	runtime.KeepAlive(argument)
	if argument.ownedCell != nil {
		if err := errors.Join(argument.ownedCell.Close(), argument.ownedCell.RetryCleanup()); err != nil { return err }
	}
	return nil
}


// InitializeOutput resets the native cell to the zero state required for a
// pure [out] parameter. In particular, BSTR* and interface** cells must start
// NULL rather than owning an allocated empty value that a callee may replace.
func (argument *NativeAutomationByRefArgument) InitializeOutput() error {
	release, err := argument.beginOperation("InitializeOutput")
	if err != nil { return err }
	defer release()
	return argument.initializeOutput()
}

func (argument *NativeAutomationByRefArgument) initializeOutput() error {
	if argument == nil {
		return fmt.Errorf("native ByRef storage is closed")
	}
	releaseUse, err := argument.scope.BeginUse()
	if err != nil { return fmt.Errorf("begin ByRef output initialization scope use: %w", err) }
	defer releaseUse()
	if argument.pointer == 0 {
		return fmt.Errorf("native ByRef storage is closed")
	}
	switch argument.base {
	case AutomationVTVariant:
		return argument.clearVariantCell()
	case AutomationVTBSTR:
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		pointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if pointer != 0 {
			if err := runNativeAutomationCallback("SysFreeString ByRef output", func() error { return freeNativeAutomationBSTRCall(pointer) }); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	case AutomationVTUnknown:
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		pointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if pointer != 0 {
			if err := runNativeAutomationCallback("IUnknown::Release ByRef output", func() error { return releaseNativeAutomationByRefUnknownCall(pointer) }); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	case AutomationVTDispatch:
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		pointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if pointer != 0 {
			if err := runNativeAutomationCallback("IDispatch::Release ByRef output", func() error { return releaseNativeAutomationByRefDispatchCall(pointer) }); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	case AutomationVTArray | AutomationVTVariant:
		bytes := unsafe.Slice((*byte)(argument.storage), 8)
		pointer := uintptr(binary.LittleEndian.Uint64(bytes))
		if pointer != 0 {
			if err := procSafeArrayDestroy.Find(); err != nil { return err }
			var destroyErr error
			callbackErr := runNativeAutomationCallback("SafeArrayDestroy pure ByRef output", func() error {
				hr := safeArrayDestroyCall(pointer)
				if int32(uint32(hr)) < 0 { destroyErr = fmt.Errorf("SafeArrayDestroy pure [out] value failed with HRESULT %#x", uint32(hr)) }
				return nil
			})
			if err := errors.Join(destroyErr, callbackErr); err != nil { return err }
			binary.LittleEndian.PutUint64(bytes, 0)
		}
	case AutomationVTDecimal:
		// DECIMAL is a 16-byte structure, unlike the eight-byte scalar cells.
		clear(unsafe.Slice((*byte)(argument.storage), 16))
	default:
		clear(unsafe.Slice((*byte)(argument.storage), 8))
	}
	return nil
}


// zeroAutomationByRefValue returns the neutral portable value used when a
// pending ByRef publication is abandoned during cleanup.
func zeroAutomationByRefValue(base AutomationVARTYPE) (AutomationValue, error) {
	if base == AutomationVTUnknown { return AutomationValue{VARTYPE: AutomationVTUnknown}, nil }
	value, err := zeroAutomationByRefVariant(base)
	if err != nil { return AutomationValue{}, err }
	return VariantToAutomationValue(value)
}

// DECIMAL is a 16-byte OLE structure: reserved, scale, sign, Hi32, Lo64.
// VT_DECIMAL ByRef points to DECIMAL itself, not to the VARIANT union.
func writeNativeAutomationDecimal(pointer unsafe.Pointer, text string) error {
	if pointer == nil { return fmt.Errorf("nil native DECIMAL pointer") }
	rational, ok := new(big.Rat).SetString(text)
	if !ok { return fmt.Errorf("invalid VT_DECIMAL value %q", text) }
	denominator := new(big.Int).Set(rational.Denom())
	magnitude := new(big.Int).Abs(new(big.Int).Set(rational.Num()))
	var scale uint8
	found := false
	for candidate := uint8(0); candidate <= 28; candidate++ {
		factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(candidate)), nil)
		product := new(big.Int).Mul(magnitude, factor)
		quotient, remainder := new(big.Int).QuoRem(product, denominator, new(big.Int))
		if remainder.Sign() == 0 { magnitude = quotient; scale = candidate; found = true; break }
	}
	if !found { return fmt.Errorf("VT_DECIMAL value %q exceeds 28 decimal places", text) }
	if magnitude.BitLen() > 96 { return fmt.Errorf("VT_DECIMAL value %q exceeds 96-bit magnitude", text) }
	bytes := unsafe.Slice((*byte)(pointer), 16)
	clear(bytes)
	bytes[2] = scale
	if rational.Sign() < 0 { bytes[3] = 0x80 }
	binary.LittleEndian.PutUint32(bytes[4:8], uint32(new(big.Int).Rsh(new(big.Int).Set(magnitude), 64).Uint64()))
	binary.LittleEndian.PutUint64(bytes[8:16], new(big.Int).And(magnitude, new(big.Int).SetUint64(^uint64(0))).Uint64())
	return nil
}

func readNativeAutomationDecimal(pointer unsafe.Pointer) (string, error) {
	if pointer == nil { return "", fmt.Errorf("nil native DECIMAL pointer") }
	bytes := unsafe.Slice((*byte)(pointer), 16)
	scale := bytes[2]
	if scale > 28 { return "", fmt.Errorf("invalid native DECIMAL scale %d", scale) }
	if bytes[3] != 0 && bytes[3] != 0x80 { return "", fmt.Errorf("invalid native DECIMAL sign %#x", bytes[3]) }
	magnitude := new(big.Int).SetUint64(binary.LittleEndian.Uint64(bytes[8:16]))
	hi := new(big.Int).SetUint64(uint64(binary.LittleEndian.Uint32(bytes[4:8])))
	hi.Lsh(hi, 64)
	magnitude.Or(magnitude, hi)
	if bytes[3] == 0x80 { magnitude.Neg(magnitude) }
	denominator := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	return new(big.Rat).SetFrac(magnitude, denominator).RatString(), nil
}
