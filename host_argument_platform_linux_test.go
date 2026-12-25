//go:build linux
package govba

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Source: host_argument_transaction_mutation_batch_recovery_gate_open_linux_test.go

func TestRecoveryGateOpenRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "gate-symlink")
	target := filepath.Join(t.TempDir(), "outside-lock")
	if err := os.WriteFile(target, []byte("outside"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, store.gatePath(request)); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a symlink recovery gate")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("rejected gate left a lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside" { t.Fatalf("outside lock target changed: %q err=%v", got, err) }
}

func TestRecoveryGateOpenRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "gate-fifo")
	path := store.gatePath(request)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a FIFO recovery gate")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("rejected gate FIFO changed: info=%v err=%v", info, err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("rejected gate left a lease marker: %v", err)
	}
}

// Source: host_argument_transaction_mutation_batch_recovery_lease_root_sync_linux_test.go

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
	registerFileTransactionStoreCleanup(t, store)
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

// Source: host_argument_transaction_mutation_receipt_read_linux_test.go

func TestReceiptJournalReadRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "receipt")
	contents := []byte("external receipt")
	if err := os.WriteFile(target, contents, 0600); err != nil { t.Fatal(err) }
	link := filepath.Join(root, "00000000000000000001.receipt")
	if err := os.Symlink(target, link); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := readHostArgumentTransactionReceiptJournalFile(link); err == nil {
		t.Fatal("receipt journal reader followed symlink")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(contents) { t.Fatalf("target changed: %q, %v", got, err) }
}

func TestReceiptJournalReadRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "00000000000000000001.receipt")
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if _, err := readHostArgumentTransactionReceiptJournalFile(path); err == nil {
		t.Fatal("receipt journal reader accepted FIFO")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 { t.Fatalf("FIFO changed: info=%v err=%v", info, err) }
}

// Source: host_argument_transaction_recovery_epoch_read_linux_test.go

func TestRecoveryEpochReaderRejectsSymlinkAndPreservesTarget(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "epoch-reader-symlink")
	target := filepath.Join(t.TempDir(), "counter")
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, 41)
	if err := os.WriteFile(target, encoded, 0600); err != nil { t.Fatal(err) }
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }

	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch followed a symlink")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a symlink epoch counter")
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed epoch acquisition left lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(encoded) { t.Fatalf("symlink target changed: %x err=%v", got, err) }
}

func TestRecoveryEpochReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "epoch-reader-fifo")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }

	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch accepted FIFO")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted FIFO epoch counter")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("epoch FIFO changed: info=%v err=%v", info, err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed FIFO epoch acquisition left lease marker: %v", err)
	}
}

func TestRecoveryEpochReaderAcceptsRegularCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "epoch-reader-regular")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, 17)
	if err := os.WriteFile(path, encoded, 0600); err != nil { t.Fatal(err) }
	got, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil || got != 17 { t.Fatalf("epoch=%d err=%v; want 17", got, err) }
}

// Source: host_argument_transaction_recovery_lease_marker_read_linux_test.go

func TestRecoveryLeaseMarkerReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "lease-marker-reader-symlink")
	target := filepath.Join(t.TempDir(), "marker")
	if err := os.WriteFile(target, []byte("foreign marker"), 0600); err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }

	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire with symlink marker=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified owner stopped"); err == nil {
		t.Fatal("stale cleanup followed symlink marker")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "foreign marker" { t.Fatalf("symlink target changed: %q err=%v", got, err) }
}

func TestRecoveryLeaseMarkerReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "lease-marker-reader-fifo")
	path := store.leasePath(request)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }

	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire with FIFO marker=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified owner stopped"); err == nil {
		t.Fatal("stale cleanup accepted FIFO marker")
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("rejected FIFO marker was removed: %v", err)
	}
}

// Source: host_argument_transaction_recovery_lease_temp_linux_test.go

func TestRecoveryLeaseOrphanTempCleanupRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "lease-temp-symlink")
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("outside data"), 0600); err != nil { t.Fatal(err) }
	name := ".recovery-lease-" + store.operationKey(request) + "-orphan.tmp"
	path := filepath.Join(root, name)
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted symlink orphan temp")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed Acquire left lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside data" { t.Fatalf("symlink target changed: %q err=%v", got, err) }
}

func TestRecoveryLeaseOrphanTempCleanupRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "lease-temp-fifo")
	name := ".recovery-lease-" + store.operationKey(request) + "-orphan.tmp"
	path := filepath.Join(root, name)
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted FIFO orphan temp")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("rejected FIFO temp changed: info=%v err=%v", info, err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("failed Acquire left lease marker: %v", err)
	}
}

// Source: host_argument_transaction_recovery_temp_cleanup_linux_test.go

func TestRecoveryTempCleanupRejectsFIFO(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, ".recovery-lease-key-pipe.tmp")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatalf("create FIFO fixture: %v", err)
	}

	err = cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"})
	if err == nil {
		t.Fatal("cleanup accepted a FIFO recovery temp")
	}
	info, statErr := os.Lstat(fifo)
	if statErr != nil {
		t.Fatalf("FIFO entry disappeared after rejected cleanup: %v", statErr)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("entry mode = %v, want named pipe", info.Mode())
	}
}

func TestRecoveryTempCleanupPreservesSameContentReplacement(t *testing.T) {
	root := t.TempDir()
	directoryInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-orphan.tmp"
	path := filepath.Join(root, name)
	originalPath := path + ".original"
	payload := []byte("same-content recovery temp")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempEntryAtRootWithHooks(root, directoryInfo, name, originalInfo, func(gotPath string) error {
		if gotPath != path {
			t.Fatalf("pre-quarantine path = %q, want %q", gotPath, path)
		}
		if err := os.Rename(path, originalPath); err != nil {
			return err
		}
		return os.WriteFile(path, payload, 0600)
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "replacement restored") {
		t.Fatalf("cleanup error = %v, want same-content replacement rejection", err)
	}
	replacement, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(replacement, payload) {
		t.Fatalf("replacement temp changed: data=%q err=%v", replacement, err)
	}
	movedInfo, err := os.Lstat(originalPath)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("original temp identity was not preserved: info=%v err=%v", movedInfo, err)
	}
	original, err := os.ReadFile(originalPath)
	if err != nil || !bytes.Equal(original, payload) {
		t.Fatalf("original temp content changed: data=%q err=%v", original, err)
	}
}

func TestRecoveryTempCleanupRejectsReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-enumerated.tmp"
	path := filepath.Join(root, name)
	displaced := path + ".displaced"
	payload := []byte("same-content recovery temp replacement")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempsAtRootWithEnumerationHook(root, rootInfo, []string{".recovery-lease-key-"}, func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.WriteFile(path, payload, 0600)
	})
	if err == nil || !strings.Contains(err.Error(), "changed after directory enumeration") {
		t.Fatalf("cleanup error = %v, want replacement-after-enumeration rejection", err)
	}
	replacement, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(replacement, payload) {
		t.Fatalf("replacement temp changed: data=%q err=%v", replacement, err)
	}
	movedInfo, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("enumerated original temp identity was not preserved: info=%v err=%v", movedInfo, err)
	}
}

func TestRecoveryTempCleanupContinuesAfterNonRegularEntry(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, ".recovery-lease-key-a-pipe.tmp")
	regular := filepath.Join(root, ".recovery-lease-key-b-orphan.tmp")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatalf("create FIFO fixture: %v", err)
	}
	if err := os.WriteFile(regular, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"})
	if err == nil {
		t.Fatal("cleanup succeeded despite a non-regular recovery temp")
	}
	if _, err := os.Lstat(fifo); err != nil {
		t.Fatalf("rejected FIFO should remain: %v", err)
	}
	if _, err := os.Lstat(regular); !os.IsNotExist(err) {
		t.Fatalf("cleanup did not continue to remove regular orphan: %v", err)
	}
}

// Source: host_argument_transaction_registry_wal_checkpoint_linux_test.go

