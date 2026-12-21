//go:build !linux && !windows && !darwin && !freebsd

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoveryTempFallbackRemovalPreservesReplacedIdentity(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-orphan.tmp")
	originalPath := path + ".original"
	payload := []byte("same-content replacement")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, originalPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}

	err = removeRecoveryTempPathWithIdentity(root, rootInfo, path, originalInfo)
	if err == nil {
		t.Fatal("fallback cleanup accepted a replacement with identical contents")
	}
	replacement, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(replacement, payload) {
		t.Fatalf("replacement temp changed: data=%q err=%v", replacement, err)
	}
	movedInfo, err := os.Lstat(originalPath)
	if err != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("original temp identity was not preserved: info=%v err=%v", movedInfo, err)
	}
}

func TestRecoveryTempFallbackCleanupRejectsReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-enumerated.tmp"
	path := filepath.Join(root, name)
	displaced := path + ".displaced"
	payload := []byte("same-content fallback recovery temp replacement")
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
	if err == nil || !strings.Contains(err.Error(), "identity changed before removal") {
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
