package govba

import (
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
