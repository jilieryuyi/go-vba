//go:build !linux
package govba

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWALSnapshotPortableRejectsSymlinkWithoutTouchingTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside.snapshot")
	const sentinel = "external snapshot must remain unchanged"
	if err := os.WriteFile(target, []byte(sentinel), 0400); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(t.TempDir(), "journal.wal")
	snapshotPath := walPath + ".snapshot"
	if err := os.Symlink(target, snapshotPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	directory, err := os.Open(filepath.Dir(walPath))
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	if _, err := statHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot stat accepted a symlink entry")
	}
	if _, err := openHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot open accepted a symlink entry")
	}
	if _, err := readHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot read accepted a symlink entry")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("symlink target changed: data=%q err=%v", got, err)
	}
	info, err := os.Lstat(snapshotPath)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("snapshot symlink entry was modified: info=%v err=%v", info, err)
	}
}

func TestWALSnapshotPortableTempCleanupRejectsSymlinkAndContinues(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "journal.wal.snapshot")
	target := filepath.Join(t.TempDir(), "outside.tmp")
	const sentinel = "external snapshot temp must remain unchanged"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	prefix := walSnapshotTempPatternPrefix(snapshotPath)
	symlinkPath := filepath.Join(root, prefix+"symlink.tmp")
	if err := os.Symlink(target, symlinkPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	regularPath := filepath.Join(root, prefix+"regular.tmp")
	if err := os.WriteFile(regularPath, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	// These targets expose a hard-link alias that must not be treated as an
	// exclusive orphan temp. The verifier is implemented on the supported
	// non-Linux platforms covered by this grouped test.
	switch runtime.GOOS {
	case "windows", "darwin", "freebsd", "openbsd", "netbsd", "dragonfly", "aix", "solaris":
	default:
		t.Skipf("hard-link count validation is not implemented on %s", runtime.GOOS)
	}
	hardlinkTarget := filepath.Join(t.TempDir(), "outside-hardlink.tmp")
	const hardlinkSentinel = "external hard-link target must remain unchanged"
	if err := os.WriteFile(hardlinkTarget, []byte(hardlinkSentinel), 0600); err != nil {
		t.Fatal(err)
	}
	hardlinkPath := filepath.Join(root, prefix+"hardlink.tmp")
	if err := os.Link(hardlinkTarget, hardlinkPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	directoryPath := filepath.Join(root, prefix+"directory.tmp")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}

	if err := cleanupStaleWALSnapshotTemps(snapshotPath); err == nil {
		t.Fatal("portable cleanup succeeded despite a symlink temp entry")
	}
	if _, err := os.Lstat(regularPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup did not continue to remove regular orphan: %v", err)
	}
	if info, err := os.Lstat(hardlinkPath); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("cleanup removed or changed hard-linked temp: info=%v err=%v", info, err)
	}
	hardlinkData, err := os.ReadFile(hardlinkTarget)
	if err != nil || string(hardlinkData) != hardlinkSentinel {
		t.Fatalf("hard-link target changed: data=%q err=%v", hardlinkData, err)
	}
	if info, err := os.Lstat(directoryPath); err != nil || !info.IsDir() {
		t.Fatalf("rejected directory temp changed: info=%v err=%v", info, err)
	}
	info, err := os.Lstat(symlinkPath)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rejected symlink temp changed: info=%v err=%v", info, err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("symlink target changed: data=%q err=%v", got, err)
	}
}

func TestWALOpenPortableRejectsSymlinkWithoutTouchingTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside.wal")
	const sentinel = "external WAL target must remain unchanged"
	if err := os.WriteFile(target, []byte(sentinel), 0400); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "journal.wal")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	directory, file, err := openHostArgumentTransactionWALFiles(path)
	if err == nil {
		if file != nil {
			_ = file.Close()
		}
		if directory != nil {
			_ = directory.Close()
		}
		t.Fatal("WAL opener accepted a symlink entry")
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil || string(got) != sentinel {
		t.Fatalf("symlink target changed: data=%q err=%v", got, readErr)
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink entry was modified: info=%v err=%v", info, statErr)
	}
}

// Source: host_argument_transaction_mutation_receipt_read_other_test.go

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

func TestRecoveryEpochReaderPortableRegularCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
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
	registerFileTransactionStoreCleanup(t, store)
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

func TestRecoveryLeaseMarkerReaderPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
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

func TestRecoveryLeaseOrphanTempCleanupPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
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


func TestWALSnapshotPortableTempCleanupPreservesReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "journal.wal.snapshot")
	prefix := walSnapshotTempPatternPrefix(snapshotPath)
	replacedPath := filepath.Join(root, prefix+"replaced.tmp")
	displacedPath := replacedPath + ".displaced"
	regularPath := filepath.Join(root, prefix+"regular.tmp")
	if err := os.WriteFile(replacedPath, []byte("enumerated original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(regularPath, []byte("independent orphan"), 0600); err != nil {
		t.Fatal(err)
	}

	err := cleanupStaleWALSnapshotTempsWithEnumerationHook(snapshotPath, func() error {
		if err := os.Rename(replacedPath, displacedPath); err != nil {
			return err
		}
		return os.WriteFile(replacedPath, []byte("replacement must survive"), 0600)
	})
	if err == nil {
		t.Fatal("cleanup succeeded after an enumerated temp was replaced")
	}
	if got, readErr := os.ReadFile(replacedPath); readErr != nil || string(got) != "replacement must survive" {
		t.Fatalf("replacement entry changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != "enumerated original" {
		t.Fatalf("displaced original changed: data=%q err=%v", got, readErr)
	}
	if _, statErr := os.Lstat(regularPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("cleanup did not continue removing independent orphan: %v", statErr)
	}
}

func TestWALWriterLeaseMarkerCreationRejectsReplacedParentDirectory(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "wal-dir")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	expectedDirectory, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the original directory open on Windows so its file ID cannot be
	// recycled after the rename. The production marker path is handle-relative;
	// the test must exercise its pathname-vs-pinned-handle check, not rely on
	// timestamp granularity to distinguish two rapidly created directories.
	var pinnedDirectory *os.File
	if runtime.GOOS == "windows" {
		pinnedDirectory, err = openHostArgumentTransactionStoreDirectoryPlatform(parent, expectedDirectory)
		if err != nil {
			t.Fatal(err)
		}
		defer pinnedDirectory.Close()
		expectedDirectory, err = pinnedDirectory.Stat()
		if err != nil {
			t.Fatal(err)
		}
	}

	displaced := filepath.Join(root, "wal-dir-displaced")
	if err := os.Rename(parent, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}

	markerPath := filepath.Join(parent, "journal.wal.writer-lock")
	currentDirectory, statErr := os.Stat(parent)
	if statErr != nil {
		t.Fatal(statErr)
	}
	// Windows os.SameFile may report a recycled directory file ID as the
	// same entry after rename/recreate. The Windows production path additionally
	// compares the directory creation timestamp; keep this generic fixture check
	// on platforms where os.SameFile is sufficient for this assertion.
	if runtime.GOOS != "windows" && os.SameFile(expectedDirectory, currentDirectory) {
		t.Fatalf("%s test setup did not produce a distinct replacement directory", runtime.GOOS)
	}
	var created *os.File
	var createErr error
	if runtime.GOOS == "windows" {
		created, createErr = createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(pinnedDirectory, markerPath, expectedDirectory, 0600)
	} else {
		created, createErr = createHostArgumentTransactionWALWriterLeaseMarker(markerPath, expectedDirectory, 0600)
	}
	if created != nil {
		_ = created.Close()
	}
	if createErr == nil {
		t.Fatalf("%s lease marker creation accepted a replaced parent directory", runtime.GOOS)
	}
	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory received a lease marker: %v", err)
	}
	if _, err := os.Stat(displaced); err != nil {
		t.Fatalf("original directory was not preserved at its displaced path: %v", err)
	}
}


func TestPortableWALWriterLeaseRemovalDoesNotFollowReplacedParent(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "aix" || runtime.GOOS == "solaris" {
		t.Skip("platform uses handle-relative marker deletion")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(root, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	if _, err := marker.Write([]byte("portable retained lease")); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	if err := marker.Close(); err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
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
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("portable fallback unexpectedly claimed safe removal after parent replacement")
	}
	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); err != nil {
		t.Fatalf("pinned marker was modified despite rejected path replacement: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement directory was modified: %v", entries)
	}
}




