package govba

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

// atomicMutationStoreTestHost models a Host-owned durable transaction with a
// single serialization boundary for fencing, idempotency, compare, and apply.
type atomicMutationStoreTestHost struct {
	mu sync.Mutex
	state HostArgumentTransactionStateCondition
	token string
	epoch uint64
	outcomes map[string]error
	applied int
	calls int
	lastKey string
	validator HostArgumentTransactionMutationRecoveryLeaseValidator
}

func (h *atomicMutationStoreTestHost) ObserveMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state, nil
}

func (h *atomicMutationStoreTestHost) ApplyMutationAtomically(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, key string, fence HostArgumentTransactionMutationFence) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls++

	// This critical section represents the Host resource owner's transaction.
	if h.validator != nil {
		if err := h.validator.ValidateActiveRecoveryLease(ctx, request, fence.OwnershipToken, fence.FencingEpoch); err != nil {
			return err
		}
	}
	if fence.FencingEpoch < h.epoch || (fence.FencingEpoch == h.epoch && fence.OwnershipToken != h.token) {
		return ErrHostArgumentTransactionMutationStaleFencingEpoch
	}
	if fence.FencingEpoch > h.epoch {
		h.epoch, h.token = fence.FencingEpoch, fence.OwnershipToken
	}
	if prior, exists := h.outcomes[key]; exists {
		return prior
	}
	if h.state == *mutation.ExpectedAfter {
		h.outcomes[key] = nil
		h.lastKey = key
		return nil
	}
	if h.state != *mutation.ExpectedBefore {
		h.outcomes[key] = ErrHostArgumentTransactionMutationReceiptConflict
		h.lastKey = key
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	h.state = *mutation.ExpectedAfter
	h.applied++
	h.outcomes[key] = nil
	h.lastKey = key
	return nil
}

func TestAtomicMutationAdapterDerivesStableIdempotencyKeyAndAppliesOnce(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-idempotency")
	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{
		state: *mutation.ExpectedBefore,
		outcomes: make(map[string]error),
	}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil { t.Fatal(err) }

	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-token", 1); err != nil {
		t.Fatalf("first atomic apply: %v", err)
	}
	firstKey := host.lastKey
	expectedKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { t.Fatal(err) }
	if firstKey == "" || firstKey != expectedKey {
		t.Fatalf("Host idempotency key=%q; want stable key %q", firstKey, expectedKey)
	}

	// A successor owner must be able to recover the original outcome with
	// the same idempotency key, without replaying the committed side effect.
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "successor-token", 2); err != nil {
		t.Fatalf("successor idempotent retry: %v", err)
	}
	if host.lastKey != firstKey { t.Fatalf("successor retry key=%q; want %q", host.lastKey, firstKey) }
	if host.epoch != 2 || host.token != "successor-token" {
		t.Fatalf("Host owner=(%q,%d); want (successor-token,2)", host.token, host.epoch)
	}
	if host.applied != 1 { t.Fatalf("Host apply count=%d; want exactly one", host.applied) }
	if host.state != *mutation.ExpectedAfter { t.Fatalf("Host state=%+v; want ExpectedAfter", host.state) }
}

func TestAtomicMutationAdapterRejectsStaleFenceBeforeDeduplication(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-stale-owner")
	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{
		state: *mutation.ExpectedBefore,
		outcomes: make(map[string]error),
	}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil { t.Fatal(err) }

	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-2", 2); err != nil {
		t.Fatalf("current owner apply: %v", err)
	}
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-1", 1); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("stale owner retry=%v; want stale fencing error", err)
	}
	if host.applied != 1 { t.Fatalf("Host apply count=%d; want exactly one", host.applied) }
	if host.epoch != 2 || host.token != "owner-2" {
		t.Fatalf("Host owner=(%q,%d); want (owner-2,2)", host.token, host.epoch)
	}
}

