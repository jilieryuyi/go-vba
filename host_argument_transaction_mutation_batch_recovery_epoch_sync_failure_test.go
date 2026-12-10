package govba

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
)

func TestRecoveryEpochSyncFailureConsumesEpochWithoutPublishingLease(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-sync-failure-consumes-value")

	var calls atomic.Int32
	injected := errors.New("injected epoch directory sync failure")
	store.syncDir = func(path string) error {
		// Acquire first syncs orphan-temp cleanup, then syncs the renamed
		// epoch counter. Fail only the second durability boundary.
		if calls.Add(1) == 2 {
			return injected
		}
		return syncWALSnapshotDirectory(path)
	}

	if lease, err := store.Acquire(context.Background(), request); !errors.Is(err, injected) {
		if lease != nil {
			_ = lease.Release()
		}
		t.Fatalf("Acquire lease=%v err=%v; want injected epoch sync failure", lease, err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed Acquire published a lease marker: %v", err)
	}

	// The rename may already be visible even though directory durability was
	// not confirmed. Never roll the counter back or reuse the uncertain epoch.
	store.syncDir = nil
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatalf("Acquire after ambiguous epoch sync: %v", err)
	}
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if epoch != 2 {
		t.Fatalf("epoch after ambiguous sync failure=%d; want 2 (epoch 1 must not be reused)", epoch)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
}
