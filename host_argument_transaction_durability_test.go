package govba

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectHostArgumentTransactionDurability(t *testing.T) {
	root := t.TempDir()
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil {
		t.Fatal(err)
	}
	walRegistry, err := OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(root, "registry.wal"))
	if err != nil {
		t.Fatal(err)
	}
	defer walRegistry.Close()

	got := InspectHostArgumentTransactionDurability(receiptStore, leaseStore, walRegistry)
	if !got.ReceiptJournalConfigured || !got.RecoveryLeaseConfigured {
		t.Fatalf("configured flags: receipt=%v lease=%v", got.ReceiptJournalConfigured, got.RecoveryLeaseConfigured)
	}
	if got.ReceiptJournal != receiptStore.DurabilityCapabilities() {
		t.Fatalf("receipt snapshot=%+v; store reports %+v", got.ReceiptJournal, receiptStore.DurabilityCapabilities())
	}
	if got.RecoveryLease != leaseStore.DurabilityCapabilities() {
		t.Fatalf("lease snapshot=%+v; store reports %+v", got.RecoveryLease, leaseStore.DurabilityCapabilities())
	}
	if !got.WALRegistryConfigured {
		t.Fatal("WAL registry should be reported configured")
	}
	if got.WALRegistry != walRegistry.wal.DurabilityCapabilities() {
		t.Fatalf("WAL snapshot=%+v; WAL reports %+v", got.WALRegistry, walRegistry.wal.DurabilityCapabilities())
	}

	partial := InspectHostArgumentTransactionDurability(receiptStore, nil)
	if !partial.ReceiptJournalConfigured || partial.RecoveryLeaseConfigured {
		t.Fatalf("partial configured flags: receipt=%v lease=%v", partial.ReceiptJournalConfigured, partial.RecoveryLeaseConfigured)
	}
	if partial.RecoveryLease != (HostArgumentTransactionMutationBatchRecoveryLeaseDurability{}) {
		t.Fatalf("unconfigured lease capabilities=%+v; want zero", partial.RecoveryLease)
	}

	unopenedReceipt := &FileHostArgumentTransactionMutationReceiptStore{}
	unopenedLease := &FileHostArgumentTransactionMutationBatchRecoveryLeaseStore{}
	empty := InspectHostArgumentTransactionDurability(unopenedReceipt, unopenedLease)
	if empty.ReceiptJournalConfigured || empty.RecoveryLeaseConfigured {
		t.Fatalf("unopened stores marked configured: %+v", empty)
	}
}


func TestRegistryWALDurabilityCapabilities(t *testing.T) {
	var nilWAL *HostArgumentTransactionRegistryWAL
	if got := nilWAL.DurabilityCapabilities(); got != (HostArgumentTransactionRegistryWALDurability{}) {
		t.Fatalf("nil WAL capabilities=%+v; want zero", got)
	}
	unopened := &HostArgumentTransactionRegistryWAL{}
	if got := unopened.DurabilityCapabilities(); got != (HostArgumentTransactionRegistryWALDurability{}) {
		t.Fatalf("unopened WAL capabilities=%+v; want zero", got)
	}
}


func TestInspectHostArgumentTransactionDurabilityWithImmutableStores(t *testing.T) {
	root := t.TempDir()
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	evidenceStore, err := OpenFileHostArgumentTransactionCommitEvidenceStore(filepath.Join(root, "evidence"))
	if err != nil {
		t.Fatal(err)
	}

	got := InspectHostArgumentTransactionDurabilityWithStores(nil, nil, nil, manifestStore, evidenceStore)
	if !got.ManifestConfigured || !got.CommitEvidenceConfigured {
		t.Fatalf("immutable store configured flags: manifest=%v evidence=%v", got.ManifestConfigured, got.CommitEvidenceConfigured)
	}
	if !got.Manifest.AtomicNoReplacePublication || !got.Manifest.FileContentSync {
		t.Fatalf("manifest capabilities incomplete: %+v", got.Manifest)
	}
	if !got.CommitEvidence.AtomicNoReplacePublication || !got.CommitEvidence.FileContentSync {
		t.Fatalf("commit evidence capabilities incomplete: %+v", got.CommitEvidence)
	}
	if got.Manifest.DirectoryEntrySync != hostArgumentTransactionReceiptDirectorySyncSupported() {
		t.Fatalf("manifest directory sync=%v", got.Manifest.DirectoryEntrySync)
	}
	if got.Manifest.DirectorySyncMode != hostArgumentTransactionDirectorySyncMode(got.Manifest.DirectoryEntrySync) {
		t.Fatalf("manifest directory sync mode=%q; capability=%v", got.Manifest.DirectorySyncMode, got.Manifest.DirectoryEntrySync)
	}
	if got.CommitEvidence.DirectoryEntrySync != hostArgumentTransactionReceiptDirectorySyncSupported() {
		t.Fatalf("commit evidence directory sync=%v", got.CommitEvidence.DirectoryEntrySync)
	}
	if got.CommitEvidence.DirectorySyncMode != hostArgumentTransactionDirectorySyncMode(got.CommitEvidence.DirectoryEntrySync) {
		t.Fatalf("commit evidence directory sync mode=%q; capability=%v", got.CommitEvidence.DirectorySyncMode, got.CommitEvidence.DirectoryEntrySync)
	}

	empty := InspectHostArgumentTransactionDurabilityWithStores(nil, nil, nil, nil, nil)
	if empty.ManifestConfigured || empty.CommitEvidenceConfigured {
		t.Fatalf("nil immutable stores marked configured: %+v", empty)
	}
	if empty.Manifest != (HostArgumentTransactionMutationBatchManifestDurability{}) {
		t.Fatalf("nil manifest capabilities=%+v", empty.Manifest)
	}
	if empty.CommitEvidence != (HostArgumentTransactionCommitEvidenceDurability{}) {
		t.Fatalf("nil evidence capabilities=%+v", empty.CommitEvidence)
	}
}


