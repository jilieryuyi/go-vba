//go:build !linux

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableReceiptJournalReaderReadsRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.receipt")
	want := []byte("receipt journal frame payload")
	if err := os.WriteFile(path, want, 0600); err != nil {
		t.Fatal(err)
	}

	got, err := readHostArgumentTransactionReceiptJournalFile(path)
	if err != nil {
		t.Fatalf("read regular receipt journal: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read receipt journal = %q, want %q", got, want)
	}
}

func TestPortableReceiptJournalReaderRejectsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.receipt")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}

	if _, err := readHostArgumentTransactionReceiptJournalFile(path); err == nil {
		t.Fatal("portable receipt journal reader accepted a directory")
	}
}
