package govba

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ErrHostArgumentInvocationReentrant is returned when a Host adapter callback
// attempts to recursively invoke the same Session's Host ByRef entry point.
// A Session is single-execution-context state and does not support re-entrant
// Host procedure invocation.
var ErrHostArgumentInvocationReentrant = interpreter.ErrHostArgumentInvocationReentrant

// ErrHostArgumentTransactionReentrant reports a transaction callback that
// recursively invokes another operation on the same adapter. Such callbacks
// would otherwise wait forever on the operation gate they already hold.
var ErrHostArgumentTransactionReentrant = errors.New("Host argument transaction callback re-entered its adapter")

type hostArgumentTransactionContextKey struct{}

func (t *publicHostArgumentTransactionAdapter) callbackContext(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, hostArgumentTransactionContextKey{}, t)
}

// ErrEvaluationContextCloseReentrant reports a recursive Close call made
// from a resource-cleanup callback while the same context is already closing.
var ErrEvaluationContextCloseReentrant = interpreter.ErrEvaluationContextCloseReentrant

// HostArgumentReference exposes a host-owned value to a VBA ByRef parameter.
// Read and Write must address the same logical storage location.
type HostArgumentReference interface {
	Read() (Value, error)
	Write(Value) error
}

// HostArgumentReferenceIdentity optionally identifies aliases of one host
// storage location. Equal non-empty identities require interchangeable
// Read/Write semantics and must remain stable for the duration of a call.
type HostArgumentReferenceIdentity interface {
	ArgumentReferenceIdentity() string
}

// HostArgumentLease optionally protects a host location for the complete
// ByRef invocation, including read, VBA execution, write-back and compensation.
// A successful acquisition must return a non-nil release function. If
// acquisition panics, the adapter must ensure that the currently attempted
// acquisition did not leave an unreported lease held; the runtime can only
// release leases for which an acquisition returned a cleanup function. The
// release function must be retry-safe: nil means the lease is fully released;
// a non-nil error must guarantee that the lease remains held and that calling
// the same function again is safe. If the adapter cannot determine whether
// release took effect, it must not expose that ambiguous operation through
// this capability.
type HostArgumentLease interface {
	AcquireArgumentLease() (func() error, error)
}

// HostArgumentRecoveryLease optionally pins Host storage beyond one invocation
// when a failed ByRef compensation must be retried later. The returned release
// callback must be retry-safe: nil means fully released; a non-nil error means
// the lease remains held and the same callback may be retried. If acquisition
// returns both a non-nil callback and an error, the callback transfers cleanup
// responsibility for any partially acquired lease to GoVBA. GoVBA will invoke
// that callback before attempting a fresh acquisition; it will not perform
// Host writes while only a partial lease is held. Adapters must make the
// callback safe to retry. If acquisition panics,
// the adapter must clean up any resource not represented by a returned callback.
// This capability is independent of HostArgumentLease, which ends when the
// invocation returns.
type HostArgumentRecoveryLease interface {
	AcquireArgumentRecoveryLease() (func() error, error)
}

// HostArgumentTransactionIdentity identifies the concrete lock/version domain
// shared by lease and versioned-reference wrappers for one logical location.
type HostArgumentTransactionIdentity interface {
	HostArgumentTransactionIdentity() string
}

// VersionedHostArgumentReference adds optimistic concurrency to a scalar
// host-owned ByRef location. CompareAndWrite must be failure-atomic: any
// non-nil error guarantees that this call did not modify the location.
type VersionedHostArgumentReference interface {
	HostArgumentReference
	ReadWithVersion() (Value, string, error)
	CompareAndWrite(expectedVersion string, value Value) (newVersion string, err error)
}

// HostProcedureArgument supplies one argument to
// Session.InvokePublicProcedureWithHostArguments. Reference is required for a
// non-Missing ByRef parameter.
// HostArgumentRollbackError identifies one Host argument whose restoration failed.
type HostArgumentRollbackError = interpreter.HostArgumentRollbackError

// HostArgumentWriteError reports a Host write-back failure and all failed
// compensating restorations. StorageMayBeInconsistent is true when rollback
// could not restore every affected location.
type HostArgumentWriteError = interpreter.HostArgumentWriteError

// HostArgumentLeaseReleaseError reports a lease cleanup failure and whether
// Host writes had completed before release was attempted.
type HostArgumentLeaseReleaseError = interpreter.HostArgumentLeaseReleaseError

// HostArgumentInvocationPanicError preserves a Host invocation panic when
// releasing acquired leases also fails.
type HostArgumentInvocationPanicError = interpreter.HostArgumentInvocationPanicError

// HostArgumentAdapterPanicError identifies a panic raised by a Host adapter
// during transactional write-back.
type HostArgumentAdapterPanicError = interpreter.HostArgumentAdapterPanicError

// HostArgumentCapabilityPanicError preserves a panic raised by an optional
// Host identity or transaction-identity callback.
type HostArgumentCapabilityPanicError = interpreter.HostArgumentCapabilityPanicError

// HostArgumentLeaseAcquireError reports a lease acquisition failure and
// cleanup failures for leases acquired earlier in the same attempt.
type HostArgumentLeaseAcquireError = interpreter.HostArgumentLeaseAcquireError

// HostArgumentLeaseAcquirePanicError preserves a panic raised during lease
// acquisition together with cleanup failures.
type HostArgumentLeaseAcquirePanicError = interpreter.HostArgumentLeaseAcquirePanicError

type HostProcedureArgument struct {
	Name      string
	Value     Value
	Reference HostArgumentReference
}

type publicHostArgumentReference struct {
	reference HostArgumentReference
}

func (r *publicHostArgumentReference) Read() (runtime.Variant, error) {
	value, err := r.reference.Read()
	if err != nil {
		return runtime.Variant{}, wrapPublicHostCallbackError("Read", err)
	}
	return value.inner.Clone(), nil
}

func (r *publicHostArgumentReference) Write(value runtime.Variant) error {
	return wrapPublicHostCallbackError("Write", r.reference.Write(Value{inner: value.Clone()}))
}

type publicHostArgumentIdentityAdapter struct {
	runtime.ArgumentReference
	identity HostArgumentReferenceIdentity
}

func (r *publicHostArgumentIdentityAdapter) ArgumentReferenceIdentity() string {
	return r.identity.ArgumentReferenceIdentity()
}

type publicHostArgumentTransactionIdentityAdapter struct {
	runtime.ArgumentReference
	identity HostArgumentTransactionIdentity
}

func (r *publicHostArgumentTransactionIdentityAdapter) HostArgumentTransactionIdentity() string {
	return r.identity.HostArgumentTransactionIdentity()
}

type publicHostArgumentTransactionReferenceAdapter struct {
	runtime.ArgumentReference
	reference     HostArgumentTransactionReference
	once          sync.Once
	descriptor    runtime.HostArgumentTransactionDescriptor
	descriptorErr error
}

// runtimeHostArgumentTransactionReferenceWithIdentity is the complete
// base method set that must survive composition of optional transaction
// capabilities. Embedding runtime.ArgumentReference here would hide the
// descriptor and canonical identity methods of the wrapped adapter.
type runtimeHostArgumentTransactionReferenceWithIdentity interface {
	runtime.ArgumentReference
	runtime.HostArgumentTransactionReference
	runtime.ArgumentReferenceIdentity
}

type publicHostArgumentTransactionLeaseAdapter struct {
	runtimeHostArgumentTransactionReferenceWithIdentity
	lease HostArgumentLease
}

func (r *publicHostArgumentTransactionLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type publicHostArgumentTransactionVersionedAdapter struct {
	runtimeHostArgumentTransactionReferenceWithIdentity
	versioned VersionedHostArgumentReference
}

func (r *publicHostArgumentTransactionVersionedAdapter) ReadWithVersion() (runtime.Variant, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil {
		return runtime.Variant{}, version, wrapPublicHostCallbackError("ReadWithVersion", err)
	}
	return value.inner.Clone(), version, nil
}

func (r *publicHostArgumentTransactionVersionedAdapter) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	version, err := r.versioned.CompareAndWrite(expected, Value{inner: value.Clone()})
	return version, wrapPublicHostCallbackError("CompareAndWrite", err)
}

type publicHostArgumentTransactionAllCapabilitiesAdapter struct {
	runtimeHostArgumentTransactionReferenceWithIdentity
	lease HostArgumentLease
	versioned VersionedHostArgumentReference
	identity HostArgumentTransactionIdentity
}
func (r *publicHostArgumentTransactionAllCapabilitiesAdapter) AcquireArgumentLease() (func() error, error) { return r.lease.AcquireArgumentLease() }
func (r *publicHostArgumentTransactionAllCapabilitiesAdapter) ReadWithVersion() (runtime.Variant, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return runtime.Variant{}, version, wrapPublicHostCallbackError("ReadWithVersion", err) }
	return value.inner.Clone(), version, nil
}
func (r *publicHostArgumentTransactionAllCapabilitiesAdapter) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	version, err := r.versioned.CompareAndWrite(expected, Value{inner: value.Clone()})
	return version, wrapPublicHostCallbackError("CompareAndWrite", err)
}
func (r *publicHostArgumentTransactionAllCapabilitiesAdapter) HostArgumentTransactionIdentity() string { return r.identity.HostArgumentTransactionIdentity() }

type publicHostArgumentDescriptorIdentityAdapter struct {
	runtimeHostArgumentTransactionReferenceWithIdentity
	identity HostArgumentTransactionIdentity
}

func (r *publicHostArgumentDescriptorIdentityAdapter) HostArgumentTransactionIdentity() string {
	return r.identity.HostArgumentTransactionIdentity()
}

