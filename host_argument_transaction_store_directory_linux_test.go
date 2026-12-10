//go:build linux

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"syscall"
)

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
