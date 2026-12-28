//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUnixRecoveryEpochReaderReadsRegularFileWithNineByteBound(t *testing.T) {
	root := t.TempDir()
	name := "operation.recovery-epoch"
	path := filepath.Join(root, name)
	want := bytes.Repeat([]byte("e"), 10)
	if err := os.WriteFile(path, want, 0600); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	got, err := readRecoveryEpochFileAtRecoveryRoot(root, rootInfo, name)
	if err != nil {
		t.Fatalf("read recovery epoch: %v", err)
	}
	if len(got) != 9 {
		t.Fatalf("read %d bytes, want bounded read of 9 bytes", len(got))
	}
	if !bytes.Equal(got, want[:9]) {
		t.Fatalf("read recovery epoch = %q, want first 9 bytes %q", got, want[:9])
	}
}

func TestUnixRecoveryEpochReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	linkName := "operation.recovery-epoch"
	if err := os.WriteFile(target, []byte("12345678"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, linkName)); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := readRecoveryEpochFileAtRecoveryRoot(root, rootInfo, linkName); err == nil {
		t.Fatal("Unix recovery epoch reader accepted a symlink")
	}
}

func TestUnixRecoveryEpochReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	name := "operation.recovery-epoch"
	path := filepath.Join(root, name)
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Skipf("FIFO creation is unavailable: %v", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, readErr := readRecoveryEpochFileAtRecoveryRoot(root, rootInfo, name)
		done <- readErr
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Unix recovery epoch reader accepted a FIFO")
		}
	case <-time.After(2 * time.Second):
		// Release a potentially blocking regression before reporting failure.
		fd, openErr := unix.Open(path, unix.O_WRONLY, 0)
		if openErr == nil {
			_ = unix.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("Unix recovery epoch reader blocked while opening a FIFO")
	}
}
