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
	fence1, err := NewHostArgumentTransactionMutationFence(owner1)
	if err != nil { t.Fatal(err) }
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
	fence2, err := NewHostArgumentTransactionMutationFence(owner2)
	if err != nil { t.Fatal(err) }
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
	if err := owner1.Release(); err != nil { t.Fatalf("release invalidated owner1 lease: %v",err) }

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
	fence, err := NewHostArgumentTransactionMutationFence(owner)
	if err != nil { t.Fatal(err) }
	token, epoch := fence.OwnershipToken, fence.FencingEpoch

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


// atomicMutationAdapterCaptureStore verifies the reusable adapter forwards the
// stable idempotency key and complete fence to the Host transaction boundary.
type atomicMutationAdapterCaptureStore struct {
	observed HostArgumentTransactionStateCondition
	request HostArgumentTransactionOperationRequest
	mutation HostArgumentTransactionMutation
	idempotencyKey string
	fence HostArgumentTransactionMutationFence
	observeCalls int
	applyCalls int
}

func (s *atomicMutationAdapterCaptureStore) ObserveMutation(_ context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	s.observeCalls++
	s.request, s.mutation = request, mutation
	return s.observed, nil
}

func (s *atomicMutationAdapterCaptureStore) ApplyMutationAtomically(_ context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, key string, fence HostArgumentTransactionMutationFence) error {
	s.applyCalls++
	s.request, s.mutation = request, mutation
	s.idempotencyKey, s.fence = key, fence
	return nil
}

func TestAtomicMutationAdapterForwardsStableIdempotencyAndFence(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-forwards-fence")
	mutation := newBatchMutation(7, "before", "after")
	before := *mutation.ExpectedBefore
	store := &atomicMutationAdapterCaptureStore{observed: before}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	observed, err := adapter.ObserveMutation(ctx, request, mutation)
	if err != nil { t.Fatal(err) }
	if observed != before || store.observeCalls != 1 {
		t.Fatalf("observation=%+v calls=%d; want authoritative observation once", observed, store.observeCalls)
	}

	const token = "opaque-owner-token"
	const epoch = uint64(42)
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, token, epoch); err != nil {
		t.Fatalf("ApplyMutationWithLease: %v", err)
	}
	wantKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { t.Fatal(err) }
	if store.applyCalls != 1 || store.idempotencyKey != wantKey {
		t.Fatalf("apply calls=%d key=%q; want one call with stable key %q", store.applyCalls, store.idempotencyKey, wantKey)
	}
	if store.fence != (HostArgumentTransactionMutationFence{OwnershipToken: token, FencingEpoch: epoch}) {
		t.Fatalf("forwarded fence=%+v; want token and epoch", store.fence)
	}
}

func TestAtomicMutationAdapterRejectsInvalidFenceBeforeHostCall(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-invalid-fence")
	mutation := newBatchMutation(1, "before", "after")
	store := &atomicMutationAdapterCaptureStore{}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "", 1); err == nil {
		t.Fatal("adapter accepted an empty ownership token")
	}
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "token", 0); err == nil {
		t.Fatal("adapter accepted a zero fencing epoch")
	}
	if store.applyCalls != 0 {
		t.Fatalf("Host atomic transaction called %d times for invalid fences", store.applyCalls)
	}
}


func TestAtomicMutationAdapterHonorsCancellationBeforeHostCalls(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-adapter-cancellation")
	mutation := newBatchMutation(1, "before", "after")
	store := &atomicMutationAdapterCaptureStore{}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	observeCtx, cancelObserve := context.WithCancel(context.Background())
	cancelObserve()
	if _, err := adapter.ObserveMutation(observeCtx, request, mutation); !errors.Is(err, context.Canceled) {
		t.Fatalf("ObserveMutation error=%v; want context.Canceled", err)
	}
	applyCtx, cancelApply := context.WithCancel(context.Background())
	cancelApply()
	if err := adapter.ApplyMutationWithLease(applyCtx, request, mutation, "owner", 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("ApplyMutationWithLease error=%v; want context.Canceled", err)
	}
	if store.observeCalls != 0 || store.applyCalls != 0 {
		t.Fatalf("Host calls observe=%d apply=%d; canceled operations must not reach Host", store.observeCalls, store.applyCalls)
	}
}

