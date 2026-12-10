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

// HostArgumentTransactionMutationReceiptPublicationGuard atomically validates
// the active lease and fencing high-water mark while publishing a receipt.
// Implementations must hold the same cross-process exclusion boundary used by
// lease acquisition and release until publish returns.
type HostArgumentTransactionMutationReceiptPublicationGuard interface {
	PublishReceiptWithActiveRecoveryLease(context.Context, HostArgumentTransactionOperationRequest, string, uint64, func() error) error
}

// HostArgumentTransactionMutationRecoveryLeaseValidator is retained as a
// narrow ownership-inspection contract. Receipt publication requires the
// stronger atomic publication guard above; a preflight-only validator is not
// sufficient to prevent stale-owner writes.
type HostArgumentTransactionMutationRecoveryLeaseValidator interface {
	ValidateActiveRecoveryLease(context.Context, HostArgumentTransactionOperationRequest, string, uint64) error
}

type hostArgumentTransactionEpochGuardedReceiptStore struct {
	store HostArgumentTransactionMutationReceiptStore
	highWater HostArgumentTransactionMutationFencingEpochHighWaterMark
	leaseValidator HostArgumentTransactionMutationRecoveryLeaseValidator
	token string
	epoch uint64
}

func (s hostArgumentTransactionEpochGuardedReceiptStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	if s.store == nil { return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: receipt store is required", ErrInvalidHostArgumentTransaction) }
	return s.store.Load(ctx, request, sequence)
}

func (s hostArgumentTransactionEpochGuardedReceiptStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	if ctx == nil || s.store == nil || s.highWater == nil || s.leaseValidator == nil || s.token == "" || s.epoch == 0 {
		return fmt.Errorf("%w: context, receipt store, lease guard, and epoch high-water provider are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil { return err }
	if receipt.RecoveryFencingEpoch != s.epoch {
		return fmt.Errorf("%w: receipt epoch %d, active owner epoch %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, receipt.RecoveryFencingEpoch, s.epoch)
	}
	publicationGuard, ok := s.leaseValidator.(HostArgumentTransactionMutationReceiptPublicationGuard)
	if !ok {
		return fmt.Errorf("%w: lease store must provide atomic receipt publication fencing", ErrInvalidHostArgumentTransaction)
	}
	return publicationGuard.PublishReceiptWithActiveRecoveryLease(ctx, request, s.token, s.epoch, func() error {
		if err := ctx.Err(); err != nil { return err }
		current, err := s.highWater.CurrentFencingEpoch(ctx, request)
		if err != nil { return err }
		if current != s.epoch {
			return fmt.Errorf("%w: receipt epoch %d, operation high-water %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, s.epoch, current)
		}
		return s.store.Save(ctx, request, receipt)
	})
}
