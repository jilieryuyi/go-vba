package govba

import (
	"context"
	"errors"
	"reflect"
	"path/filepath"
	"testing"
)

var _ HostArgumentTransactionFencedMutationAdapter = (*batchMutationTestAdapter)(nil)
var _ HostArgumentTransactionLeaseFencedMutationAdapter = (*batchMutationTestAdapter)(nil)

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
	stale := hostArgumentTransactionFencedMutationAdapter{adapter: adapter, fence: HostArgumentTransactionMutationFence{OwnershipToken: "owner-1", FencingEpoch: 1}}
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


type handoffDuringHighWaterRead struct {
	store *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore
	request HostArgumentTransactionOperationRequest
	first HostArgumentTransactionMutationBatchRecoveryLease
	second HostArgumentTransactionMutationBatchRecoveryLease
	once bool
}

func (h *handoffDuringHighWaterRead) CurrentFencingEpoch(ctx context.Context, request HostArgumentTransactionOperationRequest) (uint64, error) {
	epoch, err := h.store.CurrentFencingEpoch(ctx, request)
	if err != nil { return 0, err }
	if !h.once {
		h.once = true
		if err := h.first.Release(); err != nil { return 0, err }
		h.second, err = h.store.Acquire(ctx, h.request)
		if err != nil { return 0, err }
	}
	return epoch, nil
}

func TestReceiptHandoffRaceConvergesWhenNewOwnerUpgradesStaleApplyingReceipt(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "receipt-handoff-race-convergence")
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	first, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstToken := first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	handoff := &handoffDuringHighWaterRead{store: leaseStore, request: request, first: first}
	guard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: handoff, leaseValidator: leaseStore,
		token: firstToken, epoch: firstEpoch,
	}
	staleApplying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, Sequence: 1,
		RecoveryFencingEpoch: firstEpoch, State: HostArgumentTransactionMutationReceiptApplying,
	}
	// The lease validator succeeds for owner 1. The high-water read then
	// returns epoch 1 while simulating owner 1's release and owner 2's acquire,
	// reproducing a handoff immediately after preflight validation.
	if err := guard.Save(ctx, request, staleApplying); err != nil {
		t.Fatalf("in-flight epoch-1 receipt publication: %v", err)
	}
	if handoff.second == nil { t.Fatal("handoff did not acquire successor lease") }
	defer handoff.second.Release()
	secondEpoch := handoff.second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch != 2 { t.Fatalf("successor epoch=%d; want 2", secondEpoch) }

	successor := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: handoff.second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken(),
		epoch: secondEpoch,
	}
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	leaseBoundAdapter := hostArgumentTransactionFencedMutationAdapter{
		adapter: adapter,
		fence:   HostArgumentTransactionMutationFence{OwnershipToken: "owner-2", FencingEpoch: secondEpoch},
	}
	recovered, err := ReconcileHostArgumentTransactionMutation(ctx, successor, request, mutation, leaseBoundAdapter)
	if err != nil { t.Fatalf("successor recovery from stale Applying receipt: %v", err) }
	if recovered.State != HostArgumentTransactionMutationReceiptApplied || recovered.RecoveryFencingEpoch != secondEpoch {
		t.Fatalf("recovered receipt=%+v; want Applied at successor epoch %d", recovered, secondEpoch)
	}
	if !reflect.DeepEqual(adapter.states[1], *mutation.ExpectedAfter) {
		t.Fatalf("Host state=%+v; want ExpectedAfter", adapter.states[1])
	}
	persisted, err := receiptStore.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if persisted.RecoveryFencingEpoch != secondEpoch || persisted.State != HostArgumentTransactionMutationReceiptApplied {
		t.Fatalf("persisted receipt=%+v; want Applied at successor epoch %d", persisted, secondEpoch)
	}
}


