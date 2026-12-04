package runtime

import "fmt"

// ArrayArgumentMetadata describes the declaration-level storage contract for
// a host-owned VBA array. Bounds are inclusive and may be empty only for an
// unallocated dynamic array. ElementDefault carries the runtime element
// subtype (including Enum and UDT identity where applicable); the explicit
// type identity fields cover host object element declarations.
type ArrayArgumentMetadata struct {
	ElementDefault      Variant
	Fixed               bool
	Bounds              []ArrayBound
	ElementTypeIdentity string
	ObjectTypeName      string
	ObjectTypeIdentity  string
}

// Clone returns a defensive copy suitable for retaining during one call.
func (m ArrayArgumentMetadata) Clone() ArrayArgumentMetadata {
	m.ElementDefault = m.ElementDefault.Clone()
	m.Bounds = append([]ArrayBound(nil), m.Bounds...)
	return m
}

// Validate checks metadata shape without reading or mutating the host array.
func (m ArrayArgumentMetadata) Validate() error {
	if m.ElementDefault.Kind() == ArrayKind || m.ElementDefault.Kind() == MissingKind {
		return fmt.Errorf("invalid VBA array element default %v", m.ElementDefault.Kind())
	}
	if m.Fixed && len(m.Bounds) == 0 {
		return fmt.Errorf("fixed VBA array metadata requires allocated bounds")
	}
	if len(m.Bounds) > 0 {
		if _, err := arrayElementCount(m.Bounds); err != nil {
			return fmt.Errorf("invalid VBA array metadata bounds: %w", err)
		}
	}
	if m.ObjectTypeName == "" && m.ObjectTypeIdentity != "" {
		return fmt.Errorf("VBA array object identity requires an object type name")
	}
	if m.ObjectTypeName != "" {
		if m.ObjectTypeIdentity == "" {
			return fmt.Errorf("VBA array object type requires a declaration identity")
		}
		if m.ElementDefault.Kind() != NothingKind {
			return fmt.Errorf("VBA object array element default must be Nothing, got %v", m.ElementDefault.Kind())
		}
	}
	return nil
}

// ArrayArgumentReference is an optional extension for host references that
// represent declared VBA arrays. ArrayMetadata must describe the declaration
// without calling Read; the interpreter can therefore reject incompatible
// signatures before observing or changing host storage.
type ArrayArgumentReference interface {
	ArgumentReference
	ArrayMetadata() (ArrayArgumentMetadata, error)
}

// ArrayArgumentReferenceIdentity optionally lets array references participate
// in the same alias grouping as scalar ArgumentReference implementations.
// Implementations should normally also implement ArgumentReferenceIdentity.
type ArrayArgumentReferenceIdentity interface {
	ArrayArgumentReference
	ArgumentReferenceIdentity

	// ArrayStorageIdentity opts a reference into sharing declaration metadata
	// snapshots across distinct wrappers for the same Host array storage.
	// It must identify the same underlying location as
	// ArgumentReferenceIdentity, but is a separate opt-in because scalar alias
	// identity alone does not promise wrapper-independent array metadata.
	ArrayStorageIdentity() string
}
