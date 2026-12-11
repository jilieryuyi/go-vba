package govba

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ErrInvalidHostArgumentLocation is returned when an adapter constructs a
// transaction location without a stable, non-empty identity.
var ErrInvalidHostArgumentLocation = errors.New("govba: invalid Host argument transaction location")

// ErrHostArgumentCommitOutcomeUnknown indicates that a Host adapter cannot
// determine whether a Commit operation took effect (for example, a transport
// interruption after the request may have reached the storage engine). Such
// outcomes must not be retried automatically. Adapters should wrap this error
// when they cannot prove that Commit published nothing.
var ErrHostArgumentCommitOutcomeUnknown = runtime.ErrHostArgumentCommitOutcomeUnknown

// ErrHostArgumentTransactionConflict identifies a definitive optimistic-concurrency
// conflict. Adapters should wrap this sentinel when a snapshot is stale; a
// conflict must leave every staged Host location unpublished.
var ErrHostArgumentTransactionConflict = runtime.ErrHostArgumentTransactionConflict

// HostArgumentLocation is an opaque reference to one Host-owned storage
// location. Its identity is scoped to one coordinator and transaction domain.
// The handle is interpreted only by the adapter-owned coordinator; GoVBA does
// not inspect it or treat it as an Office object pointer.
type HostArgumentLocation struct {
	identity string
	handle   any
}

// NewHostArgumentLocation creates a transaction location. identity must be
// stable and unique within the transaction domain for the lifetime of one
// invocation. handle is an adapter-defined opaque token.
func NewHostArgumentLocation(identity string, handle any) (HostArgumentLocation, error) {
	identity = strings.TrimSpace(identity)
	if identity == "" || isNilInterface(handle) {
		return HostArgumentLocation{}, fmt.Errorf("%w: identity and opaque handle are required", ErrInvalidHostArgumentLocation)
	}
	return HostArgumentLocation{identity: identity, handle: handle}, nil
}

// Identity returns the domain-local stable location identity.
func (l HostArgumentLocation) Identity() string { return l.identity }

// Handle returns the adapter-defined opaque token. Callers should pass it only
// to the coordinator that created the location.
func (l HostArgumentLocation) Handle() any { return l.handle }

// HostArgumentTransactionReference is an optional capability implemented by
// a HostArgumentReference. All aliases of one ByRef location must return the
// same coordinator, domain identity, and location identity. The returned
// location must remain valid for the duration of the outermost invocation.
type HostArgumentTransactionReference interface {
	HostArgumentReference
	HostArgumentTransactionDescriptor() (
		coordinator HostArgumentTransactionCoordinator,
		domainIdentity string,
		location HostArgumentLocation,
		err error,
	)
}

// HostArgumentTransactionCoordinator owns one atomicity domain in the Host
// application's storage layer. Identity must be stable for the lifetime of
// the coordinator. Begin must establish a consistent snapshot over exactly
// the supplied locations. If initialization fails after allocating resources, it may return both a
// non-nil transaction handle and an error; GoVBA will call Close exactly once
// on that partial handle and will not call Rollback. If Begin panics, no handle
// can be transferred to GoVBA, so the adapter must release every resource it
// acquired before panicking; GoVBA converts the panic to an invocation error.
type HostArgumentTransactionCoordinator interface {
	Identity() string
	Begin(ctx context.Context, domainIdentity string, locations []HostArgumentLocation) (HostArgumentTransaction, error)
}

// HostArgumentTransactionOperation is the stable identity of one explicitly
// recoverable VBA Host invocation. OperationID must be supplied by the caller
// and reused when retrying or resolving that same logical invocation.
type HostArgumentTransactionOperation struct {
	OperationID HostArgumentTransactionOperationID
	Fingerprint string
	OperationKind string
	ModuleName string
	ProcedureName string
	Metadata []byte
}

// HostArgumentOperationCoordinator is an optional extension implemented by
// adapters that durably reserve a logical invocation before returning its
// transaction snapshot and also implement HostArgumentTransactionRecovery for
// restart-time resolution. Reusing an OperationID with a different fingerprint
// must return ErrHostArgumentTransactionFingerprintMismatch. An already
// reserved/in-progress/completed operation must return
// ErrHostArgumentTransactionOperationAlreadyReserved; the caller must resolve
// that operation and must not execute the VBA procedure a second time.
type HostArgumentOperationCoordinator interface {
	HostArgumentTransactionRecovery
	BeginOperation(ctx context.Context, domainIdentity string, operation HostArgumentTransactionOperation, locations []HostArgumentLocation) (HostArgumentTransaction, error)
}

