package govba

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	hostArgumentTransactionCrashReopenRootEnv = "GOVBA_CRASH_REOPEN_ROOT"
	hostArgumentTransactionCrashReopenChildEnv = "GOVBA_CRASH_REOPEN_CHILD"
)

func TestWALLeaseReceiptCrashReopenPreservesPreparedRecoveryBoundary(t *testing.T) {
	if os.Getenv(hostArgumentTransactionCrashReopenChildEnv) == "1" {
		root := os.Getenv(hostArgumentTransactionCrashReopenRootEnv)
		if root == "" { os.Exit(81) }
		request := newCoordinatorTestRequest(t, "crash-reopen-wal-lease-receipt")

		registry, err := OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(root, "operations.wal"))
		if err != nil { os.Exit(82) }
		if _, created, err := request.Reserve(registry); err != nil || !created { _ = registry.Close(); os.Exit(83) }
		if _, err := registry.CompareAndTransition(
			request.DomainIdentity, request.OperationID, request.Fingerprint,
			HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "",
		); err != nil { _ = registry.Close(); os.Exit(84) }

		leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
		if err != nil { _ = registry.Close(); os.Exit(85) }
		lease, err := leases.Acquire(context.Background(), request)
		if err != nil { _ = registry.Close(); os.Exit(86) }
		token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
		epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
		if epoch != 1 { _ = registry.Close(); os.Exit(87) }
		if _, err := registry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, epoch); err != nil {
			_ = registry.Close(); os.Exit(88)
		}

		receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
		if err != nil { _ = registry.Close(); os.Exit(89) }
		before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
		if err != nil { _ = registry.Close(); os.Exit(90) }
		receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
		receipt.RecoveryFencingEpoch = epoch
		guarded := hostArgumentTransactionEpochGuardedReceiptStore{
			store: receipts, highWater: leases, leaseValidator: leases, token: token, epoch: epoch,
		}
		if err := guarded.Save(context.Background(), request, receipt); err != nil {
			_ = registry.Close(); os.Exit(91)
		}
		// Close the WAL cleanly, then terminate without releasing the recovery
		// lease. This models a worker crash with durable state but a stale owner marker.
		if err := registry.Close(); err != nil { os.Exit(92) }
		os.Exit(73)
	}

	root := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestWALLeaseReceiptCrashReopenPreservesPreparedRecoveryBoundary$")
	cmd.Env = append(os.Environ(),
		hostArgumentTransactionCrashReopenChildEnv+"=1",
		hostArgumentTransactionCrashReopenRootEnv+"="+root,
	)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("crash worker exit=%v; want deliberate exit 73", runErr)
	}

	request := newCoordinatorTestRequest(t, "crash-reopen-wal-lease-receipt")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(root, "operations.wal"))
	if err != nil { t.Fatalf("reopen WAL after child exit: %v", err) }
	defer func() { if err := registry.Close(); err != nil { t.Errorf("close reopened WAL: %v", err) } }()
	got, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionResolutionCommitDecided ||
		!got.CommitDecisionRecorded || got.RecoveryFencingEpoch != 1 {
		t.Fatalf("replayed WAL resolution=%+v; want CommitDecided at epoch 1", got)
	}

	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	if _, err := leases.Acquire(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
		t.Fatalf("lease acquisition after crash=%v; want stale owner marker to fail closed", err)
	}
	if epoch, err := leases.CurrentFencingEpoch(context.Background(), request); err != nil || epoch != 1 {
		t.Fatalf("durable lease high-water epoch=%d err=%v; want 1", epoch, err)
	}

	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	receipt, err := receipts.Load(context.Background(), request, 1)
	if err != nil { t.Fatalf("reopen Applying receipt: %v", err) }
	if receipt.State != HostArgumentTransactionMutationReceiptApplying || receipt.RecoveryFencingEpoch != 1 {
		t.Fatalf("reopened receipt=%+v; want Applying at epoch 1", receipt)
	}

	// Only an external supervisor that has established the old worker cannot
	// resume may clear the crash-left lease marker.
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		leases, request, "test harness observed child process exit",
	); err != nil { t.Fatal(err) }
	successor, err := leases.Acquire(context.Background(), request)
	if err != nil { t.Fatalf("successor lease acquisition: %v", err) }
	defer func() { if err := successor.Release(); err != nil { t.Errorf("release successor: %v", err) } }()
	token := successor.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := successor.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if epoch != 2 { t.Fatalf("successor epoch=%d; want 2", epoch) }

	if _, err := registry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, epoch); err != nil {
		t.Fatalf("publish successor epoch to WAL: %v", err)
	}
	successorGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts, highWater: leases, leaseValidator: leases, token: token, epoch: epoch,
	}
	receipt.RecoveryFencingEpoch = epoch
	if err := successorGuard.Save(context.Background(), request, receipt); err != nil {
		t.Fatalf("rebind Applying receipt to successor epoch: %v", err)
	}
	latest, err := receipts.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if latest.State != HostArgumentTransactionMutationReceiptApplying || latest.RecoveryFencingEpoch != 2 {
		t.Fatalf("successor receipt=%+v; want Applying at epoch 2 pending Host re-observation", latest)
	}

	// Model the ambiguous crash window in which the Host accepted the
	// conditional mutation but the worker died before publishing Applied.
	// Recovery must observe ExpectedAfter and finalize the receipt without
	// issuing a second Host mutation.
	mutation := newBatchMutation(1, "before", "after")
	adapter := &crashReopenEpochMutationAdapter{
		batchMutationTestAdapter: &batchMutationTestAdapter{
			states: map[uint64]HostArgumentTransactionStateCondition{
				1: *mutation.ExpectedAfter,
			},
		},
		epoch: epoch,
	}
	recovered, err := ReconcileHostArgumentTransactionMutation(
		context.Background(), successorGuard, request, mutation, adapter,
	)
	if err != nil { t.Fatalf("reconcile Applying receipt against Host state: %v", err) }
	if recovered.State != HostArgumentTransactionMutationReceiptApplied ||
		recovered.RecoveryFencingEpoch != 2 || recovered.ObservedState == nil ||
		*recovered.ObservedState != *mutation.ExpectedAfter {
		t.Fatalf("recovered receipt=%+v; want Applied with authoritative after-state at epoch 2", recovered)
	}
	if adapter.observations != 1 {
		t.Fatalf("Host observations=%d; want one authoritative re-observation", adapter.observations)
	}
	if adapter.attempts[1] != 0 || len(adapter.applied) != 0 {
		t.Fatalf("Host Apply attempts=%v applied=%v; recovery must not replay an already-applied mutation", adapter.attempts, adapter.applied)
	}
}

type crashReopenEpochMutationAdapter struct {
	*batchMutationTestAdapter
	epoch uint64
	observations int
}

func (a *crashReopenEpochMutationAdapter) FencingEpoch() uint64 { return a.epoch }

func (a *crashReopenEpochMutationAdapter) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	a.observations++
	return a.batchMutationTestAdapter.ObserveMutation(ctx, request, mutation)
}
