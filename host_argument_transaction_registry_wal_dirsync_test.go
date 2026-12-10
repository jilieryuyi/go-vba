package govba

import "testing"

func TestSyncWALSnapshotDirectory(t *testing.T) {
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("sync WAL snapshot directory: %v", err)
	}
}

func TestWALSnapshotDirectorySyncCapabilityIsExplicit(t *testing.T) {
	if walSnapshotDirectorySyncSupported() {
		t.Skip("this platform performs directory fsync")
	}
	// A nil result from the portable fallback is best-effort only; the
	// capability flag prevents callers and diagnostics from claiming otherwise.
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("best-effort directory sync: %v", err)
	}
}
