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

func (h *atomicFencedHostLedgerFixture) AdvanceFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	epoch uint64,
) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := request.Validate(); err != nil {
		return err
	}
	if epoch == 0 {
		return fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	scope := atomicLedgerOperationScope(request)
	if epoch < h.epochs[scope] {
		return ErrHostArgumentTransactionMutationStaleFencingEpoch
	}
	if epoch > h.epochs[scope] {
		h.epochs[scope] = epoch
	}
	return nil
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


func TestAtomicFencedHostLedgerEpochBarrierIsMonotonic(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-epoch-barrier")
	ledger := newAtomicFencedHostLedgerFixture()
	ctx := context.Background()

	if err := ledger.AdvanceFencingEpoch(ctx, request, 4); err != nil {
		t.Fatal(err)
	}
	if err := ledger.AdvanceFencingEpoch(ctx, request, 4); err != nil {
		t.Fatalf("same epoch retry: %v", err)
	}
	if err := ledger.AdvanceFencingEpoch(ctx, request, 3); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("stale epoch barrier error=%v, want stale fencing epoch", err)
	}
	scope := atomicLedgerOperationScope(request)
	ledger.mu.Lock()
	epoch := ledger.epochs[scope]
	ledger.mu.Unlock()
	if epoch != 4 {
		t.Fatalf("Host fencing high-water=%d, want 4", epoch)
	}
	if ledger.effects != 0 || len(ledger.receipts) != 0 {
		t.Fatalf("epoch barrier changed business state: effects=%d receipts=%d", ledger.effects, len(ledger.receipts))
	}
}


func TestAtomicFencedHostLedgerBarrierRejectsDelayedMutation(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-barrier-rejects-delayed")
	mutation := atomicLedgerMutation(t, 1, "sheet5!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)
	if err := ledger.AdvanceFencingEpoch(context.Background(), request, 2); err != nil {
		t.Fatal(err)
	}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil {
		t.Fatal(err)
	}
	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 1)
	if !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("delayed epoch-1 mutation error=%v, want stale fencing epoch", err)
	}
	observed, err := bridge.ObserveMutation(context.Background(), request, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if observed != *mutation.ExpectedBefore {
		t.Fatalf("delayed owner changed Host state: %+v", observed)
	}
	if ledger.effects != 0 {
		t.Fatalf("delayed owner caused %d effects, want zero", ledger.effects)
	}
}


// TestAtomicFencedHostLedgerBarrierSerializesWithConcurrentDelayedMutation
// stresses the Host's single commit boundary when lease handoff races a
// request already queued by the former owner. The old request may linearize
// before the barrier, but once the barrier returns every subsequent old-epoch
// request must be rejected.
func TestAtomicFencedHostLedgerBarrierSerializesWithConcurrentDelayedMutation(t *testing.T) {
	const rounds = 64
	for round := 0; round < rounds; round++ {
		request := newCoordinatorTestRequest(t, fmt.Sprintf("atomic-host-ledger-barrier-race-%d", round))
		mutation := atomicLedgerMutation(t, 1, "sheet6!A1", "before", "after")
		ledger := newAtomicFencedHostLedgerFixture()
		ledger.seed(request, mutation, *mutation.ExpectedBefore)
		bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
		if err != nil {
			t.Fatal(err)
		}

		type operationResult struct {
			name string
			err  error
		}
		start := make(chan struct{})
		results := make(chan operationResult, 2)
		go func() {
			<-start
			results <- operationResult{name: "mutation", err: bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 1)}
		}()
		go func() {
			<-start
			results <- operationResult{name: "barrier", err: bridge.AdvanceFencingEpoch(context.Background(), request, 2)}
		}()
		close(start)

		var mutationErr, barrierErr error
		for i := 0; i < 2; i++ {
			result := <-results
			switch result.name {
			case "mutation":
				mutationErr = result.err
			case "barrier":
				barrierErr = result.err
			default:
				t.Fatalf("round %d: unknown concurrent operation %q", round, result.name)
			}
		}
		if barrierErr != nil {
			t.Fatalf("round %d: concurrent barrier failed: %v", round, barrierErr)
		}
		if mutationErr != nil && !errors.Is(mutationErr, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
			t.Fatalf("round %d: unexpected mutation result: %v", round, mutationErr)
		}

		// Regardless of which operation won the race, the completed barrier
		// establishes a permanent rejection boundary for the former owner.
		if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 1); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
			t.Fatalf("round %d: delayed epoch-1 retry after barrier = %v, want stale epoch", round, err)
		}
		ledger.mu.Lock()
		epoch := ledger.epochs[atomicLedgerOperationScope(request)]
		effects := ledger.effects
		ledger.mu.Unlock()
		if epoch != 2 {
			t.Fatalf("round %d: final Host epoch=%d, want 2", round, epoch)
		}
		if effects > 1 {
			t.Fatalf("round %d: effects=%d, want at most one pre-barrier effect", round, effects)
		}
	}
}

