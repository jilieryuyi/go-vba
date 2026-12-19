//go:build unix
package govba

import (
	"testing"
)

// Source: host_argument_transaction_registry_wal_dirsync_unix_test.go
package govba

func TestWALDirectorySyncCapabilityOnUnixBuild(t *testing.T) {
	if !walSnapshotDirectorySyncSupported() {
		t.Fatal("Unix build must report directory fsync support")
	}
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("sync Unix directory: %v", err)
	}
	wal, err := OpenHostArgumentTransactionRegistryWAL(t.TempDir() + "/registry.wal")
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	got := wal.DurabilityCapabilities()
	if !got.DirectoryEntrySync || got.DirectorySyncMode != hostArgumentTransactionDirectorySyncMode(true) {
		t.Fatalf("Unix WAL durability capabilities=%+v", got)
	}
}
