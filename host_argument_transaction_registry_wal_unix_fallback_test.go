//go:build openbsd || netbsd || dragonfly || aix || solaris

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
)

func TestUnixFallbackWALSnapshotTempCleanupRemovesVerifiedOrphan(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"orphan.tmp")
	if err := os.WriteFile(tempPath, []byte("orphan snapshot temp"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("verified stale temp remains: %v", err)
	}
}

func TestUnixFallbackWALSnapshotTempCleanupPreservesReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"candidate.tmp")
	displacedPath := tempPath + ".displaced"
	if err := os.WriteFile(tempPath, []byte("enumerated original"), 0600); err != nil {
		t.Fatal(err)
	}
	replacement := []byte("replacement must not be unlinked")
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func() error {
		if err := os.Rename(tempPath, displacedPath); err != nil {
			return err
		}
		return os.WriteFile(tempPath, replacement, 0600)
	})
	if err == nil {
		t.Fatal("cleanup accepted a replacement installed after enumeration")
	}
	if got, readErr := os.ReadFile(tempPath); readErr != nil || string(got) != string(replacement) {
		t.Fatalf("replacement temp changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != "enumerated original" {
		t.Fatalf("displaced original temp changed: data=%q err=%v", got, readErr)
	}
}

func TestUnixFallbackWALSnapshotTempCleanupRescansPinnedDirectory(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	for _, name := range []string{"first", "second"} {
		tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+name+".tmp")
		if err := os.WriteFile(tempPath, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err != nil {
			t.Fatalf("cleanup %s pass: %v", name, err)
		}
		if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
			t.Fatalf("%s pass left temp behind: %v", name, err)
		}
	}
}


func TestUnixFallbackWALDirectorySyncCapability(t *testing.T) {
	directory, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	calls := 0
	lease := &hostArgumentTransactionWALWriterLease{
		directory: directory,
		syncDirectoryHandle: func(*os.File) error {
			calls++
			return nil
		},
	}
	if err := syncHostArgumentTransactionWALWriterLeaseDirectory(lease); err != nil {
		t.Fatalf("sync writer lease directory: %v", err)
	}
	wantCalls := 1
	if runtime.GOOS == "aix" {
		wantCalls = 0
		if walSnapshotDirectorySyncSupported() {
			t.Fatal("AIX unexpectedly reports directory fsync support")
		}
	} else if !walSnapshotDirectorySyncSupported() {
		t.Fatalf("%s unexpectedly reports directory fsync as unsupported", runtime.GOOS)
	}
	if calls != wantCalls {
		t.Fatalf("directory sync callback calls = %d, want %d", calls, wantCalls)
	}
	if err := syncWALSnapshotDirectory(directory.Name()); err != nil {
		t.Fatalf("sync snapshot directory: %v", err)
	}

	walPath := filepath.Join(t.TempDir(), "capabilities.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil {
		t.Fatalf("open WAL for public durability capability check: %v", err)
	}
	defer wal.Close()
	capabilities := wal.DurabilityCapabilities()
	if !capabilities.AppendOnlyJournal || !capabilities.FileContentSync {
		t.Fatalf("WAL durability capabilities = %+v, want append-only journal and file-content sync", capabilities)
	}
	if capabilities.DirectoryEntrySync != walSnapshotDirectorySyncSupported() {
		t.Fatalf("public directory-entry sync capability = %v, helper = %v", capabilities.DirectoryEntrySync, walSnapshotDirectorySyncSupported())
	}
}

func TestUnixFallbackWALSnapshotTempCleanupDoesNotBlockOnFIFOReplacement(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"fifo-race.tmp")
	displacedPath := tempPath + ".displaced"
	if err := os.WriteFile(tempPath, []byte("original regular temp"), 0600); err != nil {
		t.Fatal(err)
	}
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func() error {
		if err := os.Rename(tempPath, displacedPath); err != nil {
			return err
		}
		return unix.Mkfifo(tempPath, 0600)
	})
	if err == nil {
		t.Fatal("cleanup accepted a FIFO replacement installed after enumeration")
	}
	info, statErr := os.Lstat(tempPath)
	if statErr != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("FIFO replacement was not preserved: info=%v err=%v", info, statErr)
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != "original regular temp" {
		t.Fatalf("displaced original temp changed: data=%q err=%v", got, readErr)
	}
}

func TestUnixFallbackWALSnapshotTempCleanupRetriesDirectorySync(t *testing.T) {
	if runtime.GOOS == "aix" {
		t.Skip("AIX does not support directory fsync through the retained read-only handle")
	}
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"sync-retry.tmp")
	if err := os.WriteFile(tempPath, []byte("orphan snapshot temp"), 0600); err != nil {
		t.Fatal(err)
	}
	syncErr := errors.New("injected WAL directory sync failure")
	calls := 0
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, func(got *os.File) error {
		calls++
		if got != directory {
			t.Fatal("sync callback did not receive the pinned directory handle")
		}
		return syncErr
	}, nil)
	if !errors.Is(err, syncErr) {
		t.Fatalf("cleanup error = %v, want injected sync error", err)
	}
	if _, statErr := os.Lstat(tempPath); !os.IsNotExist(statErr) {
		t.Fatalf("stale temp remains after successful unlink: %v", statErr)
	}
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, func(got *os.File) error {
		calls++
		if got != directory {
			t.Fatal("retry sync callback did not receive the pinned directory handle")
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatalf("empty cleanup retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("directory sync callback calls = %d, want 2", calls)
	}
}
