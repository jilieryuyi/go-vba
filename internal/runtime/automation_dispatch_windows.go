//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

type nativeDISPPARAMSLayout struct {
	rgvarg            uintptr
	rgdispidNamedArgs uintptr
	cArgs             uint32
	cNamedArgs        uint32
}

type NativeAutomationDispatchParameters struct {
	layout       nativeDISPPARAMSLayout
	arguments    *NativeAutomationVariantArgBuffer
	namedDISPIDs []int32
	byReferences []*NativeAutomationByRefArgument
}

func BuildNativeAutomationDispatchParameters(call AutomationInvokeCall, scope *AutomationResourceScope) (*NativeAutomationDispatchParameters, error) {
	if scope == nil {
		return nil, fmt.Errorf("nil Automation resource scope")
	}
	if uint64(len(call.Parameters.Arguments)) > uint64(^uint32(0)) || uint64(len(call.Parameters.NamedDISPIDs)) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("DISPPARAMS argument count exceeds UINT limit")
	}
	if len(call.Parameters.NamedDISPIDs) > len(call.Parameters.Arguments) {
		return nil, fmt.Errorf("DISPPARAMS has %d named DISPIDs for %d arguments", len(call.Parameters.NamedDISPIDs), len(call.Parameters.Arguments))
	}
	values := make([]AutomationValue, len(call.Parameters.Arguments))
	byReferences := make([]*NativeAutomationByRefArgument, len(call.Parameters.Arguments))
	aliases := make(map[any]AutomationReference)
	nativeByCell := make(map[AutomationReference]*NativeAutomationByRefArgument)

	// Resolve aliased ByRef inputs before allocating any native cells. If the
	// same caller variable is passed to both [out] and [in,out] formals, the
	// shared cell must retain the input value regardless of argument order.
	initialByRefValues := make(map[any]Variant)
	writebackByRefIdentity := make(map[any]bool)
	for _, argument := range call.Parameters.Arguments {
		if !argument.ByReference || argument.Reference == nil {
			continue
		}
		identity, err := dispatchReferenceIdentity(argument.Reference)
		if err != nil {
			return nil, fmt.Errorf("identify ByRef argument %q: %w", argument.Name, err)
		}
		// A shared caller variable is writable when at least one alias is
		// output-bearing. A pure [in] alias must never suppress a sibling
		// [out] or [in,out] parameter, regardless of argument order.
		if !strings.EqualFold(strings.TrimSpace(argument.Direction), "in") {
			writebackByRefIdentity[identity] = true
		}
	}
	for _, argument := range call.Parameters.Arguments {
		if !argument.ByReference || argument.Reference == nil || strings.EqualFold(strings.TrimSpace(argument.Direction), "out") {
			continue
		}
		identity, err := dispatchReferenceIdentity(argument.Reference)
		if err != nil {
			return nil, fmt.Errorf("identify ByRef input %q: %w", argument.Name, err)
		}
		if _, exists := initialByRefValues[identity]; exists { continue }
		initial, err := argument.Reference.Read()
		if err != nil { return nil, fmt.Errorf("read ByRef input %q: %w", argument.Name, err) }
		initialByRefValues[identity] = initial.Clone()
	}

	for i, argument := range call.Parameters.Arguments {
		variant := argument.Value
		if argument.ByReference {
			if argument.Reference == nil {
				return nil, fmt.Errorf("native DISPPARAMS argument %d is ByRef but has no caller reference", i)
			}
			identity, identityErr := dispatchReferenceIdentity(argument.Reference)
			if identityErr != nil {
				return nil, fmt.Errorf("identify ByRef argument %d: %w", i, identityErr)
			}
			if !strings.EqualFold(strings.TrimSpace(argument.Direction), "out") {
				if initial, exists := initialByRefValues[identity]; exists {
					variant = initial.Clone()
				} else {
					var err error
					variant, err = argument.Reference.Read()
					if err != nil { return nil, fmt.Errorf("read ByRef argument %d: %w", i, err) }
				}
			} else {
				// A pure [out] slot must not read the caller. If an input-bearing
				// alias exists, use its pre-snapshotted value for the shared cell.
				aliasedInput := false
				if initial, exists := initialByRefValues[identity]; exists {
					variant = initial.Clone()
					aliasedInput = true
				}
				if !aliasedInput {
					base := argument.AutomationType
					if base == AutomationVTEmpty { base = AutomationVTVariant }
					if base == AutomationVTArray|AutomationVTVariant {
						variant = UnallocatedArrayWithDefault(Empty())
					} else {
						zero, err := zeroAutomationByRefVariant(base)
						if err != nil { return nil, fmt.Errorf("initialize [out] ByRef argument %d: %w", i, err) }
						variant = zero
					}
				}
			}
		}
		if argument.Missing {
			variant = Missing()
		}
		encoded, err := VariantToAutomationValue(variant)
		if err != nil {
			return nil, fmt.Errorf("encode DISPPARAMS argument %d: %w", i, err)
		}
		if argument.ByReference && argument.AutomationType == AutomationVTUnknown && variant.Kind() == NothingKind {
			encoded.VARTYPE = AutomationVTUnknown
		}
		if argument.ByReference {
			baseType := argument.AutomationType
			if baseType == AutomationVTEmpty {
				if encoded.VARTYPE == AutomationVTEmpty { baseType = AutomationVTVariant } else { baseType = encoded.VARTYPE }
			}
			var cell AutomationReference
			identity, identityErr := dispatchReferenceIdentity(argument.Reference)
			if identityErr != nil {
				return nil, fmt.Errorf("identify ByRef argument %d: %w", i, identityErr)
			}
			cell = aliases[identity]
			if cell == nil {
				cellIdentity := fmt.Sprintf("dispatch:%T:%v", identity, identity)
				if baseType == AutomationVTDispatch || baseType == AutomationVTUnknown || automationValueHasOwnedObjectReference(encoded) {
					cell, err = NewAutomationOwnedReferenceCell(cellIdentity, encoded)
				} else {
					cell, err = NewAutomationReferenceCell(cellIdentity, encoded)
				}
				if err != nil { return nil, err }
				aliases[identity] = cell
			}
			if cell == nil {
				cell, err = NewAutomationReferenceCell(fmt.Sprintf("dispatch-arg:%d", i), encoded)
				if err != nil { return nil, err }
			}
			var descriptor AutomationValue
			if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok {
				descriptor, err = AutomationOwnedByRefValue(ownedCell, baseType)
			} else {
				descriptor, err = AutomationByRefValue(cell.(*AutomationReferenceCell), baseType)
			}
			if err != nil { return nil, fmt.Errorf("prepare ByRef argument %d: %w", i, err) }
			values[i] = AutomationValue{VARTYPE:AutomationVTEmpty}
			native := nativeByCell[cell]
			if native == nil {
				pureOut := strings.EqualFold(strings.TrimSpace(argument.Direction), "out")
				if pureOut {
					if _, hasInputAlias := initialByRefValues[identity]; hasInputAlias {
						native, err = BuildNativeAutomationByRefArgument(descriptor, scope)
					} else {
						native, err = BuildNativeAutomationByRefArgumentUninitialized(descriptor, scope)
					}
				} else {
					native, err = BuildNativeAutomationByRefArgument(descriptor, scope)
				}
				if err != nil {
					if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok {
						err = errors.Join(err, ownedCell.Close(), ownedCell.RetryCleanup())
					}
					return nil, fmt.Errorf("marshal ByRef argument %d: %w", i, err)
				}
				if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok { native.ownedCell = ownedCell }
				if writebackByRefIdentity[identity] {
					native.SetWriteback(argument.Reference.Write)
				}
				nativeByCell[cell] = native
			}
			if native.VARTYPE() != descriptor.VARTYPE {
				return nil, fmt.Errorf("aliased ByRef argument %d has VARTYPE %#x, but the shared reference was first marshaled as %#x", i, descriptor.VARTYPE, native.VARTYPE())
			}
			byReferences[i] = native
		} else {
			values[i] = encoded
		}
	}
	buffer, err := BuildNativeAutomationVariantArgBuffer(values, scope)
	if err != nil {
		return nil, err
	}
	result := &NativeAutomationDispatchParameters{
		arguments:    buffer,
		namedDISPIDs: append([]int32(nil), call.Parameters.NamedDISPIDs...),
		byReferences: byReferences,
	}
	if buffer.Len() > 0 {
		result.layout.rgvarg = buffer.Pointer()
		for i, reference := range byReferences {
			if reference == nil { continue }
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result.layout.rgvarg + uintptr(i)*unsafe.Sizeof(nativeVARIANTARGLayout{})))
			layout.vt = uint16(reference.VARTYPE())
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(reference.Pointer()))
		}
	}
	if len(result.namedDISPIDs) > 0 {
		result.layout.rgdispidNamedArgs = uintptr(unsafe.Pointer(&result.namedDISPIDs[0]))
	}
	result.layout.cArgs = uint32(buffer.Len())
	result.layout.cNamedArgs = uint32(len(result.namedDISPIDs))
	return result, nil
}

