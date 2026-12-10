package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// This regression protects the no-op recovery path: a successor must publish
// its fencing epoch to the Host even when every mutation receipt is already
// Applied and reconciliation therefore performs no Host writes.
func TestLeaseBackedRecoveryPublishesHostEpochWhenAllReceiptsAlreadyApplied(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "lease-host-barrier-all-applied")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}

	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil {
		t.Fatal(err)
	}

	mutation := newBatchMutation(1, "before", "after")
	host := newAtomicFencedHostLedgerFixture()
	host.seed(request, mutation, *mutation.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(host)
	if err != nil {
		t.Fatal(err)
	}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
		registry, manifestStore, receiptStore, bridge, leaseStore,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation}); err != nil {
		t.Fatalf("initial recovery: %v", err)
	}
	scope := atomicLedgerOperationScope(request)
	host.mu.Lock()
	firstEpoch := host.epochs[scope]
	firstEffects := host.effects
	host.mu.Unlock()
	if firstEpoch != 1 || firstEffects != 1 {
		t.Fatalf("after initial recovery Host epoch=%d effects=%d; want 1 and 1", firstEpoch, firstEffects)
	}

	// All receipts are now Applied. The second recovery must still cross the
	// Host epoch barrier before it returns from its no-op reconciliation.
	if _, _, err := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation}); err != nil {
		t.Fatalf("successor no-op recovery: %v", err)
	}
	host.mu.Lock()
	secondEpoch := host.epochs[scope]
	secondEffects := host.effects
	host.mu.Unlock()
	if secondEpoch != 2 {
		t.Fatalf("successor did not publish Host fencing epoch: got %d, want 2", secondEpoch)
	}
	if secondEffects != 1 {
		t.Fatalf("no-op recovery repeated Host effect: got %d, want 1", secondEffects)
	}

	// Once the barrier has returned, a delayed request from the prior owner
	// must be rejected even though the successor performed no business write.
	next := newBatchMutation(2, "after", "stale-overwrite")
	host.seed(request, next, *next.ExpectedBefore)
	err = bridge.ApplyMutationWithFencingEpoch(ctx, request, next, 1)
	if !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("delayed epoch-1 mutation error=%v; want stale fencing epoch", err)
	}
}
