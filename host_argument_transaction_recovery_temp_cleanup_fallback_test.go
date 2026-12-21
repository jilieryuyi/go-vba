//go:build !linux && !windows

package govba

import (
	"bytes"
	"os"
	"path/filepath"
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
