package govba

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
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


func TestRecoverStagedCommitConcurrentWorkersConvergeOnIdempotentPublication(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "staged-commit-concurrent-recovery")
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

	const workers = 2
	entered := make(chan struct{}, workers)
	release := make(chan struct{})
	outcomes := make(chan error, workers)
	var done sync.WaitGroup
	done.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer done.Done()
			resolution, _, recoverErr := RecoverStagedHostArgumentTransactionCommit(
				ctx, registry, payloadStore, manifestStore, receiptStore, request,
				func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload) (string, error) {
					entered <- struct{}{}
					<-release
					return "same-host-idempotency-token", nil
				},
			)
			if recoverErr != nil {
				outcomes <- recoverErr
				return
			}
			if resolution.State != HostArgumentTransactionResolutionCommitted ||
				resolution.ResultToken != "same-host-idempotency-token" {
				outcomes <- fmt.Errorf("unexpected concurrent resolution: %+v", resolution)
				return
			}
			outcomes <- nil
		}()
	}
	for i := 0; i < workers; i++ { <-entered }
	close(release)
	done.Wait()
	close(outcomes)
	for recoverErr := range outcomes {
		if recoverErr != nil { t.Fatal(recoverErr) }
	}
	final, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.ResultToken != "same-host-idempotency-token" || !final.CommitDecisionRecorded {
		t.Fatalf("final resolution=%+v", final)
	}
}


func prepareFencedStagedCommitRecovery(t *testing.T, name string) (
	context.Context,
	HostArgumentTransactionOperationRequest,
	*MemoryHostArgumentTransactionOperationRegistry,
	*FileHostArgumentTransactionStagingStore,
	*FileHostArgumentTransactionMutationBatchManifestStore,
	*FileHostArgumentTransactionMutationReceiptStore,
	*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore,
	HostArgumentTransactionPayload,
) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, name)
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil { t.Fatal(err) }
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	receiptStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil { t.Fatal(err) }
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	payload := validCoordinatorPayload(request)
	if _, err := StageHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request, payload); err != nil { t.Fatal(err) }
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
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	return ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, payload
}

func TestRecoverStagedCommitWithLeasePassesOwnerToHostPublisher(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, payload := prepareFencedStagedCommitRecovery(t, "staged-commit-lease-fenced")
	calls := 0
	resolution, audit, err := RecoverStagedHostArgumentTransactionCommitWithLease(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(publishCtx context.Context, got HostArgumentTransactionOperationRequest, gotPayload HostArgumentTransactionPayload, token string, epoch uint64) (string, error) {
			calls++
			if got.OperationID != request.OperationID || got.DomainIdentity != request.DomainIdentity ||
				got.Fingerprint != request.Fingerprint || len(gotPayload.Mutations) != len(payload.Mutations) {
				t.Fatalf("publisher request/payload mismatch")
			}
			if token == "" || epoch != 1 { t.Fatalf("publisher token=%q epoch=%d", token, epoch) }
			if err := leases.ValidateActiveRecoveryLease(publishCtx, got, token, epoch); err != nil { t.Fatalf("active lease validation: %v", err) }
			current, err := registry.Get(got.DomainIdentity, got.OperationID, got.Fingerprint)
			if err != nil { t.Fatal(err) }
			if current.RecoveryFencingEpoch != epoch { t.Fatalf("registry epoch=%d; want %d before publication", current.RecoveryFencingEpoch, epoch) }
			return "host-durable-publish-token", nil
		},
	)
	if err != nil { t.Fatal(err) }
	if calls != 1 || resolution.State != HostArgumentTransactionResolutionCommitted ||
		resolution.ResultToken != "host-durable-publish-token" || resolution.RecoveryFencingEpoch != 1 ||
		audit.Status != HostArgumentTransactionMutationBatchAuditConsistent {
		t.Fatalf("calls=%d resolution=%+v audit=%+v", calls, resolution, audit)
	}
	if _, err := os.Stat(leases.leasePath(request)); !errors.Is(err, os.ErrNotExist) { t.Fatalf("lease not released: %v", err) }

	// A committed retry is observational: it must not reacquire a lease,
	// allocate another epoch, or invoke the Host publisher again.
	again, _, retryErr := RecoverStagedHostArgumentTransactionCommitWithLease(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload, string, uint64) (string, error) {
			calls++
			return "unexpected-second-publication", nil
		},
	)
	if retryErr != nil || again != resolution || calls != 1 {
		t.Fatalf("committed retry=%+v err=%v publisher calls=%d", again, retryErr, calls)
	}
	epoch, epochErr := leases.CurrentFencingEpoch(ctx, request)
	if epochErr != nil || epoch != 1 { t.Fatalf("lease epoch=%d err=%v; want unchanged epoch 1", epoch, epochErr) }
}

