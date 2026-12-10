//go:build linux

package govba

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRecoveryLeaseOrphanTempCleanupRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-temp-symlink")
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("outside data"), 0600); err != nil { t.Fatal(err) }
	name := ".recovery-lease-" + store.operationKey(request) + "-orphan.tmp"
	path := filepath.Join(root, name)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted symlink orphan temp")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed Acquire left lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside data" { t.Fatalf("symlink target changed: %q err=%v", got, err) }
}

func TestRecoveryLeaseOrphanTempCleanupRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-temp-fifo")
	name := ".recovery-lease-" + store.operationKey(request) + "-orphan.tmp"
	path := filepath.Join(root, name)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted FIFO orphan temp")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("rejected FIFO temp changed: info=%v err=%v", info, err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed Acquire left lease marker: %v", err)
	}
}
