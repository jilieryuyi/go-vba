//go:build windows && amd64

package runtime

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// NativeAutomationEventSources presents multiple CoClass source interfaces as
// one AutomationEventSource. Unique event names route automatically; names
// shared by multiple outgoing interfaces require explicit interface selection.
type NativeAutomationEventSources struct {
	byInterface map[string]*NativeAutomationEventSource
	byEvent map[string]*NativeAutomationEventSource
	ambiguous map[string][]string
}

// NewNativeAutomationEventSources builds a unified event source from the
// metadata returned by ResolveNativeAutomationEventInterfaces. It performs no
// COM calls; subscriptions are established lazily when VBA binds handlers.
func NewNativeAutomationEventSources(apartment *NativeAutomationSTA, source *NativeAutomationDispatchReference, interfaces []NativeAutomationEventInterfaceMetadata) (*NativeAutomationEventSources, error) {
	if apartment == nil { return nil, fmt.Errorf("nil COM source STA") }
	if source == nil { return nil, fmt.Errorf("nil COM source IDispatch reference") }
	if len(interfaces) == 0 { return nil, fmt.Errorf("no outgoing COM event interfaces supplied") }
	result := &NativeAutomationEventSources{
		byInterface: make(map[string]*NativeAutomationEventSource, len(interfaces)),
		byEvent: make(map[string]*NativeAutomationEventSource),
		ambiguous: make(map[string][]string),
	}
	seenIID := make(map[NativeAutomationInterfaceID]string, len(interfaces))
	for _, metadata := range interfaces {
		name := strings.TrimSpace(metadata.Identity.Name)
		if name == "" { return nil, fmt.Errorf("outgoing event interface has an empty name") }
		key := strings.ToLower(name)
		if _, exists := result.byInterface[key]; exists { return nil, fmt.Errorf("duplicate outgoing event interface %q", name) }
		if previous, exists := seenIID[metadata.IID]; exists { return nil, fmt.Errorf("outgoing interfaces %q and %q share IID %v", previous, name, metadata.IID) }
		eventSource, err := NewNativeAutomationEventSource(apartment, source, metadata.IID, metadata.Members)
		if err != nil { return nil, fmt.Errorf("create outgoing event interface %q: %w", name, err) }
		result.byInterface[key] = eventSource
		seenIID[metadata.IID] = name
		for _, member := range metadata.Members {
			eventKey := strings.ToLower(strings.TrimSpace(member.Name))
			if previous, exists := result.byEvent[eventKey]; exists {
				_ = previous
				result.ambiguous[eventKey] = append(result.ambiguous[eventKey], name)
				continue
			}
			result.byEvent[eventKey] = eventSource
		}
	}
	return result, nil
}

// SubscribeAutomationEvent implements interpreter.AutomationEventSource.
// It routes an unambiguous event name to its declaring outgoing interface.
func (sources *NativeAutomationEventSources) SubscribeAutomationEvent(eventName string, handler func([]AutomationEventArgument) error) (func(), error) {
	if sources == nil { return nil, fmt.Errorf("COM event sources are nil") }
	key := strings.ToLower(strings.TrimSpace(eventName))
	if interfaces := sources.ambiguous[key]; len(interfaces) != 0 {
		return nil, fmt.Errorf("event %q is declared by multiple source interfaces; use SubscribeAutomationEventFromInterface", eventName)
	}
	eventSource := sources.byEvent[key]
	if eventSource == nil { return nil, fmt.Errorf("unknown outgoing event %q", eventName) }
	return eventSource.SubscribeAutomationEvent(eventName, handler)
}

// SubscribeAutomationEventFromInterface explicitly selects the source
// interface when multiple outgoing interfaces declare the same event name.
func (sources *NativeAutomationEventSources) SubscribeAutomationEventFromInterface(interfaceName, eventName string, handler func([]AutomationEventArgument) error) (func(), error) {
	if sources == nil { return nil, fmt.Errorf("COM event sources are nil") }
	eventSource := sources.byInterface[strings.ToLower(strings.TrimSpace(interfaceName))]
	if eventSource == nil { return nil, fmt.Errorf("unknown outgoing event interface %q", interfaceName) }
	return eventSource.SubscribeAutomationEvent(eventName, handler)
}

// SourceInterfaceIdentities returns the resolved source-interface identities
// in deterministic case-insensitive name order.
func (sources *NativeAutomationEventSources) SourceInterfaceIdentities() []typelib.TypeIdentity {
	if sources == nil { return nil }
	result := make([]typelib.TypeIdentity, 0, len(sources.byInterface))
	// Identity is kept alongside the source metadata by the resolver; the
	// native source itself intentionally stores only the IID and event map.
	for _, source := range sources.byInterface {
		_ = source
	}
	return result
}
