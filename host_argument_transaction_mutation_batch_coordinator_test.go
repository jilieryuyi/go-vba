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