func TestRegistryWALLifecycleStateAndClosedDiagnostics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	state := registry.wal.State()
	if !state.Configured || !state.Open || state.Closed || state.Poisoned {
		t.Fatalf("opened WAL state=%+v", state)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	state = registry.wal.State()
	if !state.Configured || state.Open || !state.Closed || state.Poisoned {
		t.Fatalf("closed WAL state=%+v", state)
	}
	if got := registry.wal.DurabilityCapabilities(); !got.AppendOnlyJournal || !got.FileContentSync {
		t.Fatalf("closed WAL lost implementation capabilities: %+v", got)
	}
	snapshot := InspectHostArgumentTransactionDurability(nil, nil, registry)
	if !snapshot.WALRegistryConfigured || snapshot.WALRegistryOpen || !snapshot.WALRegistryClosed || snapshot.WALRegistryPoisoned {
		t.Fatalf("closed WAL diagnostic state=%+v", snapshot)
	}
	if !snapshot.WALRegistry.AppendOnlyJournal {
		t.Fatalf("closed WAL implementation capability missing: %+v", snapshot.WALRegistry)
	}
}

func TestRegistryWALPoisonedLifecycleState(t *testing.T) {
	wal, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(t.TempDir(), "poisoned.wal"))
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	wal.mu.Lock()
	wal.poisoned = true
	wal.mu.Unlock()
	state := wal.State()
	if !state.Configured || !state.Open || state.Closed || !state.Poisoned {
		t.Fatalf("poisoned WAL state=%+v", state)
	}
}


func TestRegistryWALRejectsRemovedOrReplacedPath(t *testing.T) {
	for _, mode := range []string{"removed", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "registry.wal")
			wal, err := OpenHostArgumentTransactionRegistryWAL(path)
			if err != nil {
				t.Fatal(err)
			}
			defer wal.Close()

			moved := path + ".original"
			if err := os.Rename(path, moved); err != nil {
				t.Fatal(err)
			}
			var replacement []byte
			if mode == "replaced" {
				replacement = []byte("replacement must remain untouched")
				if err := os.WriteFile(path, replacement, 0600); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
				t.Fatalf("Entries error=%v; want path-replaced error", err)
			}
			state := wal.State()
			if !state.Configured || !state.Open || !state.Poisoned {
				t.Fatalf("WAL state after path loss=%+v", state)
			}
			if mode == "replaced" {
				got, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, replacement) {
					t.Fatalf("replacement file changed: got %q", got)
				}
			}
		})
	}
}


func TestDurabilityInspectionKeepsConfiguredCapabilitiesAfterBackingRootsDisappear(t *testing.T) {
	root := t.TempDir()
	receiptRoot := filepath.Join(root, "receipts")
	leaseRoot := filepath.Join(root, "leases")
	manifestRoot := filepath.Join(root, "manifests")
	evidenceRoot := filepath.Join(root, "evidence")

	receipt, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	lease, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(leaseRoot)
	if err != nil { t.Fatal(err) }
	manifest, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(manifestRoot)
	if err != nil { t.Fatal(err) }
	evidence, err := OpenFileHostArgumentTransactionCommitEvidenceStore(evidenceRoot)
	if err != nil { t.Fatal(err) }

	before := InspectHostArgumentTransactionDurabilityWithStores(receipt, lease, nil, manifest, evidence)
	if !before.Core.ReceiptJournalConfigured || !before.Core.RecoveryLeaseConfigured ||
		!before.ManifestConfigured || !before.CommitEvidenceConfigured {
		t.Fatalf("stores not reported configured before removal: %+v", before)
	}

	for _, path := range []string{receiptRoot, leaseRoot, manifestRoot, evidenceRoot} {
		if err := os.RemoveAll(path); err != nil { t.Fatal(err) }
	}

	// Inspection is deliberately a no-I/O capability snapshot. It must not
	// silently reinterpret a configured path-backed store as unconfigured just
	// because its backing directory was removed after construction.
	after := InspectHostArgumentTransactionDurabilityWithStores(receipt, lease, nil, manifest, evidence)
	if !after.Core.ReceiptJournalConfigured || !after.Core.RecoveryLeaseConfigured ||
		!after.ManifestConfigured || !after.CommitEvidenceConfigured {
		t.Fatalf("configured state changed after external root removal: %+v", after)
	}
	if after.Core.ReceiptJournal != before.Core.ReceiptJournal ||
		after.Core.RecoveryLease != before.Core.RecoveryLease ||
		after.Manifest != before.Manifest ||
		after.CommitEvidence != before.CommitEvidence {
		t.Fatalf("filesystem removal changed implementation capability snapshot: before=%+v after=%+v", before, after)
	}
}
