//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestLinuxReceiptJournalReaderRejectsSymlink(t *testing.T) {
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
		t.Fatal("Linux receipt journal reader accepted a symlink")
	}
}

func TestLinuxReceiptJournalReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.receipt")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := readHostArgumentTransactionReceiptJournalFile(path)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Linux receipt journal reader accepted a FIFO")
		}
	case <-time.After(2 * time.Second):
		// If a regression opens the FIFO in blocking mode, pair it with a
		// writer so the reader can finish before the test reports the hang.
		fd, openErr := syscall.Open(path, syscall.O_WRONLY, 0)
		if openErr == nil {
			_ = syscall.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("Linux receipt journal reader blocked while opening a FIFO")
	}
}

func TestLinuxReceiptJournalReaderRejectsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.receipt")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}

	if _, err := readHostArgumentTransactionReceiptJournalFile(path); err == nil {
		t.Fatal("Linux receipt journal reader accepted a directory")
	}
}
