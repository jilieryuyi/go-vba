package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWALHostArgumentTransactionOperationRegistryCheckpointPreservesOperations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "wal-registry-checkpoint")
	prepared, created, err := registry.Reserve("workbook", id, registryTestFingerprint)
	if err != nil || !created || prepared.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("Reserve = (%+v, %v, %v)", prepared, created, err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	committed, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "checkpoint-result")
	if err != nil {
		t.Fatal(err)
	}
	sequence, err := registry.Checkpoint()
	if err != nil || sequence != 3 {
		t.Fatalf("Checkpoint sequence=%d err=%v, want 3", sequence, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatalf("active WAL size after checkpoint = %d, want 0", info.Size())
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != committed {
		t.Fatalf("Get after checkpoint = (%+v, %v), want %+v", got, err, committed)
	}
}
