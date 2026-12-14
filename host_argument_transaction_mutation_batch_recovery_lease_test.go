package govba

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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
	activeEpoch, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if activeEpoch != 1 { t.Fatalf("rejected competing Acquire advanced epoch to %d; want 1", activeEpoch) }
	if err := first.Release(); err != nil { t.Fatal(err) }
	second, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("acquire after release: %v", err) }
	firstEpoch, firstEpochOK := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	if !firstEpochOK {
		t.Fatal("first lease does not expose its fencing epoch")
	}
	if got := firstEpoch.FencingEpoch(); got != 1 {
		t.Fatalf("first fencing epoch=%d; want 1", got)
	}
	secondEpoch, secondEpochOK := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	if !secondEpochOK {
		t.Fatal("second lease does not expose its fencing epoch")
	}
	if got := secondEpoch.FencingEpoch(); got != 2 {
		t.Fatalf("second fencing epoch=%d; want 2", got)
	}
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

func TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterGateOpenFailure(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-release-retry")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	gatePath := store.gatePath(request)
	backupPath := gatePath + ".saved"
	if err := os.Rename(gatePath, backupPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(gatePath, 0700); err != nil {
		_ = os.Rename(backupPath, gatePath)
		t.Fatal(err)
	}
	if err := lease.Release(); err == nil {
		t.Fatal("Release succeeded while the operation gate path was a directory")
	}
	if err := os.Remove(gatePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backupPath, gatePath); err != nil {
		t.Fatal(err)
	}

	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after restoring gate: %v", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful retry left recovery lease marker: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("repeated Release after success: %v", err)
	}
}

func TestFileMutationBatchRecoveryLeaseConcurrentReleaseIsIdempotent(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-concurrent-release")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	const callers = 32
	start := make(chan struct{})
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			<-start
			errs <- lease.Release()
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent Release: %v", err)
		}
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("concurrent Release left lease marker: %v", err)
	}
}

func TestMutationBatchRecoveryLeaseReleaseRefusesForeignMarker(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-marker-replaced")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	original, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, []byte("foreign owner"), 0600); err != nil { t.Fatal(err) }
	if err := lease.Release(); err == nil { t.Fatal("Release accepted a replaced marker") }
	if got, err := os.ReadFile(path); err != nil || string(got) != "foreign owner" {
		t.Fatalf("foreign marker changed after rejected Release: data=%q err=%v", got, err)
	}

	// A rejected release must remain retryable if the original owner marker is
	// restored; the failed integrity check must not permanently consume Release.
	if err := os.WriteFile(path, original, 0600); err != nil { t.Fatal(err) }
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after restoring the owned marker: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful retry left recovery lease marker: %v", err)
	}
}

type cancelAfterRecoveryLeasePublicationContext struct {
	context.Context
	markerPath string
	done chan struct{}
	cancelOnce sync.Once
}

func (c *cancelAfterRecoveryLeasePublicationContext) Done() <-chan struct{} {
	return c.done
}

func (c *cancelAfterRecoveryLeasePublicationContext) Err() error {
	if _, err := os.Stat(c.markerPath); err == nil {
		c.cancelOnce.Do(func() { close(c.done) })
		return context.Canceled
	}
	return c.Context.Err()
}

