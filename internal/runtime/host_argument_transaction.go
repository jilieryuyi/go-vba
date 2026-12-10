package runtime

import (
	"context"
	"errors"
)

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

// HostArgumentTransactionOperation is the stable identity envelope for an
// explicitly recoverable VBA Host invocation. OperationID is supplied by the
// caller and must be reused for retries of the same logical invocation.
// Fingerprint is computed by GoVBA from the canonical invocation identity;
// opaque handles and mutable argument values are excluded.
type HostArgumentTransactionOperation struct {
	OperationID string
	Fingerprint string
	OperationKind string
	ModuleName string
	ProcedureName string
	Metadata []byte
}

// HostArgumentOperationCoordinator is an opt-in extension for adapters that
// durably bind an invocation identity to a transaction before exposing its
// snapshot. Implementations must atomically reject reuse of an OperationID
// with a different Fingerprint and must not create a second execution owner
// for an already-reserved operation. The operation and locations are
// invocation-scoped snapshots: implementations must treat their fields and
// slices as read-only, and must copy any data they retain beyond the call.
// In particular, Metadata is an independent byte slice supplied for this
// invocation; mutating it must not be used to revise the operation fingerprint.
// Ordinary coordinators remain supported by the legacy invocation API but
// cannot be used with the explicit recoverable-invocation API.
type HostArgumentOperationCoordinator interface {
	BeginOperation(context.Context, string, HostArgumentTransactionOperation, []HostArgumentTransactionLocation) (HostArgumentTransaction, error)
}


type HostArgumentOperationStatus string

const (
	HostArgumentOperationStatusReserved  HostArgumentOperationStatus = "reserved"
	HostArgumentOperationStatusCommitDecided HostArgumentOperationStatus = "commit-decided"
	HostArgumentOperationStatusCompleted HostArgumentOperationStatus = "completed"
	HostArgumentOperationStatusAborted   HostArgumentOperationStatus = "aborted"
	HostArgumentOperationStatusUnknown   HostArgumentOperationStatus = "outcome-unknown"
)

// HostArgumentOperationRecord is the adapter's durable view of one
// recoverable invocation. It intentionally reports status only: a coordinator
// must not claim a completed result can be replayed unless it also persists
// the complete invocation result (including ByRef outputs) under a separately
// specified result contract.
type HostArgumentOperationRecord struct {
	OperationID string
	Fingerprint string
	Status      HostArgumentOperationStatus
}

// HostArgumentOperationLookup identifies one operation without exposing
// adapter-specific storage keys. Domain, OperationID, and Fingerprint are all
// required; the fingerprint binds the query to the original invocation shape.
type HostArgumentOperationLookup struct {
	Domain      string
	OperationID string
	Fingerprint string
}

var (
	ErrHostArgumentOperationNotFound = errors.New("Host argument operation not found")
	ErrHostArgumentOperationFingerprintMismatch = errors.New("Host argument operation fingerprint mismatch")
)

// HostArgumentOperationRecoveryCoordinator is an optional query capability
// for adapters implementing HostArgumentOperationCoordinator. Lookup must be
// side-effect-free and must never create or reacquire an execution reservation.
// A successful lookup must return a record whose OperationID and Fingerprint
// exactly match the requested values; returning a different record is an
// adapter protocol violation, not a successful lookup. Implementations should
// wrap ErrHostArgumentOperationNotFound for an unknown operation/domain and
// ErrHostArgumentOperationFingerprintMismatch when the ID exists but is bound
// to another fingerprint. OutcomeUnknown is a durable, unresolved state: it
// must not be reported as Completed, Aborted, or NotFound merely because the
// adapter cannot currently determine whether publication occurred.
type HostArgumentOperationRecoveryCoordinator interface {
	LookupOperation(context.Context, HostArgumentOperationLookup) (HostArgumentOperationRecord, error)
}

