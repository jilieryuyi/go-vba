package govba

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

// ErrHostArgumentTransactionIdempotencyUnsupported indicates that a caller
// requested recoverable Begin but the coordinator exposes only the legacy
// non-idempotent Begin capability.
var ErrHostArgumentTransactionIdempotencyUnsupported = fmt.Errorf("%w: coordinator does not support idempotent Begin", ErrInvalidHostArgumentTransaction)

// HostArgumentTransactionBeginResult describes the coordinator's response to
// one idempotent Begin request. A terminal Committed/Aborted response has no
// transaction handle; a Prepared/CommitDecided response must carry a handle
// that is bound to the same durable operation.
type HostArgumentTransactionBeginResult struct {
	Transaction HostArgumentTransaction
	Resolution HostArgumentTransactionResolution
	Reused bool
}

// HostArgumentTransactionIdempotentCoordinator is an optional extension.
// Implementations must atomically bind (domain, OperationID, fingerprint)
// before returning a transaction. Concurrent duplicate calls for the same
// binding must never create independent publication candidates. A fingerprint
// mismatch must return ErrHostArgumentTransactionFingerprintMismatch.
//
// Prepared and CommitDecided results must include a transaction handle bound
// to the existing operation. Committed and Aborted results must return no
// handle and report the original terminal resolution. Unknown must return no
// handle; callers must Resolve rather than execute VBA again. This interface
// does not permit GoVBA to replay the procedure.
type HostArgumentTransactionIdempotentCoordinator interface {
	HostArgumentTransactionCoordinator
	BeginHostArgumentTransaction(
		ctx context.Context,
		domainIdentity string,
		locations []HostArgumentLocation,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
	) (HostArgumentTransactionBeginResult, error)
}

// Begin asks an idempotency-capable coordinator to begin or attach to this
// exact logical operation. It deliberately does not fall back to legacy Begin:
// silently dropping OperationID would defeat the caller's retry guarantee.
func (r HostArgumentTransactionOperationRequest) Begin(
	ctx context.Context,
	coordinator HostArgumentTransactionIdempotentCoordinator,
) (HostArgumentTransactionBeginResult, error) {
	if err := r.Validate(); err != nil {
		return HostArgumentTransactionBeginResult{}, err
	}
	if isNilInterface(coordinator) {
		return HostArgumentTransactionBeginResult{}, fmt.Errorf("%w: coordinator is required", ErrInvalidHostArgumentTransaction)
	}
	identity, identityErr := sampleIdempotentCoordinatorIdentity(coordinator)
	if identityErr != nil {
		return HostArgumentTransactionBeginResult{}, identityErr
	}
	if identity != r.CoordinatorIdentity {
		return HostArgumentTransactionBeginResult{}, fmt.Errorf("%w: request coordinator %q does not match supplied coordinator %q", ErrInvalidHostArgumentTransaction, r.CoordinatorIdentity, identity)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// Avoid entering an adapter's transaction boundary when cancellation is
	// already observable. The adapter must still honor cancellation that races
	// with or follows this check.
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionBeginResult{}, err
	}
	result, err := callIdempotentCoordinatorBegin(
		ctx, coordinator, r.DomainIdentity, append([]HostArgumentLocation(nil), r.Locations...),
		r.OperationID, r.Fingerprint,
	)
	if err != nil {
		return HostArgumentTransactionBeginResult{}, closeRejectedIdempotentTransaction(result.Transaction, err)
	}
	validationErr := validateIdempotentBeginResult(r, result)
	if validationErr != nil {
		return HostArgumentTransactionBeginResult{}, closeRejectedIdempotentTransaction(result.Transaction, validationErr)
	}
	return result, nil
}

