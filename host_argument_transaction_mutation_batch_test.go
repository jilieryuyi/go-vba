package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

type batchMutationTestAdapter struct {
	states map[uint64]HostArgumentTransactionStateCondition
	applied []uint64
	attempts map[uint64]int
	failOnce map[uint64]bool
	leaseEpochs []uint64
	leaseTokens []string
	acceptedEpochs map[string]uint64
	acceptedTokens map[string]string
}

func (a *batchMutationTestAdapter) ObserveMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	return a.states[mutation.Sequence], nil
}

func (a *batchMutationTestAdapter) ApplyMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	if a.attempts == nil { a.attempts = make(map[uint64]int) }
	a.attempts[mutation.Sequence]++
	if a.failOnce != nil && a.failOnce[mutation.Sequence] {
		delete(a.failOnce, mutation.Sequence)
		return errors.New("simulated no-effect interruption")
	}
	state := a.states[mutation.Sequence]
	if state == *mutation.ExpectedAfter {
		return nil
	}
	if state != *mutation.ExpectedBefore {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	a.states[mutation.Sequence] = *mutation.ExpectedAfter
	a.applied = append(a.applied, mutation.Sequence)
	return nil
}

func (a *batchMutationTestAdapter) AdvanceFencingEpoch(
	_ context.Context,
	request HostArgumentTransactionOperationRequest,
	epoch uint64,
) error {
	if epoch == 0 {
		return ErrInvalidHostArgumentTransaction
	}
	key := request.DomainIdentity + "\x00" + string(request.OperationID)
	if a.acceptedEpochs == nil {
		a.acceptedEpochs = make(map[string]uint64)
	}
	if epoch < a.acceptedEpochs[key] {
		return ErrHostArgumentTransactionMutationStaleFencingEpoch
	}
	if epoch > a.acceptedEpochs[key] {
		a.acceptedEpochs[key] = epoch
	}
	return nil
}

func (a *batchMutationTestAdapter) ApplyMutationWithFencingEpoch(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, epoch uint64) error {
	if epoch == 0 { return ErrInvalidHostArgumentTransaction }
	key := request.DomainIdentity + "\x00" + string(request.OperationID)
	if a.acceptedEpochs == nil { a.acceptedEpochs = make(map[string]uint64) }
	if epoch < a.acceptedEpochs[key] { return ErrHostArgumentTransactionMutationStaleFencingEpoch }
	if epoch > a.acceptedEpochs[key] { a.acceptedEpochs[key] = epoch }
	a.leaseEpochs = append(a.leaseEpochs, epoch)
	return a.ApplyMutation(ctx, request, mutation)
}

func (a *batchMutationTestAdapter) ApplyMutationWithLease(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, token string, epoch uint64) error {
	if token == "" || epoch == 0 { return ErrInvalidHostArgumentTransaction }
	key := request.DomainIdentity + "\x00" + string(request.OperationID)
	if a.acceptedEpochs == nil { a.acceptedEpochs = make(map[string]uint64) }
	if a.acceptedTokens == nil { a.acceptedTokens = make(map[string]string) }
	if epoch < a.acceptedEpochs[key] { return ErrHostArgumentTransactionMutationStaleFencingEpoch }
	if epoch == a.acceptedEpochs[key] && a.acceptedTokens[key] != "" && a.acceptedTokens[key] != token {
		return ErrHostArgumentTransactionMutationStaleFencingEpoch
	}
	if epoch > a.acceptedEpochs[key] {
		a.acceptedEpochs[key] = epoch
		a.acceptedTokens[key] = token
	}
	a.leaseEpochs = append(a.leaseEpochs, epoch)
	a.leaseTokens = append(a.leaseTokens, token)
	return a.ApplyMutation(ctx, request, mutation)
}

func newBatchMutation(sequence uint64, before, after string, dependencies ...uint64) HostArgumentTransactionMutation {
	b, _ := NewHostArgumentTransactionStateCondition(true, []byte(before))
	a, _ := NewHostArgumentTransactionStateCondition(true, []byte(after))
	return HostArgumentTransactionMutation{Sequence: sequence, ExpectedBefore: &b, ExpectedAfter: &a, DependsOn: dependencies}
}

func TestMutationBatchReconcilesInOrderAndPersistsEachReceipt(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-ordered")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "one-before", "one-after"),
		newBatchMutation(2, "two-before", "two-after", 1),
		newBatchMutation(3, "three-before", "three-after", 1, 2),
	}
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{
		1: *mutations[0].ExpectedBefore,
		2: *mutations[1].ExpectedBefore,
		3: *mutations[2].ExpectedBefore,
	}}
	receipts, err := ReconcileHostArgumentTransactionMutations(ctx, store, request, mutations, adapter)
	if err != nil { t.Fatal(err) }
	if len(receipts) != 3 || len(adapter.applied) != 3 {
		t.Fatalf("receipts=%d applied=%v; want three receipts and three applications", len(receipts), adapter.applied)
	}
	for i, mutation := range mutations {
		if receipts[i].Sequence != mutation.Sequence || receipts[i].State != HostArgumentTransactionMutationReceiptApplied {
			t.Fatalf("receipt[%d]=%+v; want Applied sequence %d", i, receipts[i], mutation.Sequence)
		}
		persisted, loadErr := store.Load(ctx, request, mutation.Sequence)
		if loadErr != nil { t.Fatal(loadErr) }
		if persisted.State != HostArgumentTransactionMutationReceiptApplied {
			t.Fatalf("persisted receipt %d = %+v; want Applied", mutation.Sequence, persisted)
		}
	}
}

