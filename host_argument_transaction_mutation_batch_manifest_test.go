package govba

import (
	"context"
	"errors"
	"path/filepath"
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
