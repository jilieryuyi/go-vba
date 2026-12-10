//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryGateOpenPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "gate-portable-symlink")
	target := filepath.Join(t.TempDir(), "outside-lock")
	if err := os.WriteFile(target, []byte("outside"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, store.gatePath(request)); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("portable Acquire accepted a symlink recovery gate")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("rejected gate left a lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside" { t.Fatalf("outside lock target changed: %q err=%v", got, err) }
}
