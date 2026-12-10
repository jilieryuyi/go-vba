package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestReceiptPublicationHoldsRecoveryGateAcrossDurableSave(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "receipt-publication-gate")
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(t.TempDir(), "leases"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	lease, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	guard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: token, epoch: epoch,
	}
	condition, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, condition)

	publishEntered := make(chan struct{})
	allowPublish := make(chan struct{})
	publishDone := make(chan error, 1)
	go func() {
		publishDone <- leaseStore.PublishReceiptWithActiveRecoveryLease(ctx, request, token, epoch, func() error {
			close(publishEntered)
			<-allowPublish
			return receiptStore.Save(ctx, request, receipt)
		})
	}()
	<-publishEntered

	releaseDone := make(chan error, 1)
	go func() { releaseDone <- lease.Release() }()
	select {
	case err := <-releaseDone:
		t.Fatalf("lease release crossed in-flight receipt publication: %v", err)
	case <-time.After(40 * time.Millisecond):
		// Release must wait for the same cross-process gate.
	}
	close(allowPublish)
	if err := <-publishDone; err != nil { t.Fatalf("atomic receipt publication: %v", err) }
	if err := <-releaseDone; err != nil { t.Fatalf("release after publication: %v", err) }

	successor, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer successor.Release()
	successorEpoch := successor.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if successorEpoch != epoch+1 { t.Fatalf("successor epoch=%d; want %d", successorEpoch, epoch+1) }

	if err := guard.Save(ctx, request, receipt); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("old guarded store save=%v; want stale epoch rejection", err)
	}
	persisted, err := receiptStore.Load(ctx, request, receipt.Sequence)
	if err != nil { t.Fatal(err) }
	if persisted.RecoveryFencingEpoch != epoch {
		t.Fatalf("receipt epoch=%d; stale owner must not overwrite successor state (epoch %d)", persisted.RecoveryFencingEpoch, successorEpoch)
	}
}
