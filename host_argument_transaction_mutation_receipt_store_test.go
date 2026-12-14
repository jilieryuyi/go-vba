package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func newFileReceiptForTest(t *testing.T, request HostArgumentTransactionOperationRequest, state HostArgumentTransactionMutationReceiptState, observed HostArgumentTransactionStateCondition) HostArgumentTransactionMutationReceipt {
	t.Helper()
	return HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		State: state,
		ObservedState: &observed,
	}
}

func TestFileMutationReceiptStorePersistsAcrossReopen(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-reopen")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }

	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	applying := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, applying); err != nil { t.Fatal(err) }
	applied := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplied, after)
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, applied); err != nil { t.Fatal(err) }

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	got, err := reopened.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if !sameHostArgumentTransactionMutationReceipt(got, applied) {
		t.Fatalf("reopened receipt = %+v, want %+v", got, applied)
	}
	if err := reopened.Save(context.Background(), request, applied); err != nil {
		t.Fatalf("saving identical terminal receipt should be idempotent: %v", err)
	}
}

func TestFileMutationReceiptStoreRejectsRegressionAndIdentityMismatch(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-regression")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	applying := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := store.Save(context.Background(), request, applying); err != nil { t.Fatal(err) }
	applied := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplied, after)
	if err := store.Save(context.Background(), request, applied); err != nil { t.Fatal(err) }
	if err := store.Save(context.Background(), request, applying); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("regression error = %v, want receipt conflict", err)
	}
	wrong := applied
	wrong.Fingerprint = "not-the-request-fingerprint"
	if err := store.Save(context.Background(), request, wrong); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("identity mismatch error = %v, want invalid transaction", err)
	}
}

func TestFileMutationReceiptStoreDetectsJournalCorruption(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-corruption")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := store.Save(context.Background(), request, receipt); err != nil { t.Fatal(err) }
	prefix, err := store.journalPrefix(request, 1)
	if err != nil { t.Fatal(err) }
	path := receiptJournalPath(prefix, 1)
	data, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(path, data, 0600); err != nil { t.Fatal(err) }
	if _, err := store.Load(context.Background(), request, 1); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptCorrupt) {
		t.Fatalf("corrupt receipt Load error = %v, want receipt corrupt", err)
	}
}

func TestFileMutationReceiptStoreConcurrentSameTransition(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-concurrent")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	const workers = 20
	start := make(chan struct{})
	var wait sync.WaitGroup
	var failures atomic.Int32
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			<-start
			store, openErr := OpenFileHostArgumentTransactionMutationReceiptStore(root)
			if openErr != nil { failures.Add(1); return }
			if saveErr := store.Save(context.Background(), request, receipt); saveErr != nil { failures.Add(1) }
		}()
	}
	close(start)
	wait.Wait()
	if failures.Load() != 0 { t.Fatalf("concurrent identical Save failures = %d", failures.Load()) }
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	got, err := store.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if !sameHostArgumentTransactionMutationReceipt(got, receipt) {
		t.Fatalf("concurrent persisted receipt = %+v, want %+v", got, receipt)
	}
}

func TestFileMutationReceiptStoreRejectsMissingVersionInJournal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-gap")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	first := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := store.Save(context.Background(), request, first); err != nil { t.Fatal(err) }
	prefix, _ := store.journalPrefix(request, 1)
	second := first
	updated, _ := NewHostArgumentTransactionStateCondition(true, []byte("updated"))
	second.ObservedState = &updated
	if err := store.Save(context.Background(), request, second); err != nil { t.Fatal(err) }
	if err := os.Remove(receiptJournalPath(prefix, 1)); err != nil { t.Fatal(err) }
	if _, err := store.Load(context.Background(), request, 1); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptCorrupt) {
		t.Fatalf("journal gap error = %v, want receipt corrupt", err)
	}
}

func TestFileMutationReceiptStoreRejectsFencingEpochRegression(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "receipt-fencing-epoch-regression")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	first := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	first.RecoveryFencingEpoch = 7
	if err := store.Save(context.Background(), request, first); err != nil { t.Fatal(err) }
	stale := first
	stale.RecoveryFencingEpoch = 6
	stale.ObservedState = &after
	if err := store.Save(context.Background(), request, stale); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("lower epoch Save error=%v; want receipt conflict", err)
	}
	newOwner := first
	newOwner.RecoveryFencingEpoch = 8
	newOwner.ObservedState = &after
	if err := store.Save(context.Background(), request, newOwner); err != nil { t.Fatalf("higher epoch should advance Applying receipt: %v", err) }
	got, err := store.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if got.RecoveryFencingEpoch != 8 { t.Fatalf("persisted epoch=%d; want 8", got.RecoveryFencingEpoch) }
}

