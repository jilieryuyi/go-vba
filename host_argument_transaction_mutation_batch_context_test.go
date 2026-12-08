package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestLookupMutationBatchProgressHonorsPreCanceledContext(t *testing.T) {
	root := t.TempDir()
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "mutation-batch-progress-canceled")
	mutations := []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil {
		t.Fatal(err)
	}
	if err := manifestStore.SaveBatchManifest(context.Background(), request, manifest); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	progress, err := LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("progress lookup error = %v; want context.Canceled", err)
	}
	if progress.Status != "" || progress.Total != 0 || progress.Applied != 0 || progress.Applying != 0 || progress.Conflicts != 0 || progress.Missing != 0 || len(progress.Receipts) != 0 {
		t.Fatalf("canceled lookup returned partial progress: %+v", progress)
	}
}