// HostArgumentTransactionCoordinator begins one transaction over the complete
// location set. Identity must return a non-empty, stable identifier for the
// coordinator instance; it must not vary between calls during one invocation.
// Adapters must make Identity side-effect-free and safe to call during preflight.
// Begin must establish one consistent snapshot across the entire requested
// location set or fail without exposing a partially usable transaction.
//
// Coordinator implementations must be safe for concurrent Begin/Commit/Close
// calls on independent transactions. They must synchronize access to shared
// Host state; callers do not serialize invocations on the coordinator's behalf.
// A coordinator may use locks, version tokens, native Host transactions, or
// another mechanism, but it must not hold a global lock across VBA execution.
// If Begin returns both a non-nil transaction and an error, the caller closes
// that partial handle exactly once and does not call Rollback. If Begin panics,
// no transaction handle can be transferred; the coordinator must clean up any
// resources acquired before panicking. The caller converts the panic to an error.
type HostArgumentTransactionCoordinator interface {
	Identity() string
	Begin(context.Context, string, []HostArgumentTransactionLocation) (HostArgumentTransaction, error)
}

// HostArgumentTransaction stages values for a predeclared set of locations.
// Commit must publish all staged changes or none, including when multiple
// locations are staged. Implementations must validate the complete snapshot
// before publishing any write; a conflict at one location must not publish
// writes to other locations. A definite optimistic-concurrency conflict should
// wrap ErrHostArgumentTransactionConflict and leave all transaction writes
// unpublished. Other definite Commit errors must also leave storage unchanged.
// An error wrapping ErrHostArgumentCommitOutcomeUnknown signals that publication
// may have happened and must not be retried blindly.
//
// Transaction methods may be called concurrently on distinct transaction
// instances. A single transaction instance is used sequentially by the
// interpreter, but its implementation must not assume exclusive access to the
// coordinator's shared Host state. Adapters for thread-affine Hosts (including
// STA-bound COM objects) are responsible for dispatching every operation,
// including Close, to the owning thread/apartment; a Go mutex does not provide
// thread affinity. The interpreter does not promise that adapter methods run
// on a stable goroutine or OS thread. Once Commit is invoked it is a terminal
// attempt: the caller will not invoke Rollback, even when Commit returns an
// error or panics. Rollback is only for failures before Commit is attempted.
// A successful Rollback must discard every staged scalar value, array value,
// and array metadata update. If Rollback returns an error or panics, the caller
// reports a rollback-failed terminal state: adapter-private staging state and
// resource ownership must be treated as unknown, and Commit must never be
// attempted. The caller does not retry Rollback implicitly; adapters that need
// recovery must own an explicit recovery mechanism. Close must remain
// callable after a failed or panicking Rollback and must release resources
// without publishing staged values or attempting another terminal operation.
// Close releases resources after the terminal operation and must not alter the
// transaction's established outcome. If Close returns an error or panics, the
// same transaction handle remains valid for a later Close retry and must retain
// ownership of every resource not yet released. The interpreter transfers a
// failed Close obligation to EvaluationContext teardown; adapters must not
// invalidate or discard the handle while reporting an unsuccessful Close.
type HostArgumentTransaction interface {
	// Read returns a snapshot whose owned object-reference leases are
	// transferred to the caller. The interpreter releases those leases after
	// it has retained any stage-owned copies, including on validation failure.
	// Adapters returning borrowed Host objects may return ordinary Variants;
	// CloseOwnedObjectReferences is then a no-op for those leaves.
	Read(context.Context, HostArgumentTransactionLocation) (Variant, error)
	Stage(context.Context, HostArgumentTransactionLocation, Variant) error
	Commit(context.Context) error
	Rollback(context.Context) error
	Close() error
}


// HostArgumentArrayTransaction extends a transaction with atomic array value
// and declaration-metadata operations. Implementations must read the value and
// metadata from one snapshot and stage them as one indivisible replacement.
// A location has exactly one storage shape in a transaction: implementations
// must reject Stage when that location has already been staged with StageArray,
// and reject StageArray when it has already been staged with Stage. This avoids
// order-dependent publication when one Host ByRef identity is presented
// through incompatible scalar and array capabilities. Scalar-only transactions
// need not implement this optional capability.
type HostArgumentArrayTransaction interface {
	// ReadArray transfers ownership of the returned Variant's object-reference
	// leases and of ArrayArgumentMetadata.ElementDefault's leases to the caller.
	// Both are released by the interpreter after it has retained stage-owned
	// copies, including when metadata/value validation fails.
	ReadArray(context.Context, HostArgumentTransactionLocation) (Variant, ArrayArgumentMetadata, error)
	StageArray(context.Context, HostArgumentTransactionLocation, Variant, ArrayArgumentMetadata) error
}
