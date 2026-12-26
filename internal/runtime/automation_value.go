package runtime

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"time"
)

// AutomationVARTYPE mirrors stable COM VARTYPE constants without importing
// platform-specific Windows headers.
type AutomationVARTYPE uint16

const (
	AutomationVTEmpty AutomationVARTYPE = 0
	AutomationVTNull AutomationVARTYPE = 1
	AutomationVTI2 AutomationVARTYPE = 2
	AutomationVTI4 AutomationVARTYPE = 3
	AutomationVTR4 AutomationVARTYPE = 4
	AutomationVTR8 AutomationVARTYPE = 5
	AutomationVTCurrency AutomationVARTYPE = 6
	AutomationVTDate AutomationVARTYPE = 7
	AutomationVTBSTR AutomationVARTYPE = 8
	AutomationVTDispatch AutomationVARTYPE = 9
	AutomationVTUnknown AutomationVARTYPE = 13
	AutomationVTError AutomationVARTYPE = 10
	AutomationVTBool AutomationVARTYPE = 11
	AutomationVTVariant AutomationVARTYPE = 12
	AutomationVTDecimal AutomationVARTYPE = 14
	AutomationVTI1 AutomationVARTYPE = 16
	AutomationVTUI1 AutomationVARTYPE = 17
	AutomationVTUI2 AutomationVARTYPE = 18
	AutomationVTUI4 AutomationVARTYPE = 19
	AutomationVTI8 AutomationVARTYPE = 20
	AutomationVTUI8 AutomationVARTYPE = 21
	AutomationVTArray AutomationVARTYPE = 0x2000
	AutomationVTByRef AutomationVARTYPE = 0x4000
)

const maxAutomationVariantDepth = 128

// AutomationDISP_E_PARAMNOTFOUND is the HRESULT payload used by COM to
// represent an omitted optional argument in a VT_ERROR VARIANT.
const AutomationDISP_E_PARAMNOTFOUND int32 = -2147352572

// AutomationOwnedObjectReference is an explicit ownership contract for native
// object references carried by AutomationValue. CloneAutomationObjectReference
// must return a distinct wrapper owning one independent native reference.
// Ordinary VBA Host objects need not implement this interface.
type AutomationOwnedObjectReference interface {
	Object
	CloneAutomationObjectReference() (Object, error)
	Close() error
}

// automationValueHasOwnedObjectReference reports whether a value graph
// contains native COM wrappers with explicit independent ownership.
func automationValueHasOwnedObjectReference(value AutomationValue) bool {
	if _, ok := value.Value.(AutomationOwnedObjectReference); ok { return true }
	if values, ok := value.Value.([]AutomationValue); ok {
		for _, element := range values {
			if automationValueHasOwnedObjectReference(element) { return true }
		}
	}
	return false
}

// CloneOwnedAutomationValue duplicates every explicitly owned native object
// reference in a value, including nested SAFEARRAY elements. Ordinary Host
// objects remain identity-preserving references. VT_BYREF descriptors retain
// their shared reference cell and do not duplicate the borrowed target.
// AutomationCloneError reports a clone failure and retains any native
// references whose rollback Release also failed. Call RetryCleanup to retry
// those releases; the cleanup scope remains attached to this error.
// AutomationPanicError preserves the original value passed to panic when
// external Automation providers panic during cloning. Error-valued payloads
// remain discoverable through errors.Is/errors.As; non-error payloads remain
// available through the Value field and errors.As.
type AutomationPanicError struct {
	Value any
}

func (err *AutomationPanicError) Error() string {
	if err == nil {
		return "panic while cloning Automation value"
	}
	return fmt.Sprintf("panic while cloning Automation value: %s", describeAutomationPanicValue(err.Value))
}

func (err *AutomationPanicError) Unwrap() error {
	if err == nil {
		return nil
	}
	cause, _ := err.Value.(error)
	return cause
}

// AutomationCloseError reports a failed close of an owned Automation value.
// Cleanup retains every COM Release that failed or panicked, allowing callers
// to retry without repeating successful releases.
type AutomationCloseError struct {
	Cause error
	Cleanup *AutomationResourceScope
}

func (err *AutomationCloseError) Error() string {
	if err == nil { return "<nil>" }
	if err.Cleanup != nil { return fmt.Sprintf("%v (Automation cleanup remains pending)", err.Cause) }
	if err.Cause == nil { return "Automation value close failed" }
	return err.Cause.Error()
}

func (err *AutomationCloseError) Unwrap() error {
	if err == nil { return nil }
	return err.Cause
}

