package runtime

import (
	"errors"
	"fmt"
)

// ArrayArgumentMetadata describes the declaration-level storage contract for
// a host-owned VBA array. Bounds are inclusive and may be empty only for an
// unallocated dynamic array; in that state the parameter declaration supplies
// the rank until the first ReDim. ElementDefault carries the runtime element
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
	// When the element default carries declaration identity, the parallel
	// metadata field must describe that same declaration. Keep identity-less
	// legacy values compatible; a Host adapter can still provide the explicit
	// metadata identity for those values.
	if _, enumIdentity, isEnum := m.ElementDefault.EnumType(); isEnum &&
		enumIdentity != "" && m.ElementTypeIdentity != enumIdentity {
		return fmt.Errorf("VBA array Enum element identity %q does not match metadata identity %q", enumIdentity, m.ElementTypeIdentity)
	}
	if m.ElementDefault.Kind() == UserDefinedKind {
		identity, err := m.ElementDefault.UserDefinedTypeIdentity()
		if err != nil {
			return fmt.Errorf("read VBA array UDT element identity: %w", err)
		}
		if identity != "" && m.ElementTypeIdentity != identity {
			return fmt.Errorf("VBA array UDT element identity %q does not match metadata identity %q", identity, m.ElementTypeIdentity)
		}
	}
	return nil
}

// ValidateValue verifies that an array value and its declaration metadata
// describe the same snapshot. It is read-only and is shared by public adapters,
// interpreter preflight, and transactional staging.
func (m ArrayArgumentMetadata) ValidateValue(value Variant) error {
	if err := m.Validate(); err != nil {
		return fmt.Errorf("invalid VBA array metadata: %w", err)
	}
	if value.Kind() != ArrayKind {
		return fmt.Errorf("VBA array value has kind %s, want Array", value.Kind())
	}
	actualBounds, err := value.ArrayBounds()
	if err != nil {
		return fmt.Errorf("read VBA array bounds: %w", err)
	}
	if len(actualBounds) != len(m.Bounds) {
		return fmt.Errorf("VBA array value rank %d does not match metadata rank %d", len(actualBounds), len(m.Bounds))
	}
	for i := range actualBounds {
		if actualBounds[i] != m.Bounds[i] {
			return fmt.Errorf("VBA array value bounds do not match metadata at dimension %d", i+1)
		}
	}
	actualDefault, err := value.ArrayElementDefault()
	if err != nil {
		return fmt.Errorf("read VBA array element declaration: %w", err)
	}
	if !EqualUDTDeclarationShape(m.ElementDefault, actualDefault) {
		return fmt.Errorf("VBA array element declaration does not match metadata")
	}
	if m.ElementTypeIdentity != "" {
		identity := ""
		switch actualDefault.Kind() {
		case UserDefinedKind:
			identity, err = actualDefault.UserDefinedTypeIdentity()
			if err != nil {
				return fmt.Errorf("read VBA array UDT element identity: %w", err)
			}
		default:
			if _, enumIdentity, isEnum := actualDefault.EnumType(); isEnum {
				identity = enumIdentity
			}
		}
		// An identity-less element declaration has no declaration to compare
		// against; Validate applies the same rule, so plain scalar elements may
		// still be described by explicit Host metadata identity.
		if identity != "" && identity != m.ElementTypeIdentity {
			return fmt.Errorf("VBA array element identity %q does not match metadata identity %q", identity, m.ElementTypeIdentity)
		}
	}
	// Scalar defaults are part of the element declaration contract. UDT
	// fields are checked recursively by EqualUDTDeclarationShape, while Object
	// defaults are Nothing sentinels whose concrete interface type is carried
	// separately by ObjectTypeName/ObjectTypeIdentity.
	if actualDefault.Kind() != UserDefinedKind && actualDefault.Kind() != ObjectKind {
		equal, compareErr := m.ElementDefault.Equal(actualDefault)
		if compareErr != nil || !equal {
			return fmt.Errorf("VBA array element default value does not match metadata")
		}
	}
	return nil
}

