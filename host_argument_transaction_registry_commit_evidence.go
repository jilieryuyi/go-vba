package govba

import (
	"context"
	"fmt"
	"strings"
)

// HostArgumentTransactionCommitEvidenceRegistry is an optional capability for
// resolving an Unknown operation from Host-authoritative commit evidence.
// Implementations must atomically persist Committed state and the evidence
// binding in one durable registry event.
type HostArgumentTransactionCommitEvidenceRegistry interface {
	ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(
		context.Context,
		HostArgumentTransactionCommitEvidenceVerifier,
		HostArgumentTransactionOperationRequest,
		HostArgumentTransactionMutationBatchManifest,
		HostArgumentTransactionCommitEvidence,
	) (HostArgumentTransactionResolution, error)
}

// ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence verifies the
// Host evidence before acquiring Registry locks, then performs an epoch-CAS
// transition and appends the complete Committed record in one WAL event.
// The Host verifier must validate an immutable, durable evidence reference.
func (r *WALHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(
	ctx context.Context,
	verifier HostArgumentTransactionCommitEvidenceVerifier,
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	evidence HostArgumentTransactionCommitEvidence,
) (HostArgumentTransactionResolution, error) {
	if r == nil || ctx == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: registry and context are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if evidence.Outcome != HostArgumentTransactionCommitOutcomeCommitted {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: only committed Host evidence can resolve Unknown as Committed", ErrInvalidHostArgumentTransactionState)
	}
	// Verification may perform remote I/O. Never invoke it while holding
	// registry or WAL locks; the fencing epoch is checked again under lock.
	if err := VerifyHostArgumentTransactionCommitEvidence(ctx, verifier, request, manifest, evidence, evidence.RecoveryFencingEpoch); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}

	domain := strings.TrimSpace(request.DomainIdentity)
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: domain,
		operationID:    request.OperationID,
	}
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.refreshLocked(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	current, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
	if current.Fingerprint != request.Fingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	if current.State != HostArgumentTransactionResolutionUnknown {
		return current, ErrHostArgumentTransactionStateConflict
	}
	if current.RecoveryFencingEpoch == 0 || current.RecoveryFencingEpoch != evidence.RecoveryFencingEpoch {
		return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	if current.AbortEvidenceAuthority != "" || current.AbortEvidenceReference != "" {
		return current, ErrHostArgumentTransactionStateConflict
	}
	if current.CommitEvidenceAuthority != "" || current.CommitEvidenceReference != "" || current.CommitEvidenceManifestDigest != "" {
		return current, ErrHostArgumentTransactionStateConflict
	}
	if err := ctx.Err(); err != nil {
		return current, err
	}

	current.State = HostArgumentTransactionResolutionCommitted
	current.CommitDecisionRecorded = true
	current.ResultToken = evidence.ResultToken
	current.CommitEvidenceAuthority = evidence.Authority
	current.CommitEvidenceReference = evidence.Reference
	current.CommitEvidenceManifestDigest = strings.ToLower(evidence.ManifestDigest)
	current.CommitEvidenceFencingEpoch = evidence.RecoveryFencingEpoch
	record, err := NewHostArgumentTransactionRegistryRecord(domain, current)
	if err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if _, err := r.wal.Append(record); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	r.operations[key] = current
	return current, nil
}
