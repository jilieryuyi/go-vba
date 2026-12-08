package runtime

import "errors"

// HostObjectIdentity is an optional extension for Host objects whose Go
// representation cannot provide an unambiguous pointer identity (for example,
// map-, slice-, value-, or zero-sized adapters). The returned identifier must
// be non-empty, stable for the lifetime of the object, and unique across
// distinct live object instances in the interpreter process. It is used only
// to identify member storage locations; adapters must not reuse an identifier
// while an earlier object may still be referenced by VBA code.
type HostObjectIdentity interface {
	HostObjectIdentity() string
}

// MemberReader exposes a readable member on an opaque host object. Names are
// VBA identifiers and are matched case-insensitively by the adapter.
type MemberReader interface {
	ReadMember(name string) (Variant, error)
}

// MemberInvoker exposes a callable method or indexed Property Get on a host
// object. The adapter owns overload resolution and host-specific semantics.
// Argument Variants are borrowed for the duration of the call. An adapter that
// stores an argument beyond the call must clone its owned object references.
// A returned Variant transfers its owned object references to the caller.
type MemberInvoker interface {
	InvokeMember(name string, arguments []Variant) (Variant, error)
}

// MemberLetWriter handles VBA Let-style assignment to a host member.
type MemberLetWriter interface {
	LetMember(name string, value Variant) error
}


 // MemberSetWriterWithOutcome is the outcome-aware Property Set contract.
 // committed has the same publication semantics as MemberLetWriterWithOutcome.
 type MemberSetWriterWithOutcome interface {
	SetMemberWithOutcome(name string, value Variant) (committed bool, err error)
 }

 // IndexedMemberSetWriterWithOutcome is the outcome-aware indexed Property Set contract.
 type IndexedMemberSetWriterWithOutcome interface {
	SetMemberWithArgumentsWithOutcome(name string, arguments []Variant, value Variant) (committed bool, err error)
 }

// MemberSetWriter handles VBA Set-style object-reference assignment.

// MemberLetWriterWithOutcome is an optional, stronger Property Let contract.
// committed reports whether the supplied value became externally visible,
// independently of err. If committed is true and err is non-nil, the
// interpreter treats the assignment as published and includes this target in
// transaction compensation. If committed is false, the adapter guarantees
// that this call did not change the member. Implementations must never guess:
// when the outcome cannot be determined, return committed=false and wrap
// ErrHostMemberWriteOutcomeUnknown.
type MemberLetWriterWithOutcome interface {
	LetMemberWithOutcome(name string, value Variant) (committed bool, err error)
}

// IndexedMemberLetWriterWithOutcome is the indexed Property Let equivalent.
// Its committed flag has the same semantics as MemberLetWriterWithOutcome.
type IndexedMemberLetWriterWithOutcome interface {
	LetMemberWithArgumentsWithOutcome(name string, arguments []Variant, value Variant) (committed bool, err error)
}

// ErrHostMemberWriteOutcomeUnknown indicates that a Host adapter cannot tell
// whether a failed property write changed external storage. The interpreter
// cannot safely infer or compensate an unknown write outcome.
var ErrHostMemberWriteOutcomeUnknown = errors.New("Host member write outcome is unknown")

type MemberSetWriter interface {
	SetMember(name string, value Variant) error
}

// IndexedMemberLetWriter handles a Property Let assignment whose target has
// index arguments, such as obj.Item(1) = value.
type IndexedMemberLetWriter interface {
	LetMemberWithArguments(name string, arguments []Variant, value Variant) error
}

// IndexedMemberSetWriter handles an indexed Property Set assignment.
type IndexedMemberSetWriter interface {
	SetMemberWithArguments(name string, arguments []Variant, value Variant) error
}

// NamedIndexedMemberLetWriter handles Property Let assignments whose index
// arguments may include names. Implementations preserve argument source order;
// an empty Name denotes a positional argument.
type NamedIndexedMemberLetWriter interface {
	LetMemberWithNamedArguments(name string, arguments []NamedArgument, value Variant) error
}

// NamedIndexedMemberSetWriter handles named and positional Property Set
// index arguments using the same argument representation as Automation calls.
type NamedIndexedMemberSetWriter interface {
	SetMemberWithNamedArguments(name string, arguments []NamedArgument, value Variant) error
}

// NamedIndexedMemberSetWriterWithOutcome is the outcome-aware equivalent.
// The committed flag reports whether the indexed property value was published,
// independently of the returned error.
type NamedIndexedMemberSetWriterWithOutcome interface {
	SetMemberWithNamedArgumentsWithOutcome(name string, arguments []NamedArgument, value Variant) (committed bool, err error)
}

