package runtime

import (
	"fmt"
	"testing"
)

func TestAutomationArgumentErrorMapsNamedArgumentsAfterDISPPARAMSReordering(t *testing.T) {
	request := DispatchRequest{
		MemberName: "Update",
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(10)},
			{Name: "namedValue", Value: Long(30), Named: true, Optional: true, Direction: "in"},
			{Name: "second", Value: Long(20)},
		},
	}
	parameters, err := BuildAutomationDispatchParameters(request, map[string]int32{"namedValue": 42})
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"namedValue", "second", "first"}
	if len(parameters.Arguments) != len(wantOrder) {
		t.Fatalf("argument count = %d, want %d", len(parameters.Arguments), len(wantOrder))
	}
	for i, want := range wantOrder {
		if got := parameters.Arguments[i].Name; got != want {
			t.Fatalf("rgvarg[%d] = %q, want %q", i, got, want)
		}
	}

	// IDispatch::Invoke reports puArgErr in this exact rgvarg order, not in
	// source order or formal-parameter order.
	for rawIndex, wantName := range wantOrder {
		invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
			InvokeHRESULT: int32(uint32(0x80020005)),
			ArgumentIndex: uint32(rawIndex),
			HasArgumentIndex: true,
		})
		info, err := EnrichAutomationArgumentErrorInfo(
			AutomationExceptionInfo{
				InvokeHRESULT: int32(uint32(0x80020005)),
				ArgumentIndex: uint32(rawIndex),
				HasArgumentIndex: true,
			},
			parameters,
		)
		if err != nil {
			t.Fatalf("resolve raw index %d: %v", rawIndex, err)
		}
		if info.ArgumentDetail == nil || info.ArgumentDetail.RawIndex != uint32(rawIndex) ||
			info.ArgumentDetail.Name != wantName {
			t.Fatalf("raw index %d resolved to %#v, want %q", rawIndex, info.ArgumentDetail, wantName)
		}
		if got := FormatAutomationArgumentError(NewAutomationExceptionHostError(info)); got == "" {
			t.Fatalf("raw index %d produced empty diagnostic (source error %v)", rawIndex, invokeErr)
		}
	}
}

func TestAutomationArgumentErrorMapsPropertyPutValueSlot(t *testing.T) {
	request := DispatchRequest{
		MemberName: "Cells",
		InvokeKind: DispatchInvokePropertyPut,
		Arguments: []DispatchArgument{
			{Name: "Row", Value: Long(4)},
			{Name: "Column", Value: Long(2), Named: true, Direction: "in"},
			{Name: "Value", Value: String("new"), IsPropertyValue: true},
		},
	}
	parameters, err := BuildAutomationDispatchParameters(request, map[string]int32{"Column": 9})
	if err != nil {
		t.Fatal(err)
	}
	if len(parameters.Arguments) != 3 || len(parameters.NamedDISPIDs) != 2 {
		t.Fatalf("unexpected setter DISPPARAMS: %#v", parameters)
	}
	if parameters.Arguments[0].Name != "Value" ||
		parameters.NamedDISPIDs[0] != DispatchPropertyPutDISPID ||
		!parameters.Arguments[0].IsPropertyValue {
		t.Fatalf("property value is not the first DISPPARAMS named slot: %#v / %#v",
			parameters.Arguments, parameters.NamedDISPIDs)
	}

	info, err := EnrichAutomationArgumentErrorInfo(AutomationExceptionInfo{
		InvokeHRESULT: int32(uint32(0x80020005)),
		ArgumentIndex: 0,
		HasArgumentIndex: true,
		Description: "property value rejected",
	}, parameters)
	if err != nil {
		t.Fatal(err)
	}
	if info.ArgumentDetail == nil || info.ArgumentDetail.RawIndex != 0 ||
		info.ArgumentDetail.Name != "Value" || !info.ArgumentDetail.PropertyValue ||
		info.ArgumentDetail.Named {
		t.Fatalf("property value puArgErr mapping = %#v", info.ArgumentDetail)
	}
	formatted := FormatAutomationArgumentError(fmt.Errorf("IDispatch Invoke: %w", NewAutomationExceptionHostError(info)))
	want := "raw rgvarg index 0 (property value)"
	if formatted != want {
		t.Fatalf("formatted property-put diagnostic = %q, want %q", formatted, want)
	}
}
