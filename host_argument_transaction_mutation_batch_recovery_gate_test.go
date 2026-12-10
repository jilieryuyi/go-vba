package govba

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestRecoveryLeaseGateSerializesAcquireAndHonorsCancellation(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-gate-cancellation")
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(context.Background(), store.gatePath(request))
	if err != nil { t.Fatal(err) }
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, err := store.Acquire(ctx, request); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Acquire while gate is held = %v; want deadline exceeded", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled Acquire published a lease marker: %v", err)
	}
	if err := gate.Close(); err != nil { t.Fatal(err) }
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("Acquire after gate release: %v", err) }
	if err := lease.Release(); err != nil { t.Fatal(err) }
}

func TestRecoveryLeaseGateUsesSamePathForAcquireAndStaleCleanup(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-gate-shared-path")
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(context.Background(), store.gatePath(request))
	if err != nil { t.Fatal(err) }
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, err := store.Acquire(ctx, request); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Acquire did not contend on operation gate: %v", err)
	}
	marker := `{"version":2,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","pid":123,"hostname":"former-owner","token":"former-token","epoch":1,"created_at":"2026-12-10T00:00:00Z"}`
	if err := os.WriteFile(store.leasePath(request), []byte(marker), 0600); err != nil { t.Fatal(err) }
	cleanupDone := make(chan error, 1)
	go func() {
		cleanupDone <- RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified former owner stopped")
	}()
	select {
	case err := <-cleanupDone:
		t.Fatalf("stale cleanup bypassed held operation gate: %v", err)
	case <-time.After(40 * time.Millisecond):
	}
	if err := gate.Close(); err != nil { t.Fatal(err) }
	select {
	case err := <-cleanupDone:
		if err != nil { t.Fatalf("stale cleanup after gate release: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("stale cleanup did not resume after gate release")
	}
}


func TestRecoveryLeaseReleaseWaitsForOperationGate(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-gate-release")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(context.Background(), store.gatePath(request))
	if err != nil { t.Fatal(err) }
	releaseDone := make(chan error, 1)
	go func() { releaseDone <- lease.Release() }()
	select {
	case err := <-releaseDone:
		t.Fatalf("Release bypassed held operation gate: %v", err)
	case <-time.After(40 * time.Millisecond):
	}
	if err := gate.Close(); err != nil { t.Fatal(err) }
	select {
	case err := <-releaseDone:
		if err != nil { t.Fatalf("Release after gate release: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Release did not resume after gate release")
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Release left lease marker: %v", err)
	}
}
