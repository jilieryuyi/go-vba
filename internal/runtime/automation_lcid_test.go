package runtime

import "testing"

type fixedAutomationLCID uint32

func (l fixedAutomationLCID) AutomationLCID() uint32 { return uint32(l) }

func TestResolveAutomationLCIDUsesSeparateInvokeField(t *testing.T) {
	request := DispatchRequest{Arguments: []DispatchArgument{
		{Name: "Caption", Value: String("hello")},
		{Name: "Locale", IsLCID: true, Missing: true},
	}}
	lcid, present, err := ResolveAutomationLCID(request, fixedAutomationLCID(0x0409))
	if err != nil { t.Fatal(err) }
	if !present || lcid != 0x0409 {
		t.Fatalf("LCID = %#x, present=%v; want 0x0409, true", lcid, present)
	}
}

func TestResolveAutomationLCIDDoesNotRequireProviderWithoutLCID(t *testing.T) {
	lcid, present, err := ResolveAutomationLCID(DispatchRequest{}, nil)
	if err != nil { t.Fatal(err) }
	if present || lcid != 0 {
		t.Fatalf("LCID = %#x, present=%v; want 0, false", lcid, present)
	}
}

func TestResolveAutomationLCIDRejectsMissingProvider(t *testing.T) {
	request := DispatchRequest{Arguments: []DispatchArgument{{Name: "Locale", IsLCID: true}}}
	if _, _, err := ResolveAutomationLCID(request, nil); err == nil {
		t.Fatal("expected missing LCID provider error")
	}
}

func TestResolveAutomationLCIDRejectsDuplicateLCIDSlots(t *testing.T) {
	request := DispatchRequest{Arguments: []DispatchArgument{
		{Name: "Locale1", IsLCID: true},
		{Name: "Locale2", IsLCID: true},
	}}
	if _, _, err := ResolveAutomationLCID(request, fixedAutomationLCID(0x0409)); err == nil {
		t.Fatal("expected duplicate LCID slots to be rejected")
	}
}
