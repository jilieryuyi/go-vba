package govba

import (
	"context"
	"errors"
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

func TestRecoveryCoordinatorSuccessfulPublishCanCommitFromConcurrentUnknown(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	request := newCoordinatorTestRequest(t, "recover-success-from-unknown-race")
	if _, _, err := request.Reserve(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	failEntered := make(chan struct{})
	releaseFail := make(chan struct{})
	successEntered := make(chan struct{})
	releaseSuccess := make(chan struct{})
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
				close(failEntered)
				<-releaseFail
				return "", errors.New("transient publish failure")
			})
		outcomes <- outcome{resolution: resolution, err: err}
	}()
	<-failEntered
	go func() {
		resolution, err := successCoordinator.RecoverCommitDecision(context.Background(), request,
			func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
				close(successEntered)
				<-releaseSuccess
				return "committed-after-unknown", nil
			})
		outcomes <- outcome{resolution: resolution, err: err}
	}()
	<-successEntered

	close(releaseFail)
	unknownPersisted := false
	for i := 0; i < 100000; i++ {
		current, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
		if err != nil {
			t.Fatal(err)
		}
		if current.State == HostArgumentTransactionResolutionUnknown && current.CommitDecisionRecorded {
			unknownPersisted = true
			break
		}
	}
	if !unknownPersisted {
		close(releaseSuccess)
		t.Fatal("failed publisher did not persist Unknown with commit decision")
	}
	close(releaseSuccess)

	for i := 0; i < 2; i++ {
		result := <-outcomes
		if result.err == nil {
			// The worker whose own publisher failed may still observe the
			// successful worker's final committed state and return success.
			if result.resolution.State != HostArgumentTransactionResolutionCommitted {
				t.Fatalf("nil-error recovery resolution = %+v", result.resolution)
			}
			continue
		}
		// If the failure worker returned before the competing commit became
		// visible, it may report its own transport failure. The successful
		// worker must nevertheless complete the durable transition.
	}
	final, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.ResultToken != "committed-after-unknown" ||
		!final.CommitDecisionRecorded {
		t.Fatalf("final recovery resolution = %+v", final)
	}
}
