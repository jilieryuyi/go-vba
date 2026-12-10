package govba

import (
	"context"
	"errors"
	"testing"
)

type explicitIdempotencyFencedMutationAdapterFixture struct {
	observed HostArgumentTransactionStateCondition
	observeCalls int
	applyCalls int
	gotKey string
	gotEpoch uint64
	gotRequest HostArgumentTransactionOperationRequest
	gotMutation HostArgumentTransactionMutation
	applyErr error
	afterApply func()
}

func (a *explicitIdempotencyFencedMutationAdapterFixture) ObserveMutation(
	_ context.Context,
	_ HostArgumentTransactionOperationRequest,
	_ HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	a.observeCalls++
	return a.observed, nil
}

func (a *explicitIdempotencyFencedMutationAdapterFixture) ApplyMutationWithIdempotencyKeyAndFencingEpoch(
	_ context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	epoch uint64,
) error {
	a.applyCalls++
	a.gotKey = key
	a.gotEpoch = epoch
	a.gotRequest = request
	a.gotMutation = mutation
	if a.afterApply != nil { a.afterApply() }
	return a.applyErr
}

var _ HostArgumentTransactionAtomicFencedMutationAdapter = (*explicitIdempotencyFencedMutationAdapterFixture)(nil)

func TestAtomicFencedMutationBridgePassesStableIdempotencyKeyAndEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-adapter-key")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	mutation := HostArgumentTransactionMutation{Sequence: 9, ExpectedBefore: &before, ExpectedAfter: &after}
	fixture := &explicitIdempotencyFencedMutationAdapterFixture{observed: before}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil { t.Fatal(err) }

	observed, err := bridge.ObserveMutation(context.Background(), request, mutation)
	if err != nil { t.Fatal(err) }
	if observed != before || fixture.observeCalls != 1 { t.Fatalf("observe result=%+v calls=%d", observed, fixture.observeCalls) }

	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 17); err != nil {
		t.Fatal(err)
	}
	wantKey, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { t.Fatal(err) }
	if fixture.gotKey != wantKey {
		t.Fatalf("Host idempotency key=%q, want %q", fixture.gotKey, wantKey)
	}
	if fixture.gotEpoch != 17 || fixture.applyCalls != 1 {
		t.Fatalf("Host apply epoch=%d calls=%d; want epoch 17 and one call", fixture.gotEpoch, fixture.applyCalls)
	}
	if fixture.gotRequest.OperationID != request.OperationID ||
		fixture.gotRequest.Fingerprint != request.Fingerprint ||
		fixture.gotMutation.Sequence != mutation.Sequence {
		t.Fatal("bridge changed the operation identity or mutation sequence")
	}
}

func TestAtomicFencedMutationBridgeRejectsInvalidKeyInputsBeforeHostApply(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-adapter-invalid")
	fixture := &explicitIdempotencyFencedMutationAdapterFixture{}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil { t.Fatal(err) }

	invalidMutation := HostArgumentTransactionMutation{}
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, invalidMutation, 3); err == nil {
		t.Fatal("zero-sequence mutation accepted")
	}
	before, stateErr := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if stateErr != nil { t.Fatal(stateErr) }
	after, stateErr := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if stateErr != nil { t.Fatal(stateErr) }
	validKeyMutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	if err := bridge.ApplyMutationWithFencingEpoch(context.Background(), request, validKeyMutation, 0); err == nil {
		t.Fatal("zero fencing epoch accepted")
	}
	if fixture.applyCalls != 0 {
		t.Fatalf("invalid inputs reached Host apply %d times", fixture.applyCalls)
	}

	_, err = NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(nil)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("nil adapter error=%v, want invalid transaction", err)
	}
}

func TestAtomicFencedMutationBridgePropagatesHostReceiptError(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-adapter-host-error")
	fixture := &explicitIdempotencyFencedMutationAdapterFixture{applyErr: errors.New("host receipt commit failed")}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil { t.Fatal(err) }
	before, stateErr := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if stateErr != nil { t.Fatal(stateErr) }
	after, stateErr := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if stateErr != nil { t.Fatal(stateErr) }
	mutation := HostArgumentTransactionMutation{Sequence: 2, ExpectedBefore: &before, ExpectedAfter: &after}
	err = bridge.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 5)
	if !errors.Is(err, fixture.applyErr) {
		t.Fatalf("bridge error=%v, want original Host receipt error", err)
	}
	if fixture.applyCalls != 1 { t.Fatalf("Host apply calls=%d, want 1", fixture.applyCalls) }
}


func TestAtomicFencedMutationBridgeRejectsInvalidObserveInputsBeforeHostRead(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-observe-validation")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	fixture := &explicitIdempotencyFencedMutationAdapterFixture{observed: before}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil { t.Fatal(err) }

	if _, err := bridge.ObserveMutation(nil, request, mutation); err == nil {
		t.Fatal("nil context accepted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := bridge.ObserveMutation(cancelled, request, mutation); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled context error=%v, want context.Canceled", err)
	}
	if _, err := bridge.ObserveMutation(context.Background(), request, HostArgumentTransactionMutation{Sequence: 1}); err == nil {
		t.Fatal("incomplete mutation accepted")
	}
	if fixture.observeCalls != 0 {
		t.Fatalf("invalid observe inputs reached Host %d times", fixture.observeCalls)
	}
}

func TestAtomicFencedMutationBridgeValidatesObservedStateAndPostApplyCancellation(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-post-apply-cancel")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}

	invalidObservation := &explicitIdempotencyFencedMutationAdapterFixture{
		observed: HostArgumentTransactionStateCondition{Exists: true, SHA256: "invalid"},
	}
	invalidBridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(invalidObservation)
	if err != nil { t.Fatal(err) }
	if _, err := invalidBridge.ObserveMutation(context.Background(), request, mutation); err == nil {
		t.Fatal("invalid Host observed state accepted")
	}

	ctx, cancel := context.WithCancel(context.Background())
	fixture := &explicitIdempotencyFencedMutationAdapterFixture{afterApply: cancel}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil { t.Fatal(err) }
	err = bridge.ApplyMutationWithFencingEpoch(ctx, request, mutation, 4)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("post-apply cancellation error=%v, want context.Canceled", err)
	}
	if fixture.applyCalls != 1 {
		t.Fatalf("Host apply calls=%d, want one completed Host call", fixture.applyCalls)
	}
}


func TestAtomicFencedAdapterBridgeRejectsUnfencedApply(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-bridge-unfenced-apply")
	mutation := newBatchMutation(1, "before", "after")
	host := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(host)
	if err != nil { t.Fatal(err) }
	err = bridge.ApplyMutation(context.Background(), request, mutation)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("unfenced ApplyMutation error=%v, want fail-closed invalid transaction", err)
	}
	if len(host.applied) != 0 {
		t.Fatalf("unfenced bridge caused Host effects=%v, want none", host.applied)
	}
}