func TestAIXSolarisWALWriterLeaseMarkerOperationsStayPinnedToDirectory(t *testing.T) {
	if runtime.GOOS != "aix" && runtime.GOOS != "solaris" {
		t.Skip("AIX/Solaris descriptor-relative implementation")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(root, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	if _, err := marker.Write([]byte("pinned lease")); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	markerInfo, err := marker.Stat()
	closeErr := marker.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("marker stat=%v close=%v", err, closeErr)
	}
	displaced := root + ".original"
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("descriptor-relative removal failed after parent rename: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains in pinned original directory: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement directory was modified: %v", entries)
	}
}

func TestAIXSolarisWALWriterLeaseRemovalRejectsUnverifiedQuarantineHook(t *testing.T) {
	if runtime.GOOS != "aix" && runtime.GOOS != "solaris" {
		t.Skip("AIX/Solaris descriptor-relative implementation")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "wal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(directoryPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatal(err)
	}
	const markerPayload = "must remain until safe quarantine exists"
	if _, err := marker.Write([]byte(markerPayload)); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	markerInfo, err := marker.Stat()
	closeErr := marker.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("marker stat=%v close=%v", err, closeErr)
	}

	hookCalled := false
	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, markerPath, directoryInfo, markerInfo,
		func() error {
			hookCalled = true
			return nil
		},
	)
	if err == nil {
		t.Fatal("AIX/Solaris removal accepted an unsupported quarantine hook")
	}
	if hookCalled {
		t.Fatal("unsupported quarantine hook was invoked")
	}
	if got, readErr := os.ReadFile(markerPath); readErr != nil || string(got) != markerPayload {
		t.Fatalf("marker changed after rejected quarantine request: data=%q err=%v", got, readErr)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("descriptor-relative cleanup after rejected hook: %v", err)
	}
}

func TestAIXSolarisWALWriterLeaseRejectsGroupWorldWritableDirectory(t *testing.T) {
	if runtime.GOOS != "aix" && runtime.GOOS != "solaris" {
		t.Skip("AIX/Solaris descriptor-relative implementation")
	}
	directoryPath := filepath.Join(t.TempDir(), "wal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(directoryPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if err := os.Chmod(directoryPath, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600); err == nil {
		t.Fatal("marker creation accepted a group/world-writable WAL directory")
	}
	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unsafe directory creation left a marker behind: %v", err)
	}
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := marker.Write([]byte("protected lease")); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	markerInfo, statErr := marker.Stat()
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil {
		t.Fatalf("inspect marker: stat=%v close=%v", statErr, closeErr)
	}
	if err := os.Chmod(directoryPath, 0777); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("marker removal accepted a group/world-writable WAL directory")
	}
	if _, err := os.Lstat(markerPath); err != nil {
		t.Fatalf("unsafe-directory rejection removed the marker: %v", err)
	}
	if _, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath); err == nil {
		t.Fatal("marker open accepted a group/world-writable WAL directory")
	}
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("marker removal failed after restoring safe directory mode: %v", err)
	}
}

func TestAIXSolarisWALWriterLeaseRemovalRejectsHardLinkedMarker(t *testing.T) {
	if runtime.GOOS != "aix" && runtime.GOOS != "solaris" {
		t.Skip("AIX/Solaris descriptor-relative implementation")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "wal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(directoryPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := marker.Write([]byte("hard-linked lease")); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	markerInfo, err := marker.Stat()
	closeErr := marker.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("marker stat=%v close=%v", err, closeErr)
	}
	hardLinkPath := filepath.Join(directoryPath, "unexpected-hard-link")
	if err := os.Link(markerPath, hardLinkPath); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("removal accepted a WAL writer lease marker with multiple hard links")
	}
	for _, path := range []string{markerPath, hardLinkPath} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("hard-linked marker entry %q was unexpectedly removed: %v", path, err)
		}
	}
	if err := os.Remove(hardLinkPath); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("removal failed after restoring single-link marker: %v", err)
	}
}

