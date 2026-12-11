//go:build linux

package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileMutationBatchRecoveryLeaseReleaseRejectsRootReplacementDuringDirectorySync(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	originalRoot := filepath.Join(parent, "leases-original")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-root-replaced-during-release-sync")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	replaced := false
	store.syncDir = func(dir string) error {
		if !replaced {
			replaced = true
			if err := os.Rename(root, originalRoot); err != nil {
				return err
			}
			if err := os.Mkdir(root, 0700); err != nil {
				return err
			}
		}
		return nil
	}

	if err := lease.Release(); err == nil {
		t.Fatal("Release reported durable success after its recovery root was replaced during directory sync")
	}
	if !replaced {
		t.Fatal("directory sync hook did not execute")
	}
	if _, err := os.Stat(filepath.Join(originalRoot, store.operationKey(request)+".recovery-lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("original owner marker should have been unlinked before sync: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement recovery root was unexpectedly modified: %v", entries)
	}

	// Restore the exact original directory identity. The failed Release must
	// remain retryable and sync the directory that actually lost the marker.
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(originalRoot, root); err != nil {
		t.Fatal(err)
	}
	store.syncDir = syncWALSnapshotDirectory
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after restoring original root: %v", err)
	}
}