func TestAtomicFencedHostLedgerConcurrentBarriersConvergeToMaximumEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-concurrent-barriers")
	ledger := newAtomicFencedHostLedgerFixture()
	const workers = 64
	start := make(chan struct{})
	type barrierResult struct {
		epoch uint64
		err error
	}
	results := make(chan barrierResult, workers)
	var wg sync.WaitGroup
	for i := 1; i <= workers; i++ {
		epoch := uint64(i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- barrierResult{epoch: epoch, err: ledger.AdvanceFencingEpoch(context.Background(), request, epoch)}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	for result := range results {
		if result.epoch == workers {
			if result.err != nil {
				t.Fatalf("maximum epoch barrier failed: %v", result.err)
			}
			continue
		}
		if result.err != nil && !errors.Is(result.err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
			t.Errorf("epoch %d returned unexpected error: %v", result.epoch, result.err)
		}
	}
	scope := atomicLedgerOperationScope(request)
	ledger.mu.Lock()
	finalEpoch := ledger.epochs[scope]
	effects := ledger.effects
	receipts := len(ledger.receipts)
	ledger.mu.Unlock()
	if finalEpoch != workers {
		t.Fatalf("final fencing high-water=%d, want %d", finalEpoch, workers)
	}
	if effects != 0 || receipts != 0 {
		t.Fatalf("barrier-only contention changed business state: effects=%d receipts=%d", effects, receipts)
	}
}

func TestAtomicFencedHostLedgerBarrierIsScopedToOperation(t *testing.T) {
	first := newCoordinatorTestRequest(t, "atomic-host-ledger-barrier-scope-first")
	second := newCoordinatorTestRequest(t, "atomic-host-ledger-barrier-scope-second")
	mutation := atomicLedgerMutation(t, 1, "sheet7!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(first, mutation, *mutation.ExpectedBefore)
	ledger.seed(second, mutation, *mutation.ExpectedBefore)
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err := bridge.AdvanceFencingEpoch(context.Background(), first, 9); err != nil {
		t.Fatal(err)
	}
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), second, mutation, 1); err != nil {
		t.Fatalf("fence for another operation leaked into this operation: %v", err)
	}
	if ledger.effects != 1 {
		t.Fatalf("effects=%d, want one mutation in independently scoped operation", ledger.effects)
	}
}



// delayedBeforeHostCommitAdapter pauses a former owner's request after it has
// crossed the GoVBA bridge but before the Host's atomic commit boundary.
type delayedBeforeHostCommitAdapter struct {
	*atomicFencedHostLedgerFixture
	entered chan struct{}
	continueCommit chan struct{}
}

func (a *delayedBeforeHostCommitAdapter) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	close(a.entered)
	<-a.continueCommit
	return a.atomicFencedHostLedgerFixture.ApplyMutationWithIdempotencyKeyAndFencingEpoch(
		ctx, request, mutation, key, epoch,
	)
}

func TestAtomicFencedHostLedgerRejectsMutationDelayedBeforeHostCommitBoundary(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-delayed-before-commit")
	mutation := atomicLedgerMutation(t, 1, "sheet8!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)
	delayed := &delayedBeforeHostCommitAdapter{
		atomicFencedHostLedgerFixture: ledger,
		entered: make(chan struct{}),
		continueCommit: make(chan struct{}),
	}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(delayed)
	if err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		result <- bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 1)
	}()
	<-delayed.entered

	// The former owner's call is already in flight at the bridge, but has not
	// entered the Host commit boundary. Publish the successor fence first.
	if err := bridge.AdvanceFencingEpoch(context.Background(), request, 2); err != nil {
		t.Fatalf("publish successor fencing barrier: %v", err)
	}
	close(delayed.continueCommit)
	if err := <-result; !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("delayed epoch-1 mutation error=%v, want stale fencing epoch", err)
	}

	observed, err := bridge.ObserveMutation(context.Background(), request, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if observed != *mutation.ExpectedBefore {
		t.Fatalf("delayed former owner changed Host state: %+v", observed)
	}
	ledger.mu.Lock()
	epoch, effects, receipts := ledger.epochs[atomicLedgerOperationScope(request)], ledger.effects, len(ledger.receipts)
	ledger.mu.Unlock()
	if epoch != 2 || effects != 0 || receipts != 0 {
		t.Fatalf("Host after delayed stale request: epoch=%d effects=%d receipts=%d; want 2, 0, 0", epoch, effects, receipts)
	}
}


