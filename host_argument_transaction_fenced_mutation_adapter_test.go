package govba

import (
	"context"
	"errors"
	"reflect"\n\t"path/filepath"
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

func TestLeaseBoundAdapterRejectsDelayedEpochAfterSuccessorAccepted(t *testing.T) {
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	request := newCoordinatorTestRequest(t, "fenced-adapter-owner-handoff")
	ctx := context.Background()

	// The successor reaches the Host boundary first and establishes epoch 2.
	if err := adapter.ApplyMutationWithFencingEpoch(ctx, request, mutation, 2); err != nil {
		t.Fatalf("successor epoch 2 apply: %v", err)
	}
	stateAfterSuccessor := adapter.states[1]
	appliedAfterSuccessor := len(adapter.applied)

	// A delayed worker still carries its immutable epoch-1 lease-bound adapter.
	stale := hostArgumentTransactionLeaseBoundMutationAdapter{fenced: adapter, epoch: 1}
	if err := stale.ApplyMutation(ctx, request, mutation); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("delayed epoch-1 apply error=%v; want stale fencing epoch", err)
	}
	if !reflect.DeepEqual(adapter.states[1], stateAfterSuccessor) {
		t.Fatalf("stale worker changed Host state: got %+v, want %+v", adapter.states[1], stateAfterSuccessor)
	}
	if len(adapter.applied) != appliedAfterSuccessor {
		t.Fatalf("stale worker caused another Host effect: before=%d after=%d", appliedAfterSuccessor, len(adapter.applied))
	}
}

func TestEpochGuardedReceiptStoreRejectsDelayedOwnerAfterHandoff(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "receipt-guard-owner-handoff")
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	first, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstToken := first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if firstEpoch != 1 { t.Fatalf("first epoch=%d; want 1", firstEpoch) }
	if err := first.Release(); err != nil { t.Fatal(err) }

	second, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer second.Release()
	secondToken := second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch != 2 { t.Fatalf("successor epoch=%d; want 2", secondEpoch) }

	guard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore,
		highWater: leaseStore,
		leaseValidator: leaseStore,
		token: firstToken,
		epoch: firstEpoch,
	}
	receipt := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: firstEpoch,
		State: HostArgumentTransactionMutationReceiptApplying,
	}
	if err := guard.Save(ctx, request, receipt); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale receipt save error=%v; want stale epoch rejection", err)
	}
	if _, err := receiptStore.Load(ctx, request, 1); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("stale owner published a receipt: load error=%v", err)
	}
	if err := leaseStore.ValidateActiveRecoveryLease(ctx, request, secondToken, secondEpoch); err != nil {
		t.Fatalf("successor lease invalid after stale receipt attempt: %v", err)
	}
}
