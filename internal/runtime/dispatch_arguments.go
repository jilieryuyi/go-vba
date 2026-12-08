package runtime

import (
	"fmt"
	"strings"
)

// AutomationDispatchParameters is the platform-neutral equivalent of the
// argument-related DISPPARAMS fields. Arguments contains rgvarg order;
// NamedDISPIDs contains the parallel rgdispidNamedArgs entries.
type AutomationDispatchParameters struct {
	Arguments    []DispatchArgument
	NamedDISPIDs []int32
}

// BuildAutomationDispatchParameters arranges a resolved dispatch request for
// IDispatch::Invoke. Named arguments occupy the first rgvarg slots and have
// matching DISPIDs; positional arguments follow in reverse source-signature
// order. LCID and retval slots are metadata, not caller-supplied arguments.
// namedDISPIDs maps parameter names (case-insensitive) to resolved DISPIDs.
func BuildAutomationDispatchParameters(request DispatchRequest, namedDISPIDs map[string]int32) (AutomationDispatchParameters, error) {
	result := AutomationDispatchParameters{
		Arguments: make([]DispatchArgument, 0, len(request.Arguments)),
		NamedDISPIDs: make([]int32, 0, len(request.Arguments)),
	}
	named := make([]DispatchArgument, 0, len(request.Arguments))
	namedIDs := make([]int32, 0, len(request.Arguments))
	positional := make([]DispatchArgument, 0, len(request.Arguments))
	propertyValueCount := 0
	var propertyValue *DispatchArgument
	seenParameters := make(map[string]string, len(request.Arguments))
	seenNamedDISPIDs := make(map[int32]string, len(request.Arguments))
	lcidCount, retvalCount := 0, 0

	for _, argument := range request.Arguments {
		if argument.IsLCID && argument.IsRetval {
			return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: one argument slot cannot be both LCID and retval")
		}
		if argument.IsLCID || argument.IsRetval {
			if argument.Named || argument.ByReference || argument.Reference != nil ||
				argument.IsParamArray || len(argument.Variadic) != 0 {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: LCID and retval slots are metadata-only and cannot be named, ByRef, or variadic")
			}
			if argument.IsLCID {
				lcidCount++
				if lcidCount > 1 {
					return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: multiple LCID slots")
				}
			}
			if argument.IsRetval {
				retvalCount++
				if retvalCount > 1 {
					return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: multiple retval slots")
				}
			}
		}
		if argument.IsPropertyValue && (argument.IsLCID || argument.IsRetval) {
			return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: property value slot cannot also be an LCID or retval slot")
		}
		if argument.IsLCID || argument.IsRetval {
			continue
		}
		if argument.IsPropertyValue {
			if argument.Named || argument.ByReference || argument.Reference != nil || argument.IsParamArray || len(argument.Variadic) != 0 {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: property value slot must be a single positional value, not ByRef, named, or ParamArray")
			}
			propertyValueCount++
			if request.InvokeKind != DispatchInvokePropertyPut && request.InvokeKind != DispatchInvokePropertyPutRef {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: property value slot on non-setter invocation")
			}
			if argument.Missing || argument.Value.Kind() == MissingKind {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: property value parameter %q is Missing", argument.Name)
			}
			copy := argument
			propertyValue = &copy
			continue
		}
		// Missing is an argument-list sentinel, not an ordinary Variant
		// value. Keep the explicit flag and the sentinel payload consistent,
		// and only permit it for an optional formal parameter.
		valueIsMissing := argument.Value.Kind() == MissingKind
		if argument.Missing != valueIsMissing {
			return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: parameter %q has inconsistent Missing flag and value", argument.Name)
		}
		if argument.Missing && !argument.Optional {
			return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: required parameter %q cannot be Missing", argument.Name)
		}
		if argument.Missing && (argument.ByReference || argument.Reference != nil) {
			// Missing is an omitted-argument sentinel, not a writable ByRef
			// cell. Reject forged/inconsistent dispatch requests at this
			// boundary even if an upstream binder normally strips references.
			return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: Missing parameter %q cannot carry a ByRef reference", argument.Name)
		}

		parameterKey := strings.ToLower(strings.TrimSpace(argument.Name))
		if parameterKey != "" {
			if previous, exists := seenParameters[parameterKey]; exists {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: parameter %q is supplied more than once (also %q)", argument.Name, previous)
			}
			seenParameters[parameterKey] = argument.Name
		}
		if argument.IsParamArray {
			if argument.Named || argument.Missing || argument.ByReference || argument.Reference != nil {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: ParamArray %q must be supplied as positional value elements", argument.Name)
			}
			if argument.Value.Kind() == MissingKind {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: ParamArray %q cannot use Missing as its container", argument.Name)
			}
			for index, value := range argument.Variadic {
				element := DispatchArgument{
					Name: argument.Name,
					Value: value.Clone(),
					Optional: false,
					ParameterType: argument.ParameterType,
					ParameterTypeLibraryIdentity: argument.ParameterTypeLibraryIdentity,
					ParamFlags: argument.ParamFlags,
					HasParamFlags: argument.HasParamFlags,
					IsParamArray: true,
					AutomationType: argument.AutomationType,
				}
				if element.Value.Kind() == MissingKind {
					return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: ParamArray %q element %d cannot be Missing", argument.Name, index+1)
				}
				positional = append(positional, element)
			}
			continue
		}
		if len(argument.Variadic) > 0 {
			return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: non-ParamArray argument %q contains variadic values", argument.Name)
		}
		if argument.Named {
			id, ok := lookupAutomationDISPID(namedDISPIDs, argument.Name)
			if !ok {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: no named DISPID resolved for parameter %q", argument.Name)
			}
			if id == DispatchPropertyPutDISPID {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: named parameter %q uses reserved DISPID_PROPERTYPUT", argument.Name)
			}
			if previous, exists := seenNamedDISPIDs[id]; exists {
				return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: named parameters %q and %q resolve to duplicate DISPID %d", previous, argument.Name, id)
			}
			seenNamedDISPIDs[id] = argument.Name
			named = append(named, argument)
			namedIDs = append(namedIDs, id)
			continue
		}
		positional = append(positional, argument)
	}

	isSetter := request.InvokeKind == DispatchInvokePropertyPut || request.InvokeKind == DispatchInvokePropertyPutRef
	if isSetter && propertyValueCount != 1 {
		return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: property setter requires exactly one property value slot, got %d", propertyValueCount)
	}
	if !isSetter && propertyValueCount != 0 {
		return AutomationDispatchParameters{}, fmt.Errorf("automation dispatch: unexpected property value slot")
	}

	if propertyValue != nil {
		result.Arguments = append(result.Arguments, *propertyValue)
		result.NamedDISPIDs = append(result.NamedDISPIDs, DispatchPropertyPutDISPID)
	}
	result.Arguments = append(result.Arguments, named...)
	result.NamedDISPIDs = append(result.NamedDISPIDs, namedIDs...)
	for i := len(positional) - 1; i >= 0; i-- {
		result.Arguments = append(result.Arguments, positional[i])
	}
	return result, nil
}

func lookupAutomationDISPID(values map[string]int32, name string) (int32, bool) {
	key := strings.TrimSpace(name)
	var resolved int32
	found := false
	for candidate, id := range values {
		if !strings.EqualFold(strings.TrimSpace(candidate), key) {
			continue
		}
		if found && resolved != id {
			// A case-insensitive map collision with conflicting IDs must not
			// depend on Go map iteration order.
			return 0, false
		}
		resolved = id
		found = true
	}
	return resolved, found
}
