package govba

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// atomicFencedHostLedgerFixture is a test-only executable model of the
// Host-side transaction contract. State, fencing high-water, and idempotency
// receipts share one mutex/commit boundary. It is not a production persistence
// adapter and does not claim crash durability.
type atomicFencedHostLedgerFixture struct {
	mu sync.Mutex
	states map[string]HostArgumentTransactionStateCondition
	epochs map[string]uint64
	receipts map[string]string
	effects int
}

func newAtomicFencedHostLedgerFixture() *atomicFencedHostLedgerFixture {
	return &atomicFencedHostLedgerFixture{
		states: make(map[string]HostArgumentTransactionStateCondition),
		epochs: make(map[string]uint64),
		receipts: make(map[string]string),
	}
}

func atomicLedgerOperationScope(request HostArgumentTransactionOperationRequest) string {
	return request.DomainIdentity + "\x00" + string(request.OperationID) + "\x00" + request.Fingerprint
}

func atomicLedgerLocationKey(request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) string {
	return atomicLedgerOperationScope(request) + "\x00" + mutation.LocationIdentity
}

func atomicLedgerMutationDigest(mutation HostArgumentTransactionMutation) (string, error) {
	encoded, err := json.Marshal(mutation)
	if err != nil { return "", err }
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func (h *atomicFencedHostLedgerFixture) seed(request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, state HostArgumentTransactionStateCondition) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.states[atomicLedgerLocationKey(request, mutation)] = state
}

func (h *atomicFencedHostLedgerFixture) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	if err := ctx.Err(); err != nil { return HostArgumentTransactionStateCondition{}, err }
	h.mu.Lock()
	defer h.mu.Unlock()
	state, ok := h.states[atomicLedgerLocationKey(request, mutation)]
	if !ok { return HostArgumentTransactionStateCondition{}, fmt.Errorf("fixture state not seeded") }
	return state, nil
}

func (h *atomicFencedHostLedgerFixture) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	if err := ctx.Err(); err != nil { return err }
	if err := request.Validate(); err != nil { return err }
	if err := validateReconciliationMutation(mutation); err != nil { return err }
	if epoch == 0 { return fmt.Errorf("fixture requires positive fencing epoch") }
	wantKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { return err }
	if key != wantKey { return fmt.Errorf("fixture received unexpected idempotency key") }
	digest, err := atomicLedgerMutationDigest(mutation)
	if err != nil { return err }

	// The lock models a single Host transaction: epoch check/update, receipt
	// lookup, state compare, state write, and receipt write cannot interleave.
	h.mu.Lock()
	defer h.mu.Unlock()
	scope := atomicLedgerOperationScope(request)
	if epoch < h.epochs[scope] { return ErrHostArgumentTransactionMutationStaleFencingEpoch }
	if previous, exists := h.receipts[key]; exists {
		if previous != digest { return fmt.Errorf("idempotency key reused for different mutation content") }
		if epoch > h.epochs[scope] { h.epochs[scope] = epoch }
		return nil
	}

	location := atomicLedgerLocationKey(request, mutation)
	current, exists := h.states[location]
	if !exists { return fmt.Errorf("fixture state not seeded") }
	if current == *mutation.ExpectedAfter {
		// A state already at the desired value is reconciled without an effect.
		// Advance the epoch only when this transaction also commits a receipt.
		if epoch > h.epochs[scope] { h.epochs[scope] = epoch }
		h.receipts[key] = digest
		return nil
	}
	if current != *mutation.ExpectedBefore {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	if epoch > h.epochs[scope] { h.epochs[scope] = epoch }
	h.states[location] = *mutation.ExpectedAfter
	h.receipts[key] = digest
	h.effects++
	return nil
}

var _ HostArgumentTransactionAtomicFencedMutationAdapter = (*atomicFencedHostLedgerFixture)(nil)

func atomicLedgerMutation(t *testing.T, sequence uint64, location string, beforeBytes, afterBytes string) HostArgumentTransactionMutation {
	t.Helper()
	before, err := NewHostArgumentTransactionStateCondition(true, []byte(beforeBytes))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte(afterBytes))
	if err != nil { t.Fatal(err) }
	return HostArgumentTransactionMutation{
		Sequence: sequence,
		Kind: HostArgumentTransactionMutationSetValue,
		LocationIdentity: location,
		ExpectedBefore: &before,
		ExpectedAfter: &after,
	}
}

