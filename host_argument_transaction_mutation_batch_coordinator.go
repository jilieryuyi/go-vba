package govba

import (
	"context"
	"errors"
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
	leaseStore HostArgumentTransactionMutationBatchRecoveryLeaseStore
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

// NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore creates a coordinator that
// serializes recovery for each operation across processes. The lease store must
// be durable and shared by every process that can mutate the same Host domain.
func NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
	registry HostArgumentTransactionOperationRegistry,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	receiptStore HostArgumentTransactionMutationReceiptStore,
	adapter HostArgumentTransactionMutationAdapter,
	leaseStore HostArgumentTransactionMutationBatchRecoveryLeaseStore,
) (*HostArgumentTransactionMutationBatchRecoveryCoordinator, error) {
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, receiptStore, adapter)
	if err != nil { return nil, err }
	if isNilInterface(leaseStore) { return nil, fmt.Errorf("%w: recovery lease store is required", ErrInvalidHostArgumentTransaction) }
	if _, ok := leaseStore.(HostArgumentTransactionMutationFencingEpochHighWaterMark); !ok {
		return nil, fmt.Errorf("%w: lease store must expose a durable operation fencing epoch high-water mark", ErrInvalidHostArgumentTransaction)
	}
	if _, ok := leaseStore.(HostArgumentTransactionMutationRecoveryLeaseValidator); !ok {
		return nil, fmt.Errorf("%w: lease store must validate active recovery lease ownership", ErrInvalidHostArgumentTransaction)
	}
	if _, ok := registry.(HostArgumentTransactionFencedOperationRegistry); !ok {
		return nil, fmt.Errorf("%w: lease-backed recovery requires an operation registry with atomic fencing-epoch transitions", ErrInvalidHostArgumentTransaction)
	}
	if _, ok := adapter.(HostArgumentTransactionFencedMutationAdapter); !ok {
		return nil, fmt.Errorf("%w: lease-backed recovery requires a Host-enforced fenced mutation adapter", ErrInvalidHostArgumentTransaction)
	}
	if _, ok := adapter.(HostArgumentTransactionFencingEpochAdvancer); !ok {
		return nil, fmt.Errorf("%w: lease-backed recovery requires a Host-side fencing epoch advancement barrier", ErrInvalidHostArgumentTransaction)
	}
	coordinator.leaseStore = leaseStore
	return coordinator, nil
}

func (c *HostArgumentTransactionMutationBatchRecoveryCoordinator) acquireRecoveryLease(ctx context.Context, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchRecoveryLease, error) {
	if c.leaseStore == nil { return nil, nil }
	if ctx == nil { return nil, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return nil, err }
	lease, err := c.leaseStore.Acquire(ctx, request)
	if err != nil { return nil, err }
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, lease.Release())
	}
	return lease, nil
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
	if c == nil { return nil, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: batch recovery coordinator is required", ErrInvalidHostArgumentTransaction) }
	lease, err := c.acquireRecoveryLease(ctx, request)
	if err != nil { return nil, HostArgumentTransactionMutationBatchAudit{}, err }
	active := c
	if lease != nil {
		provider, ok := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
		tokenProvider, tokenOK := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider)
		if !ok || provider.FencingEpoch() == 0 || !tokenOK || tokenProvider.OwnershipToken() == "" {
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(fmt.Errorf("%w: lease does not expose a positive Host-verifiable fencing epoch", ErrInvalidHostArgumentTransaction), lease.Release())
		}
		validator := c.leaseStore.(HostArgumentTransactionMutationRecoveryLeaseValidator)
		highWater := c.leaseStore.(HostArgumentTransactionMutationFencingEpochHighWaterMark)
		fencedRegistry := c.registry.(HostArgumentTransactionFencedOperationRegistry)
		if err := validator.ValidateActiveRecoveryLease(ctx, request, tokenProvider.OwnershipToken(), provider.FencingEpoch()); err != nil {
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
		}
		currentEpoch, err := highWater.CurrentFencingEpoch(ctx, request)
		if err != nil || currentEpoch != provider.FencingEpoch() {
			if err == nil { err = ErrHostArgumentTransactionMutationReceiptStaleEpoch }
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
		}
		if _, err := fencedRegistry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, provider.FencingEpoch()); err != nil {
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
		}
		if advancer, ok := c.adapter.(HostArgumentTransactionFencingEpochAdvancer); ok {
			if err := advancer.AdvanceFencingEpoch(ctx, request, provider.FencingEpoch()); err != nil {
				return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
			}
		}
		fenced := c.adapter.(HostArgumentTransactionFencedMutationAdapter)
		copy := *c
		copy.adapter = hostArgumentTransactionLeaseBoundMutationAdapter{fenced: fenced, epoch: provider.FencingEpoch()}
		copy.receiptStore = hostArgumentTransactionEpochGuardedReceiptStore{store: c.receiptStore, highWater: highWater, leaseValidator: validator, token: tokenProvider.OwnershipToken(), epoch: provider.FencingEpoch()}
		active = &copy
	}
	receipts, audit, recoverErr := active.recoverPreparedBatch(ctx, request, mutations)
	if lease != nil { recoverErr = errors.Join(recoverErr, lease.Release()) }
	return receipts, audit, recoverErr
}

