package govba

import (
	"context"
	"encoding/json"
	"errors"
	"os"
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

	secondPublisherEntered := make(chan struct{})
	releaseSecondPublisher := make(chan struct{})
	secondOutcome := make(chan struct {
		resolution HostArgumentTransactionResolution
		err error
	}, 1)
	go func() {
		resolution, recoverErr := secondCoordinator.RecoverCommitDecisionWithLease(context.Background(), request, secondLeases,
			func(ctx context.Context, got HostArgumentTransactionOperationRequest, token string, epoch uint64) (string, error) {
				if epoch != 2 { return "", errors.New("second Host publisher received unexpected epoch") }
				if err := secondLeases.ValidateActiveRecoveryLease(ctx, got, token, epoch); err != nil { return "", err }
				current, getErr := secondRegistry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
				if getErr != nil { return "", getErr }
				if current.RecoveryFencingEpoch != 2 { return "", errors.New("second publisher did not observe epoch 2") }
				close(secondPublisherEntered)
				<-releaseSecondPublisher
				return "new-owner-result", nil
			})
		secondOutcome <- struct {
			resolution HostArgumentTransactionResolution
			err error
		}{resolution, recoverErr}
	}()
	<-secondPublisherEntered

	// Owner 2 has published epoch 2 and still holds its active lease. Resume
	// owner 1 now: its old token must fail at the Host boundary while owner 2
	// is still active, not merely after owner 2 has completed and released.
	close(releaseFirstPublisher)
	select {
	case first := <-firstOutcome:
		hostWriteErr := <-staleHostWriteResult
		if !errors.Is(hostWriteErr, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
			t.Fatalf("stale Host write validation=%v; want stale epoch rejection", hostWriteErr)
		}
		if first.err == nil { t.Fatal("delayed first owner must not report success for its rejected Host publication") }
		if first.resolution.State != HostArgumentTransactionResolutionCommitDecided ||
			first.resolution.RecoveryFencingEpoch != 2 {
			t.Fatalf("delayed first owner resolution=%+v; want CommitDecided at successor epoch 2", first.resolution)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for delayed first owner")
	}

	// The old owner's Release must not remove or invalidate the successor's
	// still-active marker.
	currentLease, err := os.ReadFile(secondLeases.leasePath(request))
	if err != nil { t.Fatalf("successor lease marker disappeared: %v", err) }
	var successor hostArgumentTransactionMutationBatchRecoveryLeaseRecord
	if err := json.Unmarshal(currentLease, &successor); err != nil { t.Fatal(err) }
	if successor.Epoch != 2 { t.Fatalf("active successor lease epoch=%d; want 2", successor.Epoch) }
	if err := secondLeases.ValidateActiveRecoveryLease(context.Background(), request, successor.Token, 2); err != nil {
		t.Fatalf("successor lease invalid after stale owner release: %v", err)
	}

	close(releaseSecondPublisher)
	second := <-secondOutcome
	if second.err != nil { t.Fatalf("second owner recovery: %v", second.err) }
	if second.resolution.State != HostArgumentTransactionResolutionCommitted ||
		second.resolution.RecoveryFencingEpoch != 2 ||
		second.resolution.ResultToken != "new-owner-result" {
		t.Fatalf("second owner resolution=%+v; want committed epoch 2", second.resolution)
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
