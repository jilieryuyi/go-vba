package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionStagedPayloadPublishFunc publishes a previously
// persisted payload. Implementations must be idempotent by OperationID and
// must return the same durable result token for the same publication.
type HostArgumentTransactionStagedPayloadPublishFunc func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload) (string, error)

// RecoverStagedHostArgumentTransactionCommit validates the durable mutation
// batch and replayable payload before delegating publication to the operation
// recovery coordinator. It never reruns VBA or reapplies individual mutations.
func RecoverStagedHostArgumentTransactionCommit(
	ctx context.Context,
	registry HostArgumentTransactionOperationRegistry,
	payloadStore HostArgumentTransactionStagingStore,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	receiptStore HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	publish HostArgumentTransactionStagedPayloadPublishFunc,
) (HostArgumentTransactionResolution, HostArgumentTransactionMutationBatchAudit, error) {
	if ctx == nil || isNilInterface(registry) || isNilInterface(payloadStore) ||
		isNilInterface(manifestStore) || isNilInterface(receiptStore) || publish == nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{},
			fmt.Errorf("%w: context, stores, registry, and publisher are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, err
	}

	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, registry, manifestStore, receiptStore, request)
	if err != nil {
		return audit.Resolution, audit, err
	}
	if audit.Progress.Status != HostArgumentTransactionMutationBatchApplied {
		return audit.Resolution, audit, fmt.Errorf("%w: staged commit recovery requires every mutation Applied", ErrInvalidHostArgumentTransactionState)
	}
	payload, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request)
	if err != nil {
		return audit.Resolution, audit, err
	}
	// Loading the payload and manifest may involve slow durable I/O. Recheck
	// cancellation after that boundary so an expired recovery request cannot
	// proceed into the publication coordinator.
	if err := ctx.Err(); err != nil {
		return audit.Resolution, audit, err
	}

	coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		return audit.Resolution, audit, err
	}
	resolution, err := coordinator.RecoverCommitDecision(ctx, request, func(
		publishCtx context.Context,
		publishRequest HostArgumentTransactionOperationRequest,
	) (string, error) {
		if publishRequest.OperationID != request.OperationID ||
			publishRequest.DomainIdentity != request.DomainIdentity ||
			publishRequest.Fingerprint != request.Fingerprint {
			return "", ErrHostArgumentTransactionFingerprintMismatch
		}
		return publish(publishCtx, publishRequest, payload)
	})
	if err != nil {
		return resolution, audit, err
	}
	finalAudit, auditErr := AuditHostArgumentTransactionMutationBatch(ctx, registry, manifestStore, receiptStore, request)
	if auditErr != nil {
		return resolution, finalAudit, auditErr
	}
	return resolution, finalAudit, nil
}