type publicHostCallbackError struct {
	message string
	cause error
}

func (e *publicHostCallbackError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if errors.Is(e.cause, ErrHostArgumentCommitOutcomeUnknown) && !strings.Contains(e.message, "outcome is unknown") {
		return e.message + "; commit outcome is unknown"
	}
	return e.message
}

func (e *publicHostCallbackError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func safePublicHostErrorMessage(err error) (message string) {
	if isNilInterface(err) {
		return "<nil>"
	}
	defer func() {
		if recover() != nil {
			message = "Host callback error formatter panicked"
		}
	}()
	return err.Error()
}

func safePublicHostPanicMessage(value any) (message string) {
	defer func() {
		if recover() != nil {
			message = "Host callback panic value formatter panicked"
		}
	}()
	// fmt recovers panics raised by String methods internally and emits a
	// diagnostic (%!v(PANIC=...)) instead of propagating the panic to this
	// function. Never expose that formatter-controlled diagnostic.
	if stringer, ok := value.(fmt.Stringer); ok {
		return stringer.String()
	}
	formatted := fmt.Sprint(value)
	if strings.Contains(formatted, "%!v(PANIC=") || strings.Contains(formatted, "%!s(PANIC=") {
		return "Host callback panic value formatter panicked"
	}
	return formatted
}

func wrapPublicHostCallbackError(name string, err error) error {
	if isNilInterface(err) {
		return nil
	}
	return &publicHostCallbackError{
		message: "Host " + name + " callback failed: " + safePublicHostErrorMessage(err),
		cause: err,
	}
}

func (r *publicHostArgumentTransactionReferenceAdapter) snapshotDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	r.once.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				r.descriptor = runtime.HostArgumentTransactionDescriptor{}
				r.descriptorErr = fmt.Errorf("%w: adapter descriptor callback panicked: %s", ErrInvalidHostArgumentTransaction, safePublicHostPanicMessage(recovered))
			}
		}()
		coordinator, domain, location, err := r.reference.HostArgumentTransactionDescriptor()
		if err != nil {
			r.descriptorErr = &publicHostCallbackError{
				message: safePublicHostErrorMessage(err),
				cause: err,
			}
			return
		}
		if isNilInterface(coordinator) {
			r.descriptorErr = fmt.Errorf("%w: nil coordinator", ErrInvalidHostArgumentTransaction)
			return
		}
		domain = strings.TrimSpace(domain)
		identity := strings.TrimSpace(location.Identity())
		if domain == "" || identity == "" || isNilInterface(location.Handle()) {
			r.descriptorErr = fmt.Errorf("%w: transaction domain, location identity, and opaque handle are required", ErrInvalidHostArgumentTransaction)
			return
		}
		coordinatorID := strings.TrimSpace(coordinator.Identity())
		if coordinatorID == "" {
			r.descriptorErr = fmt.Errorf("%w: coordinator identity is empty", ErrInvalidHostArgumentTransaction)
			return
		}
		r.descriptor = runtime.HostArgumentTransactionDescriptor{
			Coordinator: &publicHostArgumentTransactionCoordinatorAdapter{coordinator: coordinator, identity: coordinatorID},
			CoordinatorID: coordinatorID,
			DomainIdentity: domain,
			Location: runtime.HostArgumentTransactionLocation{Identity: identity, Handle: location.Handle()},
		}
	})
	return r.descriptor, r.descriptorErr
}

// ArgumentReferenceIdentity reuses the transaction location identity so the
// invocation alias registry and transaction location set share one canonical key.
func (r *publicHostArgumentTransactionReferenceAdapter) ArgumentReferenceIdentity() string {
	descriptor, err := r.snapshotDescriptor()
	if err != nil {
		return ""
	}
	return descriptor.Location.Identity
}

func (r *publicHostArgumentTransactionReferenceAdapter) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return r.snapshotDescriptor()
}

type publicHostArgumentTransactionCoordinatorAdapter struct {
	coordinator HostArgumentTransactionCoordinator
	identity    string
}

var _ runtime.HostArgumentOperationRecoveryCoordinator = (*publicHostArgumentTransactionCoordinatorAdapter)(nil)

// Identity returns the value sampled during descriptor preflight. Calling the
// public callback again here would violate the once-per-invocation snapshot
// contract and could observe a different identity or panic after validation.
func (c *publicHostArgumentTransactionCoordinatorAdapter) Identity() string {
	return c.identity
}

// LookupOperation bridges the Runtime's read-only status query to the
// public adapter recovery contract. It never reserves or begins an operation.
func (c *publicHostArgumentTransactionCoordinatorAdapter) LookupOperation(
	ctx context.Context,
	lookup runtime.HostArgumentOperationLookup,
) (runtime.HostArgumentOperationRecord, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return runtime.HostArgumentOperationRecord{}, err
	}
	if err := ValidateHostArgumentTransactionRecoveryRequest(
		lookup.Domain,
		HostArgumentTransactionOperationID(lookup.OperationID),
		lookup.Fingerprint,
	); err != nil {
		return runtime.HostArgumentOperationRecord{}, err
	}
	statusLookup, ok := c.coordinator.(HostArgumentTransactionStatusLookup)
	if !ok {
		return runtime.HostArgumentOperationRecord{}, fmt.Errorf(
			"%w: coordinator does not support read-only operation status lookup",
			ErrInvalidHostArgumentTransaction,
		)
	}
	resolution, err := callHostArgumentTransactionStatusLookup(
		ctx, statusLookup, lookup.Domain,
		HostArgumentTransactionOperationID(lookup.OperationID),
		lookup.Fingerprint,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrHostArgumentTransactionOperationNotFound):
			return runtime.HostArgumentOperationRecord{}, fmt.Errorf("%w: %w", runtime.ErrHostArgumentOperationNotFound, err)
		case errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch):
			return runtime.HostArgumentOperationRecord{}, fmt.Errorf("%w: %w", runtime.ErrHostArgumentOperationFingerprintMismatch, err)
		default:
			return runtime.HostArgumentOperationRecord{}, err
		}
	}
	if err := validateHostArgumentTransactionResolution(
		lookup.Domain,
		HostArgumentTransactionOperationID(lookup.OperationID),
		lookup.Fingerprint,
		resolution,
	); err != nil {
		return runtime.HostArgumentOperationRecord{}, err
	}
	var status runtime.HostArgumentOperationStatus
	switch resolution.State {
	case HostArgumentTransactionResolutionPrepared:
		status = runtime.HostArgumentOperationStatusReserved
	case HostArgumentTransactionResolutionCommitDecided:
		status = runtime.HostArgumentOperationStatusCommitDecided
	case HostArgumentTransactionResolutionCommitted:
		status = runtime.HostArgumentOperationStatusCompleted
	case HostArgumentTransactionResolutionAborted:
		status = runtime.HostArgumentOperationStatusAborted
	case HostArgumentTransactionResolutionUnknown:
		status = runtime.HostArgumentOperationStatusUnknown
	default:
		return runtime.HostArgumentOperationRecord{}, fmt.Errorf(
			"%w: unsupported recovery state %q",
			ErrInvalidHostArgumentTransactionState,
			resolution.State,
		)
	}
	return runtime.HostArgumentOperationRecord{
		OperationID: lookup.OperationID,
		Fingerprint: resolution.Fingerprint,
		Status: status,
	}, nil
}

func (c *publicHostArgumentTransactionCoordinatorAdapter) BeginOperation(
	ctx context.Context,
	domain string,
	operation runtime.HostArgumentTransactionOperation,
	locations []runtime.HostArgumentTransactionLocation,
) (runtime.HostArgumentTransaction, error) {
	coordinator, ok := c.coordinator.(HostArgumentOperationCoordinator)
	if !ok {
		return nil, fmt.Errorf("%w: coordinator does not support recoverable invocation operations", ErrInvalidHostArgumentTransaction)
	}
	publicLocations := make([]HostArgumentLocation, len(locations))
	for i, location := range locations {
		converted, err := NewHostArgumentLocation(location.Identity, location.Handle)
		if err != nil {
			return nil, err
		}
		publicLocations[i] = converted
	}
	publicOperation := HostArgumentTransactionOperation{
		OperationID: HostArgumentTransactionOperationID(operation.OperationID),
		Fingerprint: operation.Fingerprint,
		OperationKind: operation.OperationKind,
		ModuleName: operation.ModuleName,
		ProcedureName: operation.ProcedureName,
		Metadata: append([]byte(nil), operation.Metadata...),
	}
	transaction, err := callPublicHostTransactionResult("BeginOperation", func() (HostArgumentTransaction, error) {
		return coordinator.BeginOperation(ctx, domain, publicOperation, publicLocations)
	}, nil)
	if isNilInterface(transaction) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: recoverable coordinator returned a nil transaction", ErrInvalidHostArgumentTransaction)
	}
	adapted := &publicHostArgumentTransactionAdapter{transaction: transaction}
	if err != nil {
		return adapted, err
	}
	return adapted, nil
}

func (c *publicHostArgumentTransactionCoordinatorAdapter) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	publicLocations := make([]HostArgumentLocation, len(locations))
	for i, location := range locations {
		converted, err := NewHostArgumentLocation(location.Identity, location.Handle)
		if err != nil {
			return nil, err
		}
		publicLocations[i] = converted
	}
	transaction, err := callPublicHostTransactionResult("Begin", func() (HostArgumentTransaction, error) {
		return c.coordinator.Begin(ctx, domain, publicLocations)
	}, nil)
	if isNilInterface(transaction) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: coordinator returned a nil transaction", ErrInvalidHostArgumentTransaction)
	}
	// Preserve a partially initialized transaction handle alongside Begin's
	// error. The interpreter owns cleanup and will Close this handle once,
	// without issuing Rollback for an unsuccessful Begin.
	adapted := &publicHostArgumentTransactionAdapter{transaction: transaction}
	if err != nil {
		return adapted, err
	}
	return adapted, nil
}

