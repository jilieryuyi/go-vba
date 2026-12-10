//go:build linux

package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRecoveryLeaseMarkerReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-marker-reader-symlink")
	target := filepath.Join(t.TempDir(), "marker")
	if err := os.WriteFile(target, []byte("foreign marker"), 0600); err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }

	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire with symlink marker=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified owner stopped"); err == nil {
		t.Fatal("stale cleanup followed symlink marker")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "foreign marker" { t.Fatalf("symlink target changed: %q err=%v", got, err) }
}

func TestRecoveryLeaseMarkerReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-marker-reader-fifo")
	path := store.leasePath(request)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }

	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire with FIFO marker=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified owner stopped"); err == nil {
		t.Fatal("stale cleanup accepted FIFO marker")
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("rejected FIFO marker was removed: %v", err)
	}
}