func TestAIXSolarisWALFilesAndSnapshotsUsePinnedDirectory(t *testing.T) {
	if runtime.GOOS != "aix" && runtime.GOOS != "solaris" {
		t.Skip("AIX/Solaris descriptor-relative implementation")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, wal, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer wal.Close()
	if _, err := wal.Write([]byte("wal-data")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walPath+".snapshot", []byte("snapshot-data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, wal, nil); err != nil {
		t.Fatalf("verify pinned WAL: %v", err)
	}
	got, err := readHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil || string(got) != "snapshot-data" {
		t.Fatalf("read pinned snapshot = %q, err=%v", got, err)
	}
	displaced := root + ".original"
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, wal, nil); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("expected public WAL path replacement to be rejected, got %v", err)
	}
	got, err = readHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil || string(got) != "snapshot-data" {
		t.Fatalf("read snapshot through pinned directory after parent rename = %q, err=%v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "registry.wal")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory unexpectedly contains WAL: %v", err)
	}
}

func TestWALSnapshotPortablePinnedCleanupRejectsReplacedParentBeforeMutation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows directory-handle rename semantics differ")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "journal.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	orphan := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"orphan.tmp")
	const orphanPayload = "orphan in pinned original directory"
	if err := os.WriteFile(orphan, []byte(orphanPayload), 0600); err != nil {
		t.Fatal(err)
	}

	displaced := root + ".original"
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("portable cleanup accepted a replaced WAL parent directory")
	}
	if got, err := os.ReadFile(filepath.Join(displaced, filepath.Base(orphan))); err != nil || string(got) != orphanPayload {
		t.Fatalf("cleanup mutated pinned original directory: payload=%q err=%v", got, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement directory was modified: %v", entries)
	}
}


func TestPortableWALWriterLeaseRemovalRejectsMarkerReplacementBeforeUnlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses handle-relative marker deletion")
	}
	root := t.TempDir()
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(root, "registry.wal.writer-lock")
	if err := os.WriteFile(path, []byte("original lease marker"), 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	displaced := path + ".displaced"
	if err := os.Rename(path, displaced); err != nil {
		t.Fatal(err)
	}
	const replacementPayload = "new owner marker must survive"
	if err := os.WriteFile(path, []byte(replacementPayload), 0600); err != nil {
		t.Fatal(err)
	}

	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, originalInfo); err == nil {
		t.Fatal("portable removal accepted a marker replaced after identity capture")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != replacementPayload {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, err)
	}
	original, err := os.ReadFile(displaced)
	if err != nil || string(original) != "original lease marker" {
		t.Fatalf("displaced original marker changed: data=%q err=%v", original, err)
	}
}


func TestPortableWALWriterLeaseRemovalRejectsSymlinkReplacementBeforeUnlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses handle-relative marker deletion")
	}
	root := t.TempDir()
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(root, "registry.wal.writer-lock")
	if err := os.WriteFile(path, []byte("original lease marker"), 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	displaced := path + ".displaced"
	if err := os.Rename(path, displaced); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside-marker")
	const targetPayload = "external target must survive"
	if err := os.WriteFile(target, []byte(targetPayload), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, originalInfo); err == nil {
		t.Fatal("portable removal accepted a symlink replacing the captured marker")
	}
	linkInfo, err := os.Lstat(path)
	if err != nil || linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("replacement symlink changed: info=%v err=%v", linkInfo, err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != targetPayload {
		t.Fatalf("external symlink target changed: data=%q err=%v", got, err)
	}
	original, err := os.ReadFile(displaced)
	if err != nil || string(original) != "original lease marker" {
		t.Fatalf("displaced original marker changed: data=%q err=%v", original, err)
	}
}

func TestPortableWALWriterLeaseFailedCreateCleanupRetriesDirectorySyncAfterMarkerRemoval(t *testing.T) {
	root := t.TempDir()
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	markerPath := filepath.Join(root, "registry.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("created marker"), 0600); err != nil {
		t.Fatal(err)
	}
	createdInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(markerPath); err != nil {
		t.Fatal(err)
	}

	syncFailure := errors.New("injected directory sync failure")
	syncCalls := 0
	syncDirectory := func(*os.File) error {
		syncCalls++
		if syncCalls == 1 {
			return syncFailure
		}
		return nil
	}
	if err := removeCreatedHostArgumentTransactionWALWriterLeaseMarkerWithSync(
		directory, markerPath, directoryInfo, createdInfo, syncDirectory,
	); !errors.Is(err, syncFailure) {
		t.Fatalf("first cleanup retry=%v; want injected sync failure", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls after first attempt=%d; want 1", syncCalls)
	}

	if err := removeCreatedHostArgumentTransactionWALWriterLeaseMarkerWithSync(
		directory, markerPath, directoryInfo, createdInfo, syncDirectory,
	); err != nil {
		t.Fatalf("retry cleanup after marker removal: %v", err)
	}
	if syncCalls != 2 {
		t.Fatalf("directory sync calls after retry=%d; want 2", syncCalls)
	}
	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retry recreated or retained removed marker: %v", err)
	}
}


func TestDarwinWALWriterLeaseMarkerCreationStaysOnPinnedDirectory(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Darwin descriptor-relative lease creation implementation only")
	}
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	displaced := filepath.Join(parent, "journal-original")
	if err := os.Rename(directoryPath, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(
		directory, markerPath, directoryInfo, 0600,
	)
	if err != nil {
		t.Fatalf("create marker relative to pinned directory after parent-path replacement: %v", err)
	}
	if err := marker.Close(); err != nil {
		t.Fatalf("close created marker: %v", err)
	}

	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); err != nil {
		t.Fatalf("marker was not created in the pinned original directory: %v", err)
	}
	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory unexpectedly received marker: %v", err)
	}
}