func TestMutationBatchRecoveryLeaseCancellationAfterPublicationReleasesMarker(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-canceled-after-publication")
	ctx := &cancelAfterRecoveryLeasePublicationContext{
		Context: context.Background(),
		markerPath: store.leasePath(request),
		done: make(chan struct{}),
	}
	if _, err := store.Acquire(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire error=%v; want cancellation after marker publication", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled Acquire left published lease marker: %v", err)
	}

	// Publication consumes a fencing epoch even when cancellation immediately
	// releases the marker. A later owner must receive a strictly newer epoch.
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatalf("Acquire after post-publication cancellation: %v", err)
	}
	epochProvider, ok := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	if !ok {
		t.Fatal("lease does not expose fencing epoch")
	}
	if got := epochProvider.FencingEpoch(); got != 2 {
		t.Fatalf("fencing epoch after canceled publication=%d; want 2", got)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release after retry: %v", err)
	}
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
	if len(adapter.leaseTokens) != 1 || adapter.leaseTokens[0] == "" {
		t.Fatalf("Host adapter lease tokens=%v; want one non-empty owner token", adapter.leaseTokens)
	}
	leaseKey := request.DomainIdentity + "\x00" + string(request.OperationID)
	if adapter.acceptedTokens[leaseKey] != adapter.leaseTokens[0] {
		t.Fatalf("Host accepted token=%q; forwarded token=%q", adapter.acceptedTokens[leaseKey], adapter.leaseTokens[0])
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


func TestRemoveVerifiedStaleRecoveryLeaseRejectsMalformedMarkers(t *testing.T) {
	request := newCoordinatorTestRequest(t, "lease-strict-stale-marker")
	valid := `{"version":2,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","pid":123,"hostname":"host","token":"owner-token","epoch":7,"created_at":"2026-12-10T00:00:00Z"}`
	cases := []struct {
		name string
		data string
	}{
		{name: "truncated JSON", data: `{"version":2`},
		{name: "unknown field", data: valid[:len(valid)-1] + `,"unexpected":true}`},
		{name: "trailing JSON value", data: valid + ` {}`},
		{name: "duplicate version", data: strings.Replace(valid, `"version":2`, `"version":1,"version":2`, 1)},
		{name: "duplicate owner token", data: strings.Replace(valid, `"token":"owner-token"`, `"token":"attacker-token","token":"owner-token"`, 1)},
		{name: "trailing garbage", data: valid + ` garbage`},
		{name: "foreign operation", data: `{"version":2,"domain":"other","operation_id":"other","fingerprint":"other","token":"owner-token","epoch":7}`},
		{name: "unsupported version", data: `{"version":99,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","token":"owner-token","epoch":7}`},
		{name: "missing owner token", data: `{"version":2,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","epoch":7}`},
		{name: "zero v2 epoch", data: `{"version":2,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","token":"owner-token","epoch":0}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
			if err != nil { t.Fatal(err) }
			path := store.leasePath(request)
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil { t.Fatal(err) }
			if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "operator verified former owner stopped"); err == nil {
				t.Fatal("stale cleanup accepted an invalid or mismatched marker")
			}
			got, err := os.ReadFile(path)
			if err != nil { t.Fatalf("rejected marker was removed: %v", err) }
			if string(got) != tc.data { t.Fatalf("marker changed during rejected cleanup: got %q want %q", got, tc.data) }
		})
	}
}

func TestRemoveVerifiedStaleRecoveryLeaseAcceptsStrictlyValidMarker(t *testing.T) {
	request := newCoordinatorTestRequest(t, "lease-strict-valid-marker")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	marker := `{"version":2,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","pid":123,"hostname":"former-owner","token":"former-owner-token","epoch":7,"created_at":"2026-12-10T00:00:00Z"}`
	if err := os.WriteFile(path, []byte(marker), 0600); err != nil { t.Fatal(err) }
	// The marker represents a former owner whose termination was verified
	// out-of-band; do not acquire a live lease in this cleanup test.
	syncCalls := 0
	store.syncDir = func(dir string) error {
		syncCalls++
		if syncCalls == 1 { return errors.New("injected stale cleanup directory sync failure") }
		return syncWALSnapshotDirectory(dir)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "supervisor confirmed former owner stopped"); err == nil || !strings.Contains(err.Error(), "injected stale cleanup directory sync failure") {
		t.Fatalf("first stale cleanup error=%v; want injected directory sync failure", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) { t.Fatalf("marker should be unlinked before sync failure: %v", err) }
	// Retry must sync the parent directory even though the marker is absent.
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "supervisor confirmed former owner stopped"); err != nil {
		t.Fatalf("stale cleanup retry: %v", err)
	}
	if syncCalls != 2 { t.Fatalf("directory sync calls=%d; want 2", syncCalls) }
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "supervisor confirmed former owner stopped"); err != nil {
		t.Fatalf("idempotent stale cleanup: %v", err)
	}
	if syncCalls != 3 { t.Fatalf("idempotent cleanup should re-confirm directory durability; sync calls=%d, want 3", syncCalls) }
}


func TestFileRecoveryLeaseValidatorRejectsDuplicateMarkerFields(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-validator-duplicate-fields")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	path := store.leasePath(request)
	data, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	duplicated := strings.Replace(string(data), `"epoch":1`, `"epoch":0,"epoch":1`, 1)
	if duplicated == string(data) { t.Fatal("test fixture did not find epoch field") }
	if err := os.WriteFile(path, []byte(duplicated), 0600); err != nil { t.Fatal(err) }
	if err := store.ValidateActiveRecoveryLease(context.Background(), request,
		lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken(),
		lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("validator accepted duplicate epoch field: %v", err)
	}
}


func TestFileMutationBatchRecoveryLeasePublishesCompleteMarkerAndReapsOrphanTemps(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-atomic-marker-publication")
	prefix := ".recovery-lease-" + store.operationKey(request) + "-"
	orphan := filepath.Join(root, prefix+"orphan.tmp")
	unrelated := filepath.Join(root, ".recovery-lease-unrelated-orphan.tmp")
	if err := os.WriteFile(orphan, []byte("incomplete pre-publication data"), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(unrelated, []byte("belongs to another operation"), 0600); err != nil { t.Fatal(err) }

	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	defer lease.Release()
	if _, err := os.Lstat(orphan); !errors.Is(err, os.ErrNotExist) { t.Fatalf("orphan temp remains: %v", err) }
	if got, err := os.ReadFile(unrelated); err != nil || string(got) != "belongs to another operation" {
		t.Fatalf("unrelated temp changed: %q err=%v", got, err)
	}
	marker, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(store.leasePath(request))
	if err != nil { t.Fatal(err) }
	record, err := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(marker)
	if err != nil { t.Fatalf("published marker is incomplete: %v", err) }
	if record.Domain != request.DomainIdentity || record.OperationID != string(request.OperationID) ||
		record.Fingerprint != request.Fingerprint || record.Token == "" || record.Epoch != lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch() {
		t.Fatalf("published marker identity/epoch mismatch: %+v", record)
	}
	leftovers, err := filepath.Glob(filepath.Join(root, prefix+"*.tmp"))
	if err != nil { t.Fatal(err) }
	if len(leftovers) != 0 { t.Fatalf("successful Acquire left temp files: %v", leftovers) }
}


// observedDoneContext exposes when Acquire has reached its cancellable wait
// for the operation gate. It lets the test cancel after queueing rather than
// merely passing an already-canceled context.
type observedDoneContext struct {
	context.Context
	done chan struct{}
	entered chan struct{}
	once sync.Once
}

func (c *observedDoneContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered) })
	return c.done
}

func TestMutationBatchRecoveryLeaseCancellationWhileWaitingForGateDoesNotLeakWaiter(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-cancel-while-waiting")
	owner, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	ctx := &observedDoneContext{
		Context: context.Background(),
		done: make(chan struct{}),
		entered: make(chan struct{}),
	}
	result := make(chan error, 1)
	go func() {
		_, acquireErr := store.Acquire(ctx, request)
		result <- acquireErr
	}()

	<-ctx.entered
	close(ctx.done)
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("queued Acquire error=%v; want context.Canceled", err)
	}
	if err := owner.Release(); err != nil {
		t.Fatalf("release original owner: %v", err)
	}

	// A canceled waiter must drop its local gate reference and semaphore
	// participation so a later caller can acquire and release normally.
	next, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatalf("Acquire after canceled waiter: %v", err)
	}
	if err := next.Release(); err != nil {
		t.Fatalf("Release after canceled waiter: %v", err)
	}
}


