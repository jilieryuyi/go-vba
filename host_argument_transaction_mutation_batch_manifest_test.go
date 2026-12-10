package govba

import (
	"context"
	"errors"
	"os"
	"strings"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestMutationBatchManifestBindsExactOrderedMutationSet(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest")
	root := filepath.Join(t.TempDir(), "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { t.Fatal(err) }
	if err := store.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	reopened, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	persisted, err := reopened.LoadBatchManifest(ctx, request)
	if err != nil { t.Fatal(err) }
	if err := persisted.Verify(request, mutations); err != nil { t.Fatalf("persisted manifest rejected original batch: %v", err) }

	changed := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "tampered-after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	if err := persisted.Verify(request, changed); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestConflict) {
		t.Fatalf("changed batch verification error = %v; want manifest conflict", err)
	}
	if err := reopened.SaveBatchManifest(ctx, request, mustBatchManifest(t, request, changed)); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestConflict) {
		t.Fatalf("replacement manifest save error = %v; want immutable conflict", err)
	}
}

func TestReconcileMutationBatchWithManifestRejectsChangedBatchBeforeHostAccess(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-reconcile")
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(t.TempDir(), "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(t.TempDir(), "receipts"))
	if err != nil { t.Fatal(err) }
	original := []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")}
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1:*original[0].ExpectedBefore}}
	if _, err := ReconcileHostArgumentTransactionMutationsWithManifest(ctx, manifestStore, receiptStore, request, original, adapter); err != nil {
		t.Fatal(err)
	}
	changed := []HostArgumentTransactionMutation{newBatchMutation(1, "before", "different-after")}
	if _, err := ReconcileHostArgumentTransactionMutationsWithManifest(ctx, manifestStore, receiptStore, request, changed, adapter); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestConflict) {
		t.Fatalf("changed batch error = %v; want manifest conflict", err)
	}
	if adapter.attempts[1] != 1 { t.Fatalf("Host Apply attempts=%d; changed batch must not reach Host", adapter.attempts[1]) }
}

func mustBatchManifest(t *testing.T, request HostArgumentTransactionOperationRequest, mutations []HostArgumentTransactionMutation) HostArgumentTransactionMutationBatchManifest {
	t.Helper()
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { t.Fatal(err) }
	return manifest
}