// RetryCleanup retries only native Release operations that did not complete.
func (err *AutomationCloseError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil { return nil }
	closeErr := err.Cleanup.Close()
	waitErr := err.Cleanup.WaitForClose()
	if waitErr != nil { return waitErr }
	return closeErr
}

type AutomationCloneError struct {
	Cause error
	Cleanup *AutomationResourceScope

	// deferFirstRetry prevents the transaction-level admission pass from
	// immediately repeating a rollback that already failed inside a nested
	// clone or panicked. The obligation remains queued for an explicit retry.
	deferFirstRetry bool
}

func (err *AutomationCloneError) Error() string {
	if err == nil { return "<nil>" }
	if err.Cause == nil {
		if err.Cleanup != nil {
			return "Automation value clone failed (rollback cleanup remains pending)"
		}
		return "Automation value clone failed"
	}
	if err.Cleanup != nil {
		return fmt.Sprintf("%v (rollback cleanup remains pending)", err.Cause)
	}
	return err.Cause.Error()
}

func (err *AutomationCloneError) Unwrap() error {
	if err == nil { return nil }
	return err.Cause
}

// cleanupPanicked also inspects the retained scope's last close result. The
// panic classification normally travels through Cause, but nested clone
// rollback scopes can defer the actual close result to their own scope state.
func (err *AutomationCloneError) cleanupPanicked() bool {
	if err == nil {
		return false
	}
	if errors.Is(err.Cause, ErrAutomationResourceCleanupPanicked) {
		return true
	}
	if err.Cleanup == nil {
		return false
	}
	return errors.Is(err.Cleanup.Status().LastCloseError, ErrAutomationResourceCleanupPanicked)
}

// RetryCleanup retries only native references whose rollback Release failed.
func (err *AutomationCloneError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil { return nil }
	closeErr := err.Cleanup.Close()
	// Scope.Close intentionally returns immediately for a concurrent or
	// re-entrant close pass. RetryCleanup is an external observation API:
	// wait for that pass so a concurrent caller cannot mistake "in progress"
	// for successful release.
	waitErr := err.Cleanup.WaitForClose()
	if waitErr != nil {
		return waitErr
	}
	return closeErr
}

// CloneOwnedAutomationValue duplicates every explicitly owned native object
// reference in a value, including nested SAFEARRAY elements. If clone fails,
// references acquired by this operation are released in reverse order. Any
// failed rollback releases remain reachable through AutomationCloneError.
func CloneOwnedAutomationValue(value AutomationValue) (AutomationValue, error) {
	acquired := make([]AutomationOwnedObjectReference, 0)
	clonedAliases := make(map[automationOwnedReferenceIdentity]AutomationOwnedObjectReference)
	var clone AutomationValue
	var err error
	// A native AddRef/QueryInterface provider is external code. Treat a panic
	// like a failed clone so references acquired earlier in this traversal are
	// still rolled back and any failed Release remains retryable.
	completed := false
	partialCloneReturned := false
	func() {
		defer func() {
			if !completed {
				// Do not use recovered != nil as the panic detector: with
				// GODEBUG=panicnil=1, recover returns nil for panic(nil).
				// Completion state distinguishes a normal return from every panic.
				recovered := recover()
				clone = AutomationValue{}
				err = &AutomationPanicError{Value: recovered}
			}
		}()
		clone, err = cloneOwnedAutomationValue(value, 0, &acquired, clonedAliases, &partialCloneReturned)
		completed = true
	}()
	if err == nil { return clone, nil }

	var rollbackFailures []AutomationOwnedObjectReference
	var rollbackErr error
	for i := len(acquired)-1; i >= 0; i-- {
		if closeErr := runAutomationResourceCleanup(acquired[i].Close); closeErr != nil {
			rollbackFailures = append(rollbackFailures, acquired[i])
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("rollback COM reference %d: %w", i, closeErr))
		}
	}

	var nestedCloneErr *AutomationCloneError
	hasNestedCleanup := errors.As(err, &nestedCloneErr) && nestedCloneErr != nil && nestedCloneErr.Cleanup != nil
	// A malformed provider-returned partial clone already carries its own
	// retryable cleanup scope. When this traversal acquired no earlier
	// references, preserve that exact obligation instead of wrapping it in a
	// second scope whose callback would recursively retry the first scope.
	// The extra wrapper obscures the first explicit retry and can leave the
	// original partial Close untouched when the outer scope has no resources
	// of its own to discharge.
	directCloneErr, directCloneFailure := err.(*AutomationCloneError)
	if len(rollbackFailures) == 0 && directCloneFailure &&
		directCloneErr != nil && directCloneErr.Cleanup != nil {
		return AutomationValue{}, directCloneErr
	}
	if len(rollbackFailures) == 0 && !hasNestedCleanup {
		return AutomationValue{}, fmt.Errorf("clone Automation value: %w", err)
	}

	var cleanup AutomationResourceScope
	// Register in reverse failure order because the scope itself closes in
	// reverse registration order. This preserves reverse acquisition cleanup.
	for i := len(rollbackFailures)-1; i >= 0; i-- {
		reference := rollbackFailures[i]
		if _, ownErr := cleanup.Own(reference.Close); ownErr != nil {
			rollbackErr = errors.Join(rollbackErr, ownErr)
		}
	}
	// A nested clone can fail its own immediate cleanup before this frame
	// rolls back earlier acquisitions. Register it last so reverse-order
	// scope cleanup retries that later failure first.
	if hasNestedCleanup {
		if _, ownErr := cleanup.Own(nestedCloneErr.RetryCleanup); ownErr != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("retain nested clone cleanup: %w", ownErr))
		}
	}
	return AutomationValue{}, &AutomationCloneError{
		Cause: errors.Join(fmt.Errorf("clone Automation value: %w", err), rollbackErr),
		Cleanup: &cleanup,
		// A provider-returned partial clone has its own immediate rollback attempt;
		// preserve the established immediate retry for that case. By contrast,
		// when a later nested array element fails, earlier successful siblings
		// have already been rolled back here. Defer their retry to the caller's
		// next cleanup pass rather than invoking Release twice in one StageBatch.
		deferFirstRetry: hasNestedCleanup || errors.Is(rollbackErr, ErrAutomationResourceCleanupPanicked) ||
			(len(rollbackFailures) > 0 && !partialCloneReturned),
	}
}