func TestFileMutationBatchRecoveryFencingEpochRejectsExhaustedCounter(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-exhausted-counter")
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	maxEpoch := make([]byte, 8)
	binary.BigEndian.PutUint64(maxEpoch, ^uint64(0))
	if err := os.WriteFile(path, maxEpoch, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Acquire(context.Background(), request); err == nil || !strings.Contains(err.Error(), "epoch exhausted") {
		t.Fatalf("Acquire error=%v; want explicit fencing epoch exhaustion", err)
	}
	persisted, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read exhausted epoch after rejected acquisition: %v", err)
	}
	if string(persisted) != string(maxEpoch) {
		t.Fatalf("exhausted fencing epoch was modified: got %x want %x", persisted, maxEpoch)
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("epoch exhaustion published a lease marker: %v", err)
	}
}


func TestPublishReceiptWithActiveRecoveryLeaseRejectsReleasedOwner(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-rejects-released-owner")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		published = true
		return nil
	})
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("PublishReceiptWithActiveRecoveryLease error=%v; want stale epoch", err)
	}
	if published {
		t.Fatal("receipt publisher ran for a released recovery lease")
	}
}

func TestPublishReceiptWithActiveRecoveryLeasePublishesForCurrentOwner(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-current-owner")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		published = true
		return nil
	})
	if err != nil {
		t.Fatalf("PublishReceiptWithActiveRecoveryLease: %v", err)
	}
	if !published {
		t.Fatal("receipt publisher was not called for the active owner")
	}
}


func TestPublishReceiptWithActiveRecoveryLeaseSerializesConcurrentPublishers(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publish-serialization")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	firstCallbackEntered := make(chan struct{})
	allowFirstCallbackReturn := make(chan struct{})
	firstResult := make(chan error, 1)
	go func() {
		firstResult <- store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
			close(firstCallbackEntered)
			<-allowFirstCallbackReturn
			return nil
		})
	}()
	select {
	case <-firstCallbackEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("first receipt publisher did not enter")
	}

	secondContext := &observedDoneContext{Context: context.Background(), done: make(chan struct{}), entered: make(chan struct{})}
	secondCallbackEntered := make(chan struct{})
	secondResult := make(chan error, 1)
	go func() {
		secondResult <- store.PublishReceiptWithActiveRecoveryLease(secondContext, request, token, epoch, func() error {
			close(secondCallbackEntered)
			return nil
		})
	}()
	select {
	case <-secondContext.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("second publisher did not reach the recovery gate")
	}
	select {
	case <-secondCallbackEntered:
		t.Fatal("second receipt publisher ran while the first publisher held the recovery gate")
	default:
	}

	close(allowFirstCallbackReturn)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first receipt publication: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first receipt publication did not finish")
	}
	select {
	case err := <-secondResult:
		if err != nil {
			t.Fatalf("second receipt publication: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second receipt publication did not finish after the first released the gate")
	}
	select {
	case <-secondCallbackEntered:
	default:
		t.Fatal("second receipt publisher never ran")
	}
}


