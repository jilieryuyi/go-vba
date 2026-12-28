//go:build !linux && !windows && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFallbackTransactionStoreReaderReadsRegularEntry(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("portable transaction store payload")
	if err := os.WriteFile(filepath.Join(root, "entry.data"), want, 0600); err != nil {
		t.Fatal(err)
	}

	got, err := readHostArgumentTransactionStoreFile(root, rootInfo, "entry.data")
	if err != nil {
		t.Fatalf("read transaction store entry: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read transaction store entry = %q, want %q", got, want)
	}
}

func TestFallbackTransactionStoreReaderRejectsInvalidNamesAndDirectories(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "directory"), 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.data")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"", ".", "..", "../outside.data", outside, "directory"} {
		t.Run(name, func(t *testing.T) {
			if _, err := readHostArgumentTransactionStoreFile(root, rootInfo, name); err == nil {
				t.Fatalf("reader accepted invalid entry %q", name)
			}
		})
	}
}