func TestMutationBatchManifestRejectsChecksumCorruption(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-corrupt")
	root := filepath.Join(t.TempDir(), "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	manifest := mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	if err := store.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }
	matches, err := filepath.Glob(filepath.Join(root, "*.manifest"))
	if err != nil || len(matches) != 1 { t.Fatalf("manifest files=%v err=%v", matches, err) }
	data, err := os.ReadFile(matches[0])
	if err != nil { t.Fatal(err) }
	encoded := string(data)
	if !strings.Contains(encoded, "checksum") { t.Fatalf("manifest is not stored in a checksummed envelope: %s", encoded) }
	checksumValue := strings.Index(encoded, `"checksum":"`)
	if checksumValue < 0 { t.Fatalf("checksum field missing: %s", encoded) }
	checksumValue += len(`"checksum":"`)
	if encoded[checksumValue] == '0' { encoded = encoded[:checksumValue] + "1" + encoded[checksumValue+1:] } else { encoded = encoded[:checksumValue] + "0" + encoded[checksumValue+1:] }
	if err := os.WriteFile(matches[0], []byte(encoded), 0600); err != nil { t.Fatal(err) }
	if _, err := store.LoadBatchManifest(ctx, request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestCorrupt) {
		t.Fatalf("corrupt manifest error=%v; want corruption sentinel", err)
	}
}

func TestLookupMutationBatchProgressDerivesIncompleteAppliedAndConflict(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "mutation-batch-progress")
	root := t.TempDir()
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	manifest := mustBatchManifest(t, request, mutations)
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	progress, err := LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request)
	if err != nil { t.Fatal(err) }
	if progress.Status != HostArgumentTransactionMutationBatchIncomplete || progress.Total != 2 || progress.Missing != 2 {
		t.Fatalf("initial progress=%+v", progress)
	}

	applied := HostArgumentTransactionMutationReceipt{DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID), Fingerprint: request.Fingerprint, Sequence: 1, State: HostArgumentTransactionMutationReceiptApplying}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, applied); err != nil { t.Fatal(err) }
	progress, err = LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request)
	if err != nil { t.Fatal(err) }
	if progress.Status != HostArgumentTransactionMutationBatchApplying || progress.Applying != 1 || progress.Missing != 1 {
		t.Fatalf("applying progress=%+v; want one ambiguous Applying receipt", progress)
	}
	applied.State = HostArgumentTransactionMutationReceiptApplied
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, applied); err != nil { t.Fatal(err) }

	progress, err = LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request)
	if err != nil { t.Fatal(err) }
	if progress.Status != HostArgumentTransactionMutationBatchIncomplete || progress.Applied != 1 || progress.Missing != 1 {
		t.Fatalf("partial progress=%+v", progress)
	}

	second := HostArgumentTransactionMutationReceipt{DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID), Fingerprint: request.Fingerprint, Sequence: 2, State: HostArgumentTransactionMutationReceiptApplying}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, second); err != nil { t.Fatal(err) }
	second.State = HostArgumentTransactionMutationReceiptApplied
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, second); err != nil { t.Fatal(err) }
	progress, err = LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request)
	if err != nil { t.Fatal(err) }
	if progress.Status != HostArgumentTransactionMutationBatchApplied || progress.Applied != 2 {
		t.Fatalf("completed progress=%+v", progress)
	}

	conflictRequest := newCoordinatorTestRequest(t, "mutation-batch-progress-conflict")
	conflictManifest := mustBatchManifest(t, conflictRequest, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	if err := manifestStore.SaveBatchManifest(ctx, conflictRequest, conflictManifest); err != nil { t.Fatal(err) }
	conflict := HostArgumentTransactionMutationReceipt{DomainIdentity: conflictRequest.DomainIdentity, OperationID: string(conflictRequest.OperationID), Fingerprint: conflictRequest.Fingerprint, Sequence: 1, State: HostArgumentTransactionMutationReceiptApplying}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, conflictRequest, conflict); err != nil { t.Fatal(err) }
	conflict.State = HostArgumentTransactionMutationReceiptConflictState
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, conflictRequest, conflict); err != nil { t.Fatal(err) }
	progress, err = LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, conflictRequest)
	if err != nil { t.Fatal(err) }
	if progress.Status != HostArgumentTransactionMutationBatchConflict || progress.Applied != 0 || progress.Conflicts != 1 {
		t.Fatalf("conflict progress=%+v", progress)
	}
}

func TestFileMutationBatchManifestStoreConcurrentIdenticalPublication(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "manifests")
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-concurrent-identical")
	manifest := mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	const workers = 24
	start := make(chan struct{})
	var wait sync.WaitGroup
	var failures atomic.Int32
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			<-start
			store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
			if err != nil { failures.Add(1); return }
			if err := store.SaveBatchManifest(ctx, request, manifest); err != nil { failures.Add(1) }
		}()
	}
	close(start)
	wait.Wait()
	if failures.Load() != 0 { t.Fatalf("identical concurrent publications failed: %d", failures.Load()) }
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	persisted, err := store.LoadBatchManifest(ctx, request)
	if err != nil { t.Fatal(err) }
	if !sameHostArgumentTransactionMutationBatchManifest(persisted, manifest) {
		t.Fatalf("persisted manifest=%+v, want %+v", persisted, manifest)
	}
}