func TestMutationBatchStopsAfterConflictAndDoesNotRunDependents(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-conflict-stop")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
		newBatchMutation(2, "dependent-before", "dependent-after", 1),
	}
	external, _ := NewHostArgumentTransactionStateCondition(true, []byte("external"))
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{
		1: external,
		2: *mutations[1].ExpectedBefore,
	}}
	receipts, err := ReconcileHostArgumentTransactionMutations(ctx, store, request, mutations, adapter)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("batch error = %v; want mutation conflict", err)
	}
	if len(receipts) != 1 || receipts[0].State != HostArgumentTransactionMutationReceiptConflictState {
		t.Fatalf("receipts = %+v; want only first Conflict receipt", receipts)
	}
	if len(adapter.applied) != 0 {
		t.Fatalf("applied sequences = %v; conflict must stop the batch", adapter.applied)
	}
	if _, err := store.Load(ctx, request, 2); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("dependent receipt load error = %v; want not found", err)
	}
}

func TestMutationBatchRejectsMissingOrUnorderedDependenciesBeforeHostAccess(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-invalid-dependency")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	first := newBatchMutation(2, "before", "after")
	second := newBatchMutation(3, "before-2", "after-2", 1)
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{}}
	if _, err := ReconcileHostArgumentTransactionMutations(ctx, store, request, []HostArgumentTransactionMutation{first, second}, adapter); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("missing dependency error = %v; want invalid payload", err)
	}
	if len(adapter.applied) != 0 {
		t.Fatalf("Host was mutated for invalid batch: %v", adapter.applied)
	}
}


func TestMutationBatchResumesAfterInterruptedStepWithoutReapplyingCompletedSteps(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-resume")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "first-before", "first-after"),
		newBatchMutation(2, "second-before", "second-after", 1),
		newBatchMutation(3, "third-before", "third-after", 2),
	}
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{
			1: *mutations[0].ExpectedBefore,
			2: *mutations[1].ExpectedBefore,
			3: *mutations[2].ExpectedBefore,
		},
		failOnce: map[uint64]bool{2: true},
	}
	if receipts, runErr := ReconcileHostArgumentTransactionMutations(ctx, store, request, mutations, adapter); runErr == nil {
		t.Fatalf("first batch run unexpectedly succeeded: %+v", receipts)
	}
	first, err := store.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	second, err := store.Load(ctx, request, 2)
	if err != nil { t.Fatal(err) }
	if first.State != HostArgumentTransactionMutationReceiptApplied || second.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("after interruption: first=%s second=%s; want Applied/Applying", first.State, second.State)
	}
	if _, err := store.Load(ctx, request, 3); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("third receipt exists before resume: %v", err)
	}

	receipts, err := ReconcileHostArgumentTransactionMutations(ctx, store, request, mutations, adapter)
	if err != nil { t.Fatal(err) }
	if len(receipts) != 3 { t.Fatalf("resumed receipts=%d; want 3", len(receipts)) }
	if adapter.attempts[1] != 1 {
		t.Fatalf("first mutation Apply attempts=%d; completed step must not be replayed", adapter.attempts[1])
	}
	if adapter.attempts[2] != 2 || adapter.attempts[3] != 1 {
		t.Fatalf("Apply attempts=%v; want seq1=1 seq2=2 seq3=1", adapter.attempts)
	}
	for _, receipt := range receipts {
		if receipt.State != HostArgumentTransactionMutationReceiptApplied {
			t.Fatalf("resumed receipt not Applied: %+v", receipt)
		}
	}
}

func TestBatchMutationHostAdapterRejectsDelayedStaleEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "host-rejects-stale-epoch")
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	if err := adapter.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 9); err != nil { t.Fatal(err) }
	if err := adapter.ApplyMutationWithFencingEpoch(context.Background(), request, mutation, 8); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("stale epoch apply error=%v; want stale fencing rejection", err)
	}
	if adapter.attempts[1] != 1 { t.Fatalf("stale epoch reached mutation body: attempts=%d", adapter.attempts[1]) }
}

func TestMutationRecoveryUpgradesApplyingReceiptToNewOwnerEpoch(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "receipt-upgrade-new-owner")
	mutation := newBatchMutation(1, "before", "after")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	initial := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: 1,
		State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, initial); err != nil { t.Fatal(err) }
	host := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	adapter := hostArgumentTransactionFencedMutationAdapter{adapter: host, fence: HostArgumentTransactionMutationFence{FencingEpoch: 2}}
	got, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionMutationReceiptApplied || got.RecoveryFencingEpoch != 2 {
		t.Fatalf("reconciled receipt=%+v; want Applied at epoch 2", got)
	}
	if len(host.leaseEpochs) != 1 || host.leaseEpochs[0] != 2 {
		t.Fatalf("Host received epochs=%v; want [2]", host.leaseEpochs)
	}
	persisted, err := store.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if persisted.RecoveryFencingEpoch != 2 { t.Fatalf("persisted receipt epoch=%d; want 2", persisted.RecoveryFencingEpoch) }
}

func TestLeaseFencedHostAdapterRejectsDifferentTokenAtSameEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "same-epoch-different-token")
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{
		states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore},
	}
	if err := adapter.ApplyMutationWithLease(context.Background(), request, mutation, "owner-token-a", 7); err != nil {
		t.Fatalf("first owner apply: %v", err)
	}
	if err := adapter.ApplyMutationWithLease(context.Background(), request, mutation, "owner-token-b", 7); !errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) {
		t.Fatalf("same-epoch different-token apply=%v; want stale-owner rejection", err)
	}
	if adapter.states[1] != *mutation.ExpectedAfter {
		t.Fatalf("Host state=%+v; rejected owner must not change state", adapter.states[1])
	}
	if len(adapter.applied) != 1 {
		t.Fatalf("Host apply count=%d; want exactly one", len(adapter.applied))
	}
}