func validateIdempotentBeginResult(request HostArgumentTransactionOperationRequest, result HostArgumentTransactionBeginResult) error {
	if err := validateHostArgumentTransactionResolution(
		request.DomainIdentity, request.OperationID, request.Fingerprint, result.Resolution,
	); err != nil {
		return err
	}
	if result.Resolution.OperationID != request.OperationID || result.Resolution.Fingerprint != request.Fingerprint {
		return fmt.Errorf("%w: coordinator returned a resolution for a different operation", ErrInvalidHostArgumentTransaction)
	}
	switch result.Resolution.State {
	case HostArgumentTransactionResolutionPrepared:
		if result.Resolution.CommitDecisionRecorded || isNilInterface(result.Transaction) {
			return fmt.Errorf("%w: Prepared resolution has inconsistent commit decision or transaction handle", ErrInvalidHostArgumentTransaction)
		}
	case HostArgumentTransactionResolutionCommitDecided:
		if !result.Resolution.CommitDecisionRecorded || isNilInterface(result.Transaction) {
			return fmt.Errorf("%w: CommitDecided resolution must record the decision and include a transaction", ErrInvalidHostArgumentTransaction)
		}
	case HostArgumentTransactionResolutionCommitted:
		if !result.Resolution.CommitDecisionRecorded || !isNilInterface(result.Transaction) {
			return fmt.Errorf("%w: Committed resolution must record the decision and have no transaction handle", ErrInvalidHostArgumentTransaction)
		}
	case HostArgumentTransactionResolutionAborted:
		if result.Resolution.CommitDecisionRecorded || !isNilInterface(result.Transaction) ||
			strings.TrimSpace(result.Resolution.AbortEvidenceAuthority) == "" ||
			strings.TrimSpace(result.Resolution.AbortEvidenceReference) == "" {
			return fmt.Errorf("%w: Aborted resolution requires audit evidence, no commit decision, and no transaction handle", ErrInvalidHostArgumentTransaction)
		}
	case HostArgumentTransactionResolutionUnknown:
		if !isNilInterface(result.Transaction) {
			return fmt.Errorf("%w: Unknown resolution must not include a transaction handle", ErrInvalidHostArgumentTransaction)
		}
	default:
		return fmt.Errorf("%w: coordinator returned invalid resolution state %q", ErrInvalidHostArgumentTransactionState, result.Resolution.State)
	}
	return nil
}

func callIdempotentCoordinatorBegin(
	ctx context.Context,
	coordinator HostArgumentTransactionIdempotentCoordinator,
	domain string,
	locations []HostArgumentLocation,
	operationID HostArgumentTransactionOperationID,
	fingerprint string,
) (result HostArgumentTransactionBeginResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = HostArgumentTransactionBeginResult{}
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("%w: idempotent Begin panicked: %w", ErrInvalidHostArgumentTransaction, cause)
			} else {
				err = fmt.Errorf("%w: idempotent Begin panicked: %v", ErrInvalidHostArgumentTransaction, recovered)
			}
		}
	}()
	return coordinator.BeginHostArgumentTransaction(ctx, domain, locations, operationID, fingerprint)
}

// ErrHostArgumentTransactionCleanupTransferred indicates that a rejected
// transaction cleanup obligation has been adopted by an EvaluationContext.
var ErrHostArgumentTransactionCleanupTransferred = errors.New("Host transaction cleanup ownership transferred")

// ErrHostArgumentTransactionCleanupInProgress reports a concurrent or
// reentrant attempt to retry/transfer the same rejected transaction cleanup.
var ErrHostArgumentTransactionCleanupInProgress = errors.New("Host transaction cleanup is already in progress")

// HostArgumentTransactionCleanupOwner accepts retryable cleanup callbacks for
// execution during EvaluationContext.Close. Implementations must queue the
// callback and must not invoke it before the registration method returns.
type HostArgumentTransactionCleanupOwner interface {
	RetainHostArgumentTransactionCleanup(cleanup func() error) error
}

