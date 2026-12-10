package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A store must not silently follow a replaced pathname to a different
// directory after it has captured the original root identity.
func TestRecoveryLeaseStoreRejectsRenamedRootAndReplacementDirectory(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "root-identity-renamed-replacement")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	original := filepath.Join(parent, "leases-original")
	if err := os.Rename(root, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(root, "do-not-touch")
	if err := os.WriteFile(sentinel, []byte("replacement directory"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch followed the replacement root")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire followed the replacement root")
	}
	if err := store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch); err == nil {
		t.Fatal("ValidateActiveRecoveryLease followed the replacement root")
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		store, request, "test verified former owner stopped",
	); err == nil {
		t.Fatal("stale cleanup followed the replacement root")
	}
	if err := lease.Release(); err == nil {
		t.Fatal("Release followed the replacement root")
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "replacement directory" {
		t.Fatalf("replacement sentinel changed: data=%q err=%v", got, err)
	}

	// Restore the exact directory identity and prove the failed Release did
	// not consume the lease object's retry obligation.
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, root); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release after restoring original root identity: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("idempotent Release after successful retry: %v", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful retry left lease marker: %v", err)
	}
}
