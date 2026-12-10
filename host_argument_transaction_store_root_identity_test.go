package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func replaceTransactionStoreRoot(t *testing.T, root string) {
	t.Helper()
	if err := os.Rename(root, root+".original"); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
}

func TestFileTransactionStoresDetectRootDirectoryReplacement(t *testing.T) {
	t.Run("receipt", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "receipts")
		store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
		if err != nil { t.Fatal(err) }
		if err := store.VerifyRootIdentity(); err != nil { t.Fatalf("initial root check: %v", err) }
		replaceTransactionStoreRoot(t, root)
		if err := store.VerifyRootIdentity(); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("root check error=%v, want replaced", err)
		}
		request := newCoordinatorTestRequest(t, "root-replaced-receipt")
		if _, err := store.journalPrefix(request, 1); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("journal prefix error=%v, want replaced", err)
		}
	})
	t.Run("recovery lease", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "leases")
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { t.Fatal(err) }
		replaceTransactionStoreRoot(t, root)
		if err := store.VerifyRootIdentity(); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("root check error=%v, want replaced", err)
		}
		request := newCoordinatorTestRequest(t, "root-replaced-lease")
		if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("acquire error=%v, want replaced", err)
		}
		if _, err := store.CurrentFencingEpoch(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("current epoch error=%v, want replaced", err)
		}
	})
	t.Run("manifest", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "manifests")
		store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
		if err != nil { t.Fatal(err) }
		replaceTransactionStoreRoot(t, root)
		request := newCoordinatorTestRequest(t, "root-replaced-manifest")
		if _, err := store.path(request); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("manifest path error=%v, want replaced", err)
		}
	})
	t.Run("commit evidence", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "evidence")
		store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
		if err != nil { t.Fatal(err) }
		replaceTransactionStoreRoot(t, root)
		request := newCoordinatorTestRequest(t, "root-replaced-evidence")
		if _, err := store.path(request, 1); !errors.Is(err, ErrHostArgumentTransactionStoreRootReplaced) {
			t.Fatalf("evidence path error=%v, want replaced", err)
		}
	})
}

func TestFileTransactionStoreRootIdentityUnavailable(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	if err := os.Remove(root); err != nil { t.Fatal(err) }
	if err := store.VerifyRootIdentity(); !errors.Is(err, ErrHostArgumentTransactionStoreRootUnavailable) {
		t.Fatalf("root check error=%v, want unavailable", err)
	}
}
