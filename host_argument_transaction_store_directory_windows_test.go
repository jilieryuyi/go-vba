//go:build windows

package govba

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsTransactionStoreDirectoryRelativeRead(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "record"), []byte("windows-record"), 0600); err != nil { t.Fatal(err) }

	got, err := readHostArgumentTransactionStoreFile(root, info, "record")
	if err != nil || string(got) != "windows-record" { t.Fatalf("read=%q err=%v", got, err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "subdir"); err == nil {
		t.Fatal("directory entry was accepted as a regular transaction record")
	}
	if _, err := readHostArgumentTransactionStoreFile(root, info, "..\\outside"); err == nil {
		t.Fatal("path traversal entry name was accepted")
	}

	replacement := filepath.Join(parent, "replacement")
	if err := os.Mkdir(replacement, 0700); err != nil { t.Fatal(err) }
	if err := os.Rename(root, filepath.Join(parent, "original")); err != nil { t.Fatal(err) }
	if err := os.Rename(replacement, root); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "record"); err == nil {
		t.Fatal("replacement directory was accepted")
	}
}

func TestWindowsTransactionStoreDirectoryEnumerationUsesHandle(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	for _, name := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0600); err != nil { t.Fatal(err) }
	}
	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil { t.Fatal(err) }
	if len(entries) != 2 { t.Fatalf("entries=%d, want 2", len(entries)) }
}

func TestWindowsTransactionStorePublicationIsRelativeAndNoReplace(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }

	if err := publishHostArgumentTransactionStoreFile(root, info, "immutable.record", []byte("first")); err != nil {
		t.Fatalf("publish first record: %v", err)
	}
	got, err := readHostArgumentTransactionStoreFile(root, info, "immutable.record")
	if err != nil || string(got) != "first" { t.Fatalf("read published record=%q err=%v", got, err) }

	if err := publishHostArgumentTransactionStoreFile(root, info, "immutable.record", []byte("second")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second publication error=%v, want os.ErrExist", err)
	}
	got, err = readHostArgumentTransactionStoreFile(root, info, "immutable.record")
	if err != nil || string(got) != "first" { t.Fatalf("no-replace publication changed record=%q err=%v", got, err) }

	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil { t.Fatal(err) }
	if len(entries) != 1 || entries[0].Name() != "immutable.record" {
		t.Fatalf("temporary entry leaked after publication: %#v", entries)
	}
}

func TestWindowsTransactionStoreCloseOnErrorUsesInjectedCloseAndJoinsErrors(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "close-error-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	primary := errors.New("primary metadata failure")
	closeFailure := errors.New("injected close failure")
	called := false
	got := closeWindowsTransactionStoreFileOnErrorWith(file, "test operation", primary, func(gotFile *os.File) error {
		called = true
		if gotFile != file {
			t.Fatal("close callback received a different file")
		}
		return closeFailure
	})
	if !called {
		t.Fatal("close callback was not called")
	}
	if !errors.Is(got, primary) {
		t.Fatalf("error=%v, want primary error preserved", got)
	}
	if !errors.Is(got, closeFailure) {
		t.Fatalf("error=%v, want injected close failure preserved", got)
	}
}

func TestWindowsTransactionStoreCloseOnErrorEdgeCases(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "close-edge-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	primary := errors.New("primary failure")
	closeFailure := errors.New("close failure")

	t.Run("nil file does not invoke callback", func(t *testing.T) {
		called := false
		got := closeWindowsTransactionStoreFileOnErrorWith(nil, "nil file", primary, func(*os.File) error {
			called = true
			return closeFailure
		})
		if called {
			t.Fatal("close callback called for nil file")
		}
		if got != primary {
			t.Fatalf("error=%v, want original primary error", got)
		}
	})

	t.Run("nil callback preserves primary and reports misuse", func(t *testing.T) {
		got := closeWindowsTransactionStoreFileOnErrorWith(file, "nil callback", primary, nil)
		if !errors.Is(got, primary) {
			t.Fatalf("error=%v, want primary error preserved", got)
		}
		if got == primary {
			t.Fatal("missing close callback was not reported")
		}
	})

	t.Run("successful close returns primary unchanged", func(t *testing.T) {
		called := false
		got := closeWindowsTransactionStoreFileOnErrorWith(file, "successful close", primary, func(gotFile *os.File) error {
			called = true
			if gotFile != file {
				t.Fatal("close callback received a different file")
			}
			return nil
		})
		if !called {
			t.Fatal("close callback was not called")
		}
		if got != primary {
			t.Fatalf("error=%v, want original primary error unchanged", got)
		}
	})
}

