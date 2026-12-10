package govba

import (
	"context"
	"errors"
	"testing"
)

func TestFileRecoveryLeaseReceiptPublicationRejectsSupersededOwner(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-superseded-owner")

	first, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	firstToken := first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}

	second, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	secondToken := second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch <= firstEpoch {
		t.Fatalf("second epoch=%d; must exceed first epoch %d", secondEpoch, firstEpoch)
	}

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, firstToken, firstEpoch,
		func() error {
			published = true
			return nil
		},
	)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("superseded owner publication error=%v; want stale epoch", err)
	}
	if published {
		t.Fatal("superseded owner callback ran; stale receipt may have been published")
	}

	published = false
	if err := store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, secondToken, secondEpoch,
		func() error {
			published = true
			return nil
		},
	); err != nil {
		t.Fatalf("current owner publication: %v", err)
	}
	if !published {
		t.Fatal("current owner callback was not invoked")
	}
}

func TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-publisher-error")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	publisherErr := errors.New("injected receipt journal write failure")
	calls := 0

	err = store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, token, epoch,
		func() error {
			calls++
			return publisherErr
		},
	)
	if !errors.Is(err, publisherErr) {
		t.Fatalf("publication error=%v; want publisher error", err)
	}
	if calls != 1 {
		t.Fatalf("publisher calls=%d; want exactly 1", calls)
	}
}


func TestFileRecoveryLeaseFencedReceiptJournalSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root + "/leases")
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-journal-reopen")
	lease, err := leaseStore.Acquire(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()

	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	journal, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: journal, highWater: leaseStore, leaseValidator: leaseStore,
		token: token, epoch: epoch,
	}
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: epoch,
		State: HostArgumentTransactionMutationReceiptApplying,
	}
	if err := guarded.Save(ctx, request, applying); err != nil {
		t.Fatalf("publish Applying receipt: %v", err)
	}
	applied := applying
	applied.State = HostArgumentTransactionMutationReceiptApplied
	if err := guarded.Save(ctx, request, applied); err != nil {
		t.Fatalf("publish Applied receipt: %v", err)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("load receipt journal after reopen: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(got, applied) {
		t.Fatalf("reopened receipt=%+v; want terminal Applied receipt %+v", got, applied)
	}
}
