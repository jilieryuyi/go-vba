package runtime

// Enumerator is the minimal pull-based protocol used by VBA For Each.
// Next returns (value, true, nil) for an item and (zero, false, nil) at end.
// Implementations must return a stable end-of-sequence result after exhaustion.
type Enumerator interface {
	Next() (value Variant, ok bool, err error)
}

// ForEachProvider exposes the VBA-visible enumeration protocol of an object.
// A Host Adapter can bridge a host collection's _NewEnum/IEnumVARIANT behavior
// without making the language runtime depend on COM or an Office object model.
type ForEachProvider interface {
	VBAForEach() (Enumerator, error)
}

// EnumeratorCloser is an optional lifecycle capability for Host-backed
// enumerators that own external resources. Implementations should make Close
// idempotent; callers may retry it after an error. The minimal Enumerator
// contract remains unchanged for arrays and existing Host adapters.
type EnumeratorCloser interface {
	Close() error
}