func TestFileMutationBatchManifestStoreConcurrentDifferentPublicationHasSingleWinner(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "manifests")
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-concurrent-conflict")
	candidates := []HostArgumentTransactionMutationBatchManifest{
		mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after-one")}),
		mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after-two")}),
	}
	start := make(chan struct{})
	results := make(chan error, len(candidates))
	var wait sync.WaitGroup
	for _, candidate := range candidates {
		candidate := candidate
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
			if err == nil { err = store.SaveBatchManifest(ctx, request, candidate) }
			results <- err
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil: successes++
		case errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestConflict): conflicts++
		default: t.Fatalf("unexpected concurrent publication error: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 { t.Fatalf("publication results: successes=%d conflicts=%d; want 1 each", successes, conflicts) }
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	persisted, err := store.LoadBatchManifest(ctx, request)
	if err != nil { t.Fatal(err) }
	matches := 0
	for _, candidate := range candidates {
		if sameHostArgumentTransactionMutationBatchManifest(persisted, candidate) { matches++ }
	}
	if matches != 1 { t.Fatalf("persisted manifest must equal exactly one submitted candidate; matches=%d", matches) }
}


func TestFileMutationBatchManifestStoreRetriesDirectorySyncAfterPublication(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-sync-retry")
	manifest := mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	injected := errors.New("injected manifest directory sync failure")
	syncCalls := 0
	store.syncDirectory = func(string) error {
		syncCalls++
		if syncCalls == 1 { return injected }
		return nil
	}
	if err := store.SaveBatchManifest(ctx, request, manifest); !errors.Is(err, injected) {
		t.Fatalf("first SaveBatchManifest error = %v; want injected sync failure", err)
	}
	// The manifest is visible after link publication, but the first call did
	// not confirm directory durability. An identical retry must sync again.
	if err := store.SaveBatchManifest(ctx, request, manifest); err != nil {
		t.Fatalf("retry SaveBatchManifest: %v", err)
	}
	if syncCalls != 2 { t.Fatalf("directory sync calls = %d; want 2", syncCalls) }
}


func TestReconcileMutationBatchConfirmsManifestDurabilityBeforeApplying(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-durable-before-apply")
	mutations := []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")}
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1:*mutations[0].ExpectedBefore}}
	injected := errors.New("injected manifest directory sync failure")
	syncCalls := 0
	manifestStore.syncDirectory = func(string) error {
		syncCalls++
		if syncCalls == 1 { return injected }
		return nil
	}
	receipts, err := ReconcileHostArgumentTransactionMutationsWithManifest(ctx, manifestStore, receiptStore, request, mutations, adapter)
	if err != nil { t.Fatalf("reconcile should retry manifest durability: %v", err) }
	if len(receipts) != 1 || receipts[0].State != HostArgumentTransactionMutationReceiptApplied {
		t.Fatalf("reconciled receipts = %+v; want one Applied receipt", receipts)
	}
	if syncCalls != 2 { t.Fatalf("manifest directory sync calls = %d; want 2", syncCalls) }
	if adapter.attempts[1] != 1 { t.Fatalf("Host Apply attempts = %d; want exactly one after manifest durability", adapter.attempts[1]) }
}