func TestWindowsTransactionStoreNativeCallError(t *testing.T) {
	tests := []struct {
		name         string
		returnStatus uintptr
		iosb         *transactionStoreIOStatusBlock
		wantErr      bool
		wantSentinel error
	}{
		{name: "success", returnStatus: 0},
		{name: "informational return status", returnStatus: 0x40000001},
		{name: "return object not found", returnStatus: uintptr(transactionStoreStatusObjectNameNotFound), wantErr: true, wantSentinel: os.ErrNotExist},
		{name: "completion access denied", returnStatus: 0, iosb: &transactionStoreIOStatusBlock{Status: uintptr(transactionStoreStatusAccessDenied)}, wantErr: true, wantSentinel: os.ErrPermission},
		{name: "both return and completion failures", returnStatus: uintptr(transactionStoreStatusAccessDenied), iosb: &transactionStoreIOStatusBlock{Status: uintptr(transactionStoreStatusObjectNameNotFound)}, wantErr: true, wantSentinel: os.ErrPermission},
		{name: "pending return is rejected", returnStatus: uintptr(transactionStoreStatusPending), wantErr: true},
		{name: "pending completion is rejected", returnStatus: 0, iosb: &transactionStoreIOStatusBlock{Status: uintptr(transactionStoreStatusPending)}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := windowsTransactionStoreNativeCallError("test", "record", tt.returnStatus, tt.iosb)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error=%v, wantErr=%v", err, tt.wantErr)
			}
			if tt.wantSentinel != nil && !errors.Is(err, tt.wantSentinel) {
				t.Fatalf("error=%v, want sentinel %v", err, tt.wantSentinel)
			}
		})
	}
}

func TestWindowsTransactionStoreNTStatusErrorRetainsNativeStatus(t *testing.T) {
	const unknownStatus = uintptr(0xC00000E5)
	err := windowsTransactionStoreNTStatusError("test", "record", unknownStatus)
	if err == nil {
		t.Fatal("unknown failing NTSTATUS returned nil")
	}
	if !strings.Contains(err.Error(), "0xc00000e5") {
		t.Fatalf("error=%q does not retain native NTSTATUS", err)
	}
}
 

func TestWindowsTransactionStoreCleanupEntryAggregatesFailures(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "cleanup-errors-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	unlinkErr := errors.New("injected unlink failure")
	closeErr := errors.New("injected close failure")
	unlinkCalled, closeCalled := false, false
	got := cleanupHostArgumentTransactionStoreEntryWithOps(file,
		func(gotFile *os.File) error {
			unlinkCalled = true
			if gotFile != file {
				t.Fatal("unlink received a different file")
			}
			return unlinkErr
		},
		func(gotFile *os.File) error {
			closeCalled = true
			if gotFile != file {
				t.Fatal("close received a different file")
			}
			return closeErr
		},
	)
	if !unlinkCalled || !closeCalled {
		t.Fatalf("unlinkCalled=%v closeCalled=%v, want both cleanup operations", unlinkCalled, closeCalled)
	}
	if !errors.Is(got, unlinkErr) || !errors.Is(got, closeErr) {
		t.Fatalf("cleanup error=%v, want both unlink and close failures", got)
	}
}

func TestWindowsTransactionStoreCleanupEntryRejectsMissingOperations(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "cleanup-missing-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	t.Run("nil file is a no-op", func(t *testing.T) {
		if err := cleanupHostArgumentTransactionStoreEntryWithOps(nil, nil, nil); err != nil {
			t.Fatalf("nil-file cleanup error=%v, want nil", err)
		}
	})
	t.Run("missing unlink still closes handle", func(t *testing.T) {
		closed := false
		err := cleanupHostArgumentTransactionStoreEntryWithOps(file, nil, func(*os.File) error {
			closed = true
			return nil
		})
		if !closed {
			t.Fatal("close operation was skipped after missing unlink")
		}
		if err == nil || !strings.Contains(err.Error(), "missing unlink operation") {
			t.Fatalf("cleanup error=%v, want missing unlink diagnostic", err)
		}
	})
	t.Run("missing close is reported", func(t *testing.T) {
		err := cleanupHostArgumentTransactionStoreEntryWithOps(file, func(*os.File) error { return nil }, nil)
		if err == nil || !strings.Contains(err.Error(), "missing close operation") {
			t.Fatalf("cleanup error=%v, want missing close diagnostic", err)
		}
	})
}

