package govba

import (
	"context"
	"errors"
	"testing"
)

func TestRecoveryEpochPersistsAcrossStoreReopenAndNeverReusesReleasedEpoch(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "epoch-survives-store-reopen")

	firstStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	firstLease, err := firstStore.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	firstToken := firstLease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := firstLease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if firstEpoch == 0 {
		t.Fatal("first acquisition returned zero fencing epoch")
	}
	if err := firstLease.Release(); err != nil {
		t.Fatal(err)
	}

	// Reopen the store as a new process would. The durable high-water must
	// survive reconstruction of all in-memory store state.
	reopened, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := reopened.CurrentFencingEpoch(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if persisted != firstEpoch {
		t.Fatalf("reopened high-water=%d; want %d", persisted, firstEpoch)
	}

	secondLease, err := reopened.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	secondToken := secondLease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	secondEpoch := secondLease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch != firstEpoch+1 {
		t.Fatalf("second epoch=%d; want %d (no reuse)", secondEpoch, firstEpoch+1)
	}

	if err := reopened.ValidateActiveRecoveryLease(context.Background(), request, firstToken, firstEpoch); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("old owner validation error=%v; want stale epoch", err)
	}
	if err := secondLease.Release(); err != nil {
		t.Fatal(err)
	}
	if err := reopened.ValidateActiveRecoveryLease(context.Background(), request, secondToken, secondEpoch); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("released owner validation error=%v; want stale epoch", err)
	}
}