func (c *HostArgumentTransactionMutationBatchRecoveryCoordinator) recoverPreparedBatch(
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
	return errors.Join(first, second)
}

// RecordCommitDecision advances a fully Applied Prepared batch to the
// irreversible CommitDecided state. It is deliberately separate from
// RecoverPreparedBatch so callers cannot accidentally commit a partial batch.
// The registry compare-and-transition is the final concurrency gate.
func (c *HostArgumentTransactionMutationBatchRecoveryCoordinator) RecordCommitDecision(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
) (HostArgumentTransactionResolution, HostArgumentTransactionMutationBatchAudit, error) {
	if c == nil { return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: batch recovery coordinator is required", ErrInvalidHostArgumentTransaction) }
	lease, err := c.acquireRecoveryLease(ctx, request)
	if err != nil { return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, err }
	var decisionErr error
	var resolution HostArgumentTransactionResolution
	var audit HostArgumentTransactionMutationBatchAudit
	if lease != nil {
		epochProvider, epochOK := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
		tokenProvider, tokenOK := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider)
		validator, validatorOK := c.leaseStore.(HostArgumentTransactionMutationRecoveryLeaseValidator)
		highWater, highWaterOK := c.leaseStore.(HostArgumentTransactionMutationFencingEpochHighWaterMark)
		fencedRegistry, registryOK := c.registry.(HostArgumentTransactionFencedOperationRegistry)
		if !epochOK || !tokenOK || !validatorOK || !highWaterOK || !registryOK || epochProvider.FencingEpoch() == 0 || tokenProvider.OwnershipToken() == "" {
			decisionErr = fmt.Errorf("%w: commit decision lease lacks verifiable fencing ownership", ErrInvalidHostArgumentTransaction)
		} else if leaseErr := validator.ValidateActiveRecoveryLease(ctx, request, tokenProvider.OwnershipToken(), epochProvider.FencingEpoch()); leaseErr != nil {
			decisionErr = leaseErr
		} else if currentEpoch, epochErr := highWater.CurrentFencingEpoch(ctx, request); epochErr != nil {
			decisionErr = epochErr
		} else if currentEpoch != epochProvider.FencingEpoch() {
			decisionErr = ErrHostArgumentTransactionMutationReceiptStaleEpoch
		} else if _, advanceErr := fencedRegistry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, epochProvider.FencingEpoch()); advanceErr != nil {
			decisionErr = advanceErr
		} else if advancer, ok := c.adapter.(HostArgumentTransactionFencingEpochAdvancer); ok {
			if advanceErr := advancer.AdvanceFencingEpoch(ctx, request, epochProvider.FencingEpoch()); advanceErr != nil {
				decisionErr = advanceErr
			} else {
				resolution, audit, decisionErr = c.recordCommitDecision(ctx, request, validator, highWater, fencedRegistry, tokenProvider.OwnershipToken(), epochProvider.FencingEpoch())
				audit.RecoveryFencingEpoch = epochProvider.FencingEpoch()
			}
		} else {
			resolution, audit, decisionErr = c.recordCommitDecision(ctx, request, validator, highWater, fencedRegistry, tokenProvider.OwnershipToken(), epochProvider.FencingEpoch())
			audit.RecoveryFencingEpoch = epochProvider.FencingEpoch()
		}
	} else {
		resolution, audit, decisionErr = c.recordCommitDecision(ctx, request, nil, nil, nil, "", 0)
	}
	if lease != nil { decisionErr = errors.Join(decisionErr, lease.Release()) }
	return resolution, audit, decisionErr
}

