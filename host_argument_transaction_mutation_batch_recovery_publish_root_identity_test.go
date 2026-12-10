package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishReceiptRejectsReplacementRootBeforeCreatingGate(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "publish-root-replacement-before-gate")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	provider := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider)
	epochProvider := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)

	original := filepath.Join(parent, "leases-original")
	if err := os.Rename(root, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, provider.OwnershipToken(),
		epochProvider.FencingEpoch(), func() error {
			published = true
			return nil
		},
	)
	if err == nil {
		t.Fatal("receipt publication accepted a replaced recovery root")
	}
	if published {
		t.Fatal("receipt publisher ran after recovery root replacement")
	}
	gatePath := store.gatePath(request)
	if _, err := os.Lstat(gatePath); !os.IsNotExist(err) {
		t.Fatalf("replacement root was touched by gate creation: %v", err)
	}

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, root); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("release after restoring original root: %v", err)
	}
}
