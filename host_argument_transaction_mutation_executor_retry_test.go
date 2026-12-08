package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestMutationExecutorRetainsApplyingAfterDefinitiveNoEffectAndRetries(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-executor-retry-no-effect")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	adapter := &mutationReconciliationTestAdapter{
		state: before,
		applyErr: errors.New("host rejected before publication"),
	}
	first, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err == nil { t.Fatal("first reconciliation succeeded, want definitive no-effect error") }
	if first.State != HostArgumentTransactionMutationReceiptApplying || adapter.applyCalls != 1 {
		t.Fatalf("first receipt=%+v applyCalls=%d, want Applying and one call", first, adapter.applyCalls)
	}
	stored, err := store.Load(ctx, request, 1)
	if err != nil { t.Fatal(err) }
	if stored.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("stored state = %q, want Applying", stored.State)
	}

	adapter.applyErr = nil
	second, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err != nil { t.Fatal(err) }
	if second.State != HostArgumentTransactionMutationReceiptApplied || adapter.applyCalls != 2 {
		t.Fatalf("second receipt=%+v applyCalls=%d, want Applied and two total calls", second, adapter.applyCalls)
	}
}

func TestMutationExecutorDoesNotReobserveTerminalConflict(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-executor-terminal-conflict")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	external, _ := NewHostArgumentTransactionStateCondition(true, []byte("external"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	adapter := &mutationReconciliationTestAdapter{state: external}
	first, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) { t.Fatalf("first error = %v, want conflict", err) }
	adapter.state = before
	second, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if err != nil { t.Fatal(err) }
	if second.State != HostArgumentTransactionMutationReceiptConflictState {
		t.Fatalf("second state = %q, want terminal Conflict", second.State)
	}
	if adapter.applyCalls != 0 {
		t.Fatalf("ApplyMutation calls = %d, want 0", adapter.applyCalls)
	}
}


type cancelDuringMutationObservationAdapter struct {
	state HostArgumentTransactionStateCondition
	cancel context.CancelFunc
	applyCalls int
}

func (a *cancelDuringMutationObservationAdapter) ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	a.cancel()
	return a.state, nil
}

func (a *cancelDuringMutationObservationAdapter) ApplyMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) error {
	a.applyCalls++
	return nil
}

func TestMutationExecutorDoesNotApplyWhenContextIsCancelledDuringObservation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request := newCoordinatorTestRequest(t, "mutation-executor-cancel-during-observe")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	applying := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := store.Save(context.Background(), request, applying); err != nil {
		t.Fatal(err)
	}

	adapter := &cancelDuringMutationObservationAdapter{state: before, cancel: cancel}
	receipt, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("reconcile error = %v, want context.Canceled", err)
	}
	if adapter.applyCalls != 0 {
		t.Fatalf("ApplyMutation calls = %d, want 0 after cancellation during Observe", adapter.applyCalls)
	}
	if receipt.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("returned receipt state = %q, want Applying", receipt.State)
	}
	stored, err := store.Load(context.Background(), request, mutation.Sequence)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("durable receipt state = %q, want Applying for later recovery", stored.State)
	}
}


type publishThenReportReceiptRaceStore struct {
	inner HostArgumentTransactionMutationReceiptStore
	saves int
}

func (s *publishThenReportReceiptRaceStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	return s.inner.Load(ctx, request, sequence)
}

func (s *publishThenReportReceiptRaceStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	s.saves++
	if s.saves == 1 {
		if err := s.inner.Save(ctx, request, receipt); err != nil {
			return err
		}
		// Simulate another process winning the first Applying publication.
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	return s.inner.Save(ctx, request, receipt)
}

type cancelOnSecondObservationAdapter struct {
	state HostArgumentTransactionStateCondition
	cancel context.CancelFunc
	observations int
	applyCalls int
}

func (a *cancelOnSecondObservationAdapter) ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	a.observations++
	if a.observations == 2 {
		a.cancel()
	}
	return a.state, nil
}

func (a *cancelOnSecondObservationAdapter) ApplyMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) error {
	a.applyCalls++
	return nil
}

func TestMutationExecutorDoesNotApplyWhenCancelledDuringReceiptRaceReobservation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request := newCoordinatorTestRequest(t, "mutation-executor-cancel-receipt-race-reobserve")
	diskStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	store := &publishThenReportReceiptRaceStore{inner: diskStore}
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	adapter := &cancelOnSecondObservationAdapter{state: before, cancel: cancel}

	receipt, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("reconcile error = %v, want context.Canceled", err)
	}
	if adapter.observations != 2 {
		t.Fatalf("ObserveMutation calls = %d, want 2", adapter.observations)
	}
	if adapter.applyCalls != 0 {
		t.Fatalf("ApplyMutation calls = %d, want 0 after cancellation during race re-observation", adapter.applyCalls)
	}
	if receipt.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("returned receipt state = %q, want Applying", receipt.State)
	}
	stored, err := diskStore.Load(context.Background(), request, mutation.Sequence)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("durable receipt state = %q, want Applying", stored.State)
	}
}
