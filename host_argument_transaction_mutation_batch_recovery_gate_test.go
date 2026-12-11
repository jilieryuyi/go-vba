package govba

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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


func TestRecoveryLeaseGateSerializesCompetingProcess(t *testing.T) {
	if root := os.Getenv("GOVBA_RECOVERY_GATE_PROCESS_ROOT"); root != "" {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { os.Exit(2) }
		request := newCoordinatorTestRequest(t, "lease-gate-cross-process")
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(ctx, store.gatePath(request))
		if gate != nil { _ = gate.Close() }
		if errors.Is(err, context.DeadlineExceeded) { os.Exit(0) }
		os.Exit(1)
	}
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-gate-cross-process")
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(context.Background(), store.gatePath(request))
	if err != nil { t.Fatal(err) }
	cmd := exec.Command(os.Args[0], "-test.run=^TestRecoveryLeaseGateSerializesCompetingProcess$")
	cmd.Env = append(os.Environ(), "GOVBA_RECOVERY_GATE_PROCESS_ROOT="+root)
	output, runErr := cmd.CombinedOutput()
	if runErr != nil { _ = gate.Close(); t.Fatalf("competing process did not observe held gate (output %q): %v", output, runErr) }
	if err := gate.Close(); err != nil { t.Fatal(err) }
}


// TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess verifies
// that the production root-relative gate path shares the same cross-process lock
// identity. The child opens the same store independently and must contend on
// the gate entry rather than creating or locking a pathname in a replaced root.
func TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess(t *testing.T) {
	if root := os.Getenv("GOVBA_RECOVERY_GATE_ROOT_PROCESS_ROOT"); root != "" {
		store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
		if err != nil { os.Exit(2) }
		request := newCoordinatorTestRequest(t, "lease-gate-root-relative-cross-process")
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(ctx, store.root, store.rootIdentity, filepath.Base(store.gatePath(request)))
		if gate != nil { _ = gate.Close() }
		if errors.Is(err, context.DeadlineExceeded) { os.Exit(0) }
		os.Exit(1)
	}

	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "lease-gate-root-relative-cross-process")
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(context.Background(), store.root, store.rootIdentity, filepath.Base(store.gatePath(request)))
	if err != nil { t.Fatal(err) }
	cmd := exec.Command(os.Args[0], "-test.run=^TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess$")
	cmd.Env = append(os.Environ(), "GOVBA_RECOVERY_GATE_ROOT_PROCESS_ROOT="+root)
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		_ = gate.Close()
		t.Fatalf("competing process did not observe root-relative gate (output %q): %v", output, runErr)
	}
	if err := gate.Close(); err != nil { t.Fatal(err) }
}

func TestRecoveryLeaseGateClosePropagatesNativeCloseFailure(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "recovery-gate-close-*")
	if err != nil {
		t.Fatal(err)
	}
	closeFailure := errors.New("injected native gate close failure")
	path := file.Name()
	entry := &hostArgumentTransactionMutationBatchRecoveryGateEntry{
		semaphore: make(chan struct{}, 1),
		refs:      1,
	}
	registry := &hostArgumentTransactionMutationBatchRecoveryGateRegistry
	registry.Lock()
	if registry.entries[path] != nil {
		registry.Unlock()
		t.Fatal("unexpected pre-existing recovery gate registry entry")
	}
	registry.entries[path] = entry
	registry.Unlock()

	gate := &hostArgumentTransactionMutationBatchRecoveryGate{
		path:  path,
		file:  file,
		entry: entry,
		closeFile: func(file *os.File) error {
			return errors.Join(closeFailure, file.Close())
		},
	}
	if err := gate.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close error = %v; want injected close failure", err)
	}
	if err := gate.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("idempotent Close error = %v; want original close failure", err)
	}
	select {
	case <-entry.semaphore:
	default:
		t.Fatal("gate close failure left the in-process semaphore locked")
	}
	registry.Lock()
	_, retained := registry.entries[path]
	registry.Unlock()
	if retained {
		t.Fatal("gate close failure leaked its registry reference")
	}
}

func TestRecoveryLeaseReleaseRemainsRetryableAfterGateCloseFailure(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-release-gate-close-retry")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	fileLease, ok := lease.(*fileHostArgumentTransactionMutationBatchRecoveryLease)
	if !ok {
		t.Fatalf("lease implementation = %T; want file-backed lease", lease)
	}
	closeFailure := errors.New("injected gate close failure")
	closeCalls := 0
	fileLease.closeGate = func(file *os.File) error {
		closeCalls++
		if err := file.Close(); err != nil {
			return err
		}
		if closeCalls == 1 {
			return closeFailure
		}
		return nil
	}

	if err := lease.Release(); !errors.Is(err, closeFailure) {
		t.Fatalf("first Release error = %v; want injected gate close failure", err)
	}
	if _, err := os.Stat(store.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("first Release did not remove the owner marker: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release retry after gate close failure: %v", err)
	}
	if closeCalls != 2 {
		t.Fatalf("gate close calls = %d; want 2", closeCalls)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("idempotent Release after successful retry: %v", err)
	}
}
