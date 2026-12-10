//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWALSnapshotPublicationRefusesReplacementWAL(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "journal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	moved := root + ".original"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walPath, []byte("replacement WAL"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshotPath := walPath + ".snapshot"
	replacementSnapshot := []byte("replacement snapshot")
	if err := os.WriteFile(snapshotPath, replacementSnapshot, 0600); err != nil {
		t.Fatal(err)
	}

	err = writeAtomicWALSnapshotRelativeToWAL(walPath, wal.file, snapshotPath, []byte("must not publish"))
	if err == nil {
		t.Fatal("snapshot publication unexpectedly accepted a replacement WAL")
	}
	got, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(replacementSnapshot) {
		t.Fatalf("replacement snapshot changed: %q", got)
	}
}