type publicHostArgumentTransactionAdapter struct {
	transaction HostArgumentTransaction
	mu sync.Mutex
	operationMu chan struct{}
	commitAttempted bool
	commitSucceeded bool
	commitOutcomeUnknown bool
	rollbackAttempted bool
	rollbackSucceeded bool
	// stagedShapes records the first write shape for each canonical location.
	// A failed Stage attempt remains reserved: callers must terminate the
	// transaction rather than retry the same location through another API.
	stagedShapes map[string]bool // true = array, false = scalar
	// pendingStageCleanup keeps callback snapshots whose native Release failed.
	// Close retries these leases without losing successful sibling releases.
	pendingStageCleanup []runtime.Variant
	// pendingDependentStageCleanup contains snapshots acquired before a later
	// clone attempt whose rollback must complete first (reverse acquisition order).
	pendingDependentStageCleanup []runtime.Variant
	pendingCloneCleanup []*runtime.PendingObjectReferenceCleanup
	// Dependency tokens mirror the three cleanup queues. A Clone Rollback
	// token is registered as a dependent of the earlier Stage snapshot token,
	// preventing that snapshot from completing before rollback succeeds.
	cleanupDependencies *interpreter.CleanupDependencyRegistry
	pendingCloneCleanupTokens []*interpreter.CleanupDependencyToken
	pendingStageCleanupTokens []*interpreter.CleanupDependencyToken
	pendingDependentStageCleanupTokens []*interpreter.CleanupDependencyToken
	cleanupDependencyErr error
	// Lifecycle state is guarded by mu. Once Close is requested, no new
	// transaction operation may enter, even when cleanup or the underlying
	// Host Close callback needs a retry.
	lifecycleCond *sync.Cond
	activeOperations int
	closeRequested bool
	closeInProgress bool
	// hostCloseComplete records that the underlying transaction accepted Close.
	// Adapter-owned cleanup may still be registered reentrantly by that callback,
	// in which case a later Close retries cleanup without calling Host Close twice.
	hostCloseComplete bool
	closed bool
}

func (t *publicHostArgumentTransactionAdapter) operationStateErrorLocked(name string) error {
	if t.commitSucceeded || t.commitOutcomeUnknown || t.rollbackSucceeded {
		return fmt.Errorf("%w: transaction adapter cannot %s after a terminal transaction outcome", ErrInvalidHostArgumentTransaction, name)
	}
	if t.commitAttempted {
		return fmt.Errorf("%w: transaction adapter cannot %s after a Commit attempt", ErrInvalidHostArgumentTransaction, name)
	}
	if t.rollbackAttempted && name != "Rollback" {
		return fmt.Errorf("%w: transaction adapter cannot %s after a Rollback attempt", ErrInvalidHostArgumentTransaction, name)
	}
	return nil
}

func (t *publicHostArgumentTransactionAdapter) beginOperation(ctx context.Context, name string) error {
	if ctx != nil && ctx.Value(hostArgumentTransactionContextKey{}) == t {
		return fmt.Errorf("%w: %s", ErrHostArgumentTransactionReentrant, name)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	t.mu.Lock()
	if t.closeRequested || t.closeInProgress || t.closed {
		t.mu.Unlock()
		return fmt.Errorf("%w: transaction adapter cannot %s after Close has been requested", ErrInvalidHostArgumentTransaction, name)
	}
	if err := t.operationStateErrorLocked(name); err != nil {
		t.mu.Unlock()
		return err
	}
	if t.operationMu == nil {
		t.operationMu = make(chan struct{}, 1)
		t.operationMu <- struct{}{}
	}
	gate := t.operationMu
	t.activeOperations++
	t.mu.Unlock()

	// Waiting for another operation is context-aware: a canceled invocation
	// must not remain queued behind a slow Host callback indefinitely.
	select {
	case <-ctx.Done():
		t.finishCanceledOperation()
		return ctx.Err()
	case <-gate:
	}
	if err := ctx.Err(); err != nil {
		gate <- struct{}{}
		t.finishCanceledOperation()
		return err
	}

	// Recheck terminal state after acquiring the gate because another
	// admitted operation may have finalized the transaction while we waited.
	t.mu.Lock()
	if err := t.operationStateErrorLocked(name); err != nil {
		t.activeOperations--
		if t.activeOperations == 0 && t.lifecycleCond != nil {
			t.lifecycleCond.Broadcast()
		}
		t.mu.Unlock()
		gate <- struct{}{}
		return err
	}
	t.mu.Unlock()
	return nil
}

func (t *publicHostArgumentTransactionAdapter) finishCanceledOperation() {
	t.mu.Lock()
	t.activeOperations--
	if t.activeOperations == 0 && t.lifecycleCond != nil {
		t.lifecycleCond.Broadcast()
	}
	t.mu.Unlock()
}

func (t *publicHostArgumentTransactionAdapter) endOperation() {
	t.mu.Lock()
	gate := t.operationMu
	t.mu.Unlock()
	gate <- struct{}{}
	t.finishCanceledOperation()
}

func (t *publicHostArgumentTransactionAdapter) claimStageShape(identity string, array bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stagedShapes == nil {
		t.stagedShapes = make(map[string]bool)
	}
	if previous, exists := t.stagedShapes[identity]; exists {
		if previous != array {
			return fmt.Errorf("%w: Host transaction location %q cannot be staged as both scalar and array", ErrInvalidHostArgumentTransaction, identity)
		}
		return nil
	}
	t.stagedShapes[identity] = array
	return nil
}

func (t *publicHostArgumentTransactionAdapter) Read(ctx context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	if err := t.beginOperation(ctx, "Read"); err != nil {
		return runtime.Variant{}, err
	}
	defer t.endOperation()
	value, err := callPublicHostTransactionResult("Read", func() (Value, error) {
		return t.transaction.Read(t.callbackContext(ctx), HostArgumentLocation{identity: location.Identity, handle: location.Handle})
	}, Value{})
	if err != nil {
		return runtime.Variant{}, err
	}
	// The Host transaction owns the value it returned. The interpreter must
	// receive an independent native-object lease rather than a semantic Clone,
	// which intentionally strips native ownership metadata.
	owned, cloneErr := runtime.CloneOwnedObjectReferences(value.inner)
	if cloneErr != nil {
		_, retainErr := t.retainPendingCloneCleanup(cloneErr)
		return runtime.Variant{}, errors.Join(fmt.Errorf("clone Host scalar read ownership: %w", cloneErr), retainErr)
	}
	return owned, nil
}

func (t *publicHostArgumentTransactionAdapter) Stage(ctx context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	if err := t.beginOperation(ctx, "Stage"); err != nil {
		return err
	}
	defer t.endOperation()
	if err := t.claimStageShape(location.Identity, false); err != nil {
		return err
	}
	// Stage receives a callback-scoped snapshot with an independent native
	// object lease. A semantic Variant.Clone would strip that lease. A Host
	// retaining the value after this callback must acquire its own lease.
	staged, cloneErr := runtime.CloneOwnedObjectReferences(value)
	if cloneErr != nil {
		_, retainErr := t.retainPendingCloneCleanup(cloneErr)
		return errors.Join(fmt.Errorf("clone Host scalar stage snapshot ownership: %w", cloneErr), retainErr)
	}
	stageErr := callPublicHostTransactionCallback("Stage", func() error {
		return t.transaction.Stage(t.callbackContext(ctx), HostArgumentLocation{identity: location.Identity, handle: location.Handle}, Value{inner: staged})
	})
	if closeErr := closeHostStageSnapshot(staged); closeErr != nil {
		retainErr := t.retainPendingStageCleanup(staged)
		return errors.Join(stageErr, fmt.Errorf("release Host scalar stage callback snapshot: %w", closeErr), retainErr)
	}
	return stageErr
}

func (t *publicHostArgumentTransactionAdapter) ReadArray(ctx context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, runtime.ArrayArgumentMetadata, error) {
	if err := t.beginOperation(ctx, "ReadArray"); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err
	}
	defer t.endOperation()
	arrayTransaction, ok := t.transaction.(HostArgumentArrayTransaction)
	if !ok { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("%w: transaction does not implement HostArgumentArrayTransaction", ErrInvalidHostArgumentTransaction) }
	var value Value
	var metadata HostArrayArgumentMetadata
	err := callPublicHostTransactionCallback("ReadArray", func() error {
		var callbackErr error
		value, metadata, callbackErr = arrayTransaction.ReadArray(t.callbackContext(ctx), HostArgumentLocation{identity: location.Identity, handle: location.Handle})
		return callbackErr
	})
	if err != nil { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err }
	converted := metadata.toRuntime()
	if err := converted.Validate(); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("%w: Host transaction returned invalid array metadata: %v", ErrInvalidHostArgumentTransaction, err)
	}
	if err := converted.ValidateValue(value.inner); err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("%w: Host transaction returned an array value inconsistent with its metadata: %v", ErrInvalidHostArgumentTransaction, err)
	}
	// The Host transaction owns its returned value. The interpreter must
	// receive an independent object-reference tree: Variant.Clone intentionally
	// drops native object leases, while CloneOwnedObjectReferences retains
	// native owners and preserves ordinary Host object identity.
	// Clone the value and metadata default as one ownership graph. If the
	// same native wrapper occurs in both roots (or multiple times within the
	// array), the returned views share one lease and one idempotent close state.
	// The returned array and metadata default are independent ownership roots.
	// Callers may close them separately, unlike StageArray's shared callback lease.
	owned, cloneErr := runtime.CloneOwnedObjectReferences(value.inner)
	if cloneErr != nil {
		_, retainErr := t.retainPendingCloneCleanup(cloneErr)
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, errors.Join(fmt.Errorf("clone Host array snapshot ownership: %w", cloneErr), retainErr)
	}
	ownedDefault, defaultCloneErr := runtime.CloneOwnedObjectReferences(metadata.ElementDefault.inner)
	if defaultCloneErr != nil {
		// The metadata-default clone was acquired after the array snapshot.
		// Its partial rollback must finish before the earlier snapshot can be
		// released, so retain the snapshot in the dependent-stage queue.
		prerequisite, retainErr := t.retainPendingCloneCleanup(defaultCloneErr)
		cleanupErr := closeHostStageSnapshot(owned)
		if cleanupErr != nil {
			dependentErr := t.retainPendingDependentStageCleanup(owned, prerequisite)
			cleanupErr = errors.Join(cleanupErr, dependentErr)
		}
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, errors.Join(fmt.Errorf("clone Host array metadata-default ownership: %w", defaultCloneErr), cleanupErr, retainErr)
	}
	resultMetadata := converted.Clone()
	resultMetadata.ElementDefault = ownedDefault
	return owned, resultMetadata, nil
}

