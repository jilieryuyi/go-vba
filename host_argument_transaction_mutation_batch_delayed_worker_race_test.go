package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type delayedWorkerLeaseFencedAdapter struct {
	host *batchMutationTestAdapter
	leases *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore
	epoch uint64
	token string
	observed chan struct{}
	release chan struct{}
	blockFirst bool
	observeCalls int
}

func (a *delayedWorkerLeaseFencedAdapter) FencingEpoch() uint64 { return a.epoch }

func (a *delayedWorkerLeaseFencedAdapter) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	a.observeCalls++
	// Capture the authoritative state first, then pause before returning it.
	// The caller therefore resumes with a stale ExpectedBefore snapshot even
	// though the successor may already have reconciled a newer Host state.
	observed, err := a.host.ObserveMutation(ctx, request, mutation)
	if err != nil { return HostArgumentTransactionStateCondition{}, err }
	if a.blockFirst && a.observeCalls == 1 {
		close(a.observed)
		select {
		case <-a.release:
		case <-ctx.Done():
			return HostArgumentTransactionStateCondition{}, ctx.Err()
		}
	}
	return observed, nil
}

func (a *delayedWorkerLeaseFencedAdapter) ApplyMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) error {
	// The test adapter models a Host that validates the current token and
	// epoch at its own mutation boundary, immediately before compare/apply.
	if err := a.leases.ValidateActiveRecoveryLease(ctx, request, a.token, a.epoch); err != nil {
		return err
	}
	return a.host.ApplyMutation(ctx, request, mutation)
}

func TestDelayedRecoveryWorkerCannotPublishAfterSuccessorConflict(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "delayed-worker-successor-conflict")
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	owner1, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	token1 := owner1.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch1 := owner1.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if epoch1 != 1 { t.Fatalf("epoch1=%d; want 1", epoch1) }

	mutation := newBatchMutation(1, "before", "after")
	initial := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: epoch1,
		State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
	}
	guard1 := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts, highWater: leases, leaseValidator: leases, token: token1, epoch: epoch1,
	}
	if err := guard1.Save(ctx, request, initial); err != nil { t.Fatalf("save initial receipt: %v", err) }

	external, err := NewHostArgumentTransactionStateCondition(true, []byte("external-change"))
	if err != nil { t.Fatal(err) }
	host := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	oldAdapter := &delayedWorkerLeaseFencedAdapter{
		host: host, leases: leases, epoch: epoch1, token: token1,
		observed: make(chan struct{}), release: make(chan struct{}), blockFirst: true,
	}
	oldResult := make(chan error, 1)
	go func() {
		_, reconcileErr := ReconcileHostArgumentTransactionMutation(ctx, guard1, request, mutation, oldAdapter)
		oldResult <- reconcileErr
	}()

	select {
	case <-oldAdapter.observed:
	case <-time.After(5 * time.Second):
		t.Fatal("old worker did not reach the paused Host observation")
	}

	// Simulate an external supervisor's explicit determination that epoch-1
	// ownership is no longer valid. The delayed worker remains paused in this
	// test so its stale continuation can be exercised after takeover.
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		leases, request, "supervisor invalidated delayed epoch-1 worker",
	); err != nil { t.Fatal(err) }

	owner2, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	token2 := owner2.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch2 := owner2.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if epoch2 != 2 { t.Fatalf("epoch2=%d; want 2", epoch2) }
	// Host state changed after the old worker's observation began. The
	// successor must see the third state and persist Conflict, not apply.
	host.states[1] = external
	guard2 := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receipts, highWater: leases, leaseValidator: leases, token: token2, epoch: epoch2,
	}
	newAdapter := &delayedWorkerLeaseFencedAdapter{host: host, leases: leases, epoch: epoch2, token: token2}
	got, successorErr := ReconcileHostArgumentTransactionMutation(ctx, guard2, request, mutation, newAdapter)
	if !errors.Is(successorErr, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("successor reconcile error=%v; want conflict", successorErr)
	}
	if got.State != HostArgumentTransactionMutationReceiptConflictState || got.RecoveryFencingEpoch != epoch2 {
		t.Fatalf("successor receipt=%+v; want Conflict at epoch 2", got)
	}
	if len(host.applied) != 0 { t.Fatalf("Host Apply calls=%v; unexpected external state must not be overwritten", host.applied) }

	// Resume the stale continuation. Its old observation returns ExpectedBefore,
	// but its Host-side lease check must reject Apply. The subsequent observation
	// sees the external state; epoch-guarded receipt publication must also fail.
	close(oldAdapter.release)
	select {
	case oldErr := <-oldResult:
		if oldErr == nil {
			t.Fatal("stale worker unexpectedly completed successfully")
		}
		if !errors.Is(oldErr, ErrHostArgumentTransactionMutationReceiptStaleEpoch) &&
			!errors.Is(oldErr, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
			t.Fatalf("stale worker error=%v; want stale epoch/ownership rejection", oldErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stale worker did not finish after being resumed")
	}
	if len(host.applied) != 0 { t.Fatalf("stale worker reached Host mutation: %v", host.applied) }
	persisted, err := receipts.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptConflictState || persisted.RecoveryFencingEpoch != epoch2 {
		t.Fatalf("durable receipt after stale continuation=%+v; successor Conflict must remain intact", persisted)
	}
	if err := owner2.Release(); err != nil { t.Fatal(err) }
}
