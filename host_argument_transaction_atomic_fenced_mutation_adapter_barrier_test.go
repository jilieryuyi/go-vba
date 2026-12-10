package govba

import (
	"context"
	"errors"
	"testing"
)

// cancelAfterFencingBarrierAdapter models a Host that durably publishes the
// epoch and then observes caller cancellation before the bridge returns.
type cancelAfterFencingBarrierAdapter struct {
	*explicitIdempotencyFencedMutationAdapterFixture
	cancel context.CancelFunc
}

func (a *cancelAfterFencingBarrierAdapter) AdvanceFencingEpoch(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	epoch uint64,
) error {
	if err := a.explicitIdempotencyFencedMutationAdapterFixture.AdvanceFencingEpoch(ctx, request, epoch); err != nil {
		return err
	}
	a.cancel()
	return nil
}

func TestAtomicFencedMutationBridgePropagatesPostBarrierCancellation(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-post-barrier-cancel")
	ctx, cancel := context.WithCancel(context.Background())
	fixture := &cancelAfterFencingBarrierAdapter{
		explicitIdempotencyFencedMutationAdapterFixture: &explicitIdempotencyFencedMutationAdapterFixture{},
		cancel: cancel,
	}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil {
		t.Fatal(err)
	}

	err = bridge.AdvanceFencingEpoch(ctx, request, 23)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("post-barrier cancellation error=%v, want context.Canceled", err)
	}
	if fixture.advanceEpoch != 23 {
		t.Fatalf("Host fencing epoch=%d, want 23 despite caller cancellation", fixture.advanceEpoch)
	}
}

func TestAtomicFencedMutationBridgeRejectsInvalidBarrierBeforeHostCall(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-fenced-invalid-barrier")
	fixture := &explicitIdempotencyFencedMutationAdapterFixture{}
	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(fixture)
	if err != nil {
		t.Fatal(err)
	}

	if err := bridge.AdvanceFencingEpoch(nil, request, 1); err == nil {
		t.Fatal("nil context accepted")
	}
	if err := bridge.AdvanceFencingEpoch(context.Background(), request, 0); err == nil {
		t.Fatal("zero fencing epoch accepted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := bridge.AdvanceFencingEpoch(cancelled, request, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled barrier error=%v, want context.Canceled", err)
	}
	if fixture.advanceEpoch != 0 {
		t.Fatalf("invalid barrier inputs reached Host: epoch=%d, want zero", fixture.advanceEpoch)
	}
}