func (t *publicHostArgumentTransactionAdapter) StageArray(ctx context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) error {
	if err := t.beginOperation(ctx, "StageArray"); err != nil {
		return err
	}
	defer t.endOperation()
	arrayTransaction, ok := t.transaction.(HostArgumentArrayTransaction)
	if !ok { return fmt.Errorf("%w: transaction does not implement HostArgumentArrayTransaction", ErrInvalidHostArgumentTransaction) }
	converted := metadata.Clone()
	// A UDT element default is an authoritative declaration descriptor.
	if converted.ElementTypeIdentity == "" && converted.ElementDefault.Kind() == runtime.UserDefinedKind {
		if identity, identityErr := converted.ElementDefault.UserDefinedTypeIdentity(); identityErr == nil { converted.ElementTypeIdentity = identity }
	}
	if err := converted.Validate(); err != nil {
		return fmt.Errorf("%w: staged Host array metadata is invalid: %v", ErrInvalidHostArgumentTransaction, err)
	}
	if err := converted.ValidateValue(value); err != nil {
		return fmt.Errorf("%w: staged Host array value is inconsistent with its metadata: %v", ErrInvalidHostArgumentTransaction, err)
	}
	if err := t.claimStageShape(location.Identity, true); err != nil {
		return err
	}

	// The Host callback receives an isolated, independently retained snapshot.
	// Its lifetime is deliberately limited to this synchronous callback: a
	// transaction that keeps the staged value must acquire its own references
	// before returning. This keeps native wrappers alive during callback
	// execution without transferring the interpreter's ownership to the Host.
	// Clone the staged array and declaration default as one ownership
	// graph. Repeated source leaves that already share one ownership close
	// state share a lease; distinct reference edges to the same native object
	// each acquire their own lease. Metadata-only defaults remain alive too.
	staged, stagedDefault, cloneErr := runtime.CloneOwnedObjectReferencesWithSharedReferences(value, converted.ElementDefault)
	if cloneErr != nil {
		_, retainErr := t.retainPendingCloneCleanup(cloneErr)
		return errors.Join(fmt.Errorf("clone Host array stage and metadata ownership: %w", cloneErr), retainErr)
	}
	hostMetadata := hostArrayMetadataFromRuntimeWithDefault(converted, Value{inner: stagedDefault})
	stageErr := callPublicHostTransactionCallback("StageArray", func() error {
		return arrayTransaction.StageArray(t.callbackContext(ctx), HostArgumentLocation{identity: location.Identity, handle: location.Handle}, Value{inner: staged}, hostMetadata)
	})

	// Both callback arguments may alias the same native lease. Keep them in
	// one cleanup root so a failed Release is attempted only once per cleanup
	// pass and remains retryable without double-releasing shared leaves.
	combinedSnapshot := runtime.CombineOwnedObjectReferenceTrees(staged, stagedDefault)
	closeErr := closeHostStageSnapshot(combinedSnapshot)
	if closeErr != nil {
		retainErr := t.retainPendingStageCleanup(combinedSnapshot)
		closeErr = errors.Join(fmt.Errorf("release Host array stage callback snapshot: %w", closeErr), retainErr)
	}
	return errors.Join(stageErr, closeErr)
}

func callPublicHostTransactionResult[T any](name string, callback func() (T, error), zero T) (value T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			value = zero
			var cause error
			if hostErr, ok := recovered.(error); ok {
				cause = hostErr
			}
			// A Commit panic cannot establish whether publication occurred.
			// Preserve that uncertainty explicitly so callers never treat it
			// as a definitive, safely retryable failure.
			if name == "Commit" {
				cause = errors.Join(ErrHostArgumentCommitOutcomeUnknown, cause)
			}
			message := "Host transaction " + name + " panicked: " + safePublicHostPanicMessage(recovered)
			err = &publicHostCallbackError{message: message, cause: cause}
		}
	}()
	if callback == nil {
		return zero, fmt.Errorf("%w: nil Host transaction %s callback", ErrInvalidHostArgumentTransaction, name)
	}
	value, callbackErr := callback()
	if callbackErr != nil {
		return value, &publicHostCallbackError{
			message: "Host transaction " + name + " callback failed: " + safePublicHostErrorMessage(callbackErr),
			cause: callbackErr,
		}
	}
	return value, nil
}

func callPublicHostTransactionCallback(name string, callback func() error) error {
	_, err := callPublicHostTransactionResult(name, func() (struct{}, error) {
		if callback == nil {
			return struct{}{}, fmt.Errorf("%w: nil Host transaction %s callback", ErrInvalidHostArgumentTransaction, name)
		}
		return struct{}{}, callback()
	}, struct{}{})
	return err
}

func (t *publicHostArgumentTransactionAdapter) Commit(ctx context.Context) error {
	if err := t.beginOperation(ctx, "Commit"); err != nil {
		return err
	}
	defer t.endOperation()
	t.mu.Lock()
	if t.commitAttempted || t.rollbackAttempted || t.commitSucceeded || t.rollbackSucceeded || t.commitOutcomeUnknown {
		t.mu.Unlock()
		return fmt.Errorf("%w: transaction finalization has already been attempted", ErrInvalidHostArgumentTransaction)
	}
	t.commitAttempted = true
	t.mu.Unlock()
	err := callPublicHostTransactionCallback("Commit", func() error {
		return t.transaction.Commit(t.callbackContext(ctx))
	})
	t.mu.Lock()
	if err == nil {
		t.commitSucceeded = true
	} else if errors.Is(err, ErrHostArgumentCommitOutcomeUnknown) {
		t.commitOutcomeUnknown = true
	}
	t.mu.Unlock()
	return err
}

func (t *publicHostArgumentTransactionAdapter) Rollback(ctx context.Context) error {
	if err := t.beginOperation(ctx, "Rollback"); err != nil {
		return err
	}
	defer t.endOperation()
	t.mu.Lock()
	if t.commitAttempted || t.commitSucceeded || t.rollbackSucceeded || t.commitOutcomeUnknown {
		t.mu.Unlock()
		return fmt.Errorf("%w: transaction cannot be rolled back after a Commit attempt or terminal outcome", ErrInvalidHostArgumentTransaction)
	}
	t.rollbackAttempted = true
	t.mu.Unlock()
	err := callPublicHostTransactionCallback("Rollback", func() error {
		return t.transaction.Rollback(t.callbackContext(ctx))
	})
	if err == nil {
		t.mu.Lock()
		t.rollbackSucceeded = true
		t.mu.Unlock()
	}
	return err
}