func TestWALSnapshotPublicationStaysInPinnedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "journal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()
	walFile, err := os.OpenFile(walPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer walFile.Close()

	moved := root + ".original"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walPath, []byte("replacement WAL"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshotPath := walPath + ".snapshot"
	replacementSnapshot := []byte("replacement snapshot")
	if err := os.WriteFile(snapshotPath, replacementSnapshot, 0600); err != nil {
		t.Fatal(err)
	}

	err = writeAtomicWALSnapshotRelativeToWAL(directory, walPath, walFile, snapshotPath, []byte("published to pinned directory"))
	if err != nil {
		t.Fatalf("publish through pinned directory: %v", err)
	}
	got, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(replacementSnapshot) {
		t.Fatalf("replacement directory snapshot changed: %q", got)
	}
	pinnedSnapshot, err := os.ReadFile(filepath.Join(moved, "registry.wal.snapshot"))
	if err != nil { t.Fatal(err) }
	if string(pinnedSnapshot) != "published to pinned directory" {
		t.Fatalf("pinned directory snapshot = %q", pinnedSnapshot)
	}
}


func TestWALSnapshotReadUsesPinnedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "journal")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	walPath := filepath.Join(root, "registry.wal")
	if err := os.WriteFile(walPath, nil, 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(walPath+".snapshot", []byte("original snapshot"), 0600); err != nil { t.Fatal(err) }
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()

	moved := root + ".original"
	if err := os.Rename(root, moved); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(walPath, []byte("replacement WAL"), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(walPath+".snapshot", []byte("replacement snapshot"), 0600); err != nil { t.Fatal(err) }

	got, err := readHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil { t.Fatal(err) }
	if string(got) != "original snapshot" {
		t.Fatalf("snapshot read = %q, want original pinned-directory contents", got)
	}
}

func TestWALSnapshotOpenRejectsSymlinkEntry(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	if err := os.WriteFile(walPath, nil, 0600); err != nil { t.Fatal(err) }
	outside := filepath.Join(t.TempDir(), "outside.snapshot")
	if err := os.WriteFile(outside, []byte("outside secret"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(outside, walPath+".snapshot"); err != nil { t.Skipf("symlink unavailable: %v", err) }
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()

	if _, err := openHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot symlink was followed")
	}
}

func TestWALSnapshotOpenRejectsHardLinkAlias(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	if err := os.WriteFile(walPath, nil, 0600); err != nil { t.Fatal(err) }
	snapshotPath := walPath + ".snapshot"
	if err := os.WriteFile(snapshotPath, []byte("snapshot"), 0600); err != nil { t.Fatal(err) }
	alias := filepath.Join(root, "snapshot-alias")
	if err := os.Link(snapshotPath, alias); err != nil { t.Skipf("hard links unavailable: %v", err) }
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()

	if _, err := openHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot hard-link alias was accepted")
	}
	got, err := os.ReadFile(alias)
	if err != nil || string(got) != "snapshot" {
		t.Fatalf("hard-link target changed: data=%q err=%v", got, err)
	}
}

func TestWALSnapshotTempCleanupRemovesOwnedPattern(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "registry.wal.snapshot")
	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(snapshotPath)+"orphan.tmp")
	if err := os.WriteFile(tempPath, []byte("orphan"), 0600); err != nil { t.Fatal(err) }
	if err := cleanupStaleWALSnapshotTemps(snapshotPath); err != nil { t.Fatal(err) }
	if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("owned stale temp remains: %v", err)
	}
}

func TestWALSnapshotTempCleanupRejectsSymlinkWithoutTouchingTarget(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "registry.wal.snapshot")
	target := filepath.Join(t.TempDir(), "outside.tmp")
	const sentinel = "outside temp target"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil { t.Fatal(err) }
	link := filepath.Join(root, walSnapshotTempPatternPrefix(snapshotPath)+"linked.tmp")
	if err := os.Symlink(target, link); err != nil { t.Skipf("symlink unavailable: %v", err) }

	if err := cleanupStaleWALSnapshotTemps(snapshotPath); err == nil {
		t.Fatal("cleanup accepted a symlink temp entry")
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("rejected symlink entry was removed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("symlink target changed: data=%q err=%v", got, err)
	}
}

// Source: host_argument_transaction_staging_fifo_linux_test.go

// A FIFO at a payload path must be rejected without blocking the recovery
// reader while it waits for a writer that may never arrive.
func TestStagingPayloadReadRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "payload.stage"), 0600); err != nil {
		t.Skipf("FIFO unavailable: %v", err)
	}
	_, err = readHostArgumentTransactionStagingFileAtRoot(root, "payload.stage", rootInfo)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("FIFO read error = %v, want non-regular-file rejection", err)
	}
}

// Source: host_argument_transaction_staging_marker_linux_test.go

func TestStagingPayloadReadRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	target := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(target, []byte("foreign"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, filepath.Join(root, "payload.stage")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := readHostArgumentTransactionStagingFileAtRoot(root, "payload.stage", rootInfo); err == nil {
		t.Fatal("staging payload read followed a symlink")
	}
}

func TestStagingPayloadReadRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	displaced := filepath.Join(parent, "original")
	if err := os.Rename(root, displaced); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "payload.stage"), []byte("replacement"), 0600); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStagingFileAtRoot(root, "payload.stage", rootInfo); err == nil {
		t.Fatal("staging payload read accepted a replacement root")
	}
}

// Source: host_argument_transaction_staging_publish_linux_test.go

func TestStagingPublicationRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "payload.tmp"), []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}

	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	if err := publishHostArgumentTransactionStagingFileAtRoot(root, "payload.tmp", "payload.stage", rootInfo); err == nil {
		t.Fatal("publication accepted a replacement staging root")
	}
	if _, err := os.Stat(filepath.Join(root, "payload.stage")); !os.IsNotExist(err) {
		t.Fatalf("replacement root unexpectedly received payload: %v", err)
	}
	if _, err := os.Stat(filepath.Join(displaced, "payload.stage")); !os.IsNotExist(err) {
		t.Fatalf("displaced root unexpectedly received payload: %v", err)
	}
}

func TestStagingPublicationIsNoReplace(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "payload.tmp"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "payload.stage"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishHostArgumentTransactionStagingFileAtRoot(root, "payload.tmp", "payload.stage", rootInfo); !os.IsExist(err) {
		t.Fatalf("publication error = %v, want os.ErrExist", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "payload.stage"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "existing" {
		t.Fatalf("existing payload was overwritten: %q", got)
	}
}

// Source: host_argument_transaction_staging_temp_linux_test.go

func TestStagingTempCreationRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }

	file, name, err := createHostArgumentTransactionStagingTempAtRoot(root, rootInfo)
	if err == nil {
		if file != nil { _ = file.Close() }
		t.Fatalf("temp creation succeeded for replaced root: %q", name)
	}
	entries, err := os.ReadDir(root)
	if err != nil { t.Fatal(err) }
	if len(entries) != 0 { t.Fatalf("replacement root unexpectedly received temp files: %v", entries) }
}

func TestStagingTempCreationUsesPrivateExclusiveFile(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	file, name, err := createHostArgumentTransactionStagingTempAtRoot(root, rootInfo)
	if err != nil { t.Fatal(err) }
	defer file.Close()
	if filepath.Base(name) != name { t.Fatalf("temp name is not a basename: %q", name) }
	info, err := file.Stat()
	if err != nil { t.Fatal(err) }
	if !info.Mode().IsRegular() { t.Fatalf("temp mode = %v, want regular file", info.Mode()) }
	if info.Mode().Perm() != 0600 { t.Fatalf("temp permissions = %o, want 0600", info.Mode().Perm()) }
}

// Source: host_argument_transaction_staging_writer_lease_linux_test.go

func TestStaleStagingWriterLeaseRejectsSymlinkMarker(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "foreign-marker")
	foreign := []byte("foreign marker data")
	if err := os.WriteFile(target, foreign, 0600); err != nil { t.Fatal(err) }
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.Symlink(target, marker); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified no writer remains"); err == nil {
		t.Fatal("stale cleanup followed a symlink marker")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(foreign) {
		t.Fatalf("foreign marker target changed: %q, %v", got, err)
	}
	if info, err := os.Lstat(marker); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink marker changed: info=%v err=%v", info, err)
	}
}

func TestStaleStagingWriterLeaseRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := syscall.Mkfifo(marker, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified no writer remains"); err == nil {
		t.Fatal("stale cleanup accepted FIFO marker")
	}
	info, err := os.Lstat(marker)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("FIFO marker changed: info=%v err=%v", info, err)
	}
}


func TestOrphanStagingTempRecoveryRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("stale marker"), 0600); err != nil { t.Fatal(err) }
	target := filepath.Join(t.TempDir(), "foreign")
	foreign := []byte("foreign data")
	if err := os.WriteFile(target, foreign, 0600); err != nil { t.Fatal(err) }
	name := ".govba-stage-foreign.tmp"
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "verified child exit"); err == nil {
		t.Fatal("orphan cleanup followed symlink")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != string(foreign) {
		t.Fatalf("foreign target changed: %q, %v", got, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("lease marker removed despite failed orphan cleanup: %v", err)
	}
}

func TestOrphanStagingTempRecoveryRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("stale marker"), 0600); err != nil { t.Fatal(err) }
	fifo := filepath.Join(root, ".govba-stage-fifo.tmp")
	if err := syscall.Mkfifo(fifo, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "verified child exit"); err == nil {
		t.Fatal("orphan cleanup accepted FIFO")
	}
	if info, err := os.Lstat(fifo); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("FIFO changed: info=%v err=%v", info, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("lease marker removed despite failed orphan cleanup: %v", err)
	}
}

// Source: host_argument_transaction_staging_writer_marker_linux_test.go

