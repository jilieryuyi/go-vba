package govba

import (
	"context"
	"errors"
	"fmt"
)

// HostArgumentTransactionMutationBatchAuditStatus describes the relationship
// between the operation registry and its durable mutation manifest/receipts.
type HostArgumentTransactionMutationBatchAuditStatus string

const (
	HostArgumentTransactionMutationBatchAuditConsistent HostArgumentTransactionMutationBatchAuditStatus = "consistent"
	HostArgumentTransactionMutationBatchAuditIncomplete HostArgumentTransactionMutationBatchAuditStatus = "incomplete"
	HostArgumentTransactionMutationBatchAuditConflict HostArgumentTransactionMutationBatchAuditStatus = "conflict"
	HostArgumentTransactionMutationBatchAuditInconsistent HostArgumentTransactionMutationBatchAuditStatus = "inconsistent"
)

// ErrHostArgumentTransactionMutationBatchInconsistent indicates that durable
// operation state contradicts the batch's durable mutation receipts.
var ErrHostArgumentTransactionMutationBatchInconsistent = errors.New("govba: operation registry contradicts mutation batch receipts")

// HostArgumentTransactionMutationBatchAudit is a read-only snapshot. It never
// invokes the Host adapter or changes registry, manifest, or receipt state.
type HostArgumentTransactionMutationBatchAudit struct {
	Resolution HostArgumentTransactionResolution
	Progress HostArgumentTransactionMutationBatchProgress
	RecoveryFencingEpoch uint64
	Status HostArgumentTransactionMutationBatchAuditStatus
	Findings []string
}

// AuditHostArgumentTransactionMutationBatch reads the authoritative operation
// registry and derives batch progress from the immutable manifest and receipts.
// A Committed operation must have every manifest mutation durably Applied.
// A batch with a durable Conflict cannot be reported as successfully committed.
func AuditHostArgumentTransactionMutationBatch(
	ctx context.Context,
	registry HostArgumentTransactionOperationRegistry,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	receiptStore HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
) (HostArgumentTransactionMutationBatchAudit, error) {
	if ctx == nil || isNilInterface(registry) || isNilInterface(manifestStore) || isNilInterface(receiptStore) {
		return HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: context, registry, manifest store, and receipt store are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	resolution, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, resolution); err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	progress, err := LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request)
	if err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	audit := HostArgumentTransactionMutationBatchAudit{
		Resolution: resolution,
		Progress: progress,
		Status: HostArgumentTransactionMutationBatchAuditConsistent,
	}
	for _, receipt := range progress.Receipts { if receipt.RecoveryFencingEpoch > audit.RecoveryFencingEpoch { audit.RecoveryFencingEpoch = receipt.RecoveryFencingEpoch } }
	if resolution.RecoveryFencingEpoch > audit.RecoveryFencingEpoch { audit.RecoveryFencingEpoch = resolution.RecoveryFencingEpoch }
	switch {
	case progress.Status == HostArgumentTransactionMutationBatchConflict:
		audit.Status = HostArgumentTransactionMutationBatchAuditConflict
		audit.Findings = append(audit.Findings, "one or more mutation receipts are in Conflict state")
		if resolution.State == HostArgumentTransactionResolutionCommitted ||
			resolution.State == HostArgumentTransactionResolutionCommitDecided ||
			(resolution.State == HostArgumentTransactionResolutionUnknown && resolution.CommitDecisionRecorded) {
			audit.Status = HostArgumentTransactionMutationBatchAuditInconsistent
			audit.Findings = append(audit.Findings, "operation has an irreversible commit decision while its mutation batch contains a Conflict receipt")
		}
	case (resolution.State == HostArgumentTransactionResolutionCommitted || resolution.State == HostArgumentTransactionResolutionCommitDecided || (resolution.State == HostArgumentTransactionResolutionUnknown && resolution.CommitDecisionRecorded)) && progress.Status != HostArgumentTransactionMutationBatchApplied:
		audit.Status = HostArgumentTransactionMutationBatchAuditInconsistent
		audit.Findings = append(audit.Findings, "operation has an irreversible commit decision but not every manifest mutation has an Applied receipt")
	case progress.Status != HostArgumentTransactionMutationBatchApplied:
		audit.Status = HostArgumentTransactionMutationBatchAuditIncomplete
		audit.Findings = append(audit.Findings, "mutation batch is not fully Applied")
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationBatchAudit{}, err
	}
	if audit.Status == HostArgumentTransactionMutationBatchAuditInconsistent {
		return audit, ErrHostArgumentTransactionMutationBatchInconsistent
	}
	return audit, nil
}
