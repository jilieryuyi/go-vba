package govba

// HostArgumentTransactionDurabilityCapabilities is a read-only snapshot of
// the implementation capabilities reported by the receipt journal and
// recovery lease stores. It is intended for adapter diagnostics. Capability
// flags describe attempted OS operations, not end-to-end storage guarantees.
type HostArgumentTransactionDurabilityCapabilities struct {
	ReceiptJournalConfigured bool
	ReceiptJournal HostArgumentTransactionMutationReceiptDurability
	RecoveryLeaseConfigured bool
	RecoveryLease HostArgumentTransactionMutationBatchRecoveryLeaseDurability
	WALRegistryConfigured bool
	WALRegistryOpen bool
	WALRegistryClosed bool
	WALRegistryPoisoned bool
	WALRegistryState HostArgumentTransactionRegistryWALState
	WALRegistry HostArgumentTransactionRegistryWALDurability
}

// InspectHostArgumentTransactionDurability captures both stores' current
// capability reports without performing filesystem I/O. Nil or unopened
// stores are marked unconfigured and report zero capabilities.
func InspectHostArgumentTransactionDurability(
	receiptStore *FileHostArgumentTransactionMutationReceiptStore,
	leaseStore *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore,
	walRegistries ...*WALHostArgumentTransactionOperationRegistry,
) HostArgumentTransactionDurabilityCapabilities {
	var snapshot HostArgumentTransactionDurabilityCapabilities
	if receiptStore != nil && receiptStore.root != "" {
		snapshot.ReceiptJournalConfigured = true
		snapshot.ReceiptJournal = receiptStore.DurabilityCapabilities()
	}
	if leaseStore != nil && leaseStore.root != "" {
		snapshot.RecoveryLeaseConfigured = true
		snapshot.RecoveryLease = leaseStore.DurabilityCapabilities()
	}
	if len(walRegistries) > 0 && walRegistries[0] != nil && walRegistries[0].wal != nil {
		wal := walRegistries[0].wal
		snapshot.WALRegistryState = wal.State()
		snapshot.WALRegistryConfigured = snapshot.WALRegistryState.Configured
		snapshot.WALRegistryOpen = snapshot.WALRegistryState.Open
		snapshot.WALRegistryClosed = snapshot.WALRegistryState.Closed
		snapshot.WALRegistryPoisoned = snapshot.WALRegistryState.Poisoned
		snapshot.WALRegistry = wal.DurabilityCapabilities()
	}
	return snapshot
}

 
// HostArgumentTransactionExtendedDurabilityCapabilities adds the immutable
// manifest and Host commit-evidence stores to the core transaction snapshot.
type HostArgumentTransactionExtendedDurabilityCapabilities struct {
	Core HostArgumentTransactionDurabilityCapabilities
	ManifestConfigured bool
	Manifest HostArgumentTransactionMutationBatchManifestDurability
	CommitEvidenceConfigured bool
	CommitEvidence HostArgumentTransactionCommitEvidenceDurability
}

// InspectHostArgumentTransactionDurabilityWithStores captures the durability
// capabilities of the core stores plus immutable manifest and commit-evidence
// stores. It performs no filesystem I/O.
func InspectHostArgumentTransactionDurabilityWithStores(
	receiptStore *FileHostArgumentTransactionMutationReceiptStore,
	leaseStore *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore,
	walRegistry *WALHostArgumentTransactionOperationRegistry,
	manifestStore *FileHostArgumentTransactionMutationBatchManifestStore,
	evidenceStore *FileHostArgumentTransactionCommitEvidenceStore,
) HostArgumentTransactionExtendedDurabilityCapabilities {
	core := InspectHostArgumentTransactionDurability(receiptStore, leaseStore, walRegistry)
	var snapshot HostArgumentTransactionExtendedDurabilityCapabilities
	snapshot.Core = core
	if manifestStore != nil && manifestStore.root != "" {
		snapshot.ManifestConfigured = true
		snapshot.Manifest = manifestStore.DurabilityCapabilities()
	}
	if evidenceStore != nil && evidenceStore.root != "" {
		snapshot.CommitEvidenceConfigured = true
		snapshot.CommitEvidence = evidenceStore.DurabilityCapabilities()
	}
	return snapshot
}