func TestStagingWriterMarkerRemovalRejectsSymlinkMarker(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "foreign-marker")
	foreign := []byte("foreign marker")
	if err := os.WriteFile(target, foreign, 0600); err != nil {
		t.Fatal(err)
	}
	markerName := ".govba-staging.writer-lock"
	if err := os.Symlink(target, filepath.Join(root, markerName)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, markerName, rootInfo, foreign); err == nil {
		t.Fatal("marker cleanup followed a symlink")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != string(foreign) {
		t.Fatalf("foreign marker target changed: %q, %v", got, err)
	}
	info, err := os.Lstat(filepath.Join(root, markerName))
	if err != nil {
		t.Fatalf("symlink marker was unexpectedly removed: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("marker mode = %v, want symlink", info.Mode())
	}
}


func TestStagingWriterMarkerRemovalRejectsNonRegularMarker(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	markerName := ".govba-staging.writer-lock"
	if err := os.Mkdir(filepath.Join(root, markerName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, markerName, rootInfo, nil); err == nil {
		t.Fatal("marker cleanup accepted a directory in place of the marker file")
	}
	if info, err := os.Stat(filepath.Join(root, markerName)); err != nil || !info.IsDir() {
		t.Fatalf("non-regular marker entry changed: info=%v err=%v", info, err)
	}
}


func TestStagingWriterMarkerCreationUsesExpectedRootHandle(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	markerName := ".govba-staging.writer-lock"
	file, err := createHostArgumentTransactionStagingMarkerAtRoot(root, markerName, rootInfo, 0600)
	if err != nil {
		t.Fatalf("create marker relative to verified root: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, markerName))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("created marker mode = %v, want regular file", info.Mode())
	}
}

func TestStagingWriterMarkerCreationRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if file, err := createHostArgumentTransactionStagingMarkerAtRoot(root, ".govba-staging.writer-lock", rootInfo, 0600); err == nil {
		_ = file.Close()
		t.Fatal("marker creation accepted a replacement root identity")
	}
	if _, err := os.Stat(filepath.Join(root, ".govba-staging.writer-lock")); !os.IsNotExist(err) {
		t.Fatalf("replacement root received a marker: %v", err)
	}
}

// Source: host_argument_transaction_store_directory_linux_cleanup_test.go

func TestLinuxTransactionStoreCleanupSurfacesUnlinkFailureAndClosesHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staging.tmp")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()

	injected := errors.New("injected unlinkat failure")
	calls := 0
	err = cleanupHostArgumentTransactionStoreEntryAt(dir, file, filepath.Base(path), func(gotDir *os.File, name string) error {
		calls++
		if gotDir != dir || name != filepath.Base(path) {
			t.Fatalf("unlink args = (%p, %q), want (%p, %q)", gotDir, name, dir, filepath.Base(path))
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("cleanup error=%v, want injected unlink failure", err)
	}
	if calls != 1 {
		t.Fatalf("unlink calls=%d, want 1", calls)
	}
	if _, statErr := file.Stat(); !errors.Is(statErr, os.ErrClosed) {
		t.Fatalf("staging handle stat error=%v, want os.ErrClosed", statErr)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("injected unlink should leave staging path for recovery inspection: %v", statErr)
	}
}

// Source: host_argument_transaction_store_directory_linux_crash_test.go

func TestLinuxTransactionStorePublicationCrashHelper(t *testing.T) {
	root := os.Getenv("GOVBA_TXN_PUBLISH_CRASH_ROOT")
	boundary := os.Getenv("GOVBA_TXN_PUBLISH_CRASH_BOUNDARY")
	if root == "" || boundary == "" {
		return
	}
	info, err := os.Stat(root)
	if err != nil {
		os.Exit(91)
	}
	err = publishHostArgumentTransactionStoreFileWithHook(root, info, "immutable.record", []byte("crash-boundary-payload"), func(reached string) {
		if reached == boundary {
			os.Exit(92)
		}
	})
	if err != nil {
		os.Exit(93)
	}
	os.Exit(94)
}

func TestLinuxTransactionStorePublicationProcessCrashBoundaries(t *testing.T) {
	boundaries := []struct {
		name           string
		targetExpected bool
		tempExpected   bool
	}{
		{name: "after-temp-create", tempExpected: true},
		{name: "after-write", tempExpected: true},
		{name: "after-file-sync", tempExpected: true},
		{name: "after-file-close", tempExpected: true},
		{name: "after-target-link", targetExpected: true, tempExpected: true},
		{name: "after-staging-unlink", targetExpected: true},
	}

	for _, boundary := range boundaries {
		t.Run(boundary.name, func(t *testing.T) {
			root := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestLinuxTransactionStorePublicationCrashHelper$")
			cmd.Env = append(os.Environ(),
				"GOVBA_TXN_PUBLISH_CRASH_ROOT="+root,
				"GOVBA_TXN_PUBLISH_CRASH_BOUNDARY="+boundary.name,
			)
			runErr := cmd.Run()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 92 {
				t.Fatalf("child error=%v, want exit 92 at %s", runErr, boundary.name)
			}

			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			targetFound := false
			tempFound := false
			for _, entry := range entries {
				switch {
				case entry.Name() == "immutable.record":
					targetFound = true
				case strings.HasPrefix(entry.Name(), ".govba-txn-") && strings.HasSuffix(entry.Name(), ".tmp"):
					tempFound = true
					// Process exit closed the descriptor. Remove the orphan as
					// recovery would after validating the staging namespace.
					if err := os.Remove(filepath.Join(root, entry.Name())); err != nil {
						t.Fatal(err)
					}
				}
			}
			if targetFound != boundary.targetExpected || tempFound != boundary.tempExpected {
				t.Fatalf("after %s: target=%t temp=%t; want target=%t temp=%t",
					boundary.name, targetFound, tempFound, boundary.targetExpected, boundary.tempExpected)
			}
			if boundary.targetExpected {
				got, err := os.ReadFile(filepath.Join(root, "immutable.record"))
				if err != nil || string(got) != "crash-boundary-payload" {
					t.Fatalf("target after %s=%q err=%v", boundary.name, got, err)
				}
			} else if _, err := os.Stat(filepath.Join(root, "immutable.record")); !os.IsNotExist(err) {
				t.Fatalf("target unexpectedly exists after %s: %v", boundary.name, err)
			}
			remaining, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			wantEntries := 0
			if boundary.targetExpected {
				wantEntries = 1
			}
			if len(remaining) != wantEntries {
				t.Fatalf("entries after recovery cleanup=%v, want %d", remaining, wantEntries)
			}
		})
	}
}

// Source: host_argument_transaction_store_directory_linux_test.go

func TestTransactionStoreDirectoryReadUsesPinnedDirectoryEntry(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "record"), []byte("original"), 0600); err != nil { t.Fatal(err) }

	got, err := readHostArgumentTransactionStoreFile(root, info, "record")
	if err != nil || string(got) != "original" { t.Fatalf("read pinned entry = %q, %v", got, err) }

	if err := os.WriteFile(filepath.Join(parent, "outside"), []byte("outside"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(filepath.Join(parent, "outside"), filepath.Join(root, "link")); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "link"); err == nil {
		t.Fatal("directory-relative reader followed a symlink")
	}

	fifo := filepath.Join(root, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "fifo"); err == nil {
		t.Fatal("directory-relative reader accepted a FIFO")
	}

	replacement := filepath.Join(parent, "replacement")
	if err := os.Mkdir(replacement, 0700); err != nil { t.Fatal(err) }
	if err := os.Rename(root, filepath.Join(parent, "original")); err != nil { t.Fatal(err) }
	if err := os.Rename(replacement, root); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "record"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reader accepted a replacement directory: %v", err)
	}
}

func TestTransactionStoreDirectoryListingUsesOpenedDirectory(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	for _, name := range []string{"one.receipt", "two.receipt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0600); err != nil { t.Fatal(err) }
	}
	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil { t.Fatal(err) }
	if len(entries) != 2 { t.Fatalf("entries=%d, want 2", len(entries)) }
	if _, err := listHostArgumentTransactionStoreDirectory(root, nil); err != nil { t.Fatalf("nil identity compatibility path: %v", err) }
}

func TestTransactionStorePublicationIsDirectoryRelativeAndNoReplace(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	if err := publishHostArgumentTransactionStoreFile(root, info, "record", []byte("first")); err != nil { t.Fatal(err) }
	got, err := readHostArgumentTransactionStoreFile(root, info, "record")
	if err != nil || string(got) != "first" { t.Fatalf("published record=%q err=%v", got, err) }

	if err := publishHostArgumentTransactionStoreFile(root, info, "record", []byte("second")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second publication error=%v, want os.ErrExist", err)
	}
	got, err = readHostArgumentTransactionStoreFile(root, info, "record")
	if err != nil || string(got) != "first" { t.Fatalf("no-replace publication changed record=%q err=%v", got, err) }

	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil { t.Fatal(err) }
	if len(entries) != 1 || entries[0].Name() != "record" {
		t.Fatalf("temporary entry leaked after publication: %#v", entries)
	}
	if err := syncHostArgumentTransactionStoreDirectory(root, info); err != nil { t.Fatalf("sync pinned directory: %v", err) }
}


// ---- Consolidated from host_argument_platform_tag_test.go ----

// Source: host_argument_transaction_mutation_batch_recovery_gate_unix_test.go

func TestRecoveryLeaseGateRejectsSymlinkWithoutTouchingTarget(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "lease-gate-symlink")
	target := filepath.Join(t.TempDir(), "external-target")
	const sentinel = "do not lock or modify this target"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	gatePath := store.gatePath(request)
	if err := os.Symlink(target, gatePath); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if lease, err := store.Acquire(context.Background(), request); err == nil || lease != nil {
		t.Fatalf("Acquire through symlink gate=(%v,%v); want rejection", lease, err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != sentinel {
		t.Fatalf("symlink target changed: data=%q err=%v", data, err)
	}
	info, err := os.Lstat(gatePath)
	if err != nil {
		t.Fatalf("gate symlink disappeared: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("gate entry was replaced: mode=%v", info.Mode())
	}
}


func TestHostArgumentTransactionWALVerifyPathIdentityRejectsHardLinkAlias(t *testing.T) {
	walPath := filepath.Join(t.TempDir(), "journal.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil { t.Fatal(err) }
	defer func() { if err := wal.Close(); err != nil { t.Errorf("close WAL: %v", err) } }()

	aliasPath := walPath + ".hardlink"
	if err := os.Link(walPath, aliasPath); err != nil { t.Skipf("hard links unavailable: %v", err) }
	if err := wal.VerifyPathIdentity(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("VerifyPathIdentity error=%v, want hard-link alias rejection", err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(aliasPath); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("open through hard-link alias error=%v, want identity rejection", err)
	}
	if err := os.Remove(aliasPath); err != nil { t.Fatal(err) }
	if err := wal.VerifyPathIdentity(); err != nil {
		t.Fatalf("VerifyPathIdentity after alias removal: %v", err)
	}
}


func TestWALWriterLeaseMarkerRemovalRestoresEntryReplacedAtQuarantineBoundary(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	original := []byte("owned marker")
	replacement := []byte("replacement marker must survive")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	displaced := path + ".original-race"

	beforeHook := func(gotPath string) error {
		if gotPath != path {
			t.Fatalf("quarantine hook path = %q, want %q", gotPath, path)
		}
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.WriteFile(path, replacement, 0600)
	}

	err = removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, beforeHook, nil)
	if err == nil || !strings.Contains(err.Error(), "marker changed during removal") {
		t.Fatalf("removal error = %v, want replacement-race rejection", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("replacement marker was not restored: %v", err)
	}
	if !bytes.Equal(got, replacement) {
		t.Fatalf("replacement marker = %q, want %q", got, replacement)
	}
	got, err = os.ReadFile(displaced)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("original marker moved by injected race = %q, %v; want %q", got, err, original)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("directory entries after safe restoration = %v, want only marker and displaced original", entries)
	}
}


func TestWALWriterLeaseMarkerRemovalRestoresQuarantineEntryReplacedBeforeVerification(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	original := []byte("owned marker")
	replacement := []byte("replacement quarantine entry")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	displaced := path + ".original-race"

	afterHook := func(gotPath, quarantineName string) error {
		if gotPath != path {
			t.Fatalf("quarantine hook path = %q, want %q", gotPath, path)
		}
		if err := os.Rename(filepath.Join(directory, quarantineName), displaced); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(directory, quarantineName), replacement, 0600)
	}

	err = removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, nil, afterHook)
	if err == nil || !strings.Contains(err.Error(), "marker changed during removal") {
		t.Fatalf("removal error = %v, want quarantine replacement rejection", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement quarantine entry was not restored: got=%q err=%v", got, err)
	}
	got, err = os.ReadFile(displaced)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("original marker was not preserved: got=%q err=%v", got, err)
	}
}

func TestLinuxRenameAt2NoReplacePreservesExistingDestination(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "source")
	destination := filepath.Join(directory, "destination")
	if err := os.WriteFile(source, []byte("source payload"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("destination payload"), 0600); err != nil {
		t.Fatal(err)
	}

	directoryFile := openTestDirectory(t, directory)
	err := renameat2NoReplace(int(directoryFile.Fd()), filepath.Base(source), filepath.Base(destination))
	if !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("renameat2NoReplace error = %v, want EEXIST", err)
	}
	gotSource, err := os.ReadFile(source)
	if err != nil || string(gotSource) != "source payload" {
		t.Fatalf("source after rejected rename = %q, %v", gotSource, err)
	}
	gotDestination, err := os.ReadFile(destination)
	if err != nil || string(gotDestination) != "destination payload" {
		t.Fatalf("destination after rejected rename = %q, %v", gotDestination, err)
	}
}

func TestWALLeaseMarkerRemovalRejectsGroupOrWorldWritableDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "writer.lease")
	payload := []byte("verified writer lease marker")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0777); err != nil {
		t.Skipf("cannot change directory permissions: %v", err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarker(path, directoryInfo, markerInfo); err == nil ||
		!strings.Contains(err.Error(), "must be owned by the effective user") {
		t.Fatalf("removal error = %v, want writable-directory rejection", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("marker changed after writable-directory rejection: got=%q err=%v", got, err)
	}
}

func openTestDirectory(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Errorf("close test directory: %v", err)
		}
	})
	return file
}


