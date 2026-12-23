package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionAtomicFencedMutationAdapter is the preferred Host
// contract for durable mutation recovery. The Host must atomically:
//   - durably advance the operation's fencing high-water when a lease is acquired;
//   - reject a fencing epoch below the operation's accepted high-water mark;
//   - deduplicate the supplied idempotency key;
//   - compare the authoritative state with ExpectedBefore/ExpectedAfter;
//   - apply the mutation and persist its idempotency receipt in one Host-side
//     transaction (or an equivalent atomic primitive).
//
// A repeated key with the same operation must return the prior successful
// outcome without repeating the external effect. Reuse of a key for different
// mutation content must be rejected. The key is derived by GoVBA from
// DomainIdentity, OperationID, Fingerprint, and Sequence. The Host must also
// serialize AdvanceFencingEpoch with mutation application.
type HostArgumentTransactionAtomicFencedMutationAdapter interface {
	ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error)
	ApplyMutationWithIdempotencyKeyAndFencingEpoch(
		context.Context,
		HostArgumentTransactionOperationRequest,
		HostArgumentTransactionMutation,
		string,
		uint64,
	) error
	// AdvanceFencingEpoch durably publishes the lease epoch even when recovery
	// has no business mutation to apply (for example, all receipts are Applied).
	// It must serialize with ApplyMutationWithIdempotencyKeyAndFencingEpoch.
	AdvanceFencingEpoch(context.Context, HostArgumentTransactionOperationRequest, uint64) error
}

// HostArgumentTransactionAtomicFencedMutationAdapterBridge is both a
// mutation adapter (so it can be passed to the batch coordinator) and a
// fenced mutation adapter. Its unfenced ApplyMutation entry point always
// fails closed; successful writes require a lease-provided fencing epoch.
type HostArgumentTransactionAtomicFencedMutationAdapterBridge interface {
	HostArgumentTransactionMutationAdapter
	HostArgumentTransactionFencedMutationAdapter
	HostArgumentTransactionLeaseFencedMutationAdapter
	HostArgumentTransactionFencingEpochAdvancer
}

// hostArgumentTransactionAtomicFencedMutationAdapterBridge adapts the
// explicit-key Host contract to the coordinator's lease-backed interfaces.
type hostArgumentTransactionAtomicFencedMutationAdapterBridge struct {
	adapter HostArgumentTransactionAtomicFencedMutationAdapter
}

// NewHostArgumentTransactionAtomicFencedMutationAdapterBridge validates and
// wraps a Host adapter that accepts an explicit stable idempotency key. Use
// the returned adapter with the lease-backed mutation batch coordinator.
// This bridge does not implement atomicity itself; those guarantees belong to
// the Host implementation behind the interface.
func NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(
	adapter HostArgumentTransactionAtomicFencedMutationAdapter,
) (HostArgumentTransactionAtomicFencedMutationAdapterBridge, error) {
	if isNilInterface(adapter) {
		return nil, fmt.Errorf("%w: atomic fenced Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	return hostArgumentTransactionAtomicFencedMutationAdapterBridge{adapter: adapter}, nil
}

func validateAtomicFencedMutationBridgeCall(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := request.Validate(); err != nil {
		// A malformed request is an invalid adapter invocation regardless of
		// which individual identity field failed validation. Preserve the
		// specific validation sentinel for callers that need finer diagnosis.
		return fmt.Errorf("%w: invalid operation request: %w", ErrInvalidHostArgumentTransaction, err)
	}
	if err := validateReconciliationMutation(mutation); err != nil {
		return err
	}
	return nil
}

func (a hostArgumentTransactionAtomicFencedMutationAdapterBridge) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	if isNilInterface(a.adapter) {
		return HostArgumentTransactionStateCondition{}, fmt.Errorf("%w: atomic fenced Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	if err := validateAtomicFencedMutationBridgeCall(ctx, request, mutation); err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	observed, err := a.adapter.ObserveMutation(ctx, request, mutation)
	if err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	if err := validateHostArgumentTransactionStateCondition(observed); err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	return observed, nil
}

// ApplyMutation deliberately refuses the unfenced coordinator path. A
// bridge created from an atomic Host adapter must only be used with the
// lease-backed coordinator, which supplies a positive fencing epoch.
func (a hostArgumentTransactionAtomicFencedMutationAdapterBridge) ApplyMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) error {
	if err := validateAtomicFencedMutationBridgeCall(ctx, request, mutation); err != nil {
		return err
	}
	return fmt.Errorf("%w: atomic fenced Host adapter requires lease-backed recovery and a fencing epoch", ErrInvalidHostArgumentTransaction)
}

// AdvanceFencingEpoch publishes the active lease epoch at the Host
// boundary. The Host implementation must serialize this with mutation apply
// so requests from a delayed former owner are rejected after this returns.
func (a hostArgumentTransactionAtomicFencedMutationAdapterBridge) AdvanceFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	epoch uint64,
) error {
	if isNilInterface(a.adapter) {
		return fmt.Errorf("%w: atomic fenced Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := request.Validate(); err != nil {
		return err
	}
	if epoch == 0 {
		return fmt.Errorf("%w: positive Host mutation fencing epoch is required", ErrInvalidHostArgumentTransaction)
	}
	if err := a.adapter.AdvanceFencingEpoch(ctx, request, epoch); err != nil {
		return err
	}
	return ctx.Err()
}

// ApplyMutationWithLease adapts the lease-fenced recovery path to the explicit
// idempotency-key Host contract. The Host adapter enforces the epoch high-water
// mark; the ownership token is still required so an unleased caller cannot use
// this entry point.
func (a hostArgumentTransactionAtomicFencedMutationAdapterBridge) ApplyMutationWithLease(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	token string,
	epoch uint64,
) error {
	if token == "" {
		return fmt.Errorf("%w: recovery lease ownership token is required", ErrInvalidHostArgumentTransaction)
	}
	return a.ApplyMutationWithFencingEpoch(ctx, request, mutation, epoch)
}

func (a hostArgumentTransactionAtomicFencedMutationAdapterBridge) ApplyMutationWithFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	epoch uint64,
) error {
	if isNilInterface(a.adapter) {
		return fmt.Errorf("%w: atomic fenced Host mutation adapter is required", ErrInvalidHostArgumentTransaction)
	}
	if err := validateAtomicFencedMutationBridgeCall(ctx, request, mutation); err != nil {
		return err
	}
	if epoch == 0 {
		return fmt.Errorf("%w: positive Host mutation fencing epoch is required", ErrInvalidHostArgumentTransaction)
	}
	key, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil {
		return err
	}
	if err := a.adapter.ApplyMutationWithIdempotencyKeyAndFencingEpoch(ctx, request, mutation, key, epoch); err != nil {
		return err
	}
	// The Host may finish an atomic commit just as cancellation is requested.
	// Propagate cancellation so the coordinator reconciles via the stable key
	// instead of assuming the caller observed a definitive success.
	return ctx.Err()
}

var (
	_ HostArgumentTransactionAtomicFencedMutationAdapterBridge = hostArgumentTransactionAtomicFencedMutationAdapterBridge{}
)