func TestWindowsTransactionStoreTempNameValidation(t *testing.T) {
	valid := ".govba-txn-0123456789abcdef0123456789abcdef.tmp"
	if !isWindowsTransactionStoreTempName(valid) {
		t.Fatalf("valid staging name %q was rejected", valid)
	}
	for _, name := range []string{
		".govba-txn-0123456789abcdef0123456789abcdef.TMP",
		".govba-txn-0123456789ABCDEF0123456789abcdef.tmp",
		".govba-txn-0123456789abcdef0123456789abcde.tmp",
		".govba-txn-0123456789abcdef0123456789abcdef.tmp.extra",
		".govba-txn-user-record.tmp",
		"record.govba-txn-0123456789abcdef0123456789abcdef.tmp",
	} {
		if isWindowsTransactionStoreTempName(name) {
			t.Errorf("non-protocol name %q was accepted", name)
		}
	}
}

func TestWindowsTransactionStoreOrphanCleanupPreservesPublishedTarget(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	orphan := ".govba-txn-0123456789abcdef0123456789abcdef.tmp"
	if err := os.WriteFile(filepath.Join(root, orphan), []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "committed.record"), []byte("committed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".govba-txn-user-data.tmp"), []byte("user-data"), 0600); err != nil {
		t.Fatal(err)
	}
	removed, err := cleanupHostArgumentTransactionStoreOrphanTemps(root, info)
	if err != nil {
		t.Fatalf("cleanup orphan temps: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed=%d, want 1", removed)
	}
	if _, err := os.Stat(filepath.Join(root, orphan)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan temp stat error=%v, want not-exist", err)
	}
	for _, name := range []string{"committed.record", ".govba-txn-user-data.tmp"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Errorf("unrelated entry %q was removed: %v", name, err)
		}
	}
}

