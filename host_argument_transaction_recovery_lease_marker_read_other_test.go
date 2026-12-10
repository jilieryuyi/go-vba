//go:build !linux

package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryLeaseMarkerReaderPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-marker-reader-portable-symlink")
	target := filepath.Join(t.TempDir(), "marker")
	if err := os.WriteFile(target, []byte("foreign marker"), 0600); err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire with symlink marker=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified owner stopped"); err == nil {
		t.Fatal("portable stale cleanup followed symlink marker")
	}
}
