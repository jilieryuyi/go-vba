package interpreter

import (
	"fmt"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// BuildExternalDispatchRequest converts a semantic type-library binding and
// its signature-bound argument slots into the runtime-neutral dispatch
// protocol. It deliberately accepts only runtime.Variant payloads: arbitrary
// provider values must be converted explicitly by the host boundary.
func BuildExternalDispatchRequest(bound *semantic.BoundExternalMember, slots []semantic.BoundExternalArgument) (runtime.DispatchRequest, error) {
	if bound == nil {
		return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: member binding is nil")
	}
	member := bound.Member
	if len(slots) != len(member.Parameters) {
		return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: member %s expects %d bound parameter slots, got %d", member.Name, len(member.Parameters), len(slots))
	}
	if strings.TrimSpace(bound.TypeIdentity.Library.GUID) != "" &&
		bound.TypeIdentity.Library.Key() != bound.LibraryIdentity {
		return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: declaring type identity belongs to library %q, binding belongs to %q",
			bound.TypeIdentity.Library.Key(), bound.LibraryIdentity)
	}

	invokeKind, err := dispatchInvokeKind(member.InvokeKind)
	if err != nil {
		return runtime.DispatchRequest{}, err
	}
	propertyValueIndex := -1
	if invokeKind == runtime.DispatchInvokePropertyPut || invokeKind == runtime.DispatchInvokePropertyPutRef {
		for i := len(member.Parameters) - 1; i >= 0; i-- {
			if !member.Parameters[i].IsLCID && !member.Parameters[i].IsRetval {
				propertyValueIndex = i
				break
			}
		}
		if propertyValueIndex < 0 {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: property setter %q has no assigned value parameter", member.Name)
		}
	}
	request := runtime.DispatchRequest{
		LibraryIdentity:            bound.LibraryIdentity,
		LibraryName:                bound.LibraryName,
		TypeName:                   bound.TypeName,
		MemberName:                 member.Name,
		ReturnType:                 member.ReturnType,
		ReturnTypeLibraryIdentity: externalTypeLibraryIdentity(member.ReturnTypeLibrary),
		FunctionFlags:              member.FunctionFlags,
		CallingConvention:          string(member.CallingConvention),
		CallingConventionCode:      member.CallingConventionCode,
		HasCallingConventionCode:   member.HasCallingConventionCode,
		OptionalParameterCount:     member.OptionalParameterCount,
		DISPID:                     member.DISPID,
		HasDISPID:                  member.HasDISPID,
		InvokeKind:                 invokeKind,
		Arguments:                  make([]runtime.DispatchArgument, len(slots)),
	}
	if strings.TrimSpace(bound.TypeIdentity.Library.GUID) != "" {
		request.TypeIdentity = bound.TypeIdentity.Key()
	}
	for i, slot := range slots {
		parameter := member.Parameters[i]
		if parameter.Direction != "" && parameter.Direction != typelib.DirectionIn && parameter.Direction != typelib.DirectionOut && parameter.Direction != typelib.DirectionInOut {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q has invalid direction %q", parameter.Name, parameter.Direction)
		}
		if (parameter.Direction == typelib.DirectionOut || parameter.Direction == typelib.DirectionInOut) && !parameter.ByReference && !parameter.IsRetval && !parameter.IsLCID {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q has direction %q but is not ByRef", parameter.Name, parameter.Direction)
		}
		if err := validateExternalParameterFlags(parameter); err != nil {
			return runtime.DispatchRequest{}, err
		}
		if slot.Missing && !parameter.Optional && !parameter.IsLCID && !parameter.IsRetval {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: required parameter %q cannot be Missing", parameter.Name)
		}
		if slot.Missing && parameter.IsParamArray {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: ParamArray parameter %q must use an empty variadic list, not Missing", parameter.Name)
		}
		if len(slot.Variadic) > 0 && !parameter.IsParamArray {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q received variadic values but is not ParamArray", parameter.Name)
		}
		if slot.Parameter.Name != parameter.Name {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: slot %d parameter mismatch: expected %q, got %q", i+1, parameter.Name, slot.Parameter.Name)
		}
		argument := runtime.DispatchArgument{
			Name:                          parameter.Name,
			// An explicitly supplied Missing value still denotes an omitted
			// optional argument. Marshal it positionally as VT_ERROR /
			// DISP_E_PARAMNOTFOUND; it has no named DISPID to resolve.
			Named:                         slot.Named && !slot.Missing,
			IsPropertyValue:               i == propertyValueIndex,
			Missing:                       slot.Missing || parameter.IsLCID || parameter.IsRetval,
			// An omitted Optional ByRef parameter has no caller storage; it must
			// be marshaled as the Missing sentinel, not as an invalid ByRef slot.
			ByReference:                   parameter.ByReference && !slot.Missing,
			Direction:                     string(parameter.Direction),
			Optional:                      parameter.Optional,
			HasDefault:                    parameter.HasDefault,
			ParameterType:                 parameter.Type,
			ParameterTypeLibraryIdentity: externalTypeLibraryIdentity(parameter.TypeLibrary),
			AutomationType:                externalAutomationVARTYPE(parameter),
			ParamFlags:                    parameter.ParamFlags,
			HasParamFlags:                 parameter.HasParamFlags,
			IsLCID:                        parameter.IsLCID,
			IsRetval:                      parameter.IsRetval,
			IsParamArray:                  parameter.IsParamArray,
		}
		if slot.Missing || parameter.IsLCID || parameter.IsRetval {
			argument.Value = runtime.Missing()
		} else if parameter.IsParamArray {
			// ParamArray is represented by Variadic, including the empty case.
			argument.Value = runtime.Empty()
		} else if parameter.Direction == typelib.DirectionOut && !parameter.IsRetval {
			// [out] storage is write-only on entry; never expose the caller's stale value.
			argument.Value = runtime.Empty()
		} else {
			value, ok := slot.Value.(runtime.Variant)
			if !ok {
				return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q value has unsupported type %T; expected runtime.Variant", parameter.Name, slot.Value)
			}
			argument.Value = value.Clone()
		}
		if parameter.HasDefault {
			defaultValue, conversionErr := externalDefaultVariant(parameter.Default)
			if conversionErr != nil {
				return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q default: %w", parameter.Name, conversionErr)
			}
			// The typelib records defaults in their declared width; adapters
			// expect the value already narrowed to the parameter's VARTYPE.
			if expected := externalParameterKind(parameter); expected != runtime.EmptyKind && defaultValue.Kind() != expected {
				if converted, convertErr := runtime.Convert(defaultValue, expected); convertErr == nil {
					defaultValue = converted
				}
			}
			argument.Default = defaultValue
		}
		if len(slot.Variadic) > 0 {
			argument.Variadic = make([]runtime.Variant, len(slot.Variadic))
			for j, raw := range slot.Variadic {
				value, ok := raw.(runtime.Variant)
				if !ok {
					return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: ParamArray %q item %d has unsupported type %T; expected runtime.Variant", parameter.Name, j+1, raw)
				}
				argument.Variadic[j] = value.Clone()
			}
		}
		if parameter.ByReference && !slot.Missing && slot.Reference == nil {
			return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: ByRef parameter %q has no caller storage reference", parameter.Name)
		}
		if slot.Reference != nil {
			reference, ok := slot.Reference.(runtime.DispatchReference)
			if !ok {
				return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q reference has unsupported type %T", parameter.Name, slot.Reference)
			}
			if !parameter.ByReference {
				return runtime.DispatchRequest{}, fmt.Errorf("external dispatch: parameter %q has a reference but is not declared ByRef", parameter.Name)
			}
			argument.Reference = reference
		}
		request.Arguments[i] = argument
	}
	return request, nil
}

