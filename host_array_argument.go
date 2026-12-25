package govba

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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

// Validate checks the public Host array declaration metadata before an
// adapter exposes it to a VBA invocation. Bounds are inclusive; an empty
// Bounds slice is valid only for an unallocated dynamic array.
func (m HostArrayArgumentMetadata) Validate() error {
	return m.toRuntime().Validate()
}

// ValidateValue verifies that a Host array value matches this declaration
// snapshot. It checks allocation bounds and element declaration identity;
// it does not mutate either argument.
func (m HostArrayArgumentMetadata) ValidateValue(value Value) error {
	if err := m.toRuntime().ValidateValue(value.inner); err != nil {
		return fmt.Errorf("govba: Host array value does not match metadata: %w", err)
	}
	return nil
}

func (m HostArrayArgumentMetadata) toRuntime() runtime.ArrayArgumentMetadata {
	bounds := make([]runtime.ArrayBound, len(m.Bounds))
	for i, bound := range m.Bounds {
		bounds[i] = runtime.ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	elementTypeIdentity := m.ElementTypeIdentity
	// A UDT ElementDefault is itself an authoritative declaration descriptor.
	// Older Host adapters may omit the redundant identity field, so derive it
	// before validating the metadata against the concrete array value.
	if elementTypeIdentity == "" && m.ElementDefault.inner.Kind() == runtime.UserDefinedKind {
		if identity, err := m.ElementDefault.inner.UserDefinedTypeIdentity(); err == nil {
			elementTypeIdentity = identity
		}
	}
	return runtime.ArrayArgumentMetadata{
		ElementDefault:      m.ElementDefault.inner.Clone(),
		Fixed:               m.Fixed,
		Bounds:              bounds,
		ElementTypeIdentity: elementTypeIdentity,
		ObjectTypeName:      m.ObjectTypeName,
		ObjectTypeIdentity:  m.ObjectTypeIdentity,
	}
}

func hostArrayMetadataFromRuntime(m runtime.ArrayArgumentMetadata) HostArrayArgumentMetadata {
	return hostArrayMetadataFromRuntimeWithDefault(m, Value{inner: m.ElementDefault.Clone()})
}

// hostArrayMetadataFromRuntimeWithDefault copies declaration metadata while
// borrowing the supplied default value. Callers that already own a separately
// retained callback snapshot must use this helper to avoid creating and then
// abandoning an unnecessary clone of the original default.
func hostArrayMetadataFromRuntimeWithDefault(m runtime.ArrayArgumentMetadata, elementDefault Value) HostArrayArgumentMetadata {
	bounds := make([]ArrayBound, len(m.Bounds))
	for i, bound := range m.Bounds {
		bounds[i] = ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	return HostArrayArgumentMetadata{
		ElementDefault:      elementDefault,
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

type publicHostArrayTransactionReferenceAdapter struct {
	runtime.ArrayArgumentReference
	descriptor *publicHostArgumentTransactionReferenceAdapter
	identity   HostArrayArgumentReferenceIdentity
}

type publicHostArrayTransactionLeaseReferenceAdapter struct {
	*publicHostArrayTransactionReferenceAdapter
	lease HostArgumentLease
}

func (r *publicHostArrayTransactionReferenceAdapter) ArgumentReferenceIdentity() string {
	return r.descriptor.ArgumentReferenceIdentity()
}

func (r *publicHostArrayTransactionReferenceAdapter) ArrayStorageIdentity() string {
	// A transaction descriptor supplies the canonical transaction location,
	// but must not suppress an explicitly advertised array-storage identity
	// callback. The interpreter samples this callback during preflight and
	// contains panics before opening the transaction.
	if r.identity != nil {
		return r.identity.ArrayStorageIdentity()
	}
	return r.descriptor.ArgumentReferenceIdentity()
}

func (r *publicHostArrayTransactionReferenceAdapter) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return r.descriptor.HostArgumentTransactionDescriptor()
}

func (r *publicHostArrayTransactionLeaseReferenceAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

func readPublicHostArrayMetadata(reference HostArrayArgumentReference) (metadata HostArrayArgumentMetadata, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &HostArgumentCapabilityPanicError{Capability: "array metadata", Value: recovered}
		}
	}()
	return reference.ArrayMetadata()
}

func (r *publicHostArrayArgumentAdapter) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	metadata, err := readPublicHostArrayMetadata(r.array)
	if err != nil {
		return runtime.ArrayArgumentMetadata{}, wrapPublicHostCallbackError("ArrayMetadata", err)
	}
	converted := metadata.toRuntime()
	if err := converted.Validate(); err != nil {
		return runtime.ArrayArgumentMetadata{}, err
	}
	return converted.Clone(), nil
}

 
// HostArrayArgumentReferenceIdentity opts an array reference into alias-aware
// metadata snapshot sharing. ArrayStorageIdentity must be non-empty and equal
// to ArgumentReferenceIdentity for the same host location.
type HostArrayArgumentReferenceIdentity interface {
	HostArrayArgumentReference
	HostArgumentReferenceIdentity
	ArrayStorageIdentity() string
}

// VersionedHostArrayArgumentReference provides an atomic value + metadata
// snapshot and failure-atomic compare-and-replace. A non-nil error from
// CompareAndWriteArray guarantees that neither value nor metadata was changed
// by that call.
type VersionedHostArrayArgumentReference interface {
	HostArrayArgumentReference
	ReadArrayWithMetadataAndVersion() (value Value, metadata HostArrayArgumentMetadata, version string, err error)
	CompareAndWriteArray(expectedVersion string, value Value, metadata HostArrayArgumentMetadata) (newVersion string, err error)
}

type publicHostArrayIdentityAdapter struct {
	*publicHostArrayArgumentAdapter
	identity HostArrayArgumentReferenceIdentity
}

func (r *publicHostArrayIdentityAdapter) ArgumentReferenceIdentity() string {
	return r.identity.ArgumentReferenceIdentity()
}
func (r *publicHostArrayIdentityAdapter) ArrayStorageIdentity() string {
	return r.identity.ArrayStorageIdentity()
}

func readPublicVersionedHostArraySnapshot(reference VersionedHostArrayArgumentReference) (value Value, metadata HostArrayArgumentMetadata, version string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &HostArgumentCapabilityPanicError{Capability: "versioned array snapshot", Value: recovered}
		}
	}()
	return reference.ReadArrayWithMetadataAndVersion()
}