func TestReceiptAndHostRecoveryConvergeAcrossStoreReopenAfterHostEffect(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "receipt-host-reopen-after-effect")
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receiptRoot := filepath.Join(root, "receipts")
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	first, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstToken := first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	firstGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: firstToken, epoch: firstEpoch,
	}
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, Sequence: 1,
		RecoveryFencingEpoch: firstEpoch, State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, firstGuard, request, applying); err != nil {
		t.Fatalf("persist initial Applying receipt: %v", err)
	}
	if err := adapter.ApplyMutationWithFencingEpoch(ctx, request, mutation, firstEpoch); err != nil {
		t.Fatalf("simulate Host effect before process crash: %v", err)
	}
	if !reflect.DeepEqual(adapter.states[1], *mutation.ExpectedAfter) {
		t.Fatalf("simulated Host state=%+v; want ExpectedAfter", adapter.states[1])
	}
	if err := first.Release(); err != nil { t.Fatal(err) }

	// Reopen the durable journal as a new process would, then recover under
	// the successor's epoch. Host already contains the effect, so no replay
	// is permitted even though the durable receipt still says Applying.
	reopenedReceiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	second, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer second.Release()
	secondToken := second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch <= firstEpoch { t.Fatalf("successor epoch=%d; first epoch=%d", secondEpoch, firstEpoch) }
	secondGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: reopenedReceiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: secondToken, epoch: secondEpoch,
	}
	successorAdapter := hostArgumentTransactionFencedMutationAdapter{adapter: adapter, fence: HostArgumentTransactionMutationFence{OwnershipToken: "owner-2", FencingEpoch: secondEpoch}}
	recovered, err := ReconcileHostArgumentTransactionMutation(ctx, secondGuard, request, mutation, successorAdapter)
	if err != nil { t.Fatalf("recover after journal reopen: %v", err) }
	if recovered.State != HostArgumentTransactionMutationReceiptApplied || recovered.RecoveryFencingEpoch != secondEpoch {
		t.Fatalf("recovered receipt=%+v; want Applied at epoch %d", recovered, secondEpoch)
	}
	if len(adapter.applied) != 1 || adapter.applied[0] != mutation.Sequence {
		t.Fatalf("Host effective mutations=%v; want exactly the original effect", adapter.applied)
	}
	if adapter.attempts[mutation.Sequence] != 1 {
		t.Fatalf("Host mutation attempts=%d; want no replay after recovery", adapter.attempts[mutation.Sequence])
	}
	persisted, err := reopenedReceiptStore.Load(ctx, request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptApplied || persisted.RecoveryFencingEpoch != secondEpoch {
		t.Fatalf("reopened durable receipt=%+v; want Applied at epoch %d", persisted, secondEpoch)
	}
}


func TestApplyingReceiptRecoversAfterReopenWhenHostEffectNeverStarted(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "receipt-host-reopen-before-effect")
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receiptRoot := filepath.Join(root, "receipts")
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }

	first, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	mutation := newBatchMutation(1, "before", "after")
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, Sequence: mutation.Sequence,
		RecoveryFencingEpoch: firstEpoch, State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
	}
	firstGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken(),
		epoch: firstEpoch,
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, firstGuard, request, applying); err != nil {
		t.Fatalf("persist Applying before simulated crash: %v", err)
	}
	// No Host adapter call is made by worker 1: the process dies after recording
	// intent but before crossing the Host mutation boundary.
	if err := first.Release(); err != nil { t.Fatal(err) }

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	second, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer second.Release()
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch <= firstEpoch { t.Fatalf("successor epoch=%d; first epoch=%d", secondEpoch, firstEpoch) }
	secondGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: reopened, highWater: leaseStore, leaseValidator: leaseStore,
		token: second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken(),
		epoch: secondEpoch,
	}
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{mutation.Sequence: *mutation.ExpectedBefore},
	}
	successorAdapter := hostArgumentTransactionFencedMutationAdapter{adapter: adapter, fence: HostArgumentTransactionMutationFence{OwnershipToken: "owner-2", FencingEpoch: secondEpoch}}
	got, err := ReconcileHostArgumentTransactionMutation(ctx, secondGuard, request, mutation, successorAdapter)
	if err != nil { t.Fatalf("successor recovery before Host effect: %v", err) }
	if got.State != HostArgumentTransactionMutationReceiptApplied || got.RecoveryFencingEpoch != secondEpoch {
		t.Fatalf("recovered receipt=%+v; want Applied at epoch %d", got, secondEpoch)
	}
	if adapter.attempts[mutation.Sequence] != 1 || len(adapter.applied) != 1 {
		t.Fatalf("Host attempts=%d applied=%v; want exactly one successor write", adapter.attempts[mutation.Sequence], adapter.applied)
	}
	if !reflect.DeepEqual(adapter.states[mutation.Sequence], *mutation.ExpectedAfter) {
		t.Fatalf("Host state=%+v; want ExpectedAfter", adapter.states[mutation.Sequence])
	}
	persisted, err := reopened.Load(ctx, request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptApplied || persisted.RecoveryFencingEpoch != secondEpoch {
		t.Fatalf("reopened receipt=%+v; want Applied at epoch %d", persisted, secondEpoch)
	}
}


