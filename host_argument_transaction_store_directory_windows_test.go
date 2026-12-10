//go:build windows

package govba

import (
	"os"
	"path/filepath"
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
