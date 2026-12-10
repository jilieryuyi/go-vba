//go:build linux

package govba

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRecoveryEpochReaderRejectsSymlinkAndPreservesTarget(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-symlink")
	target := filepath.Join(t.TempDir(), "counter")
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, 41)
	if err := os.WriteFile(target, encoded, 0600); err != nil { t.Fatal(err) }
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }

	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch followed a symlink")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a symlink epoch counter")
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed epoch acquisition left lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(encoded) { t.Fatalf("symlink target changed: %x err=%v", got, err) }
}

func TestRecoveryEpochReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-fifo")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }

	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch accepted FIFO")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted FIFO epoch counter")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("epoch FIFO changed: info=%v err=%v", info, err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed FIFO epoch acquisition left lease marker: %v", err)
	}
}

func TestRecoveryEpochReaderAcceptsRegularCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-regular")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, 17)
	if err := os.WriteFile(path, encoded, 0600); err != nil { t.Fatal(err) }
	got, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil || got != 17 { t.Fatalf("epoch=%d err=%v; want 17", got, err) }
}
