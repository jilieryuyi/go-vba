package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryCoordinatorWithLeasePublishesEpochBeforeHostRecovery(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "recovery-coordinator-fenced-lease")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := request.Reserve(registry); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil { t.Fatal(err) }

	publishCalls := 0
	resolution, err := coordinator.RecoverCommitDecisionWithLease(context.Background(), request, leases,
		func(ctx context.Context, got HostArgumentTransactionOperationRequest, token string, epoch uint64) (string, error) {
			publishCalls++
			if token == "" || epoch != 1 { t.Fatalf("publisher ownership token=%q epoch=%d; want token and epoch 1", token, epoch) }
			if leaseErr := leases.ValidateActiveRecoveryLease(ctx, got, token, epoch); leaseErr != nil { t.Fatalf("Host boundary lease validation: %v", leaseErr) }
			current, getErr := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
			if getErr != nil { t.Fatal(getErr) }
			if current.RecoveryFencingEpoch != 1 {
				t.Fatalf("publisher observed epoch %d; want epoch 1 already durably published", current.RecoveryFencingEpoch)
			}
			return "lease-recovered-token", nil
		})
	if err != nil { t.Fatal(err) }
	if resolution.State != HostArgumentTransactionResolutionCommitted ||
		resolution.RecoveryFencingEpoch != 1 || resolution.ResultToken != "lease-recovered-token" {
		t.Fatalf("resolution=%+v; want fenced Committed result", resolution)
	}
	if publishCalls != 1 { t.Fatalf("publisher calls=%d; want 1", publishCalls) }
	if _, err := os.Stat(leases.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("recovery lease was not released: %v", err)
	}

	// A terminal retry is observational: it must not allocate or publish epoch 2.
	again, err := coordinator.RecoverCommitDecisionWithLease(context.Background(), request, leases,
		func(context.Context, HostArgumentTransactionOperationRequest, string, uint64) (string, error) {
			publishCalls++
			return "unexpected", nil
		})
	if err != nil { t.Fatal(err) }
	if again != resolution || publishCalls != 1 { t.Fatalf("terminal retry=%+v calls=%d", again, publishCalls) }
	epoch, err := leases.CurrentFencingEpoch(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if epoch != 1 { t.Fatalf("lease counter=%d; terminal retry must not allocate another epoch", epoch) }
}

func TestRecoveryCoordinatorWithLeaseRejectsStaleEpochBeforePublishing(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "recovery-coordinator-stale-lease")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := request.Reserve(registry); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	var fenced HostArgumentTransactionFencedOperationRegistry = registry
	if _, err := fenced.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 2); err != nil { t.Fatal(err) }
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil { t.Fatal(err) }

	calls := 0
	resolution, err := coordinator.RecoverCommitDecisionWithLease(context.Background(), request, leases,
		func(context.Context, HostArgumentTransactionOperationRequest, string, uint64) (string, error) {
			calls++
			return "must-not-publish", nil
		})
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("recovery error=%v; want stale epoch", err)
	}
	if calls != 0 { t.Fatalf("publisher calls=%d; stale lease must not publish", calls) }
	if resolution.RecoveryFencingEpoch != 2 { t.Fatalf("resolution=%+v; persisted epoch 2 must remain authoritative", resolution) }
	if _, err := os.Stat(leases.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lease was not released after stale-epoch rejection: %v", err)
	}
}

func TestRecoveryCoordinatorWithLeaseReleasesLeaseAfterPublishFailure(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "recovery-coordinator-lease-publish-failure")
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, _, err := request.Reserve(registry); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil { t.Fatal(err) }
	publishFailure := errors.New("temporary Host outage")
	resolution, err := coordinator.RecoverCommitDecisionWithLease(context.Background(), request, leases,
		func(context.Context, HostArgumentTransactionOperationRequest, string, uint64) (string, error) {
			return "", publishFailure
		})
	if !errors.Is(err, publishFailure) { t.Fatalf("recovery error=%v; want publisher failure", err) }
	if resolution.State != HostArgumentTransactionResolutionUnknown || !resolution.CommitDecisionRecorded ||
		resolution.RecoveryFencingEpoch != 1 {
		t.Fatalf("resolution=%+v; want Unknown with decision and epoch 1", resolution)
	}
	if _, err := os.Stat(leases.leasePath(request)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lease was not released after publisher failure: %v", err)
	}
}