func TestDarwinWALWriterLeaseMarkerRemovalStaysOnPinnedDirectory(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Darwin descriptor-relative lease removal implementation only")
	}
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("original marker"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}

	displaced := filepath.Join(parent, "journal-original")
	if err := os.Rename(directoryPath, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(
		directory, markerPath, directoryInfo, markerInfo,
	); err != nil {
		t.Fatalf("remove marker relative to pinned directory after parent-path replacement: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains in pinned original directory: %v", err)
	}
	if entries, err := os.ReadDir(directoryPath); err != nil || len(entries) != 0 {
		t.Fatalf("replacement directory was affected or unreadable: entries=%v err=%v", entries, err)
	}
}

// TestDarwinWALWriterLeaseMarkerRemovalRejectsUnsafeDirectoryAndHardLinks
// keeps the Darwin-specific ownership and single-link preconditions explicit.
func TestDarwinWALWriterLeaseMarkerRemovalRejectsUnsafeDirectoryAndHardLinks(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Darwin descriptor-relative lease removal implementation only")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("lease marker"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(directoryPath, 0770); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("removal accepted a group-writable pinned directory")
	}
	if _, err := os.Lstat(markerPath); err != nil {
		t.Fatalf("unsafe-directory rejection removed marker: %v", err)
	}
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}

	hardLinkPath := filepath.Join(root, "marker-hard-link")
	if err := os.Link(markerPath, hardLinkPath); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("removal accepted a multiply-linked marker")
	}
	if _, err := os.Lstat(markerPath); err != nil {
		t.Fatalf("hard-link rejection removed marker: %v", err)
	}
	if _, err := os.Lstat(hardLinkPath); err != nil {
		t.Fatalf("hard-link rejection changed external link: %v", err)
	}
}

func TestDarwinWALWriterLeaseMarkerRemovalRejectsSymlink(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Darwin descriptor-relative lease removal implementation only")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	targetPath := filepath.Join(root, "outside-marker")
	const sentinel = "external marker target must remain unchanged"
	if err := os.WriteFile(targetPath, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if err := os.Symlink(targetPath, markerPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("removal accepted a symlink marker")
	}
	if info, err := os.Lstat(markerPath); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rejected marker symlink was changed: info=%v err=%v", info, err)
	}
	got, err := os.ReadFile(targetPath)
	if err != nil || string(got) != sentinel {
		t.Fatalf("external symlink target changed: data=%q err=%v", got, err)
	}
}