func cloneOwnedAutomationValue(value AutomationValue, depth int, acquired *[]AutomationOwnedObjectReference, clonedAliases map[automationOwnedReferenceIdentity]AutomationOwnedObjectReference, partialCloneReturned *bool) (AutomationValue, error) {
	if depth > maxAutomationVariantDepth {
		return AutomationValue{}, fmt.Errorf("Automation VARIANT nesting exceeds %d levels", maxAutomationVariantDepth)
	}
	if err := value.Validate(); err != nil {
		return AutomationValue{}, err
	}
	if value.VARTYPE&AutomationVTByRef != 0 {
		return AutomationValue{VARTYPE: value.VARTYPE, Reference: value.Reference}, nil
	}
	out := AutomationValue{
		VARTYPE: value.VARTYPE,
		Bounds: append([]ArrayBound(nil), value.Bounds...),
	}
	if items, ok := value.Value.([]AutomationValue); ok {
		cloned := make([]AutomationValue, len(items))
		for i := range items {
			item, err := cloneOwnedAutomationValue(items[i], depth+1, acquired, clonedAliases, partialCloneReturned)
			if err != nil {
				return AutomationValue{}, fmt.Errorf("clone Automation array element %d: %w", i, err)
			}
			cloned[i] = item
		}
		out.Value = cloned
		return out, nil
	}
	switch payload := value.Value.(type) {
	case AutomationBSTR:
		out.Value = payload.Clone()
	case []uint16:
		out.Value = cloneUTF16Units(payload)
	default:
		out.Value = value.Value
	}
	if (value.VARTYPE == AutomationVTUnknown || value.VARTYPE == AutomationVTDispatch) && value.Value != nil {
		if owned, ok := value.Value.(AutomationOwnedObjectReference); ok {
			// An interface containing a typed nil pointer is not itself nil.
			// Calling CloneAutomationObjectReference on it can panic inside
			// provider code, so reject this malformed owned reference before
			// crossing the external Automation boundary.
			if isNilAutomationReference(owned) {
				return AutomationValue{}, fmt.Errorf("clone COM object reference: nil owned reference %T", owned)
			}
			if key, identifiable := automationOwnedReferenceKey(owned); identifiable {
				if existing, found := clonedAliases[key]; found {
					out.Value = existing
					return out, nil
				}
			}
			clone, err := owned.CloneAutomationObjectReference()
			if err != nil {
				// A provider may have acquired a native reference before it
				// discovered an error. A distinct owned wrapper is therefore part
				// of this operation's rollback set even when the provider also
				// returns an error. Never treat the source wrapper as a partial
				// clone: closing it would release ownership held by the caller.
				if partial, ok := clone.(AutomationOwnedObjectReference); ok && !isNilAutomationReference(partial) {
					if sourceKey, sourceIdentifiable := automationOwnedReferenceKey(owned); sourceIdentifiable {
						if partialKey, partialIdentifiable := automationOwnedReferenceKey(partial); partialIdentifiable && partialKey == sourceKey {
							return AutomationValue{}, errors.Join(
								fmt.Errorf("clone COM object reference: provider returned the source wrapper instead of an independent partial clone"),
							fmt.Errorf("clone COM object reference: %w", err),
							)
						}
					}
					if partialCloneReturned != nil {
						*partialCloneReturned = true
					}
					*acquired = append(*acquired, partial)
				} else if closer, canClose := clone.(interface{ Close() error }); canClose && !isNilAutomationReference(closer) {
					// A malformed partial clone cannot participate in the normal
					// typed rollback slice, but it still must not be abandoned.
					if closeErr := runAutomationResourceCleanup(closer.Close); closeErr != nil {
						contractErr := fmt.Errorf("clone COM object reference: %w", err)
						contractErr = errors.Join(contractErr, fmt.Errorf("release partial COM clone: %w", closeErr))
						var cleanup AutomationResourceScope
						if _, ownErr := cleanup.Own(closer.Close); ownErr != nil {
							contractErr = errors.Join(contractErr, fmt.Errorf("retain partial COM clone cleanup: %w", ownErr))
						}
						return AutomationValue{}, &AutomationCloneError{
							Cause: contractErr,
						Cleanup: &cleanup,
						deferFirstRetry: errors.Is(closeErr, ErrAutomationResourceCleanupPanicked),
					}
					}
				}
				return AutomationValue{}, fmt.Errorf("clone COM object reference: %w", err)
			}
			if isNilAutomationReference(clone) {
				return AutomationValue{}, fmt.Errorf("clone COM object reference: provider returned a nil clone without an error")
			}
			ownedClone, ok := clone.(AutomationOwnedObjectReference)
			if !ok {
				contractErr := fmt.Errorf("cloned COM object reference %T does not implement AutomationOwnedObjectReference", clone)
				if closer, canClose := clone.(interface{ Close() error }); canClose {
					if closeErr := runAutomationResourceCleanup(closer.Close); closeErr != nil {
						contractErr = errors.Join(contractErr, fmt.Errorf("release invalid cloned COM reference: %w", closeErr))
						var cleanup AutomationResourceScope
						if _, ownErr := cleanup.Own(closer.Close); ownErr != nil {
							contractErr = errors.Join(contractErr, fmt.Errorf("retain invalid cloned COM reference for retry: %w", ownErr))
						}
						return AutomationValue{}, &AutomationCloneError{
							Cause: contractErr,
							Cleanup: &cleanup,
							deferFirstRetry: errors.Is(closeErr, ErrAutomationResourceCleanupPanicked),
						}
					}
				}
				return AutomationValue{}, contractErr
			}
			// The clone contract requires a distinct wrapper. Returning the
			// source wrapper would transfer the caller's existing ownership
			// into this rollback set and could release a reference we do not own.
			if sourceKey, sourceIdentifiable := automationOwnedReferenceKey(owned); sourceIdentifiable {
				if cloneKey, cloneIdentifiable := automationOwnedReferenceKey(ownedClone); cloneIdentifiable && cloneKey == sourceKey {
					return AutomationValue{}, fmt.Errorf("clone COM object reference: provider returned the source wrapper instead of an independent clone")
				}
			}
			*acquired = append(*acquired, ownedClone)
			if key, identifiable := automationOwnedReferenceKey(owned); identifiable {
				clonedAliases[key] = ownedClone
			}
			out.Value = ownedClone
		}
	}
	return out, nil
}

