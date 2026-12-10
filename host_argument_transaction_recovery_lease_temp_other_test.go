//go:build !linux

package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryLeaseOrphanTempCleanupPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-temp-portable-symlink")
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("outside data"), 0600); err != nil { t.Fatal(err) }
	name := ".recovery-lease-" + store.operationKey(request) + "-orphan.tmp"
	path := filepath.Join(root, name)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("portable Acquire accepted symlink orphan temp")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed Acquire left lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside data" { t.Fatalf("symlink target changed: %q err=%v", got, err) }
}
