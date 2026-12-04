package runtime

// EventSource exposes explicitly supported event subscriptions on a host or
// GoVBA object. The returned release function must be safe to call repeatedly.
type EventSource interface {
	SubscribeEvent(eventName string, handler func([]Variant) error) (unsubscribe func(), err error)
}


// AutomationEventArgument preserves the value and optional caller-owned
// storage reference for one Automation connection-point event argument.
// Reference is used only when the source can safely expose writable storage.
type AutomationEventArgument struct {
	Value       Variant
	Missing     bool
	ByReference bool
	Reference   DispatchReference
}

// AutomationEventSource is the metadata-aware event contract. It complements
// EventSource without changing the legacy value-only subscription interface.
type AutomationEventSource interface {
	SubscribeAutomationEvent(eventName string, handler func([]AutomationEventArgument) error) (unsubscribe func(), err error)
}