func TestAtomicMutationAdapterRejectsInvalidFenceAndMutation(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-invalid-input")
	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{state: *mutation.ExpectedBefore, outcomes: make(map[string]error)}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil { t.Fatal(err) }

	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "", 1); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("empty token error=%v; want invalid transaction", err)
	}
	invalid := mutation
	invalid.ExpectedBefore = nil
	if err := adapter.ApplyMutationWithLease(ctx, request, invalid, "owner", 1); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("invalid mutation error=%v; want invalid payload", err)
	}
	if host.applied != 0 { t.Fatalf("Host apply count=%d; invalid inputs must not reach mutation", host.applied) }
	if host.calls != 0 { t.Fatalf("Host transaction calls=%d; invalid inputs must not reach the store", host.calls) }

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := adapter.ApplyMutationWithLease(canceled, request, mutation, "owner", 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request error=%v; want context canceled", err)
	}
	if host.calls != 0 { t.Fatalf("Host transaction calls after cancellation=%d; want 0", host.calls) }
}


func TestAtomicMutationAdapterIntegratesWithLeaseBackedBatchCoordinator(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "atomic-adapter-coordinator")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil {
		t.Fatal(err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }

	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{state: *mutation.ExpectedBefore, outcomes: make(map[string]error), validator: leaseStore}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
		registry, manifestStore, receiptStore, adapter, leaseStore,
	)
	if err != nil { t.Fatal(err) }
	receipts, _, err := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation})
	if err != nil { t.Fatalf("recover through atomic Host adapter: %v", err) }
	if len(receipts) != 1 || receipts[0].State != HostArgumentTransactionMutationReceiptApplied {
		t.Fatalf("recovery receipts=%+v; want one Applied receipt", receipts)
	}
	persisted, err := receiptStore.Load(ctx, request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if persisted.RecoveryFencingEpoch != 1 || persisted.State != HostArgumentTransactionMutationReceiptApplied {
		t.Fatalf("persisted receipt=%+v; want Applied at epoch 1", persisted)
	}
	if host.applied != 1 || host.epoch != 1 || host.token == "" || host.lastKey == "" {
		t.Fatalf("Host transaction state: applied=%d owner=(%q,%d) idempotencyKey=%q", host.applied, host.token, host.epoch, host.lastKey)
	}
}


func TestAtomicMutationAdapterConcurrentDuplicateRequestsApplyOnce(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-concurrent-idempotency")
	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{
		state: *mutation.ExpectedBefore,
		outcomes: make(map[string]error),
	}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil {
		t.Fatal(err)
	}

	const workers = 16
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-token", 1)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent idempotent apply: %v", err)
		}
	}
	if host.calls != workers {
		t.Fatalf("Host transaction calls=%d; want %d serialized attempts", host.calls, workers)
	}
	if host.applied != 1 {
		t.Fatalf("Host side effects=%d; want exactly one", host.applied)
	}
	if host.state != *mutation.ExpectedAfter {
		t.Fatalf("Host state=%+v; want ExpectedAfter", host.state)
	}
	if host.epoch != 1 || host.token != "owner-token" {
		t.Fatalf("Host owner=(%q,%d); want (owner-token,1)", host.token, host.epoch)
	}
	expectedKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if host.lastKey != expectedKey {
		t.Fatalf("Host idempotency key=%q; want %q", host.lastKey, expectedKey)
	}
}