// HostArgumentTransaction stages updates to a declared set of Host locations.
// Read must provide snapshot isolation plus read-your-writes. Stage must reject
// locations not included in Begin. A location may be staged in exactly one
// shape per transaction: Stage and HostArgumentArrayTransaction.StageArray
// cannot both target the same location, regardless of call order. GoVBA's
// public adapter enforces this rule and rejects the second, conflicting shape.
// The value passed to Stage is a borrowed callback-scoped snapshot. The
// public adapter gives the callback an independent native-object lease and
// releases that snapshot after Stage returns, including when Stage returns an
// error or panics. A transaction that retains staged data after the callback
// returns must acquire and own its own native object references before
// returning; it must release those references on Rollback or Close, including
// through retryable cleanup after a failed release. It must not retain the
// borrowed Value or assume the callback-scoped lease transfers to it.
// A Commit error that does not wrap
// ErrHostArgumentCommitOutcomeUnknown is a definitive failure and must leave
// storage unchanged. If the adapter cannot determine whether publication
// occurred (for example, a transport interruption after dispatch), it must
// wrap ErrHostArgumentCommitOutcomeUnknown. GoVBA treats every Commit attempt
// as terminal and never retries or automatically rolls it back.
// Rollback discards staged changes before Commit. Close releases resources
// after a terminal operation and must not change the established outcome.
// When an idempotent Begin response is rejected by GoVBA, a Close error keeps
// the handle attached to HostArgumentTransactionRejectedCleanupError; in that
// case Close must leave unreleased resources owned by the handle and permit a
// later Close retry. A Close implementation that cannot provide this guarantee
// must not return a partially initialized handle from idempotent Begin.
// HostArgumentTransaction callbacks are synchronous and must not re-enter
// operations on the same transaction adapter. GoVBA serializes operations;
// the callback context carries an adapter-scoped marker so recursive calls
// that propagate that context fail with ErrHostArgumentTransactionReentrant
// instead of blocking on the operation gate. Implementations should pass the
// supplied context through their internal calls and must not retain it for
// later adapter operations.
// Object-reference lease callbacks invoked while GoVBA is cloning or
// releasing transaction snapshots execute synchronously inside the current
// transaction operation. Their Close/Release implementations must not call
// back into the same transaction adapter, with or without the callback
// Context: release callbacks do not receive that Context and therefore cannot
// be detected by the adapter's context marker. A release callback must return
// an error rather than synchronously waiting for a transaction operation.
// Failed releases remain owned by GoVBA's cleanup ledger and are retried by
// transaction cleanup; implementations must not assume a failed release
// transfers or destroys the lease.
type HostArgumentTransaction interface {
	Read(ctx context.Context, location HostArgumentLocation) (Value, error)
	Stage(ctx context.Context, location HostArgumentLocation, value Value) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
	Close() error
}


// HostArgumentArrayTransaction is an optional extension implemented by a
// transaction returned from Begin when the declared location set includes
// Host-owned arrays. ReadArray returns the array value and declaration
// metadata from one snapshot; the public GoVBA adapter validates that the
// returned value conforms to the returned metadata before exposing either.
// StageArray stages both as one indivisible replacement; the public adapter
// validates the value/metadata pair before invoking the Host callback. The
// value and metadata passed to StageArray are borrowed for the duration of the
// callback only. A transaction that keeps staged data after returning must
// retain any native object references using its own Host-side ownership
// mechanism before it returns; it must not assume the callback arguments carry
// an independently owned native-reference lease. The transaction remains
// responsible for releasing any such retained references on Rollback or
// Close, including retryable cleanup after a failed release. Commit publishes
// scalar and array stages together or none.
type HostArgumentArrayTransaction interface {
	ReadArray(ctx context.Context, location HostArgumentLocation) (value Value, metadata HostArrayArgumentMetadata, err error)
	StageArray(ctx context.Context, location HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error
}