func TestWALSnapshotTempCleanupContinuesAfterNonRegularEntry(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "registry.wal.snapshot")
	link := filepath.Join(root, walSnapshotTempPatternPrefix(snapshotPath)+"a-linked.tmp")
	orphan := filepath.Join(root, walSnapshotTempPatternPrefix(snapshotPath)+"z-orphan.tmp")
	target := filepath.Join(t.TempDir(), "outside")
	const sentinel = "snapshot temp symlink target"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.WriteFile(orphan, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}

	err := cleanupStaleWALSnapshotTemps(snapshotPath)
	if err == nil {
		t.Fatal("cleanup succeeded despite a non-regular temp entry")
	}
	if _, statErr := os.Lstat(link); statErr != nil {
		t.Fatalf("rejected symlink was removed: %v", statErr)
	}
	if _, statErr := os.Lstat(orphan); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("safe orphan was not removed after symlink rejection: %v", statErr)
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != sentinel {
		t.Fatalf("symlink target changed: got %q, want %q", got, sentinel)
	}
}


func TestWALSnapshotTempCleanupRejectsReplacedParentDirectory(t *testing.T) {
	parent := t.TempDir()
	dirPath := filepath.Join(parent, "wal")
	if err := os.Mkdir(dirPath, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(dirPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	moved := filepath.Join(parent, "wal-original")
	if err := os.Rename(dirPath, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dirPath, 0700); err != nil {
		t.Fatal(err)
	}
	replacementTemp := filepath.Join(dirPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"replacement.tmp")
	if err := os.WriteFile(replacementTemp, []byte("replacement temp"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("cleanup accepted a replaced WAL parent directory")
	}
	if got, err := os.ReadFile(replacementTemp); err != nil || string(got) != "replacement temp" {
		t.Fatalf("replacement-directory temp changed: got=%q err=%v", got, err)
	}
	originalTemp := filepath.Join(moved, walSnapshotTempPatternPrefix(walPath+".snapshot")+"original.tmp")
	if err := os.WriteFile(originalTemp, []byte("pinned temp"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("cleanup unexpectedly accepted the replaced parent on retry")
	}
	if _, err := os.Stat(originalTemp); err != nil {
		t.Fatalf("pinned-directory temp was unexpectedly removed after parent replacement: %v", err)
	}
}


func TestWALSnapshotPinnedTempCleanupContinuesAfterSymlink(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	link := filepath.Join(root, prefix+"a-linked.tmp")
	orphan := filepath.Join(root, prefix+"z-orphan.tmp")
	target := filepath.Join(t.TempDir(), "outside")
	const sentinel = "pinned cleanup symlink target"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.WriteFile(orphan, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("pinned cleanup succeeded despite a symlink temp entry")
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("rejected symlink was removed: %v", err)
	}
	if _, err := os.Lstat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("safe orphan was not removed after symlink rejection: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != sentinel {
		t.Fatalf("symlink target changed: got %q, want %q", got, sentinel)
	}
}


func TestWALSnapshotTempCleanupRejectsGroupWritableDirectory(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"orphan.tmp")
	if err := os.WriteFile(temp, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0770); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("cleanup accepted a group-writable WAL directory")
	}
	if got, err := os.ReadFile(temp); err != nil || string(got) != "orphan" {
		t.Fatalf("temp changed despite unsafe directory permissions: got=%q err=%v", got, err)
	}
}


func TestWALSnapshotPinnedTempCleanupPreservesHardLinkAlias(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"aliased.tmp")
	alias := filepath.Join(t.TempDir(), "outside-alias")
	const payload = "snapshot temp with external hard-link alias"
	if err := os.WriteFile(temp, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(temp, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	syncFailure := errors.New("injected hard-link quarantine directory sync failure")
	syncCalls := 0
	cleanupErr := cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return syncFailure
	})
	if cleanupErr == nil || !strings.Contains(cleanupErr.Error(), "refusing to remove aliased entry") {
		t.Fatalf("cleanup error = %v, want hard-link alias rejection", cleanupErr)
	}
	if !errors.Is(cleanupErr, syncFailure) {
		t.Fatalf("cleanup error = %v, want injected directory sync failure too", cleanupErr)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1 after hard-link rejection", syncCalls)
	}
	for _, path := range []string{temp, alias} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != payload {
			t.Fatalf("hard-link path %q changed: got=%q err=%v", path, got, err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("directory entries after rejected hard-link cleanup = %v, want only WAL and restored temp", entries)
	}
}


func TestWALSnapshotPinnedTempCleanupRecoversQuarantineAndLongNames(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	interrupted := filepath.Join(root, prefix+"0123456789abcdef0123456789abcdef.tmp")
	if err := os.WriteFile(interrupted, []byte("interrupted quarantine"), 0600); err != nil {
		t.Fatal(err)
	}
	longName := prefix + strings.Repeat("x", 255-len(prefix)-len(".tmp")) + ".tmp"
	if len(filepath.Base(longName)) != 255 {
		t.Fatalf("test name length = %d, want 255", len(filepath.Base(longName)))
	}
	if err := os.WriteFile(longName, []byte("maximum-length temp"), 0600); err != nil {
		t.Skipf("filesystem does not support 255-byte names: %v", err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err != nil {
		t.Fatalf("cleanup interrupted quarantine and maximum-length temp: %v", err)
	}
	for _, path := range []string{interrupted, longName} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale temp %q remains after cleanup: %v", filepath.Base(path), err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(walPath) {
		t.Fatalf("unexpected entries after quarantine recovery: %v", entries)
	}
}

// An interrupted quarantine can itself contain an unsafe entry. Recovery must
// keep the symlink quarantined (or restore it to the same name), never follow
// it, and leave its external target untouched.
func TestWALSnapshotPinnedTempCleanupPreservesInterruptedQuarantineSymlink(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	quarantine := filepath.Join(root, prefix+"0123456789abcdef0123456789abcdef.tmp")
	target := filepath.Join(t.TempDir(), "outside-target")
	const sentinel = "outside quarantine target"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, quarantine); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("cleanup accepted an interrupted quarantine symlink")
	}
	if info, err := os.Lstat(quarantine); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("interrupted quarantine symlink was not preserved: info=%v err=%v", info, err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("external symlink target changed: data=%q err=%v", got, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("cleanup leaked or removed quarantine entries: %v", entries)
	}
}

func TestWALSnapshotPinnedTempCleanupSyncsRejectedQuarantineAndReportsSyncFailure(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	quarantine := filepath.Join(root, prefix+"0123456789abcdef0123456789abcdef.tmp")
	target := filepath.Join(t.TempDir(), "outside-target")
	if err := os.WriteFile(target, []byte("must remain untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, quarantine); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	syncFailure := errors.New("injected directory sync failure")
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return syncFailure
	})
	if !errors.Is(err, syncFailure) {
		t.Fatalf("cleanup error = %v, want injected sync failure", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1 for rejected/restored quarantine", syncCalls)
	}
	if info, statErr := os.Lstat(quarantine); statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rejected symlink was not restored: info=%v err=%v", info, statErr)
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil || string(got) != "must remain untouched" {
		t.Fatalf("external target changed: data=%q err=%v", got, readErr)
	}
}

func TestWALSnapshotTempQuarantineRestoreCollisionPreservesBothEntries(t *testing.T) {
	root := t.TempDir()
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	target := filepath.Join(t.TempDir(), "outside-target")
	if err := os.WriteFile(target, []byte("external data"), 0600); err != nil {
		t.Fatal(err)
	}
	name := "registry.wal.snapshot.interrupted.tmp"
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	var quarantineName string
	removed, cleanupErr := quarantineAndRemoveWALSnapshotTempWithHook(int(directory.Fd()), name, "registry.wal.snapshot.quarantine.", func(quarantine string) error {
		quarantineName = quarantine
		// Simulate another creator winning the original name while the
		// quarantined symlink is being validated.
		return os.WriteFile(filepath.Join(root, name), []byte("replacement must survive"), 0600)
	})
	if cleanupErr == nil {
		t.Fatal("cleanup unexpectedly succeeded despite an unsafe quarantined symlink and restore collision")
	}
	if removed {
		t.Fatal("cleanup reported removal after restoration collided")
	}
	if quarantineName == "" || !strings.Contains(cleanupErr.Error(), quarantineName) {
		t.Fatalf("cleanup error %q does not identify surviving quarantine entry %q", cleanupErr, quarantineName)
	}

	replacement, err := os.ReadFile(filepath.Join(root, name))
	if err != nil || string(replacement) != "replacement must survive" {
		t.Fatalf("restore collision destination was changed: data=%q err=%v", replacement, err)
	}
	quarantinedInfo, err := os.Lstat(filepath.Join(root, quarantineName))
	if err != nil || quarantinedInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("quarantined symlink was not preserved for recovery: info=%v err=%v", quarantinedInfo, err)
	}
	external, err := os.ReadFile(target)
	if err != nil || string(external) != "external data" {
		t.Fatalf("external symlink target changed: data=%q err=%v", external, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("directory has %d entries, want exactly replacement plus preserved quarantine: %v", len(entries), entries)
	}
}

func TestWALSnapshotPinnedCleanupPersistsRestoreCollisionQuarantine(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	target := filepath.Join(t.TempDir(), "outside-target")
	if err := os.WriteFile(target, []byte("external data"), 0600); err != nil {
		t.Fatal(err)
	}
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	name := prefix + "interrupted.tmp"
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	var quarantineName string
	syncCalls := 0
	syncFailure := errors.New("injected directory sync failure after restore collision")
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return syncFailure
	}, func(quarantine string) error {
		quarantineName = quarantine
		return os.WriteFile(filepath.Join(root, name), []byte("replacement must survive"), 0600)
	})
	if err == nil {
		t.Fatal("cleanup succeeded despite a restore-name collision")
	}
	if quarantineName == "" || !strings.Contains(err.Error(), quarantineName) {
		t.Fatalf("cleanup error %q does not identify surviving quarantine entry %q", err, quarantineName)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1 after quarantine/restore collision", syncCalls)
	}
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("cleanup error = %v, want restore-name collision", err)
	}
	if !errors.Is(err, syncFailure) {
		t.Fatalf("cleanup error = %v, want joined directory sync failure", err)
	}
	replacement, readErr := os.ReadFile(filepath.Join(root, name))
	if readErr != nil || string(replacement) != "replacement must survive" {
		t.Fatalf("restore collision destination changed: data=%q err=%v", replacement, readErr)
	}
	quarantinedInfo, statErr := os.Lstat(filepath.Join(root, quarantineName))
	if statErr != nil || quarantinedInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("quarantine entry was not preserved: info=%v err=%v", quarantinedInfo, statErr)
	}
	external, readErr := os.ReadFile(target)
	if readErr != nil || string(external) != "external data" {
		t.Fatalf("external target changed: data=%q err=%v", external, readErr)
	}
}

