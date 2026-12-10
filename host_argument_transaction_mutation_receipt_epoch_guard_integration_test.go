package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// This integration test joins the durable lease epoch counter, active lease
// marker, epoch-guarded receipt writer, and append-only receipt journal. It
// verifies that a recovered successor can advance the same receipt while a
// delayed predecessor is rejected by the real stores.
func TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "receipt-epoch-real-store-takeover")

	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	ctx := context.Background()
	firstLease, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstToken := firstLease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := firstLease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if firstEpoch != 1 { t.Fatalf("first lease epoch=%d; want 1", firstEpoch) }

	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	initial := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	initial.RecoveryFencingEpoch = firstEpoch

	firstGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts,
		highWater: leases,
		leaseValidator: leases,
		token: firstToken,
		epoch: firstEpoch,
	}
	if err := firstGuard.Save(ctx, request, initial); err != nil {
		t.Fatalf("first owner initial receipt: %v", err)
	}

	// Simulate externally verified process death and stale-marker cleanup.
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		leases, request, "integration test confirms predecessor cannot resume",
	); err != nil { t.Fatal(err) }

	secondLease, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer func() {
		if err := secondLease.Release(); err != nil { t.Errorf("release successor lease: %v", err) }
	}()
	secondToken := secondLease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	secondEpoch := secondLease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch != 2 { t.Fatalf("successor lease epoch=%d; want 2", secondEpoch) }

	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }

	stale := initial
	stale.State = HostArgumentTransactionMutationReceiptApplied
	stale.ObservedState = &after
	if err := firstGuard.Save(ctx, request, stale); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("predecessor Save after takeover=%v; want stale epoch", err)
	}

	successorGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts,
		highWater: leases,
		leaseValidator: leases,
		token: secondToken,
		epoch: secondEpoch,
	}
	current := initial
	current.RecoveryFencingEpoch = secondEpoch
	if err := successorGuard.Save(ctx, request, current); err != nil {
		t.Fatalf("successor receipt epoch handoff: %v", err)
	}
	applied := current
	applied.State = HostArgumentTransactionMutationReceiptApplied
	applied.ObservedState = &after
	if err := successorGuard.Save(ctx, request, applied); err != nil {
		t.Fatalf("successor terminal receipt: %v", err)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	got, err := reopened.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if !sameHostArgumentTransactionMutationReceipt(got, applied) {
		t.Fatalf("durable terminal receipt=%+v; want successor result %+v", got, applied)
	}
	if got.RecoveryFencingEpoch != 2 || got.State != HostArgumentTransactionMutationReceiptApplied {
		t.Fatalf("durable receipt state=%q epoch=%d; want applied epoch 2", got.State, got.RecoveryFencingEpoch)
	}
	// The predecessor's stale handle must refuse to remove the successor's
	// marker. The verified stale cleanup already removed its own marker.
	if err := firstLease.Release(); err == nil {
		t.Fatal("predecessor Release unexpectedly accepted a successor marker")
	}
	if err := leases.ValidateActiveRecoveryLease(ctx, request, secondToken, secondEpoch); err != nil {
		t.Fatalf("predecessor release disturbed successor lease: %v", err)
	}
}