func TestRecoveryLeaseReleaseWaitsForInFlightReceiptPublication(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "release-waits-for-receipt-publication")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	callbackEntered := make(chan struct{})
	allowCallbackReturn := make(chan struct{})
	publishResult := make(chan error, 1)
	go func() {
		publishResult <- store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
			close(callbackEntered)
			<-allowCallbackReturn
			return nil
		})
	}()
	select {
	case <-callbackEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("receipt publisher did not enter")
	}

	releaseResult := make(chan error, 1)
	releaseStarted := make(chan struct{})
	go func() {
		close(releaseStarted)
		releaseResult <- lease.Release()
	}()
	<-releaseStarted
	select {
	case err := <-releaseResult:
		t.Fatalf("lease release completed while receipt callback was still running: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(allowCallbackReturn)
	select {
	case err := <-publishResult:
		if err != nil {
			t.Fatalf("receipt publication: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("receipt publication did not finish")
	}
	select {
	case err := <-releaseResult:
		if err != nil {
			t.Fatalf("lease release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("lease release did not finish after receipt publication")
	}

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		published = true
		return nil
	})
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("publication after release error=%v; want stale epoch", err)
	}
	if published {
		t.Fatal("receipt publisher ran after lease release")
	}
}


func TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "stale-cleanup-waits-for-receipt-publication")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	callbackEntered := make(chan struct{})
	allowCallbackReturn := make(chan struct{})
	publishResult := make(chan error, 1)
	go func() {
		publishResult <- store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
			close(callbackEntered)
			<-allowCallbackReturn
			return nil
		})
	}()
	select {
	case <-callbackEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("receipt publisher did not enter")
	}

	cleanupResult := make(chan error, 1)
	cleanupStarted := make(chan struct{})
	go func() {
		close(cleanupStarted)
		cleanupResult <- RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "supervisor-confirmed-owner-stopped")
	}()
	<-cleanupStarted
	select {
	case err := <-cleanupResult:
		t.Fatalf("verified cleanup completed while receipt callback was still running: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(allowCallbackReturn)
	select {
	case err := <-publishResult:
		if err != nil {
			t.Fatalf("receipt publication: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("receipt publication did not finish")
	}
	select {
	case err := <-cleanupResult:
		if err != nil {
			t.Fatalf("verified stale cleanup: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("verified stale cleanup did not finish after receipt publication")
	}

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		published = true
		return nil
	})
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("publication after stale cleanup error=%v; want stale epoch", err)
	}
	if published {
		t.Fatal("receipt publisher ran after verified stale cleanup")
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("release after verified cleanup: %v", err)
	}
}


func TestFileMutationBatchRecoveryLeaseReleaseRetriesDirectorySyncFailure(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-release-directory-sync-retry")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }

	calls := 0
	store.syncDir = func(path string) error {
		calls++
		if calls == 1 { return errors.New("injected directory sync failure") }
		return syncWALSnapshotDirectory(path)
	}
	if err := lease.Release(); err == nil || !strings.Contains(err.Error(), "injected directory sync failure") {
		t.Fatalf("first Release error=%v; want injected sync failure", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker should be unlinked before sync failure: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry should sync already-absent marker: %v", err)
	}
	if calls != 2 { t.Fatalf("directory sync calls=%d; want 2", calls) }
	if err := lease.Release(); err != nil { t.Fatalf("Release after durable retry: %v", err) }
	if calls != 2 { t.Fatalf("released lease performed unexpected sync: calls=%d", calls) }
}

func TestFileRecoveryLeaseStoreDirectorySyncCapability(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	if got, want := store.DirectorySyncSupported(), walSnapshotDirectorySyncSupported(); got != want {
		t.Fatalf("DirectorySyncSupported()=%v, platform capability=%v", got, want)
	}
	var nilStore *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore
	if nilStore.DirectorySyncSupported() { t.Fatal("nil store must not report directory sync support") }
}


func TestRecoveryLeaseOrphanTempCleanupRetriesDirectorySyncAfterUnlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "orphan-cleanup-directory-sync-retry")
	orphan := filepath.Join(root, ".recovery-lease-"+store.operationKey(request)+"-orphan.tmp")
	if err := os.WriteFile(orphan, []byte("abandoned temp"), 0600); err != nil {
		t.Fatal(err)
	}

	calls := 0
	store.syncDir = func(dir string) error {
		calls++
		if calls == 1 {
			return errors.New("injected orphan cleanup directory sync failure")
		}
		return syncWALSnapshotDirectory(dir)
	}
	if err := store.cleanupOrphanRecoveryLeaseTemps(request); err == nil ||
		!strings.Contains(err.Error(), "injected orphan cleanup directory sync failure") {
		t.Fatalf("first cleanup error=%v; want injected directory sync failure", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan temp should be unlinked before sync failure: %v", err)
	}

	// The second pass finds no temp to remove, but must still sync the parent
	// directory to make the first pass's unlink durable.
	if err := store.cleanupOrphanRecoveryLeaseTemps(request); err != nil {
		t.Fatalf("cleanup retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("directory sync calls=%d; want 2", calls)
	}
}


func TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-acquire-directory-sync-boundary")

	calls := 0
	store.syncDir = func(dir string) error {
		calls++
		if calls == 2 {
			return errors.New("injected lease publication directory sync failure")
		}
		return syncWALSnapshotDirectory(dir)
	}
	lease, err := store.Acquire(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "injected lease publication directory sync failure") {
		t.Fatalf("Acquire error=%v; want injected publication sync failure", err)
	}
	if lease != nil {
		t.Fatal("Acquire returned a lease after publication durability failed")
	}
	if calls != 2 {
		t.Fatalf("directory sync calls=%d; want cleanup and publication sync", calls)
	}
	if _, err := os.Stat(store.leasePath(request)); err != nil {
		t.Fatalf("published marker must remain after ambiguous sync failure: %v", err)
	}

	// A caller must explicitly verify the interrupted owner before reclaiming
	// the marker left by the ambiguous publication result.
	store.syncDir = syncWALSnapshotDirectory
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		store, request, "test supervisor confirmed interrupted acquisition stopped",
	); err != nil {
		t.Fatalf("verified cleanup after ambiguous publication: %v", err)
	}
}


func TestRecoveryLeaseEpochSyncFailureConsumesEpochWithoutPublishingLease(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-sync-failure-no-reuse")

	calls := 0
	store.syncDir = func(dir string) error {
		calls++
		if calls == 2 {
			return errors.New("injected fencing epoch directory sync failure")
		}
		return syncWALSnapshotDirectory(dir)
	}
	if lease, err := store.Acquire(context.Background(), request); err == nil || lease != nil ||
		!strings.Contains(err.Error(), "injected fencing epoch directory sync failure") {
		t.Fatalf("Acquire=(%v,%v); want epoch durability failure and no lease", lease, err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("epoch sync failure published an ownership marker: %v", err)
	}
	epoch, err := store.CurrentFencingEpoch(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if epoch != 1 {
		t.Fatalf("persisted epoch after ambiguous sync=%d; want consumed epoch 1", epoch)
	}

	// The next successful acquisition must advance from the observed high-water
	// mark. It must not reuse the epoch whose directory sync result was ambiguous.
	store.syncDir = syncWALSnapshotDirectory
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatalf("Acquire after epoch sync failure: %v", err)
	}
	defer lease.Release()
	provider, ok := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	if !ok {
		t.Fatal("lease does not expose fencing epoch")
	}
	if got := provider.FencingEpoch(); got != 2 {
		t.Fatalf("recovered acquisition epoch=%d; want 2 (no reuse)", got)
	}
}


func TestRecoveryLeaseCleanupRemovesOnlyOperationEpochTemps(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "epoch-temp-operation-scope")
	other := newCoordinatorTestRequest(t, "epoch-temp-other-operation")
	orphan := filepath.Join(root, ".recovery-epoch-"+store.operationKey(request)+"-abandoned.tmp")
	unrelated := filepath.Join(root, ".recovery-epoch-"+store.operationKey(other)+"-active.tmp")
	if err := os.WriteFile(orphan, []byte("incomplete epoch"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, []byte("other operation"), 0600); err != nil {
		t.Fatal(err)
	}
	syncCalls := 0
	store.syncDir = func(dir string) error {
		syncCalls++
		return syncWALSnapshotDirectory(dir)
	}
	if err := store.cleanupOrphanRecoveryLeaseTemps(request); err != nil {
		t.Fatalf("cleanup operation epoch temp: %v", err)
	}
	if _, err := os.Lstat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("operation's orphan epoch temp remains: %v", err)
	}
	if _, err := os.Lstat(unrelated); err != nil {
		t.Fatalf("cleanup touched another operation's epoch temp: %v", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls=%d; want 1", syncCalls)
	}
}


func TestFileRecoveryLeaseValidatorRejectsMarkerBehindFencingHighWater(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-validator-high-water")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	defer lease.Release()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if epoch == ^uint64(0) { t.Fatal("unexpected exhausted epoch") }
	advanced := make([]byte, 8)
	binary.BigEndian.PutUint64(advanced, epoch+1)
	epochPath := hostArgumentTransactionMutationBatchRecoveryEpochPath(store.root, request)
	if err := os.WriteFile(epochPath, advanced, 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("validator accepted marker epoch %d behind durable high-water %d: %v", epoch, epoch+1, err)
	}
}


func TestPublishReceiptWithActiveRecoveryLeaseRejectsMarkerBehindFencingHighWater(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "receipt-high-water-mismatch")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	defer lease.Release()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	advanced := make([]byte, 8)
	binary.BigEndian.PutUint64(advanced, epoch+1)
	if err := os.WriteFile(hostArgumentTransactionMutationBatchRecoveryEpochPath(store.root, request), advanced, 0600); err != nil {
		t.Fatal(err)
	}
	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		published = true
		return nil
	})
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("receipt publication error=%v; want stale epoch", err)
	}
	if published {
		t.Fatal("receipt publisher ran for an owner behind the durable fencing high-water")
	}
}


