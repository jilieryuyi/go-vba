//go:build windows && amd64

package runtime

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestNativeAutomationEventSourcesDetectsAmbiguousEventNames(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"IWidgetEvents"}, IID:NativeAutomationInterfaceID{Data1:1}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"IControlEvents"}, IID:NativeAutomationInterfaceID{Data1:2}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if len(sources.ambiguous["changed"]) != 1 || sources.byEvent["changed"] == nil {
		t.Fatalf("ambiguous routing state: %+v", sources.ambiguous)
	}
	if _, err := sources.SubscribeAutomationEvent("Changed", func([]AutomationEventArgument) error { return nil }); err == nil ||
		!strings.Contains(err.Error(), "multiple source interfaces") {
		t.Fatalf("ambiguous event subscription error = %v", err)
	}
}

func TestNativeAutomationEventSourcesRoutesUniqueNames(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"IWidgetEvents"}, IID:NativeAutomationInterfaceID{Data1:1}, Members:[]NativeAutomationEventMember{{Name:"Opened", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"IControlEvents"}, IID:NativeAutomationInterfaceID{Data1:2}, Members:[]NativeAutomationEventMember{{Name:"Clicked", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if sources.byEvent["opened"] != sources.byInterface["iwidgetevents"] ||
		sources.byEvent["clicked"] != sources.byInterface["icontrolevents"] {
		t.Fatal("unique events were not routed to their declaring interfaces")
	}
	if _, err := sources.SubscribeAutomationEvent("Missing", func([]AutomationEventArgument) error { return nil }); err == nil {
		t.Fatal("expected unknown event error")
	}
}
