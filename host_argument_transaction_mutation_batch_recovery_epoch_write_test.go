package govba

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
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

func recoveryEpochTestPath(root string, request HostArgumentTransactionOperationRequest) string {
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	return filepath.Join(root, hex.EncodeToString(key[:])+".recovery-epoch")
}

func TestRecoveryEpochIncrementRejectsMalformedAndZeroValues(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "short", data: []byte{1, 2, 3}},
		{name: "zero", data: make([]byte, 8)},
		{name: "oversized", data: make([]byte, 9)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			info, err := os.Stat(root)
			if err != nil {
				t.Fatal(err)
			}
			request := newCoordinatorTestRequest(t, "epoch-invalid-"+tc.name)
			if err := os.WriteFile(recoveryEpochTestPath(root, request), tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := incrementRecoveryEpochAtRoot(root, info, request, nil); err == nil {
				t.Fatal("increment accepted malformed or zero epoch")
			}
		})
	}
}

func TestRecoveryEpochIncrementRejectsExhaustedValue(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-exhausted")
	data := make([]byte, 8)
	binary.BigEndian.PutUint64(data, ^uint64(0))
	if err := os.WriteFile(recoveryEpochTestPath(root, request), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := incrementRecoveryEpochAtRoot(root, info, request, nil); err == nil {
		t.Fatal("increment accepted exhausted epoch")
	}
}