func TestRecoverStagedCommitWithLeaseMarksUnknownOnHostPublishFailure(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-lease-publish-failure")
	publishFailure := errors.New("simulated Host publication failure")
	resolution, _, err := RecoverStagedHostArgumentTransactionCommitWithLease(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload, string, uint64) (string, error) {
			return "", publishFailure
		},
	)
	if !errors.Is(err, publishFailure) { t.Fatalf("error=%v; want publisher failure", err) }
	if resolution.State != HostArgumentTransactionResolutionUnknown || !resolution.CommitDecisionRecorded ||
		resolution.RecoveryFencingEpoch != 1 {
		t.Fatalf("resolution=%+v; want Unknown with durable decision and epoch", resolution)
	}
	if _, err := os.Stat(leases.leasePath(request)); !errors.Is(err, os.ErrNotExist) { t.Fatalf("lease not released: %v", err) }
}


func TestRecoverStagedCommitWithLeaseUsesDurableHostResultWithoutRepublishing(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-host-result-lookup")
	lookupCalls, publishCalls := 0, 0
	resolution, audit, err := RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(gotCtx context.Context, got HostArgumentTransactionOperationRequest) (string, bool, error) {
			lookupCalls++
			current, err := registry.Get(got.DomainIdentity, got.OperationID, got.Fingerprint)
			if err != nil { t.Fatal(err) }
			if current.RecoveryFencingEpoch != 1 { t.Fatalf("lookup ran before epoch publication: %+v", current) }
			if _, err := leases.CurrentFencingEpoch(gotCtx, got); err != nil { t.Fatalf("lease epoch unavailable during lookup: %v", err) }
			return "host-durable-result-42", true, nil
		},
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload, string, uint64) (string, error) {
			publishCalls++
			return "unexpected-republish", nil
		},
	)
	if err != nil { t.Fatal(err) }
	if lookupCalls != 1 || publishCalls != 0 { t.Fatalf("lookup=%d publish=%d; want 1 and 0", lookupCalls, publishCalls) }
	if resolution.State != HostArgumentTransactionResolutionCommitted || resolution.ResultToken != "host-durable-result-42" ||
		audit.Status != HostArgumentTransactionMutationBatchAuditConsistent {
		t.Fatalf("resolution=%+v audit=%+v", resolution, audit)
	}
	if _, err := os.Stat(leases.leasePath(request)); !errors.Is(err, os.ErrNotExist) { t.Fatalf("lease not released: %v", err) }
}

func TestRecoverStagedCommitWithLeasePublishesWhenHostResultMissing(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-host-result-missing")
	lookupCalls, publishCalls := 0, 0
	resolution, _, err := RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, bool, error) {
			lookupCalls++
			return "", false, nil
		},
		func(_ context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionPayload, token string, epoch uint64) (string, error) {
			publishCalls++
			if token == "" || epoch != 1 { t.Fatalf("token=%q epoch=%d", token, epoch) }
			return "new-host-result", nil
		},
	)
	if err != nil { t.Fatal(err) }
	if lookupCalls != 1 || publishCalls != 1 || resolution.State != HostArgumentTransactionResolutionCommitted ||
		resolution.ResultToken != "new-host-result" {
		t.Fatalf("lookup=%d publish=%d resolution=%+v", lookupCalls, publishCalls, resolution)
	}
}

func TestRecoverStagedCommitWithLeaseRejectsInconsistentHostLookup(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-host-result-inconsistent")
	publishCalls := 0
	resolution, _, err := RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, bool, error) {
			return "orphan-token", false, nil
		},
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload, string, uint64) (string, error) {
			publishCalls++
			return "unexpected", nil
		},
	)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) || publishCalls != 0 ||
		resolution.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("resolution=%+v err=%v publish calls=%d", resolution, err, publishCalls)
	}
}


