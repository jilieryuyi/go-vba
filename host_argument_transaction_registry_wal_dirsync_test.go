package govba

import (
	"path/filepath"
	"testing"
)

func TestSyncWALSnapshotDirectory(t *testing.T) {
	directory := t.TempDir()
	if err := syncWALSnapshotDirectory(directory); err != nil {
		t.Fatalf("sync WAL snapshot directory: %v", err)
	}
	if filepath.Clean(directory) != filepath.Clean(t.TempDir()) {
		// Keep the directory argument explicit in this test: the helper must
		// operate on the containing directory, not on a snapshot file path.
		t.Fatal("unexpected temporary directory identity")
	}
}