func TestAtomicFencedHostLedgerReplaysSameKeyWithoutRepeatingEffect(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-idempotent-replay")
	mutation := atomicLedgerMutation(t, 1, "sheet1!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }

	for i := 0; i < 2; i++ {
		if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 1); err != nil {
			t.Fatalf("apply attempt %d: %v", i+1, err)
		}
	}
	observed, err := bridge.ObserveMutation(context.Background(), request, mutation)
	if err != nil { t.Fatal(err) }
	if observed != *mutation.ExpectedAfter { t.Fatalf("state=%+v, want ExpectedAfter", observed) }
	if ledger.effects != 1 { t.Fatalf("external effects=%d, want exactly one", ledger.effects) }
	if len(ledger.receipts) != 1 { t.Fatalf("receipts=%d, want one", len(ledger.receipts)) }
}

func TestAtomicFencedHostLedgerRejectsSameKeyWithDifferentMutation(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-key-collision")
	first := atomicLedgerMutation(t, 4, "sheet1!A1", "before", "after")
	second := atomicLedgerMutation(t, 4, "sheet1!A1", "before", "different-after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, first, *first.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, first, 3); err != nil { t.Fatal(err) }
	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, second, 3)
	if err == nil { t.Fatal("same idempotency key with different mutation content was accepted") }
	if ledger.effects != 1 { t.Fatalf("effects=%d, want first mutation only", ledger.effects) }
}

func TestAtomicFencedHostLedgerRejectsStaleEpochAfterOwnershipAdvances(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-fencing")
	first := atomicLedgerMutation(t, 1, "sheet1!A1", "before", "middle")
	second := atomicLedgerMutation(t, 2, "sheet1!A1", "middle", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, first, *first.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, first, 8); err != nil { t.Fatal(err) }
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, second, 9); err != nil { t.Fatal(err) }
	third := atomicLedgerMutation(t, 3, "sheet1!A1", "after", "stale-overwrite")
	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, third, 8)
	if !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("stale owner error=%v, want stale fencing epoch", err)
	}
	observed, err := bridge.ObserveMutation(context.Background(), request, third)
	if err != nil { t.Fatal(err) }
	if observed != *second.ExpectedAfter { t.Fatalf("stale owner changed Host state: %+v", observed) }
	if ledger.effects != 2 { t.Fatalf("effects=%d, want two accepted mutations", ledger.effects) }
}

func TestAtomicFencedHostLedgerConcurrentReplayHasOneEffect(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-concurrent-replay")
	mutation := atomicLedgerMutation(t, 12, "sheet1!B2", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }

	const workers = 24
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 11)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs { if err != nil { t.Errorf("concurrent replay: %v", err) } }
	if ledger.effects != 1 { t.Fatalf("concurrent effects=%d, want exactly one", ledger.effects) }
	if len(ledger.receipts) != 1 { t.Fatalf("concurrent receipts=%d, want one", len(ledger.receipts)) }
}


func TestAtomicFencedHostLedgerRecognizesAlreadyAppliedStateWithoutEffect(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-already-after")
	mutation := atomicLedgerMutation(t, 5, "sheet2!C3", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedAfter)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 6); err != nil {
		t.Fatal(err)
	}
	if ledger.effects != 0 { t.Fatalf("effects=%d, want zero for already-applied state", ledger.effects) }
	if len(ledger.receipts) != 1 { t.Fatalf("receipts=%d, want one reconciliation receipt", len(ledger.receipts)) }
}

func TestAtomicFencedHostLedgerFailsClosedOnThirdState(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-third-state")
	mutation := atomicLedgerMutation(t, 6, "sheet2!D4", "before", "after")
	thirdState, err := NewHostArgumentTransactionStateCondition(true, []byte("unexpected"))
	if err != nil { t.Fatal(err) }
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, thirdState)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }
	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 7)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("third-state error=%v, want receipt conflict", err)
	}
	if ledger.effects != 0 { t.Fatalf("effects=%d, want zero on third-state conflict", ledger.effects) }
	if len(ledger.receipts) != 0 { t.Fatalf("receipts=%d, want no success receipt", len(ledger.receipts)) }
}

