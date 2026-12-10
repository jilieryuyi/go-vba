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


// HostArgumentTransactionFencedStagedPayloadPublishFunc publishes the durable
// staged payload under the exact recovery owner. The Host must atomically
// validate token and epoch and publish the payload in the same Host transaction.
type HostArgumentTransactionFencedStagedPayloadPublishFunc func(
	context.Context,
	HostArgumentTransactionOperationRequest,
	HostArgumentTransactionPayload,
	string,
	uint64,
) (string, error)

// RecoverStagedHostArgumentTransactionCommitWithLease is the strict recovery
// entry point for shared Host domains. It verifies the applied mutation batch,
// loads the immutable staged payload, and delegates publication to the
// lease-fenced operation coordinator. The lease remains held until the
// operation registry records Committed or Unknown.
func RecoverStagedHostArgumentTransactionCommitWithLease(
	ctx context.Context,
	registry HostArgumentTransactionOperationRegistry,
	payloadStore HostArgumentTransactionStagingStore,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	receiptStore HostArgumentTransactionMutationReceiptStore,
	leases HostArgumentTransactionMutationBatchRecoveryLeaseStore,
	request HostArgumentTransactionOperationRequest,
	publish HostArgumentTransactionFencedStagedPayloadPublishFunc,
) (HostArgumentTransactionResolution, HostArgumentTransactionMutationBatchAudit, error) {
	if ctx == nil || isNilInterface(registry) || isNilInterface(payloadStore) ||
		isNilInterface(manifestStore) || isNilInterface(receiptStore) ||
		isNilInterface(leases) || publish == nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{},
			fmt.Errorf("%w: context, stores, registry, lease store, and fenced publisher are required", ErrInvalidHostArgumentTransaction)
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
	if audit.Resolution.State != HostArgumentTransactionResolutionCommitDecided &&
		!(audit.Resolution.State == HostArgumentTransactionResolutionUnknown && audit.Resolution.CommitDecisionRecorded) &&
		audit.Resolution.State != HostArgumentTransactionResolutionCommitted {
		return audit.Resolution, audit, fmt.Errorf("%w: staged commit recovery requires CommitDecided or Unknown with a recorded decision; got %q", ErrInvalidHostArgumentTransactionState, audit.Resolution.State)
	}
	if audit.Progress.Status != HostArgumentTransactionMutationBatchApplied {
		return audit.Resolution, audit, fmt.Errorf("%w: staged commit recovery requires every mutation Applied", ErrInvalidHostArgumentTransactionState)
	}
	payload, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request)
	if err != nil {
		return audit.Resolution, audit, err
	}
	if err := ctx.Err(); err != nil {
		return audit.Resolution, audit, err
	}

	coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		return audit.Resolution, audit, err
	}
	resolution, err := coordinator.RecoverCommitDecisionWithLease(ctx, request, leases,
		func(publishCtx context.Context, publishRequest HostArgumentTransactionOperationRequest, token string, epoch uint64) (string, error) {
			if publishRequest.OperationID != request.OperationID ||
				publishRequest.DomainIdentity != request.DomainIdentity ||
				publishRequest.Fingerprint != request.Fingerprint {
				return "", ErrHostArgumentTransactionFingerprintMismatch
			}
			if token == "" || epoch == 0 {
				return "", fmt.Errorf("%w: empty recovery ownership token or fencing epoch", ErrInvalidHostArgumentTransaction)
			}
			return publish(publishCtx, publishRequest, payload, token, epoch)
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


// HostArgumentTransactionStagedPublicationLookupFunc reads the Host's durable
// publication receipt for one stable operation identity. found is true only
// when the Host can prove that the payload was committed; a transport-level
// acknowledgement or an in-memory cache is not sufficient.
type HostArgumentTransactionStagedPublicationLookupFunc func(
	context.Context,
	HostArgumentTransactionOperationRequest,
) (resultToken string, found bool, err error)

// RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup resolves an
// ambiguous prior publication before attempting another publish. The lookup
// runs only after the recovery coordinator has acquired and published the
// current fencing epoch. If the Host already committed the OperationID, its
// durable result token is used to finish the registry transition without
// invoking publish. Otherwise publish runs under the current lease token and
// epoch through RecoverStagedHostArgumentTransactionCommitWithLease.
func RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup(
	ctx context.Context,
	registry HostArgumentTransactionOperationRegistry,
	payloadStore HostArgumentTransactionStagingStore,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	receiptStore HostArgumentTransactionMutationReceiptStore,
	leases HostArgumentTransactionMutationBatchRecoveryLeaseStore,
	request HostArgumentTransactionOperationRequest,
	lookup HostArgumentTransactionStagedPublicationLookupFunc,
	publish HostArgumentTransactionFencedStagedPayloadPublishFunc,
) (HostArgumentTransactionResolution, HostArgumentTransactionMutationBatchAudit, error) {
	if lookup == nil || publish == nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{},
			fmt.Errorf("%w: durable publication lookup and fenced publisher are required", ErrInvalidHostArgumentTransaction)
	}
	return RecoverStagedHostArgumentTransactionCommitWithLease(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(publishCtx context.Context, publishRequest HostArgumentTransactionOperationRequest, payload HostArgumentTransactionPayload, token string, epoch uint64) (string, error) {
			if err := publishCtx.Err(); err != nil { return "", err }
			resultToken, found, err := lookup(publishCtx, publishRequest)
			if err != nil { return "", fmt.Errorf("govba: lookup durable Host publication: %w", err) }
			if found {
				if resultToken == "" {
					return "", fmt.Errorf("%w: Host reported a durable publication without a result token", ErrInvalidHostArgumentTransaction)
				}
				return resultToken, nil
			}
			if resultToken != "" {
				return "", fmt.Errorf("%w: Host publication lookup returned a token without a committed result", ErrInvalidHostArgumentTransaction)
			}
			if err := publishCtx.Err(); err != nil { return "", err }
			return publish(publishCtx, publishRequest, payload, token, epoch)
		},
	)
}
