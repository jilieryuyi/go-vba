package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestAuditMutationBatchReportsCommittedWithMissingReceiptsAsInconsistent(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-audit-committed-incomplete")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "published"); err != nil {
		t.Fatal(err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, registry, manifestStore, receiptStore, request)
	if !errors.Is(err, ErrHostArgumentTransactionMutationBatchInconsistent) {
		t.Fatalf("audit error=%v; want inconsistent batch", err)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditInconsistent ||
		audit.Resolution.State != HostArgumentTransactionResolutionCommitted ||
		audit.Progress.Missing != 2 || len(audit.Findings) == 0 {
		t.Fatalf("audit report=%+v", audit)
	}
}

func TestAuditMutationBatchReportsIncompleteWithoutChangingState(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-audit-incomplete")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, registry, manifestStore, receiptStore, request)
	if err != nil { t.Fatal(err) }
	if audit.Status != HostArgumentTransactionMutationBatchAuditIncomplete ||
		audit.Resolution.State != HostArgumentTransactionResolutionPrepared ||
		audit.Progress.Missing != 1 {
		t.Fatalf("audit report=%+v", audit)
	}
	after, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if after.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("audit mutated registry state to %q", after.State)
	}
}


type cancelAfterRegistryAuditGet struct {
	HostArgumentTransactionOperationRegistry
	cancel context.CancelFunc
}

func (r cancelAfterRegistryAuditGet) Get(domain string, id HostArgumentTransactionOperationID, fingerprint string) (HostArgumentTransactionResolution, error) {
	resolution, err := r.HostArgumentTransactionOperationRegistry.Get(domain, id, fingerprint)
	r.cancel()
	return resolution, err
}

func TestAuditMutationBatchDiscardsRegistrySnapshotWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-audit-cancel-after-registry-read")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutation := newBatchMutation(1, "before", "after")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{mutation})
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(context.Background(), request, manifest); err != nil { t.Fatal(err) }

	cancellingRegistry := cancelAfterRegistryAuditGet{HostArgumentTransactionOperationRegistry: registry, cancel: cancel}
	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, cancellingRegistry, manifestStore, receiptStore, request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("audit error=%v; want context.Canceled", err)
	}
	if audit.Status != "" || len(audit.Findings) != 0 || audit.Progress.Total != 0 || audit.Resolution.State != "" {
		t.Fatalf("audit returned partial registry snapshot after cancellation: %+v", audit)
	}
}

func TestMutationBatchProgressRejectsReceiptEpochRegressionAcrossSequences(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-receipt-epoch-regression")
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "one-before", "one-after"),
		newBatchMutation(2, "two-before", "two-after", 1),
	}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }
	for i, epoch := range []uint64{5, 4} {
		observed := *mutations[i].ExpectedBefore
		receipt := HostArgumentTransactionMutationReceipt{
			DomainIdentity: request.DomainIdentity,
			OperationID: string(request.OperationID),
			Fingerprint: request.Fingerprint,
			Sequence: mutations[i].Sequence,
			RecoveryFencingEpoch: epoch,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: &observed,
		}
		if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, receipt); err != nil { t.Fatal(err) }
	}
	if _, err := LookupHostArgumentTransactionMutationBatchProgress(ctx, manifestStore, receiptStore, request); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("progress lookup error=%v; want receipt fencing epoch conflict", err)
	}
}


func TestAuditWALRegistryCommitDecisionWithIncompleteReceiptsAfterReopen(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "wal-commit-decision-incomplete-after-reopen")
	walPath := filepath.Join(root, "registry.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil { t.Fatal(err) }
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	if err := registry.Close(); err != nil { t.Fatal(err) }

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil { t.Fatal(err) }
	defer reopened.Close()
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, reopened, manifestStore, receiptStore, request)
	if !errors.Is(err, ErrHostArgumentTransactionMutationBatchInconsistent) {
		t.Fatalf("audit error=%v; want inconsistent durable state", err)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditInconsistent ||
		audit.Resolution.State != HostArgumentTransactionResolutionCommitDecided ||
		!audit.Resolution.CommitDecisionRecorded || audit.Progress.Missing != 2 {
		t.Fatalf("reopened WAL audit=%+v", audit)
	}
	// An irreversible decision without complete Applied receipts must remain
	// unresolved; audit is read-only and must not manufacture missing receipts.
	after, err := reopened.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if after.State != HostArgumentTransactionResolutionCommitDecided || !after.CommitDecisionRecorded {
		t.Fatalf("audit changed WAL resolution: %+v", after)
	}
}


func TestAuditFlagsConflictReceiptAfterCommitDecision(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "commit-decided-conflict-receipt")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutation := newBatchMutation(1, "before", "after")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{mutation})
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	observed := *mutation.ExpectedBefore
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, Sequence: 1,
		State: HostArgumentTransactionMutationReceiptApplying, ObservedState: &observed,
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, applying); err != nil { t.Fatal(err) }
	conflict := applying
	conflict.State = HostArgumentTransactionMutationReceiptConflictState
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, receiptStore, request, conflict); err != nil { t.Fatal(err) }

	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, registry, manifestStore, receiptStore, request)
	if !errors.Is(err, ErrHostArgumentTransactionMutationBatchInconsistent) {
		t.Fatalf("audit error=%v; want irreversible-decision conflict inconsistency", err)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditInconsistent ||
		audit.Resolution.State != HostArgumentTransactionResolutionCommitDecided ||
		audit.Progress.Conflicts != 1 || len(audit.Findings) < 2 {
		t.Fatalf("audit=%+v", audit)
	}
}
