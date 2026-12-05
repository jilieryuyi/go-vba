package runtime

import "fmt"

// AutomationInvokeFlags are the DISPATCH_* flags passed to IDispatch::Invoke.
type AutomationInvokeFlags uint16

const (
	AutomationDispatchMethod AutomationInvokeFlags = 0x1
	AutomationDispatchPropertyGet AutomationInvokeFlags = 0x2
	AutomationDispatchPropertyPut AutomationInvokeFlags = 0x4
	AutomationDispatchPropertyPutRef AutomationInvokeFlags = 0x8
)

// AutomationInvokeCall is the complete platform-neutral input an adapter
// needs to prepare for IDispatch::Invoke. LCID is deliberately separate from
// DISPPARAMS; NamedDISPIDs parallels the leading named entries in Arguments.
type AutomationInvokeCall struct {
	DISPID int32
	Flags AutomationInvokeFlags
	LCID uint32
	HasLCID bool
	Parameters AutomationDispatchParameters
}

// BuildAutomationInvokeCall assembles DISPID, invocation flags, LCID and
// DISPPARAMS without importing Windows or COM packages. A native adapter maps
// these fields directly to IDispatch::Invoke arguments.
func BuildAutomationInvokeCall(request DispatchRequest, namedDISPIDs map[string]int32, locale AutomationLCIDProvider) (AutomationInvokeCall, error) {
	if !request.HasDISPID {
		return AutomationInvokeCall{}, fmt.Errorf("automation dispatch: member %q has no resolved DISPID", request.MemberName)
	}
	var flags AutomationInvokeFlags
	switch request.InvokeKind {
	case DispatchInvokeMethod:
		flags = AutomationDispatchMethod
	case DispatchInvokePropertyGet:
		flags = AutomationDispatchPropertyGet
	case DispatchInvokePropertyPut:
		flags = AutomationDispatchPropertyPut
	case DispatchInvokePropertyPutRef:
		flags = AutomationDispatchPropertyPutRef
	default:
		return AutomationInvokeCall{}, fmt.Errorf("automation dispatch: member %q has unsupported invoke kind %q", request.MemberName, request.InvokeKind)
	}
	lcid, hasLCID, err := ResolveAutomationLCID(request, locale)
	if err != nil {
		return AutomationInvokeCall{}, err
	}
	parameters, err := BuildAutomationDispatchParameters(request, namedDISPIDs)
	if err != nil {
		return AutomationInvokeCall{}, err
	}
	return AutomationInvokeCall{
		DISPID: request.DISPID,
		Flags: flags,
		LCID: lcid,
		HasLCID: hasLCID,
		Parameters: parameters,
	}, nil
}