func TestAtomicFencedHostLedgerRejectsIdempotencyKeyReuseAcrossMutationSemantics(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-semantic-digest")
	base := atomicLedgerMutation(t, 1, "sheet9!A1", "before", "after")

	changedBefore, err := NewHostArgumentTransactionStateCondition(true, []byte("different-before"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(*HostArgumentTransactionMutation)
	}{
		{
			name: "target identity",
			edit: func(m *HostArgumentTransactionMutation) { m.LocationIdentity = "sheet9!B1" },
		},
		{
			name: "expected before",
			edit: func(m *HostArgumentTransactionMutation) { m.ExpectedBefore = &changedBefore },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ledger := newAtomicFencedHostLedgerFixture()
			ledger.seed(request, base, *base.ExpectedBefore)
			bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(ledger)
			if err != nil {
				t.Fatal(err)
			}
			if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, base, 5); err != nil {
				t.Fatalf("initial mutation: %v", err)
			}

			changed := base
			tc.edit(&changed)
			err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, changed, 5)
			if err == nil {
				t.Fatal("same idempotency key with changed mutation semantics was accepted")
			}
			if ledger.effects != 1 || len(ledger.receipts) != 1 {
				t.Fatalf("semantic key conflict changed durable outcome: effects=%d receipts=%d", ledger.effects, len(ledger.receipts))
			}
			ledger.mu.Lock()
			epoch := ledger.epochs[atomicLedgerOperationScope(request)]
			state := ledger.states[atomicLedgerLocationKey(request, base)]
			ledger.mu.Unlock()
			if epoch != 5 {
				t.Fatalf("rejected semantic key conflict advanced epoch to %d, want 5", epoch)
			}
			if state != *base.ExpectedAfter {
				t.Fatalf("rejected semantic key conflict changed original target: %+v", state)
			}
		})
	}
}


// cancelAfterHostCommitAdapter models a transport/cancellation race where
// the Host durably commits, but the caller loses the success response.
type cancelAfterHostCommitAdapter struct {
	*atomicFencedHostLedgerFixture
	cancel context.CancelFunc
}

func (a *cancelAfterHostCommitAdapter) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	if err := a.atomicFencedHostLedgerFixture.ApplyMutationWithIdempotencyKeyAndFencingEpoch(ctx, request, mutation, key, epoch); err != nil {
		return err
	}
	a.cancel()
	return nil
}

func TestAtomicFencedHostLedgerReplaysAfterCommitResponseCancellation(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-host-ledger-commit-response-cancel")
	mutation := atomicLedgerMutation(t, 1, "sheet10!A1", "before", "after")
	ledger := newAtomicFencedHostLedgerFixture()
	ledger.seed(request, mutation, *mutation.ExpectedBefore)

	ctx, cancel := context.WithCancel(context.Background())
	adapter := &cancelAfterHostCommitAdapter{
		atomicFencedHostLedgerFixture: ledger,
		cancel: cancel,
	}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(adapter)
	if err != nil {
		t.Fatal(err)
	}

	err = bridge.ApplyMutationWithFencingEpoch(ctx, request, mutation, 12)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("first call error=%v, want context cancellation after Host commit", err)
	}

	// The caller cannot know whether the Host committed. A fresh context and
	// the exact same idempotency key must recover the committed outcome.
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 12); err != nil {
		t.Fatalf("same-key replay after ambiguous response: %v", err)
	}
	observed, err := bridge.ObserveMutation(context.Background(), request, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if observed != *mutation.ExpectedAfter {
		t.Fatalf("replayed Host state=%+v, want ExpectedAfter", observed)
	}
	ledger.mu.Lock()
	effects, receipts, epoch := ledger.effects, len(ledger.receipts), ledger.epochs[atomicLedgerOperationScope(request)]
	ledger.mu.Unlock()
	if effects != 1 || receipts != 1 || epoch != 12 {
		t.Fatalf("after ambiguous commit replay: effects=%d receipts=%d epoch=%d; want 1, 1, 12", effects, receipts, epoch)
	}
}
