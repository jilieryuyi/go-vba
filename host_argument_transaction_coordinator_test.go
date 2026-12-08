package govba

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func newCoordinatorTestRequest(t *testing.T, operationID string) HostArgumentTransactionOperationRequest {
	t.Helper()
	id, err := NewHostArgumentTransactionOperationID(operationID)
	if err != nil {
		t.Fatal(err)
	}
	location, err := NewHostArgumentLocation("sheet1!A1", "coordinator-test-cell")
	if err != nil {
		t.Fatal(err)
	}
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "test-adapter",
		DomainIdentity:      "coordinator-test-workbook",
		OperationKind:       "invoke",
		Locations:           []HostArgumentLocation{location},
		Metadata:            []byte("module=Module1;procedure=Increment"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func TestOperationCoordinatorDuplicateBeginDoesNotExecuteOrPublishTwice(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-concurrent-operation")

	const callers = 16
	start := make(chan struct{})
	stageEntered := make(chan struct{}, 1)
	releaseStage := make(chan struct{})
	type callResult struct {
		resolution HostArgumentTransactionResolution
		err        error
	}
	results := make(chan callResult, callers)
	var stageCalls atomic.Int32
	var publishCalls atomic.Int32
	var ready sync.WaitGroup
	var workers sync.WaitGroup
	ready.Add(callers)
	workers.Add(callers)

	for i := 0; i < callers; i++ {
		go func() {
			defer workers.Done()
			ready.Done()
			<-start
			resolution, executeErr := coordinator.Execute(context.Background(),
				request,
				func(context.Context) (HostArgumentTransactionPublishFunc, error) {
					stageCalls.Add(1)
					stageEntered <- struct{}{}
					<-releaseStage
					return func(context.Context) (string, error) {
						publishCalls.Add(1)
						return "coordinator-result-token", nil
					}, nil
				})
			results <- callResult{resolution: resolution, err: executeErr}
		}()
	}
	ready.Wait()
	close(start)
	<-stageEntered

	// While the winning call is staging, all other callers must observe the
	// durable reservation and return without invoking their Stage callbacks.
	for i := 0; i < callers-1; i++ {
		select {
		case result := <-results:
			if !errors.Is(result.err, ErrHostArgumentTransactionOperationAlreadyReserved) {
				t.Fatalf("duplicate Execute error = %v, want already reserved", result.err)
			}
		case <-stageEntered:
			t.Fatal("more than one caller entered Stage")
		}
	}
	close(releaseStage)
	workers.Wait()

	var committed HostArgumentTransactionResolution
	for i := 0; i < 1; i++ {
		result := <-results
		if result.err != nil {
			t.Fatalf("winning Execute error = %v", result.err)
		}
		committed = result.resolution
	}
	if stageCalls.Load() != 1 {
		t.Fatalf("Stage calls = %d, want 1", stageCalls.Load())
	}
	if publishCalls.Load() != 1 {
		t.Fatalf("Publish calls = %d, want 1", publishCalls.Load())
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.ResultToken != "coordinator-result-token" ||
		!committed.CommitDecisionRecorded {
		t.Fatalf("committed resolution = %+v", committed)
	}
}

func TestOperationCoordinatorStageFailureBecomesUnknownAndCannotRetry(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-stage-failure")
	stageCalls := 0
	stageFailure := errors.New("VBA execution interrupted")
	resolution, err := coordinator.Execute(context.Background(),
		request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return nil, stageFailure
		})
	if !errors.Is(err, stageFailure) {
		t.Fatalf("Execute error = %v, want stage failure", err)
	}
	if resolution.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("resolution = %+v, want Unknown", resolution)
	}

	_, retryErr := coordinator.Execute(context.Background(),
		request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return func(context.Context) (string, error) { return "unexpected", nil }, nil
		})
	if !errors.Is(retryErr, ErrHostArgumentTransactionOperationAlreadyReserved) {
		t.Fatalf("retry error = %v, want already reserved", retryErr)
	}
	if stageCalls != 1 {
		t.Fatalf("Stage calls after retry = %d, want 1", stageCalls)
	}
}

