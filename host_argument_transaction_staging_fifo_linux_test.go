//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A FIFO at a payload path must be rejected without blocking the recovery
// reader while it waits for a writer that may never arrive.
func TestStagingPayloadReadRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "payload.stage"), 0600); err != nil {
		t.Skipf("FIFO unavailable: %v", err)
	}
	_, err = readHostArgumentTransactionStagingFileAtRoot(root, "payload.stage", rootInfo)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("FIFO read error = %v, want non-regular-file rejection", err)
	}
}