// validateCleanupQueueLedger cross-checks queue entries, token ownership, and
// the registry's owner index. Queue slices are the retry payload store; the
// registry is the authoritative lifecycle ledger. Both representations must
// agree before the underlying Host transaction may be closed.
func (t *publicHostArgumentTransactionAdapter) validateCleanupQueueLedger() error {
	t.mu.Lock()
	cloneCount, stageCount, dependentStageCount := len(t.pendingCloneCleanup), len(t.pendingStageCleanup), len(t.pendingDependentStageCleanup)
	cloneTokens := append([]*interpreter.CleanupDependencyToken(nil), t.pendingCloneCleanupTokens...)
	stageTokens := append([]*interpreter.CleanupDependencyToken(nil), t.pendingStageCleanupTokens...)
	dependentStageTokens := append([]*interpreter.CleanupDependencyToken(nil), t.pendingDependentStageCleanupTokens...)
	registry := t.cleanupDependencies
	dependencyErr := t.cleanupDependencyErr
	t.mu.Unlock()

	if dependencyErr != nil {
		return fmt.Errorf("cleanup dependency registration failed: %w", dependencyErr)
	}
	if registry == nil {
		if cloneCount+stageCount+dependentStageCount != 0 {
			return fmt.Errorf("%w: cleanup payloads exist without a dependency registry", interpreter.ErrCleanupDependencyInvariant)
		}
		return nil
	}

	// Capture tokens, edges, and events atomically. Separate PendingOwners and
	// Validate calls could otherwise observe different states if a callback
	// transfers an obligation while diagnostics are being assembled.
	pending, edges, _, err := registry.SnapshotWithDependencies()
	if err != nil {
		return err
	}
	byID := make(map[uint64]string, len(pending))
	owners := make(map[string]int)
	for _, token := range pending {
		byID[token.ID] = token.Owner
		owners[token.Owner]++
	}
	seenTokenIDs := make(map[uint64]string, len(pending))
	check := func(queueName, owner string, want int, tokens []*interpreter.CleanupDependencyToken) error {
		if len(tokens) != want {
			return fmt.Errorf("%w: %s queue has %d payload(s) but %d token(s)", interpreter.ErrCleanupDependencyInvariant, queueName, want, len(tokens))
		}
		for i, token := range tokens {
			if token == nil {
				return fmt.Errorf("%w: %s queue token %d is nil", interpreter.ErrCleanupDependencyInvariant, queueName, i)
			}
			id := token.ID()
			if previousQueue, duplicate := seenTokenIDs[id]; duplicate {
				return fmt.Errorf("%w: cleanup token %d is represented in both %s and %s queues", interpreter.ErrCleanupDependencyInvariant, id, previousQueue, queueName)
			}
			seenTokenIDs[id] = queueName
			if got, exists := byID[id]; !exists || got != owner {
				return fmt.Errorf("%w: %s queue token %d has registry owner %q, want %q", interpreter.ErrCleanupDependencyInvariant, queueName, i, got, owner)
			}
		}
		return nil
	}
	if err := check("Clone Rollback", hostCleanupOwnerClone, cloneCount, cloneTokens); err != nil { return err }
	if err := check("Stage snapshot", hostCleanupOwnerStage, stageCount, stageTokens); err != nil { return err }
	if err := check("dependent Stage snapshot", hostCleanupOwnerDependentStage, dependentStageCount, dependentStageTokens); err != nil { return err }
	if len(seenTokenIDs) != len(pending) {
		return fmt.Errorf("%w: Host queues represent %d unique token(s), registry has %d pending token(s)", interpreter.ErrCleanupDependencyInvariant, len(seenTokenIDs), len(pending))
	}

	for _, edge := range edges {
		dependentOwner, dependentExists := byID[edge.DependentID]
		prerequisiteOwner, prerequisiteExists := byID[edge.PrerequisiteID]
		if !dependentExists || !prerequisiteExists ||
			edge.DependentOwner == "" || edge.PrerequisiteOwner == "" ||
			dependentOwner != edge.DependentOwner || prerequisiteOwner != edge.PrerequisiteOwner {
			return fmt.Errorf(
				"%w: Host cleanup dependency edge does not match pending token ledger: dependent=%d/%q prerequisite=%d/%q",
				interpreter.ErrCleanupDependencyInvariant,
				edge.DependentID, edge.DependentOwner,
				edge.PrerequisiteID, edge.PrerequisiteOwner,
			)
		}
	}
	for owner, want := range map[string]int{
		hostCleanupOwnerClone: cloneCount,
		hostCleanupOwnerStage: stageCount,
		hostCleanupOwnerDependentStage: dependentStageCount,
		hostCleanupOwnerCloneInFlight: 0,
		hostCleanupOwnerStageInFlight: 0,
		hostCleanupOwnerDependentStageInFlight: 0,
	} {
		if got := owners[owner]; got != want {
			return fmt.Errorf("%w: registry owner %q has %d obligation(s), queue ledger has %d", interpreter.ErrCleanupDependencyInvariant, owner, got, want)
		}
		delete(owners, owner)
	}
	if len(owners) != 0 {
		return fmt.Errorf("%w: registry contains unrecognized Host cleanup owners: %v", interpreter.ErrCleanupDependencyInvariant, owners)
	}
	return nil
}

func (t *publicHostArgumentTransactionAdapter) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	if t.closeInProgress {
		t.mu.Unlock()
		return fmt.Errorf("%w: transaction adapter Close is already in progress", ErrInvalidHostArgumentTransaction)
	}
	t.closeRequested = true
	t.closeInProgress = true
	if t.lifecycleCond == nil {
		t.lifecycleCond = sync.NewCond(&t.mu)
	}
	for t.activeOperations > 0 {
		t.lifecycleCond.Wait()
	}
	// Freeze the first cleanup batch after all active operations complete.
	// Later queues are snapshotted immediately before their turn so callbacks
	// may hand work forward to a queue that has not yet been visited.
	cloneBatch := len(t.pendingCloneCleanup)
	t.mu.Unlock()

	// Do not close the underlying Host transaction while callback-snapshot
	// leases remain unreleased. The adapter remains terminal to new operations,
	// and a later Close call retries the pending cleanup.
	// Retry independent cleanup domains in the same Close pass. Dependent array
	// snapshots are retried only after their later-acquired clone rollback has
	// completed. Returning after
	// the first queue fails would starve the other queue indefinitely when
	// callers stop retrying after observing the first error. Each helper
	// preserves only its failed entries, so joining both errors is safe.
	cloneCleanupErr := t.retryPendingCloneCleanup(cloneBatch)
	// Capture each later queue after the preceding queue has been processed.
	// Release callbacks in Clone Rollback may register Stage snapshots, and
	// those obligations can safely be processed in this same pass. Registrations
	// into an already-visited queue remain pending for the next Close attempt.
	t.mu.Lock()
	stageBatch := len(t.pendingStageCleanup)
	t.mu.Unlock()
	stageCleanupErr := t.retryPendingStageCleanup(stageBatch)
	// Apply the same rule to dependent Stage snapshots registered by callbacks
	// while draining the ordinary Stage queue. Dependency readiness still
	// determines whether each captured snapshot may be released.
	t.mu.Lock()
	dependentStageBatch := len(t.pendingDependentStageCleanup)
	t.mu.Unlock()
	dependentStageCleanupErr := t.retryPendingDependentStageCleanup(dependentStageBatch)
	if cleanupErr := errors.Join(cloneCleanupErr, stageCleanupErr, dependentStageCleanupErr); cleanupErr != nil {
		t.mu.Lock()
		t.closeInProgress = false
		t.mu.Unlock()
		return cleanupErr
	}

	// A Release callback may register cleanup into a queue whose turn has
	// already passed. Such work remains pending for the next Close pass. Never
	// cross the Host Close boundary while any cleanup queue still has work.
	t.mu.Lock()
	pendingCloneCleanup := len(t.pendingCloneCleanup)
	pendingStageCleanup := len(t.pendingStageCleanup)
	pendingDependentStageCleanup := len(t.pendingDependentStageCleanup)
	if pendingCloneCleanup != 0 || pendingStageCleanup != 0 || pendingDependentStageCleanup != 0 {
		blocked := false
		for _, tokens := range [][]*interpreter.CleanupDependencyToken{
			t.pendingCloneCleanupTokens,
			t.pendingStageCleanupTokens,
			t.pendingDependentStageCleanupTokens,
		} {
			for _, token := range tokens {
				if token != nil && !token.CanComplete() {
					blocked = true
					break
				}
			}
			if blocked {
				break
			}
		}
		t.closeInProgress = false
		t.mu.Unlock()
		if blocked {
			return interpreter.ErrCleanupDependencyBlocked
		}
		return fmt.Errorf("%w: transaction adapter has cleanup registered during Close (clone=%d, stage=%d)", ErrInvalidHostArgumentTransaction, pendingCloneCleanup, pendingStageCleanup+pendingDependentStageCleanup)
	}
	t.mu.Unlock()

	if err := t.validateCleanupQueueLedger(); err != nil {
		t.mu.Lock()
		t.closeInProgress = false
		t.mu.Unlock()
		return fmt.Errorf("%w: Host cleanup queue/registry ledger is inconsistent: %w", ErrInvalidHostArgumentTransaction, err)
	}

	// Host Close may register new cleanup through reentrant Release callbacks
	// and can itself succeed while leaving work behind. Remember a successful
	// Host Close so a later retry never repeats it.
	t.mu.Lock()
	hostCloseComplete := t.hostCloseComplete
	t.mu.Unlock()

	var closeErr error
	if !hostCloseComplete {
		closeErr = callPublicHostTransactionCallback("Close", func() error {
			return t.transaction.Close()
		})
	}

	t.mu.Lock()
	if closeErr == nil && !hostCloseComplete {
		t.hostCloseComplete = true
	}
	pendingCloneCleanup = len(t.pendingCloneCleanup)
	pendingStageCleanup = len(t.pendingStageCleanup)
	pendingDependentStageCleanup = len(t.pendingDependentStageCleanup)
	if closeErr == nil && (pendingCloneCleanup != 0 || pendingStageCleanup != 0 || pendingDependentStageCleanup != 0) {
		// Host Close has completed, but its callbacks transferred new cleanup
		// obligations. Keep the adapter retryable while remembering not to call
		// the already-successful Host Close a second time.
		t.closeInProgress = false
		t.mu.Unlock()
		return fmt.Errorf("%w: cleanup registered during Host Close (clone=%d, stage=%d, dependent-stage=%d)", ErrInvalidHostArgumentTransaction, pendingCloneCleanup, pendingStageCleanup, pendingDependentStageCleanup)
	}
	t.closeInProgress = false
	if closeErr == nil {
		t.closed = true
	}
	t.mu.Unlock()
	return closeErr
}

func closeHostStageSnapshot(value runtime.Variant) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("Host array stage snapshot Release panicked: %w", cause)
			} else {
				err = fmt.Errorf("Host array stage snapshot Release panicked: %v", recovered)
			}
		}
	}()
	return runtime.CloseOwnedObjectReferences(value)
}

