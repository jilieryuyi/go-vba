package govba

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

type concurrentConditionalMutationAdapter struct {
	mu sync.Mutex
	state HostArgumentTransactionStateCondition
	effectiveWrites int32
	applyCalls int32
}

func (a *concurrentConditionalMutationAdapter) ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state, nil
}

func (a *concurrentConditionalMutationAdapter) ApplyMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	atomic.AddInt32(&a.applyCalls, 1)
	a.mu.Lock()
	defer a.mu.Unlock()
	switch a.state {
	case *mutation.ExpectedAfter:
		// The same operation has already been applied: idempotent no-op.
		return nil
	case *mutation.ExpectedBefore:
		a.state = *mutation.ExpectedAfter
		atomic.AddInt32(&a.effectiveWrites, 1)
		return nil
	default:
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
}

func TestMutationExecutorConcurrentReconciliationUsesConditionalHostApply(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-executor-concurrent-reconcile")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	adapter := &concurrentConditionalMutationAdapter{state: before}

	const workers = 12
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			receipt, reconcileErr := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
			if reconcileErr != nil {
				errs <- reconcileErr
				return
			}
			if receipt.State != HostArgumentTransactionMutationReceiptApplied {
				errs <- errors.New("concurrent reconciliation did not return Applied")
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent reconciliation: %v", err)
	}
	if got := atomic.LoadInt32(&adapter.effectiveWrites); got != 1 {
		t.Fatalf("effective Host writes = %d, want exactly one", got)
	}
	receipt, err := store.Load(ctx, request, 1)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.State != HostArgumentTransactionMutationReceiptApplied || receipt.ObservedState == nil || *receipt.ObservedState != after {
		t.Fatalf("durable receipt = %+v, want Applied at ExpectedAfter", receipt)
	}
}
