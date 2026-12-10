package govba

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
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

	waitForRecoveryState(t, registry, request, HostArgumentTransactionResolutionCommitted, true)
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
		worker string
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
		outcomes <- outcome{worker: "failed", resolution: resolution, err: err}
	}()
	<-failEntered
	go func() {
		resolution, err := successCoordinator.RecoverCommitDecision(context.Background(), request,
			func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
				close(successEntered)
				<-releaseSuccess
				return "committed-after-unknown", nil
			})
		outcomes <- outcome{worker: "successful", resolution: resolution, err: err}
	}()
	<-successEntered

	close(releaseFail)
	waitForRecoveryState(t, registry, request, HostArgumentTransactionResolutionUnknown, true)
	close(releaseSuccess)

	for i := 0; i < 2; i++ {
		result := <-outcomes
		switch result.worker {
		case "failed":
			// Depending on scheduling, the failed worker may re-read Unknown
			// before the successful worker commits, or observe the final
			// Committed record and converge successfully.
			if result.err == nil {
				if result.resolution.State != HostArgumentTransactionResolutionCommitted ||
					result.resolution.ResultToken != "committed-after-unknown" {
					t.Fatalf("failed worker nil-error result = %+v", result.resolution)
				}
			} else if result.resolution.State != HostArgumentTransactionResolutionUnknown {
				t.Fatalf("failed worker error result = (%+v, %v), want Unknown plus publisher error", result.resolution, result.err)
			}
		case "successful":
			if result.err != nil || result.resolution.State != HostArgumentTransactionResolutionCommitted {
				t.Fatalf("successful worker result = (%+v, %v), want Committed without error", result.resolution, result.err)
			}
		default:
			t.Fatalf("unknown worker label %q", result.worker)
		}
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


func waitForRecoveryState(
	t *testing.T,
	registry HostArgumentTransactionOperationRegistry,
	request HostArgumentTransactionOperationRequest,
	state HostArgumentTransactionResolutionState,
	commitDecisionRecorded bool,
) HostArgumentTransactionResolution {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		current, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
		if err != nil {
			t.Fatal(err)
		}
		if current.State == state && current.CommitDecisionRecorded == commitDecisionRecorded {
			return current
		}
		select {
		case <-deadline.C:
			t.Fatalf("timed out waiting for state %q (decision=%v); last state=%+v", state, commitDecisionRecorded, current)
		case <-ticker.C:
		}
	}
}


func TestRecoveryCoordinatorConcurrentPublicationConvergesAcrossWALHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recovery-race.wal")
	first, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := first.Close(); err != nil {
			t.Errorf("close first WAL registry: %v", err)
		}
	}()
	second, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := second.Close(); err != nil {
			t.Errorf("close second WAL registry: %v", err)
		}
	}()

	request := newCoordinatorTestRequest(t, "recover-concurrent-wal-handles")
	if _, created, err := request.Reserve(first); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	if _, err := first.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	publisher := func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
		entered <- struct{}{}
		<-release
		return "wal-idempotent-result", nil
	}
	type outcome struct {
		resolution HostArgumentTransactionResolution
		err error
	}
	outcomes := make(chan outcome, 2)
	firstRecovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRecovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(second)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		resolution, err := firstRecovery.RecoverCommitDecision(context.Background(), request, publisher)
		outcomes <- outcome{resolution: resolution, err: err}
	}()
	go func() {
		resolution, err := secondRecovery.RecoverCommitDecision(context.Background(), request, publisher)
		outcomes <- outcome{resolution: resolution, err: err}
	}()
	<-entered
	<-entered
	close(release)

	for i := 0; i < 2; i++ {
		result := <-outcomes
		if result.err != nil {
			t.Fatalf("WAL recovery returned error: %v", result.err)
		}
		if result.resolution.State != HostArgumentTransactionResolutionCommitted ||
			result.resolution.ResultToken != "wal-idempotent-result" ||
			!result.resolution.CommitDecisionRecorded {
			t.Fatalf("WAL recovery result = %+v", result.resolution)
		}
	}
	final, err := second.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.ResultToken != "wal-idempotent-result" {
		t.Fatalf("final WAL resolution = %+v", final)
	}
}


// A recovery publisher must be idempotent for one OperationID. If two workers
// nevertheless report different durable result tokens, the registry must not
// silently converge them: one result wins and the other worker sees a conflict.
func TestRecoveryCoordinatorRejectsConflictingConcurrentPublicationTokens(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	request := newCoordinatorTestRequest(t, "recover-conflicting-publication-tokens")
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
	tokens := []string{"result-token-A", "result-token-B"}
	type outcome struct {
		token string
		resolution HostArgumentTransactionResolution
		err error
	}
	outcomes := make(chan outcome, workers)
	var done sync.WaitGroup
	done.Add(workers)
	for _, token := range tokens {
		token := token
		go func() {
			defer done.Done()
			coordinator, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
			if err != nil {
				outcomes <- outcome{token: token, err: err}
				return
			}
			resolution, err := coordinator.RecoverCommitDecision(context.Background(), request,
				func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
					entered <- struct{}{}
					<-release
					return token, nil
				})
			outcomes <- outcome{token: token, resolution: resolution, err: err}
		}()
	}
	for i := 0; i < workers; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("recovery publishers did not both reach the publication barrier")
		}
	}
	close(release)
	done.Wait()
	close(outcomes)

	var committedToken string
	successes, conflicts := 0, 0
	for result := range outcomes {
		if result.err == nil {
			successes++
			if result.resolution.State != HostArgumentTransactionResolutionCommitted ||
				result.resolution.ResultToken != result.token {
				t.Fatalf("successful worker token=%q resolution=%+v", result.token, result.resolution)
			}
			committedToken = result.token
			continue
		}
		if !errors.Is(result.err, ErrHostArgumentTransactionStateConflict) {
			t.Fatalf("worker token=%q error=%v, want state conflict", result.token, result.err)
		}
		conflicts++
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent outcomes: successes=%d conflicts=%d, want one each", successes, conflicts)
	}

	final, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.ResultToken != committedToken ||
		!final.CommitDecisionRecorded {
		t.Fatalf("final resolution=%+v, winning token=%q", final, committedToken)
	}
}
