package govba

import (
	"context"
	"errors"
	"fmt"
)

// fencedHostArgumentTransactionOperationRegistry adapts the existing recovery
// coordinator to a lease owner's exact, already-published fencing epoch.
type fencedHostArgumentTransactionOperationRegistry struct {
	registry HostArgumentTransactionOperationRegistry
	fenced HostArgumentTransactionFencedOperationRegistry
	epoch uint64
}

func (r *fencedHostArgumentTransactionOperationRegistry) Get(domain string, id HostArgumentTransactionOperationID, fingerprint string) (HostArgumentTransactionResolution, error) {
	return r.registry.Get(domain, id, fingerprint)
}

func (r *fencedHostArgumentTransactionOperationRegistry) Reserve(domain string, id HostArgumentTransactionOperationID, fingerprint string) (HostArgumentTransactionResolution, bool, error) {
	return r.registry.Reserve(domain, id, fingerprint)
}

func (r *fencedHostArgumentTransactionOperationRegistry) CompareAndTransition(domain string, id HostArgumentTransactionOperationID, fingerprint string, expected, next HostArgumentTransactionResolutionState, resultToken string) (HostArgumentTransactionResolution, error) {
	return r.fenced.CompareAndTransitionWithFencingEpoch(domain, id, fingerprint, expected, next, resultToken, r.epoch)
}

// RecoverCommitDecisionWithLease acquires the operation's cross-process lease,
// publishes its fencing epoch, and only then performs Host recovery. The
// publisher must remain idempotent by OperationID. The lease is held until
// the durable registry transition has completed.
func (c *HostArgumentTransactionOperationRecoveryCoordinator) RecoverCommitDecisionWithLease(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	leases HostArgumentTransactionMutationBatchRecoveryLeaseStore,
	publish HostArgumentTransactionRecoveryPublishFunc,
) (resolution HostArgumentTransactionResolution, retErr error) {
	if c == nil || isNilInterface(c.registry) || isNilInterface(leases) || publish == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: coordinator, lease store, and publisher are required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return HostArgumentTransactionResolution{}, err }
	if err := ctx.Err(); err != nil { return HostArgumentTransactionResolution{}, err }

	// A terminal operation needs no lease and must not advance its epoch.
	current, err := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { return HostArgumentTransactionResolution{}, err }
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, current); err != nil {
		return current, err
	}
	if current.State == HostArgumentTransactionResolutionCommitted { return current, nil }
	if current.State != HostArgumentTransactionResolutionCommitDecided &&
		!(current.State == HostArgumentTransactionResolutionUnknown && current.CommitDecisionRecorded) {
		return current, fmt.Errorf("%w: recovery requires CommitDecided or Unknown with a recorded commit decision; got %q", ErrInvalidHostArgumentTransactionState, current.State)
	}

	lease, err := leases.Acquire(ctx, request)
	if err != nil { return current, err }
	if lease == nil { return current, fmt.Errorf("%w: lease store returned a nil lease", ErrInvalidHostArgumentTransaction) }
	defer func() {
		if releaseErr := lease.Release(); releaseErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: release recovery lease: %w", releaseErr))
		}
	}()

	epochProvider, ok := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	if !ok || epochProvider.FencingEpoch() == 0 {
		return current, fmt.Errorf("%w: recovery lease must expose a positive fencing epoch", ErrInvalidHostArgumentTransaction)
	}
	fenced, ok := c.registry.(HostArgumentTransactionFencedOperationRegistry)
	if !ok {
		return current, fmt.Errorf("%w: operation registry does not support fenced recovery", ErrInvalidHostArgumentTransaction)
	}
	epoch := epochProvider.FencingEpoch()
	published, err := fenced.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, epoch)
	if err != nil { return published, err }
	if published.RecoveryFencingEpoch != epoch {
		return published, ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}

	guarded := &fencedHostArgumentTransactionOperationRegistry{
		registry: c.registry,
		fenced: fenced,
		epoch: epoch,
	}
	coordinator := &HostArgumentTransactionOperationRecoveryCoordinator{registry: guarded}
	return coordinator.RecoverCommitDecision(ctx, request, publish)
}
