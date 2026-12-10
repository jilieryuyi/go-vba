package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryEpochIncrementPublishesMonotonicValuesAtPinnedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-write-dirfd")
	first, err := incrementRecoveryEpochAtRoot(root, info, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := incrementRecoveryEpochAtRoot(root, info, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 2 {
		t.Fatalf("unexpected fencing epochs: first=%d second=%d", first, second)
	}
	store := &FileHostArgumentTransactionMutationBatchRecoveryLeaseStore{root: root, rootIdentity: info}
	got, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if got != second {
		t.Fatalf("CurrentFencingEpoch=%d, want %d", got, second)
	}
}

func TestRecoveryEpochIncrementRejectsReplacementRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(parent, "leases-original")
	if err := os.Rename(root, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-write-replaced-root")
	if _, err := incrementRecoveryEpochAtRoot(root, info, request, nil); err == nil {
		t.Fatal("epoch increment accepted a replacement root")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement root was modified: %v", entries)
	}
}
