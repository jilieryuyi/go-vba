package interpreter

import (
	"context"
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostArgumentTransactionCommitClassifiesTerminalOutcome(t *testing.T) {
	definitiveFailure := errors.New("adapter rejected commit")
	unknownFailure := errors.New("transport lost after dispatch")
	tests := []struct {
		name          string
		configure     func(*atomicHostTransactionCoordinator)
		wantState     hostArgumentTransactionState
		wantUnknown   bool
		wantErr       bool
	}{
		{
			name: "committed",
			wantState: hostArgumentTransactionCommitted,
		},
		{
			name: "definitive failure",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.commitErr = definitiveFailure
			},
			wantState: hostArgumentTransactionCommitFailed,
			wantErr: true,
		},
		{
			name: "unknown outcome",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.commitErr = errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, unknownFailure)
			},
			wantState: hostArgumentTransactionCommitOutcomeUnknown,
			wantUnknown: true,
			wantErr: true,
		},
		{
			name: "panic",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.panicCommit = true
			},
			wantState: hostArgumentTransactionCommitOutcomeUnknown,
			wantUnknown: true,
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &atomicHostTransactionCoordinator{}
			if test.configure != nil {
				test.configure(coordinator)
			}
			scope := &hostArgumentTransactionScope{
				ctx: context.Background(),
				transaction: &atomicHostTransaction{owner: coordinator},
				state: hostArgumentTransactionActive,
			}

			err := scope.commit()
			if (err != nil) != test.wantErr {
				t.Fatalf("Commit error = %v, wantErr %t", err, test.wantErr)
			}
			if scope.state != test.wantState {
				t.Fatalf("state after Commit = %d, want %d", scope.state, test.wantState)
			}
			if test.wantUnknown && !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
				t.Fatalf("Commit error = %v, want ErrHostArgumentCommitOutcomeUnknown", err)
			}
			if coordinator.commitCalls != 1 {
				t.Fatalf("adapter Commit calls = %d, want exactly one", coordinator.commitCalls)
			}
			if coordinator.rollbackCalls != 0 {
				t.Fatalf("adapter Rollback calls = %d, want zero after Commit attempt", coordinator.rollbackCalls)
			}
		})
	}
}


func TestHostArgumentTransactionDefinitiveCommitFailureClosesWithoutRollback(t *testing.T) {
	commitFailure := errors.New("adapter rejected publication before mutation")
	coordinator := &atomicHostTransactionCoordinator{commitErr: commitFailure}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, commitFailure) {
		t.Fatalf("Commit error = %v, want original definitive failure", commitErr)
	}
	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || outcome.CommitOutcomeUnknown {
		t.Fatalf("Commit outcome = %#v, want definite terminal failure", outcome)
	}
	if !errors.Is(outcome.CommitError, commitFailure) || !errors.Is(err, commitFailure) {
		t.Fatalf("original Commit failure not preserved: outcome=%v aggregate=%v", outcome.CommitError, err)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil {
		t.Fatalf("Rollback must not follow any Commit attempt: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("Close outcome = %#v, want one successful resource release", outcome)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


// A successful publication followed by a failed resource Close must retain
// only the Close obligation. Retrying cleanup through EvaluationContext must
// never repeat Commit or attempt Rollback.
func TestCommittedTransactionCloseRetryIsRetainedByEvaluationContext(t *testing.T) {
	firstCloseFailure := errors.New("committed transaction Close temporarily failed")
	coordinator := &atomicHostTransactionCoordinator{
		closeErrs: []error{firstCloseFailure, nil},
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state:       hostArgumentTransactionActive,
	}

	if err := scope.commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := scope.finish(nil); !errors.Is(err, firstCloseFailure) {
		t.Fatalf("finish error = %v, want initial Close failure", err)
	}

	cleanup := scope.retryCloseAfterFailure()
	if cleanup == nil {
		t.Fatal("failed Close did not produce a retryable cleanup callback")
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RetainHostArgumentTransactionCleanup(cleanup); err != nil {
		t.Fatalf("retain committed transaction cleanup: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 1 {
		t.Fatalf("pending transaction cleanup tokens = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("EvaluationContext Close retry: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 0 {
		t.Fatalf("pending transaction cleanup tokens after retry = %d, want 0", got)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !ctx.closed {
		t.Fatal("EvaluationContext did not finish Close after transaction cleanup")
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("scope Close outcome after retained retry = succeeded:%v err:%v, want true/nil",
			scope.closeSucceeded, scope.closeErr)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("completed cleanup callback must be idempotent: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("idempotent cleanup callback repeated Host Close: calls=%d, want 2", coordinator.closeCalls)
	}
}


func TestCommittedTransactionCloseRetryTracksLatestFailureUntilSuccess(t *testing.T) {
	firstCloseFailure := errors.New("initial Close failure")
	secondCloseFailure := errors.New("first retry Close failure")
	coordinator := &atomicHostTransactionCoordinator{
		closeErrs: []error{firstCloseFailure, secondCloseFailure, nil},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}
	if err := scope.commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := scope.finish(nil); !errors.Is(err, firstCloseFailure) {
		t.Fatalf("finish error = %v, want initial Close failure", err)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected retry callback")
	}
	if err := retry(); !errors.Is(err, secondCloseFailure) {
		t.Fatalf("first retry error = %v, want second Close failure", err)
	}
	if scope.closeSucceeded || !errors.Is(scope.closeErr, secondCloseFailure) {
		t.Fatalf("scope after failed retry = succeeded:%v err:%v, want false/second failure",
			scope.closeSucceeded, scope.closeErr)
	}
	if err := retry(); err != nil {
		t.Fatalf("second retry should succeed: %v", err)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("scope after successful retry = succeeded:%v err:%v, want true/nil",
			scope.closeSucceeded, scope.closeErr)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed retry callback should be idempotent: %v", err)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 3 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/3",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

// Cancellation observed before Commit is a safe pre-commit abort: Rollback
// must run with a cancellation-independent context, and publication must not
// be attempted.
func TestHostArgumentTransactionCancellationBeforeCommitRollsBack(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	coordinator := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		ctx: ctx,
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, context.Canceled) {
		t.Fatalf("Commit error = %v, want context.Canceled", commitErr)
	}
	if scope.commitAttempted || coordinator.commitCalls != 0 {
		t.Fatalf("Commit attempted after preflight cancellation: attempted=%v calls=%d",
			scope.commitAttempted, coordinator.commitCalls)
	}

	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRolledBack ||
		outcome.CommitAttempted || outcome.CommitSucceeded ||
		!outcome.RollbackAttempted || !outcome.RollbackSucceeded {
		t.Fatalf("transaction outcome = %#v, want successful rollback before Commit", outcome)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("aggregate error = %v, want to preserve cancellation", err)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.rollbackContextErr != nil {
		t.Fatalf("Rollback context error = %v, want uncanceled cleanup context", coordinator.rollbackContextErr)
	}
}
