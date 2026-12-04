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
	Name          string
	Value         Variant
	Missing       bool
	ByReference   bool
	Direction     string
	Optional      bool
	ParameterType string
	HasDefault    bool
	Default       Variant
	Reference     DispatchReference
}

// AutomationEventSource is the metadata-aware event contract. It complements
// EventSource without changing the legacy value-only subscription interface.
// Implementations must invoke handlers synchronously with respect to the
// underlying event callback, so Reference writes complete before dispatch returns.
// The returned unsubscribe function must be safe to call repeatedly.
type AutomationEventSource interface {
	SubscribeAutomationEvent(eventName string, handler func([]AutomationEventArgument) error) (unsubscribe func(), err error)
}