// automationOwnedReferenceIdentity identifies pointer-backed wrappers. A repeated
// occurrence of the same wrapper is an alias to one owned reference, not a
// second independent COM reference. Clone operations create distinct wrappers.
type automationOwnedReferenceIdentity struct {
	typ reflect.Type
	ptr uintptr
}

func isNilAutomationReference(reference any) bool {
	if reference == nil {
		return true
	}
	value := reflect.ValueOf(reference)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func automationOwnedReferenceKey(reference AutomationOwnedObjectReference) (automationOwnedReferenceIdentity, bool) {
	if isNilAutomationReference(reference) {
		return automationOwnedReferenceIdentity{}, false
	}
	value := reflect.ValueOf(reference)
	if value.Kind() != reflect.Ptr {
		return automationOwnedReferenceIdentity{}, false
	}
	return automationOwnedReferenceIdentity{typ: value.Type(), ptr: value.Pointer()}, true
}

// CloseOwnedAutomationValue releases only explicitly owned native object
// wrappers in this value. Repeated aliases to the same pointer-backed wrapper
// are released once. Ordinary Host objects and VT_BYREF targets are untouched.
func CloseOwnedAutomationValue(value AutomationValue) error {
	scope, _, err := automationValueCleanupScope(value)
	if err != nil {
		return fmt.Errorf("prepare Automation value cleanup: %w", err)
	}
	if err := scope.Close(); err != nil {
		return &AutomationCloseError{Cause: err, Cleanup: scope}
	}
	return nil
}

// AutomationValue is an owned, platform-neutral Automation VARIANT payload.
// Native adapters remain responsible for BSTR/SAFEARRAY allocation and COM
// object reference counting.
type AutomationValue struct {
	VARTYPE AutomationVARTYPE
	Value any
	Bounds []ArrayBound
	// Reference is non-nil only for an explicit VT_BYREF descriptor.
	Reference AutomationReference
}

// Validate checks payload types, modifier combinations, array bounds and
// recursive nesting before a value crosses the runtime/adapter boundary.
func (value AutomationValue) Validate() error {
	return value.validateDepth(0)
}

func (value AutomationValue) validateDepth(depth int) error {
	if depth > maxAutomationVariantDepth {
		return fmt.Errorf("Automation VARIANT nesting exceeds %d levels", maxAutomationVariantDepth)
	}
	if value.VARTYPE&AutomationVTByRef != 0 {
		if value.Reference == nil {
			return fmt.Errorf("VT_BYREF requires an explicit reference cell")
		}
		if value.Value != nil || len(value.Bounds) != 0 {
			return fmt.Errorf("VT_BYREF descriptor must store its payload only in the reference cell")
		}
		baseType := value.VARTYPE &^ AutomationVTByRef
		current, _, err := readAutomationReferenceSnapshot(value.Reference)
		if err != nil {
			return fmt.Errorf("VT_BYREF reference read: %w", err)
		}
		if baseType != AutomationVTVariant && current.VARTYPE != baseType {
			validationErr := fmt.Errorf("VT_BYREF reference contains VARTYPE %#x, descriptor requires %#x", current.VARTYPE, baseType)
			if _, independentlyOwned := value.Reference.(interface{ ownsAutomationReferenceSnapshots() }); independentlyOwned {
				return errors.Join(validationErr, closeAutomationReferenceSnapshot(value.Reference, current))
			}
			return validationErr
		}
		validationErr := current.validateDepth(depth + 1)
		if _, independentlyOwned := value.Reference.(interface{ ownsAutomationReferenceSnapshots() }); independentlyOwned {
			return errors.Join(validationErr, closeAutomationReferenceSnapshot(value.Reference, current))
		}
		return validationErr
	}
	if value.Reference != nil {
		return fmt.Errorf("non-ByRef Automation value must not carry a reference cell")
	}
	if value.VARTYPE&AutomationVTArray != 0 {
		if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
			return fmt.Errorf("unsupported Automation SAFEARRAY VARTYPE %#x", value.VARTYPE)
		}
		items, ok := value.Value.([]AutomationValue)
		if !ok {
			return fmt.Errorf("Automation SAFEARRAY payload has type %T", value.Value)
		}
		if len(value.Bounds) == 0 {
			if len(items) != 0 {
				return fmt.Errorf("Automation array has elements but no bounds")
			}
			return nil
		}
		count, err := arrayElementCount(value.Bounds)
		if err != nil {
			return fmt.Errorf("invalid Automation SAFEARRAY bounds: %w", err)
		}
		if count != len(items) {
			return fmt.Errorf("Automation array bounds describe %d elements, payload has %d", count, len(items))
		}
		for i := range items {
			if err := items[i].validateDepth(depth + 1); err != nil {
				return fmt.Errorf("Automation array element %d: %w", i, err)
			}
		}
		return nil
	}
	if len(value.Bounds) != 0 {
		return fmt.Errorf("scalar Automation VARTYPE %#x must not carry array bounds", value.VARTYPE)
	}
	switch value.VARTYPE {
	case AutomationVTEmpty, AutomationVTNull:
		if value.Value != nil {
			return fmt.Errorf("Automation VARTYPE %#x must not carry a payload", value.VARTYPE)
		}
	case AutomationVTVariant:
		// A standalone VT_VARIANT marker represents an empty native VARIANT
		// cell. Non-empty VARIANT payloads are represented by their concrete
		// contained VARTYPE in AutomationValue.
		if value.Value != nil {
			return fmt.Errorf("VT_VARIANT marker must not carry a payload")
		}
	case AutomationVTError:
		if _, ok := value.Value.(int32); !ok { return fmt.Errorf("VT_ERROR payload has type %T", value.Value) }
	case AutomationVTBool:
		if _, ok := value.Value.(bool); !ok { return fmt.Errorf("VT_BOOL payload has type %T", value.Value) }
	case AutomationVTI1:
		if _, ok := value.Value.(int8); !ok { return fmt.Errorf("VT_I1 payload has type %T", value.Value) }
	case AutomationVTUI1:
		if _, ok := value.Value.(uint8); !ok { return fmt.Errorf("VT_UI1 payload has type %T", value.Value) }
	case AutomationVTUI2:
		if _, ok := value.Value.(uint16); !ok { return fmt.Errorf("VT_UI2 payload has type %T", value.Value) }
	case AutomationVTUI4:
		if _, ok := value.Value.(uint32); !ok { return fmt.Errorf("VT_UI4 payload has type %T", value.Value) }
	case AutomationVTUI8:
		if _, ok := value.Value.(uint64); !ok { return fmt.Errorf("VT_UI8 payload has type %T", value.Value) }
	case AutomationVTI2:
		if _, ok := value.Value.(int16); !ok { return fmt.Errorf("VT_I2 payload has type %T", value.Value) }
	case AutomationVTI4:
		if _, ok := value.Value.(int32); !ok { return fmt.Errorf("VT_I4 payload has type %T", value.Value) }
	case AutomationVTI8, AutomationVTCurrency:
		if _, ok := value.Value.(int64); !ok { return fmt.Errorf("VARTYPE %#x payload has type %T", value.VARTYPE, value.Value) }
	case AutomationVTR4:
		if _, ok := value.Value.(float32); !ok { return fmt.Errorf("VT_R4 payload has type %T", value.Value) }
	case AutomationVTR8:
		if _, ok := value.Value.(float64); !ok { return fmt.Errorf("VT_R8 payload has type %T", value.Value) }
	case AutomationVTDecimal:
		s, ok := value.Value.(string)
		if !ok { return fmt.Errorf("VT_DECIMAL payload has type %T", value.Value) }
		if _, ok := new(big.Rat).SetString(s); !ok { return fmt.Errorf("invalid VT_DECIMAL payload %q", s) }
	case AutomationVTDate:
		if _, ok := value.Value.(time.Time); !ok { return fmt.Errorf("VT_DATE payload has type %T", value.Value) }
	case AutomationVTBSTR:
		switch value.Value.(type) {
		case string, AutomationBSTR:
		default:
			return fmt.Errorf("VT_BSTR payload has type %T", value.Value)
		}
	case AutomationVTDispatch, AutomationVTUnknown:
		if value.Value != nil {
			if _, ok := value.Value.(Object); !ok { return fmt.Errorf("VARTYPE %#x payload has type %T", value.VARTYPE, value.Value) }
		}
	default:
		return fmt.Errorf("unsupported Automation VARTYPE %#x", value.VARTYPE)
	}
	return nil
}

