package govba

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRecoverStagedCommitValidatesPayloadAndPublishesOnce(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "staged-commit-recovery")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	payload := validCoordinatorPayload(request)
	if _, err := StageHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request, payload); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range payload.Mutations {
		receipt := HostArgumentTransactionMutationReceipt{
			DomainIdentity: request.DomainIdentity,
			OperationID: string(request.OperationID),
			Fingerprint: request.Fingerprint,
			Sequence: mutation.Sequence,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
		}
		if err := receiptStore.Save(ctx, request, receipt); err != nil { t.Fatal(err) }
		receipt.State = HostArgumentTransactionMutationReceiptApplied
		receipt.ObservedState = cloneHostArgumentTransactionStateCondition(mutation.ExpectedAfter)
		if err := receiptStore.Save(ctx, request, receipt); err != nil { t.Fatal(err) }
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	publishCalls := 0
	resolution, audit, err := RecoverStagedHostArgumentTransactionCommit(
		ctx, registry, payloadStore, manifestStore, receiptStore, request,
		func(_ context.Context, got HostArgumentTransactionOperationRequest, gotPayload HostArgumentTransactionPayload) (string, error) {
			publishCalls++
			if got.OperationID != request.OperationID || len(gotPayload.Mutations) != len(payload.Mutations) {
				t.Fatalf("publisher got request=%+v payload mutations=%d", got, len(gotPayload.Mutations))
			}
			return "durable-publish-token", nil
		},
	)
	if err != nil { t.Fatal(err) }
	if resolution.State != HostArgumentTransactionResolutionCommitted || resolution.ResultToken != "durable-publish-token" {
		t.Fatalf("resolution=%+v", resolution)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditConsistent || publishCalls != 1 {
		t.Fatalf("audit=%+v publish calls=%d", audit, publishCalls)
	}
}

func TestRecoverStagedCommitDoesNotPublishIncompleteBatch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "staged-commit-incomplete")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil { t.Fatal(err) }
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	payload := validCoordinatorPayload(request)
	if _, err := StageHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request, payload); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	calls := 0
	_, _, err = RecoverStagedHostArgumentTransactionCommit(ctx, registry, payloadStore, manifestStore, receiptStore, request,
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload) (string, error) {
			calls++
			return "should-not-publish", nil
		})
	if err == nil || calls != 0 {
		t.Fatalf("error=%v publish calls=%d; want audit rejection without publication", err, calls)
	}
}


func TestRecoverStagedCommitHonorsCancellationBeforePublication(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	request := newCoordinatorTestRequest(t, "staged-commit-cancelled")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }

	calls := 0
	_, _, err = RecoverStagedHostArgumentTransactionCommit(
		ctx, registry, payloadStore, manifestStore, receiptStore, request,
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload) (string, error) {
			calls++
			return "must-not-publish", nil
		},
	)
	if err != context.Canceled || calls != 0 {
		t.Fatalf("error=%v publish calls=%d; want context.Canceled and no publication", err, calls)
	}
}


type cancelAfterStagingLoadStore struct {
	HostArgumentTransactionStagingStore
	cancel context.CancelFunc
}

func (s cancelAfterStagingLoadStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest) ([]byte, error) {
	payload, err := s.HostArgumentTransactionStagingStore.Load(ctx, request)
	if err == nil {
		s.cancel()
	}
	return payload, err
}

func TestRecoverStagedCommitRechecksCancellationAfterPayloadLoad(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "staged-commit-cancel-after-load")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil {
		t.Fatal(err)
	}
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	payload := validCoordinatorPayload(request)
	if _, err := StageHostArgumentTransactionPayloadWithManifest(context.Background(), payloadStore, manifestStore, request, payload); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range payload.Mutations {
		receipt := HostArgumentTransactionMutationReceipt{
			DomainIdentity: request.DomainIdentity,
			OperationID: string(request.OperationID),
			Fingerprint: request.Fingerprint,
			Sequence: mutation.Sequence,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: cloneHostArgumentTransactionStateCondition(mutation.ExpectedBefore),
		}
		if err := receiptStore.Save(context.Background(), request, receipt); err != nil { t.Fatal(err) }
		receipt.State = HostArgumentTransactionMutationReceiptApplied
		receipt.ObservedState = cloneHostArgumentTransactionStateCondition(mutation.ExpectedAfter)
		if err := receiptStore.Save(context.Background(), request, receipt); err != nil { t.Fatal(err) }
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	calls := 0
	_, _, err = RecoverStagedHostArgumentTransactionCommit(
		ctx, registry, cancelAfterStagingLoadStore{HostArgumentTransactionStagingStore: payloadStore, cancel: cancel},
		manifestStore, receiptStore, request,
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload) (string, error) {
			calls++
			return "must-not-publish", nil
		},
	)
	if err != context.Canceled || calls != 0 {
		t.Fatalf("error=%v publish calls=%d; want cancellation after load and no publication", err, calls)
	}
	resolution, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if resolution.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("registry state changed despite cancellation: %+v", resolution)
	}
}