// ArrayArgumentReference is an optional extension for host references that
// represent declared VBA arrays. ArrayMetadata must describe the current
// declaration/storage contract without calling Read; Bounds describes the
// current allocation (and is empty for an unallocated dynamic array).
//
// The metadata and the value returned by Read must describe the same logical
// storage version for the duration of one invocation. Adapters that permit
// concurrent mutation must provide their own synchronization or version check;
// the interpreter does not lock Host storage between metadata sampling, Read,
// and Write. In particular, metadata preflight is not a concurrency-control
// mechanism.
//
// A successful Write of a resized array must leave the adapter's subsequent
// ArrayMetadata result consistent with the newly stored value. This lets a
// later call validate the updated bounds without observing storage first.
// Write should either apply the supplied value as one logical replacement or
// return an error with its actual mutation semantics documented by the
// adapter. The interpreter attempts compensating writes after a failure, but
// cannot reverse external side effects that the adapter cannot undo.
type ArrayArgumentReference interface {
	ArgumentReference
	ArrayMetadata() (ArrayArgumentMetadata, error)
}

// ArrayArgumentReferenceIdentity optionally lets array references participate
// in the same alias grouping as scalar ArgumentReference implementations.
// Implementations should normally also implement ArgumentReferenceIdentity.
// The identity must remain stable while an invocation is in progress; changing
// it between metadata preflight and later operations can split one Host
// location into multiple interpreter stages or merge distinct locations.
//
// When two ByRef wrappers return the same non-empty ArgumentReferenceIdentity,
// the interpreter treats them as aliases of one Host location: it reads the
// location once and uses the first wrapper encountered for both commit and
// rollback writes. Consequently, wrappers sharing an identity MUST have
// interchangeable Read/Write semantics for that location. An identity must
// be stable for the duration of an invocation and must not collide across
// distinct Host locations. This is a behavioral contract; the interpreter
// cannot verify it by comparing wrapper pointers.
type ArrayArgumentReferenceIdentity interface {
	ArrayArgumentReference
	ArgumentReferenceIdentity

	// ArrayStorageIdentity opts a reference into sharing declaration metadata
	// snapshots across distinct wrappers for the same Host array storage.
	// It must be non-empty and equal to ArgumentReferenceIdentity. It must
	// identify the same underlying location, but is a separate opt-in because
	// scalar alias identity alone does not promise wrapper-independent array
	// metadata. Wrappers sharing this identity must expose one coherent array
	// declaration/storage contract; only the first wrapper's ArrayMetadata
	// method is sampled for the shared snapshot.
	ArrayStorageIdentity() string
}


// HostArgumentTransactionIdentity optionally identifies the concrete Host
// transaction domain shared by an invocation lease and versioned array view.
// Equal ByRef identities alone do not prove that two wrappers share a lock,
// transaction, or version domain. When an adapter exposes both capabilities
// through different wrappers, both wrappers must return the same non-empty
// transaction identity. The value is opaque and scoped to the adapter.
type HostArgumentTransactionIdentity interface {
	HostArgumentTransactionIdentity() string
}

// VersionedArrayArgumentReference is an optional optimistic-concurrency
// extension for Host-owned VBA arrays. ReadArrayWithMetadataAndVersion must
// atomically return the array value, its complete declaration/storage metadata,
// and a non-empty opaque version token from one consistent snapshot.
// CompareAndWriteArray must atomically compare that token and replace both the
// value and metadata. It must return a non-empty new token after a successful
// replacement. Any non-nil error, including a version conflict, MUST guarantee
// that this call did not modify the array value or metadata. Independent
// concurrent writes may of course have changed storage and must not be undone. The interpreter
// relies on this failure-atomicity guarantee: it does not attempt compensation
// of the current versioned location after CompareAndWriteArray returns an
// error, because the previous token may no longer be valid if the adapter
// mutated storage before returning. An adapter that cannot provide this
// guarantee must not implement this optional interface.
//
// This interface is deliberately separate from ArrayArgumentReference so
// existing adapters remain source-compatible. The interpreter may negotiate
// this capability only among wrappers that already share the same stable
// ArgumentReferenceIdentity. Tokens are opaque and must not be compared across
// different Host locations.
type VersionedArrayArgumentReference interface {
	ArrayArgumentReference
	ReadArrayWithMetadataAndVersion() (value Variant, metadata ArrayArgumentMetadata, version string, err error)
	CompareAndWriteArray(expectedVersion string, value Variant, metadata ArrayArgumentMetadata) (newVersion string, err error)
}

// ErrHostArrayVersionConflict is returned when a versioned array adapter
// observes that its current storage version differs from the supplied token.
// The adapter must leave both array value and metadata unchanged.
var ErrHostArrayVersionConflict = errors.New("Host array argument version conflict")

// ErrHostArrayVersionTokenInvalid reports a versioned array adapter that
// violates the non-empty opaque token contract. A post-write occurrence may
// mean that Host storage changed without a usable token for safe compensation.
var ErrHostArrayVersionTokenInvalid = errors.New("Host array argument version token is invalid")
