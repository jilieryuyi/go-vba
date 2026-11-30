package runtime

// EventSource exposes explicitly supported event subscriptions on a host or
// GoVBA object. The returned release function must be safe to call repeatedly.
type EventSource interface {
	SubscribeEvent(eventName string, handler func([]Variant) error) (unsubscribe func(), err error)
}
