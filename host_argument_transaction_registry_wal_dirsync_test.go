package govba

import "testing"

func TestSyncWALSnapshotDirectory(t *testing.T) {
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("sync WAL snapshot directory: %v", err)
	}
}
