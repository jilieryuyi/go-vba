//go:build !linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReceiptJournalReadPortableRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "00000000000000000001.receipt")
	want := []byte("valid receipt journal")
	if err := os.WriteFile(path, want, 0600); err != nil { t.Fatal(err) }
	got, err := readHostArgumentTransactionReceiptJournalFile(path)
	if err != nil || string(got) != string(want) { t.Fatalf("read=%q err=%v", got, err) }
}

func TestReceiptJournalReadPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "receipt")
	if err := os.WriteFile(target, []byte("external"), 0600); err != nil { t.Fatal(err) }
	path := filepath.Join(root, "00000000000000000001.receipt")
	if err := os.Symlink(target, path); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := readHostArgumentTransactionReceiptJournalFile(path); err == nil { t.Fatal("reader followed symlink") }
}