func TestMutationIdempotencyKeyIsStableAndSequenceScoped(t *testing.T) {
	request := newCoordinatorTestRequest(t, "idempotency-key-stability")
	first := newBatchMutation(1, "before", "after")
	retry := newBatchMutation(1, "before", "after")
	next := newBatchMutation(2, "before-2", "after-2")

	key1, err := HostArgumentTransactionMutationIdempotencyKey(request, first)
	if err != nil { t.Fatal(err) }
	keyRetry, err := HostArgumentTransactionMutationIdempotencyKey(request, retry)
	if err != nil { t.Fatal(err) }
	keyNext, err := HostArgumentTransactionMutationIdempotencyKey(request, next)
	if err != nil { t.Fatal(err) }
	if key1 != keyRetry {
		t.Fatalf("retry key=%q; want stable key %q", keyRetry, key1)
	}
	if key1 == keyNext {
		t.Fatalf("different mutation sequences share idempotency key %q", key1)
	}
}


// atomicMutationContractTestStore is a deterministic model of the resource
// owner's single-transaction contract. Every ownership check, epoch update,
// idempotency lookup, compare, and mutation is protected by the same mutex.
type atomicMutationContractTestStore struct {
	mu sync.Mutex
	token string
	epoch uint64
	state HostArgumentTransactionStateCondition
	applied int
	outcomes map[string]error
}

func (s *atomicMutationContractTestStore) ObserveMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, nil
}

func (s *atomicMutationContractTestStore) ApplyMutationAtomically(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, key string, fence HostArgumentTransactionMutationFence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fence.Validate(); err != nil { return err }
	if fence.OwnershipToken != s.token || fence.FencingEpoch < s.epoch {
		return ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	if prior, exists := s.outcomes[key]; exists { return prior }
	if fence.FencingEpoch > s.epoch { s.epoch = fence.FencingEpoch }
	if s.state == *mutation.ExpectedAfter {
		s.outcomes[key] = nil
		return nil
	}
	if s.state != *mutation.ExpectedBefore {
		s.outcomes[key] = ErrHostArgumentTransactionMutationReceiptConflict
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	s.state = *mutation.ExpectedAfter
	s.applied++
	s.outcomes[key] = nil
	return nil
}

func TestAtomicMutationContractDeduplicatesConcurrentRetries(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-contract-deduplicates")
	mutation := newBatchMutation(1, "before", "after")
	store := &atomicMutationContractTestStore{
		token:"owner-1", epoch:1, state:*mutation.ExpectedBefore,
		outcomes:make(map[string]error),
	}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	const workers = 24
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i:=0; i<workers; i++ {
		wg.Add(1)
		go func(){
			defer wg.Done()
			<-start
			results <- adapter.ApplyMutationWithLease(context.Background(), request, mutation, "owner-1", 1)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results { if err != nil { t.Errorf("concurrent retry: %v", err) } }

	store.mu.Lock()
	defer store.mu.Unlock()
	if store.applied != 1 { t.Fatalf("Host applied=%d; want exactly one", store.applied) }
	if store.state != *mutation.ExpectedAfter { t.Fatalf("Host state=%+v; want ExpectedAfter", store.state) }
	if len(store.outcomes) != 1 { t.Fatalf("stored outcomes=%d; want one idempotency record", len(store.outcomes)) }
}

func TestAtomicMutationContractRejectsStaleEpochBeforeDeduplication(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-contract-stale-epoch")
	mutation := newBatchMutation(1, "before", "after")
	store := &atomicMutationContractTestStore{
		token:"owner-2", epoch:2, state:*mutation.ExpectedBefore,
		outcomes:make(map[string]error),
	}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	if err := adapter.ApplyMutationWithLease(context.Background(), request, mutation, "owner-1", 1); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale owner result=%v; want stale-epoch rejection", err)
	}
	store.mu.Lock()
	applied, epoch, state, outcomes := store.applied, store.epoch, store.state, len(store.outcomes)
	store.mu.Unlock()
	if applied != 0 || epoch != 2 || state != *mutation.ExpectedBefore || outcomes != 0 {
		t.Fatalf("stale attempt changed Host: applied=%d epoch=%d state=%+v outcomes=%d", applied, epoch, state, outcomes)
	}
}