func TestOperationCoordinatorPublishesOnlyAfterCommitDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-publish-order")
	resolution, err := coordinator.Execute(context.Background(),
		request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			prepared, getErr := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
			if getErr != nil {
				return nil, getErr
			}
			if prepared.State != HostArgumentTransactionResolutionPrepared {
				t.Fatalf("state during Stage = %q, want Prepared", prepared.State)
			}
			return func(context.Context) (string, error) {
				decided, getErr := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
				if getErr != nil {
					return "", getErr
				}
				if decided.State != HostArgumentTransactionResolutionCommitDecided || !decided.CommitDecisionRecorded {
					t.Fatalf("state during Publish = %+v, want CommitDecided", decided)
				}
				return "ordered-result-token", nil
			}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if resolution.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("resolution = %+v, want Committed", resolution)
	}
}

func TestOperationCoordinatorPublishFailurePreservesCommitDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-publish-failure")
	publishFailure := errors.New("Host publication outcome is uncertain")
	resolution, err := coordinator.Execute(context.Background(), request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			return func(context.Context) (string, error) {
				return "", publishFailure
			}, nil
		})
	if !errors.Is(err, publishFailure) {
		t.Fatalf("Execute error = %v, want publication failure", err)
	}
	if resolution.State != HostArgumentTransactionResolutionUnknown || !resolution.CommitDecisionRecorded {
		t.Fatalf("resolution = %+v, want Unknown with irreversible commit decision", resolution)
	}

	stageCalls := 0
	_, retryErr := coordinator.Execute(context.Background(), request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return func(context.Context) (string, error) { return "must-not-publish", nil }, nil
		})
	if !errors.Is(retryErr, ErrHostArgumentTransactionOperationAlreadyReserved) {
		t.Fatalf("retry error = %v, want already reserved", retryErr)
	}
	if stageCalls != 0 {
		t.Fatalf("retry Stage calls = %d, want 0", stageCalls)
	}
}


func TestOperationCoordinatorDoesNotReexecuteCommittedWALOperationAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "coordinator-operations.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-wal-reopen")
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	stageCalls := 0
	publishCalls := 0
	committed, err := coordinator.Execute(context.Background(), request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return func(context.Context) (string, error) {
				publishCalls++
				return "durable-coordinator-result", nil
			}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("first execution = %+v, want Committed", committed)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	registry, err = OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	coordinator, err = NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := coordinator.Execute(context.Background(), request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return func(context.Context) (string, error) {
				publishCalls++
				return "incorrect-second-result", nil
			}, nil
		})
	if !errors.Is(err, ErrHostArgumentTransactionOperationAlreadyReserved) {
		t.Fatalf("reopened duplicate Execute error = %v, want already reserved", err)
	}
	if duplicate != committed {
		t.Fatalf("reopened duplicate resolution = %+v, want original %+v", duplicate, committed)
	}
	if stageCalls != 1 || publishCalls != 1 {
		t.Fatalf("calls after reopen: Stage=%d Publish=%d, want 1 each", stageCalls, publishCalls)
	}
}


func TestOperationCoordinatorStagePanicBecomesUnknown(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-stage-panic")
	resolution, err := coordinator.Execute(context.Background(), request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			panic("stage panic")
		})
	if err == nil {
		t.Fatal("Execute error = nil, want recovered stage panic")
	}
	if resolution.State != HostArgumentTransactionResolutionUnknown || resolution.CommitDecisionRecorded {
		t.Fatalf("resolution = %+v, want pre-decision Unknown", resolution)
	}
}

func TestOperationCoordinatorPublishPanicPreservesCommitDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "coordinator-publish-panic")
	resolution, err := coordinator.Execute(context.Background(), request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			return func(context.Context) (string, error) {
				panic("publish panic")
			}, nil
		})
	if err == nil {
		t.Fatal("Execute error = nil, want recovered publication panic")
	}
	if resolution.State != HostArgumentTransactionResolutionUnknown || !resolution.CommitDecisionRecorded {
		t.Fatalf("resolution = %+v, want post-decision Unknown", resolution)
	}
}
