package govba

import (
	"context"
	"encoding/binary"
	"os"
	"testing"
)

func TestRecoveryEpochRejectsPersistedZeroHighWater(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		request := newCoordinatorTestRequest(t, "epoch-zero-high-water-read")
		path := hostArgumentTransactionMutationBatchRecoveryEpochPath(store.root, request)
		zero := make([]byte, 8)
		if err := os.WriteFile(path, zero, 0600); err != nil {
			t.Fatal(err)
		}
		if epoch, err := store.CurrentFencingEpoch(context.Background(), request); err == nil || epoch != 0 {
			t.Fatalf("CurrentFencingEpoch()=(%d,%v); want corruption error for persisted zero", epoch, err)
		}
	})

	t.Run("acquire", func(t *testing.T) {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		request := newCoordinatorTestRequest(t, "epoch-zero-high-water-acquire")
		path := hostArgumentTransactionMutationBatchRecoveryEpochPath(store.root, request)
		zero := make([]byte, 8)
		if err := os.WriteFile(path, zero, 0600); err != nil {
			t.Fatal(err)
		}
		lease, err := store.Acquire(context.Background(), request)
		if err == nil {
			if lease != nil {
				_ = lease.Release()
			}
			t.Fatal("Acquire accepted a persisted zero high-water and could reuse epoch 1")
		}
		if lease != nil {
			t.Fatal("Acquire returned a lease after rejecting persisted zero high-water")
		}
		persisted, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if binary.BigEndian.Uint64(persisted) != 0 {
			t.Fatalf("rejected zero high-water was modified: %x", persisted)
		}
		if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
			t.Fatalf("rejected zero high-water published a lease marker: %v", err)
		}
	})
}
