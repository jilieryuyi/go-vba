//go:build !linux
package govba

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Source: host_argument_transaction_mutation_receipt_read_other_test.go
package govba

func TestReceiptJournalReadPortableRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "00000000000000000001.receipt")
	want := []byte("valid receipt journal")
	if err := os.WriteFile(path, want, 0600); err != nil { t.Fatal(err) }
	got, err := readHostArgumentTransactionReceiptJournalFile(path)
	if err != nil || string(got) != string(want) { t.Fatalf("read=%q err=%v", got, err) }
}

func TestReceiptJournalReadPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "receipt")
	if err := os.WriteFile(target, []byte("external"), 0600); err != nil { t.Fatal(err) }
	path := filepath.Join(root, "00000000000000000001.receipt")
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := readHostArgumentTransactionReceiptJournalFile(path); err == nil { t.Fatal("reader followed symlink") }
}

// Source: host_argument_transaction_recovery_epoch_read_other_test.go
package govba

func TestRecoveryEpochReaderPortableRegularCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-portable-regular")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, 23)
	if err := os.WriteFile(path, encoded, 0600); err != nil { t.Fatal(err) }
	got, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil || got != 23 { t.Fatalf("epoch=%d err=%v; want 23", got, err) }
}

func TestRecoveryEpochReaderPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-reader-portable-symlink")
	target := filepath.Join(t.TempDir(), "counter")
	if err := os.WriteFile(target, make([]byte, 8), 0600); err != nil { t.Fatal(err) }
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("portable epoch reader followed symlink")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("portable Acquire accepted symlink epoch counter")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed epoch acquisition left lease marker: %v", err)
	}
}

// Source: host_argument_transaction_recovery_lease_marker_read_other_test.go
package govba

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

// Source: host_argument_transaction_recovery_lease_temp_other_test.go
package govba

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