func TestTerminalConflictReceiptIsNotSilentlyReopenedBySuccessor(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "terminal-conflict-successor-policy")
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	first, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	firstGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken(), epoch: firstEpoch,
	}
	mutation := newBatchMutation(1, "before", "after")
	external, _ := NewHostArgumentTransactionStateCondition(true, []byte("external"))
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, Sequence: 1, RecoveryFencingEpoch: firstEpoch,
		State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, firstGuard, request, applying); err != nil { t.Fatal(err) }
	conflict := applying
	conflict.State = HostArgumentTransactionMutationReceiptConflictState
	conflict.ObservedState = &external
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, firstGuard, request, conflict); err != nil { t.Fatal(err) }
	if err := first.Release(); err != nil { t.Fatal(err) }

	second, err := leaseStore.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer second.Release()
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	secondGuard := hostArgumentTransactionEpochGuardedReceiptStore{
		store: receiptStore, highWater: leaseStore, leaseValidator: leaseStore,
		token: second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken(), epoch: secondEpoch,
	}
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	successorAdapter := hostArgumentTransactionFencedMutationAdapter{adapter: adapter, fence: HostArgumentTransactionMutationFence{OwnershipToken: "owner-2", FencingEpoch: secondEpoch}}
	got, err := ReconcileHostArgumentTransactionMutation(ctx, secondGuard, request, mutation, successorAdapter)
	if err != nil { t.Fatalf("terminal conflict should remain a readable fail-closed result: %v", err) }
	if got.State != HostArgumentTransactionMutationReceiptConflictState || got.RecoveryFencingEpoch != firstEpoch {
		t.Fatalf("terminal receipt=%+v; want immutable Conflict at original epoch %d", got, firstEpoch)
	}
	if adapter.attempts[1] != 0 || len(adapter.applied) != 0 {
		t.Fatalf("successor attempted Host writes: attempts=%d applied=%v", adapter.attempts[1], adapter.applied)
	}
	persisted, err := receiptStore.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if !sameHostArgumentTransactionMutationReceipt(persisted, conflict) {
		t.Fatalf("terminal conflict changed during successor recovery: %+v", persisted)
	}
}


func TestFencedMutationAdapterRejectsWrongTokenAtSameEpoch(t *testing.T) {
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	request := newCoordinatorTestRequest(t, "fenced-adapter-token-binding")
	ctx := context.Background()
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "successor-token", 2); err != nil {
		t.Fatalf("successor mutation: %v", err)
	}
	stateAfterSuccessor := adapter.states[1]
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "former-owner-token", 2); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("same-epoch wrong-token error=%v; want stale owner rejection", err)
	}
	if !reflect.DeepEqual(adapter.states[1], stateAfterSuccessor) {
		t.Fatalf("wrong token changed Host state: got %+v, want %+v", adapter.states[1], stateAfterSuccessor)
	}
	if len(adapter.applied) != 1 { t.Fatalf("Host effects=%v; want only successor effect", adapter.applied) }
}
