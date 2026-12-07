package runtime

// EventSource exposes explicitly supported event subscriptions on a host or
// GoVBA object. SubscribeEvent must either return a valid unsubscribe function
// or an error without leaving a live subscription behind.
//
// The returned unsubscribe function must be idempotent and safe to call
// concurrently. Once it returns, the source must not begin any new invocation
// of the handler; an invocation already in progress may finish. Implementations
// must not call the handler synchronously as part of unsubscribe. GoVBA tracks
// in-flight callbacks independently and will defer instance cleanup until
// those callbacks have returned.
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
// SubscribeAutomationEvent has the same failure-atomicity and unsubscribe
// guarantees as EventSource.SubscribeEvent: unsubscribe is idempotent and
// concurrency-safe, prevents new callback admissions before returning, does
// not invoke the handler itself, and may leave an already-running callback to
// finish. Reference write-back must complete before the event dispatch returns.
type AutomationEventSource interface {
	SubscribeAutomationEvent(eventName string, handler func([]AutomationEventArgument) error) (unsubscribe func(), err error)
}
