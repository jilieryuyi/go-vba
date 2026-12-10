package interpreter

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostArgumentTransactionRollbackFailureHasDistinctTerminalState(t *testing.T) {
	adapterFailure := errors.New("adapter rollback failed")
	tests := []struct {
		name      string
		configure func(*atomicHostTransactionCoordinator)
		wantError string
	}{
		{
			name: "returned error",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.rollbackErr = adapterFailure
			},
			wantError: "adapter rollback failed",
		},
		{
			name: "panic",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.panicRollback = true
			},
			wantError: "Rollback panicked",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &atomicHostTransactionCoordinator{}
			test.configure(coordinator)
			scope := &hostArgumentTransactionScope{
				ctx:         context.Background(),
				transaction: &atomicHostTransaction{owner: coordinator},
				state:       hostArgumentTransactionActive,
			}

			err := scope.rollback()
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("Rollback error = %v, want diagnostic containing %q", err, test.wantError)
			}
			if scope.state != hostArgumentTransactionRollbackFailed {
				t.Fatalf("state after failed Rollback = %d, want rollback-failed state %d",
					scope.state, hostArgumentTransactionRollbackFailed)
			}

			// A failed terminal operation must not be retried implicitly.
			secondErr := scope.rollback()
			if secondErr != nil {
				t.Fatalf("second Rollback should be a no-op, got %v", secondErr)
			}
			if coordinator.rollbackCalls != 1 {
				t.Fatalf("adapter Rollback calls = %d, want exactly one", coordinator.rollbackCalls)
			}
		})
	}
}

func TestHostArgumentTransactionSuccessfulRollbackUsesRolledBackState(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state:       hostArgumentTransactionActive,
	}

	if err := scope.rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if scope.state != hostArgumentTransactionRolledBack {
		t.Fatalf("state after successful Rollback = %d, want rolled-back state %d",
			scope.state, hostArgumentTransactionRolledBack)
	}
	if coordinator.rollbackCalls != 1 {
		t.Fatalf("adapter Rollback calls = %d, want 1", coordinator.rollbackCalls)
	}
}