func TestWindowsTransactionStagingStoreOpenReclaimsOrphanTemps(t *testing.T) {
	root := t.TempDir()
	orphanNames := []string{
		".govba-txn-0123456789abcdef0123456789abcdef.tmp",
		".govba-stage-abcdef0123456789abcdef0123456789.tmp",
	}
	for _, name := range orphanNames {
		if err := os.WriteFile(filepath.Join(root, name), []byte("orphan"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	committed := filepath.Join(root, "committed.stage")
	if err := os.WriteFile(committed, []byte("committed"), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatalf("open staging store with orphan temps: %v", err)
	}
	for _, name := range orphanNames {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("orphan %q still exists or stat failed unexpectedly: %v", name, err)
		}
	}
	if _, err := os.Stat(committed); err != nil {
		t.Fatalf("committed staging payload was removed: %v", err)
	}
	if store == nil {
		t.Fatal("staging store was not returned")
	}
}

func TestWindowsTransactionStagingRecoveryDoesNotDeleteTempsWhileWriterLeaseExists(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("active writer marker"), 0600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(root, ".govba-stage-0123456789abcdef0123456789abcdef.tmp")
	if err := os.WriteFile(temp, []byte("writer is still using this temp"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileHostArgumentTransactionStagingStore(root); !errors.Is(err, ErrHostArgumentTransactionStagingWriterOwned) {
		t.Fatalf("open with existing writer marker error = %v, want writer-owned", err)
	}
	if got, err := os.ReadFile(temp); err != nil || string(got) != "writer is still using this temp" {
		t.Fatalf("live temp was modified or removed: data=%q err=%v", got, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("writer marker was removed: %v", err)
	}
}


// TestWindowsTransactionStorePinnedDirectoryHandleSurvivesRootPathReplacement
// proves the NT relative-entry primitives remain anchored to the directory
// object opened before its configured pathname is replaced. Recovery Lease
// must use one such handle for gate, marker, and epoch operations.
func TestWindowsTransactionStorePinnedDirectoryHandleSurvivesRootPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	moved := filepath.Join(parent, "store-original")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, info)
	if err != nil {
		t.Fatalf("open pinned directory: %v", err)
	}
	defer dir.Close()

	if err := os.Rename(root, moved); err != nil {
		t.Fatalf("rename opened directory: %v", err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatalf("create replacement directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "replacement-only"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}

	temp, err := createHostArgumentTransactionStoreEntryAt(dir, ".lease-temp")
	if err != nil {
		t.Fatalf("create relative temp in pinned directory: %v", err)
	}
	if _, err := temp.Write([]byte("pinned-directory-data")); err != nil {
		_ = temp.Close()
		t.Fatalf("write relative temp: %v", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		t.Fatalf("sync relative temp: %v", err)
	}
	if err := linkHostArgumentTransactionStoreEntryAt(temp, dir, "lease-marker"); err != nil {
		_ = temp.Close()
		t.Fatalf("publish relative marker: %v", err)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(temp); err != nil {
		_ = temp.Close()
		t.Fatalf("unlink relative temp: %v", err)
	}
	if err := temp.Close(); err != nil {
		t.Fatalf("close relative temp: %v", err)
	}

	marker, err := openHostArgumentTransactionStoreEntryAt(dir, "lease-marker")
	if err != nil {
		t.Fatalf("open marker through pinned directory: %v", err)
	}
	got, readErr := io.ReadAll(marker)
	closeErr := marker.Close()
	if readErr != nil {
		t.Fatalf("read marker through pinned directory: %v", readErr)
	}
	if closeErr != nil {
		t.Fatalf("close marker: %v", closeErr)
	}
	if string(got) != "pinned-directory-data" {
		t.Fatalf("marker data=%q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "lease-marker")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory unexpectedly received marker: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(moved, "lease-marker")); err != nil || string(got) != "pinned-directory-data" {
		t.Fatalf("original directory marker=%q err=%v", got, err)
	}

	// A second publisher must not replace the marker already committed in
	// the pinned directory. Its private temp entry must remain cleanable.
	duplicate, err := createHostArgumentTransactionStoreEntryAt(dir, ".lease-duplicate")
	if err != nil {
		t.Fatalf("create duplicate temp: %v", err)
	}
	if _, err := duplicate.Write([]byte("must-not-replace")); err != nil {
		_ = duplicate.Close()
		t.Fatalf("write duplicate temp: %v", err)
	}
	if err := duplicate.Sync(); err != nil {
		_ = duplicate.Close()
		t.Fatalf("sync duplicate temp: %v", err)
	}
	if err := linkHostArgumentTransactionStoreEntryAt(duplicate, dir, "lease-marker"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate marker publication error=%v, want os.ErrExist", err)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(duplicate); err != nil {
		_ = duplicate.Close()
		t.Fatalf("remove duplicate temp: %v", err)
	}
	if err := duplicate.Close(); err != nil {
		t.Fatalf("close duplicate temp: %v", err)
	}
	marker, err = openHostArgumentTransactionStoreEntryAt(dir, "lease-marker")
	if err != nil {
		t.Fatalf("reopen committed marker: %v", err)
	}
	got, readErr = io.ReadAll(marker)
	closeErr = marker.Close()
	if readErr != nil || closeErr != nil || string(got) != "pinned-directory-data" {
		t.Fatalf("committed marker changed after duplicate publication: data=%q readErr=%v closeErr=%v", got, readErr, closeErr)
	}

	// Deletion is also handle-relative: a same-named decoy in the replacement
	// directory must survive cleanup through the retained original directory.
	if err := os.WriteFile(filepath.Join(root, "cleanup-entry"), []byte("replacement-decoy"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := createHostArgumentTransactionStoreEntryAt(dir, "cleanup-entry")
	if err != nil {
		t.Fatalf("create cleanup entry in pinned directory: %v", err)
	}
	if _, err := created.Write([]byte("original-entry")); err != nil {
		_ = created.Close()
		t.Fatalf("write cleanup entry: %v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatalf("close cleanup entry: %v", err)
	}
	cleanupHandle, err := openHostArgumentTransactionStoreEntryForCleanupAt(dir, "cleanup-entry")
	if err != nil {
		t.Fatalf("open cleanup entry relative to pinned directory: %v", err)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(cleanupHandle); err != nil {
		_ = cleanupHandle.Close()
		t.Fatalf("unlink cleanup entry through pinned handle: %v", err)
	}
	if err := cleanupHandle.Close(); err != nil {
		t.Fatalf("close cleanup entry handle: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved, "cleanup-entry")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("original cleanup entry still exists: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "cleanup-entry")); err != nil || string(got) != "replacement-decoy" {
		t.Fatalf("replacement directory decoy changed: data=%q err=%v", got, err)
	}
}