func TestWALSnapshotPinnedTempCleanupContinuesAfterRestoreCollision(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	firstPath := filepath.Join(root, prefix+"a-first.tmp")
	secondPath := filepath.Join(root, prefix+"b-second.tmp")
	thirdPath := filepath.Join(root, prefix+"c-third.tmp")
	firstTarget := filepath.Join(t.TempDir(), "first-outside-target")
	secondTarget := filepath.Join(t.TempDir(), "second-outside-target")
	if err := os.WriteFile(firstTarget, []byte("first external data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondTarget, []byte("second external data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(firstTarget, firstPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink(secondTarget, secondPath); err != nil {
		t.Skipf("second symlink unavailable: %v", err)
	}
	if err := os.WriteFile(thirdPath, []byte("remove third candidate"), 0600); err != nil {
		t.Fatal(err)
	}

	firstFailure := errors.New("injected first quarantine validation failure")
	secondFailure := errors.New("injected second quarantine validation failure")
	var quarantineNames [2]string
	hookCalls := 0
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return got.Sync()
	}, func(quarantine string) error {
		hookCalls++
		switch hookCalls {
		case 1:
			quarantineNames[0] = quarantine
			if err := os.WriteFile(firstPath, []byte("first replacement must survive"), 0600); err != nil {
				return err
			}
			return firstFailure
		case 2:
			quarantineNames[1] = quarantine
			if err := os.WriteFile(secondPath, []byte("second replacement must survive"), 0600); err != nil {
				return err
			}
			return secondFailure
		default:
			return nil
		}
	})
	if !errors.Is(err, firstFailure) || !errors.Is(err, secondFailure) {
		t.Fatalf("cleanup error = %v, want both candidate validation failures", err)
	}
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("cleanup error = %v, want both restore-name collisions", err)
	}
	if hookCalls != 3 {
		t.Fatalf("after-quarantine hook calls = %d, want cleanup to continue through all three candidates", hookCalls)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want one sync for all candidate transitions", syncCalls)
	}
	for i, tc := range []struct {
		path, replacement string
	}{
		{firstPath, "first replacement must survive"},
		{secondPath, "second replacement must survive"},
	} {
		got, readErr := os.ReadFile(tc.path)
		if readErr != nil || string(got) != tc.replacement {
			t.Fatalf("replacement %d changed: data=%q err=%v", i+1, got, readErr)
		}
		if quarantineNames[i] == "" {
			t.Fatalf("quarantine name %d was not recorded", i+1)
		}
		info, statErr := os.Lstat(filepath.Join(root, quarantineNames[i]))
		if statErr != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("quarantined symlink %d was not preserved: info=%v err=%v", i+1, info, statErr)
		}
	}
	if _, statErr := os.Lstat(thirdPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("third candidate was not removed after two restore failures: %v", statErr)
	}
	for i, tc := range []struct{ path, want string }{
		{firstTarget, "first external data"},
		{secondTarget, "second external data"},
	} {
		got, readErr := os.ReadFile(tc.path)
		if readErr != nil || string(got) != tc.want {
			t.Fatalf("external target %d changed: data=%q err=%v", i+1, got, readErr)
		}
	}
}

func TestWALSnapshotPinnedTempCleanupPreservesInterruptedQuarantineDirectory(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	quarantineName := prefix + "0123456789abcdef0123456789abcdef.tmp"
	quarantinePath := filepath.Join(root, quarantineName)
	if err := os.Mkdir(quarantinePath, 0700); err != nil {
		t.Fatal(err)
	}
	const payload = "preserve interrupted non-regular quarantine"
	child := filepath.Join(quarantinePath, "sentinel")
	if err := os.WriteFile(child, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}

	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return got.Sync()
	})
	if err == nil || !strings.Contains(err.Error(), "refusing to remove non-regular entry") {
		t.Fatalf("cleanup error = %v, want non-regular quarantine rejection", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1 for preserved non-regular quarantine", syncCalls)
	}
	info, statErr := os.Lstat(quarantinePath)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("interrupted quarantine directory was not restored: info=%v err=%v", info, statErr)
	}
	got, readErr := os.ReadFile(child)
	if readErr != nil || string(got) != payload {
		t.Fatalf("quarantine directory contents changed: data=%q err=%v", got, readErr)
	}
	entries, readDirErr := os.ReadDir(root)
	if readDirErr != nil {
		t.Fatal(readDirErr)
	}
	if len(entries) != 2 {
		t.Fatalf("directory entries after preserving non-regular quarantine = %v, want WAL plus quarantine directory", entries)
	}
}

