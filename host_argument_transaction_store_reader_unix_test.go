//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUnixTransactionStoreReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	root := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(root, "entry.receipt"), 0600); err != nil {
		t.Skipf("FIFO creation is unavailable: %v", err)
	}
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		_, readErr := readHostArgumentTransactionStoreFileLimited(root, store.rootIdentity, "entry.receipt", 1024)
		result <- readErr
	}()

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("transaction store reader accepted a FIFO")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("transaction store reader blocked while opening a FIFO")
	}
}