func TestDarwinWALWriterLeaseMarkerRemovalRestoresEntryReplacedBeforeQuarantine(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Darwin exclusive descriptor-relative quarantine implementation only")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	const original = "original verified marker"
	const replacement = "unverified replacement marker"
	if err := os.WriteFile(markerPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	displacedPath := filepath.Join(directoryPath, "displaced-original")
	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, markerPath, directoryInfo, markerInfo,
		func() error {
			if err := os.Rename(markerPath, displacedPath); err != nil {
				return err
			}
			return os.WriteFile(markerPath, []byte(replacement), 0600)
		},
	)
	if err == nil {
		t.Fatal("removal accepted a final-name replacement made after identity validation")
	}
	gotOriginal, err := os.ReadFile(displacedPath)
	if err != nil || string(gotOriginal) != original {
		t.Fatalf("displaced original marker = %q, %v", gotOriginal, err)
	}
	gotReplacement, err := os.ReadFile(markerPath)
	if err != nil || string(gotReplacement) != replacement {
		t.Fatalf("replacement marker was not restored intact: got=%q err=%v", gotReplacement, err)
	}
	entries, err := os.ReadDir(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("unexpected quarantine residue or lost marker: entries=%v", entries)
	}
}


func TestDarwinWALWriterLeaseMarkerRemovalSupportsLongMarkerNames(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Darwin descriptor-relative quarantine implementation only")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("x", 220) + ".lease"
	markerPath := filepath.Join(directoryPath, name)
	if err := os.WriteFile(markerPath, []byte("long-name marker"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("remove long-name marker: %v", err)
	}
	entries, err := os.ReadDir(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("quarantine entry remained after successful removal: %v", entries)
	}
}


func TestBSDWALWriterLeaseMarkerOperationsStayOnPinnedDirectory(t *testing.T) {
	switch runtime.GOOS {
	case "freebsd", "openbsd", "netbsd", "dragonfly":
	default:
		t.Skip("BSD descriptor-relative WAL lease implementation only")
	}
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	displaced := filepath.Join(parent, "journal-original")
	if err := os.Rename(directoryPath, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(
		directory, markerPath, directoryInfo, 0600,
	)
	if err != nil {
		t.Fatalf("create marker relative to pinned BSD directory: %v", err)
	}
	markerInfo, err := marker.Stat()
	closeErr := marker.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("inspect/close created marker: stat=%v close=%v", err, closeErr)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(
		directory, markerPath, directoryInfo, markerInfo,
	); err != nil {
		t.Fatalf("remove marker relative to pinned BSD directory: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains in pinned original directory: %v", err)
	}
	if entries, err := os.ReadDir(directoryPath); err != nil || len(entries) != 0 {
		t.Fatalf("replacement directory was affected or unreadable: entries=%v err=%v", entries, err)
	}
}


func TestBSDWALWriterLeaseMarkerCreationRejectsWritableDirectory(t *testing.T) {
	switch runtime.GOOS {
	case "freebsd", "openbsd", "netbsd", "dragonfly":
	default:
		t.Skip("BSD descriptor-relative WAL lease implementation only")
	}
	directoryPath := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(directoryPath, 0777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directoryPath, 0777); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(
		directory, markerPath, directoryInfo, 0600,
	); err == nil {
		_ = marker.Close()
		t.Fatal("marker creation accepted a group/world-writable WAL directory")
	}
	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unsafe directory unexpectedly received a marker: %v", err)
	}
}


func TestBSDWALWriterLeaseMarkerRemovalRejectsSymlinkAndHardLinks(t *testing.T) {
	switch runtime.GOOS {
	case "freebsd", "openbsd", "netbsd", "dragonfly":
	default:
		t.Skip("BSD descriptor-relative WAL lease implementation only")
	}
	t.Run("symlink", func(t *testing.T) {
		directoryPath := filepath.Join(t.TempDir(), "journal")
		if err := os.Mkdir(directoryPath, 0700); err != nil {
			t.Fatal(err)
		}
		directory, err := os.Open(directoryPath)
		if err != nil {
			t.Fatal(err)
		}
		defer directory.Close()
		directoryInfo, err := directory.Stat()
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(t.TempDir(), "outside-marker")
		if err := os.WriteFile(target, []byte("outside"), 0600); err != nil {
			t.Fatal(err)
		}
		markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
		if err := os.Symlink(target, markerPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		markerInfo, err := os.Lstat(markerPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
			t.Fatal("marker removal accepted a symlink")
		}
		if _, err := os.Lstat(markerPath); err != nil {
			t.Fatalf("symlink entry was removed: %v", err)
		}
		if data, err := os.ReadFile(target); err != nil || string(data) != "outside" {
			t.Fatalf("symlink target changed: data=%q err=%v", data, err)
		}
	})
	t.Run("hardlink", func(t *testing.T) {
		directoryPath := filepath.Join(t.TempDir(), "journal")
		if err := os.Mkdir(directoryPath, 0700); err != nil {
			t.Fatal(err)
		}
		directory, err := os.Open(directoryPath)
		if err != nil {
			t.Fatal(err)
		}
		defer directory.Close()
		directoryInfo, err := directory.Stat()
		if err != nil {
			t.Fatal(err)
		}
		markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
		if err := os.WriteFile(markerPath, []byte("marker"), 0600); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "marker-link")
		if err := os.Link(markerPath, outside); err != nil {
			t.Skipf("hard links unavailable: %v", err)
		}
		markerInfo, err := os.Lstat(markerPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
			t.Fatal("marker removal accepted a multiply-linked file")
		}
		if _, err := os.Lstat(markerPath); err != nil {
			t.Fatalf("hard-linked marker entry was removed: %v", err)
		}
		if data, err := os.ReadFile(outside); err != nil || string(data) != "marker" {
			t.Fatalf("external hard-link target changed: data=%q err=%v", data, err)
		}
	})
}


func TestBSDWALWriterLeaseMarkerRemovalRejectsWritableDirectory(t *testing.T) {
	switch runtime.GOOS {
	case "freebsd", "openbsd", "netbsd", "dragonfly":
	default:
		t.Skip("BSD descriptor-relative WAL lease implementation only")
	}
	directoryPath := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, statErr := marker.Stat()
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil {
		t.Fatalf("inspect created marker: stat=%v close=%v", statErr, closeErr)
	}
	if err := os.Chmod(directoryPath, 0777); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("marker removal accepted a group/world-writable WAL directory")
	}
	if _, err := os.Lstat(markerPath); err != nil {
		t.Fatalf("marker was removed from an unsafe directory: %v", err)
	}
}


