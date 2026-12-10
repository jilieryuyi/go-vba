//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
	"syscall"
)

func TestStaleStagingWriterLeaseRejectsSymlinkMarker(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "foreign-marker")
	foreign := []byte("foreign marker data")
	if err := os.WriteFile(target, foreign, 0600); err != nil { t.Fatal(err) }
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.Symlink(target, marker); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified no writer remains"); err == nil {
		t.Fatal("stale cleanup followed a symlink marker")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(foreign) {
		t.Fatalf("foreign marker target changed: %q, %v", got, err)
	}
	if info, err := os.Lstat(marker); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink marker changed: info=%v err=%v", info, err)
	}
}

func TestStaleStagingWriterLeaseRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := syscall.Mkfifo(marker, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified no writer remains"); err == nil {
		t.Fatal("stale cleanup accepted FIFO marker")
	}
	info, err := os.Lstat(marker)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("FIFO marker changed: info=%v err=%v", info, err)
	}
}
