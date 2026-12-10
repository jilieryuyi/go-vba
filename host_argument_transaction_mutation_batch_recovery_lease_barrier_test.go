package govba

import (
	"context"
	"path/filepath"
	"testing"
)

// A successor must publish its Host fencing epoch even when all receipts
// are Applied and reconciliation performs no further business mutation.
func TestLeaseBackedRecoveryPublishesHostEpochWhenAllReceiptsAlreadyApplied(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "lease-host-barrier-all-applied")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }

	mutation := newBatchMutation(1, "before", "after")
	host := &explicitIdempotencyFencedMutationAdapterFixture{observed: *mutation.ExpectedBefore}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(host)
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
		registry, manifestStore, receiptStore, bridge, leaseStore,
	)
	if err != nil { t.Fatal(err) }

	if _, _, err := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation}); err != nil {
		t.Fatalf("initial recovery: %v", err)
	}
	if host.advanceEpoch != 1 || host.applyCalls != 1 {
		t.Fatalf("initial recovery Host epoch=%d apply calls=%d; want 1 and 1", host.advanceEpoch, host.applyCalls)
	}

	// The receipt is now Applied. A successor still has to publish epoch 2,
	// but must not repeat the Host mutation.
	if _, _, err := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation}); err != nil {
		t.Fatalf("successor no-op recovery: %v", err)
	}
	if host.advanceEpoch != 2 {
		t.Fatalf("successor Host epoch=%d; want 2", host.advanceEpoch)
	}
	if host.applyCalls != 1 {
		t.Fatalf("successor repeated Host mutation: apply calls=%d; want 1", host.applyCalls)
	}
}