func TestBSDWALWriterLeaseRemovalRejectsDarwinOnlyHook(t *testing.T) {
	switch runtime.GOOS {
	case "openbsd", "netbsd", "dragonfly":
	default:
		t.Skip("non-FreeBSD BSD descriptor-relative WAL lease implementation only")
	}
	directoryPath := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("verified marker"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	hookCalled := false
	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, markerPath, directoryInfo, markerInfo,
		func() error {
			hookCalled = true
			return nil
		},
	)
	if err == nil {
		t.Fatal("BSD removal silently accepted a Darwin-only quarantine hook")
	}
	if hookCalled {
		t.Fatal("unsupported hook was unexpectedly invoked")
	}
	if _, err := os.Lstat(markerPath); err != nil {
		t.Fatalf("unsupported hook changed marker entry: %v", err)
	}
}


// TestFreeBSD16WALWriterLeaseMarkerRemovalRestoresEntryReplacedBeforeQuarantine
// verifies that exclusive renameat2 quarantine never consumes an unverified
// replacement at the stable marker name.
func TestFreeBSD16WALWriterLeaseMarkerRemovalRestoresEntryReplacedBeforeQuarantine(t *testing.T) {
	if runtime.GOOS != "freebsd" {
		t.Skip("FreeBSD renameat2 WAL quarantine implementation only")
	}
	root := t.TempDir()
	directoryPath := filepath.Join(root, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	const original = "original verified FreeBSD marker"
	const replacement = "replacement must survive"
	if err := os.WriteFile(markerPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	// A no-op hook proves the kernel actually executes renameat2 rather than
	// silently taking the legacy unlink path on an older release.
	successPath := filepath.Join(directoryPath, "successful-marker")
	if err := os.WriteFile(successPath, []byte("verified marker"), 0600); err != nil {
		t.Fatal(err)
	}
	successInfo, err := os.Lstat(successPath)
	if err != nil {
		t.Fatal(err)
	}
	successHookCalled := false
	successErr := removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, successPath, directoryInfo, successInfo,
		func() error { successHookCalled = true; return nil },
	)
	if !successHookCalled && successErr != nil && strings.Contains(successErr.Error(), "hook is unavailable on this BSD release") {
		t.Skip("FreeBSD kernel predates renameat2 (FreeBSD 16.0)")
	}
	if !successHookCalled || successErr != nil {
		t.Fatalf("FreeBSD 16 exclusive quarantine did not complete: hook=%v err=%v", successHookCalled, successErr)
	}
	if _, err := os.Lstat(successPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successfully quarantined marker remains: %v", err)
	}

	displacedPath := filepath.Join(directoryPath, "displaced-original")
	hookCalled := false
	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, markerPath, directoryInfo, markerInfo,
		func() error {
			hookCalled = true
			if err := os.Rename(markerPath, displacedPath); err != nil {
				return err
			}
			return os.WriteFile(markerPath, []byte(replacement), 0600)
		},
	)
	if !hookCalled && err != nil && strings.Contains(err.Error(), "hook is unavailable on this BSD release") {
		t.Skip("FreeBSD kernel predates renameat2 (FreeBSD 16.0)")
	}
	if !hookCalled {
		t.Fatalf("FreeBSD 16 quarantine hook was not invoked: %v", err)
	}
	if err == nil {
		t.Fatal("removal accepted a replacement installed after marker identity validation")
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != original {
		t.Fatalf("displaced original marker = %q, %v", got, readErr)
	}
	if got, readErr := os.ReadFile(markerPath); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement marker = %q, %v", got, readErr)
	}
	entries, readErr := os.ReadDir(directoryPath)
	if readErr != nil || len(entries) != 2 {
		t.Fatalf("unexpected quarantine residue or lost marker: entries=%v err=%v", entries, readErr)
	}
}

