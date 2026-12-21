//go:build darwin

package govba

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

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
	if got, readErr := os.ReadFile(path); readErr != nil || got != payload {
		t.Fatalf("unsupported rename changed recovery temp data: data=%q err=%v", got, readErr)
	}
}

func TestDarwinRecoveryTempRenamePrimitiveUsesExclusiveFlag(t *testing.T) {
	var gotFlags uint32
	err := removeDarwinRecoveryTempAtDirectoryWithRename(nil, "temp.tmp", nil, nil,
		func(_ int, _, _ int, _ string, flags uint32) error {
			gotFlags = flags
			return nil
		},
	)
	if err == nil {
		t.Fatal("missing directory and identity were accepted")
	}
	if gotFlags != 0 {
		t.Fatalf("rename primitive called before validating identity: flags=%d", gotFlags)
	}
	if unix.RENAME_EXCL == 0 {
		t.Fatal("Darwin RENAME_EXCL constant unexpectedly zero")
	}
}
