package govba

import (
	"path/filepath"
	"testing"
)

func assertDirectorySyncModeMatchesCapability(t *testing.T, supported bool, mode HostArgumentTransactionDirectorySyncMode) {
	t.Helper()
	want := HostArgumentTransactionDirectorySyncUnsupported
	if supported {
		want = HostArgumentTransactionDirectorySyncSupported
	}
	if mode != want {
		t.Fatalf("directory sync mode=%q; want %q (supported=%t)", mode, want, supported)
	}
}

func TestDirectorySyncModeIsExplicitAcrossDurableStores(t *testing.T) {
	root := t.TempDir()

	wal, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(root, "registry.wal"))
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	walCapabilities := wal.DurabilityCapabilities()
	assertDirectorySyncModeMatchesCapability(t, walSnapshotDirectorySyncSupported(), walCapabilities.DirectorySyncMode)
	if walCapabilities.DirectoryEntrySync != (walCapabilities.DirectorySyncMode == HostArgumentTransactionDirectorySyncSupported) {
		t.Fatalf("WAL directory sync bool and mode disagree: %+v", walCapabilities)
	}

	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	receiptCapabilities := receipts.DurabilityCapabilities()
	if receipts.DirectorySyncSupported() != walSnapshotDirectorySyncSupported() {
		t.Fatalf("receipt and WAL directory-sync capability differ: receipt=%t WAL=%t", receipts.DirectorySyncSupported(), walSnapshotDirectorySyncSupported())
	}
	assertDirectorySyncModeMatchesCapability(t, receipts.DirectorySyncSupported(), receiptCapabilities.DirectorySyncMode)
	if receiptCapabilities.DirectoryEntrySync != (receiptCapabilities.DirectorySyncMode == HostArgumentTransactionDirectorySyncSupported) {
		t.Fatalf("receipt directory sync bool and mode disagree: %+v", receiptCapabilities)
	}

	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil {
		t.Fatal(err)
	}
	leaseCapabilities := leases.DurabilityCapabilities()
	if leases.DirectorySyncSupported() != walSnapshotDirectorySyncSupported() {
		t.Fatalf("lease and WAL directory-sync capability differ: lease=%t WAL=%t", leases.DirectorySyncSupported(), walSnapshotDirectorySyncSupported())
	}
	assertDirectorySyncModeMatchesCapability(t, leases.DirectorySyncSupported(), leaseCapabilities.DirectorySyncMode)
	if leaseCapabilities.DirectoryEntrySync != (leaseCapabilities.DirectorySyncMode == HostArgumentTransactionDirectorySyncSupported) {
		t.Fatalf("lease directory sync bool and mode disagree: %+v", leaseCapabilities)
	}

	manifests, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	manifestCapabilities := manifests.DurabilityCapabilities()
	if manifestCapabilities.DirectoryEntrySync != walSnapshotDirectorySyncSupported() {
		t.Fatalf("manifest and WAL directory-sync capability differ: manifest=%t WAL=%t", manifestCapabilities.DirectoryEntrySync, walSnapshotDirectorySyncSupported())
	}
	assertDirectorySyncModeMatchesCapability(t, hostArgumentTransactionReceiptDirectorySyncSupported(), manifestCapabilities.DirectorySyncMode)
	if manifestCapabilities.DirectoryEntrySync != (manifestCapabilities.DirectorySyncMode == HostArgumentTransactionDirectorySyncSupported) {
		t.Fatalf("manifest directory sync bool and mode disagree: %+v", manifestCapabilities)
	}

	evidence, err := OpenFileHostArgumentTransactionCommitEvidenceStore(filepath.Join(root, "evidence"))
	if err != nil {
		t.Fatal(err)
	}
	evidenceCapabilities := evidence.DurabilityCapabilities()
	if evidenceCapabilities.DirectoryEntrySync != walSnapshotDirectorySyncSupported() {
		t.Fatalf("evidence and WAL directory-sync capability differ: evidence=%t WAL=%t", evidenceCapabilities.DirectoryEntrySync, walSnapshotDirectorySyncSupported())
	}
	assertDirectorySyncModeMatchesCapability(t, hostArgumentTransactionReceiptDirectorySyncSupported(), evidenceCapabilities.DirectorySyncMode)
	if evidenceCapabilities.DirectoryEntrySync != (evidenceCapabilities.DirectorySyncMode == HostArgumentTransactionDirectorySyncSupported) {
		t.Fatalf("commit evidence directory sync bool and mode disagree: %+v", evidenceCapabilities)
	}
}

func TestUnsupportedDirectorySyncModeDoesNotImplyDurability(t *testing.T) {
	if walSnapshotDirectorySyncSupported() {
		t.Skip("current build issues an actual directory sync")
	}
	if err := syncWALSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("portable best-effort fallback: %v", err)
	}
	if got := hostArgumentTransactionDirectorySyncMode(false); got != HostArgumentTransactionDirectorySyncUnsupported {
		t.Fatalf("unsupported mode=%q; want explicit unsupported marker", got)
	}
}