func (value *NativeAutomationDispatchParameters) Pointer() uintptr {
	if value == nil {
		return 0
	}
	return uintptr(unsafe.Pointer(&value.layout))
}

func (value *NativeAutomationDispatchParameters) KeepAlive() {
	if value == nil {
		return
	}
	runtime.KeepAlive(value.namedDISPIDs)
	runtime.KeepAlive(value.arguments)
	runtime.KeepAlive(value)
}

func NativeAutomationDISPPARAMSSize() uintptr { return unsafe.Sizeof(nativeDISPPARAMSLayout{}) }


// SyncByReferences publishes native [in,out] scalar values to caller references.
// The same reference identity is synchronized once, after the COM call.
func (value *NativeAutomationDispatchParameters) SyncByReferences() error {
	if value == nil { return nil }
	seen := make(map[*NativeAutomationByRefArgument]struct{}, len(value.byReferences))
	var result error
	for _, reference := range value.byReferences {
		if reference == nil { continue }
		if _, ok := seen[reference]; ok { continue }
		seen[reference] = struct{}{}
		if err := reference.Sync(); err != nil { result = errors.Join(result, err) }
	}
	return result
}


func zeroAutomationByRefVariant(base AutomationVARTYPE) (Variant, error) {
	switch base {
	case AutomationVTVariant:
		return Empty(), nil
	case AutomationVTArray | AutomationVTVariant:
		return UnallocatedArrayWithDefault(Empty()), nil
	case AutomationVTBSTR:
		return String(""), nil
	case AutomationVTDispatch, AutomationVTUnknown:
		return Nothing(), nil
	case AutomationVTI2:
		return Integer(0), nil
	case AutomationVTI4:
		return Long(0), nil
	case AutomationVTI8:
		return LongLong(0), nil
	case AutomationVTUI1:
		return Byte(0), nil
	case AutomationVTBool:
		return Boolean(false), nil
	case AutomationVTR4:
		return Single(0), nil
	case AutomationVTR8:
		return Double(0), nil
	case AutomationVTDate:
		return Date(time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)), nil
	case AutomationVTCurrency:
		return Currency(0), nil
	default:
		return Variant{}, fmt.Errorf("no typed zero value for ByRef VARTYPE %#x", base)
	}
}
