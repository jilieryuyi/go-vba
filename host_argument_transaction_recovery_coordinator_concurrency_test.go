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