func TestWALSnapshotPinnedTempCleanupReportsSyncFailureAfterRemoval(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"owned.tmp")
	if err := os.WriteFile(temp, []byte("stale snapshot temp"), 0600); err != nil {
		t.Fatal(err)
	}
	syncFailure := errors.New("injected sync failure after stale temp removal")
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return syncFailure
	})
	if !errors.Is(err, syncFailure) {
		t.Fatalf("cleanup error = %v, want injected sync failure", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1 after successful removal", syncCalls)
	}
	if _, statErr := os.Lstat(temp); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("stale temp remains after successful unlink: %v", statErr)
	}
}

func TestWALSnapshotPinnedTempCleanupPersistsMixedRemovalAndRejection(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	owned := filepath.Join(root, prefix+"owned.tmp")
	rejected := filepath.Join(root, prefix+"rejected.tmp")
	target := filepath.Join(t.TempDir(), "outside-target")
	const payload = "must survive"
	if err := os.WriteFile(owned, []byte("remove me"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, rejected); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return got.Sync()
	})
	if err == nil || !strings.Contains(err.Error(), "refusing to remove non-regular entry") {
		t.Fatalf("cleanup error = %v, want rejected symlink diagnostic", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want one sync for the mixed batch", syncCalls)
	}
	if _, statErr := os.Lstat(owned); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("owned regular temp was not removed: %v", statErr)
	}
	if info, statErr := os.Lstat(rejected); statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rejected symlink was not restored: info=%v err=%v", info, statErr)
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil || string(got) != payload {
		t.Fatalf("external symlink target changed: data=%q err=%v", got, readErr)
	}
	entries, readDirErr := os.ReadDir(root)
	if readDirErr != nil {
		t.Fatal(readDirErr)
	}
	if len(entries) != 2 {
		t.Fatalf("directory entries after mixed cleanup = %v, want WAL plus rejected symlink", entries)
	}
}

func TestWALSnapshotPinnedTempCleanupDetectsWALReplacementDuringSync(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"owned.tmp")
	if err := os.WriteFile(temp, []byte("stale snapshot temp"), 0600); err != nil {
		t.Fatal(err)
	}
	originalWAL := walPath + ".original"
	const replacementPayload = "replacement WAL must remain selected"
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		if err := os.Rename(walPath, originalWAL); err != nil {
			return err
		}
		return os.WriteFile(walPath, []byte(replacementPayload), 0600)
	})
	if !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("cleanup error = %v, want WAL path replacement error", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync callback calls = %d, want 1", syncCalls)
	}
	if _, statErr := os.Lstat(temp); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("stale temp remains after cleanup: %v", statErr)
	}
	got, readErr := os.ReadFile(walPath)
	if readErr != nil || string(got) != replacementPayload {
		t.Fatalf("replacement WAL changed: data=%q err=%v", got, readErr)
	}
	originalInfo, originalErr := os.Stat(originalWAL)
	pinnedInfo, pinnedErr := walFile.Stat()
	if originalErr != nil || pinnedErr != nil || !os.SameFile(originalInfo, pinnedInfo) {
		t.Fatalf("original WAL inode was not preserved through replacement: original=%v pinned=%v errors=%v/%v", originalInfo, pinnedInfo, originalErr, pinnedErr)
	}
}

func TestWALSnapshotPinnedTempCleanupDetectsWALReplacementDuringQuarantine(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"owned.tmp")
	if err := os.WriteFile(temp, []byte("stale snapshot temp"), 0600); err != nil {
		t.Fatal(err)
	}
	originalWAL := walPath + ".original"
	const replacementPayload = "replacement installed during quarantine"
	syncCalls := 0
	quarantineCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return got.Sync()
	}, func(string) error {
		quarantineCalls++
		if err := os.Rename(walPath, originalWAL); err != nil {
			return err
		}
		return os.WriteFile(walPath, []byte(replacementPayload), 0600)
	})
	if !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("cleanup error = %v, want WAL path replacement error", err)
	}
	if quarantineCalls != 1 {
		t.Fatalf("after-quarantine hook calls = %d, want 1", quarantineCalls)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync callback calls = %d, want 1", syncCalls)
	}
	gotTemp, tempErr := os.ReadFile(temp)
	if tempErr != nil || string(gotTemp) != "stale snapshot temp" {
		t.Fatalf("stale temp was not restored after WAL replacement during quarantine: data=%q err=%v", gotTemp, tempErr)
	}
	got, readErr := os.ReadFile(walPath)
	if readErr != nil || string(got) != replacementPayload {
		t.Fatalf("replacement WAL changed: data=%q err=%v", got, readErr)
	}
	originalInfo, originalErr := os.Stat(originalWAL)
	pinnedInfo, pinnedErr := walFile.Stat()
	if originalErr != nil || pinnedErr != nil || !os.SameFile(originalInfo, pinnedInfo) {
		t.Fatalf("original WAL inode was not preserved: original=%v pinned=%v errors=%v/%v", originalInfo, pinnedInfo, originalErr, pinnedErr)
	}
}


func TestWALSnapshotPinnedTempCleanupDetectsWALReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"owned.tmp")
	if err := os.WriteFile(temp, []byte("stale snapshot temp"), 0600); err != nil {
		t.Fatal(err)
	}
	originalWAL := walPath + ".original"
	const replacementPayload = "replacement installed after enumeration"
	enumerationCalls := 0
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return got.Sync()
	}, func() error {
		enumerationCalls++
		if err := os.Rename(walPath, originalWAL); err != nil {
			return err
		}
		return os.WriteFile(walPath, []byte(replacementPayload), 0600)
	}, nil)
	if !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("cleanup error = %v, want WAL path replacement error", err)
	}
	if enumerationCalls != 1 {
		t.Fatalf("after-enumeration hook calls = %d, want 1", enumerationCalls)
	}
	if syncCalls != 0 {
		t.Fatalf("directory sync callback calls = %d, want 0 before any cleanup mutation", syncCalls)
	}
	gotTemp, tempErr := os.ReadFile(temp)
	if tempErr != nil || string(gotTemp) != "stale snapshot temp" {
		t.Fatalf("stale temp changed after WAL replacement following enumeration: data=%q err=%v", gotTemp, tempErr)
	}
	got, readErr := os.ReadFile(walPath)
	if readErr != nil || string(got) != replacementPayload {
		t.Fatalf("replacement WAL changed: data=%q err=%v", got, readErr)
	}
	originalInfo, originalErr := os.Stat(originalWAL)
	pinnedInfo, pinnedErr := walFile.Stat()
	if originalErr != nil || pinnedErr != nil || !os.SameFile(originalInfo, pinnedInfo) {
		t.Fatalf("original WAL inode was not preserved: original=%v pinned=%v errors=%v/%v", originalInfo, pinnedInfo, originalErr, pinnedErr)
	}
}


func TestWALSnapshotPinnedTempCleanupPreservesEntryReplacedAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"owned.tmp")
	const originalPayload = "enumerated stale temp"
	const replacementPayload = "replacement must not be deleted"
	if err := os.WriteFile(temp, []byte(originalPayload), 0600); err != nil {
		t.Fatal(err)
	}
	originalPath := temp + ".original"
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func(got *os.File) error {
		syncCalls++
		if got != directory {
			t.Fatal("directory sync callback received a different directory handle")
		}
		return got.Sync()
	}, func() error {
		if err := os.Rename(temp, originalPath); err != nil {
			return err
		}
		return os.WriteFile(temp, []byte(replacementPayload), 0600)
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "replaced after directory enumeration") {
		t.Fatalf("cleanup error = %v, want replaced-entry rejection", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1 after quarantine/restore", syncCalls)
	}
	gotOriginal, readErr := os.ReadFile(originalPath)
	if readErr != nil || string(gotOriginal) != originalPayload {
		t.Fatalf("enumerated inode changed: data=%q err=%v", gotOriginal, readErr)
	}
	gotReplacement, readErr := os.ReadFile(temp)
	if readErr != nil || string(gotReplacement) != replacementPayload {
		t.Fatalf("replacement entry was not restored unchanged: data=%q err=%v", gotReplacement, readErr)
	}
}

func TestWALSnapshotPinnedTempCleanupAbortsAfterEnumerationError(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"owned.tmp")
	const sentinel = "stale snapshot temp remains until enumeration succeeds"
	if err := os.WriteFile(temp, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	injectedErr := errors.New("injected post-enumeration failure")
	syncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func(*os.File) error {
		syncCalls++
		return nil
	}, func() error {
		return injectedErr
	}, nil)
	if !errors.Is(err, injectedErr) {
		t.Fatalf("cleanup error = %v, want injected enumeration error", err)
	}
	if syncCalls != 0 {
		t.Fatalf("directory sync calls = %d, want 0 before any mutation", syncCalls)
	}
	got, readErr := os.ReadFile(temp)
	if readErr != nil || got != []byte(sentinel) {
		t.Fatalf("stale temp changed after enumeration failure: data=%q err=%v", got, readErr)
	}
}