// VariantToAutomationValue converts supported scalar and Variant-array values.
// It does not allocate native COM resources.
func VariantToAutomationValue(value Variant) (AutomationValue, error) {
	return variantToAutomationValue(value, 0)
}

func variantToAutomationValue(value Variant, depth int) (AutomationValue, error) {
	if depth > maxAutomationVariantDepth {
		return AutomationValue{}, fmt.Errorf("VBA Variant nesting exceeds %d levels", maxAutomationVariantDepth)
	}
	out := AutomationValue{}
	switch value.Kind() {
	case EmptyKind:
		out.VARTYPE = AutomationVTEmpty
	case NullKind:
		out.VARTYPE = AutomationVTNull
	case MissingKind:
		out.VARTYPE, out.Value = AutomationVTError, AutomationDISP_E_PARAMNOTFOUND
	case ErrorKind:
		code, _ := value.ErrorCode()
		out.VARTYPE, out.Value = AutomationVTError, code
	case BooleanKind:
		v, _ := value.Bool()
		out.VARTYPE, out.Value = AutomationVTBool, v
	case ByteKind:
		v, _ := value.Uint64()
		out.VARTYPE, out.Value = AutomationVTUI1, uint8(v)
	case IntegerKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTI2, int16(v)
	case LongKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTI4, int32(v)
	case LongLongKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTI8, v
	case SingleKind:
		v, _ := value.Float64()
		out.VARTYPE, out.Value = AutomationVTR4, float32(v)
	case DoubleKind:
		v, _ := value.Float64()
		out.VARTYPE, out.Value = AutomationVTR8, v
	case CurrencyKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTCurrency, v
	case DecimalKind:
		v, err := value.DecimalValue()
		if err != nil { return AutomationValue{}, err }
		out.VARTYPE, out.Value = AutomationVTDecimal, v.RatString()
	case DateKind:
		v, _ := value.Time()
		out.VARTYPE, out.Value = AutomationVTDate, v
	case StringKind:
		v, err := VariantToAutomationBSTR(value)
		if err != nil { return AutomationValue{}, err }
		out.VARTYPE, out.Value = AutomationVTBSTR, v
	case ObjectKind:
		v, _ := value.Object()
		if _, ok := v.(interface{ isNativeAutomationUnknownReference() }); ok {
			out.VARTYPE, out.Value = AutomationVTUnknown, v
		} else {
			out.VARTYPE, out.Value = AutomationVTDispatch, v
		}
	case NothingKind:
		out.VARTYPE = AutomationVTDispatch
	case ArrayKind:
		elements, err := value.Elements()
		if err != nil { return AutomationValue{}, err }
		out.VARTYPE = AutomationVTArray | AutomationVTVariant
		out.Bounds, err = value.ArrayBounds()
		if err != nil { return AutomationValue{}, err }
		items := make([]AutomationValue, len(elements))
		for i := range elements {
			items[i], err = variantToAutomationValue(elements[i], depth+1)
			if err != nil { return AutomationValue{}, fmt.Errorf("Automation array element %d: %w", i, err) }
		}
		out.Value = items
	default:
		return AutomationValue{}, fmt.Errorf("VBA subtype %d has no supported Automation representation", value.Kind())
	}
	if err := out.Validate(); err != nil {
		return AutomationValue{}, err
	}
	return out, nil
}


