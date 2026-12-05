package govba

import (
	"fmt"
	"reflect"
	"strings"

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
	if err := m.Validate(); err != nil {
		return fmt.Errorf("govba: invalid Host array metadata: %w", err)
	}
	if value.inner.Kind() != runtime.ArrayKind {
		return fmt.Errorf("govba: Host array value has kind %s, want Array", value.inner.Kind())
	}
	actualBounds, err := value.inner.ArrayBounds()
	if err != nil {
		return fmt.Errorf("govba: read Host array bounds: %w", err)
	}
	expectedBounds := make([]runtime.ArrayBound, len(m.Bounds))
	for i, bound := range m.Bounds {
		expectedBounds[i] = runtime.ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	if !reflect.DeepEqual(actualBounds, expectedBounds) {
		return fmt.Errorf("govba: Host array value bounds do not match declaration metadata")
	}
	actualDefault, err := value.inner.ArrayElementDefault()
	if err != nil {
		return fmt.Errorf("govba: read Host array element declaration: %w", err)
	}
	if actualDefault.Kind() != m.ElementDefault.inner.Kind() {
		return fmt.Errorf("govba: Host array element default kind is %s, metadata requires %s", actualDefault.Kind(), m.ElementDefault.inner.Kind())
	}
	if m.ElementDefault.inner.Kind() == runtime.UserDefinedKind {
		wantName, wantNameErr := m.ElementDefault.inner.UserDefinedTypeName()
		gotName, gotNameErr := actualDefault.UserDefinedTypeName()
		wantIdentity, wantIdentityErr := m.ElementDefault.inner.UserDefinedTypeIdentity()
		gotIdentity, gotIdentityErr := actualDefault.UserDefinedTypeIdentity()
		if wantNameErr != nil || gotNameErr != nil || wantIdentityErr != nil || gotIdentityErr != nil ||
			!strings.EqualFold(wantName, gotName) || wantIdentity != gotIdentity {
			return fmt.Errorf("govba: Host array value UDT element declaration does not match metadata")
		}
	}
	if m.ElementDefault.inner.Kind() == runtime.UserDefinedKind &&
		!runtime.EqualUDTDeclarationShape(m.ElementDefault.inner, actualDefault) {
		return fmt.Errorf("govba: Host array value UDT element field structure does not match metadata")
	}
	if wantName, wantIdentity, isEnum := m.ElementDefault.inner.EnumType(); isEnum {
		gotName, gotIdentity, gotEnum := actualDefault.EnumType()
		if !gotEnum || !strings.EqualFold(wantName, gotName) || wantIdentity != gotIdentity {
			return fmt.Errorf("govba: Host array value Enum element declaration does not match metadata")
		}
	}
	if m.ElementTypeIdentity != "" {
		identity := ""
		switch actualDefault.Kind() {
		case runtime.UserDefinedKind:
			identity, err = actualDefault.UserDefinedTypeIdentity()
		default:
			if _, enumIdentity, isEnum := actualDefault.EnumType(); isEnum {
				identity = enumIdentity
			}
		}
		if err != nil || identity != m.ElementTypeIdentity {
			return fmt.Errorf("govba: Host array value element identity does not match metadata")
		}
	}
	// Scalar defaults are part of the declaration contract. Object and UDT
	// defaults are reference/declaration values and are validated through
	// their type identity above rather than Variant.Equal.
	if actualDefault.Kind() != runtime.UserDefinedKind && actualDefault.Kind() != runtime.ObjectKind {
		defaultsEqual, compareErr := m.ElementDefault.inner.Equal(actualDefault)
		if compareErr != nil || !defaultsEqual {
			return fmt.Errorf("govba: Host array value element default does not match metadata")
		}
	}
	return nil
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

type publicHostArrayTransactionReferenceAdapter struct {
	runtime.ArrayArgumentReference
	descriptor *publicHostArgumentTransactionReferenceAdapter
}

type publicHostArrayTransactionLeaseReferenceAdapter struct {
	*publicHostArrayTransactionReferenceAdapter
	lease HostArgumentLease
}

func (r *publicHostArrayTransactionReferenceAdapter) ArgumentReferenceIdentity() string {
	return r.descriptor.ArgumentReferenceIdentity()
}

func (r *publicHostArrayTransactionReferenceAdapter) ArrayStorageIdentity() string {
	return r.descriptor.ArgumentReferenceIdentity()
}

func (r *publicHostArrayTransactionReferenceAdapter) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return r.descriptor.HostArgumentTransactionDescriptor()
}

func (r *publicHostArrayTransactionLeaseReferenceAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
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

type publicHostVersionedArrayAdapter struct {
	*publicHostArrayArgumentAdapter
	versioned VersionedHostArrayArgumentReference
}
func (r *publicHostVersionedArrayAdapter) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	value, metadata, version, err := r.versioned.ReadArrayWithMetadataAndVersion()
	if err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, err
	}
	converted := metadata.toRuntime()
	if err := converted.Validate(); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, err
	}
	return value.inner.Clone(), converted.Clone(), version, nil
}
func (r *publicHostVersionedArrayAdapter) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	return r.versioned.CompareAndWriteArray(expected, Value{inner: value.Clone()}, hostArrayMetadataFromRuntime(metadata.Clone()))
}

type publicHostVersionedArrayIdentityAdapter struct {
	*publicHostArrayIdentityAdapter
	versioned VersionedHostArrayArgumentReference
}
func (r *publicHostVersionedArrayIdentityAdapter) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	value, metadata, version, err := r.versioned.ReadArrayWithMetadataAndVersion()
	if err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, err
	}
	converted := metadata.toRuntime()
	if err := converted.Validate(); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, version, err
	}
	return value.inner.Clone(), converted.Clone(), version, nil
}
func (r *publicHostVersionedArrayIdentityAdapter) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	return r.versioned.CompareAndWriteArray(expected, Value{inner: value.Clone()}, hostArrayMetadataFromRuntime(metadata.Clone()))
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
