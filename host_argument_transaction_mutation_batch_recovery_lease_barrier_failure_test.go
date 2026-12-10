package govba

import (
	"context"
	"errors"
	"path/filepath"
	"os"
	"testing"
)

type failingHostEpochBarrierAdapter struct {
	*atomicFencedHostLedgerFixture
	err error
	advanceCalls int
	observeCalls int
	applyCalls int
}

func (a *failingHostEpochBarrierAdapter) AdvanceFencingEpoch(
	context.Context,
	HostArgumentTransactionOperationRequest,
	uint64,
) error {
	a.advanceCalls++
	return a.err
}

func (a *failingHostEpochBarrierAdapter) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	a.observeCalls++
	return a.atomicFencedHostLedgerFixture.ObserveMutation(ctx, request, mutation)
}

func (a *failingHostEpochBarrierAdapter) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	a.applyCalls++
	return a.atomicFencedHostLedgerFixture.ApplyMutationWithIdempotencyKeyAndFencingEpoch(ctx, request, mutation, key, epoch)
}

func TestLeaseBackedRecoveryFailsClosedWhenHostEpochBarrierFails(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "lease-host-barrier-failure")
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

	barrierErr := errors.New("Host epoch store unavailable")
	host := &failingHostEpochBarrierAdapter{
		atomicFencedHostLedgerFixture: newAtomicFencedHostLedgerFixture(),
		err: barrierErr,
	}
	mutation := newBatchMutation(1, "before", "after")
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

	_, _, err = coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation})
	if !errors.Is(err, barrierErr) {
		t.Fatalf("recovery error=%v; want Host barrier error", err)
	}
	if host.advanceCalls != 1 || host.observeCalls != 0 || host.applyCalls != 0 {
		t.Fatalf("Host calls barrier=%d observe=%d apply=%d; want 1, 0, 0",
			host.advanceCalls, host.observeCalls, host.applyCalls)
	}
	if _, err := os.Stat(leaseStore.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed barrier leaked recovery lease: %v", err)
	}
	if _, err := manifestStore.LoadBatchManifest(ctx, request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("failed barrier unexpectedly proceeded to manifest: %v", err)
	}
}
