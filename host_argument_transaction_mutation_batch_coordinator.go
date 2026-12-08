package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionMutationBatchRecoveryCoordinator coordinates
// manifest-backed mutation recovery while the operation is still Prepared.
// It deliberately refuses to mutate Host state after a commit decision.
type HostArgumentTransactionMutationBatchRecoveryCoordinator struct {
	registry HostArgumentTransactionOperationRegistry
	manifestStore HostArgumentTransactionMutationBatchManifestStore
	receiptStore HostArgumentTransactionMutationReceiptStore
	adapter HostArgumentTransactionMutationAdapter
}

func NewHostArgumentTransactionMutationBatchRecoveryCoordinator(
	registry HostArgumentTransactionOperationRegistry,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	receiptStore HostArgumentTransactionMutationReceiptStore,
	adapter HostArgumentTransactionMutationAdapter,
) (*HostArgumentTransactionMutationBatchRecoveryCoordinator, error) {
	if isNilInterface(registry) || isNilInterface(manifestStore) || isNilInterface(receiptStore) || isNilInterface(adapter) {
		return nil, fmt.Errorf("%w: registry, manifest store, receipt store, and adapter are required", ErrInvalidHostArgumentTransaction)
	}
	return &HostArgumentTransactionMutationBatchRecoveryCoordinator{
		registry: registry, manifestStore: manifestStore, receiptStore: receiptStore, adapter: adapter,
	}, nil
}

// RecoverPreparedBatch resumes mutations in sequence order. The immutable
// manifest is verified and made durable before any Host mutation is attempted.
// Only Prepared operations are eligible; CommitDecided/Unknown/terminal
// operations require their dedicated operation-level recovery path.
func (c *HostArgumentTransactionMutationBatchRecoveryCoordinator) RecoverPreparedBatch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutations []HostArgumentTransactionMutation,
) ([]HostArgumentTransactionMutationReceipt, HostArgumentTransactionMutationBatchAudit, error) {
	if c == nil || isNilInterface(c.registry) || isNilInterface(c.manifestStore) || isNilInterface(c.receiptStore) || isNilInterface(c.adapter) {
		return nil, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: batch recovery coordinator is required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return nil, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return nil, HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, HostArgumentTransactionMutationBatchAudit{}, err
	}
	resolution, err := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		return nil, HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, resolution); err != nil {
		return nil, HostArgumentTransactionMutationBatchAudit{}, err
	}
	if resolution.State != HostArgumentTransactionResolutionPrepared {
		return nil, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: batch mutation recovery requires Prepared; got %q", ErrInvalidHostArgumentTransactionState, resolution.State)
	}
	receipts, reconcileErr := ReconcileHostArgumentTransactionMutationsWithManifest(
		ctx, c.manifestStore, c.receiptStore, request, mutations, c.adapter,
	)
	audit, auditErr := AuditHostArgumentTransactionMutationBatch(
		ctx, c.registry, c.manifestStore, c.receiptStore, request,
	)
	if reconcileErr != nil || auditErr != nil {
		return receipts, audit, fmt.Errorf("batch recovery: %w", joinHostArgumentTransactionMutationBatchErrors(reconcileErr, auditErr))
	}
	return receipts, audit, nil
}

func joinHostArgumentTransactionMutationBatchErrors(first, second error) error {
	if first == nil { return second }
	if second == nil { return first }
	return fmt.Errorf("%v; audit: %w", first, second)
}