// DefaultMemberInvoker exposes a VBA object's default member for call syntax
// such as value(index), without requiring the member name at the call site.
// NamedDefaultMemberInvoker exposes the default member when one or more
// index arguments are named. Argument order and names are preserved exactly
// as written by the caller; parameter binding remains the adapter's job.
// DefaultMemberInvokerWithArgumentReferences is an optional extension for
// default-member calls that need to preserve caller storage for ByRef index
// parameters. Arguments may be positional (Name == "") or named. The adapter
// decides which references are consumed according to the default member's
// declared parameter passing modes; callers should attach references only to
// syntactically addressable variable arguments.
type DefaultMemberInvokerWithArgumentReferences interface {
	InvokeDefaultWithArgumentReferences(arguments []NamedArgument) (Variant, error)
}

type NamedDefaultMemberInvoker interface {
	InvokeDefaultWithNamedArguments(arguments []NamedArgument) (Variant, error)
}

// NamedDefaultMemberLetWriter handles Let assignment through a default member
// with named or positional index arguments.
type NamedDefaultMemberLetWriter interface {
	LetDefaultWithNamedArguments(arguments []NamedArgument, value Variant) error
}

// NamedDefaultMemberSetWriter handles Set assignment through a default member
// with named or positional index arguments.
type NamedDefaultMemberSetWriter interface {
	SetDefaultWithNamedArguments(arguments []NamedArgument, value Variant) error
}

// NamedDefaultMemberLetWriterWithOutcome reports whether a named default
// Property Let published its value, independently of err.
type NamedDefaultMemberLetWriterWithOutcome interface {
	LetDefaultWithNamedArgumentsWithOutcome(arguments []NamedArgument, value Variant) (committed bool, err error)
}

// NamedDefaultMemberSetWriterWithOutcome reports whether a named default
// Property Set published its object reference, independently of err.
type NamedDefaultMemberSetWriterWithOutcome interface {
	SetDefaultWithNamedArgumentsWithOutcome(arguments []NamedArgument, value Variant) (committed bool, err error)
}

type DefaultMemberInvoker interface {
	InvokeDefault(arguments []Variant) (Variant, error)
}

// DefaultMemberLetWriter handles Let assignment through an object's default
// member, for example value(index) = scalar.
type DefaultMemberLetWriter interface {
	LetDefaultWithArguments(arguments []Variant, value Variant) error
}

// DefaultMemberSetWriter handles Set assignment through an object's default
// member, for example value(index) = objectReference.
type DefaultMemberSetWriter interface {
	SetDefaultWithArguments(arguments []Variant, value Variant) error
}

// DefaultMemberLetWriterWithOutcome is the outcome-aware equivalent of
// DefaultMemberLetWriter. The committed flag reports whether the default
// property published the supplied value, independently of err. When false,
// the adapter guarantees that storage was not changed; when true, the
// interpreter includes this target in transaction compensation even if err
// is non-nil. If the outcome cannot be determined, return false and wrap
// ErrHostMemberWriteOutcomeUnknown.
type DefaultMemberLetWriterWithOutcome interface {
	LetDefaultWithArgumentsWithOutcome(arguments []Variant, value Variant) (committed bool, err error)
}

// DefaultMemberSetWriterWithOutcome is the outcome-aware equivalent of
// DefaultMemberSetWriter. A true committed result means the default property
// has published the supplied object reference, even when err is non-nil.
type DefaultMemberSetWriterWithOutcome interface {
	SetDefaultWithArgumentsWithOutcome(arguments []Variant, value Variant) (committed bool, err error)
}


// ArgumentReference exposes caller-owned storage to a ByRef VBA parameter.
// Read returns the current value; Write stores the value after VBA type and
// assignment validation has been applied by the interpreter.
//
// The interpreter may retain the exact reference object after an invocation
// when a Host ByRef compensation write fails. In that case the adapter must
// keep this reference usable and bound to the same logical storage location
// until the pending compensation is resolved. Rebinding a retained wrapper to
// another location can redirect a later recovery write. Adapters that cannot
// provide this lifetime guarantee should use a reference object whose target
// is immutable for its entire lifetime and manage the underlying storage
// lifetime independently.
type ArgumentReference interface {
	Read() (Variant, error)
	Write(Variant) error
}