func externalTypeLibraryIdentity(identity *typelib.Identity) string {
	if identity == nil {
		return ""
	}
	return identity.Key()
}

func validateExternalParameterFlags(parameter typelib.Parameter) error {
	if !parameter.HasParamFlags {
		return nil
	}
	flags := parameter.ParamFlags
	directionFlags := flags & (typelib.ParamFlagIn | typelib.ParamFlagOut)
	if directionFlags != 0 {
		expected := typelib.DirectionIn
		switch directionFlags {
		case typelib.ParamFlagOut:
			expected = typelib.DirectionOut
		case typelib.ParamFlagIn | typelib.ParamFlagOut:
			expected = typelib.DirectionInOut
		}
		if parameter.Direction != expected {
			return fmt.Errorf("external dispatch: parameter %q direction %q conflicts with PARAMFLAGS direction %q", parameter.Name, parameter.Direction, expected)
		}
	}
	if parameter.Optional != (flags&typelib.ParamFlagOptional != 0) ||
		parameter.HasDefault != (flags&typelib.ParamFlagHasDefault != 0) ||
		parameter.IsRetval != (flags&typelib.ParamFlagRetval != 0) ||
		parameter.IsLCID != (flags&typelib.ParamFlagLCID != 0) {
		return fmt.Errorf("external dispatch: parameter %q normalized metadata conflicts with PARAMFLAGS 0x%x", parameter.Name, flags)
	}
	return nil
}

