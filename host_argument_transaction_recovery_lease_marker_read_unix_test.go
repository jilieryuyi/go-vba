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

func TestUnixRecoveryLeaseMarkerReaderEnforcesSizeLimit(t *testing.T) {
	const maxMarkerSize = 64 * 1024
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

	if err := os.WriteFile(path, append(want, 'x'), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path); err == nil {
		t.Fatalf("accepted oversized marker (%d bytes)", len(got))
	}
}

func TestUnixRecoveryLeaseMarkerReaderRejectsSymlink(t *testing.T) {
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

func TestUnixRecoveryLeaseMarkerReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker.fifo")
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Skipf("FIFO creation unavailable: %v", err)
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
		// Release a blocking regression before failing, avoiding a leaked
		// goroutine that could interfere with later package tests.
		fd, openErr := unix.Open(path, unix.O_WRONLY, 0)
		if openErr == nil {
			_ = unix.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("FIFO recovery lease marker read blocked")
	}
}


func TestUnixRecoveryLeaseMarkerAtRootReadsVerifiedEntry(t *testing.T) {
	root := t.TempDir()
	name := "marker.json"
	want := []byte(`{"token":"inside"}`)
	if err := os.WriteFile(filepath.Join(root, name), want, 0600); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	got, err := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name)
	if err != nil {
		t.Fatalf("read marker relative to verified root: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read marker = %q, want %q", got, want)
	}
}

func TestUnixRecoveryLeaseMarkerAtRootRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	name := "marker.fifo"
	path := filepath.Join(root, name)
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Skipf("FIFO creation unavailable: %v", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, readErr := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name)
		done <- readErr
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("accepted FIFO as a recovery lease marker")
		}
	case <-time.After(2 * time.Second):
		fd, openErr := unix.Open(path, unix.O_WRONLY, 0)
		if openErr == nil {
			_ = unix.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("root-relative recovery marker read blocked on FIFO")
	}
}

func TestUnixRecoveryLeaseMarkerAtRootRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	name := "marker.json"
	target := filepath.Join(root, "target.json")
	if err := os.WriteFile(target, []byte(`{"token":"outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	if got, err := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name); err == nil {
		t.Fatalf("accepted symlink marker: %q", got)
	}
}
