package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestMutationBatchConflictAfterLeaseTakeoverPersistsSuccessorEpochAndStopsDependents(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "mutation-batch-conflict-after-takeover")
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	firstLease, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstToken := firstLease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := firstLease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if firstEpoch != 1 { t.Fatalf("initial epoch=%d; want 1", firstEpoch) }

	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "expected-before", "expected-after"),
		newBatchMutation(2, "dependent-before", "dependent-after", 1),
	}
	initial := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: firstEpoch,
		State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutations[0].ExpectedBefore),
	}
	firstGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts, highWater: leases, leaseValidator: leases,
		token: firstToken, epoch: firstEpoch,
	}
	if err := firstGuard.Save(ctx, request, initial); err != nil { t.Fatalf("persist initial Applying receipt: %v", err) }

	// This explicit cleanup represents an external supervisor proving that
	// the predecessor cannot resume; the library never guesses lease death.
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		leases, request, "test supervisor confirms epoch-1 worker is terminated",
	); err != nil { t.Fatal(err) }

	successor, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer successor.Release()
	successorToken := successor.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	successorEpoch := successor.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if successorEpoch != 2 { t.Fatalf("successor epoch=%d; want 2", successorEpoch) }

	external, err := NewHostArgumentTransactionStateCondition(true, []byte("third-party-change"))
	if err != nil { t.Fatal(err) }
	host := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{
		1: external,
		2: *mutations[1].ExpectedBefore,
	}}
	adapter := &crashReopenEpochMutationAdapter{batchMutationTestAdapter: host, epoch: successorEpoch}
	successorGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts, highWater: leases, leaseValidator: leases,
		token: successorToken, epoch: successorEpoch,
	}

	got, err := ReconcileHostArgumentTransactionMutations(ctx, successorGuard, request, mutations, adapter)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("reconcile error=%v; want durable conflict", err)
	}
	if len(got) != 1 || got[0].State != HostArgumentTransactionMutationReceiptConflictState {
		t.Fatalf("reconciled receipts=%+v; want only first Conflict receipt", got)
	}
	if got[0].RecoveryFencingEpoch != successorEpoch {
		t.Fatalf("conflict receipt epoch=%d; want successor epoch %d", got[0].RecoveryFencingEpoch, successorEpoch)
	}
	if adapter.observations != 1 {
		t.Fatalf("Host observations=%d; want one authoritative observation", adapter.observations)
	}
	if len(host.applied) != 0 {
		t.Fatalf("Host mutations applied=%v; unexpected state must never be overwritten", host.applied)
	}
	if _, err := receipts.Load(ctx, request, 2); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("dependent receipt load=%v; want no dependent receipt", err)
	}
	persisted, err := receipts.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptConflictState || persisted.RecoveryFencingEpoch != successorEpoch {
		t.Fatalf("durable conflict receipt=%+v; want Conflict at successor epoch %d", persisted, successorEpoch)
	}

	// The predecessor must not be able to overwrite the successor's durable
	// terminal Conflict receipt, even after the successor has reconciled.
	stale := initial
	stale.State = HostArgumentTransactionMutationReceiptConflictState
	stale.ObservedState = cloneHostArgumentTransactionStateCondition(&external)
	if err := firstGuard.Save(ctx, request, stale); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("predecessor terminal conflict publication=%v; want stale epoch rejection", err)
	}
}
