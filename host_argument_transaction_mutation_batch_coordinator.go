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
	// fencedAdapter is set instead of adapter by the lease-backed constructor.
	// A lease-backed Host boundary deliberately exposes no unfenced entry
	// point, so it cannot satisfy HostArgumentTransactionMutationAdapter.
	fencedAdapter HostArgumentTransactionLeaseFencedMutationAdapter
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
	adapter HostArgumentTransactionLeaseFencedMutationAdapter,
	leaseStore HostArgumentTransactionMutationBatchRecoveryLeaseStore,
) (*HostArgumentTransactionMutationBatchRecoveryCoordinator, error) {
	if isNilInterface(registry) || isNilInterface(manifestStore) || isNilInterface(receiptStore) || isNilInterface(adapter) {
		return nil, fmt.Errorf("%w: registry, manifest store, receipt store, and adapter are required", ErrInvalidHostArgumentTransaction)
	}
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
	return &HostArgumentTransactionMutationBatchRecoveryCoordinator{
		registry: registry, manifestStore: manifestStore, receiptStore: receiptStore,
		fencedAdapter: adapter, leaseStore: leaseStore,
	}, nil
}

// recoveryFencingEpochAdvancer returns the Host-side fencing barrier when the
// configured adapter exposes one. The barrier is optional so adapters that
// enforce the epoch in their fenced apply path keep working, but a lease-backed
// recovery publishes the acquired epoch whenever the Host can accept it.
func (c *HostArgumentTransactionMutationBatchRecoveryCoordinator) recoveryFencingEpochAdvancer() HostArgumentTransactionFencingEpochAdvancer {
	if c == nil { return nil }
	for _, candidate := range []interface{}{c.fencedAdapter, c.adapter} {
		if isNilInterface(candidate) { continue }
		if advancer, ok := candidate.(HostArgumentTransactionFencingEpochAdvancer); ok { return advancer }
	}
	return nil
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
		fence, fenceErr := NewHostArgumentTransactionMutationFence(lease)
		if fenceErr != nil {
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(fenceErr, lease.Release())
		}
		validator := c.leaseStore.(HostArgumentTransactionMutationRecoveryLeaseValidator)
		highWater := c.leaseStore.(HostArgumentTransactionMutationFencingEpochHighWaterMark)
		fencedRegistry := c.registry.(HostArgumentTransactionFencedOperationRegistry)
		if err := validator.ValidateActiveRecoveryLease(ctx, request, fence.OwnershipToken, fence.FencingEpoch); err != nil {
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
		}
		currentEpoch, err := highWater.CurrentFencingEpoch(ctx, request)
		if err != nil || currentEpoch != fence.FencingEpoch {
			if err == nil { err = ErrHostArgumentTransactionMutationReceiptStaleEpoch }
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
		}
		if _, err := fencedRegistry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, fence.FencingEpoch); err != nil {
			return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
		}
		// The Host must publish the acquired epoch even when no business mutation is
		// left to apply, so a successor cannot be served by a stale Host fence.
		if advancer := c.recoveryFencingEpochAdvancer(); advancer != nil {
			if err := advancer.AdvanceFencingEpoch(ctx, request, fence.FencingEpoch); err != nil {
				return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(err, lease.Release())
			}
		}
		fenced := c.fencedAdapter
		if isNilInterface(fenced) {
			var ok bool
			fenced, ok = c.adapter.(HostArgumentTransactionLeaseFencedMutationAdapter)
			if !ok {
				return nil, HostArgumentTransactionMutationBatchAudit{}, errors.Join(
					fmt.Errorf("%w: lease-backed recovery requires a lease-fenced Host mutation adapter", ErrInvalidHostArgumentTransaction),
					lease.Release(),
				)
			}
		}
		copy := *c
		copy.adapter = hostArgumentTransactionFencedMutationAdapter{adapter: fenced, fence: fence}
		copy.receiptStore = hostArgumentTransactionEpochGuardedReceiptStore{store: c.receiptStore, highWater: highWater, leaseValidator: validator, token: fence.OwnershipToken, epoch: fence.FencingEpoch}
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
	if c == nil || isNilInterface(c.registry) || isNilInterface(c.manifestStore) || isNilInterface(c.receiptStore) || (isNilInterface(c.adapter) && isNilInterface(c.fencedAdapter)) {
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
		fence, fenceErr := NewHostArgumentTransactionMutationFence(lease)
		validator, validatorOK := c.leaseStore.(HostArgumentTransactionMutationRecoveryLeaseValidator)
		highWater, highWaterOK := c.leaseStore.(HostArgumentTransactionMutationFencingEpochHighWaterMark)
		fencedRegistry, registryOK := c.registry.(HostArgumentTransactionFencedOperationRegistry)
		if fenceErr != nil || !validatorOK || !highWaterOK || !registryOK {
			decisionErr = errors.Join(fmt.Errorf("%w: commit decision lease lacks verifiable fencing ownership", ErrInvalidHostArgumentTransaction), fenceErr)
		} else if leaseErr := validator.ValidateActiveRecoveryLease(ctx, request, fence.OwnershipToken, fence.FencingEpoch); leaseErr != nil {
			decisionErr = leaseErr
		} else if currentEpoch, epochErr := highWater.CurrentFencingEpoch(ctx, request); epochErr != nil {
			decisionErr = epochErr
		} else if currentEpoch != fence.FencingEpoch {
			decisionErr = ErrHostArgumentTransactionMutationReceiptStaleEpoch
		} else if _, advanceErr := fencedRegistry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, fence.FencingEpoch); advanceErr != nil {
			decisionErr = advanceErr
		} else if advancer := c.recoveryFencingEpochAdvancer(); advancer != nil {
			if barrierErr := advancer.AdvanceFencingEpoch(ctx, request, fence.FencingEpoch); barrierErr != nil {
				decisionErr = barrierErr
			} else {
				resolution, audit, decisionErr = c.recordCommitDecision(ctx, request, validator, highWater, fencedRegistry, fence.OwnershipToken, fence.FencingEpoch)
				audit.RecoveryFencingEpoch = fence.FencingEpoch
			}
		} else {
			resolution, audit, decisionErr = c.recordCommitDecision(ctx, request, validator, highWater, fencedRegistry, fence.OwnershipToken, fence.FencingEpoch)
			audit.RecoveryFencingEpoch = fence.FencingEpoch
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
