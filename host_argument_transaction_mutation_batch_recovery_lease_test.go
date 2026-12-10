package govba

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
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
	if firstEpoch, ok := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider); !ok || firstEpoch.FencingEpoch() != 1 {
		t.Fatalf("first fencing epoch provider=%v; want epoch 1", ok)
	}
	if secondEpoch, ok := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider); !ok || secondEpoch.FencingEpoch() != 2 { t.Fatalf("second fencing epoch provider=%v epoch=%d; want 2", ok, secondEpoch.FencingEpoch()) }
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
	verification := "test harness confirmed child process exited"
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, verification); err != nil { t.Fatal(err) }
	audits, err := filepath.Glob(filepath.Join(root, "stale-lease-cleanup-*.json"))
	if err != nil { t.Fatal(err) }
	if len(audits) != 1 { t.Fatalf("cleanup audit files=%d; want exactly one", len(audits)) }
	auditData, err := os.ReadFile(audits[0])
	if err != nil { t.Fatal(err) }
	var audit hostArgumentTransactionStaleRecoveryLeaseAudit
	if err := json.Unmarshal(auditData, &audit); err != nil { t.Fatalf("decode cleanup audit: %v", err) }
	if audit.Domain != request.DomainIdentity || audit.OperationID != string(request.OperationID) ||
		audit.Fingerprint != request.Fingerprint || audit.Verification != verification || audit.MarkerSHA256 == "" {
		t.Fatalf("cleanup audit does not bind verified operation and marker: %+v", audit)
	}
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
	if len(adapter.leaseEpochs) != 1 || adapter.leaseEpochs[0] != 1 {
		t.Fatalf("Host adapter fencing epochs=%v; want [1]", adapter.leaseEpochs)
	}
	persisted, err := receiptStore.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if persisted.RecoveryFencingEpoch != 1 { t.Fatalf("receipt fencing epoch=%d; want 1", persisted.RecoveryFencingEpoch) }
	if _, err := os.Stat(leaseStore.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("coordinator did not release operation lease: %v", err)
	}
	decided, audit, err := coordinator.RecordCommitDecision(context.Background(), request)
	if err != nil { t.Fatalf("fenced commit decision: %v", err) }
	if decided.State != HostArgumentTransactionResolutionCommitDecided { t.Fatalf("resolution=%+v; want CommitDecided", decided) }
	if audit.RecoveryFencingEpoch != 2 { t.Fatalf("commit decision audit epoch=%d; want 2", audit.RecoveryFencingEpoch) }
	if decided.RecoveryFencingEpoch != 2 { t.Fatalf("registry commit decision epoch=%d; want 2", decided.RecoveryFencingEpoch) }
	if _, err := os.Stat(leaseStore.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("commit decision did not release operation lease: %v", err)
	}
}

func TestFileMutationBatchRecoveryFencingEpochSurvivesVerifiedStaleCleanup(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-survives-stale-cleanup")
	first, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	// Simulate process death: intentionally do not release the first lease.
	if firstEpoch != 1 { t.Fatalf("first epoch=%d; want 1", firstEpoch) }
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "test verified former owner stopped"); err != nil { t.Fatal(err) }
	second, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch != 2 { t.Fatalf("second epoch=%d; stale cleanup must not reset epoch 1", secondEpoch) }
	if err := second.Release(); err != nil { t.Fatal(err) }
}

func TestFileMutationBatchRecoveryFencingEpochRejectsCorruptCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "epoch-corrupt-counter")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil { t.Fatal(err) }
	if _, err := store.Acquire(context.Background(), request); err == nil { t.Fatal("Acquire accepted corrupt fencing epoch counter") }
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) { t.Fatalf("failed epoch allocation left lease marker: %v", err) }
}

func TestFileRecoveryLeaseValidatorRejectsReleasedOrReplacedOwner(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-validator-active-owner")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if err := store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch); err != nil {
		t.Fatalf("active owner validation: %v", err)
	}
	if err := store.ValidateActiveRecoveryLease(context.Background(), request, "wrong-token", epoch); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("wrong token validation=%v; want stale epoch", err)
	}
	if err := lease.Release(); err != nil { t.Fatal(err) }
	if err := store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("released owner validation=%v; want stale epoch", err)
	}
}