// HostArgumentTransactionRejectedCleanupError reports that Begin returned a
// transaction handle that GoVBA had to reject, but the first Close attempt
// failed. It retains the exact handle so the caller can retry cleanup instead
// of losing the remaining resource obligation with the rejected Begin result.
//
// RetryCleanup is safe for concurrent callers. A concurrent or reentrant
// attempt while Close/ownership transfer is in progress returns
// ErrHostArgumentTransactionCleanupInProgress. Adapter Close and cleanup-owner
// callbacks are never invoked while the error's state mutex is held. The
// adapter's Close contract must guarantee that a non-nil error leaves
// unreleased resources owned by the handle and permits the same Close retry.
type HostArgumentTransactionRejectedCleanupError struct {
	mu          sync.Mutex
	transaction HostArgumentTransaction
	cause       error
	initialCloseErr error
	transferred     bool
	cleanupComplete bool
	cleanupInProgress bool
	transferInProgress bool
}

// Error describes both the rejected Begin response and its cleanup failure.
func (e *HostArgumentTransactionRejectedCleanupError) Error() string {
	if e == nil {
		return "<nil>"
	}
	e.mu.Lock()
	cause, initialCloseErr := e.cause, e.initialCloseErr
	e.mu.Unlock()
	if cause == nil && initialCloseErr == nil {
		return "govba: rejected Host transaction cleanup failed"
	}
	if initialCloseErr == nil {
		return cause.Error()
	}
	cleanupErr := fmt.Errorf("close rejected idempotent transaction: %w", initialCloseErr)
	return errors.Join(cause, cleanupErr).Error()
}

// Unwrap preserves errors.Is/errors.As for the original Begin/validation and
// first cleanup errors.
func (e *HostArgumentTransactionRejectedCleanupError) Unwrap() []error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	causes := make([]error, 0, 2)
	if e.cause != nil {
		causes = append(causes, e.cause)
	}
	if e.initialCloseErr != nil {
		causes = append(causes, e.initialCloseErr)
	}
	return causes
}

// RetryCleanup retries Close on the retained rejected transaction. A nil
// result means the cleanup obligation has been discharged. Once successful,
// later calls are no-ops and never invoke Close again.
func (e *HostArgumentTransactionRejectedCleanupError) RetryCleanup() error {
	if e == nil {
		return fmt.Errorf("%w: nil rejected cleanup error", ErrInvalidHostArgumentTransaction)
	}
	e.mu.Lock()
	if e.transferred {
		e.mu.Unlock()
		return ErrHostArgumentTransactionCleanupTransferred
	}
	if e.cleanupInProgress || e.transferInProgress {
		e.mu.Unlock()
		return ErrHostArgumentTransactionCleanupInProgress
	}
	tx := e.transaction
	if isNilInterface(tx) {
		complete := e.cleanupComplete
		e.mu.Unlock()
		if complete {
			return nil
		}
		return fmt.Errorf("%w: rejected transaction cleanup handle is missing", ErrInvalidHostArgumentTransaction)
	}
	e.cleanupInProgress = true
	e.mu.Unlock()

	closeErr := closeHostArgumentTransaction(tx)

	e.mu.Lock()
	e.cleanupInProgress = false
	if closeErr == nil {
		e.transaction = nil
		e.cleanupComplete = true
	}
	e.mu.Unlock()
	if closeErr != nil {
		return fmt.Errorf("retry rejected idempotent transaction cleanup: %w", closeErr)
	}
	return nil
}