func TestWALSnapshotPublishSyncFailurePreservesPreviousSnapshotAndCleansTemp(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "journal.wal.snapshot")
	const previous = "previous durable snapshot"
	if err := os.WriteFile(snapshotPath, []byte(previous), 0600); err != nil {
		t.Fatal(err)
	}

	ops := defaultHostArgumentTransactionWALSnapshotFileOps()
	var tempPath string
	ops.write = func(file *os.File, data []byte) error {
		tempPath = file.Name()
		return writeAll(file, data)
	}
	ops.syncFile = func(*os.File) error {
		return errors.New("injected snapshot temp sync failure")
	}
	if err := writeAtomicWALSnapshotWithOps(snapshotPath, []byte("new snapshot"), ops); err == nil {
		t.Fatal("snapshot publication succeeded despite temp-file sync failure")
	}
	if got, err := os.ReadFile(snapshotPath); err != nil || string(got) != previous {
		t.Fatalf("previous snapshot changed after failed publication: data=%q err=%v", got, err)
	}
	if tempPath == "" {
		t.Fatal("snapshot temp path was not captured")
	}
	if _, err := os.Lstat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unpublished snapshot temp remains after cleanup: %v", err)
	}
}

func TestWALCheckpointDirectorySyncFailureKeepsWALForRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoint-directory-sync-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-directory-sync-failure")
	if sequence, err := wal.Append(record); err != nil || sequence != 1 {
		t.Fatalf("append sequence=%d err=%v; want 1", sequence, err)
	}

	injectedFailure := errors.New("injected snapshot directory sync failure")
	wal.publishSnapshot = func(snapshotPath string, data []byte) error {
		ops := defaultHostArgumentTransactionWALSnapshotFileOps()
		ops.syncDir = func(string) error { return injectedFailure }
		return writeAtomicWALSnapshotWithOps(snapshotPath, data, ops)
	}
	if _, err := wal.Checkpoint(); !errors.Is(err, injectedFailure) {
		t.Fatalf("Checkpoint error=%v; want directory sync failure", err)
	}
	if state := wal.State(); state.Poisoned {
		t.Fatalf("WAL poisoned although the original journal was not truncated: %+v", state)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("WAL was truncated after snapshot directory sync failed")
	}
	if _, err := os.Stat(path + ".snapshot"); err != nil {
		t.Fatalf("published snapshot is not visible after injected directory sync failure: %v", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after snapshot directory sync failure: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Sequence != 1 || entries[0].Record != record {
		t.Fatalf("recovered entries=%+v; want exactly the original sequence-1 record", entries)
	}
}
