package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileMutationReceiptStoreValidatesEntireJournalHistory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-history")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	first := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	second := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplied, after)
	if err := store.Save(context.Background(), request, first); err != nil { t.Fatal(err) }
	if err := store.Save(context.Background(), request, second); err != nil { t.Fatal(err) }
	prefix, err := store.journalPrefix(request, 1)
	if err != nil { t.Fatal(err) }
	firstPath := receiptJournalPath(prefix, 1)
	data, err := os.ReadFile(firstPath)
	if err != nil { t.Fatal(err) }
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(firstPath, data, 0600); err != nil { t.Fatal(err) }
	if _, err := store.Load(context.Background(), request, 1); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptCorrupt) {
		t.Fatalf("Load with corrupted historical version = %v, want receipt corrupt", err)
	}
	if err := store.Save(context.Background(), request, second); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptCorrupt) {
		t.Fatalf("Save with corrupted historical version = %v, want receipt corrupt", err)
	}
}