func TestAtomicMutationAdapterConcurrentSuccessorFencesStaleOwner(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-concurrent-owner-handoff")
	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{
		state: *mutation.ExpectedBefore,
		outcomes: make(map[string]error),
	}
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	type result struct {
		epoch uint64
		err   error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, owner := range []struct {
		token string
		epoch uint64
	}{
		{token: "old-owner", epoch: 1},
		{token: "new-owner", epoch: 2},
	} {
		owner := owner
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- result{
				epoch: owner.epoch,
				err: adapter.ApplyMutationWithLease(ctx, request, mutation, owner.token, owner.epoch),
			}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var oldErr, newErr error
	for got := range results {
		switch got.epoch {
		case 1:
			oldErr = got.err
		case 2:
			newErr = got.err
		}
	}
	if newErr != nil {
		t.Fatalf("successor owner apply: %v", newErr)
	}
	if oldErr != nil && !errors.Is(oldErr, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("old owner result=%v; want success-before-handoff or stale-fence rejection", oldErr)
	}
	if host.epoch != 2 || host.token != "new-owner" {
		t.Fatalf("final Host owner=(%q,%d); want (new-owner,2)", host.token, host.epoch)
	}
	if host.applied != 1 {
		t.Fatalf("Host side effects=%d; want exactly one", host.applied)
	}
	if host.state != *mutation.ExpectedAfter {
		t.Fatalf("Host state=%+v; want ExpectedAfter", host.state)
	}
	expectedKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if host.lastKey != expectedKey {
		t.Fatalf("Host idempotency key=%q; want %q", host.lastKey, expectedKey)
	}
}


type releaseRecoveryLeaseOnObserveAdapter struct {
	inner *HostArgumentTransactionAtomicMutationAdapter
	lease HostArgumentTransactionMutationBatchRecoveryLease
}

func (a *releaseRecoveryLeaseOnObserveAdapter) ObserveMutation(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	if a.lease != nil {
		if err := a.lease.Release(); err != nil {
			return HostArgumentTransactionStateCondition{}, err
		}
	}
	return a.inner.ObserveMutation(ctx, request, mutation)
}

func (a *releaseRecoveryLeaseOnObserveAdapter) ApplyMutationWithLease(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, token string, epoch uint64) error {
	return a.inner.ApplyMutationWithLease(ctx, request, mutation, token, epoch)
}

type captureRecoveryLeaseStore struct {
	*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore
	lease HostArgumentTransactionMutationBatchRecoveryLease
}

func (s *captureRecoveryLeaseStore) Acquire(ctx context.Context, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchRecoveryLease, error) {
	lease, err := s.FileHostArgumentTransactionMutationBatchRecoveryLeaseStore.Acquire(ctx, request)
	if err == nil {
		s.lease = lease
	}
	return lease, err
}

func TestAtomicMutationAdapterRejectsLeaseRevokedAfterObserveBeforeApply(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "atomic-adapter-lease-revoked-after-observe")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil {
		t.Fatal(err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil {
		t.Fatal(err)
	}
	capturingLeases := &captureRecoveryLeaseStore{FileHostArgumentTransactionMutationBatchRecoveryLeaseStore: leaseStore}

	mutation := newBatchMutation(1, "before", "after")
	host := &atomicMutationStoreTestHost{
		state: *mutation.ExpectedBefore,
		outcomes: make(map[string]error),
		validator: leaseStore,
	}
	atomicAdapter, err := NewHostArgumentTransactionAtomicMutationAdapter(host)
	if err != nil {
		t.Fatal(err)
	}
	revokingAdapter := &releaseRecoveryLeaseOnObserveAdapter{inner: atomicAdapter}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
		registry, manifestStore, receiptStore, revokingAdapter, capturingLeases,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation})
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("recovery error=%v; want stale/revoked lease rejection", err)
	}
	if capturingLeases.lease == nil {
		t.Fatal("coordinator did not acquire a recovery lease")
	}
	if host.applied != 0 || host.state != *mutation.ExpectedBefore {
		t.Fatalf("Host applied=%d state=%+v; revoked owner must not mutate", host.applied, host.state)
	}
	receipt, loadErr := receiptStore.Load(ctx, request, mutation.Sequence)
	if loadErr != nil {
		t.Fatalf("load Applying receipt after rejected mutation: %v", loadErr)
	}
	if receipt.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("receipt=%+v; want Applying for later recovery", receipt)
	}
}