func dispatchInvokeKind(kind typelib.InvokeKind) (runtime.DispatchInvokeKind, error) {
	switch kind {
	case typelib.InvokeMethod:
		return runtime.DispatchInvokeMethod, nil
	case typelib.InvokePropertyGet:
		return runtime.DispatchInvokePropertyGet, nil
	case typelib.InvokePropertyPut:
		return runtime.DispatchInvokePropertyPut, nil
	case typelib.InvokePropertyPutRef:
		return runtime.DispatchInvokePropertyPutRef, nil
	default:
		return runtime.DispatchInvokeUnknown, fmt.Errorf("external dispatch: unsupported invocation kind %q", kind)
	}
}

func externalDefaultVariant(value any) (runtime.Variant, error) {
	switch item := value.(type) {
	case nil:
		return runtime.Empty(), nil
	case runtime.Variant:
		return item.Clone(), nil
	case bool:
		return runtime.Boolean(item), nil
	case string:
		return runtime.String(item), nil
	case int:
		if int64(item) >= -1<<31 && int64(item) <= 1<<31-1 {
			return runtime.Long(int32(item)), nil
		}
		return runtime.LongLong(int64(item)), nil
	case int8:
		return runtime.Integer(int16(item)), nil
	case int16:
		return runtime.Integer(item), nil
	case int32:
		return runtime.Long(int32(item)), nil
	case int64:
		return runtime.LongLong(item), nil
	case uint8:
		return runtime.Byte(byte(item)), nil
	case uint16:
		return runtime.Long(int32(item)), nil
	case uint32:
		if item <= 1<<31-1 {
			return runtime.Long(int32(item)), nil
		}
		return runtime.LongLong(int64(item)), nil
	case uint64:
		if item > 1<<63-1 {
			return runtime.Variant{}, fmt.Errorf("unsigned default %d exceeds VBA LongLong range", item)
		}
		return runtime.LongLong(int64(item)), nil
	case float32:
		return runtime.Single(item), nil
	case float64:
		return runtime.Double(item), nil
	case time.Time:
		return runtime.Date(item), nil
	default:
		return runtime.Variant{}, fmt.Errorf("unsupported default payload type %T", value)
	}
}



// externalParameterKind maps an intrinsic Automation parameter type name to the
// Variant kind used to carry it. Qualified and user-defined types have no
// unambiguous intrinsic kind and are reported as EmptyKind (no narrowing).
func externalParameterKind(parameter typelib.Parameter) runtime.Kind {
	if parameter.TypeLibrary != nil {
		return runtime.EmptyKind
	}
	switch strings.ToLower(strings.TrimSpace(parameter.Type)) {
	case "integer":
		return runtime.IntegerKind
	case "long":
		return runtime.LongKind
	case "longlong":
		return runtime.LongLongKind
	case "byte":
		return runtime.ByteKind
	case "boolean":
		return runtime.BooleanKind
	case "single":
		return runtime.SingleKind
	case "double":
		return runtime.DoubleKind
	case "currency":
		return runtime.CurrencyKind
	case "date":
		return runtime.DateKind
	case "string":
		return runtime.StringKind
	default:
		return runtime.EmptyKind
	}
}

// externalAutomationVARTYPE maps only intrinsic Automation type names whose
// VARTYPE is unambiguous without resolving another type-library definition.
// Qualified and user-defined types deliberately remain unspecified.
func externalAutomationVARTYPE(parameter typelib.Parameter) runtime.AutomationVARTYPE {
	if parameter.TypeLibrary != nil {
		return runtime.AutomationVTEmpty
	}
	switch strings.ToLower(strings.TrimSpace(parameter.Type)) {
	case "variant":
		return runtime.AutomationVTVariant
	case "integer":
		return runtime.AutomationVTI2
	case "long":
		return runtime.AutomationVTI4
	case "longlong":
		return runtime.AutomationVTI8
	case "byte":
		return runtime.AutomationVTUI1
	case "boolean":
		return runtime.AutomationVTBool
	case "single":
		return runtime.AutomationVTR4
	case "double":
		return runtime.AutomationVTR8
	case "currency":
		return runtime.AutomationVTCurrency
	case "date":
		return runtime.AutomationVTDate
	case "string":
		return runtime.AutomationVTBSTR
	case "object", "idispatch":
		return runtime.AutomationVTDispatch
	default:
		return runtime.AutomationVTEmpty
	}
}
