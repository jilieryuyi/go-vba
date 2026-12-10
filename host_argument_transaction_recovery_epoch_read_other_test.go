//go:build !linux

package govba

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryEpochReaderPortableRegularCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-portable-regular")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, 23)
	if err := os.WriteFile(path, encoded, 0600); err != nil { t.Fatal(err) }
	got, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil || got != 23 { t.Fatalf("epoch=%d err=%v; want 23", got, err) }
}

func TestRecoveryEpochReaderPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-portable-symlink")
	target := filepath.Join(t.TempDir(), "counter")
	if err := os.WriteFile(target, make([]byte, 8), 0600); err != nil { t.Fatal(err) }
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("portable epoch reader followed symlink")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("portable Acquire accepted symlink epoch counter")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed epoch acquisition left lease marker: %v", err)
	}
}