func TestWALLeaseMarkerRemovalPreservesQuarantineAfterRestoreCollision(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	original := []byte("original owned marker")
	replacement := []byte("replacement marker must survive")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected post-quarantine validation failure")
	var quarantineName string
	err = removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, nil, func(gotPath, quarantine string) error {
		if gotPath != path {
			t.Fatalf("quarantine hook path = %q, want %q", gotPath, path)
		}
		quarantineName = quarantine
		if err := os.WriteFile(path, replacement, 0600); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("removal error = %v, want injected post-quarantine failure", err)
	}
	if !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("removal error = %v, want restore-name collision", err)
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement marker changed: got=%q err=%v", got, readErr)
	}
	if quarantineName == "" {
		t.Fatal("quarantine name was not recorded")
	}
	quarantined, readErr := os.ReadFile(filepath.Join(directory, quarantineName))
	if readErr != nil || !bytes.Equal(quarantined, original) {
		t.Fatalf("original marker was not preserved under quarantine name %q: got=%q err=%v", quarantineName, quarantined, readErr)
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 2 {
		t.Fatalf("directory entries after restore collision = %v, want replacement and preserved quarantine", entries)
	}
}


func TestWALWriterLeaseMarkerRemovalRestoresOwnedMarkerAfterQuarantineFailure(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	original := []byte("original owned marker")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected post-quarantine failure")
	var quarantineName string
	err = removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, nil, func(gotPath, quarantine string) error {
		if gotPath != path {
			t.Fatalf("quarantine hook path = %q, want %q", gotPath, path)
		}
		quarantineName = quarantine
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("removal error = %v, want injected post-quarantine failure", err)
	}
	if quarantineName == "" {
		t.Fatal("quarantine name was not recorded")
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(got, original) {
		t.Fatalf("owned marker was not restored: got=%q err=%v", got, readErr)
	}
	restoredInfo, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(markerInfo, restoredInfo) {
		t.Fatalf("restored marker identity changed: info=%v err=%v", restoredInfo, statErr)
	}
	if _, statErr := os.Lstat(filepath.Join(directory, quarantineName)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("quarantine entry remains after successful restoration: %v", statErr)
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("directory entries after successful restoration = %v, want only original marker", entries)
	}
}


func TestWALWriterLeaseMarkerRemovalLeavesMarkerUntouchedWhenPreQuarantineFails(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	original := []byte("owned marker before quarantine")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected pre-quarantine failure")
	err = removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, func(gotPath string) error {
		if gotPath != path {
			t.Fatalf("pre-quarantine hook path = %q, want %q", gotPath, path)
		}
		return injected
	}, nil)
	if !errors.Is(err, injected) {
		t.Fatalf("removal error = %v, want injected pre-quarantine cause", err)
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(got, original) {
		t.Fatalf("marker changed after pre-quarantine failure: got=%q err=%v", got, readErr)
	}
	afterInfo, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(markerInfo, afterInfo) {
		t.Fatalf("marker identity changed after pre-quarantine failure: info=%v err=%v", afterInfo, statErr)
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("directory entries after pre-quarantine failure = %v, want only original marker", entries)
	}
}


func TestWALWriterLeaseMarkerRemovalRestoresReplacementInstalledBeforeQuarantine(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	originalPath := filepath.Join(directory, "operations.wal.writer-lock.original")
	original := []byte("original marker moved aside by replacement")
	replacement := []byte("replacement installed after identity validation")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, func(gotPath string) error {
		if gotPath != path {
			t.Fatalf("pre-quarantine hook path = %q, want %q", gotPath, path)
		}
		if err := os.Rename(path, originalPath); err != nil {
			return err
		}
		return os.WriteFile(path, replacement, 0600)
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "replacement restored") {
		t.Fatalf("removal error = %v, want replacement-restored diagnostic", err)
	}

	got, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement marker was not restored: got=%q err=%v", got, readErr)
	}
	originalGot, readErr := os.ReadFile(originalPath)
	if readErr != nil || !bytes.Equal(originalGot, original) {
		t.Fatalf("original marker moved by the hook changed: got=%q err=%v", originalGot, readErr)
	}
	originalInfo, statErr := os.Lstat(originalPath)
	if statErr != nil || !os.SameFile(markerInfo, originalInfo) {
		t.Fatalf("original marker identity changed: info=%v err=%v", originalInfo, statErr)
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 2 {
		t.Fatalf("directory entries after replacement race = %v, want replacement and original marker", entries)
	}
}


func TestWALWriterLeaseMarkerRemovalRejectsHardLinkAlias(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "operations.wal.writer-lock")
	alias := filepath.Join(directory, "marker-alias")
	payload := []byte("owned writer lease marker")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = removeHostArgumentTransactionWALLeaseMarker(path, directoryInfo, markerInfo)
	if err == nil || !strings.Contains(err.Error(), "exactly one hard link") {
		t.Fatalf("removal error = %v, want hard-link alias rejection", err)
	}
	for _, candidate := range []string{path, alias} {
		got, readErr := os.ReadFile(candidate)
		if readErr != nil || !bytes.Equal(got, payload) {
			t.Fatalf("marker alias %q changed: data=%q err=%v", candidate, got, readErr)
		}
	}
}


func TestWALWriterLeaseMarkerCreationUsesRetainedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	directory := openTestDirectory(t, root)
	directoryInfo, err := directory.Stat()
	if err != nil { t.Fatal(err) }

	displaced := root + ".original"
	if err := os.Rename(root, displaced); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }

	markerPath := filepath.Join(root, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil { t.Fatalf("create marker through retained directory: %v", err) }
	if err := marker.Close(); err != nil { t.Fatal(err) }

	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory received marker: %v", err)
	}
	pinnedMarker := filepath.Join(displaced, "registry.wal.writer-lock")
	info, err := os.Lstat(pinnedMarker)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("pinned directory marker missing or invalid: info=%v err=%v", info, err)
	}
}


func TestWALWriterLeaseRemovalUsesRetainedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	directory := openTestDirectory(t, root)
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	markerPath := filepath.Join(root, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("retained directory lease marker")
	if _, err := marker.Write(payload); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	if err := marker.Sync(); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	if err := marker.Close(); err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(filepath.Join(root, filepath.Base(markerPath)))
	if err != nil {
		t.Fatal(err)
	}

	displaced := root + ".original"
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("remove marker through retained directory: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pinned directory marker remains after removal: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement directory was modified: %v", entries)
	}
}

func TestWALSnapshotTempQuarantineRestoreFailurePreservesBothEntries(t *testing.T) {
	dir := t.TempDir()
	walPath := filepath.Join(dir, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	tempName := walSnapshotTempPatternPrefix(walPath+".snapshot") + "orphan.tmp"
	tempPath := filepath.Join(dir, tempName)
	const originalPayload = "original quarantined stale temp"
	const replacementPayload = "new owner replacement at original path"
	if err := os.WriteFile(tempPath, []byte(originalPayload), 0600); err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected post-quarantine validation failure")
	quarantinePath := ""
	removed, cleanupErr := quarantineAndRemoveWALSnapshotTempWithHook(int(directory.Fd()), tempName, walSnapshotTempPatternPrefix(walPath+".snapshot"), func(quarantineName string) error {
		quarantinePath = filepath.Join(dir, quarantineName)
		if err := os.WriteFile(tempPath, []byte(replacementPayload), 0600); err != nil {
			return err
		}
		return injected
	})
	if removed {
		t.Fatal("quarantine cleanup reported removal after restore was blocked")
	}
	if !errors.Is(cleanupErr, injected) || !strings.Contains(cleanupErr.Error(), "restore quarantined entry") {
		t.Fatalf("cleanup error = %v; want injected validation and explicit restore failure", cleanupErr)
	}
	replacement, err := os.ReadFile(tempPath)
	if err != nil || string(replacement) != replacementPayload {
		t.Fatalf("replacement at original path changed: data=%q err=%v", replacement, err)
	}
	quarantined, err := os.ReadFile(quarantinePath)
	if err != nil || string(quarantined) != originalPayload {
		t.Fatalf("original quarantined entry is not recoverable at %q: data=%q err=%v", quarantinePath, quarantined, err)
	}

	// Simulate a later recovery pass after the original-path owner has moved
	// its entry out of the stale-temp namespace. The stranded quarantine name
	// is intentionally within that namespace, so normal pinned cleanup can
	// reclaim it after fresh enumeration and identity/link-count validation.
	if err := os.Rename(tempPath, tempPath+".preserved"); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(dir *os.File) error {
		return dir.Sync()
	}); err != nil {
		t.Fatalf("later stale-temp recovery pass: %v", err)
	}
	if _, err := os.Lstat(quarantinePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stranded quarantine entry remains after recovery pass: %v", err)
	}
	preservedReplacement, err := os.ReadFile(tempPath + ".preserved")
	if err != nil || string(preservedReplacement) != replacementPayload {
		t.Fatalf("replacement moved outside stale-temp namespace was not preserved: data=%q err=%v", preservedReplacement, err)
	}
}

