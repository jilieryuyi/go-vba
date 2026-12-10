package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionMutationFence is the ownership proof presented at
// the Host side-effect boundary. Token identifies the lease instance; Epoch
// is the monotonically increasing operation epoch. The Host must validate
// both as part of the same atomic operation that compares and applies state.
type HostArgumentTransactionMutationFence struct {
	OwnershipToken string
	FencingEpoch uint64
}

// NewHostArgumentTransactionMutationFence derives the proof from an acquired
// recovery lease. It intentionally requires both providers; callers cannot
// manufacture a valid lease-backed fence from an epoch alone.
func NewHostArgumentTransactionMutationFence(
	lease HostArgumentTransactionMutationBatchRecoveryLease,
) (HostArgumentTransactionMutationFence, error) {
	if isNilInterface(lease) {
		return HostArgumentTransactionMutationFence{}, fmt.Errorf("%w: recovery lease is required", ErrInvalidHostArgumentTransaction)
	}
	tokenProvider, hasToken := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider)
	epochProvider, hasEpoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	if !hasToken || !hasEpoch {
		return HostArgumentTransactionMutationFence{}, fmt.Errorf("%w: recovery lease must expose both ownership token and fencing epoch", ErrInvalidHostArgumentTransaction)
	}
	fence := HostArgumentTransactionMutationFence{
		OwnershipToken: tokenProvider.OwnershipToken(),
		FencingEpoch: epochProvider.FencingEpoch(),
	}
	if err := fence.Validate(); err != nil {
		return HostArgumentTransactionMutationFence{}, err
	}
	return fence, nil
}

// Validate rejects incomplete fencing proofs before entering a Host adapter.
func (f HostArgumentTransactionMutationFence) Validate() error {
	if f.OwnershipToken == "" || f.FencingEpoch == 0 {
		return fmt.Errorf("%w: mutation fence requires an ownership token and positive epoch", ErrInvalidHostArgumentTransaction)
	}
	return nil
}

type hostArgumentTransactionFencedMutationAdapter struct {
	adapter HostArgumentTransactionLeaseFencedMutationAdapter
	fence HostArgumentTransactionMutationFence
}

func (a hostArgumentTransactionFencedMutationAdapter) FencingEpoch() uint64 { return a.fence.FencingEpoch }

func (a hostArgumentTransactionFencedMutationAdapter) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	return a.adapter.ObserveMutation(ctx, request, mutation)
}

func (a hostArgumentTransactionFencedMutationAdapter) ApplyMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) error {
	return a.adapter.ApplyMutationWithLease(ctx, request, mutation, a.fence.OwnershipToken, a.fence.FencingEpoch)
}

// ReconcileHostArgumentTransactionMutationWithFence is the fenced counterpart
// of ReconcileHostArgumentTransactionMutation. It refuses adapters that only
// expose the legacy conditional-write method, preventing recovery callers
// from mistaking a preflight lease check for an atomic Host-side fence.
func ReconcileHostArgumentTransactionMutationWithFence(
	ctx context.Context,
	store HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	adapter HostArgumentTransactionLeaseFencedMutationAdapter,
	fence HostArgumentTransactionMutationFence,
) (HostArgumentTransactionMutationReceipt, error) {
	if isNilInterface(adapter) {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: fenced Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	if err := fence.Validate(); err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	return ReconcileHostArgumentTransactionMutation(
		ctx, store, request, mutation,
		hostArgumentTransactionFencedMutationAdapter{adapter: adapter, fence: fence},
	)
}

// ReconcileHostArgumentTransactionMutationsWithFence executes a validated
// dependency-ordered batch through the atomic Host fencing boundary.
func ReconcileHostArgumentTransactionMutationsWithFence(
	ctx context.Context,
	store HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	mutations []HostArgumentTransactionMutation,
	adapter HostArgumentTransactionLeaseFencedMutationAdapter,
	fence HostArgumentTransactionMutationFence,
) ([]HostArgumentTransactionMutationReceipt, error) {
	if isNilInterface(adapter) {
		return nil, fmt.Errorf("%w: fenced Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	if err := fence.Validate(); err != nil {
		return nil, err
	}
	return ReconcileHostArgumentTransactionMutations(
		ctx, store, request, mutations,
		hostArgumentTransactionFencedMutationAdapter{adapter: adapter, fence: fence},
	)
}
