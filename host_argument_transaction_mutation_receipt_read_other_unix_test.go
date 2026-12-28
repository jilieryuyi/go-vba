//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.receipt")
	if err := unix.Mkfifo(path, 0600); err != nil {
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
		// Pair a potentially blocking regression with a writer so the reader
		// can finish before the test reports the hang.
		fd, openErr := unix.Open(path, unix.O_WRONLY, 0)
		if openErr == nil {
			_ = unix.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("portable receipt journal reader blocked while rejecting a FIFO")
	}
}
