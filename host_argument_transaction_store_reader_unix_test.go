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

func TestUnixTransactionStoreReaderReadsRegularFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	const want = "descriptor-relative transaction store payload"
	if err := os.WriteFile(filepath.Join(root, "entry.receipt"), []byte(want), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readHostArgumentTransactionStoreFileLimited(root, store.rootIdentity, "entry.receipt", 1024)
	if err != nil {
		t.Fatalf("read regular transaction store entry: %v", err)
	}
	if string(got) != want {
		t.Fatalf("read transaction store entry = %q, want %q", got, want)
	}
}

func TestUnixTransactionStoreReaderRejectsSymlink(t *testing.T) {
	root := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.receipt")
	if err := os.WriteFile(target, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "entry.receipt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readHostArgumentTransactionStoreFileLimited(root, store.rootIdentity, "entry.receipt", 1024); err == nil {
		t.Fatal("descriptor-relative transaction store reader accepted a symlink")
	}
}

func TestUnixTransactionStoreReaderRejectsDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "entry.receipt"), 0700); err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readHostArgumentTransactionStoreFileLimited(root, store.rootIdentity, "entry.receipt", 1024); err == nil {
		t.Fatal("descriptor-relative transaction store reader accepted a directory")
	}
}
