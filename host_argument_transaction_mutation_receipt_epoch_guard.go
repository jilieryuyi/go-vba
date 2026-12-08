package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionMutationFencingEpochHighWaterMark exposes the durable
// operation-level epoch allocated by the recovery lease store.
type HostArgumentTransactionMutationFencingEpochHighWaterMark interface {
	CurrentFencingEpoch(context.Context, HostArgumentTransactionOperationRequest) (uint64, error)
}

// hostArgumentTransactionEpochGuardedReceiptStore rejects receipt publications
// whose epoch is not the currently allocated operation epoch. This prevents a
// resumed coordinator from publishing metadata under an obsolete owner epoch.
// Host-side atomic fencing remains mandatory for the actual Host mutation.
type hostArgumentTransactionEpochGuardedReceiptStore struct {
	store HostArgumentTransactionMutationReceiptStore
	highWater HostArgumentTransactionMutationFencingEpochHighWaterMark
}

func (s hostArgumentTransactionEpochGuardedReceiptStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	if s.store == nil { return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: receipt store is required", ErrInvalidHostArgumentTransaction) }
	return s.store.Load(ctx, request, sequence)
}

func (s hostArgumentTransactionEpochGuardedReceiptStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	if ctx == nil || s.store == nil || s.highWater == nil {
		return fmt.Errorf("%w: context, receipt store, and epoch high-water provider are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil { return err }
	current, err := s.highWater.CurrentFencingEpoch(ctx, request)
	if err != nil { return err }
	if receipt.RecoveryFencingEpoch == 0 || receipt.RecoveryFencingEpoch != current {
		return fmt.Errorf("%w: receipt epoch %d, operation high-water %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, receipt.RecoveryFencingEpoch, current)
	}
	if err := ctx.Err(); err != nil { return err }
	return s.store.Save(ctx, request, receipt)
}
