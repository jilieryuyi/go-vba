package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileMutationReceiptStorePublicationFailureLeavesNoVisibleReceipt(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-failure")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	injected := errors.New("injected link publication failure")
	store.publishLink = func(string, string) error { return injected }

	if err := store.Save(context.Background(), request, receipt); !errors.Is(err, injected) {
		t.Fatalf("Save error = %v, want injected publication error", err)
	}
	if _, err := store.Load(context.Background(), request, 1); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("Load after failed publication = %v, want not found", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed publication left %d files in journal directory; want temp cleanup", len(entries))
	}

	// A later attempt can safely publish because no journal version became
	// visible at the failed publication boundary.
	store.publishLink = nil
	if err := store.Save(context.Background(), request, receipt); err != nil {
		t.Fatalf("retry after pre-publication failure: %v", err)
	}
}

func TestFileMutationReceiptStoreDirectorySyncFailureIsObservableAfterPublication(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-directory-sync-failure")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	injected := errors.New("injected directory sync failure")
	syncCalls := 0
	store.syncDirectory = func(string) error {
		syncCalls++
		if syncCalls == 1 { return injected }
		return nil
	}

	if err := store.Save(context.Background(), request, receipt); !errors.Is(err, injected) {
		t.Fatalf("Save error = %v, want injected directory sync error", err)
	}
	// The hard link is already visible. Returning an error does not mean the
	// operation was absent; callers must reload rather than blindly reapply.
	got, err := store.Load(context.Background(), request, 1)
	if err != nil {
		t.Fatalf("Load after post-publication error: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(got, receipt) {
		t.Fatalf("published receipt = %+v, want %+v", got, receipt)
	}
	if err := store.Save(context.Background(), request, receipt); err != nil {
		t.Fatalf("identical retry should complete directory sync: %v", err)
	}
	if syncCalls != 2 {
		t.Fatalf("directory sync calls = %d, want 2 (initial failure and retry)", syncCalls)
	}
}


func TestAdvanceAppliedReceiptRetriesDirectorySyncAfterPublication(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "receipt-terminal-sync-retry")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	applying := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, applying); err != nil {
		t.Fatal(err)
	}
	applied := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplied, after)
	injected := errors.New("injected terminal receipt directory sync failure")
	syncCalls := 0
	store.syncDirectory = func(string) error {
		syncCalls++
		if syncCalls == 1 { return injected }
		return nil
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, applied); !errors.Is(err, injected) {
		t.Fatalf("first terminal Advance error = %v; want injected sync failure", err)
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, applied); err != nil {
		t.Fatalf("terminal Advance retry: %v", err)
	}
	if syncCalls != 2 { t.Fatalf("directory sync calls = %d; want 2", syncCalls) }
}


func TestPersistMutationReceiptRetriesAmbiguousTerminalPublication(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "receipt-persist-terminal-sync-retry")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	current := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, current); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected terminal publication sync failure")
	syncCalls := 0
	store.syncDirectory = func(string) error {
		syncCalls++
		if syncCalls == 1 { return injected }
		return nil
	}
	got, err := persistMutationReceiptState(ctx, store, request, current,
		HostArgumentTransactionMutationReceiptApplied, after)
	if err != nil { t.Fatalf("persist should retry ambiguous publication: %v", err) }
	if got.State != HostArgumentTransactionMutationReceiptApplied || got.ObservedState == nil || *got.ObservedState != after {
		t.Fatalf("persisted receipt = %+v; want Applied at after-state", got)
	}
	if syncCalls != 2 { t.Fatalf("directory sync calls = %d; want failed publication plus successful retry", syncCalls) }
}