func (c *HostArgumentTransactionMutationBatchRecoveryCoordinator) recordCommitDecision(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	leaseValidator HostArgumentTransactionMutationRecoveryLeaseValidator,
	highWater HostArgumentTransactionMutationFencingEpochHighWaterMark,
	fencedRegistry HostArgumentTransactionFencedOperationRegistry,
	leaseToken string,
	leaseEpoch uint64,
) (HostArgumentTransactionResolution, HostArgumentTransactionMutationBatchAudit, error) {
	if c == nil || isNilInterface(c.registry) || isNilInterface(c.manifestStore) || isNilInterface(c.receiptStore) {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: batch recovery coordinator is required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, HostArgumentTransactionMutationBatchAudit{}, err
	}
	audit, auditErr := AuditHostArgumentTransactionMutationBatch(ctx, c.registry, c.manifestStore, c.receiptStore, request)
	if auditErr != nil {
		return audit.Resolution, audit, auditErr
	}
	if audit.Resolution.State != HostArgumentTransactionResolutionPrepared {
		return audit.Resolution, audit, fmt.Errorf("%w: commit decision requires Prepared; got %q", ErrInvalidHostArgumentTransactionState, audit.Resolution.State)
	}
	if audit.Progress.Status != HostArgumentTransactionMutationBatchApplied {
		return audit.Resolution, audit, fmt.Errorf("%w: every mutation must be Applied before commit decision", ErrInvalidHostArgumentTransactionState)
	}
	// Auditing reads multiple durable stores. Cancellation may arrive after
	// the final receipt read but before the irreversible registry transition.
	// Recheck at the decision boundary so a cancelled caller cannot publish
	// CommitDecided based on an audit it no longer owns.
	if err := ctx.Err(); err != nil {
		return audit.Resolution, audit, err
	}
	if leaseValidator != nil {
		if leaseEpoch == 0 || leaseToken == "" || highWater == nil { return audit.Resolution, audit, fmt.Errorf("%w: incomplete commit decision fencing capability", ErrInvalidHostArgumentTransaction) }
		if err := leaseValidator.ValidateActiveRecoveryLease(ctx, request, leaseToken, leaseEpoch); err != nil { return audit.Resolution, audit, err }
		currentEpoch, err := highWater.CurrentFencingEpoch(ctx, request)
		if err != nil { return audit.Resolution, audit, err }
		if currentEpoch != leaseEpoch { return audit.Resolution, audit, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	}
	var decided HostArgumentTransactionResolution
	var err error
	if fencedRegistry != nil {
		decided, err = fencedRegistry.CompareAndTransitionWithFencingEpoch(
			request.DomainIdentity, request.OperationID, request.Fingerprint,
			HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "", leaseEpoch,
		)
	} else {
		decided, err = c.registry.CompareAndTransition(
			request.DomainIdentity, request.OperationID, request.Fingerprint,
			HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "",
		)
	}
	if err != nil {
		// Another recovery worker may have won the same Prepared ->
		// CommitDecided CAS after our audit. Resolve that race from fresh
		// durable state instead of reporting a spurious failure to an
		// operation whose commit decision is already safely recorded.
		fresh, auditErr := AuditHostArgumentTransactionMutationBatch(ctx, c.registry, c.manifestStore, c.receiptStore, request)
		if auditErr == nil && fresh.Status == HostArgumentTransactionMutationBatchAuditConsistent &&
			fresh.Progress.Status == HostArgumentTransactionMutationBatchApplied &&
			(fresh.Resolution.State == HostArgumentTransactionResolutionCommitDecided || fresh.Resolution.State == HostArgumentTransactionResolutionCommitted) &&
			fresh.Resolution.CommitDecisionRecorded {
			return fresh.Resolution, fresh, nil
		}
		return decided, audit, errors.Join(err, auditErr)
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, decided); err != nil {
		return decided, audit, err
	}
	audit.Resolution = decided
	return decided, audit, nil
}

// hostArgumentTransactionLeaseBoundMutationAdapter carries the acquired owner
// capability to the Host's atomic mutation boundary. It never treats a local
// lease check as a substitute for Host-side validation.
type hostArgumentTransactionLeaseBoundMutationAdapter struct {
	fenced HostArgumentTransactionFencedMutationAdapter
	epoch uint64
}

func (a hostArgumentTransactionLeaseBoundMutationAdapter) FencingEpoch() uint64 { return a.epoch }

func (a hostArgumentTransactionLeaseBoundMutationAdapter) ObserveMutation(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	return a.fenced.ObserveMutation(ctx, request, mutation)
}

func (a hostArgumentTransactionLeaseBoundMutationAdapter) ApplyMutation(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	if a.epoch == 0 { return fmt.Errorf("%w: empty recovery fencing epoch", ErrInvalidHostArgumentTransaction) }
	return a.fenced.ApplyMutationWithFencingEpoch(ctx, request, mutation, a.epoch)
}