// CloseAutomationVariantObjects releases native COM wrappers contained in a
// Variant returned from AutomationValueToVariant. Ordinary Host objects are
// unaffected. Callers that decode VT_BYREF object values own this cleanup.
func CloseAutomationVariantObjects(value Variant) error {
	automation, err := VariantToAutomationValue(value)
	if err != nil { return err }
	return CloseOwnedAutomationValue(automation)
}

// AutomationValueToVariant converts a validated portable Automation payload
// back into a VBA Variant. Independently-owned VT_BYREF snapshots are tracked
// as one conversion transaction: an error in a later array element releases
// snapshots produced by earlier elements, while success transfers them to the
// returned Variant's caller.
// AutomationValueConversionPanicError reports a panic raised by a provider
// callback while converting an Automation value. Any snapshots already
// acquired by the conversion transaction are rolled back before it is returned.
type AutomationValueConversionPanicError struct {
	Value any
}

func (err *AutomationValueConversionPanicError) Error() string {
	if err == nil {
		return "Automation value conversion panicked"
	}
	return fmt.Sprintf("Automation value conversion panicked: %s", describeAutomationPanicValue(err.Value))
}

func (err *AutomationValueConversionPanicError) Unwrap() error {
	if err == nil {
		return nil
	}
	cause, _ := err.Value.(error)
	return cause
}

