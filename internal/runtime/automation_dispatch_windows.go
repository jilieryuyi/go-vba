//go:build windows && amd64

package runtime

import (
	"fmt"
	"errors"
	"runtime"
	"reflect"
	"unsafe"
	"encoding/binary"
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
	aliases := make(map[any]*AutomationReferenceCell)
	nativeByCell := make(map[*AutomationReferenceCell]*NativeAutomationByRefArgument)
	for i, argument := range call.Parameters.Arguments {
		variant := argument.Value
		if argument.ByReference {
			if argument.Reference == nil {
				return nil, fmt.Errorf("native DISPPARAMS argument %d is ByRef but has no caller reference", i)
			}
			var err error
			variant, err = argument.Reference.Read()
			if err != nil { return nil, fmt.Errorf("read ByRef argument %d: %w", i, err) }
		}
		if argument.Missing {
			variant = Missing()
		}
		encoded, err := VariantToAutomationValue(variant)
		if err != nil {
			return nil, fmt.Errorf("encode DISPPARAMS argument %d: %w", i, err)
		}
		if argument.ByReference {
			var cell *AutomationReferenceCell
			if identified, ok := argument.Reference.(DispatchReferenceIdentity); ok {
				identity := identified.DispatchReferenceIdentity()
				if identity != nil && reflect.TypeOf(identity).Comparable() {
					cell = aliases[identity]
					if cell == nil {
						cell, err = NewAutomationReferenceCell(fmt.Sprintf("dispatch:%T:%v", identity, identity), encoded)
						if err != nil { return nil, err }
						aliases[identity] = cell
					}
				}
			}
			if cell == nil {
				cell, err = NewAutomationReferenceCell(fmt.Sprintf("dispatch-arg:%d", i), encoded)
				if err != nil { return nil, err }
			}
			baseType := argument.AutomationType
			if baseType == AutomationVTEmpty { baseType = encoded.VARTYPE }
			descriptor, err := AutomationByRefValue(cell, baseType)
			if err != nil { return nil, fmt.Errorf("prepare ByRef argument %d: %w", i, err) }
			values[i] = AutomationValue{VARTYPE:AutomationVTEmpty}
			native := nativeByCell[cell]
			if native == nil {
				native, err = BuildNativeAutomationByRefArgument(descriptor, scope)
				if err != nil { return nil, fmt.Errorf("marshal ByRef argument %d: %w", i, err) }
				native.SetWriteback(argument.Reference.Write)
				nativeByCell[cell] = native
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
