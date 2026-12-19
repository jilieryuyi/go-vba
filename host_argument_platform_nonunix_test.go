//go:build !unix
package govba

import (
	"testing"
)

// Source: host_argument_transaction_registry_wal_dirsync_other_test.go
package govba

func TestWALDirectorySyncCapabilityOnNonUnixBuild(t *testing.T) {
	if walSnapshotDirectorySyncSupported() {
		t.Fatal("!unix build must not claim directory fsync support")
	}
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("best-effort non-Unix directory sync: %v", err)
	}
	wal, err := OpenHostArgumentTransactionRegistryWAL(t.TempDir() + "/registry.wal")
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	got := wal.DurabilityCapabilities()
	if got.DirectoryEntrySync || got.DirectorySyncMode != hostArgumentTransactionDirectorySyncMode(false) {
		t.Fatalf("!unix WAL durability capabilities=%+v", got)
	}
}