type staticMutationReceiptEpochHighWater uint64

type staticMutationReceiptLeaseValidator struct{}
func (staticMutationReceiptLeaseValidator) ValidateActiveRecoveryLease(ctx context.Context, request HostArgumentTransactionOperationRequest, token string, epoch uint64) error {
	if err := ctx.Err(); err != nil { return err }
	if token != "active-token" || epoch != 5 { return ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	return nil
}
func (h staticMutationReceiptEpochHighWater) CurrentFencingEpoch(ctx context.Context, request HostArgumentTransactionOperationRequest) (uint64, error) {
	if err := ctx.Err(); err != nil { return 0, err }
	return uint64(h), nil
}

func TestEpochGuardedReceiptStoreRejectsObsoleteOperationEpoch(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "receipt-operation-high-water")
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	receipt.RecoveryFencingEpoch = 4
	guard := hostArgumentTransactionEpochGuardedReceiptStore{store: store, highWater: staticMutationReceiptEpochHighWater(5), leaseValidator: staticMutationReceiptLeaseValidator{}, token: "active-token", epoch: 5}
	if err := guard.Save(context.Background(), request, receipt); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale receipt save error=%v; want stale epoch rejection", err)
	}
	receipt.RecoveryFencingEpoch = 5
	if err := guard.Save(context.Background(), request, receipt); err != nil { t.Fatalf("current epoch save: %v", err) }
	got, err := store.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if got.RecoveryFencingEpoch != 5 { t.Fatalf("persisted epoch=%d; want 5", got.RecoveryFencingEpoch) }
}


func TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	request := newCoordinatorTestRequest(t, "receipt-directory-sync-reopen")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)

	first, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	var firstSyncCalls int
	first.syncDirectory = func(string) error {
		firstSyncCalls++
		return errors.New("injected directory sync failure")
	}
	if err := first.Save(context.Background(), request, receipt); err == nil {
		t.Fatal("Save succeeded; wanted directory sync failure after publication")
	}
	if firstSyncCalls != 1 {
		t.Fatalf("initial directory sync calls=%d; want 1", firstSyncCalls)
	}
	// The no-replace link has already published the immutable receipt even
	// though the directory durability step failed. Confirm that the next
	// process can see it, then require an idempotent Save to re-sync the root.
	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	visible, err := reopened.Load(context.Background(), request, receipt.Sequence)
	if err != nil { t.Fatalf("published receipt should be visible after reopen: %v", err) }
	if !sameHostArgumentTransactionMutationReceipt(visible, receipt) {
		t.Fatalf("visible receipt=%+v; want %+v", visible, receipt)
	}
	var retrySyncCalls int
	reopened.syncDirectory = func(gotRoot string) error {
		retrySyncCalls++
		if gotRoot != reopened.root { t.Fatalf("sync root=%q; want %q", gotRoot, reopened.root) }
		return nil
	}
	if err := reopened.Save(context.Background(), request, receipt); err != nil {
		t.Fatalf("idempotent Save should retry directory sync: %v", err)
	}
	if retrySyncCalls != 1 {
		t.Fatalf("recovery directory sync calls=%d; want 1", retrySyncCalls)
	}
}


