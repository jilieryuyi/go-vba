package govba

import (
	"context"
	"fmt"
	"strings"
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
	result, err := coordinator.BeginHostArgumentTransaction(
		ctx, r.DomainIdentity, append([]HostArgumentLocation(nil), r.Locations...),
		r.OperationID, r.Fingerprint,
	)
	if err != nil {
		return HostArgumentTransactionBeginResult{}, err
	}
	if result.Resolution.OperationID != r.OperationID || result.Resolution.Fingerprint != r.Fingerprint {
		return HostArgumentTransactionBeginResult{}, fmt.Errorf("%w: coordinator returned a resolution for a different operation", ErrInvalidHostArgumentTransaction)
	}
	switch result.Resolution.State {
	case HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided:
		if isNilInterface(result.Transaction) {
			return HostArgumentTransactionBeginResult{}, fmt.Errorf("%w: non-terminal idempotent Begin returned no transaction", ErrInvalidHostArgumentTransaction)
		}
	case HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionAborted, HostArgumentTransactionResolutionUnknown:
		if !isNilInterface(result.Transaction) {
			return HostArgumentTransactionBeginResult{}, fmt.Errorf("%w: terminal or unknown idempotent Begin returned a transaction handle", ErrInvalidHostArgumentTransaction)
		}
	default:
		return HostArgumentTransactionBeginResult{}, fmt.Errorf("%w: coordinator returned invalid resolution state %q", ErrInvalidHostArgumentTransactionState, result.Resolution.State)
	}
	return result, nil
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
