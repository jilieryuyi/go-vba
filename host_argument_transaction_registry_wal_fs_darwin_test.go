//go:build darwin

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDarwinWALWriterLeaseMarkerRemovalRejectsSameDirectoryReplacement(t *testing.T) {
	root := t.TempDir()
	directoryPath := filepath.Join(root, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("original marker"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}

	displacedPath := markerPath + ".displaced"
	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, markerPath, directoryInfo, markerInfo,
		func() error {
			if err := os.Rename(markerPath, displacedPath); err != nil {
				return err
			}
			return os.WriteFile(markerPath, []byte("replacement marker"), 0600)
		},
	)
	if err == nil {
		t.Fatal("removal accepted a same-directory marker replacement")
	}
	if got, readErr := os.ReadFile(markerPath); readErr != nil || string(got) != "replacement marker" {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != "original marker" {
		t.Fatalf("displaced original marker changed: data=%q err=%v", got, readErr)
	}
}