const (
	hostCleanupOwnerClone = "host-argument-transaction.clone-rollback"
	hostCleanupOwnerStage = "host-argument-transaction.stage-snapshot"
	hostCleanupOwnerDependentStage = "host-argument-transaction.dependent-stage-snapshot"
	hostCleanupOwnerCloneInFlight = "host-argument-transaction.clone-rollback.in-flight"
	hostCleanupOwnerStageInFlight = "host-argument-transaction.stage-snapshot.in-flight"
	hostCleanupOwnerDependentStageInFlight = "host-argument-transaction.dependent-stage-snapshot.in-flight"
)

func (t *publicHostArgumentTransactionAdapter) registerCleanupTokenLocked(owner string) (*interpreter.CleanupDependencyToken, error) {
	if t.cleanupDependencies == nil {
		t.cleanupDependencies = interpreter.NewCleanupDependencyRegistry()
	}
	token, err := t.cleanupDependencies.Register(owner)
	if err != nil {
		err = fmt.Errorf("register Host cleanup dependency token: %w", err)
		t.cleanupDependencyErr = errors.Join(t.cleanupDependencyErr, err)
		return nil, err
	}
	return token, nil
}

func transferHostCleanupToken(token *interpreter.CleanupDependencyToken, from, to string) error {
	if token == nil {
		return nil
	}
	return token.TransferFrom(from, to)
}

func (t *publicHostArgumentTransactionAdapter) retainPendingStageCleanup(value runtime.Variant) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	token, err := t.registerCleanupTokenLocked(hostCleanupOwnerStage)
	t.pendingStageCleanup = append(t.pendingStageCleanup, value)
	t.pendingStageCleanupTokens = append(t.pendingStageCleanupTokens, token)
	return err
}

func (t *publicHostArgumentTransactionAdapter) retainPendingDependentStageCleanup(value runtime.Variant, prerequisite *interpreter.CleanupDependencyToken) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	token, registerErr := t.registerCleanupTokenLocked(hostCleanupOwnerDependentStage)
	var linkErr error
	if token != nil && prerequisite != nil && t.cleanupDependencies != nil {
		// In the ordinary ReadArray/partial-clone path, the dependent Stage
		// snapshot must wait until the Clone Rollback prerequisite is released.
		// A Clone Rollback Release callback can also register Stage cleanup
		// re-entrantly while its token is in flight. In that case the callback
		// has already begun the Clone cleanup, so the new Stage obligation must
		// instead finish before the Clone token may be completed.
		dependent, required := prerequisite, token
		if prerequisite.Owner() == hostCleanupOwnerCloneInFlight {
			dependent, required = token, prerequisite
		}
		if err := t.cleanupDependencies.AddCleanupDependency(dependent, required); err != nil {
			linkErr = fmt.Errorf("link Host clone rollback and dependent Stage cleanup: %w", err)
			t.cleanupDependencyErr = errors.Join(t.cleanupDependencyErr, linkErr)
		}
	}
	t.pendingDependentStageCleanup = append(t.pendingDependentStageCleanup, value)
	t.pendingDependentStageCleanupTokens = append(t.pendingDependentStageCleanupTokens, token)
	return errors.Join(registerErr, linkErr)
}

func (t *publicHostArgumentTransactionAdapter) retainPendingCloneCleanup(err error) (*interpreter.CleanupDependencyToken, error) {
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) || pending == nil {
		return nil, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pendingCloneCleanup = append(t.pendingCloneCleanup, pending)
	token, registerErr := t.registerCleanupTokenLocked(hostCleanupOwnerClone)
	t.pendingCloneCleanupTokens = append(t.pendingCloneCleanupTokens, token)
	return token, registerErr
}

func retryPendingCloneCleanupHandle(handle *runtime.PendingObjectReferenceCleanup) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("COM object Release panicked during clone rollback: %w", cause)
			} else {
				err = fmt.Errorf("COM object Release panicked during clone rollback: %v", recovered)
			}
		}
	}()
	return handle.Retry()
}

func reversePendingCloneCleanup(values []*runtime.PendingObjectReferenceCleanup, tokens []*interpreter.CleanupDependencyToken) {
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
		tokens[left], tokens[right] = tokens[right], tokens[left]
	}
}

func reversePendingStageCleanup(values []runtime.Variant, tokens []*interpreter.CleanupDependencyToken) {
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
		tokens[left], tokens[right] = tokens[right], tokens[left]
	}
}

func (t *publicHostArgumentTransactionAdapter) retryPendingCloneCleanup(limits ...int) error {
	t.mu.Lock()
	limit := len(t.pendingCloneCleanup)
	if len(limits) > 0 {
		limit = limits[0]
	}
	if limit < 0 {
		limit = 0
	}
	if limit > len(t.pendingCloneCleanup) {
		limit = len(t.pendingCloneCleanup)
	}
	// No explicit limit preserves the historical helper behavior: process
	// the entire queue snapshot. Close freezes the Clone batch before invoking
	// callbacks, so Clone work registered reentrantly waits for the next pass.
	pending := append([]*runtime.PendingObjectReferenceCleanup(nil), t.pendingCloneCleanup[:limit]...)
	tokens := append([]*interpreter.CleanupDependencyToken(nil), t.pendingCloneCleanupTokens[:min(limit, len(t.pendingCloneCleanupTokens))]...)
	for len(tokens) < len(pending) { tokens = append(tokens, nil) }
	t.pendingCloneCleanup = append([]*runtime.PendingObjectReferenceCleanup(nil), t.pendingCloneCleanup[limit:]...)
	if limit < len(t.pendingCloneCleanupTokens) { t.pendingCloneCleanupTokens = append([]*interpreter.CleanupDependencyToken(nil), t.pendingCloneCleanupTokens[limit:]...) } else { t.pendingCloneCleanupTokens = nil }
	t.mu.Unlock()

	remaining := make([]*runtime.PendingObjectReferenceCleanup, 0, len(pending))
	remainingTokens := make([]*interpreter.CleanupDependencyToken, 0, len(pending))
	var result error
	blocked := false
	progress := false
	for i := len(pending) - 1; i >= 0; i-- {
		handle := pending[i]
		var token *interpreter.CleanupDependencyToken
		if i < len(tokens) { token = tokens[i] }
		// Registry dependencies, not queue position, decide whether this
		// obligation is safe to discharge. A prerequisite may be blocked by
		// another queue even when Clone Rollback is visited first.
		if token != nil && !token.CanComplete() {
			remaining = append(remaining, handle)
			remainingTokens = append(remainingTokens, token)
			blocked = true
			continue
		}
		if err := transferHostCleanupToken(token, hostCleanupOwnerClone, hostCleanupOwnerCloneInFlight); err != nil {
			remaining = append(remaining, handle)
			remainingTokens = append(remainingTokens, token)
			result = errors.Join(result, fmt.Errorf("transfer Host Clone Rollback cleanup ownership: %w", err))
			continue
		}
		if err := retryPendingCloneCleanupHandle(handle); err != nil {
			if token != nil {
				token.RecordFailure(err)
				if transferErr := transferHostCleanupToken(token, hostCleanupOwnerCloneInFlight, hostCleanupOwnerClone); transferErr != nil {
					err = errors.Join(err, fmt.Errorf("return Host Clone Rollback cleanup ownership: %w", transferErr))
				}
			}
			remaining = append(remaining, handle)
			remainingTokens = append(remainingTokens, token)
			result = errors.Join(result, fmt.Errorf("retry Host transaction clone rollback cleanup: %w", err))
		} else if token != nil && !token.Complete() {
			// A re-entrant callback may add a dependent obligation while the
			// cleanup is running. Keep the idempotent handle for a later pass,
			// but treat this as ordinary blocked work: another eligible item
			// completing in this pass is still forward progress.
			blocked = true
			if transferErr := transferHostCleanupToken(token, hostCleanupOwnerCloneInFlight, hostCleanupOwnerClone); transferErr != nil {
				result = errors.Join(result, fmt.Errorf("restore Clone Rollback cleanup ownership after blocked completion: %w", transferErr))
			}
			remaining = append(remaining, handle)
			remainingTokens = append(remainingTokens, token)
		} else {
			progress = true
		}
	}
	if blocked && (!progress || len(limits) > 0) {
		// Unbounded helper calls preserve the sibling-progress contract: a
		// caller can continue draining other independent cleanup work.
		// Close supplies an explicit batch limit. In that lifecycle boundary,
		// a task skipped as blocked must be retried in a later Close pass even
		// if a sibling completed its prerequisite later in this same pass.
		result = errors.Join(result, interpreter.ErrCleanupDependencyBlocked)
	}
	reversePendingCloneCleanup(remaining, remainingTokens)
	if len(remaining) > 0 {
		t.mu.Lock()
		t.pendingCloneCleanup = append(remaining, t.pendingCloneCleanup...)
		t.pendingCloneCleanupTokens = append(remainingTokens, t.pendingCloneCleanupTokens...)
		t.mu.Unlock()
	}
	return result
}

