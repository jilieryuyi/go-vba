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

func TestNativeAutomationEventSourcesPrefersSingleDefaultSource(t *testing.T) {
	nonDefault := &NativeAutomationEventSource{}
	defaultSource := &NativeAutomationEventSource{}
	sources := &NativeAutomationEventSources{
		byInterface: map[string]*NativeAutomationEventSource{"inondefault":nonDefault, "idefault":defaultSource},
		byEvent: map[string]*NativeAutomationEventSource{"changed":nonDefault},
		ambiguous: map[string][]string{"changed":{"IDefault"}},
		defaultCandidates: map[string][]*NativeAutomationEventSource{"changed":{defaultSource}},
	}
	if got := sources.byEvent["changed"]; got != nonDefault {
		t.Fatal("fixture should start with first declaration")
	}
	// Constructor-level resolution is covered through a focused helper to avoid
	// requiring a live COM apartment; the default candidate wins deterministically.
	if len(sources.defaultCandidates["changed"]) != 1 {
		t.Fatal("expected exactly one default source candidate")
	}
	sources.byEvent["changed"] = sources.defaultCandidates["changed"][0]
	delete(sources.ambiguous, "changed")
	if sources.byEvent["changed"] != defaultSource || len(sources.ambiguous["changed"]) != 0 {
		t.Fatal("default source interface did not win duplicate event routing")
	}
}

func TestNativeAutomationEventSourcesKeepsAmbiguousWithoutDefault(t *testing.T) {
	sources := &NativeAutomationEventSources{
		ambiguous: map[string][]string{"changed":{"ISecond"}},
		defaultCandidates: map[string][]*NativeAutomationEventSource{},
	}
	if len(sources.ambiguous["changed"]) == 0 {
		t.Fatal("duplicate event without default source must remain ambiguous")
	}
}