func TestRecoveryLeaseReleasePreservesQuarantineAfterRestoreCollision(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "recovery-lease-release-quarantine-restore-collision")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	fileLease, ok := lease.(*fileHostArgumentTransactionMutationBatchRecoveryLease)
	if !ok {
		t.Fatalf("lease type = %T, want *fileHostArgumentTransactionMutationBatchRecoveryLease", lease)
	}

	original, err := os.ReadFile(fileLease.path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := []byte("replacement marker must survive Release restore collision")
	injected := errors.New("injected post-quarantine Release failure")
	var quarantineName string
	fileLease.removeMarker = func(gotRoot string, identity os.FileInfo, name string, expected []byte) error {
		return removeRecoveryEntryAtRootWithHooks(gotRoot, identity, name, expected, nil, func(gotPath, quarantine string) error {
			if gotPath != fileLease.path {
				t.Fatalf("post-quarantine path = %q, want %q", gotPath, fileLease.path)
			}
			quarantineName = quarantine
			if err := os.WriteFile(gotPath, replacement, 0600); err != nil {
				return err
			}
			return injected
		})
	}

	err = lease.Release()
	if !errors.Is(err, injected) {
		t.Fatalf("Release error = %v, want injected post-quarantine failure", err)
	}
	if !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("Release error = %v, want restore-name collision", err)
	}
	got, readErr := os.ReadFile(fileLease.path)
	if readErr != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement marker changed: got=%q err=%v", got, readErr)
	}
	if quarantineName == "" {
		t.Fatal("quarantine name was not recorded")
	}
	quarantined, readErr := os.ReadFile(filepath.Join(root, quarantineName))
	if readErr != nil || !bytes.Equal(quarantined, original) {
		t.Fatalf("original marker was not preserved under quarantine name %q: got=%q err=%v", quarantineName, quarantined, readErr)
	}
}

func TestRecoveryLeaseMarkerQuarantinePreservesSameContentReplacement(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	const name = "marker.json"
	path := filepath.Join(root, name)
	originalPath := path + ".original"
	payload := []byte(`{"version":2,"token":"same-content"}`)
	if err := os.WriteFile(path, payload, 0600); err != nil { t.Fatal(err) }
	originalInfo, err := os.Lstat(path)
	if err != nil { t.Fatal(err) }

	err = removeRecoveryEntryAtRootWithHooks(root, identity, name, payload, func(gotPath string) error {
		if gotPath != path { t.Fatalf("pre-quarantine path=%q want=%q", gotPath, path) }
		if err := os.Rename(path, originalPath); err != nil { return err }
		return os.WriteFile(path, payload, 0600)
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "replacement restored") {
		t.Fatalf("removal error=%v, want same-content replacement rejection", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, err)
	}
	movedInfo, err := os.Lstat(originalPath)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("original marker identity was not preserved: info=%v err=%v", movedInfo, err)
	}
	original, err := os.ReadFile(originalPath)
	if err != nil || !bytes.Equal(original, payload) {
		t.Fatalf("original marker content changed: data=%q err=%v", original, err)
	}
}


// The portable fallback regression lives in the shared Unix test file, which
// also builds on Linux. Linux skips that test at runtime, so provide a
// compile-only stub for the fallback-only hook that is absent from Linux code.
func removeRecoveryEntryAtRootWithOpenHook(root string, expected os.FileInfo, name string, expectedData []byte, afterLstat func() error) error {
	panic("portable recovery marker fallback hook must not run on Linux")
}


func TestRecoveryTempCleanupPreservesSameContentReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-enumerated.tmp"
	path := filepath.Join(root, name)
	displaced := path + ".displaced"
	payload := []byte("same-content Linux recovery temp replacement")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempsAtRootWithEnumerationHook(root, rootInfo, []string{".recovery-lease-key-"}, func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.WriteFile(path, payload, 0600)
	})
	if err == nil || !strings.Contains(err.Error(), "changed after directory enumeration") {
		t.Fatalf("cleanup error = %v, want identity-change rejection", err)
	}
	replacement, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(replacement, payload) {
		t.Fatalf("replacement temp changed: data=%q err=%v", replacement, err)
	}
	movedInfo, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("enumerated original temp identity changed: info=%v err=%v", movedInfo, err)
	}
}


func TestRecoveryTempCleanupRejectsSymlinkReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-symlink.tmp"
	path := filepath.Join(root, name)
	displaced := path + ".displaced"
	target := filepath.Join(t.TempDir(), "outside")
	foreign := []byte("external recovery temp target")
	if err := os.WriteFile(path, []byte("owned orphan temp"), 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, foreign, 0600); err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempsAtRootWithEnumerationHook(root, rootInfo, []string{".recovery-lease-key-"}, func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.Symlink(target, path)
	})
	if err == nil {
		t.Fatal("cleanup accepted a symlink substituted after enumeration")
	}
	linkInfo, err := os.Lstat(path)
	if err != nil || linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("replacement symlink was removed or changed: info=%v err=%v", linkInfo, err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, foreign) {
		t.Fatalf("symlink target changed: data=%q err=%v", got, err)
	}
	movedInfo, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("enumerated original temp identity changed: info=%v err=%v", movedInfo, err)
	}
}


func TestRecoveryTempCleanupRetriesAfterQuarantineFailure(t *testing.T) {
	root := t.TempDir()
	directoryInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-retry.tmp"
	path := filepath.Join(root, name)
	payload := []byte("recovery temp survives quarantine failure")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected post-quarantine failure")
	quarantineObserved := false

	err = cleanupRecoveryTempEntryAtRootWithHooks(root, directoryInfo, name, originalInfo, nil,
		func(originalPath, quarantinePath string) error {
			quarantineObserved = true
			if originalPath != path {
				t.Fatalf("quarantine original path = %q, want %q", originalPath, path)
			}
			if quarantinePath == path || filepath.Dir(quarantinePath) != root {
				t.Fatalf("invalid quarantine path %q", quarantinePath)
			}
			return injected
		})
	if !errors.Is(err, injected) {
		t.Fatalf("cleanup error = %v, want injected post-quarantine failure", err)
	}
	if !quarantineObserved {
		t.Fatal("post-quarantine hook was not called")
	}
	restoredInfo, err := os.Lstat(path)
	if err != nil || !os.SameFile(originalInfo, restoredInfo) {
		t.Fatalf("original temp was not restored after quarantine failure: info=%v err=%v", restoredInfo, err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(restored, payload) {
		t.Fatalf("restored temp content changed: data=%q err=%v", restored, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("quarantine artifact leaked after successful restore: entries=%v", entries)
	}

	if err := cleanupRecoveryTempEntryAtRootWithHooks(root, directoryInfo, name, originalInfo, nil, nil); err != nil {
		t.Fatalf("cleanup retry after restored quarantine failure: %v", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retry did not remove original temp: %v", err)
	}
}


func TestWALSnapshotPinnedTempCleanupRetriesDirectorySyncAfterPriorFailure(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"retry.tmp")
	if err := os.WriteFile(temp, []byte("removed before failed directory sync"), 0600); err != nil {
		t.Fatal(err)
	}
	syncFailure := errors.New("injected first directory sync failure")
	firstSyncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		firstSyncCalls++
		if got != directory {
			t.Fatal("first sync callback received a different directory handle")
		}
		return syncFailure
	})
	if !errors.Is(err, syncFailure) {
		t.Fatalf("first cleanup error = %v, want injected directory sync failure", err)
	}
	if firstSyncCalls != 1 {
		t.Fatalf("first directory sync calls = %d, want 1", firstSyncCalls)
	}
	if _, statErr := os.Lstat(temp); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("stale temp remains after first cleanup: %v", statErr)
	}

	retrySyncCalls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(got *os.File) error {
		retrySyncCalls++
		if got != directory {
			t.Fatal("retry sync callback received a different directory handle")
		}
		return got.Sync()
	})
	if err != nil {
		t.Fatalf("retry cleanup and directory sync: %v", err)
	}
	if retrySyncCalls != 1 {
		t.Fatalf("retry directory sync calls = %d, want 1 even with no remaining temp entries", retrySyncCalls)
	}
}


func TestRecoveryTempCleanupRetriesDirectorySyncAfterFailure(t *testing.T) {
	root := t.TempDir()
	directoryInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-sync-retry.tmp"
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte("removed before failed directory sync"), 0600); err != nil {
		t.Fatal(err)
	}
	syncFailure := errors.New("injected recovery directory sync failure")
	firstSyncCalls := 0
	err = cleanupRecoveryTempsAtRootWithSyncHook(root, directoryInfo, []string{".recovery-sync-"}, func(dir *os.File) error {
		firstSyncCalls++
		if dir == nil {
			t.Fatal("first sync callback received nil directory")
		}
		return syncFailure
	}, nil)
	if !errors.Is(err, syncFailure) {
		t.Fatalf("first cleanup error = %v, want injected directory sync failure", err)
	}
	if firstSyncCalls != 1 {
		t.Fatalf("first directory sync calls = %d, want 1", firstSyncCalls)
	}
	if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("recovery temp remains after first cleanup: %v", statErr)
	}

	retrySyncCalls := 0
	err = cleanupRecoveryTempsAtRootWithSyncHook(root, directoryInfo, []string{".recovery-sync-"}, func(dir *os.File) error {
		retrySyncCalls++
		if dir == nil {
			t.Fatal("retry sync callback received nil directory")
		}
		return dir.Sync()
	}, nil)
	if err != nil {
		t.Fatalf("retry cleanup and directory sync: %v", err)
	}
	if retrySyncCalls != 1 {
		t.Fatalf("retry directory sync calls = %d, want 1 on empty cleanup pass", retrySyncCalls)
	}
}


func TestRecoveryLeaseMarkerLinuxReadRejectsOversizedMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".recovery-lease-marker-oversized")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 64*1024+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path); err == nil {
		t.Fatal("Linux marker reader accepted a marker larger than 64 KiB")
	}
}