func TestFileMutationReceiptStoreConcurrentCompetingTerminalTransitions(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	request := newCoordinatorTestRequest(t, "receipt-competing-terminal-transitions")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	unexpected, err := NewHostArgumentTransactionStateCondition(true, []byte("unexpected"))
	if err != nil { t.Fatal(err) }

	seed, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	applying := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := seed.Save(context.Background(), request, applying); err != nil { t.Fatal(err) }

	applied := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplied, after)
	conflict := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptConflictState, unexpected)
	stores := make([]*FileHostArgumentTransactionMutationReceiptStore, 2)
	for i := range stores {
		stores[i], err = OpenFileHostArgumentTransactionMutationReceiptStore(root)
		if err != nil { t.Fatal(err) }
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		<-start
		results <- stores[0].Save(context.Background(), request, applied)
	}()
	go func() {
		defer wait.Done()
		<-start
		results <- stores[1].Save(context.Background(), request, conflict)
	}()
	close(start)
	wait.Wait()
	close(results)

	var succeeded, rejected int
	for saveErr := range results {
		switch {
		case saveErr == nil:
			succeeded++
		case errors.Is(saveErr, ErrHostArgumentTransactionMutationReceiptConflict):
			rejected++
		default:
			t.Fatalf("unexpected competing terminal Save error: %v", saveErr)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("competing terminal outcomes: succeeded=%d rejected=%d; want exactly one winner", succeeded, rejected)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	got, err := reopened.Load(context.Background(), request, 1)
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionMutationReceiptApplied &&
		got.State != HostArgumentTransactionMutationReceiptConflictState {
		t.Fatalf("persisted terminal state=%q; want Applied or Conflict", got.State)
	}
	prefix, err := reopened.journalPrefix(request, 1)
	if err != nil { t.Fatal(err) }
	versions, err := reopened.versions(prefix)
	if err != nil { t.Fatal(err) }
	if len(versions) != 2 || versions[0] != 1 || versions[1] != 2 {
		t.Fatalf("journal versions=%v; want contiguous [1 2]", versions)
	}
}


func TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	want := runtime.GOOS != "windows"
	if got := store.DirectorySyncSupported(); got != want {
		t.Fatalf("DirectorySyncSupported()=%v on %s; want %v", got, runtime.GOOS, want)
	}
	var nilStore *FileHostArgumentTransactionMutationReceiptStore
	if nilStore.DirectorySyncSupported() {
		t.Fatal("nil receipt store must not report directory-sync support")
	}
}


func TestFileMutationReceiptStoreDurabilityCapabilities(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	got := store.DurabilityCapabilities()
	if !got.AtomicNoReplacePublication {
		t.Fatal("atomic no-replace publication capability must be reported")
	}
	if !got.FileContentSync {
		t.Fatal("staged file-content sync capability must be reported")
	}
	if got.DirectoryEntrySync != store.DirectorySyncSupported() {
		t.Fatalf("directory-entry sync capability=%v; DirectorySyncSupported=%v", got.DirectoryEntrySync, store.DirectorySyncSupported())
	}
	var nilStore *FileHostArgumentTransactionMutationReceiptStore
	if got := nilStore.DurabilityCapabilities(); got != (HostArgumentTransactionMutationReceiptDurability{}) {
		t.Fatalf("nil store capabilities=%+v; want zero capabilities", got)
	}
}


func TestFileMutationReceiptStoreReportsRemovedDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-directory-removed-after-open")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(context.Background(), request, 1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load after directory removal error = %v, want wrapped os.ErrNotExist", err)
	}
	if err := store.Save(context.Background(), request, receipt); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Save after directory removal error = %v, want wrapped os.ErrNotExist", err)
	}
}


func TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-directory-replaced-by-file")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(context.Background(), request, 1); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("Load after backing path replacement error = %v; want explicit non-directory failure", err)
	}
	if err := store.Save(context.Background(), request, receipt); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("Save after backing path replacement error = %v; want explicit non-directory failure", err)
	}
	if info, err := os.Stat(root); err != nil || info.IsDir() {
		t.Fatalf("backing path was unexpectedly recreated or changed: info=%v err=%v", info, err)
	}
}

func TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "receipts")
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "receipt-directory-replaced-by-directory")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	const sentinel = "replacement receipt directory"
	if err := os.WriteFile(filepath.Join(root, "sentinel"), []byte(sentinel), 0600); err != nil { t.Fatal(err) }
	if _, err := store.Load(context.Background(), request, 1); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		t.Fatalf("Load accepted replacement directory: %v", err)
	}
	if err := store.Save(context.Background(), request, receipt); err == nil {
		t.Fatal("Save accepted replacement directory")
	}
	data, err := os.ReadFile(filepath.Join(root, "sentinel"))
	if err != nil || string(data) != sentinel { t.Fatalf("replacement sentinel changed: %q err=%v", data, err) }
	entries, err := os.ReadDir(root)
	if err != nil { t.Fatal(err) }
	if len(entries) != 1 || entries[0].Name() != "sentinel" { t.Fatalf("replacement entries=%v; want only sentinel", entries) }
}