func TestStagedPublicationReceiptBindsExactPayloadAndOperation(t *testing.T) {
	ctx, request, _, payloadStore, manifestStore, _, _, _ := prepareFencedStagedCommitRecovery(t, "staged-publication-receipt-binding")
	payload, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request)
	if err != nil { t.Fatal(err) }
	receipt, err := NewHostArgumentTransactionStagedPublicationReceipt(request, payload, "durable-result")
	if err != nil { t.Fatal(err) }
	if err := ValidateHostArgumentTransactionStagedPublicationReceipt(request, payload, receipt); err != nil {
		t.Fatalf("valid receipt rejected: %v", err)
	}
	wrongPayload := payload
	wrongPayload.Mutations = append([]HostArgumentTransactionMutation(nil), payload.Mutations...)
	wrongPayload.Mutations[0].Member += "-tampered"
	if err := ValidateHostArgumentTransactionStagedPublicationReceipt(request, wrongPayload, receipt); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("tampered payload accepted: %v", err)
	}
	wrongRequest := request
	wrongRequest.OperationID = HostArgumentTransactionOperationID(string(request.OperationID) + "-other")
	if err := ValidateHostArgumentTransactionStagedPublicationReceipt(wrongRequest, payload, receipt); err == nil {
		t.Fatal("receipt accepted for a different operation")
	}
}

func TestRecoverStagedCommitWithLeaseAndReceiptSkipsDuplicatePublication(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-typed-receipt")
	payload, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request)
	if err != nil { t.Fatal(err) }
	receipt, err := NewHostArgumentTransactionStagedPublicationReceipt(request, payload, "typed-durable-result")
	if err != nil { t.Fatal(err) }
	lookupCalls, publishCalls := 0, 0
	resolution, audit, err := RecoverStagedHostArgumentTransactionCommitWithLeaseAndReceipt(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(context.Context, HostArgumentTransactionOperationRequest) (HostArgumentTransactionStagedPublicationReceipt, bool, error) {
			lookupCalls++
			return receipt, true, nil
		},
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload, string, uint64) (string, error) {
			publishCalls++
			return "duplicate", nil
		},
	)
	if err != nil { t.Fatal(err) }
	if lookupCalls != 1 || publishCalls != 0 { t.Fatalf("lookup=%d publish=%d", lookupCalls, publishCalls) }
	if resolution.State != HostArgumentTransactionResolutionCommitted || resolution.ResultToken != "typed-durable-result" ||
		audit.Status != HostArgumentTransactionMutationBatchAuditConsistent {
		t.Fatalf("resolution=%+v audit=%+v", resolution, audit)
	}
}

func TestRecoverStagedCommitWithLeaseAndReceiptRejectsTamperedReceipt(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-typed-receipt-tampered")
	payload, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request)
	if err != nil { t.Fatal(err) }
	receipt, err := NewHostArgumentTransactionStagedPublicationReceipt(request, payload, "typed-durable-result")
	if err != nil { t.Fatal(err) }
	receipt.PayloadSHA256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	publishCalls := 0
	resolution, _, err := RecoverStagedHostArgumentTransactionCommitWithLeaseAndReceipt(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request,
		func(context.Context, HostArgumentTransactionOperationRequest) (HostArgumentTransactionStagedPublicationReceipt, bool, error) {
			return receipt, true, nil
		},
		func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionPayload, string, uint64) (string, error) {
			publishCalls++
			return "should-not-publish", nil
		},
	)
	if !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) || publishCalls != 0 ||
		resolution.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("resolution=%+v err=%v publish calls=%d", resolution, err, publishCalls)
	}
}


type stagedPublicationAtomicPublisherTestDouble struct {
	mu sync.Mutex
	receipts map[string]HostArgumentTransactionStagedPublicationReceipt
	created int
	calls int
}

func (p *stagedPublicationAtomicPublisherTestDouble) PublishOrLoadStagedPayload(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	payload HostArgumentTransactionPayload,
	token string,
	epoch uint64,
) (HostArgumentTransactionStagedPublicationReceipt, bool, error) {
	if err := ctx.Err(); err != nil { return HostArgumentTransactionStagedPublicationReceipt{}, false, err }
	if token == "" || epoch == 0 { return HostArgumentTransactionStagedPublicationReceipt{}, false, ErrInvalidHostArgumentTransaction }
	key := request.DomainIdentity + "\x00" + string(request.OperationID)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if existing, ok := p.receipts[key]; ok {
		if err := ValidateHostArgumentTransactionStagedPublicationReceipt(request, payload, existing); err != nil {
			return HostArgumentTransactionStagedPublicationReceipt{}, false, fmt.Errorf("Host idempotency key conflict: %w", err)
		}
		return existing, false, nil
	}
	receipt, err := NewHostArgumentTransactionStagedPublicationReceipt(request, payload, "atomic-result")
	if err != nil { return HostArgumentTransactionStagedPublicationReceipt{}, false, err }
	// This critical section models one Host transaction covering the business
	// effects and durable receipt's create-if-absent operation.
	p.receipts[key] = receipt
	p.created++
	return receipt, true, nil
}

