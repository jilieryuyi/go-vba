package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// This adversarial test models a supervisor incorrectly or prematurely
// reclaiming an owner marker while the former worker is still delayed.
// The WAL fencing epoch must remain authoritative even in that scenario.
func TestRecoveryCoordinatorLeaseFencesDelayedOwnerAcrossWALHandles(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "operations.wal")
	firstRegistry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil { t.Fatal(err) }
	defer func() { if err := firstRegistry.Close(); err != nil { t.Errorf("close first WAL: %v", err) } }()
	secondRegistry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil { t.Fatal(err) }
	defer func() { if err := secondRegistry.Close(); err != nil { t.Errorf("close second WAL: %v", err) } }()

	request := newCoordinatorTestRequest(t, "recovery-cross-handle-owner-handoff")
	if _, created, err := request.Reserve(firstRegistry); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v; want true,nil", created, err)
	}
	if _, err := firstRegistry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }

	leaseRoot := filepath.Join(root, "leases")
	firstLeases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(leaseRoot)
	if err != nil { t.Fatal(err) }
	secondLeases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(leaseRoot)
	if err != nil { t.Fatal(err) }
	firstCoordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(firstRegistry)
	if err != nil { t.Fatal(err) }
	secondCoordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(secondRegistry)
	if err != nil { t.Fatal(err) }

	firstPublisherEntered := make(chan struct{})
	releaseFirstPublisher := make(chan struct{})
	staleHostWriteResult := make(chan error, 1)
	firstOutcome := make(chan struct {
		resolution HostArgumentTransactionResolution
		err error
	}, 1)
	go func() {
		resolution, err := firstCoordinator.RecoverCommitDecisionWithLease(context.Background(), request, firstLeases,
			func(ctx context.Context, got HostArgumentTransactionOperationRequest, token string, epoch uint64) (string, error) {
				close(firstPublisherEntered)
				<-releaseFirstPublisher
				if epoch != 1 { return "", errors.New("first Host publisher received unexpected epoch") }
				validationErr := firstLeases.ValidateActiveRecoveryLease(ctx, got, token, epoch)
				staleHostWriteResult <- validationErr
				if !errors.Is(validationErr, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
					return "", errors.New("stale Host write was not rejected")
				}
				return "", validationErr
			})
		firstOutcome <- struct {
			resolution HostArgumentTransactionResolution
			err error
		}{resolution, err}
	}()
	<-firstPublisherEntered

	epochOne, err := firstLeases.CurrentFencingEpoch(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if epochOne != 1 { t.Fatalf("first owner epoch=%d; want 1", epochOne) }

	// Simulate external supervision declaring owner 1 stopped. The delayed
	// publisher is deliberately resumed later to prove the registry fence.
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		firstLeases, request, "test supervisor simulated stale-owner reclamation"); err != nil { t.Fatal(err) }

	secondResolution, err := secondCoordinator.RecoverCommitDecisionWithLease(context.Background(), request, secondLeases,
		func(ctx context.Context, got HostArgumentTransactionOperationRequest, token string, epoch uint64) (string, error) {
			if epoch != 2 { t.Fatalf("second Host publisher epoch=%d; want 2", epoch) }
			if err := secondLeases.ValidateActiveRecoveryLease(ctx, got, token, epoch); err != nil { t.Fatalf("second Host write validation: %v", err) }
			current, getErr := secondRegistry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
			if getErr != nil { t.Fatal(getErr) }
			if current.RecoveryFencingEpoch != 2 {
				t.Fatalf("second publisher observed epoch=%d; want 2", current.RecoveryFencingEpoch)
			}
			return "new-owner-result", nil
		})
	if err != nil { t.Fatalf("second owner recovery: %v", err) }
	if secondResolution.State != HostArgumentTransactionResolutionCommitted ||
		secondResolution.RecoveryFencingEpoch != 2 ||
		secondResolution.ResultToken != "new-owner-result" {
		t.Fatalf("second owner resolution=%+v; want committed epoch 2", secondResolution)
	}

	close(releaseFirstPublisher)
	select {
	case first := <-firstOutcome:
		hostWriteErr := <-staleHostWriteResult
		if !errors.Is(hostWriteErr, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
			t.Fatalf("stale Host write validation=%v; want stale epoch rejection", hostWriteErr)
		}
		if first.err == nil {
			t.Fatal("delayed first owner should report that its superseded lease marker cannot be released")
		}
		if first.resolution.State != HostArgumentTransactionResolutionCommitted ||
			first.resolution.RecoveryFencingEpoch != 2 ||
			first.resolution.ResultToken != "new-owner-result" {
			t.Fatalf("delayed first owner resolution=%+v; want authoritative epoch-2 commit", first.resolution)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for delayed first owner")
	}

	final, err := firstRegistry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.RecoveryFencingEpoch != 2 ||
		final.ResultToken != "new-owner-result" {
		t.Fatalf("final durable state=%+v; stale owner overwrote new owner", final)
	}
	currentEpoch, err := secondLeases.CurrentFencingEpoch(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if currentEpoch != 2 { t.Fatalf("lease high-water epoch=%d; want 2", currentEpoch) }
}
