package govba

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

var _ HostArgumentTransactionFencedMutationAdapter = (*batchMutationTestAdapter)(nil)

// This is the minimum behavioral contract expected of every Host implementation
// used by lease-backed mutation recovery. Epoch acceptance and compare-and-apply
// must share one atomic Host-side boundary.
func TestFencedMutationAdapterRejectsStaleEpochBeforeApplying(t *testing.T) {
	first := newBatchMutation(1, "before-1", "after-1")
	second := newBatchMutation(2, "before-2", "after-2")
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{
			1: *first.ExpectedBefore,
			2: *second.ExpectedBefore,
		},
	}
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "fenced-adapter-stale-epoch")

	if err := adapter.ApplyMutationWithFencingEpoch(ctx, request, first, 2); err != nil {
		t.Fatalf("apply epoch 2: %v", err)
	}
	if err := adapter.ApplyMutationWithFencingEpoch(ctx, request, second, 1); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("stale epoch apply error=%v; want stale fencing epoch", err)
	}
	if !reflect.DeepEqual(adapter.states[2], *second.ExpectedBefore) {
		t.Fatalf("stale epoch changed Host state: got %+v, want before state", adapter.states[2])
	}
	if adapter.attempts[2] != 0 {
		t.Fatalf("stale epoch reached mutation implementation %d times; want 0", adapter.attempts[2])
	}
	if adapter.acceptedEpochs[request.DomainIdentity+"\x00"+string(request.OperationID)] != 2 {
		t.Fatal("stale epoch changed the accepted Host fencing epoch")
	}
}

// A retry with the current epoch must converge on ExpectedAfter without
// applying the same Host effect twice.
func TestFencedMutationAdapterSameEpochRetryIsIdempotent(t *testing.T) {
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "fenced-adapter-same-epoch-retry")

	for attempt := 0; attempt < 2; attempt++ {
		if err := adapter.ApplyMutationWithFencingEpoch(ctx, request, mutation, 7); err != nil {
			t.Fatalf("attempt %d: %v", attempt+1, err)
		}
	}
	if !reflect.DeepEqual(adapter.states[1], *mutation.ExpectedAfter) {
		t.Fatalf("final Host state=%+v; want ExpectedAfter", adapter.states[1])
	}
	if adapter.attempts[1] != 2 {
		t.Fatalf("adapter attempts=%d; want two idempotent observations", adapter.attempts[1])
	}
	if len(adapter.applied) != 1 || adapter.applied[0] != 1 {
		t.Fatalf("Host effects=%v; want exactly one application", adapter.applied)
	}
}
