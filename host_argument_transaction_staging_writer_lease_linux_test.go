//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"syscall"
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


func TestOrphanStagingTempRecoveryRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("stale marker"), 0600); err != nil { t.Fatal(err) }
	target := filepath.Join(t.TempDir(), "foreign")
	foreign := []byte("foreign data")
	if err := os.WriteFile(target, foreign, 0600); err != nil { t.Fatal(err) }
	name := ".govba-stage-foreign.tmp"
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "verified child exit"); err == nil {
		t.Fatal("orphan cleanup followed symlink")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != string(foreign) {
		t.Fatalf("foreign target changed: %q, %v", got, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("lease marker removed despite failed orphan cleanup: %v", err)
	}
}

func TestOrphanStagingTempRecoveryRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("stale marker"), 0600); err != nil { t.Fatal(err) }
	fifo := filepath.Join(root, ".govba-stage-fifo.tmp")
	if err := syscall.Mkfifo(fifo, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "verified child exit"); err == nil {
		t.Fatal("orphan cleanup accepted FIFO")
	}
	if info, err := os.Lstat(fifo); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("FIFO changed: info=%v err=%v", info, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("lease marker removed despite failed orphan cleanup: %v", err)
	}
}