func TestVerifiedStaleLeaseCleanupRejectsMalformedOrForeignMarker(t *testing.T) {
	for _, marker := range [][]byte{
		[]byte("truncated"),
		[]byte(`{"version":2,"domain":"foreign","operation_id":"other","fingerprint":"other","token":"x","epoch":1}`),
		[]byte(`{"version":2,"domain":"valid","operation_id":"valid","fingerprint":"valid","token":"x","epoch":1} trailing`),
	} {
		t.Run(string(marker), func(t *testing.T) {
			root := t.TempDir()
			store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
			if err != nil { t.Fatal(err) }
			request := newCoordinatorTestRequest(t, "cleanup-reject-invalid-marker")
			path := store.leasePath(request)
			if err := os.WriteFile(path, marker, 0600); err != nil { t.Fatal(err) }
			if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "operator claims owner stopped"); err == nil {
				t.Fatal("cleanup accepted malformed, trailing, or foreign marker")
			}
			got, err := os.ReadFile(path)
			if err != nil { t.Fatalf("marker was removed despite failed validation: %v", err) }
			if string(got) != string(marker) { t.Fatalf("marker changed: got %q want %q", got, marker) }
			if audits, _ := filepath.Glob(filepath.Join(root, "stale-lease-cleanup-*.json")); len(audits) != 0 {
				t.Fatalf("invalid marker produced %d cleanup audit records", len(audits))
			}
		})
	}
}

func TestStaleRecoveryLeaseQuarantineRestoreNeverOverwritesNewOwner(t *testing.T) {
	root := t.TempDir()
	active := filepath.Join(root, "operation.recovery-lock")
	quarantine := filepath.Join(root, ".stale-lease-test.quarantine")
	oldMarker := []byte("old verified marker")
	newMarker := []byte("new owner marker")
	if err := os.WriteFile(quarantine, oldMarker, 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(active, newMarker, 0600); err != nil { t.Fatal(err) }
	if err := restoreStaleRecoveryLeaseQuarantine(quarantine, active); err == nil {
		t.Fatal("restore overwrote an active replacement marker")
	}
	gotActive, err := os.ReadFile(active)
	if err != nil { t.Fatal(err) }
	if string(gotActive) != string(newMarker) { t.Fatalf("active marker changed: %q", gotActive) }
	gotQuarantine, err := os.ReadFile(quarantine)
	if err != nil { t.Fatalf("quarantined marker was lost: %v", err) }
	if string(gotQuarantine) != string(oldMarker) { t.Fatalf("quarantine changed: %q", gotQuarantine) }
}

func TestStaleRecoveryLeaseQuarantineRestoreWhenPathVacant(t *testing.T) {
	root := t.TempDir()
	active := filepath.Join(root, "operation.recovery-lock")
	quarantine := filepath.Join(root, ".stale-lease-test.quarantine")
	marker := []byte("verified marker")
	if err := os.WriteFile(quarantine, marker, 0600); err != nil { t.Fatal(err) }
	if err := restoreStaleRecoveryLeaseQuarantine(quarantine, active); err != nil { t.Fatal(err) }
	got, err := os.ReadFile(active)
	if err != nil { t.Fatal(err) }
	if string(got) != string(marker) { t.Fatalf("restored marker=%q; want %q", got, marker) }
	if _, err := os.Stat(quarantine); !errors.Is(err, os.ErrNotExist) { t.Fatalf("quarantine still exists: %v", err) }
}

func TestFileMutationBatchRecoveryLeaseGateSerializesTransitions(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-gate-serializes")
	path := store.leasePath(request)
	releaseGate, err := acquireFileHostArgumentTransactionRecoveryGate(path)
	if err != nil { t.Fatal(err) }
	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire while transition gate held=%v; want recovery-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "verified"); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("cleanup while transition gate held=%v; want recovery-owned", err)
	}
	if err := releaseGate(); err != nil { t.Fatal(err) }
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("Acquire after gate release: %v", err) }
	if err := lease.Release(); err != nil { t.Fatal(err) }
}

