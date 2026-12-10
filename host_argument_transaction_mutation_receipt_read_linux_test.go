//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestReceiptJournalReadRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "receipt")
	contents := []byte("external receipt")
	if err := os.WriteFile(target, contents, 0600); err != nil { t.Fatal(err) }
	link := filepath.Join(root, "00000000000000000001.receipt")
	if err := os.Symlink(target, link); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := readHostArgumentTransactionReceiptJournalFile(link); err == nil {
		t.Fatal("receipt journal reader followed symlink")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(contents) { t.Fatalf("target changed: %q, %v", got, err) }
}

func TestReceiptJournalReadRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "00000000000000000001.receipt")
	if err := syscall.Mkfifo(path, 0600); err != nil { t.Skipf("FIFO unavailable: %v", err) }
	if _, err := readHostArgumentTransactionReceiptJournalFile(path); err == nil {
		t.Fatal("receipt journal reader accepted FIFO")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 { t.Fatalf("FIFO changed: info=%v err=%v", info, err) }
}