func TestHostArgumentTransactionRollbackFailureRetainsUnknownPrivateStagingState(t *testing.T) {
	rollbackFailure := errors.New("adapter could not discard private staging state")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(11)},
		stagedArrays: map[string]runtime.Variant{"array-A1": runtime.Empty()},
		stagedArrayMetadata: map[string]runtime.ArrayArgumentMetadata{
			"array-A1": {ElementDefault: runtime.Long(0)},
		},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(errors.New("procedure execution failed"))
	if !errors.Is(err, rollbackFailure) {
		t.Fatalf("finish error = %v, want Rollback failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!transactionErr.Outcome.RollbackAttempted || transactionErr.Outcome.RollbackSucceeded ||
		!errors.Is(transactionErr.Outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v; want explicit failed/unknown rollback", transactionErr.Outcome)
	}
	if len(tx.staged) != 1 || len(tx.stagedArrays) != 1 || len(tx.stagedArrayMetadata) != 1 {
		t.Fatalf("adapter private staged state after failed Rollback = scalar:%d array:%d metadata:%d; want retained state",
			len(tx.staged), len(tx.stagedArrays), len(tx.stagedArrayMetadata))
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestCloseRetryDoesNotChangeFailedRollbackOutcomeOrRepeatTerminalOperation(t *testing.T) {
	rollbackFailure := errors.New("rollback could not discard staging")
	firstCloseFailure := errors.New("first Close failed")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
		closeErrs: []error{firstCloseFailure, nil},
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(99)},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(errors.New("execution aborted"))
	if !errors.Is(err, rollbackFailure) || !errors.Is(err, firstCloseFailure) {
		t.Fatalf("finish error = %v; want Rollback and initial Close failures", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	before := transactionErr.Outcome
	if before.State != HostArgumentTransactionStateRollbackFailed ||
		!before.RollbackAttempted || before.RollbackSucceeded ||
		!before.CloseAttempted || before.CloseSucceeded ||
		!errors.Is(before.CloseError, firstCloseFailure) {
		t.Fatalf("initial outcome = %#v; want rollback-failed with pending Close", before)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected retry callback after failed Close")
	}
	if err := retry(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed Close retry must be idempotent: %v", err)
	}
	if scope.state != hostArgumentTransactionRollbackFailed ||
		!errors.Is(scope.rollbackErr, rollbackFailure) {
		t.Fatalf("Close retry changed Rollback outcome: state=%d rollbackErr=%v", scope.state, scope.rollbackErr)
	}
	if !errors.Is(transactionErr.Outcome.CloseError, firstCloseFailure) ||
		transactionErr.Outcome.CloseSucceeded {
		t.Fatalf("published transaction outcome changed after resource retry: %#v", transactionErr.Outcome)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(tx.staged) != 1 {
		t.Fatalf("Close retry altered unresolved adapter staging: %d entries, want 1", len(tx.staged))
	}
}


// Rollback failure is a terminal transaction outcome, but a failed Close is
// still a separately retryable resource obligation owned by EvaluationContext.
func TestRollbackAndCloseFailuresAreRetainedByEvaluationContext(t *testing.T) {
	rollbackFailure := errors.New("rollback could not discard private staging")
	firstCloseFailure := errors.New("transaction Close temporarily unavailable")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
		closeErrs: []error{firstCloseFailure, nil},
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(42)},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}
	primaryFailure := errors.New("procedure execution aborted")
	finishErr := scope.finish(primaryFailure)
	if !errors.Is(finishErr, rollbackFailure) || !errors.Is(finishErr, firstCloseFailure) ||
		!errors.Is(finishErr, primaryFailure) {
		t.Fatalf("finish error = %v; want primary, Rollback, and Close failures", finishErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(finishErr, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", finishErr)
	}
	initial := transactionErr.Outcome
	if initial.State != HostArgumentTransactionStateRollbackFailed ||
		!errors.Is(initial.RollbackError, rollbackFailure) ||
		initial.RollbackSucceeded || !initial.CloseAttempted || initial.CloseSucceeded {
		t.Fatalf("initial transaction outcome = %#v, want failed Rollback and pending Close", initial)
	}
	if len(tx.staged) != 1 {
		t.Fatalf("failed Rollback unexpectedly discarded private staging: %d entries", len(tx.staged))
	}

	cleanup := scope.retryCloseAfterFailure()
	if cleanup == nil {
		t.Fatal("failed Close did not produce retry callback")
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RetainHostArgumentTransactionCleanup(cleanup); err != nil {
		t.Fatalf("retain transaction cleanup: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 1 {
		t.Fatalf("pending transaction cleanup tokens = %d, want 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("EvaluationContext Close should retry only resource Close: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 0 {
		t.Fatalf("pending transaction cleanup tokens after retry = %d, want 0", got)
	}
	if !ctx.closed || !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final context/scope state = closed:%v closeSucceeded:%v closeErr:%v",
			ctx.closed, scope.closeSucceeded, scope.closeErr)
	}
	if scope.state != hostArgumentTransactionRollbackFailed ||
		!errors.Is(scope.rollbackErr, rollbackFailure) {
		t.Fatalf("Close retry changed terminal Rollback outcome: state=%d rollbackErr=%v",
			scope.state, scope.rollbackErr)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(tx.staged) != 1 {
		t.Fatalf("Close retry altered unresolved private staging: %d entries", len(tx.staged))
	}
	if err := cleanup(); err != nil {
		t.Fatalf("completed cleanup callback should be idempotent: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("completed cleanup callback repeated Close: calls=%d, want 2", coordinator.closeCalls)
	}
}


type concurrentTransactionClose struct {
	runtime.HostArgumentTransaction
	calls      atomic.Int32
	entered    chan struct{}
	release    chan struct{}
	panicFirst bool
}

func (tx *concurrentTransactionClose) Close() error {
	call := tx.calls.Add(1)
	switch call {
	case 1:
		if tx.panicFirst {
			panic(errors.New("initial Close panicked"))
		}
		return errors.New("initial Close failed")
	case 2:
		close(tx.entered)
		<-tx.release
		return nil
	default:
		return errors.New("duplicate Close attempt")
	}
}

func TestHostArgumentTransactionCloseRetrySerializesConcurrentCallbacks(t *testing.T) {
	tx := &concurrentTransactionClose{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: tx,
		state:       hostArgumentTransactionActive,
	}
	if err := scope.close(); err == nil {
		t.Fatal("initial Close should fail to create a retry obligation")
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed Close did not produce a retry callback")
	}

	results := make(chan error, 2)
	var started sync.WaitGroup
	started.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			started.Done()
			results <- retry()
		}()
	}
	started.Wait()
	<-tx.entered
	close(tx.release)

	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Errorf("concurrent Close retry = %v, want nil", err)
		}
	}
	if got := tx.calls.Load(); got != 2 {
		t.Fatalf("underlying Close calls = %d, want initial attempt plus exactly one retry", got)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final Close state: succeeded=%v err=%v", scope.closeSucceeded, scope.closeErr)
	}
}


func TestHostArgumentTransactionClosePanicCanBeRetriedExactlyOnce(t *testing.T) {
	tx := &concurrentTransactionClose{
		panicFirst: true,
		entered:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: tx,
		state:       hostArgumentTransactionActive,
	}
	firstErr := scope.close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "Host transaction Close panicked") {
		t.Fatalf("initial Close error = %v, want panic converted to cleanup error", firstErr)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("panic during Close did not retain a retry callback")
	}
	if err := retry(); err != nil {
		t.Fatalf("retry after Close panic: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed retry should be idempotent: %v", err)
	}
	if got := tx.calls.Load(); got != 2 {
		t.Fatalf("underlying Close calls = %d, want one panic and one successful retry", got)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final Close state: succeeded=%v err=%v", scope.closeSucceeded, scope.closeErr)
	}
}


func TestHostArgumentTransactionRetryCallbackAcquisitionWaitsForInFlightRetry(t *testing.T) {
	tx := &concurrentTransactionClose{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: tx,
		state:       hostArgumentTransactionActive,
	}
	if err := scope.close(); err == nil {
		t.Fatal("initial Close should fail")
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected retry callback")
	}

	retryResult := make(chan error, 1)
	go func() { retryResult <- retry() }()
	<-tx.entered

	acquired := make(chan func() error, 1)
	go func() { acquired <- scope.retryCloseAfterFailure() }()
	close(tx.release)

	if err := <-retryResult; err != nil {
		t.Fatalf("in-flight retry: %v", err)
	}
	if next := <-acquired; next != nil {
		t.Fatal("retry callback was reissued after the in-flight retry completed successfully")
	}
	if got := tx.calls.Load(); got != 2 {
		t.Fatalf("underlying Close calls = %d, want initial failure plus one retry", got)
	}
}
