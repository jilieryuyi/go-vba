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

// HostArgumentTransactionAtomicMutationStore is the resource-owner transaction
// contract used by the reusable Host adapter below. Implementations must commit
// all of the following in one durable transaction:
//   1. validate fence.OwnershipToken as the current owner for this operation;
//   2. reject fence.FencingEpoch below the operation's durable epoch high-water;
//   3. advance the high-water to fence.FencingEpoch when it is newer;
//   4. deduplicate idempotencyKey and return the original outcome for repeats;
//   5. compare authoritative state with ExpectedBefore/ExpectedAfter and apply
//      the mutation only when the compare succeeds.
//
// A database transaction, document-store transaction, or equivalent Host-owned
// serialization primitive is required. A process-local mutex or preflight check
// followed by a separate Host write does not satisfy this contract.
type HostArgumentTransactionAtomicMutationStore interface {
    ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error)
    ApplyMutationAtomically(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation, string, HostArgumentTransactionMutationFence) error
}

// HostArgumentTransactionAtomicMutationAdapter centralizes idempotency-key
// derivation and fence validation before delegating to the Host-owned atomic
// transaction. The store remains responsible for durable atomicity.
type HostArgumentTransactionAtomicMutationAdapter struct {
    store HostArgumentTransactionAtomicMutationStore
}

// NewHostArgumentTransactionAtomicMutationAdapter creates the reusable adapter
// for a Host store that implements the atomic mutation contract.
func NewHostArgumentTransactionAtomicMutationAdapter(store HostArgumentTransactionAtomicMutationStore) (*HostArgumentTransactionAtomicMutationAdapter, error) {
    if isNilInterface(store) {
        return nil, fmt.Errorf("%w: atomic Host mutation store is required", ErrInvalidHostArgumentTransaction)
    }
    return &HostArgumentTransactionAtomicMutationAdapter{store: store}, nil
}

func (a *HostArgumentTransactionAtomicMutationAdapter) ObserveMutation(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	if a == nil || isNilInterface(a.store) {
		return HostArgumentTransactionStateCondition{}, fmt.Errorf("%w: atomic Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return HostArgumentTransactionStateCondition{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionStateCondition{}, fmt.Errorf("%w: invalid operation request: %w", ErrInvalidHostArgumentTransaction, err)
	}
	if err := validateReconciliationMutation(mutation); err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	return a.store.ObserveMutation(ctx, request, mutation)
}

func (a *HostArgumentTransactionAtomicMutationAdapter) ApplyMutationWithLease(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, token string, epoch uint64) error {
    if a == nil || isNilInterface(a.store) {
        return fmt.Errorf("%w: atomic Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
    }
    if ctx == nil {
        return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
    }
    if err := ctx.Err(); err != nil { return err }
    fence := HostArgumentTransactionMutationFence{OwnershipToken: token, FencingEpoch: epoch}
    if err := fence.Validate(); err != nil { return err }
    if err := request.Validate(); err != nil { return fmt.Errorf("%w: invalid operation request: %w", ErrInvalidHostArgumentTransaction, err) }
    if err := validateReconciliationMutation(mutation); err != nil { return err }
    idempotencyKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
    if err != nil { return err }
    return a.store.ApplyMutationAtomically(ctx, request, mutation, idempotencyKey, fence)
}

var _ HostArgumentTransactionLeaseFencedMutationAdapter = (*HostArgumentTransactionAtomicMutationAdapter)(nil)
