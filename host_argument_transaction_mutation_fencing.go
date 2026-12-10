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

// Validate rejects incomplete fencing proofs before entering a Host adapter.
func (f HostArgumentTransactionMutationFence) Validate() error {
	if f.OwnershipToken == "" || f.FencingEpoch == 0 {
		return fmt.Errorf("%w: mutation fence requires an ownership token and positive epoch", ErrInvalidHostArgumentTransaction)
	}
	return nil
}

// HostArgumentTransactionLeaseFencedMutationAdapter is the strong Host boundary
// for recovery writes. ApplyMutationWithLease MUST atomically:
//   1. validate token and epoch against the Host's current accepted owner;
//   2. reject an epoch lower than the Host's durable high-water mark;
//   3. compare current state with ExpectedBefore / ExpectedAfter;
//   4. apply only when ExpectedBefore matches; and
//   5. durably record the accepted epoch with the mutation outcome.
//
// A lease-store check followed by an ordinary ApplyMutation is NOT an
// implementation of this interface's contract. The Host (or a transaction
// coordinator owning the mutated resource) must enforce the fence itself.
type HostArgumentTransactionLeaseFencedMutationAdapter interface {
	ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error)
	ApplyMutationWithLease(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation, HostArgumentTransactionMutationFence) error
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