type publicHostVersionedArrayAdapter struct {
	*publicHostArrayArgumentAdapter
	versioned VersionedHostArrayArgumentReference
}
func (r *publicHostVersionedArrayAdapter) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	value, metadata, version, err := readPublicVersionedHostArraySnapshot(r.versioned)
	if err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, wrapPublicHostCallbackError("ReadArrayWithMetadataAndVersion", err)
	}
	if version == "" {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, runtime.ErrHostArrayVersionTokenInvalid
	}
	converted := metadata.toRuntime()
	if err := converted.ValidateValue(value.inner); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, fmt.Errorf("govba: invalid versioned Host array snapshot: %w", err)
	}
	return value.inner.Clone(), converted.Clone(), version, nil
}
func (r *publicHostVersionedArrayAdapter) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	newVersion, err := r.versioned.CompareAndWriteArray(expected, Value{inner: value.Clone()}, hostArrayMetadataFromRuntime(metadata.Clone()))
	if err != nil {
		return newVersion, wrapPublicHostCallbackError("CompareAndWriteArray", err)
	}
	if newVersion == "" {
		return "", runtime.ErrHostArrayVersionTokenInvalid
	}
	return newVersion, nil
}

type publicHostVersionedArrayIdentityAdapter struct {
	*publicHostArrayIdentityAdapter
	versioned VersionedHostArrayArgumentReference
}

