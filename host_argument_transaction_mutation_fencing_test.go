package govba

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// atomicFenceTestHost models the required Host transaction boundary: owner
// validation, epoch high-water validation, compare, and mutation share a lock.
type atomicFenceTestHost struct {
	mu sync.Mutex
	state HostArgumentTransactionStateCondition
	token string
	epoch uint64
	applied int
	observed chan struct{}
	resume chan struct{}
	pauseFirst bool
	observeCount int
}

func (h *atomicFenceTestHost) activate(token string, epoch uint64, state HostArgumentTransactionStateCondition) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.token, h.epoch, h.state = token, epoch, state
}

func (h *atomicFenceTestHost) ObserveMutation(
	ctx context.Context,
	_ HostArgumentTransactionOperationRequest,
	_ HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	h.mu.Lock()
	h.observeCount++
	state := h.state
	pause := h.pauseFirst && h.observeCount == 1
	h.mu.Unlock()
	if pause {
		close(h.observed)
		select {
		case <-h.resume:
		case <-ctx.Done():
			return HostArgumentTransactionStateCondition{}, ctx.Err()
		}
	}
	return state, nil
}

func (h *atomicFenceTestHost) ApplyMutationWithLease(
	ctx context.Context,
	_ HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	token string,
	epoch uint64,
) error {
	fence := HostArgumentTransactionMutationFence{OwnershipToken: token, FencingEpoch: epoch}
	if err := ctx.Err(); err != nil { return err }
	if err := fence.Validate(); err != nil { return err }

	h.mu.Lock()
	defer h.mu.Unlock()

	// This entire check-and-apply block is the atomic Host transaction.
	if fence.FencingEpoch < h.epoch ||
		fence.FencingEpoch != h.epoch ||
		fence.OwnershipToken != h.token {
		return ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	if h.state == *mutation.ExpectedAfter {
		return nil
	}
	if h.state != *mutation.ExpectedBefore {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	h.state = *mutation.ExpectedAfter
	h.applied++
	return nil
}

func TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "atomic-host-fence")
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	owner1, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	p1 := owner1.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider)
	e1 := owner1.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	fence1 := HostArgumentTransactionMutationFence{OwnershipToken:p1.OwnershipToken(), FencingEpoch:e1.FencingEpoch()}
	if fence1.FencingEpoch != 1 { t.Fatalf("epoch1=%d; want 1", fence1.FencingEpoch) }

	mutation := newBatchMutation(1, "before", "after")
	host := &atomicFenceTestHost{
		state:*mutation.ExpectedBefore,
		observed:make(chan struct{}),
		resume:make(chan struct{}),
		pauseFirst:true,
	}
	host.activate(fence1.OwnershipToken, fence1.FencingEpoch, *mutation.ExpectedBefore)
	guard1 := hostArgumentTransactionEpochGuardedReceiptStore{
		store:receipts, highWater:leases, leaseValidator:leases,
		token:fence1.OwnershipToken, epoch:fence1.FencingEpoch,
	}
	initial := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: mutation.Sequence,
		RecoveryFencingEpoch: fence1.FencingEpoch,
		State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
	}
	if err := guard1.Save(ctx, request, initial); err != nil { t.Fatalf("save initial Applying receipt: %v", err) }

	oldResult := make(chan error, 1)
	go func() {
		_, reconcileErr := ReconcileHostArgumentTransactionMutationWithFence(
			ctx, guard1, request, mutation, host, fence1,
		)
		oldResult <- reconcileErr
	}()
	select {
	case <-host.observed:
	case <-time.After(5*time.Second):
		t.Fatal("epoch-1 worker did not pause after capturing Host state")
	}

	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		leases, request, "supervisor confirmed epoch-1 worker cannot own Host writes",
	); err != nil { t.Fatal(err) }

	owner2, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer func(){ if err:=owner2.Release(); err!=nil { t.Errorf("release owner2: %v",err) } }()
	p2 := owner2.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider)
	e2 := owner2.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider)
	fence2 := HostArgumentTransactionMutationFence{OwnershipToken:p2.OwnershipToken(), FencingEpoch:e2.FencingEpoch()}
	if fence2.FencingEpoch != 2 { t.Fatalf("epoch2=%d; want 2", fence2.FencingEpoch) }

	external, err := NewHostArgumentTransactionStateCondition(true, []byte("external-change"))
	if err != nil { t.Fatal(err) }
	// Host activation and external state publication are atomic from the
	// resource owner's perspective. The stale worker is still paused.
	host.activate(fence2.OwnershipToken, fence2.FencingEpoch, external)
	guard2 := hostArgumentTransactionEpochGuardedReceiptStore{
		store:receipts, highWater:leases, leaseValidator:leases,
		token:fence2.OwnershipToken, epoch:fence2.FencingEpoch,
	}
	got, successorErr := ReconcileHostArgumentTransactionMutationWithFence(
		ctx, guard2, request, mutation, host, fence2,
	)
	if !errors.Is(successorErr, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("successor error=%v; want state conflict", successorErr)
	}
	if got.State != HostArgumentTransactionMutationReceiptConflictState ||
		got.RecoveryFencingEpoch != fence2.FencingEpoch {
		t.Fatalf("successor receipt=%+v; want epoch-2 Conflict", got)
	}

	close(host.resume)
	select {
	case oldErr := <-oldResult:
		if oldErr == nil { t.Fatal("stale worker unexpectedly succeeded") }
		if !errors.Is(oldErr, ErrHostArgumentTransactionMutationReceiptStaleEpoch) &&
			!errors.Is(oldErr, ErrHostArgumentTransactionMutationBatchRecoveryOwned) {
			t.Fatalf("stale worker error=%v; want fencing rejection", oldErr)
		}
	case <-time.After(5*time.Second):
		t.Fatal("stale worker did not finish")
	}

	host.mu.Lock()
	applied, finalState, finalEpoch := host.applied, host.state, host.epoch
	host.mu.Unlock()
	if applied != 0 { t.Fatalf("Host applied %d mutations; stale owner must not write", applied) }
	if finalState != external { t.Fatalf("Host state=%+v; external state must remain intact", finalState) }
	if finalEpoch != 2 { t.Fatalf("Host fencing epoch=%d; want 2", finalEpoch) }

	persisted, err := receipts.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptConflictState ||
		persisted.RecoveryFencingEpoch != fence2.FencingEpoch {
		t.Fatalf("durable receipt=%+v; successor Conflict must remain authoritative", persisted)
	}
}

