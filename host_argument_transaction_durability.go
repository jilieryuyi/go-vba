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
}

// InspectHostArgumentTransactionDurability captures both stores' current
// capability reports without performing filesystem I/O. Nil or unopened
// stores are marked unconfigured and report zero capabilities.
func InspectHostArgumentTransactionDurability(
	receiptStore *FileHostArgumentTransactionMutationReceiptStore,
	leaseStore *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore,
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
	return snapshot
}
