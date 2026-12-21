//go:build !linux && !windows && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !aix && !solaris

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableWALOpenRejectsRegularFileReplacementBeforeOpen(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	const original = "original WAL inode"
	const replacement = "replacement WAL inode must not be accepted"
	if err := os.WriteFile(walPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	displaced := walPath + ".displaced"
	directory, wal, err := openHostArgumentTransactionWALFilesWithHook(walPath, func() error {
		if err := os.Rename(walPath, displaced); err != nil {
			return err
		}
		return os.WriteFile(walPath, []byte(replacement), 0600)
	})
	if err == nil {
		if wal != nil {
			_ = wal.Close()
		}
		if directory != nil {
			_ = directory.Close()
		}
		t.Fatal("portable WAL open accepted a regular-file replacement after identity capture")
	}
	if wal != nil || directory != nil {
		t.Fatal("failed portable WAL open returned live handles")
	}
	if got, readErr := os.ReadFile(walPath); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement WAL changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displaced); readErr != nil || string(got) != original {
		t.Fatalf("displaced original WAL changed: data=%q err=%v", got, readErr)
	}
}

func TestPortableWALCreateRejectsEntryAppearingBeforeExclusiveOpen(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "registry.wal")
	const competing = "file created by competing process"
	directory, wal, err := openHostArgumentTransactionWALFilesWithHook(walPath, func() error {
		return os.WriteFile(walPath, []byte(competing), 0600)
	})
	if err == nil {
		if wal != nil {
			_ = wal.Close()
		}
		if directory != nil {
			_ = directory.Close()
		}
		t.Fatal("portable WAL creation adopted an entry that appeared after the absent-path check")
	}
	if wal != nil || directory != nil {
		t.Fatal("failed portable WAL creation returned live handles")
	}
	if got, readErr := os.ReadFile(walPath); readErr != nil || string(got) != competing {
		t.Fatalf("competing entry changed: data=%q err=%v", got, readErr)
	}
}
