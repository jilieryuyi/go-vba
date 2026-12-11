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
