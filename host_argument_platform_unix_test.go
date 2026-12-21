//go:build unix
package govba

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Source: host_argument_transaction_registry_wal_dirsync_unix_test.go

func TestWALDirectorySyncCapabilityOnUnixBuild(t *testing.T) {
	if !walSnapshotDirectorySyncSupported() {
		t.Fatal("Unix build must report directory fsync support")
	}
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("sync Unix directory: %v", err)
	}
	wal, err := OpenHostArgumentTransactionRegistryWAL(t.TempDir() + "/registry.wal")
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	got := wal.DurabilityCapabilities()
	if !got.DirectoryEntrySync || got.DirectorySyncMode != hostArgumentTransactionDirectorySyncMode(true) {
		t.Fatalf("Unix WAL durability capabilities=%+v", got)
	}
}


// TestHostArgumentTransactionWALVerifyPathIdentityRejectsHardLinkAliasOnUnix
// exercises inode link-count validation on Unix filesystems that expose it.
func TestHostArgumentTransactionWALVerifyPathIdentityRejectsHardLinkAliasOnUnix(t *testing.T) {
	walPath := filepath.Join(t.TempDir(), "journal.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := wal.Close(); err != nil {
			t.Errorf("close WAL: %v", err)
		}
	}()

	aliasPath := walPath + ".hardlink"
	if err := os.Link(walPath, aliasPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if err := wal.VerifyPathIdentity(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("VerifyPathIdentity error=%v, want hard-link alias rejection", err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(aliasPath); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("open through hard-link alias error=%v, want identity rejection", err)
	}
	if err := os.Remove(aliasPath); err != nil {
		t.Fatal(err)
	}
	if err := wal.VerifyPathIdentity(); err != nil {
		t.Fatalf("VerifyPathIdentity after alias removal: %v", err)
	}
}


func TestPortableWALSnapshotRejectsReplacedParentDirectory(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux opens snapshots relative to the pinned directory handle")
	}
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(directoryPath, "registry.wal")
	if err := os.WriteFile(walPath+".snapshot", []byte("original snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	displaced := filepath.Join(parent, "journal-original")
	if err := os.Rename(directoryPath, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	replacement := []byte("replacement snapshot must not be read")
	if err := os.WriteFile(walPath+".snapshot", replacement, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := statHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot stat accepted a replaced parent directory")
	}
	if file, err := openHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		_ = file.Close()
		t.Fatal("snapshot open accepted a replaced parent directory")
	}
	got, err := os.ReadFile(walPath + ".snapshot")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, replacement) {
		t.Fatalf("replacement snapshot changed: got %q, want %q", got, replacement)
	}
}


func TestPortableWALSnapshotTempCleanupRejectsReplacedParentDirectory(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux cleans snapshot temps relative to the pinned directory handle")
	}
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	displaced := filepath.Join(parent, "journal-original")
	if err := os.Rename(directoryPath, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	replacementTemp := filepath.Join(directoryPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"replacement.tmp")
	if err := os.WriteFile(replacementTemp, []byte("replacement temp"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("portable cleanup accepted a replaced WAL parent directory")
	}
	got, err := os.ReadFile(replacementTemp)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "replacement temp" {
		t.Fatalf("replacement-directory temp changed: got %q", got)
	}
}


// TestRecoveryTempFallbackRejectsFIFOWithoutBlocking protects the native Unix
// fallback from hanging if an enumerated regular temp is replaced by a FIFO.
// Linux uses its descriptor-relative cleanup implementation and is covered by
// the Linux platform tests instead.
func TestRecoveryTempFallbackRejectsFIFOWithoutBlocking(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux uses descriptor-relative recovery temp cleanup")
	}
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-fifo.tmp")
	if err := os.WriteFile(path, []byte("enumerated regular temp"), 0600); err != nil {
		t.Fatal(err)
	}
	entryInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Skipf("create FIFO for fallback regression: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- removeRecoveryTempPathWithIdentity(root, rootInfo, path, entryInfo)
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("fallback cleanup accepted a FIFO recovery temp")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fallback cleanup blocked while inspecting a FIFO replacement")
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("FIFO recovery temp was removed or changed: %v", err)
	}
}


func TestRecoveryLeaseFallbackRemovalDoesNotBlockOnFIFOReplacement(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("portable pathname fallback is not used on Linux")
	}
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-fifo.tmp")
	displaced := path + ".displaced"
	const payload = "original recovery marker"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = removeRecoveryEntryAtRootWithOpenHook(root, rootInfo, filepath.Base(path), []byte(payload), func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return unix.Mkfifo(path, 0600)
	})
	if err == nil {
		t.Fatal("portable cleanup accepted a FIFO replacement")
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("FIFO replacement should remain untouched: %v", err)
	}
	movedInfo, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("original marker identity was not preserved: info=%v err=%v", movedInfo, err)
	}
}