func TestRecoveryEpochRejectsNonRegularCounterPath(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
		if err != nil { t.Fatal(err) }
		request := newCoordinatorTestRequest(t, "epoch-non-regular-read")
		if err := os.Mkdir(hostArgumentTransactionMutationBatchRecoveryEpochPath(store.root, request), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
			t.Fatal("CurrentFencingEpoch accepted a directory as its counter file")
		}
	})
	t.Run("acquire", func(t *testing.T) {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
		if err != nil { t.Fatal(err) }
		request := newCoordinatorTestRequest(t, "epoch-non-regular-acquire")
		if err := os.Mkdir(hostArgumentTransactionMutationBatchRecoveryEpochPath(store.root, request), 0700); err != nil {
			t.Fatal(err)
		}
		lease, err := store.Acquire(context.Background(), request)
		if err == nil {
			if lease != nil { _ = lease.Release() }
			t.Fatal("Acquire accepted a directory as its epoch counter file")
		}
		if lease != nil { t.Fatal("Acquire returned a lease after rejecting its epoch counter") }
	})
}


func TestRecoveryEpochReaderBoundsCounterFileSize(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "oversized.recovery-epoch")
	if err := os.WriteFile(path, make([]byte, 1024*1024), 0600); err != nil { t.Fatal(err) }
	data, err := readRecoveryEpochFile(path)
	if err != nil { t.Fatal(err) }
	if len(data) != 9 {
		t.Fatalf("reader returned %d bytes; want bounded 9-byte probe", len(data))
	}
	if len(data) == 8 {
		t.Fatal("oversized counter was indistinguishable from a valid epoch")
	}
}


func TestRecoveryEpochReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	link := filepath.Join(root, "counter")
	if err := os.WriteFile(target, make([]byte, 8), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation unavailable on this platform: %v", err)
	}
	if _, err := readRecoveryEpochFile(link); err == nil {
		t.Fatal("recovery epoch reader followed a symbolic link")
	}
}

func TestRecoveryEpochReaderRejectsTruncatedCounter(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "truncated.recovery-epoch")
	if err := os.WriteFile(path, make([]byte, 7), 0600); err != nil { t.Fatal(err) }
	data, err := readRecoveryEpochFile(path)
	if err != nil { t.Fatal(err) }
	if len(data) == 8 {
		t.Fatal("truncated counter was accepted as a complete epoch")
	}
	if len(data) != 7 {
		t.Fatalf("reader returned %d bytes; want 7", len(data))
	}
}


func TestFileMutationBatchRecoveryLeaseDurabilityCapabilities(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(t.TempDir(), "leases"))
	if err != nil {
		t.Fatal(err)
	}
	got := store.DurabilityCapabilities()
	if !got.AtomicNoReplacePublication {
		t.Fatal("atomic no-replace publication capability must be reported")
	}
	if !got.FileContentSync {
		t.Fatal("lease marker and epoch file-content sync capability must be reported")
	}
	if got.DirectoryEntrySync != store.DirectorySyncSupported() {
		t.Fatalf("directory-entry sync capability=%v; DirectorySyncSupported=%v", got.DirectoryEntrySync, store.DirectorySyncSupported())
	}
	var nilStore *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore
	if got := nilStore.DurabilityCapabilities(); got != (HostArgumentTransactionMutationBatchRecoveryLeaseDurability{}) {
		t.Fatalf("nil store capabilities=%+v; want zero capabilities", got)
	}
	unopened := &FileHostArgumentTransactionMutationBatchRecoveryLeaseStore{}
	if got := unopened.DurabilityCapabilities(); got != (HostArgumentTransactionMutationBatchRecoveryLeaseDurability{}) {
		t.Fatalf("unopened store capabilities=%+v; want zero capabilities", got)
	}
}


func TestRecoveryLeaseCurrentEpochRejectsRemovedBackingDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "leases")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-epoch-directory-removed")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if err := lease.Release(); err != nil { t.Fatal(err) }
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	epoch, err := store.CurrentFencingEpoch(context.Background(), request)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("CurrentFencingEpoch after directory removal=(%d,%v); want wrapped os.ErrNotExist", epoch, err)
	}
}

func TestRecoveryLeaseCurrentEpochRejectsBackingPathReplacedByFile(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-epoch-directory-replaced")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if err := lease.Release(); err != nil { t.Fatal(err) }
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	if err := os.WriteFile(root, []byte("replacement sentinel"), 0600); err != nil { t.Fatal(err) }
	epoch, err := store.CurrentFencingEpoch(context.Background(), request)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("CurrentFencingEpoch after path replacement=(%d,%v); want explicit structural failure", epoch, err)
	}
	data, err := os.ReadFile(root)
	if err != nil || string(data) != "replacement sentinel" {
		t.Fatalf("replacement file changed: data=%q err=%v", data, err)
	}
}


