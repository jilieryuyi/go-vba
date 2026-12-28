//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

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
