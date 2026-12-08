package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

type mutationReconciliationTestAdapter struct {
	state HostArgumentTransactionStateCondition
	applyCalls int
	applyErr error
}

func (a *mutationReconciliationTestAdapter) ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	return a.state, nil
}

func (a *mutationReconciliationTestAdapter) ApplyMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	a.applyCalls++
	if a.applyErr == nil || errors.Is(a.applyErr, ErrHostArgumentCommitOutcomeUnknown) {
		a.state = *mutation.ExpectedAfter
	}
	return a.applyErr
}

func TestMutationExecutorRecoversApplyingReceiptWhenHostAlreadyApplied(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-executor-already-applied")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	applying := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := store.Save(ctx, request, applying); err != nil { t.Fatal(err) }

	adapter := &mutationReconciliationTestAdapter{state: after}
	got, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionMutationReceiptApplied || got.ObservedState == nil || *got.ObservedState != after {
		t.Fatalf("reconciled receipt = %+v, want Applied at after state", got)
	}
	if adapter.applyCalls != 0 {
		t.Fatalf("ApplyMutation calls = %d, want 0 because Host is already at ExpectedAfter", adapter.applyCalls)
	}
}

func TestMutationExecutorAppliesFromBeforeAndResolvesUnknownOutcome(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-executor-unknown-outcome")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	unknown := errors.Join(errors.New("transport interrupted"), ErrHostArgumentCommitOutcomeUnknown)
	adapter := &mutationReconciliationTestAdapter{state: before, applyErr: unknown}

	got, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err != nil {
		t.Fatalf("fresh observation proves the unknown outcome was applied: %v", err)
	}
	if got.State != HostArgumentTransactionMutationReceiptApplied || adapter.applyCalls != 1 {
		t.Fatalf("receipt=%+v applyCalls=%d, want Applied and one apply", got, adapter.applyCalls)
	}
	again, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err != nil { t.Fatal(err) }
	if again.State != HostArgumentTransactionMutationReceiptApplied || adapter.applyCalls != 1 {
		t.Fatalf("repeat reconciliation = %+v, applyCalls=%d; want terminal and no replay", again, adapter.applyCalls)
	}
}

func TestMutationExecutorRecordsThirdObservedStateAsConflict(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-executor-conflict")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	external, _ := NewHostArgumentTransactionStateCondition(true, []byte("external"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	adapter := &mutationReconciliationTestAdapter{state: external}
	got, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("reconcile error = %v, want receipt conflict", err)
	}
	if got.State != HostArgumentTransactionMutationReceiptConflictState || adapter.applyCalls != 0 {
		t.Fatalf("receipt=%+v applyCalls=%d, want Conflict and no apply", got, adapter.applyCalls)
	}
}