func TestRecoveryLeaseFallbackRemovalPreservesInvalidMarker(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("portable pathname fallback is not used on Linux")
	}
	tests := []struct {
		name string
		data []byte
		want []byte
	}{
		{name: "content-mismatch", data: []byte("actual marker"), want: []byte("different marker")},
		{name: "oversized", data: bytes.Repeat([]byte("x"), 64*1024+1), want: bytes.Repeat([]byte("x"), 64*1024+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			rootInfo, err := os.Stat(root)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, ".recovery-lease-key-invalid.tmp")
			if err := os.WriteFile(path, tt.data, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := removeRecoveryEntryAtRoot(root, rootInfo, filepath.Base(path), tt.want); err == nil {
				t.Fatal("portable cleanup accepted an invalid recovery marker")
			}
			after, err := os.Lstat(path)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("invalid marker identity changed: before=%v after=%v err=%v", before, after, err)
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, tt.data) {
				t.Fatalf("invalid marker content changed: got=%d bytes err=%v", len(got), err)
			}
		})
	}
}


func TestRecoveryLeaseFallbackReadRejectsInvalidEntryNames(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("portable pathname fallback is not used on Linux")
	}
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../outside", filepath.Join("nested", "marker"), ""} {
		t.Run(name, func(t *testing.T) {
			if _, err := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name); err == nil {
				t.Fatalf("readRecoveryLeaseMarkerAtRoot accepted invalid entry name %q", name)
			}
		})
	}
}


func TestRecoveryLeaseMarkerFallbackReadDoesNotBlockOnFIFOReplacement(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux uses descriptor-relative marker reads")
	}
	root := t.TempDir()
	path := filepath.Join(root, ".recovery-lease-marker-fifo")
	displaced := path + ".displaced"
	if err := os.WriteFile(path, []byte("original marker"), 0600); err != nil {
		t.Fatal(err)
	}
	original, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = nil
	done := make(chan error, 1)
	go func() {
		_, readErr := readHostArgumentTransactionRecoveryLeaseMarkerFileWithHook(path, func() error {
			if renameErr := os.Rename(path, displaced); renameErr != nil {
				return renameErr
			}
			return unix.Mkfifo(path, 0600)
		})
		done <- readErr
	}()
	select {
	case err = <-done:
		if err == nil {
			t.Fatal("marker reader accepted FIFO replacement")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("marker reader blocked on FIFO replacement")
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("FIFO replacement should remain: %v", err)
	}
	moved, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(original, moved) {
		t.Fatalf("original marker identity not preserved: info=%v err=%v", moved, err)
	}
}


func TestRecoveryLeaseMarkerFallbackReadRejectsOversizedMarker(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux uses descriptor-relative marker reads")
	}
	path := filepath.Join(t.TempDir(), ".recovery-lease-marker-oversized")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 64*1024+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path); err == nil {
		t.Fatal("portable marker reader accepted a marker larger than 64 KiB")
	}
}
