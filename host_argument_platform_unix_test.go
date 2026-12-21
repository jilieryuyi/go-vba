//go:build darwin || freebsd || openbsd || netbsd || dragonfly
package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Source: host_argument_transaction_registry_wal_dirsync_unix_test.go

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


// TestHostArgumentTransactionWALVerifyPathIdentityRejectsHardLinkAliasOnUnix
// exercises inode link-count validation on Unix filesystems that expose it.
func TestHostArgumentTransactionWALVerifyPathIdentityRejectsHardLinkAliasOnUnix(t *testing.T) {
	walPath := filepath.Join(t.TempDir(), "journal.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := wal.Close(); err != nil {
			t.Errorf("close WAL: %v", err)
		}
	}()

	aliasPath := walPath + ".hardlink"
	if err := os.Link(walPath, aliasPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if err := wal.VerifyPathIdentity(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("VerifyPathIdentity error=%v, want hard-link alias rejection", err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(aliasPath); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("open through hard-link alias error=%v, want identity rejection", err)
	}
	if err := os.Remove(aliasPath); err != nil {
		t.Fatal(err)
	}
	if err := wal.VerifyPathIdentity(); err != nil {
		t.Fatalf("VerifyPathIdentity after alias removal: %v", err)
	}
}
