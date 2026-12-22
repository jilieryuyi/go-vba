//go:build darwin

package govba

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestDarwinWALSnapshotTempCleanupRemovesVerifiedOrphan(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, wal, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer wal.Close()

	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"orphan.tmp")
	if err := os.WriteFile(tempPath, []byte("verified orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, wal); err != nil {
		t.Fatalf("cleanup verified Darwin WAL snapshot orphan: %v", err)
	}
	if _, err := os.Lstat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("verified Darwin WAL snapshot orphan remains: %v", err)
	}
}

func TestDarwinWALSnapshotTempCleanupQuarantinesAndPreservesReplacement(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, wal, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer wal.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	tempPath := filepath.Join(root, prefix+"orphan.tmp")
	displaced := tempPath + ".displaced"
	const original = "enumerated original Darwin snapshot temp"
	const replacement = "replacement must survive Darwin cleanup"
	if err := os.WriteFile(tempPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooksDarwin(directory, walPath, wal, func() error {
		if err := os.Rename(tempPath, displaced); err != nil {
			return err
		}
		return os.WriteFile(tempPath, []byte(replacement), 0600)
	}, nil)
	if err == nil {
		t.Fatal("Darwin WAL cleanup accepted a replacement installed after enumeration")
	}
	if got, readErr := os.ReadFile(tempPath); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement WAL temp changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displaced); readErr != nil || string(got) != original {
		t.Fatalf("displaced original WAL temp changed: data=%q err=%v", got, readErr)
	}
}

func TestDarwinWALSnapshotTempCleanupRevalidatesQuarantinedIdentity(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, wal, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer wal.Close()

	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	tempPath := filepath.Join(root, prefix+"orphan.tmp")
	const original = "original quarantined Darwin snapshot temp"
	const replacement = "replacement at quarantine name must survive"
	if err := os.WriteFile(tempPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithHooksDarwin(directory, walPath, wal, nil, func(quarantine string) error {
		quarantinePath := filepath.Join(root, quarantine)
		if err := os.Rename(quarantinePath, tempPath+".displaced"); err != nil {
			return err
		}
		return os.WriteFile(quarantinePath, []byte(replacement), 0600)
	})
	if err == nil {
		t.Fatal("Darwin WAL cleanup accepted a replacement at the quarantine name")
	}
	if got, readErr := os.ReadFile(tempPath); readErr != nil || string(got) != replacement {
		t.Fatalf("restored quarantine replacement changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(tempPath+".displaced"); readErr != nil || string(got) != original {
		t.Fatalf("displaced original quarantine inode changed: data=%q err=%v", got, readErr)
	}
}

func TestDarwinRecoveryTempCleanupPreservesReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-darwin.tmp")
	displaced := path + ".displaced"
	payload := []byte("same-content Darwin recovery temp replacement")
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
	if err == nil {
		t.Fatal("Darwin cleanup accepted a replacement after enumeration")
	}
	replacement, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(replacement, payload) {
		t.Fatalf("replacement recovery temp changed: data=%q err=%v", replacement, err)
	}
	displacedInfo, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(originalInfo, displacedInfo) {
		t.Fatalf("original recovery temp identity was not preserved: info=%v err=%v", displacedInfo, err)
	}
}

func TestDarwinRecoveryTempRemovalRefusesUnsupportedRename(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()

	path := filepath.Join(root, ".recovery-lease-key-unsupported.tmp")
	const payload = "original recovery temp"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = removeDarwinRecoveryTempAtDirectoryWithRename(
		dir, filepath.Base(path), info, nil,
		func(int, string, int, string, uint32) error { return syscall.EOPNOTSUPP },
	)
	if !errors.Is(err, syscall.EOPNOTSUPP) {
		t.Fatalf("cleanup error = %v, want EOPNOTSUPP", err)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(info, current) {
		t.Fatalf("unsupported rename changed recovery temp identity: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("unsupported rename changed recovery temp data: data=%q err=%v", got, readErr)
	}
}


func TestDarwinRecoveryTempCleanupRemovesVerifiedOrphan(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-success.tmp")
	if err := os.WriteFile(path, []byte("verified orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupRecoveryTempsAtRoot(root, rootInfo, []string{".recovery-lease-key-"}); err != nil {
		t.Fatalf("cleanup verified orphan: %v", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("verified orphan still exists or has unexpected stat error: %v", err)
	}
}


func TestDarwinRecoveryTempCleanupSyncFailureCanBeRetried(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-sync.tmp")
	if err := os.WriteFile(path, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	syncErr := errors.New("injected directory sync failure")
	syncCalls := 0
	err = cleanupRecoveryTempsAtRootWithSyncHook(root, rootInfo, []string{".recovery-lease-key-"}, func(*os.File) error {
		syncCalls++
		return syncErr
	}, nil)
	if !errors.Is(err, syncErr) {
		t.Fatalf("cleanup error = %v, want injected sync failure", err)
	}
	if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("orphan remains after cleanup: %v", statErr)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1", syncCalls)
	}

	syncCalls = 0
	if err := cleanupRecoveryTempsAtRootWithSyncHook(root, rootInfo, []string{".recovery-lease-key-"}, func(*os.File) error {
		syncCalls++
		return nil
	}, nil); err != nil {
		t.Fatalf("retry empty cleanup and sync directory: %v", err)
	}
	if syncCalls != 1 {
		t.Fatalf("empty retry directory sync calls = %d, want 1", syncCalls)
	}
}
