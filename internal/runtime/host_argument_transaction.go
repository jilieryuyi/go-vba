package runtime

import "context"

// HostArgumentTransactionLocation is an opaque Host storage location. Identity
// is stable within one coordinator/domain for the duration of an invocation.
// Handle is interpreted only by the coordinator that produced the descriptor.
// The adapter must keep Handle valid and semantically stable through Close;
// callers treat it as opaque and retain the selected handle without deep-copying.
type HostArgumentTransactionLocation struct {
	Identity string
	Handle   any
}

// HostArgumentTransactionDescriptor describes one Host-owned ByRef location
// without exposing public govba package types to the interpreter.
type HostArgumentTransactionDescriptor struct {
	Coordinator       HostArgumentTransactionCoordinator
	CoordinatorID     string
	DomainIdentity    string
	Location          HostArgumentTransactionLocation
}

// HostArgumentTransactionReference is an optional capability on an argument
// reference. It is sampled once per supplied ByRef argument during invocation
// preflight, before Host reads. The returned descriptor is a value snapshot;
// its opaque Handle remains adapter-owned and must stay valid through transaction
// Close. If multiple arguments report the same Location.Identity, the first
// argument's descriptor is canonical and its Handle is passed to Begin and used
// for every alias; later alias Handles are ignored.
type HostArgumentTransactionReference interface {
	HostArgumentTransactionDescriptor() (HostArgumentTransactionDescriptor, error)
}

// HostArgumentTransactionCoordinator begins one transaction over the complete
// location set. Identity must return a non-empty, stable identifier for the
// coordinator instance; it must not vary between calls during one invocation.
// Adapters should make Identity side-effect-free and safe to call during
// preflight. Begin must establish a consistent snapshot or fail atomically.
// If Begin returns both a non-nil transaction and an error, the caller closes
// that partial handle exactly once and does not call Rollback. If Begin panics,
// no transaction handle can be transferred; the coordinator must clean up any
// resources acquired before panicking. The caller converts the panic to an error.
type HostArgumentTransactionCoordinator interface {
	Identity() string
	Begin(context.Context, string, []HostArgumentTransactionLocation) (HostArgumentTransaction, error)
}

// HostArgumentTransaction stages values for a predeclared set of locations.
// Commit must publish all staged changes or none. A Commit error must leave
// storage unchanged unless it wraps ErrHostArgumentCommitOutcomeUnknown, which
// signals that publication may have happened and must not be retried blindly.
// Once Commit is invoked it is a terminal attempt: the caller will not invoke
// Rollback, even when Commit returns an error or panics. Rollback is only for
// failures before Commit is attempted. Close releases resources after the
// terminal operation and must not alter the transaction's established outcome.
type HostArgumentTransaction interface {
	Read(context.Context, HostArgumentTransactionLocation) (Variant, error)
	Stage(context.Context, HostArgumentTransactionLocation, Variant) error
	Commit(context.Context) error
	Rollback(context.Context) error
	Close() error
}


// HostArgumentArrayTransaction extends a transaction with atomic array value
// and declaration-metadata operations. Implementations must read the value and
// metadata from one snapshot and stage them as one indivisible replacement.
// Scalar-only transactions need not implement this optional capability.
type HostArgumentArrayTransaction interface {
	ReadArray(context.Context, HostArgumentTransactionLocation) (Variant, ArrayArgumentMetadata, error)
	StageArray(context.Context, HostArgumentTransactionLocation, Variant, ArrayArgumentMetadata) error
}
