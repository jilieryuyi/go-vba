//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWALSnapshotPublicationStaysInPinnedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "journal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()
	walFile, err := os.OpenFile(walPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer walFile.Close()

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

	err = writeAtomicWALSnapshotRelativeToWAL(directory, walPath, walFile, snapshotPath, []byte("published to pinned directory"))
	if err != nil {
		t.Fatalf("publish through pinned directory: %v", err)
	}
	got, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(replacementSnapshot) {
		t.Fatalf("replacement directory snapshot changed: %q", got)
	}
	pinnedSnapshot, err := os.ReadFile(filepath.Join(moved, "registry.wal.snapshot"))
	if err != nil { t.Fatal(err) }
	if string(pinnedSnapshot) != "published to pinned directory" {
		t.Fatalf("pinned directory snapshot = %q", pinnedSnapshot)
	}
}


func TestWALSnapshotReadUsesPinnedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "journal")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	walPath := filepath.Join(root, "registry.wal")
	if err := os.WriteFile(walPath, nil, 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(walPath+".snapshot", []byte("original snapshot"), 0600); err != nil { t.Fatal(err) }
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()

	moved := root + ".original"
	if err := os.Rename(root, moved); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(walPath, []byte("replacement WAL"), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(walPath+".snapshot", []byte("replacement snapshot"), 0600); err != nil { t.Fatal(err) }

	got, err := readHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil { t.Fatal(err) }
	if string(got) != "original snapshot" {
		t.Fatalf("snapshot read = %q, want original pinned-directory contents", got)
	}
}

func TestWALSnapshotOpenRejectsSymlinkEntry(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	if err := os.WriteFile(walPath, nil, 0600); err != nil { t.Fatal(err) }
	outside := filepath.Join(t.TempDir(), "outside.snapshot")
	if err := os.WriteFile(outside, []byte("outside secret"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(outside, walPath+".snapshot"); err != nil { t.Skipf("symlink unavailable: %v", err) }
	directory, err := os.Open(root)
	if err != nil { t.Fatal(err) }
	defer directory.Close()

	if _, err := openHostArgumentTransactionWALSnapshot(directory, walPath); err == nil {
		t.Fatal("snapshot symlink was followed")
	}
}
