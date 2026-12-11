//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRecoveryTempCleanupRejectsFIFO(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, ".recovery-lease-key-pipe.tmp")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatalf("create FIFO fixture: %v", err)
	}

	err = cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"})
	if err == nil {
		t.Fatal("cleanup accepted a FIFO recovery temp")
	}
	info, statErr := os.Lstat(fifo)
	if statErr != nil {
		t.Fatalf("FIFO entry disappeared after rejected cleanup: %v", statErr)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("entry mode = %v, want named pipe", info.Mode())
	}
}

func TestRecoveryTempCleanupContinuesAfterNonRegularEntry(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, ".recovery-lease-key-a-pipe.tmp")
	regular := filepath.Join(root, ".recovery-lease-key-b-orphan.tmp")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatalf("create FIFO fixture: %v", err)
	}
	if err := os.WriteFile(regular, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"})
	if err == nil {
		t.Fatal("cleanup succeeded despite a non-regular recovery temp")
	}
	if _, err := os.Lstat(fifo); err != nil {
		t.Fatalf("rejected FIFO should remain: %v", err)
	}
	if _, err := os.Lstat(regular); !os.IsNotExist(err) {
		t.Fatalf("cleanup did not continue to remove regular orphan: %v", err)
	}
}
