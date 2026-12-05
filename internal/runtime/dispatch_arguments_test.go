package runtime

import "testing"

func TestBuildAutomationDispatchParametersReordersArguments(t *testing.T) {
	request := DispatchRequest{
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(1)},
			{Name: "named", Value: Long(3), Named: true},
			{Name: "locale", IsLCID: true, Missing: true},
			{Name: "second", Value: Long(2)},
			{Name: "result", IsRetval: true, Missing: true},
		},
	}
	got, err := BuildAutomationDispatchParameters(request, map[string]int32{"Named": 17})
	if err != nil { t.Fatal(err) }
	if len(got.Arguments) != 3 || len(got.NamedDISPIDs) != 1 {
		t.Fatalf("layout lengths = %d arguments, %d named DISPIDs", len(got.Arguments), len(got.NamedDISPIDs))
	}
	if got.Arguments[0].Name != "named" || got.NamedDISPIDs[0] != 17 {
		t.Fatalf("named argument layout = %#v / %#v", got.Arguments, got.NamedDISPIDs)
	}
	if got.Arguments[1].Name != "second" || got.Arguments[2].Name != "first" {
		t.Fatalf("positional arguments were not reversed: %#v", got.Arguments)
	}
}

func TestBuildAutomationDispatchParametersPutsPropertyValueFirst(t *testing.T) {
	request := DispatchRequest{
		InvokeKind: DispatchInvokePropertyPut,
		Arguments: []DispatchArgument{
			{Name: "Row", Value: Long(4)},
			{Name: "Column", Value: Long(2), Named: true},
			{Name: "Value", Value: String("hello"), IsPropertyValue: true},
		},
	}
	got, err := BuildAutomationDispatchParameters(request, map[string]int32{"Column": 9})
	if err != nil { t.Fatal(err) }
	if len(got.Arguments) != 3 || len(got.NamedDISPIDs) != 2 {
		t.Fatalf("layout = %#v", got)
	}
	if got.Arguments[0].Name != "Value" || got.NamedDISPIDs[0] != DispatchPropertyPutDISPID {
		t.Fatalf("property value must be first named argument with DISPID_PROPERTYPUT: %#v", got)
	}
	if got.Arguments[1].Name != "Column" || got.NamedDISPIDs[1] != 9 {
		t.Fatalf("named index argument mismatch: %#v / %#v", got.Arguments, got.NamedDISPIDs)
	}
	if got.Arguments[2].Name != "Row" {
		t.Fatalf("positional index argument missing: %#v", got.Arguments)
	}
}

func TestBuildAutomationDispatchParametersRejectsUnresolvedNamedArgument(t *testing.T) {
	request := DispatchRequest{InvokeKind: DispatchInvokeMethod, Arguments: []DispatchArgument{{Name: "Mode", Named: true, Value: Long(1)}}}
	if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
		t.Fatal("expected unresolved named DISPID error")
	}
}

func TestBuildAutomationDispatchParametersRequiresPropertyValue(t *testing.T) {
	request := DispatchRequest{InvokeKind: DispatchInvokePropertyPut, Arguments: []DispatchArgument{{Name: "Index", Value: Long(1)}}}
	if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
		t.Fatal("expected setter without property value to be rejected")
	}
}
