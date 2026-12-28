//go:build linux

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRecoveryLeaseMarkerReaderEnforcesSizeLimit(t *testing.T) {
	const maxMarkerSize = 64 * 1024

	t.Run("accepts exact limit", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "marker.json")
		want := bytes.Repeat([]byte("m"), maxMarkerSize)
		if err := os.WriteFile(path, want, 0600); err != nil {
			t.Fatal(err)
		}

		got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path)
		if err != nil {
			t.Fatalf("read marker at exact size limit: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("read %d bytes, want %d", len(got), len(want))
		}
	})

	t.Run("rejects one byte over limit", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "marker.json")
		if err := os.WriteFile(path, bytes.Repeat([]byte("m"), maxMarkerSize+1), 0600); err != nil {
			t.Fatal(err)
		}

		if got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path); err == nil {
			t.Fatalf("accepted oversized marker (%d bytes)", len(got))
		}
	})
}

func TestRecoveryLeaseMarkerReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target.json")
	link := filepath.Join(root, "marker.json")
	if err := os.WriteFile(target, []byte(`{"token":"outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(link); err == nil {
		t.Fatalf("accepted symlink marker: %q", got)
	}
}

func TestRecoveryLeaseMarkerReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker.fifo")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("accepted FIFO as a recovery lease marker")
		}
	case <-time.After(2 * time.Second):
		// If a regression opened the FIFO in blocking mode, connect a writer
		// to release the blocked open before failing the test.
		fd, openErr := syscall.Open(path, syscall.O_WRONLY, 0)
		if openErr == nil {
			_ = syscall.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("FIFO marker read blocked instead of rejecting the special file")
	}
}

func TestRecoveryLeaseMarkerRootReadRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "marker.fifo"
	path := filepath.Join(root, name)
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := readRecoveryLeaseMarkerAtRoot(root, identity, name)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("accepted FIFO as a recovery lease marker through the pinned root")
		}
	case <-time.After(2 * time.Second):
		// Unblock a regressed blocking open before reporting the failure.
		fd, openErr := syscall.Open(path, syscall.O_WRONLY, 0)
		if openErr == nil {
			_ = syscall.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("root-relative marker read blocked on a FIFO")
	}

	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("FIFO marker was unexpectedly changed: info=%v err=%v", info, err)
	}
}
