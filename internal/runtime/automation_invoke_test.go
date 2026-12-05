package runtime

import "testing"

func TestBuildAutomationInvokeCallCombinesInvokeMetadata(t *testing.T) {
	request := DispatchRequest{
		MemberName: "SetCaption",
		DISPID: 42,
		HasDISPID: true,
		InvokeKind: DispatchInvokePropertyPut,
		Arguments: []DispatchArgument{
			{Name: "Caption", Value: String("hello"), IsPropertyValue: true},
			{Name: "Locale", IsLCID: true, Missing: true},
		},
	}
	call, err := BuildAutomationInvokeCall(request, nil, fixedAutomationLCID(0x0409))
	if err != nil { t.Fatal(err) }
	if call.DISPID != 42 || call.Flags != AutomationDispatchPropertyPut {
		t.Fatalf("DISPID/flags = %d/%#x", call.DISPID, call.Flags)
	}
	if !call.HasLCID || call.LCID != 0x0409 {
		t.Fatalf("LCID = %#x, present=%v", call.LCID, call.HasLCID)
	}
	if len(call.Parameters.Arguments) != 1 || len(call.Parameters.NamedDISPIDs) != 1 ||
		call.Parameters.NamedDISPIDs[0] != DispatchPropertyPutDISPID {
		t.Fatalf("unexpected DISPPARAMS layout: %#v", call.Parameters)
	}
}

func TestBuildAutomationInvokeCallMapsAllInvokeKinds(t *testing.T) {
	tests := []struct {
		kind DispatchInvokeKind
		want AutomationInvokeFlags
	}{
		{DispatchInvokeMethod, AutomationDispatchMethod},
		{DispatchInvokePropertyGet, AutomationDispatchPropertyGet},
		{DispatchInvokePropertyPut, AutomationDispatchPropertyPut},
		{DispatchInvokePropertyPutRef, AutomationDispatchPropertyPutRef},
	}
	for _, test := range tests {
		t.Run(string(test.kind), func(t *testing.T) {
			request := DispatchRequest{MemberName: "Member", DISPID: 7, HasDISPID: true, InvokeKind: test.kind}
			if test.kind == DispatchInvokePropertyPut || test.kind == DispatchInvokePropertyPutRef {
				request.Arguments = []DispatchArgument{{Name: "value", Value: String("x"), IsPropertyValue: true}}
			}
			call, err := BuildAutomationInvokeCall(request, nil, nil)
			if err != nil { t.Fatal(err) }
			if call.Flags != test.want { t.Fatalf("flags = %#x, want %#x", call.Flags, test.want) }
		})
	}
}

func TestBuildAutomationInvokeCallRejectsUnresolvedMember(t *testing.T) {
	request := DispatchRequest{MemberName: "Member", InvokeKind: DispatchInvokeMethod}
	if _, err := BuildAutomationInvokeCall(request, nil, nil); err == nil {
		t.Fatal("expected unresolved DISPID error")
	}
}

func TestBuildAutomationInvokeCallRejectsUnknownInvokeKind(t *testing.T) {
	request := DispatchRequest{MemberName: "Member", DISPID: 1, HasDISPID: true}
	if _, err := BuildAutomationInvokeCall(request, nil, nil); err == nil {
		t.Fatal("expected unsupported invoke kind error")
	}
}