func TestAtomicHostPublisherCreatesReceiptOnlyOnceUnderConcurrentRecovery(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-host-publisher-race")
	payload := HostArgumentTransactionPayload{
		SchemaVersion: HostArgumentTransactionPayloadSchemaVersion,
		AdapterIdentity: request.CoordinatorIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Mutations: []HostArgumentTransactionMutation{{
			Sequence: 1, Kind: HostArgumentTransactionMutationSetValue,
			LocationIdentity: request.Locations[0].Identity(),
			Value: &HostArgumentTransactionValue{Kind: HostArgumentTransactionValueString, Data: []byte("\"value\"")},
			ExpectedBefore: &HostArgumentTransactionStateCondition{},
			ExpectedAfter: &HostArgumentTransactionStateCondition{Exists: true, SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		}},
	}
	if err := payload.Validate(request); err != nil { t.Fatal(err) }
	publisher := &stagedPublicationAtomicPublisherTestDouble{receipts: make(map[string]HostArgumentTransactionStagedPublicationReceipt)}
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			receipt, _, err := publisher.PublishOrLoadStagedPayload(ctx, request, payload, fmt.Sprintf("owner-%d", i), uint64(i+1))
			if err == nil { err = ValidateHostArgumentTransactionStagedPublicationReceipt(request, payload, receipt) }
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs { if err != nil { t.Fatal(err) } }
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if publisher.created != 1 || len(publisher.receipts) != 1 || publisher.calls != workers {
		t.Fatalf("created=%d receipts=%d calls=%d; want 1,1,%d", publisher.created, len(publisher.receipts), publisher.calls, workers)
	}
}

func TestRecoverStagedCommitWithAtomicPublisherUsesReceiptWithoutSeparateLookup(t *testing.T) {
	ctx, request, registry, payloadStore, manifestStore, receiptStore, leases, _ := prepareFencedStagedCommitRecovery(t, "staged-commit-atomic-publisher")
	publisher := &stagedPublicationAtomicPublisherTestDouble{receipts: make(map[string]HostArgumentTransactionStagedPublicationReceipt)}
	resolution, audit, err := RecoverStagedHostArgumentTransactionCommitWithAtomicPublisher(
		ctx, registry, payloadStore, manifestStore, receiptStore, leases, request, publisher,
	)
	if err != nil { t.Fatal(err) }
	if resolution.State != HostArgumentTransactionResolutionCommitted || resolution.ResultToken != "atomic-result" ||
		audit.Status != HostArgumentTransactionMutationBatchAuditConsistent {
		t.Fatalf("resolution=%+v audit=%+v", resolution, audit)
	}
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if publisher.created != 1 || publisher.calls != 1 { t.Fatalf("created=%d calls=%d", publisher.created, publisher.calls) }
}


func TestAtomicHostPublisherRejectsOperationIdentityPayloadConflict(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-host-publisher-conflict")
	payload := validCoordinatorPayload(request)
	publisher := &stagedPublicationAtomicPublisherTestDouble{receipts: make(map[string]HostArgumentTransactionStagedPublicationReceipt)}
	first, created, err := publisher.PublishOrLoadStagedPayload(ctx, request, payload, "owner-1", 1)
	if err != nil || !created { t.Fatalf("first publish created=%v err=%v", created, err) }
	if err := ValidateHostArgumentTransactionStagedPublicationReceipt(request, payload, first); err != nil { t.Fatal(err) }

	conflicting := payload
	conflicting.Mutations = append([]HostArgumentTransactionMutation(nil), payload.Mutations...)
	conflicting.Mutations[0].Value = &HostArgumentTransactionValue{
		Kind: HostArgumentTransactionValueString,
		Data: []byte("\"different-value\""),
	}
	if err := conflicting.Validate(request); err != nil { t.Fatalf("conflicting payload invalid: %v", err) }
	if _, created, err := publisher.PublishOrLoadStagedPayload(ctx, request, conflicting, "owner-2", 2); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) || created {
		t.Fatalf("conflicting retry created=%v err=%v; want fingerprint conflict and no creation", created, err)
	}
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if publisher.created != 1 || len(publisher.receipts) != 1 {
		t.Fatalf("created=%d receipts=%d; conflicting retry must not overwrite receipt", publisher.created, len(publisher.receipts))
	}
}