// ArgumentReferenceIdentity is an optional extension implemented by host references
// that can identify the same caller-owned storage across multiple arguments.
// The identity must be stable, non-empty, and unique per storage location for
// the duration of one invocation. References returning the same identity must
// address interchangeable views of the same value: the interpreter reads and
// writes through only the first reference encountered for that identity, while
// all aliased VBA parameters share one staged value and one write-back.
// Implementations must not reuse an identity for unrelated locations or expose
// inconsistent values through references with the same identity.
//
// Before reading a shared reference, the interpreter requires compatible
// declaration-level VBA types (and, for arrays, compatible storage metadata).
// ArgumentReferenceIdentity does not itself declare the Host storage type;
// references without this interface (or with an empty identity) are treated as
// distinct storage locations for backward compatibility.
type ArgumentReferenceIdentity interface {
	ArgumentReferenceIdentity() string
}

// ArgumentReferenceLease is an optional extension for Host-owned ByRef
// references that can hold their storage stable for one complete procedure
// invocation. AcquireArgumentLease must return only after the location is
// protected; the returned release function must release that protection
// exactly once and must be safe to call after any later invocation error.
//
// The interpreter acquires leases before array metadata sampling and retains
// them through Host Read, VBA execution, Write, and compensating rollback.
// The release function is invoked before the public invocation method returns,
// including error and panic paths. This is an invocation-scoped stability
// guarantee, not permission to retain the ArgumentReference or lease beyond
// that call. An adapter that needs longer-lived storage must manage that
// lifetime independently and must not rely on this lease after return.
// Distinct locations are acquired in deterministic identity order to avoid
// lock-order deadlocks. References without this extension retain legacy
// behavior and receive no additional concurrency guarantee. A lease protects
// only the location represented by its reference; it does not create a
// cross-location atomic transaction.
type ArgumentReferenceLease interface {
	ArgumentReference
	AcquireArgumentLease() (release func() error, err error)
}

// ArgumentReferenceRecoveryLease is an optional capability for references whose
// backing Host storage must remain alive after the ByRef invocation returns.
// The interpreter acquires this lease only when a compensation task is retained
// and releases it only after the restore succeeds. A failed release must leave
// the lease held and the same release function safe to retry.
type ArgumentReferenceRecoveryLease interface {
	AcquireArgumentRecoveryLease() (release func() error, err error)
}

// NamedArgument preserves the source name and position of an Automation call
// argument. An empty Name denotes a positional argument. Reference is optional;
// when supplied, ByRef parameters bind directly to that caller-owned storage.
type NamedArgument struct {
	Name      string
	Value     Variant
	Reference ArgumentReference
}

// NamedMemberInvoker is the adapter contract for calls that may contain
// named arguments. Implementations own parameter binding. Argument Variants
// are borrowed for the duration of the call; adapters that retain them must
// clone owned object references. Returned Variant ownership transfers to the caller.
// NamedMemberReader exposes indexed Property Get calls with named arguments.
// Returned arguments contain updated values for ByRef parameters. When a
// caller supplies an ArgumentReference, the interpreter stages its updates and
// writes them back only after successful procedure completion.
type NamedMemberReader interface {
	ReadMemberWithNamedArguments(name string, arguments []NamedArgument) (Variant, []NamedArgument, error)
}

type NamedMemberInvoker interface {
	InvokeMemberWithNamedArguments(name string, arguments []NamedArgument) (Variant, error)
}


// VersionedArgumentReference is an optional optimistic-concurrency extension
// for Host-owned ByRef storage. ReadWithVersion must return a value and a
// non-empty opaque version token from one consistent snapshot. CompareAndWrite
// must atomically compare the current token with expectedVersion and replace
// the value only when they match; on mismatch it must return
// ErrHostArgumentVersionConflict without modifying storage. On success it
// returns the new non-empty token. Tokens are opaque and are meaningful only
// to the reference that produced them. Implementations should also return an
// error without modifying storage when the replacement itself is rejected.
type VersionedArgumentReference interface {
	ArgumentReference
	ReadWithVersion() (value Variant, version string, err error)
	CompareAndWrite(expectedVersion string, value Variant) (newVersion string, err error)
}


// ErrHostArgumentVersionConflict is returned by a versioned Host argument
// reference when CompareAndWrite observes a token different from the expected
// snapshot. The operation must leave the Host value unchanged.
var ErrHostArgumentVersionConflict = errors.New("Host ByRef argument version conflict")

// ErrHostArgumentVersionTokenInvalid reports a versioned Host reference that
// violates the non-empty token contract. A post-write occurrence may mean the
// Host value changed even though the adapter cannot provide a usable token.
var ErrHostArgumentVersionTokenInvalid = errors.New("Host ByRef argument version token is invalid")