func TestFileMutationBatchRecoveryLeaseGateCrashFailsClosedAcrossProcesses(t *testing.T) {
	if root := os.Getenv("GOVBA_BATCH_RECOVERY_GATE_CRASH_ROOT"); root != "" {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { os.Exit(2) }
		request := newCoordinatorTestRequest(t, "lease-gate-crash")
		if _, err := acquireFileHostArgumentTransactionRecoveryGate(store.leasePath(request)); err != nil { os.Exit(3) }
		os.Exit(73) // Deliberately bypass the gate release closure.
	}
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "lease-gate-crash")
	cmd := exec.Command(os.Args[0], "-test.run=^TestFileMutationBatchRecoveryLeaseGateCrashFailsClosedAcrossProcesses$")
	cmd.Env = append(os.Environ(), "GOVBA_BATCH_RECOVERY_GATE_CRASH_ROOT="+root)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 73 { t.Fatalf("gate crash helper error=%v; want exit 73", runErr) }
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	if _, err := store.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Acquire with abandoned gate=%v; want recovery-owned", err)
	}
	gatePath := store.leasePath(request) + ".gate"
	ownerData, err := os.ReadFile(filepath.Join(gatePath, "owner.json"))
	if err != nil { t.Fatalf("read abandoned gate owner metadata: %v", err) }
	var owner hostArgumentTransactionRecoveryGateOwner
	if err := json.Unmarshal(ownerData, &owner); err != nil { t.Fatalf("decode abandoned gate owner: %v", err) }
	if owner.Version != 1 || owner.PID <= 0 || owner.Token == "" || owner.CreatedAt == "" {
		t.Fatalf("incomplete abandoned gate owner metadata: %+v", owner)
	}
	if err := os.Remove(filepath.Join(gatePath, "owner.json")); err != nil { t.Fatalf("operator-verified owner metadata cleanup: %v", err) }
	if err := os.Remove(gatePath); err != nil { t.Fatalf("operator-verified gate cleanup: %v", err) }
	if err := syncWALSnapshotDirectory(root); err != nil { t.Fatal(err) }
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("Acquire after verified gate cleanup: %v", err) }
	if err := lease.Release(); err != nil { t.Fatal(err) }
}

func TestFileMutationBatchRecoveryLeaseReleaseCanRetryAfterGateContention(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-release-retry")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	releaseGate, err := acquireFileHostArgumentTransactionRecoveryGate(store.leasePath(request))
	if err != nil { t.Fatal(err) }
	if err := lease.Release(); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("Release during gate contention=%v; want recovery-owned", err)
	}
	if err := releaseGate(); err != nil { t.Fatal(err) }
	if err := lease.Release(); err != nil { t.Fatalf("Release retry: %v", err) }
	reacquired, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("Acquire after retried release: %v", err) }
	if err := reacquired.Release(); err != nil { t.Fatal(err) }
}

func TestRecoveryGateReleaseRefusesChangedOwnerMetadata(t *testing.T) {
	root := t.TempDir()
	leasePath := filepath.Join(root, "operation.recovery-lock")
	releaseGate, err := acquireFileHostArgumentTransactionRecoveryGate(leasePath)
	if err != nil { t.Fatal(err) }
	gatePath := leasePath + ".gate"
	ownerPath := filepath.Join(gatePath, "owner.json")
	if err := os.WriteFile(ownerPath, []byte("{\"version\":1,\"token\":\"foreign\"}"), 0600); err != nil { t.Fatal(err) }
	if err := releaseGate(); err == nil {
		t.Fatal("gate release accepted changed owner metadata")
	}
	if _, err := os.Stat(gatePath); err != nil {
		t.Fatalf("gate was removed despite owner mismatch: %v", err)
	}
	if err := os.Remove(ownerPath); err != nil { t.Fatal(err) }
	if err := os.Remove(gatePath); err != nil { t.Fatal(err) }
}