func TestAtomicFencedHostLedgerRejectedMutationDoesNotAdvanceEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-rollback-epoch")
	mutation := atomicLedgerMutation(t, 7, "sheet3!A1", "before", "after")
	thirdState, err := NewHostArgumentTransactionStateCondition(true, []byte("unexpected"))
	if err != nil { t.Fatal(err) }
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, thirdState)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }

	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 20)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("third-state error=%v, want receipt conflict", err)
	}
	scope := atomicLedgerOperationScope(request)
	ledger.mu.Lock()
	epoch := ledger.epochs[scope]
	ledger.mu.Unlock()
	if epoch != 0 { t.Fatalf("rejected transaction advanced epoch to %d, want unchanged zero", epoch) }
}

func TestAtomicFencedHostLedgerKeyConflictDoesNotAdvanceEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-rollback-key-conflict")
	first := atomicLedgerMutation(t, 8, "sheet3!A2", "before", "after")
	conflict := atomicLedgerMutation(t, 8, "sheet3!A2", "before", "other")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, first, *first.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil { t.Fatal(err) }
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, first, 3); err != nil { t.Fatal(err) }
	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, conflict, 30)
	if err == nil { t.Fatal("same key with different content was accepted") }
	scope := atomicLedgerOperationScope(request)
	ledger.mu.Lock()
	epoch := ledger.epochs[scope]
	ledger.mu.Unlock()
	if epoch != 3 { t.Fatalf("rejected key conflict advanced epoch to %d, want 3", epoch) }
}


// commitThenCancelAtomicHostAdapter models a transport/caller failure after
// the Host has durably committed but before GoVBA can publish Applied.
type commitThenCancelAtomicHostAdapter struct {
	inner *atomicFencedHostLedgerFixture
	cancel context.CancelFunc
	cancelAfterCommit bool
}

func (a *commitThenCancelAtomicHostAdapter) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	return a.inner.ObserveMutation(ctx, request, mutation)
}

func (a *commitThenCancelAtomicHostAdapter) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	if err := a.inner.ApplyMutationWithIdempotencyKeyAndFencingEpoch(ctx, request, mutation, key, epoch); err != nil {
		return err
	}
	if a.cancelAfterCommit {
		a.cancelAfterCommit = false
		if a.cancel != nil {
			a.cancel()
		}
		return context.Canceled
	}
	return nil
}

func TestAtomicHostCommitBeforeReceiptPublicationRecoversAcrossLeaseHandoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "atomic-host-commit-before-receipt-recovery")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }

	mutation := atomicLedgerMutation(t, 1, "sheet4!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)
	host := &commitThenCancelAtomicHostAdapter{inner: ledger, cancel: cancel, cancelAfterCommit: true}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(host)
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore(
		registry, manifestStore, receiptStore, bridge, leaseStore,
	)
	if err != nil { t.Fatal(err) }

	// Host state + its idempotency receipt commit, but the caller sees a
	// cancellation before the GoVBA receipt can advance from Applying.
	_, _, firstErr := coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation})
	if !errors.Is(firstErr, context.Canceled) {
		t.Fatalf("first recovery error=%v, want context.Canceled after Host commit", firstErr)
	}
	if ledger.effects != 1 { t.Fatalf("Host effects after ambiguous commit=%d, want one", ledger.effects) }
	pending, err := receiptStore.Load(context.Background(), request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if pending.State != HostArgumentTransactionMutationReceiptApplying || pending.RecoveryFencingEpoch != 1 {
		t.Fatalf("receipt after ambiguous commit=%+v, want Applying at epoch 1", pending)
	}

	// The first coordinator released its lease. A successor gets epoch 2,
	// re-observes ExpectedAfter, and completes the GoVBA receipt without
	// repeating the Host effect.
	receipts, audit, err := coordinator.RecoverPreparedBatch(context.Background(), request, []HostArgumentTransactionMutation{mutation})
	if err != nil { t.Fatalf("successor recovery: %v", err) }
	if len(receipts) != 1 || receipts[0].State != HostArgumentTransactionMutationReceiptApplied ||
		receipts[0].RecoveryFencingEpoch != 2 {
		t.Fatalf("successor receipts=%+v; want Applied at epoch 2", receipts)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditConsistent || audit.Progress.Applied != 1 {
		t.Fatalf("successor audit=%+v; want consistent one-mutation batch", audit)
	}
	if ledger.effects != 1 { t.Fatalf("Host effects after successor recovery=%d, want still one", ledger.effects) }
	if len(ledger.receipts) != 1 { t.Fatalf("Host idempotency receipts=%d, want one", len(ledger.receipts)) }
}
