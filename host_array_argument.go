package govba

import "github.com/jilieryuyi/go-vba/internal/runtime"

// HostArrayArgumentMetadata describes the declared element type and current
// allocation of a host-owned VBA array. Bounds are inclusive; an empty Bounds
// slice represents an unallocated dynamic array.
type HostArrayArgumentMetadata struct {
	ElementDefault      Value
	Fixed               bool
	Bounds              []ArrayBound
	ElementTypeIdentity string
	ObjectTypeName      string
	ObjectTypeIdentity  string
}

// Clone returns a defensive copy of the metadata and its Variant payloads.
func (m HostArrayArgumentMetadata) Clone() HostArrayArgumentMetadata {
	m.ElementDefault = m.ElementDefault.Clone()
	m.Bounds = append([]ArrayBound(nil), m.Bounds...)
	return m
}

func (m HostArrayArgumentMetadata) toRuntime() runtime.ArrayArgumentMetadata {
	bounds := make([]runtime.ArrayBound, len(m.Bounds))
	for i, bound := range m.Bounds {
		bounds[i] = runtime.ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	return runtime.ArrayArgumentMetadata{
		ElementDefault:      m.ElementDefault.inner.Clone(),
		Fixed:               m.Fixed,
		Bounds:              bounds,
		ElementTypeIdentity: m.ElementTypeIdentity,
		ObjectTypeName:      m.ObjectTypeName,
		ObjectTypeIdentity:  m.ObjectTypeIdentity,
	}
}

func hostArrayMetadataFromRuntime(m runtime.ArrayArgumentMetadata) HostArrayArgumentMetadata {
	bounds := make([]ArrayBound, len(m.Bounds))
	for i, bound := range m.Bounds {
		bounds[i] = ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	return HostArrayArgumentMetadata{
		ElementDefault:      Value{inner: m.ElementDefault.Clone()},
		Fixed:               m.Fixed,
		Bounds:              bounds,
		ElementTypeIdentity: m.ElementTypeIdentity,
		ObjectTypeName:      m.ObjectTypeName,
		ObjectTypeIdentity:  m.ObjectTypeIdentity,
	}
}

// HostArrayArgumentReference extends a Host ByRef reference with declaration
// metadata. ArrayMetadata must describe the same logical storage version as
// Read/Write for the duration of an invocation. Adapters that permit
// concurrent mutation must coordinate metadata and value access themselves.
type HostArrayArgumentReference interface {
	HostArgumentReference
	ArrayMetadata() (HostArrayArgumentMetadata, error)
}

type publicHostArrayArgumentAdapter struct {
	runtime.ArgumentReference
	array HostArrayArgumentReference
}

func (r *publicHostArrayArgumentAdapter) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	metadata, err := r.array.ArrayMetadata()
	if err != nil {
		return runtime.ArrayArgumentMetadata{}, err
	}
	converted := metadata.toRuntime()
	if err := converted.Validate(); err != nil {
		return runtime.ArrayArgumentMetadata{}, err
	}
	return converted.Clone(), nil
}
