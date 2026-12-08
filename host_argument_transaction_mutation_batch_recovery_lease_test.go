package govba

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFileMutationBatchRecoveryLeaseExcludesCompetingOwner(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-excludes-owner")
	first, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("second acquire error=%v; want recovery-owned", err)
	}
	if err := first.Release(); err != nil { t.Fatal(err) }
	second, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("acquire after release: %v", err) }
	if err := second.Release(); err != nil { t.Fatal(err) }
}

func TestFileMutationBatchRecoveryLeaseExcludesCompetingProcess(t *testing.T) {
	if root := os.Getenv("GOVBA_BATCH_RECOVERY_LEASE_ROOT"); root != "" {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { os.Exit(2) }
		request := newCoordinatorTestRequest(t, "lease-cross-process")
		_, err = store.Acquire(context.Background(), request)
		if errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) { os.Exit(0) }
		os.Exit(1)
	}
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-cross-process")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	defer lease.Release()
	cmd := exec.Command(os.Args[0], "-test.run=^TestFileMutationBatchRecoveryLeaseExcludesCompetingProcess$")
	cmd.Env = append(os.Environ(), "GOVBA_BATCH_RECOVERY_LEASE_ROOT="+root)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("competing process did not fail closed (output %q): %v", output, err)
	}
}

func TestFileMutationBatchRecoveryLeaseCrashRequiresVerifiedCleanup(t *testing.T) {
	if root := os.Getenv("GOVBA_BATCH_RECOVERY_LEASE_CRASH_ROOT"); root != "" {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { os.Exit(2) }
		request := newCoordinatorTestRequest(t, "lease-crash-cleanup")
		if _, err := store.Acquire(context.Background(), request); err != nil { os.Exit(3) }
		os.Exit(73)
	}
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "lease-crash-cleanup")
	cmd := exec.Command(os.Args[0], "-test.run=^TestFileMutationBatchRecoveryLeaseCrashRequiresVerifiedCleanup$")
	cmd.Env = append(os.Environ(), "GOVBA_BATCH_RECOVERY_LEASE_CRASH_ROOT="+root)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 73 { t.Fatalf("crash helper error=%v; want exit 73", runErr) }
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("acquire with stale marker=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test harness confirmed child process exited"); err != nil { t.Fatal(err) }
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("acquire after verified cleanup: %v", err) }
	if err := lease.Release(); err != nil { t.Fatal(err) }
}

func TestMutationBatchRecoveryLeaseReleaseRefusesForeignMarker(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-marker-replaced")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	if err := os.WriteFile(path, []byte("foreign owner"), 0600); err != nil { t.Fatal(err) }
	if err := lease.Release(); err == nil { t.Fatal("Release accepted a replaced marker") }
	if _, err := os.Stat(path); err != nil { t.Fatalf("foreign marker was removed: %v", err) }
}

func TestMutationBatchRecoveryLeaseCancellationDoesNotLeaveMarker(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(t.TempDir(), "leases"))
	if err != nil { t.Fatal(err) }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := newCoordinatorTestRequest(t, "lease-canceled")
	if _, err := store.Acquire(ctx, request); !errors.Is(err, context.Canceled) { t.Fatalf("Acquire error=%v; want canceled", err) }
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) { t.Fatalf("canceled acquire left marker: %v", err) }
}

func TestMutationBatchRecoveryCoordinatorUsesLeaseStore(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "coordinator-lease-integration")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(registry, manifestStore, receiptStore, adapter, leaseStore)
	if err != nil { t.Fatal(err) }
	if _, _, err := coordinator.RecoverPreparedBatch(context.Background(), request, []HostArgumentTransactionMutation{mutation}); err != nil { t.Fatal(err) }
	if len(adapter.leaseTokens) != 1 || adapter.leaseTokens[0] == "" {
		t.Fatalf("Host adapter lease tokens=%v; want one non-empty token", adapter.leaseTokens)
	}
	if _, err := os.Stat(leaseStore.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("coordinator did not release operation lease: %v", err)
	}
}
