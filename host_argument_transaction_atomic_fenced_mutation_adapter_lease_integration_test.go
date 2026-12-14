package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// commitThenCancelAtomicHostAdapter models a caller-context cancellation after
// the Host has committed its state and idempotency receipt.
type commitThenCancelAtomicHostAdapter struct {
	inner            *atomicFencedHostLedgerFixture
	cancel           context.CancelFunc
	cancelAfterCommit bool
}

func (a *commitThenCancelAtomicHostAdapter) AdvanceFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	epoch uint64,
) error {
	return a.inner.AdvanceFencingEpoch(ctx, request, epoch)
}

func (a *commitThenCancelAtomicHostAdapter) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	return a.inner.ObserveMutation(ctx, request, mutation)
}

func (a *commitThenCancelAtomicHostAdapter) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	if err := a.inner.ApplyMutationWithIdempotencyKeyAndFencingEpoch(ctx, request, mutation, key, epoch); err != nil {
		return err
	}
	if a.cancelAfterCommit {
		a.cancelAfterCommit = false
		if a.cancel != nil {
			a.cancel()
		}
		return context.Canceled
	}
	return nil
}

func TestAtomicHostCommitBeforeReceiptPublicationRecoversAcrossLeaseHandoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "atomic-host-commit-before-receipt-recovery")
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

	mutation := atomicLedgerMutation(t, 1, "sheet4!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)
	host := &commitThenCancelAtomicHostAdapter{
		inner: ledger, cancel: cancel, cancelAfterCommit: true,
	}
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

	// Host state + its idempotency receipt commit, but cancellation prevents
	// GoVBA from re-observing and publishing the terminal Applied receipt.
	_, _, firstErr := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation})
	if !errors.Is(firstErr, context.Canceled) {
		t.Fatalf("first recovery error=%v, want context.Canceled after Host commit", firstErr)
	}
	if ledger.effects != 1 {
		t.Fatalf("Host effects after ambiguous commit=%d, want one", ledger.effects)
	}
	pending, err := receiptStore.Load(context.Background(), request, mutation.Sequence)
	if err != nil {
		t.Fatal(err)
	}
	if pending.State != HostArgumentTransactionMutationReceiptApplying || pending.RecoveryFencingEpoch != 1 {
		t.Fatalf("receipt after ambiguous commit=%+v, want Applying at epoch 1", pending)
	}

	// The first coordinator released its lease. A successor gets epoch 2,
	// observes ExpectedAfter, and completes the GoVBA receipt without replaying
	// the Host effect.
	receipts, audit, err := coordinator.RecoverPreparedBatch(
		context.Background(), request, []HostArgumentTransactionMutation{mutation},
	)
	if err != nil {
		t.Fatalf("successor recovery: %v", err)
	}
	if len(receipts) != 1 ||
		receipts[0].State != HostArgumentTransactionMutationReceiptApplied ||
		receipts[0].RecoveryFencingEpoch != 2 {
		t.Fatalf("successor receipts=%+v; want Applied at epoch 2", receipts)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditConsistent || audit.Progress.Applied != 1 {
		t.Fatalf("successor audit=%+v; want consistent one-mutation batch", audit)
	}
	if ledger.effects != 1 {
		t.Fatalf("Host effects after successor recovery=%d, want still one", ledger.effects)
	}
	scope := atomicLedgerOperationScope(request)
	ledger.mu.Lock()
	hostEpoch := ledger.epochs[scope]
	ledger.mu.Unlock()
	if hostEpoch != 2 {
		t.Fatalf("Host fencing high-water=%d after no-op successor reconciliation, want 2", hostEpoch)
	}
	if len(ledger.receipts) != 1 {
		t.Fatalf("Host idempotency receipts=%d, want one", len(ledger.receipts))
	}

	// A later recovery can find only terminal Applied receipts and perform no
	// mutation work. Lease acquisition must still advance the Host fence.
	if _, _, err := coordinator.RecoverPreparedBatch(
		context.Background(), request, []HostArgumentTransactionMutation{mutation},
	); err != nil {
		t.Fatalf("terminal-receipt recovery: %v", err)
	}
	ledger.mu.Lock()
	hostEpoch = ledger.epochs[scope]
	ledger.mu.Unlock()
	if hostEpoch != 3 {
		t.Fatalf("Host fencing high-water after terminal-receipt recovery=%d, want 3", hostEpoch)
	}
	if ledger.effects != 1 {
		t.Fatalf("terminal-receipt recovery repeated Host effect: %d", ledger.effects)
	}
}
