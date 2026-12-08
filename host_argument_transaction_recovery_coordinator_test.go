package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestRecoveryCoordinatorCompletesCommitDecisionAfterWALReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recover-commit-decision.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "recover-commit-decision")
	if _, created, reserveErr := request.Reserve(registry); reserveErr != nil || !created {
		t.Fatalf("Reserve = created %t, err %v; want true, nil", created, reserveErr)
	}
	decided, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil {
		t.Fatal(err)
	}
	if !decided.CommitDecisionRecorded {
		t.Fatal("commit decision marker was not recorded")
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	registry, err = OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	publishCalls := 0
	resolution, err := recovery.RecoverCommitDecision(context.Background(), request,
		func(_ context.Context, got HostArgumentTransactionOperationRequest) (string, error) {
			publishCalls++
			if got.OperationID != request.OperationID || got.Fingerprint != request.Fingerprint {
				t.Fatalf("recovery request = %+v, want original request", got)
			}
			return "recovered-result-token", nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if resolution.State != HostArgumentTransactionResolutionCommitted ||
		!resolution.CommitDecisionRecorded ||
		resolution.ResultToken != "recovered-result-token" {
		t.Fatalf("recovered resolution = %+v", resolution)
	}
	if publishCalls != 1 {
		t.Fatalf("recovery publish calls = %d, want 1", publishCalls)
	}

	// A second recovery pass must be observational and must not republish.
	again, err := recovery.RecoverCommitDecision(context.Background(), request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			publishCalls++
			return "unexpected-token", nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if again != resolution || publishCalls != 1 {
		t.Fatalf("second recovery = %+v, calls=%d; want unchanged committed result and one publish", again, publishCalls)
	}
}

func TestRecoveryCoordinatorOnlyReplaysUnknownWithCommitDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}

	withDecision := newCoordinatorTestRequest(t, "recover-unknown-decided")
	if _, _, err := withDecision.Reserve(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(withDecision.DomainIdentity, withDecision.OperationID, withDecision.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(withDecision.DomainIdentity, withDecision.OperationID, withDecision.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, ""); err != nil {
		t.Fatal(err)
	}

	calls := 0
	resolution, err := recovery.RecoverCommitDecision(context.Background(), withDecision,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			calls++
			return "unknown-recovered-token", nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if resolution.State != HostArgumentTransactionResolutionCommitted || calls != 1 {
		t.Fatalf("resolution=%+v publish calls=%d; want Committed and one call", resolution, calls)
	}

	withoutDecision := newCoordinatorTestRequest(t, "recover-unknown-undecided")
	if _, _, err := withoutDecision.Reserve(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(withoutDecision.DomainIdentity, withoutDecision.OperationID, withoutDecision.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil {
		t.Fatal(err)
	}
	_, err = recovery.RecoverCommitDecision(context.Background(), withoutDecision,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			calls++
			return "must-not-replay", nil
		})
	if !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("recovery without commit decision error = %v, want invalid state", err)
	}
	if calls != 1 {
		t.Fatalf("publisher calls after undecided Unknown = %d, want unchanged 1", calls)
	}
}

func TestRecoveryCoordinatorPublishFailureRetainsUnknownCommitDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "recover-publish-failure")
	if _, _, err := request.Reserve(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("Host still unavailable")
	resolution, err := recovery.RecoverCommitDecision(context.Background(), request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			return "", failure
		})
	if !errors.Is(err, failure) {
		t.Fatalf("recovery error = %v, want publisher failure", err)
	}
	if resolution.State != HostArgumentTransactionResolutionUnknown || !resolution.CommitDecisionRecorded {
		t.Fatalf("resolution = %+v, want Unknown with commit decision", resolution)
	}
}


func TestRecoveryCoordinatorPublisherPanicLeavesRecoverableUnknownDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "recover-publisher-panic")
	if _, _, err := request.Reserve(registry); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }

	resolution, err := recovery.RecoverCommitDecision(context.Background(), request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			panic("simulated Host adapter panic")
		})
	if err == nil {
		t.Fatal("expected publisher panic to be converted to an error")
	}
	if resolution.State != HostArgumentTransactionResolutionUnknown || !resolution.CommitDecisionRecorded {
		t.Fatalf("resolution=%+v; want recoverable Unknown decision", resolution)
	}

	// A subsequent recovery may safely retry because the commit decision was
	// durable before the panic. The Host adapter must deduplicate by OperationID.
	recovered, err := recovery.RecoverCommitDecision(context.Background(), request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			return "after-panic-token", nil
		})
	if err != nil { t.Fatal(err) }
	if recovered.State != HostArgumentTransactionResolutionCommitted || recovered.ResultToken != "after-panic-token" {
		t.Fatalf("recovered=%+v", recovered)
	}
}

func TestRecoveryCoordinatorCommitsDurableSuccessAfterCallerCancellation(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "recover-cancel-after-host-success")
	if _, _, err := request.Reserve(registry); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }

	ctx, cancel := context.WithCancel(context.Background())
	resolution, err := recovery.RecoverCommitDecision(ctx, request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			// The Host has durably published. Caller cancellation must not cause
			// GoVBA to forget that success or leave a false Unknown state.
			cancel()
			return "durable-before-cancel-token", nil
		})
	if err != nil { t.Fatal(err) }
	if resolution.State != HostArgumentTransactionResolutionCommitted ||
		resolution.ResultToken != "durable-before-cancel-token" {
		t.Fatalf("resolution=%+v; want durable Committed result", resolution)
	}
}