func AutomationValueToVariant(value AutomationValue) (converted Variant, resultErr error) {
	cleanup := &AutomationResourceScope{}
	var resources []*AutomationResource
	completed := false
	defer func() {
		if !completed {
			panicValue := recover()
			converted = Variant{}
			resultErr = errors.Join(&AutomationValueConversionPanicError{Value: panicValue}, cleanup.Close())
		}
	}()

	converted, resultErr = automationValueToVariant(value, cleanup, &resources, 0)
	if resultErr != nil {
		resultErr = errors.Join(resultErr, cleanup.Close())
		completed = true
		return Variant{}, resultErr
	}
	if err := disownAutomationResources(resources); err != nil {
		resultErr = errors.Join(fmt.Errorf("transfer converted Automation snapshots: %w", err), cleanup.Close())
		completed = true
		return Variant{}, resultErr
	}
	completed = true
	return converted, nil
}

func automationValueToVariant(value AutomationValue, cleanup *AutomationResourceScope, resources *[]*AutomationResource, depth int) (Variant, error) {
	if depth > maxAutomationVariantDepth {
		return Variant{}, fmt.Errorf("Automation VARIANT nesting exceeds %d levels", maxAutomationVariantDepth)
	}
	if value.VARTYPE&AutomationVTByRef != 0 {
		if value.Reference == nil || value.Value != nil || len(value.Bounds) != 0 {
			return Variant{}, fmt.Errorf("invalid VT_BYREF descriptor")
		}
		current, _, err := readAutomationReferenceSnapshot(value.Reference)
		if err != nil {
			return Variant{}, err
		}
		_, independentlyOwned := value.Reference.(interface{ ownsAutomationReferenceSnapshots() })
		if independentlyOwned {
			resource, ownErr := cleanup.Own(func() error {
				return closeAutomationReferenceSnapshot(value.Reference, current)
			})
			if ownErr != nil {
				return Variant{}, errors.Join(ownErr, closeAutomationReferenceSnapshot(value.Reference, current))
			}
			*resources = append(*resources, resource)
		}
		baseType := value.VARTYPE &^ AutomationVTByRef
		if baseType != AutomationVTVariant && current.VARTYPE != baseType {
			return Variant{}, fmt.Errorf("VT_BYREF reference contains VARTYPE %#x, descriptor requires %#x", current.VARTYPE, baseType)
		}
		// Do not recursively Validate the snapshot here: nested arrays may
		// contain further ByRef descriptors, and validation would read those
		// references once before the conversion recursively reads them again.
		// The recursive conversion validates each value while acquiring each
		// independently-owned snapshot exactly once.
		return automationValueToVariant(current, cleanup, resources, depth + 1)
	}
	if value.VARTYPE&AutomationVTArray != 0 {
		// Validate the array descriptor without recursively reading VT_BYREF
		// elements. Each reference is read exactly once by the conversion path
		// below; a validation-only snapshot could fail cleanup before the
		// conversion transaction has registered its rollback obligation.
		if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
			return Variant{}, fmt.Errorf("unsupported Automation SAFEARRAY VARTYPE %#x", value.VARTYPE)
		}
		items, ok := value.Value.([]AutomationValue)
		if !ok {
			return Variant{}, fmt.Errorf("Automation SAFEARRAY payload has type %T", value.Value)
		}
		if len(value.Bounds) == 0 {
			if len(items) != 0 {
				return Variant{}, fmt.Errorf("Automation array has elements but no bounds")
			}
			return UnallocatedArray(), nil
		}
		count, err := arrayElementCount(value.Bounds)
		if err != nil {
			return Variant{}, fmt.Errorf("invalid Automation SAFEARRAY bounds: %w", err)
		}
		if count != len(items) {
			return Variant{}, fmt.Errorf("Automation array bounds describe %d elements, payload has %d", count, len(items))
		}
		converted := make([]Variant, len(items))
		for i := range items {
			converted[i], err = automationValueToVariant(items[i], cleanup, resources, depth+1)
			if err != nil {
				return Variant{}, fmt.Errorf("Automation array element %d: %w", i, err)
			}
		}
		return Variant{kind: ArrayKind, array: converted, arrayBounds: append([]ArrayBound(nil), value.Bounds...), arrayDefault: variantPointer(Empty())}, nil
	}
	if err := value.Validate(); err != nil {
		return Variant{}, err
	}
	switch value.VARTYPE {
	case AutomationVTEmpty:
		return Empty(), nil
	case AutomationVTNull:
		return Null(), nil
	case AutomationVTError:
		v := value.Value.(int32)
		if v == -2147352572 {
			return Missing(), nil
		}
		return ErrorValue(v), nil
	case AutomationVTBool:
		return Boolean(value.Value.(bool)), nil
	case AutomationVTI1:
		return Integer(int16(value.Value.(int8))), nil
	case AutomationVTUI1:
		return Byte(value.Value.(uint8)), nil
	case AutomationVTI2:
		return Integer(value.Value.(int16)), nil
	case AutomationVTUI2:
		return Long(int32(value.Value.(uint16))), nil
	case AutomationVTI4:
		return Long(value.Value.(int32)), nil
	case AutomationVTI8:
		return LongLong(value.Value.(int64)), nil
	case AutomationVTUI4:
		return LongLong(int64(value.Value.(uint32))), nil
	case AutomationVTUI8:
		return Decimal(new(big.Rat).SetInt(new(big.Int).SetUint64(value.Value.(uint64))))
	case AutomationVTR4:
		return Single(value.Value.(float32)), nil
	case AutomationVTR8:
		return Double(value.Value.(float64)), nil
	case AutomationVTCurrency:
		return Currency(value.Value.(int64)), nil
	case AutomationVTDecimal:
		r, _ := new(big.Rat).SetString(value.Value.(string))
		return Decimal(r)
	case AutomationVTDate:
		return Date(value.Value.(time.Time)), nil
	case AutomationVTBSTR:
		switch payload := value.Value.(type) {
		case AutomationBSTR:
			return AutomationBSTRToVariant(payload), nil
		case string:
			return String(payload), nil
		default:
			return Variant{}, fmt.Errorf("VT_BSTR payload has type %T", value.Value)
		}
	case AutomationVTDispatch, AutomationVTUnknown:
		if value.Value == nil {
			return Nothing(), nil
		}
		return ObjectValue(value.Value.(Object)), nil
	default:
		return Variant{}, fmt.Errorf("unsupported Automation VARTYPE %#x", value.VARTYPE)
	}
}