func TestRecoveryLeaseLifecycleRejectsUnavailableBackingRoot(t *testing.T) {
	t.Run("acquire-after-removal", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "leases")
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { t.Fatal(err) }
		request := newCoordinatorTestRequest(t, "lease-acquire-root-removed")
		if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
		lease, err := store.Acquire(context.Background(), request)
		if err == nil || lease != nil || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Acquire=(%v,%v); want missing-root error and no lease", lease, err)
		}
		if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Acquire recreated removed root: %v", err)
		}
	})
	t.Run("validate-after-removal", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "leases")
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { t.Fatal(err) }
		request := newCoordinatorTestRequest(t, "lease-validate-root-removed")
		lease, err := store.Acquire(context.Background(), request)
		if err != nil { t.Fatal(err) }
		token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
		epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
		if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
		err = store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch)
		if err == nil || !errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
			t.Fatalf("ValidateActiveRecoveryLease error=%v; want explicit missing-store error, not stale-owner classification", err)
		}
	})
	t.Run("release-after-replacement", func(t *testing.T) {
		parent := t.TempDir()
		root := filepath.Join(parent, "leases")
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { t.Fatal(err) }
		request := newCoordinatorTestRequest(t, "lease-release-root-replaced")
		lease, err := store.Acquire(context.Background(), request)
		if err != nil { t.Fatal(err) }
		if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
		if err := os.WriteFile(root, []byte("replacement sentinel"), 0600); err != nil { t.Fatal(err) }
		if err := lease.Release(); err == nil {
			t.Fatal("Release succeeded after backing root was replaced by a regular file")
		}
		data, err := os.ReadFile(root)
		if err != nil || string(data) != "replacement sentinel" {
			t.Fatalf("Release changed replacement path: data=%q err=%v", data, err)
		}
	})
	t.Run("stale-cleanup-after-replacement", func(t *testing.T) {
		parent := t.TempDir()
		root := filepath.Join(parent, "leases")
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { t.Fatal(err) }
		request := newCoordinatorTestRequest(t, "lease-cleanup-root-replaced")
		lease, err := store.Acquire(context.Background(), request)
		if err != nil { t.Fatal(err) }
		if err := lease.Release(); err != nil { t.Fatal(err) }
		if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
		if err := os.WriteFile(root, []byte("replacement sentinel"), 0600); err != nil { t.Fatal(err) }
		err = RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "supervisor-confirmed-owner-stopped")
		if err == nil {
			t.Fatal("stale cleanup succeeded after backing root was replaced by a regular file")
		}
		data, err := os.ReadFile(root)
		if err != nil || string(data) != "replacement sentinel" {
			t.Fatalf("stale cleanup changed replacement path: data=%q err=%v", data, err)
		}
	})
}


func TestRecoveryLeaseStoreRejectsBackingDirectoryReplacedByDirectory(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-root-directory-replaced")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	const sentinel = "replacement directory must remain untouched"
	if err := os.WriteFile(filepath.Join(root, "sentinel"), []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.CurrentFencingEpoch(context.Background(), request); err == nil {
		t.Fatal("CurrentFencingEpoch accepted a replacement directory")
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a replacement directory")
	}
	if err := store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch); err == nil {
		t.Fatal("ValidateActiveRecoveryLease accepted a replacement directory")
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "supervisor-confirmed-owner-stopped"); err == nil {
		t.Fatal("verified stale cleanup accepted a replacement directory")
	}
	if err := lease.Release(); err == nil {
		t.Fatal("Release accepted a replacement directory")
	}

	got, err := os.ReadFile(filepath.Join(root, "sentinel"))
	if err != nil || string(got) != sentinel {
		t.Fatalf("replacement directory was modified: data=%q err=%v", got, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "sentinel" {
		t.Fatalf("replacement directory entries=%v; want only sentinel", entries)
	}
}

func TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-marker-disappeared-before-release")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	path := store.leasePath(request)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("Release after unexpected marker removal = %v; want stale-epoch error", err)
	}

	// A failed integrity check must not consume this lease's Release attempt.
	// Restoring the exact owner marker allows a safe retry.
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after restoring the owner marker: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful Release left lease marker: %v", err)
	}
}



func TestFileMutationBatchRecoveryLeaseReleaseFailsClosedAcrossRootReplacementAndRetriesAfterRestore(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	originalRoot := filepath.Join(parent, "leases-original")
	replacementRoot := filepath.Join(parent, "leases-replacement")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-root-replacement-release")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an administrator or external actor renaming the configured
	// directory and placing a different directory at the original pathname.
	// Release must fail closed instead of deleting an identically named marker
	// from the replacement directory.
	if err := os.Rename(root, originalRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err == nil {
		t.Fatal("Release succeeded against a replacement recovery root")
	}

	replacementEntries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(replacementEntries) != 0 {
		t.Fatalf("replacement recovery root was modified: %v", replacementEntries)
	}
	if _, err := os.Stat(filepath.Join(originalRoot, filepath.Base(store.leasePath(request)))); err != nil {
		t.Fatalf("original owner marker was not preserved after rejected Release: %v", err)
	}

	// Restore the original directory identity at its configured path. The
	// failed Release must remain retryable and remove only its own marker.
	if err := os.Rename(root, replacementRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(originalRoot, root); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after restoring original root: %v", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful Release retry left owner marker: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("repeated Release after successful retry: %v", err)
	}
}


func TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-release-directory-sync-retry")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected recovery lease release directory sync failure")
	calls := 0
	store.syncDir = func(dir string) error {
		calls++
		if calls == 1 {
			return injected
		}
		return syncWALSnapshotDirectory(dir)
	}

	if err := lease.Release(); !errors.Is(err, injected) {
		t.Fatalf("first Release error=%v; want injected directory sync failure", err)
	}
	if _, err := os.Lstat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker should already be unlinked before directory sync retry: %v", err)
	}

	// The lease remembers that this instance performed the unlink. A retry
	// must sync the directory even though the marker is now absent, rather than
	// treating the missing marker as an ownership violation.
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after directory sync failure: %v", err)
	}
	if calls != 2 {
		t.Fatalf("directory sync calls=%d; want 2", calls)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("repeated Release after successful retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("repeated Release performed unexpected directory sync: calls=%d", calls)
	}
}