// TransferCleanupTo moves the cleanup obligation into an EvaluationContext.
// The owner callback is registered without holding the error's state mutex:
// owner implementations may call back into this error while registering.
func (e *HostArgumentTransactionRejectedCleanupError) TransferCleanupTo(owner HostArgumentTransactionCleanupOwner) error {
	if e == nil {
		return fmt.Errorf("%w: nil rejected cleanup error", ErrInvalidHostArgumentTransaction)
	}
	if isNilInterface(owner) {
		return fmt.Errorf("%w: cleanup owner is required", ErrInvalidHostArgumentTransaction)
	}
	e.mu.Lock()
	if e.transferred {
		e.mu.Unlock()
		return ErrHostArgumentTransactionCleanupTransferred
	}
	if e.cleanupInProgress || e.transferInProgress {
		e.mu.Unlock()
		return ErrHostArgumentTransactionCleanupInProgress
	}
	if isNilInterface(e.transaction) {
		complete := e.cleanupComplete
		e.mu.Unlock()
		if complete {
			return nil
		}
		return fmt.Errorf("%w: rejected transaction cleanup handle is missing", ErrInvalidHostArgumentTransaction)
	}
	e.transferInProgress = true
	e.mu.Unlock()

	// The owner may retain the callback and still return an error or panic.
	// Keep it inert until registration has returned successfully so a failed
	// transfer cannot leave two parties believing they own the same Close.
	var activated atomic.Bool
	ownerCleanup := func() error {
		if !activated.Load() {
			return ErrHostArgumentTransactionCleanupInProgress
		}
		return e.retryCleanupFromOwner()
	}
	err := callRetainHostArgumentTransactionCleanup(owner, ownerCleanup)

	e.mu.Lock()
	e.transferInProgress = false
	if err == nil {
		e.transferred = true
		activated.Store(true)
	}
	e.mu.Unlock()
	if err != nil {
		return fmt.Errorf("transfer rejected transaction cleanup: %w", err)
	}
	return nil
}

func callRetainHostArgumentTransactionCleanup(owner HostArgumentTransactionCleanupOwner, cleanup func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("cleanup owner registration panicked: %v", recovered)
		}
	}()
	return owner.RetainHostArgumentTransactionCleanup(cleanup)
}

func (e *HostArgumentTransactionRejectedCleanupError) retryCleanupFromOwner() error {
	if e == nil {
		return fmt.Errorf("%w: nil rejected cleanup error", ErrInvalidHostArgumentTransaction)
	}
	e.mu.Lock()
	if e.cleanupInProgress || e.transferInProgress {
		e.mu.Unlock()
		return ErrHostArgumentTransactionCleanupInProgress
	}
	tx := e.transaction
	if isNilInterface(tx) {
		complete := e.cleanupComplete
		e.mu.Unlock()
		if complete {
			return nil
		}
		return fmt.Errorf("%w: rejected transaction cleanup handle is missing", ErrInvalidHostArgumentTransaction)
	}
	e.cleanupInProgress = true
	e.mu.Unlock()

	closeErr := closeHostArgumentTransaction(tx)

	e.mu.Lock()
	e.cleanupInProgress = false
	if closeErr == nil {
		e.transaction = nil
		e.cleanupComplete = true
	}
	e.mu.Unlock()
	if closeErr != nil {
		return fmt.Errorf("retry rejected idempotent transaction cleanup: %w", closeErr)
	}
	return nil
}

// A coordinator may return a partially initialized handle together with an
// error, or an invalid handle/resolution pair. The caller owns that returned
// handle and must close it before rejecting the response. If Close fails, the
// returned typed error retains the handle and exposes RetryCleanup.
func closeRejectedIdempotentTransaction(tx HostArgumentTransaction, cause error) error {
	if isNilInterface(tx) {
		return cause
	}
	closeErr := closeHostArgumentTransaction(tx)
	if closeErr == nil {
		return cause
	}
	return &HostArgumentTransactionRejectedCleanupError{
		transaction: tx,
		cause:       cause,
		initialCloseErr: closeErr,
	}
}

func closeHostArgumentTransaction(tx HostArgumentTransaction) (closeErr error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if panicErr, ok := recovered.(error); ok {
				closeErr = fmt.Errorf("Close panicked: %w", panicErr)
			} else {
				closeErr = fmt.Errorf("Close panicked: %v", recovered)
			}
		}
	}()
	return tx.Close()
}

func sampleIdempotentCoordinatorIdentity(coordinator HostArgumentTransactionCoordinator) (identity string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			identity = ""
			err = fmt.Errorf("%w: coordinator identity callback panicked: %v", ErrInvalidHostArgumentTransaction, recovered)
		}
	}()
	identity = strings.TrimSpace(coordinator.Identity())
	if identity == "" {
		return "", fmt.Errorf("%w: coordinator identity is empty", ErrInvalidHostArgumentTransaction)
	}
	return identity, nil
}
