//go:build !linux

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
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

func TestPortableReceiptJournalReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target.receipt")
	link := filepath.Join(root, "entry.receipt")
	if err := os.WriteFile(target, []byte("not a journal frame"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}

	if _, err := readHostArgumentTransactionReceiptJournalFile(link); err == nil {
		t.Fatal("portable receipt journal reader accepted a symlink")
	}
}

func TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.receipt")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Skipf("FIFO creation is unavailable: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := readHostArgumentTransactionReceiptJournalFile(path)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("portable receipt journal reader accepted a FIFO")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("portable receipt journal reader blocked while rejecting a FIFO")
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