func TestFencedMutationAppliesOnceForCurrentHostOwner(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "atomic-host-fence-current-owner")
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	owner, err := leases.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer func(){ if err:=owner.Release(); err!=nil { t.Errorf("release owner: %v",err) } }()
	token := owner.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := owner.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	fence := HostArgumentTransactionMutationFence{OwnershipToken:token, FencingEpoch:epoch}

	mutation := newBatchMutation(1, "before", "after")
	host := &atomicFenceTestHost{state:*mutation.ExpectedBefore}
	host.activate(token, epoch, *mutation.ExpectedBefore)
	guard := hostArgumentTransactionEpochGuardedReceiptStore{
		store:receipts, highWater:leases, leaseValidator:leases, token:token, epoch:epoch,
	}
	got, err := ReconcileHostArgumentTransactionMutationWithFence(ctx, guard, request, mutation, host, fence)
	if err != nil { t.Fatalf("reconcile current owner: %v",err) }
	if got.State != HostArgumentTransactionMutationReceiptApplied || got.RecoveryFencingEpoch != epoch {
		t.Fatalf("receipt=%+v; want Applied at epoch %d",got,epoch)
	}
	host.mu.Lock()
	applied, state := host.applied, host.state
	host.mu.Unlock()
	if applied != 1 { t.Fatalf("Host apply count=%d; want exactly one",applied) }
	if state != *mutation.ExpectedAfter { t.Fatalf("Host state=%+v; want ExpectedAfter",state) }

	// A repeated reconciliation observes ExpectedAfter and must not issue a
	// second Host write, even though the same owner and receipt are still live.
	again, err := ReconcileHostArgumentTransactionMutationWithFence(ctx, guard, request, mutation, host, fence)
	if err != nil { t.Fatalf("idempotent reconcile: %v",err) }
	if again.State != HostArgumentTransactionMutationReceiptApplied { t.Fatalf("retry receipt=%+v; want Applied",again) }
	host.mu.Lock()
	applied = host.applied
	host.mu.Unlock()
	if applied != 1 { t.Fatalf("Host apply count after retry=%d; want exactly one",applied) }
}
