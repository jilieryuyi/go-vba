package govba

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// Competing terminal outcomes for one mutation must never both become visible.
// The append-only journal's no-replace publication is the cross-process CAS
// boundary; this test exercises the same boundary with independent store values.
func TestFileMutationReceiptStoreConcurrentDivergentTerminalTransitions(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-divergent-terminal")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil {
		t.Fatal(err)
	}
	external, err := NewHostArgumentTransactionStateCondition(true, []byte("external"))
	if err != nil {
		t.Fatal(err)
	}

	initial := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), request, initial); err != nil {
		t.Fatal(err)
	}

	applied := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplied, after)
	conflict := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptConflictState, external)

	start := make(chan struct{})
	var wait sync.WaitGroup
	var successes atomic.Int32
	var conflicts atomic.Int32
	var unexpected atomic.Int32
	for _, candidate := range []HostArgumentTransactionMutationReceipt{applied, conflict} {
		candidate := candidate
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			independentStore, openErr := OpenFileHostArgumentTransactionMutationReceiptStore(root)
			if openErr != nil {
				unexpected.Add(1)
				return
			}
			saveErr := independentStore.Save(context.Background(), request, candidate)
			switch {
			case saveErr == nil:
				successes.Add(1)
			case errors.Is(saveErr, ErrHostArgumentTransactionMutationReceiptConflict):
				conflicts.Add(1)
			default:
				unexpected.Add(1)
			}
		}()
	}
	close(start)
	wait.Wait()

	if successes.Load() != 1 || conflicts.Load() != 1 || unexpected.Load() != 0 {
		t.Fatalf("terminal transition results: success=%d conflict=%d unexpected=%d; want 1/1/0",
			successes.Load(), conflicts.Load(), unexpected.Load())
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Load(context.Background(), request, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !sameHostArgumentTransactionMutationReceipt(got, applied) &&
		!sameHostArgumentTransactionMutationReceipt(got, conflict) {
		t.Fatalf("journal contains neither competing terminal result: %+v", got)
	}
}
