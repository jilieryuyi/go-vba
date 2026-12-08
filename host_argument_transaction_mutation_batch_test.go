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
}

func (a *batchMutationTestAdapter) ObserveMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	return a.states[mutation.Sequence], nil
}

func (a *batchMutationTestAdapter) ApplyMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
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
