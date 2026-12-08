package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestBatchRecoveryCoordinatorResumesPreparedBatchAndAudits(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "prepared-batch-recovery-coordinator")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{
		1: *mutations[0].ExpectedBefore,
		2: *mutations[1].ExpectedBefore,
	}}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, receiptStore, adapter)
	if err != nil { t.Fatal(err) }
	receipts, audit, err := coordinator.RecoverPreparedBatch(ctx, request, mutations)
	if err != nil { t.Fatal(err) }
	if len(receipts) != 2 || audit.Status != HostArgumentTransactionMutationBatchAuditConsistent ||
		audit.Progress.Applied != 2 || audit.Resolution.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("receipts=%+v audit=%+v", receipts, audit)
	}
	if adapter.attempts[1] != 1 || adapter.attempts[2] != 1 {
		t.Fatalf("apply attempts=%v; want one attempt per mutation", adapter.attempts)
	}
}

func TestBatchRecoveryCoordinatorRefusesAfterCommitDecision(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-recovery-after-decision")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, receiptStore, adapter)
	if err != nil { t.Fatal(err) }
	_, _, err = coordinator.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation})
	if !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("recovery error=%v; want invalid state", err)
	}
	if adapter.attempts[1] != 0 { t.Fatalf("Host Apply attempts=%d; must not mutate after commit decision", adapter.attempts[1]) }
}

func TestBatchRecoveryCoordinatorRecordsCommitDecisionOnlyAfterAllApplied(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-commit-decision-gate")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "before-one", "after-one"),
		newBatchMutation(2, "before-two", "after-two", 1),
	}
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{
		1: *mutations[0].ExpectedBefore, 2: *mutations[1].ExpectedBefore,
	}}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, receiptStore, adapter)
	if err != nil { t.Fatal(err) }
	if _, _, err := coordinator.RecordCommitDecision(ctx, request); err == nil {
		t.Fatal("RecordCommitDecision succeeded with no manifest")
	}
	if _, _, err := coordinator.RecoverPreparedBatch(ctx, request, mutations); err != nil { t.Fatal(err) }
	decided, audit, err := coordinator.RecordCommitDecision(ctx, request)
	if err != nil { t.Fatal(err) }
	if decided.State != HostArgumentTransactionResolutionCommitDecided || !decided.CommitDecisionRecorded {
		t.Fatalf("resolution=%+v; want recorded CommitDecided", decided)
	}
	if audit.Progress.Applied != 2 || audit.Status != HostArgumentTransactionMutationBatchAuditConsistent {
		t.Fatalf("audit=%+v", audit)
	}
}

func TestBatchAuditRejectsCommitDecidedWithMissingReceipt(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "commit-decided-missing-receipt")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutation := newBatchMutation(1, "before", "after")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{mutation})
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }
	audit, err := AuditHostArgumentTransactionMutationBatch(ctx, registry, manifestStore, receiptStore, request)
	if !errors.Is(err, ErrHostArgumentTransactionMutationBatchInconsistent) ||
		audit.Status != HostArgumentTransactionMutationBatchAuditInconsistent {
		t.Fatalf("audit=%+v err=%v; want inconsistent", audit, err)
	}
}


type cancelAfterReceiptAuditStore struct {
	HostArgumentTransactionMutationReceiptStore
	cancel context.CancelFunc
}

func (s cancelAfterReceiptAuditStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	receipt, err := s.HostArgumentTransactionMutationReceiptStore.Load(ctx, request, sequence)
	s.cancel()
	return receipt, err
}

func TestBatchCommitDecisionDoesNotPublishAfterAuditCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-commit-decision-cancel-after-audit")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	normalCoordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, receiptStore, adapter)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := normalCoordinator.RecoverPreparedBatch(context.Background(), request, []HostArgumentTransactionMutation{mutation}); err != nil {
		t.Fatal(err)
	}

	cancellingStore := cancelAfterReceiptAuditStore{HostArgumentTransactionMutationReceiptStore: receiptStore, cancel: cancel}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, cancellingStore, adapter)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = coordinator.RecordCommitDecision(ctx, request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RecordCommitDecision error=%v, want context.Canceled", err)
	}
	resolution, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.State != HostArgumentTransactionResolutionPrepared || resolution.CommitDecisionRecorded {
		t.Fatalf("resolution after cancelled audit = %+v; want unchanged Prepared", resolution)
	}
}


type commitDecisionPublishedButReportedConflictRegistry struct {
	HostArgumentTransactionOperationRegistry
}

func (r commitDecisionPublishedButReportedConflictRegistry) CompareAndTransition(domain string, id HostArgumentTransactionOperationID, fingerprint string, expected, next HostArgumentTransactionResolutionState, token string) (HostArgumentTransactionResolution, error) {
	resolution, err := r.HostArgumentTransactionOperationRegistry.CompareAndTransition(domain, id, fingerprint, expected, next, token)
	if err != nil {
		return resolution, err
	}
	return resolution, ErrHostArgumentTransactionStateConflict
}

func TestBatchCommitDecisionReconcilesConcurrentCASWinner(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "batch-commit-decision-cas-winner")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	mutation := newBatchMutation(1, "before", "after")
	adapter := &batchMutationTestAdapter{states: map[uint64]HostArgumentTransactionStateCondition{1: *mutation.ExpectedBefore}}
	recovery, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(registry, manifestStore, receiptStore, adapter)
	if err != nil { t.Fatal(err) }
	if _, _, err := recovery.RecoverPreparedBatch(ctx, request, []HostArgumentTransactionMutation{mutation}); err != nil { t.Fatal(err) }

	racingRegistry := commitDecisionPublishedButReportedConflictRegistry{HostArgumentTransactionOperationRegistry: registry}
	coordinator, err := NewHostArgumentTransactionMutationBatchRecoveryCoordinator(racingRegistry, manifestStore, receiptStore, adapter)
	if err != nil { t.Fatal(err) }
	decided, audit, err := coordinator.RecordCommitDecision(ctx, request)
	if err != nil {
		t.Fatalf("RecordCommitDecision did not reconcile the already-published CAS winner: %v", err)
	}
	if decided.State != HostArgumentTransactionResolutionCommitDecided || !decided.CommitDecisionRecorded ||
		audit.Resolution != decided || audit.Progress.Status != HostArgumentTransactionMutationBatchApplied ||
		audit.Status != HostArgumentTransactionMutationBatchAuditConsistent {
		t.Fatalf("resolution=%+v audit=%+v; want consistent committed decision", decided, audit)
	}
}