func (t *publicHostArgumentTransactionAdapter) retryPendingStageCleanup(limits ...int) error {
	t.mu.Lock()
	limit := len(t.pendingStageCleanup)
	if len(limits) > 0 {
		limit = limits[0]
	}
	if limit < 0 {
		limit = 0
	}
	if limit > len(t.pendingStageCleanup) {
		limit = len(t.pendingStageCleanup)
	}
	// No explicit limit preserves the historical helper behavior: process
	// the entire queue snapshot. Close freezes this queue immediately before
	// its turn: registrations from earlier queues are included, while work
	// registered reentrantly during this queue's callbacks waits for next pass.
	pending := append([]runtime.Variant(nil), t.pendingStageCleanup[:limit]...)
	tokens := append([]*interpreter.CleanupDependencyToken(nil), t.pendingStageCleanupTokens[:min(limit, len(t.pendingStageCleanupTokens))]...)
	for len(tokens) < len(pending) { tokens = append(tokens, nil) }
	t.pendingStageCleanup = append([]runtime.Variant(nil), t.pendingStageCleanup[limit:]...)
	if limit < len(t.pendingStageCleanupTokens) { t.pendingStageCleanupTokens = append([]*interpreter.CleanupDependencyToken(nil), t.pendingStageCleanupTokens[limit:]...) } else { t.pendingStageCleanupTokens = nil }
	t.mu.Unlock()

	remaining := make([]runtime.Variant, 0, len(pending))
	remainingTokens := make([]*interpreter.CleanupDependencyToken, 0, len(pending))
	var result error
	blocked := false
	progress := false
	for i := len(pending) - 1; i >= 0; i-- {
		value := pending[i]
		var token *interpreter.CleanupDependencyToken
		if i < len(tokens) { token = tokens[i] }
		if token != nil && !token.CanComplete() {
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
			blocked = true
			continue
		}
		if err := transferHostCleanupToken(token, hostCleanupOwnerStage, hostCleanupOwnerStageInFlight); err != nil {
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
			result = errors.Join(result, fmt.Errorf("transfer Host Stage snapshot cleanup ownership: %w", err))
			continue
		}
		if err := closeHostStageSnapshot(value); err != nil {
			if token != nil {
				token.RecordFailure(err)
				if transferErr := transferHostCleanupToken(token, hostCleanupOwnerStageInFlight, hostCleanupOwnerStage); transferErr != nil {
					err = errors.Join(err, fmt.Errorf("return Host Stage snapshot cleanup ownership: %w", transferErr))
				}
			}
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
			result = errors.Join(result, fmt.Errorf("retry Host array stage snapshot cleanup: %w", err))
		} else if token != nil && !token.Complete() {
			// A re-entrant callback may add a dependent obligation while the
			// cleanup is running. Keep the idempotent snapshot for a later pass,
			// but treat this as ordinary blocked work: another eligible item
			// completing in this pass is still forward progress.
			blocked = true
			if transferErr := transferHostCleanupToken(token, hostCleanupOwnerStageInFlight, hostCleanupOwnerStage); transferErr != nil {
				result = errors.Join(result, fmt.Errorf("restore Stage snapshot cleanup ownership after blocked completion: %w", transferErr))
			}
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
		} else {
			progress = true
		}
	}
	if blocked && (!progress || len(limits) > 0) {
		// Unbounded helper calls preserve the sibling-progress contract: a
		// caller can continue draining other independent cleanup work.
		// Close supplies an explicit batch limit. In that lifecycle boundary,
		// a task skipped as blocked must be retried in a later Close pass even
		// if a sibling completed its prerequisite later in this same pass.
		result = errors.Join(result, interpreter.ErrCleanupDependencyBlocked)
	}
	reversePendingStageCleanup(remaining, remainingTokens)
	if len(remaining) > 0 {
		t.mu.Lock()
		t.pendingStageCleanup = append(remaining, t.pendingStageCleanup...)
		t.pendingStageCleanupTokens = append(remainingTokens, t.pendingStageCleanupTokens...)
		t.mu.Unlock()
	}
	return result
}

func (t *publicHostArgumentTransactionAdapter) retryPendingDependentStageCleanup(limits ...int) error {
	t.mu.Lock()
	limit := len(t.pendingDependentStageCleanup)
	if len(limits) > 0 {
		limit = limits[0]
	}
	if limit < 0 {
		limit = 0
	}
	if limit > len(t.pendingDependentStageCleanup) {
		limit = len(t.pendingDependentStageCleanup)
	}
	// No explicit limit preserves the historical helper behavior: process
	// the entire queue snapshot. Close freezes this queue immediately before
	// its turn: registrations from earlier queues are included, while work
	// registered reentrantly during this queue's callbacks waits for next pass.
	pending := append([]runtime.Variant(nil), t.pendingDependentStageCleanup[:limit]...)
	tokens := append([]*interpreter.CleanupDependencyToken(nil), t.pendingDependentStageCleanupTokens[:min(limit, len(t.pendingDependentStageCleanupTokens))]...)
	for len(tokens) < len(pending) { tokens = append(tokens, nil) }
	t.pendingDependentStageCleanup = append([]runtime.Variant(nil), t.pendingDependentStageCleanup[limit:]...)
	if limit < len(t.pendingDependentStageCleanupTokens) { t.pendingDependentStageCleanupTokens = append([]*interpreter.CleanupDependencyToken(nil), t.pendingDependentStageCleanupTokens[limit:]...) } else { t.pendingDependentStageCleanupTokens = nil }
	t.mu.Unlock()

	remaining := make([]runtime.Variant, 0, len(pending))
	remainingTokens := make([]*interpreter.CleanupDependencyToken, 0, len(pending))
	var result error
	blocked := false
	progress := false
	for i := len(pending) - 1; i >= 0; i-- {
		value := pending[i]
		var token *interpreter.CleanupDependencyToken
		if i < len(tokens) { token = tokens[i] }
		if token != nil && !token.CanComplete() {
			blocked = true
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
			continue
		}
		if err := transferHostCleanupToken(token, hostCleanupOwnerDependentStage, hostCleanupOwnerDependentStageInFlight); err != nil {
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
			result = errors.Join(result, fmt.Errorf("transfer dependent Host Stage cleanup ownership: %w", err))
			continue
		}
		if err := closeHostStageSnapshot(value); err != nil {
			if token != nil {
				token.RecordFailure(err)
				if transferErr := transferHostCleanupToken(token, hostCleanupOwnerDependentStageInFlight, hostCleanupOwnerDependentStage); transferErr != nil {
					err = errors.Join(err, fmt.Errorf("return dependent Host Stage cleanup ownership: %w", transferErr))
				}
			}
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
			result = errors.Join(result, fmt.Errorf("retry dependent Host array stage snapshot cleanup: %w", err))
		} else if token != nil && !token.Complete() {
			// A re-entrant callback may add a dependent obligation while the
			// cleanup is running. Keep the idempotent snapshot for a later pass,
			// but treat this as ordinary blocked work: another eligible item
			// completing in this pass is still forward progress.
			blocked = true
			if transferErr := transferHostCleanupToken(token, hostCleanupOwnerDependentStageInFlight, hostCleanupOwnerDependentStage); transferErr != nil {
				result = errors.Join(result, fmt.Errorf("restore dependent Stage cleanup ownership after blocked completion: %w", transferErr))
			}
			remaining = append(remaining, value)
			remainingTokens = append(remainingTokens, token)
		} else {
			progress = true
		}
	}
	if blocked && (!progress || len(limits) > 0) {
		// Unbounded helper calls preserve the sibling-progress contract: a
		// caller can continue draining other independent cleanup work.
		// Close supplies an explicit batch limit. In that lifecycle boundary,
		// a task skipped as blocked must be retried in a later Close pass even
		// if a sibling completed its prerequisite later in this same pass.
		result = errors.Join(result, interpreter.ErrCleanupDependencyBlocked)
	}
	reversePendingStageCleanup(remaining, remainingTokens)
	if len(remaining) > 0 {
		t.mu.Lock()
		t.pendingDependentStageCleanup = append(remaining, t.pendingDependentStageCleanup...)
		t.pendingDependentStageCleanupTokens = append(remainingTokens, t.pendingDependentStageCleanupTokens...)
		t.mu.Unlock()
	}
	return result
}

type publicHostArgumentLeaseAdapter struct {
	runtime.ArgumentReference
	lease    HostArgumentLease
	identity HostArgumentReferenceIdentity
}

func (r *publicHostArgumentLeaseAdapter) ArgumentReferenceIdentity() string {
	if r.identity != nil {
		return r.identity.ArgumentReferenceIdentity()
	}
	// Preserve an identity already exposed by the wrapped adapter. This
	// fallback matters when capability adapters are composed incrementally:
	// adding the lease wrapper must never erase an identity method supplied
	// by an earlier wrapper.
	if identified, ok := r.ArgumentReference.(runtime.ArgumentReferenceIdentity); ok && identified != nil {
		return identified.ArgumentReferenceIdentity()
	}
	return ""
}

func (r *publicHostArgumentLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type publicHostArgumentRecoveryLeaseAdapter struct {
	runtime.ArgumentReference
	recoveryLease HostArgumentRecoveryLease
}

func (r *publicHostArgumentRecoveryLeaseAdapter) AcquireArgumentRecoveryLease() (func() error, error) {
	return r.recoveryLease.AcquireArgumentRecoveryLease()
}

type publicHostArrayRecoveryLeaseAdapter struct {
	runtime.ArrayArgumentReference
	recoveryLease HostArgumentRecoveryLease
}

func (r *publicHostArrayRecoveryLeaseAdapter) AcquireArgumentRecoveryLease() (func() error, error) {
	return r.recoveryLease.AcquireArgumentRecoveryLease()
}

type publicVersionedHostArgumentAdapter struct {
	runtime.ArgumentReference
	versioned VersionedHostArgumentReference
}

func (r *publicVersionedHostArgumentAdapter) ReadWithVersion() (runtime.Variant, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil {
		return runtime.Variant{}, version, wrapPublicHostCallbackError("ReadWithVersion", err)
	}
	return value.inner.Clone(), version, nil
}

func (r *publicVersionedHostArgumentAdapter) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	version, err := r.versioned.CompareAndWrite(expected, Value{inner: value.Clone()})
	return version, wrapPublicHostCallbackError("CompareAndWrite", err)
}