func (r *publicHostVersionedArrayIdentityAdapter) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	value, metadata, version, err := readPublicVersionedHostArraySnapshot(r.versioned)
	if err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, wrapPublicHostCallbackError("ReadArrayWithMetadataAndVersion", err)
	}
	if version == "" {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, runtime.ErrHostArrayVersionTokenInvalid
	}
	converted := metadata.toRuntime()
	if err := converted.ValidateValue(value.inner); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, fmt.Errorf("govba: invalid versioned Host array snapshot: %w", err)
	}
	return value.inner.Clone(), converted.Clone(), version, nil
}
func (r *publicHostVersionedArrayIdentityAdapter) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	newVersion, err := r.versioned.CompareAndWriteArray(expected, Value{inner: value.Clone()}, hostArrayMetadataFromRuntime(metadata.Clone()))
	if err != nil {
		return newVersion, wrapPublicHostCallbackError("CompareAndWriteArray", err)
	}
	if newVersion == "" {
		return "", runtime.ErrHostArrayVersionTokenInvalid
	}
	return newVersion, nil
}

type publicHostArrayLeaseAdapter struct {
	*publicHostArrayArgumentAdapter
	lease HostArgumentLease
}

func (r *publicHostArrayLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type publicHostArrayTransactionAdapter struct {
	*publicHostArrayArgumentAdapter
	transaction HostArgumentTransactionIdentity
}

func (r *publicHostArrayTransactionAdapter) HostArgumentTransactionIdentity() string {
	return r.transaction.HostArgumentTransactionIdentity()
}

type publicHostArrayLeaseTransactionAdapter struct {
	*publicHostArrayArgumentAdapter
	lease       HostArgumentLease
	transaction HostArgumentTransactionIdentity
}

func (r *publicHostArrayLeaseTransactionAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

func (r *publicHostArrayLeaseTransactionAdapter) HostArgumentTransactionIdentity() string {
	return r.transaction.HostArgumentTransactionIdentity()
}

type publicHostArrayIdentityLeaseAdapter struct {
	*publicHostArrayIdentityAdapter
	lease HostArgumentLease
}

func (r *publicHostArrayIdentityLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type publicHostArrayIdentityTransactionAdapter struct {
	*publicHostArrayIdentityAdapter
	transaction HostArgumentTransactionIdentity
}

func (r *publicHostArrayIdentityTransactionAdapter) HostArgumentTransactionIdentity() string {
	return r.transaction.HostArgumentTransactionIdentity()
}

type publicHostArrayIdentityLeaseTransactionAdapter struct {
	*publicHostArrayIdentityAdapter
	lease       HostArgumentLease
	transaction HostArgumentTransactionIdentity
}

func (r *publicHostArrayIdentityLeaseTransactionAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

func (r *publicHostArrayIdentityLeaseTransactionAdapter) HostArgumentTransactionIdentity() string {
	return r.transaction.HostArgumentTransactionIdentity()
}

type publicHostVersionedArrayIdentityLeaseAdapter struct {
	*publicHostVersionedArrayIdentityAdapter
	lease HostArgumentLease
}

func (r *publicHostVersionedArrayIdentityLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type publicHostVersionedArrayIdentityTransactionAdapter struct {
	*publicHostVersionedArrayIdentityAdapter
	transaction HostArgumentTransactionIdentity
}

func (r *publicHostVersionedArrayIdentityTransactionAdapter) HostArgumentTransactionIdentity() string {
	return r.transaction.HostArgumentTransactionIdentity()
}

type publicHostVersionedArrayIdentityLeaseTransactionAdapter struct {
	*publicHostVersionedArrayIdentityAdapter
	lease       HostArgumentLease
	transaction HostArgumentTransactionIdentity
}

func (r *publicHostVersionedArrayIdentityLeaseTransactionAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

func (r *publicHostVersionedArrayIdentityLeaseTransactionAdapter) HostArgumentTransactionIdentity() string {
	return r.transaction.HostArgumentTransactionIdentity()
}

func adaptPublicHostArrayArgumentReference(reference HostArrayArgumentReference) (runtime.ArgumentReference, error) {
	base := &publicHostArrayArgumentAdapter{
		ArgumentReference: &publicHostArgumentReference{reference: reference},
		array: reference,
	}
	identity, hasIdentity := reference.(HostArrayArgumentReferenceIdentity)
	lease, hasLease := reference.(HostArgumentLease)
	transaction, hasTransaction := reference.(HostArgumentTransactionIdentity)
	versioned, hasVersioned := reference.(VersionedHostArrayArgumentReference)

	if hasVersioned && !hasIdentity {
		return nil, fmt.Errorf("govba: versioned Host array references must also implement HostArrayArgumentReferenceIdentity")
	}
	if scalarIdentity, ok := reference.(HostArgumentReferenceIdentity); ok && !hasIdentity {
		_ = scalarIdentity
		return nil, fmt.Errorf("govba: Host array reference identity must implement HostArrayArgumentReferenceIdentity and ArrayStorageIdentity")
	}

	if !hasIdentity {
		switch {
		case hasLease && hasTransaction:
			return &publicHostArrayLeaseTransactionAdapter{publicHostArrayArgumentAdapter: base, lease: lease, transaction: transaction}, nil
		case hasLease:
			return &publicHostArrayLeaseAdapter{publicHostArrayArgumentAdapter: base, lease: lease}, nil
		case hasTransaction:
			return &publicHostArrayTransactionAdapter{publicHostArrayArgumentAdapter: base, transaction: transaction}, nil
		default:
			return base, nil
		}
	}

	identified := &publicHostArrayIdentityAdapter{publicHostArrayArgumentAdapter: base, identity: identity}
	if hasVersioned {
		versionedIdentity := &publicHostVersionedArrayIdentityAdapter{
			publicHostArrayIdentityAdapter: identified,
			versioned: versioned,
		}
		switch {
		case hasLease && hasTransaction:
			return &publicHostVersionedArrayIdentityLeaseTransactionAdapter{
				publicHostVersionedArrayIdentityAdapter: versionedIdentity,
				lease: lease, transaction: transaction,
			}, nil
		case hasLease:
			return &publicHostVersionedArrayIdentityLeaseAdapter{
				publicHostVersionedArrayIdentityAdapter: versionedIdentity, lease: lease,
			}, nil
		case hasTransaction:
			return &publicHostVersionedArrayIdentityTransactionAdapter{
				publicHostVersionedArrayIdentityAdapter: versionedIdentity, transaction: transaction,
			}, nil
		default:
			return versionedIdentity, nil
		}
	}

	switch {
	case hasLease && hasTransaction:
		return &publicHostArrayIdentityLeaseTransactionAdapter{
			publicHostArrayIdentityAdapter: identified, lease: lease, transaction: transaction,
		}, nil
	case hasLease:
		return &publicHostArrayIdentityLeaseAdapter{publicHostArrayIdentityAdapter: identified, lease: lease}, nil
	case hasTransaction:
		return &publicHostArrayIdentityTransactionAdapter{publicHostArrayIdentityAdapter: identified, transaction: transaction}, nil
	default:
		return identified, nil
	}
}


var (
	// ErrHostArrayVersionConflict is returned when an optimistic Host array
	// write observes a stale version token.
	ErrHostArrayVersionConflict = runtime.ErrHostArrayVersionConflict
	// ErrHostArrayVersionTokenInvalid reports an empty or otherwise invalid
	// version token from a public Host array adapter.
	ErrHostArrayVersionTokenInvalid = runtime.ErrHostArrayVersionTokenInvalid
)
