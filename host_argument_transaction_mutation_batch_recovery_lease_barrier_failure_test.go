package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type failingHostEpochBarrierAdapter struct {
	*explicitIdempotencyFencedMutationAdapterFixture
	err error
	advanceCalls int
}

func (a *failingHostEpochBarrierAdapter) AdvanceFencingEpoch(
	context.Context,
	HostArgumentTransactionOperationRequest,
	uint64,
) error {
	a.advanceCalls++
	return a.err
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
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }

	barrierErr := errors.New("Host epoch store unavailable")
	host := &failingHostEpochBarrierAdapter{
		explicitIdempotencyFencedMutationAdapterFixture: &explicitIdempotencyFencedMutationAdapterFixture{},
		err: barrierErr,
	}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(host)
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
		registry, manifestStore, receiptStore, bridge, leaseStore,
	)
	if err != nil { t.Fatal(err) }

	mutation := newBatchMutation(1, "before", "after")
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
