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
		return fmt.Errorf("%w: context, receipt store, and epoch high-water provider are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil { return err }
	if receipt.RecoveryFencingEpoch != s.epoch { return fmt.Errorf("%w: receipt epoch %d, active owner epoch %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, receipt.RecoveryFencingEpoch, s.epoch) }
	publish := func() error {
		return s.store.Save(ctx, request, receipt)
	}
	// The file-backed lease store can hold the same cross-process gate used
	// by Acquire/Release while it validates ownership and publishes the
	// receipt. Prefer this atomic path over separate preflight checks.
	if publicationGuard, ok := s.leaseValidator.(hostArgumentTransactionMutationReceiptPublicationGuard); ok {
		leaseStore, concrete := s.leaseValidator.(*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore)
		highWaterStore, sameStore := s.highWater.(*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore)
		if concrete && sameStore && leaseStore == highWaterStore {
			return publicationGuard.PublishReceiptWithActiveRecoveryLease(ctx, request, s.token, s.epoch, publish)
		}
	}
	if err := s.leaseValidator.ValidateActiveRecoveryLease(ctx, request, s.token, s.epoch); err != nil { return err }
	current, err := s.highWater.CurrentFencingEpoch(ctx, request)
	if err != nil { return err }
	if receipt.RecoveryFencingEpoch == 0 || receipt.RecoveryFencingEpoch != current {
		return fmt.Errorf("%w: receipt epoch %d, operation high-water %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, receipt.RecoveryFencingEpoch, current)
	}
	if err := ctx.Err(); err != nil { return err }
	return publish()
}