func TestRecoveryLeaseAcquirePropagatesGateCloseFailureAndRollsBackLease(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-acquire-gate-close-rollback")
	closeFailure := errors.New("injected acquire gate close failure")
	closeCalls := 0
	store.closeGate = func(file *os.File) error {
		closeCalls++
		if err := file.Close(); err != nil {
			return err
		}
		if closeCalls == 1 {
			return closeFailure
		}
		return nil
	}

	lease, err := store.Acquire(context.Background(), request)
	if !errors.Is(err, closeFailure) {
		t.Fatalf("Acquire error = %v; want injected gate close failure", err)
	}
	if lease != nil {
		t.Fatal("Acquire returned a live lease together with an error")
	}
	if _, statErr := os.Stat(store.leasePath(request)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("Acquire gate-close rollback left an owner marker: %v", statErr)
	}
	if closeCalls != 2 {
		t.Fatalf("gate close calls = %d; want initial close plus rollback close", closeCalls)
	}

	store.closeGate = nil
	lease, err = store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatalf("Acquire after gate-close rollback: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release after gate-close rollback: %v", err)
	}
}

func TestRecoveryLeaseStaleCleanupPropagatesGateCloseFailureAndRetries(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "stale-cleanup-gate-close-retry")
	marker := `{"version":2,"domain":"` + request.DomainIdentity + `","operation_id":"` + string(request.OperationID) + `","fingerprint":"` + request.Fingerprint + `","pid":123,"hostname":"former-owner","token":"former-token","epoch":1,"created_at":"2026-12-11T00:00:00Z"}`
	if err := os.WriteFile(store.leasePath(request), []byte(marker), 0600); err != nil {
		t.Fatal(err)
	}
	closeFailure := errors.New("injected stale cleanup gate close failure")
	closeCalls := 0
	store.closeGate = func(file *os.File) error {
		closeCalls++
		if err := file.Close(); err != nil {
			return err
		}
		if closeCalls == 1 {
			return closeFailure
		}
		return nil
	}

	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "verified former owner stopped"); !errors.Is(err, closeFailure) {
		t.Fatalf("stale cleanup error = %v; want injected gate close failure", err)
	}
	if _, statErr := os.Stat(store.leasePath(request)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("stale cleanup did not remove owner marker: %v", statErr)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(store, request, "verified former owner stopped"); err != nil {
		t.Fatalf("stale cleanup retry after gate close failure: %v", err)
	}
	if closeCalls != 2 {
		t.Fatalf("gate close calls = %d; want 2", closeCalls)
	}
}

func TestRecoveryLeaseGateCloseErrorsPropagateFromValidationAndReceiptPublication(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-gate-close-validation-publish")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	closeFailure := errors.New("injected validation gate close failure")
	closeCalls := 0
	store.closeGate = func(file *os.File) error {
		closeCalls++
		if err := file.Close(); err != nil {
			return err
		}
		if closeCalls == 1 {
			return closeFailure
		}
		return nil
	}

	if err := store.ValidateActiveRecoveryLease(context.Background(), request, token, epoch); !errors.Is(err, closeFailure) {
		t.Fatalf("ValidateActiveRecoveryLease error = %v; want injected close failure", err)
	}

	publishCalls := 0
	if err := store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		publishCalls++
		return nil
	}); err != nil {
		t.Fatalf("receipt publication after one-shot validation close failure: %v", err)
	}
	if publishCalls != 1 {
		t.Fatalf("receipt publish calls = %d; want 1", publishCalls)
	}

	store.closeGate = func(file *os.File) error {
		if err := file.Close(); err != nil {
			return err
		}
		return closeFailure
	}
	if err := store.PublishReceiptWithActiveRecoveryLease(context.Background(), request, token, epoch, func() error {
		publishCalls++
		return nil
	}); !errors.Is(err, closeFailure) {
		t.Fatalf("PublishReceiptWithActiveRecoveryLease error = %v; want injected close failure", err)
	}
	if publishCalls != 2 {
		t.Fatalf("receipt publish calls after close failure = %d; want 2 (publication happened once per invocation)", publishCalls)
	}

	store.closeGate = nil
	if err := lease.Release(); err != nil {
		t.Fatalf("Release after validation/publication close failures: %v", err)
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