func TestFileMutationBatchManifestStoreReportsCancellationAfterPublicationSync(t *testing.T) {
	root := filepath.Join(t.TempDir(), "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "mutation-batch-manifest-cancel-after-sync")
	manifest := mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	ctx, cancel := context.WithCancel(context.Background())
	store.syncDirectory = func(string) error {
		cancel()
		return nil
	}
	if err := store.SaveBatchManifest(ctx, request, manifest); !errors.Is(err, context.Canceled) {
		t.Fatalf("SaveBatchManifest error=%v; want context.Canceled after durable publication", err)
	}
	// Cancellation happened after the atomic link was published. The caller
	// receives an ambiguous result and must be able to reload and retry.
	store.syncDirectory = func(string) error { return nil }
	persisted, err := store.LoadBatchManifest(context.Background(), request)
	if err != nil { t.Fatalf("published manifest was not readable: %v", err) }
	if !sameHostArgumentTransactionMutationBatchManifest(persisted, manifest) {
		t.Fatalf("persisted manifest=%+v; want %+v", persisted, manifest)
	}
	if err := store.SaveBatchManifest(context.Background(), request, manifest); err != nil {
		t.Fatalf("idempotent durability retry: %v", err)
	}
}


func TestReconcileMutationBatchValidatesDependenciesBeforeManifestPublication(t *testing.T) {
	for _, tc := range []struct {
		name string
		missingReceiptStore bool
		missingAdapter bool
	}{
		{name: "missing receipt store", missingReceiptStore: true},
		{name: "missing adapter", missingAdapter: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
			if err != nil { t.Fatal(err) }
			receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
			if err != nil { t.Fatal(err) }
			request := newCoordinatorTestRequest(t, "batch-invalid-dependency-"+tc.name)
			mutation := newBatchMutation(1, "before", "after")
			adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
			if tc.missingReceiptStore { receiptStore = nil }
			if tc.missingAdapter { adapter = nil }
			_, err = ReconcileHostArgumentTransactionMutationsWithManifest(ctx, manifestStore, receiptStore, request, []HostArgumentTransactionMutation{mutation}, adapter)
			if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
				t.Fatalf("reconcile error=%v; want ErrInvalidHostArgumentTransaction", err)
			}
			if _, err := manifestStore.LoadBatchManifest(ctx, request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
				t.Fatalf("manifest was published despite invalid dependencies: %v", err)
			}
		})
	}
}


func TestFileMutationBatchManifestStoreReportsRemovedBackingDirectory(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "manifest-directory-removed")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil { t.Fatal(err) }
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	if _, err := store.LoadBatchManifest(ctx, request); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("Load after directory removal error=%v; want explicit filesystem failure", err)
	}
	if err := store.SaveBatchManifest(ctx, request, manifest); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("Save after directory removal error=%v; want explicit filesystem failure", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("manifest directory was unexpectedly recreated: %v", err)
	}
}

func TestFileMutationBatchManifestStoreRejectsBackingPathReplacedByFile(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	root := filepath.Join(parent, "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "manifest-directory-replaced")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil { t.Fatal(err) }
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	if err := os.WriteFile(root, []byte("replacement sentinel"), 0600); err != nil { t.Fatal(err) }
	if _, err := store.LoadBatchManifest(ctx, request); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("Load after path replacement error=%v; want explicit structural failure", err)
	}
	if err := store.SaveBatchManifest(ctx, request, manifest); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("Save after path replacement error=%v; want explicit structural failure", err)
	}
	data, err := os.ReadFile(root)
	if err != nil || string(data) != "replacement sentinel" {
		t.Fatalf("replacement file changed: data=%q err=%v", data, err)
	}
}

func TestFileMutationBatchManifestStoreRejectsBackingDirectoryReplacedByDirectory(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	root := filepath.Join(parent, "manifests")
	store, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "manifest-directory-replaced-by-directory")
	manifest := mustBatchManifest(t, request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	const sentinel = "replacement manifest directory"
	if err := os.WriteFile(filepath.Join(root, "sentinel"), []byte(sentinel), 0600); err != nil { t.Fatal(err) }
	if _, err := store.LoadBatchManifest(ctx, request); err == nil || errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("Load accepted replacement directory: %v", err)
	}
	if err := store.SaveBatchManifest(ctx, request, manifest); err == nil {
		t.Fatal("Save accepted replacement directory")
	}
	data, err := os.ReadFile(filepath.Join(root, "sentinel"))
	if err != nil || string(data) != sentinel { t.Fatalf("replacement sentinel changed: %q err=%v", data, err) }
	entries, err := os.ReadDir(root)
	if err != nil { t.Fatal(err) }
	if len(entries) != 1 || entries[0].Name() != "sentinel" { t.Fatalf("replacement entries=%v; want only sentinel", entries) }
}