func adaptPublicHostArgumentReference(reference HostArgumentReference) (adapted runtime.ArgumentReference, err error) {
	defer func() {
		if err != nil || isNilPublicHostArgumentReference(reference) { return }
		recoveryLease, ok := reference.(HostArgumentRecoveryLease)
		if !ok { return }
		if array, ok := adapted.(runtime.ArrayArgumentReference); ok {
			adapted = &publicHostArrayRecoveryLeaseAdapter{ArrayArgumentReference: array, recoveryLease: recoveryLease}
			return
		}
		adapted = &publicHostArgumentRecoveryLeaseAdapter{ArgumentReference: adapted, recoveryLease: recoveryLease}
	}()
	if array, ok := reference.(HostArrayArgumentReference); ok {
		if transactionReference, hasTransactionDescriptor := reference.(HostArgumentTransactionReference); hasTransactionDescriptor {
			// The transaction descriptor supplies the canonical storage identity
			// for this array view, including wrappers with only scalar identity.
			adapted := &publicHostArrayArgumentAdapter{
				ArgumentReference: &publicHostArgumentReference{reference: reference},
				array: array,
			}
			descriptor := &publicHostArgumentTransactionReferenceAdapter{
				ArgumentReference: adapted,
				reference: transactionReference,
			}
			wrapper := &publicHostArrayTransactionReferenceAdapter{
				ArrayArgumentReference: adapted,
				descriptor: descriptor,
			}
			if identity, ok := reference.(HostArrayArgumentReferenceIdentity); ok {
				wrapper.identity = identity
			}
			if lease, ok := reference.(HostArgumentLease); ok {
				return &publicHostArrayTransactionLeaseReferenceAdapter{publicHostArrayTransactionReferenceAdapter: wrapper, lease: lease}, nil
			}
			return wrapper, nil
		}
		return adaptPublicHostArrayArgumentReference(array)
	}
	adapted = &publicHostArgumentReference{reference: reference}
	if identity, ok := reference.(HostArgumentReferenceIdentity); ok {
		adapted = &publicHostArgumentIdentityAdapter{ArgumentReference: adapted, identity: identity}
	}
	if transaction, ok := reference.(HostArgumentTransactionIdentity); ok {
		adapted = &publicHostArgumentTransactionIdentityAdapter{ArgumentReference: adapted, identity: transaction}
	}
	if versioned, ok := reference.(VersionedHostArgumentReference); ok {
		adapted = &publicVersionedHostArgumentAdapter{ArgumentReference: adapted, versioned: versioned}
	}
	if lease, ok := reference.(HostArgumentLease); ok {
		var identity HostArgumentReferenceIdentity
		if identified, ok := reference.(HostArgumentReferenceIdentity); ok {
			identity = identified
		}
		adapted = &publicHostArgumentLeaseAdapter{
			ArgumentReference: adapted,
			lease: lease,
			identity: identity,
		}
	}
	// Keep the transaction descriptor wrapper outermost so its optional
	// capability remains visible after other public adapter wrappers.
	if transactionReference, ok := reference.(HostArgumentTransactionReference); ok {
		base := &publicHostArgumentTransactionReferenceAdapter{ArgumentReference: adapted, reference: transactionReference}
		// Preserve the descriptor and canonical identity in the embedded
		// method set while composing lease/version/transaction-identity
		// capabilities. Embedding runtime.ArgumentReference would mask them.
		var composed runtimeHostArgumentTransactionReferenceWithIdentity = base
		lease, hasLease := reference.(HostArgumentLease)
		versioned, hasVersioned := reference.(VersionedHostArgumentReference)
		transactionIdentity, hasTransactionIdentity := reference.(HostArgumentTransactionIdentity)
		if hasLease && hasVersioned && hasTransactionIdentity {
			composed = &publicHostArgumentTransactionAllCapabilitiesAdapter{
				runtimeHostArgumentTransactionReferenceWithIdentity: base,
				lease: lease, versioned: versioned, identity: transactionIdentity,
			}
		} else {
			if hasLease { composed = &publicHostArgumentTransactionLeaseAdapter{runtimeHostArgumentTransactionReferenceWithIdentity: composed, lease: lease} }
			if hasVersioned { composed = &publicHostArgumentTransactionVersionedAdapter{runtimeHostArgumentTransactionReferenceWithIdentity: composed, versioned: versioned} }
			if hasTransactionIdentity { composed = &publicHostArgumentDescriptorIdentityAdapter{runtimeHostArgumentTransactionReferenceWithIdentity: composed, identity: transactionIdentity} }
		}
		adapted = composed
	}

	return adapted, nil
}

func isNilPublicHostArgumentReference(reference HostArgumentReference) bool {
	if reference == nil {
		return true
	}
	value := reflect.ValueOf(reference)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// InvokePublicProcedureWithHostArguments invokes a public standard-module
// procedure while preserving host-owned ByRef references. The returned slice
// contains final argument values and retains the original reference objects.
// Session operations must be serialized by the embedding application.
func (s *Session) InvokePublicProcedureWithHostArguments(moduleName, procedureName string, supplied []HostProcedureArgument) (Value, []HostProcedureArgument, error) {
	return s.InvokePublicProcedureWithHostArgumentsContext(context.Background(), moduleName, procedureName, supplied)
}

// InvokePublicProcedureWithHostArgumentsContext invokes a public VBA
// procedure using Host-owned ByRef references and propagates ctx through the
// complete transaction lifecycle. Rollback remains cancellation-detached so
// staged writes can be discarded after the caller cancels the invocation.
func (s *Session) InvokePublicProcedureWithHostArgumentsContext(ctx context.Context, moduleName, procedureName string, supplied []HostProcedureArgument) (Value, []HostProcedureArgument, error) {
	return s.invokePublicProcedureWithHostArgumentsContext(ctx, "", nil, moduleName, procedureName, supplied)
}

// InvokePublicProcedureWithHostArgumentsOperationContext invokes a Host ByRef
// procedure with an explicit stable operation ID. The ID must be generated and
// persisted by the caller before invocation, then reused for retries or
// resolution of this same logical operation. The coordinator must implement
// HostArgumentOperationCoordinator; this method never falls back to legacy
// non-idempotent Begin.
func (s *Session) InvokePublicProcedureWithHostArgumentsOperationContext(ctx context.Context, operationID, moduleName, procedureName string, supplied []HostProcedureArgument) (Value, []HostProcedureArgument, error) {
	return s.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(ctx, operationID, nil, moduleName, procedureName, supplied)
}

// InvokePublicProcedureWithHostArgumentsOperationMetadataContext additionally
// binds caller-defined canonical request metadata into the operation fingerprint.
// Use metadata to distinguish logical invocations that target the same Host
// locations but carry different business inputs. The byte slice is copied.
func (s *Session) InvokePublicProcedureWithHostArgumentsOperationMetadataContext(ctx context.Context, operationID string, metadata []byte, moduleName, procedureName string, supplied []HostProcedureArgument) (Value, []HostProcedureArgument, error) {
	id, err := NewHostArgumentTransactionOperationID(operationID)
	if err != nil {
		return Value{}, append([]HostProcedureArgument(nil), supplied...), err
	}
	return s.invokePublicProcedureWithHostArgumentsContext(ctx, id.String(), metadata, moduleName, procedureName, supplied)
}

func (s *Session) invokePublicProcedureWithHostArgumentsContext(ctx context.Context, operationID string, metadata []byte, moduleName, procedureName string, supplied []HostProcedureArgument) (Value, []HostProcedureArgument, error) {
	// Internal lease diagnostics namespace canonical keys to distinguish them
	// from synthetic positional keys. The public API exposes the Host-provided
	// identity itself, so translate only the panic diagnostic at this boundary;
	// the internal registry and its alias/deduplication semantics stay intact.
	defer func() {
		if recovered := recover(); recovered != nil {
			if acquirePanic, ok := recovered.(*interpreter.HostArgumentLeaseAcquirePanicError); ok {
				acquirePanic.Key = strings.TrimPrefix(acquirePanic.Key, "identity:")
			}
			panic(recovered)
		}
	}()
	updated := append([]HostProcedureArgument(nil), supplied...)
	if ctx == nil { ctx = context.Background() }
	if contextErr := ctx.Err(); contextErr != nil {
		return Value{}, updated, contextErr
	}
	if s == nil || s.context == nil {
		return Value{}, updated, fmt.Errorf("govba: nil session")
	}

	internal := make([]interpreter.HostCallArgument, len(supplied))
	for i, argument := range supplied {
		if argument.Reference != nil && isNilPublicHostArgumentReference(argument.Reference) {
			return Value{}, updated, fmt.Errorf("govba: argument %d has a typed-nil Host reference", i+1)
		}
		internal[i] = interpreter.HostCallArgument{
			Name: argument.Name,
			Value: argument.Value.inner.Clone(),
		}
		if argument.Reference != nil {
			adapted, err := adaptPublicHostArgumentReference(argument.Reference)
			if err != nil {
				return Value{}, updated, fmt.Errorf("govba: argument %d: %w", i+1, err)
			}
			internal[i].Reference = adapted
		}
	}

	var value runtime.Variant
	var committed []interpreter.HostCallArgument
	var err error
	if operationID != "" {
		value, committed, err = s.context.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(ctx, operationID, metadata, moduleName, procedureName, internal)
	} else {
		value, committed, err = s.context.InvokePublicProcedureWithHostArgumentsContext(ctx, moduleName, procedureName, internal)
	}
	for i := range updated {
		if i < len(committed) {
			updated[i].Value = Value{inner: committed[i].Value.Clone()}
		}
	}
	if err != nil {
		return Value{}, updated, err
	}
	return Value{inner: value.Clone()}, updated, nil
}
