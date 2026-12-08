package govba

import (
	"context"
	"sync"
	"testing"
)

func TestRecoveryCoordinatorConcurrentIdenticalPublicationConverges(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	request := newCoordinatorTestRequest(t, "recover-concurrent-identical")
	if _, _, err := request.Reserve(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	const workers = 2
	entered := make(chan struct{}, workers)
	release := make(chan struct{})
	var publishCalls sync.WaitGroup
	publishCalls.Add(workers)
	publisher := func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
		entered <- struct{}{}
		<-release
		publishCalls.Done()
		return "same-idempotent-result", nil
	}

	type outcome struct {
		resolution HostArgumentTransactionResolution
		err        error
	}
	outcomes := make(chan outcome, workers)
	var workersDone sync.WaitGroup
	workersDone.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer workersDone.Done()
			coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
			if err != nil {
				outcomes <- outcome{err: err}
				return
			}
			resolution, err := coordinator.RecoverCommitDecision(context.Background(), request, publisher)
			outcomes <- outcome{resolution: resolution, err: err}
		}()
	}

	for i := 0; i < workers; i++ {
		<-entered
	}
	close(release)
	workersDone.Wait()
	close(outcomes)
	publishCalls.Wait()

	for result := range outcomes {
		if result.err != nil {
			t.Fatalf("concurrent recovery returned error: %v", result.err)
		}
		if result.resolution.State != HostArgumentTransactionResolutionCommitted ||
			result.resolution.ResultToken != "same-idempotent-result" ||
			!result.resolution.CommitDecisionRecorded {
			t.Fatalf("concurrent recovery resolution = %+v", result.resolution)
		}
	}

	final, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.ResultToken != "same-idempotent-result" {
		t.Fatalf("final registry resolution = %+v", final)
	}
}

func TestRecoveryCoordinatorPublishFailureObservesConcurrentCommit(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	request := newCoordinatorTestRequest(t, "recover-failure-races-commit")
	if _, _, err := request.Reserve(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	failPublisherEntered := make(chan struct{})
	releaseFailure := make(chan struct{})
	successPublisherEntered := make(chan struct{})
	type outcome struct {
		resolution HostArgumentTransactionResolution
		err error
	}
	outcomes := make(chan outcome, 2)

	failCoordinator, _ := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	successCoordinator, _ := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	go func() {
		resolution, err := failCoordinator.RecoverCommitDecision(context.Background(), request,
			func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
				close(failPublisherEntered)
				<-releaseFailure
				return "", errors.New("transient transport failure")
			})
		outcomes <- outcome{resolution: resolution, err: err}
	}()
	<-failPublisherEntered

	go func() {
		resolution, err := successCoordinator.RecoverCommitDecision(context.Background(), request,
			func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
				close(successPublisherEntered)
				return "durable-success-token", nil
			})
		outcomes <- outcome{resolution: resolution, err: err}
	}()
	<-successPublisherEntered

	// Wait until the successful worker has durably committed before allowing
	// the failed worker to attempt its CommitDecided -> Unknown transition.
	committed := false
	for i := 0; i < 100000; i++ {
		current, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
		if err != nil {
			t.Fatal(err)
		}
		if current.State == HostArgumentTransactionResolutionCommitted {
			committed = true
			break
		}
	}
	if !committed {
		close(releaseFailure)
		t.Fatal("successful recovery did not persist Committed")
	}
	close(releaseFailure)

	first := <-outcomes
	second := <-outcomes
	for _, result := range []outcome{first, second} {
		if result.err != nil {
			t.Fatalf("recovery worker returned error after durable commit: %v", result.err)
		}
		if result.resolution.State != HostArgumentTransactionResolutionCommitted ||
			result.resolution.ResultToken != "durable-success-token" {
			t.Fatalf("recovery resolution = %+v", result.resolution)
		}
	}
}