func TestRecoveryGateConcurrentAcquisitionHasSingleWinner(t *testing.T) {
	leasePath := filepath.Join(t.TempDir(), "operation.recovery-lock")
	const contenders = 32
	start := make(chan struct{})
	results := make(chan func() error, contenders)
	errorsSeen := make(chan error, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			release, err := acquireFileHostArgumentTransactionRecoveryGate(leasePath)
			if err != nil { errorsSeen <- err; return }
			results <- release
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errorsSeen)
	winners := 0
	for release := range results {
		winners++
		if err := release(); err != nil { t.Errorf("release winning gate: %v", err) }
	}
	if winners != 1 { t.Fatalf("gate winners=%d; want exactly one", winners) }
	for err := range errorsSeen {
		if !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
			t.Errorf("losing contender error=%v; want recovery-owned", err)
		}
	}
}

func TestRecoveryGateAcquisitionFailsClosedOnAbandonedRetiredGate(t *testing.T) {
	root := t.TempDir()
	leasePath := filepath.Join(root, "operation.recovery-lock")
	tombstone := leasePath + ".gate.released-interrupted"
	if err := os.Mkdir(tombstone, 0700); err != nil { t.Fatal(err) }
	owner := []byte(`{"version":1,"pid":123,"hostname":"old-host","token":"old-token","created_at":"2026-12-10T00:00:00Z"}`)
	if err := os.WriteFile(filepath.Join(tombstone, "owner.json"), owner, 0600); err != nil { t.Fatal(err) }
	if _, err := acquireFileHostArgumentTransactionRecoveryGate(leasePath); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("acquire with abandoned retired gate=%v; want recovery-owned", err)
	}
	if _, err := os.Stat(tombstone); err != nil {
		t.Fatalf("abandoned retired gate was modified: %v", err)
	}
	if _, err := os.Stat(leasePath + ".gate"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed acquisition left a new active gate: %v", err)
	}
}

func TestRecoveryGateAcquisitionFailsClosedOnEmptyInterruptedGate(t *testing.T) {
	root := t.TempDir()
	leasePath := filepath.Join(root, "operation.recovery-lock")
	gatePath := leasePath + ".gate"
	if err := os.Mkdir(gatePath, 0700); err != nil { t.Fatal(err) }
	// Models a crash after owner.json was removed but before the gate
	// directory itself was removed.
	if _, err := acquireFileHostArgumentTransactionRecoveryGate(leasePath); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("acquire with empty interrupted gate=%v; want recovery-owned", err)
	}
	if _, err := os.Stat(gatePath); err != nil {
		t.Fatalf("empty interrupted gate was removed: %v", err)
	}
}



func TestRecoveryTransitionGateReleaseCanRetryAfterOwnerValidationFailure(t *testing.T) {
	leasePath := filepath.Join(t.TempDir(), "operation.recovery-lock")
	release, err := acquireFileHostArgumentTransactionRecoveryGate(leasePath)
	if err != nil {
		t.Fatal(err)
	}
	gatePath := leasePath + ".gate"
	ownerPath := filepath.Join(gatePath, "owner.json")
	original, err := os.ReadFile(ownerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ownerPath, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := release(); err == nil {
		t.Fatal("release with changed owner metadata unexpectedly succeeded")
	}
	if _, err := os.Stat(gatePath); err != nil {
		t.Fatalf("failed release removed the active gate: %v", err)
	}
	if err := os.WriteFile(ownerPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatalf("release retry after restoring verified owner metadata: %v", err)
	}
	if _, err := os.Stat(gatePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("gate remains after successful retry: stat err=%v", err)
	}
}


func TestFileMutationBatchRecoveryRejectsZeroPersistedFencingEpoch(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-zero-counter")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	if err := os.WriteFile(path, make([]byte, 8), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch accepted a persisted zero counter")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a persisted zero counter")
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("zero-counter rejection left a lease marker: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 8 {
		t.Fatalf("corrupt counter changed length: %d", len(data))
	}
	for i, value := range data {
		if value != 0 {
			t.Fatalf("rejected counter was modified at byte %d: %v", i, data)
		}
	}
}


func TestFileMutationBatchRecoveryFencingEpochExhaustionFailsClosed(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-counter-exhausted")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	maxUint64 := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	if err := os.WriteFile(path, maxUint64, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire wrapped an exhausted fencing epoch counter")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(maxUint64) {
		t.Fatalf("exhausted fencing counter changed: %v", data)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("epoch exhaustion left a lease marker: %v", err)
	}
}
