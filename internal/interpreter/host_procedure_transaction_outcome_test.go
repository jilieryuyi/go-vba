package interpreter

import (
	"context"
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestHostArgumentTransactionErrorExposesUnknownCommitAndSuccessfulClose(t *testing.T) {
	commitCause := errors.New("transport lost after commit dispatch")
	coordinator := &atomicHostTransactionCoordinator{
		commitErr: errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, commitCause),
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown-outcome sentinel", commitErr)
	}
	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != "commit-outcome-unknown" || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown {
		t.Fatalf("Commit outcome = %#v; want attempted, unknown, not successful", outcome)
	}
	if !errors.Is(outcome.CommitError, commitCause) || !errors.Is(err, commitCause) {
		t.Fatalf("Commit cause was not preserved: outcome=%v aggregate=%v", outcome.CommitError, err)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil {
		t.Fatalf("Rollback must not be attempted after Commit: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("Close outcome = %#v; want one successful Close", outcome)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter calls Commit/Rollback/Close = %d/%d/%d, want 1/0/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionErrorAggregatesPrimaryRollbackAndCloseFailures(t *testing.T) {
	primary := errors.New("procedure execution failed")
	rollbackFailure := errors.New("adapter rollback failed")
	closeFailure := errors.New("adapter close failed")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(primary)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != "rollback-failed" || outcome.CommitAttempted {
		t.Fatalf("terminal outcome = %#v; want rollback-failed before Commit", outcome)
	}
	if !outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v; want failed rollback", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(outcome.PrimaryError, primary) ||
		!errors.Is(err, primary) ||
		!errors.Is(err, rollbackFailure) ||
		!errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error lost a cause: %v", err)
	}
	if coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 || coordinator.commitCalls != 0 {
		t.Fatalf("adapter calls Commit/Rollback/Close = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionErrorReportsSuccessfulRollbackAndFailedClose(t *testing.T) {
	primary := errors.New("staging failed")
	closeFailure := errors.New("resource release failed")
	coordinator := &atomicHostTransactionCoordinator{closeErr: closeFailure}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(primary)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != "rolled-back" || !outcome.RollbackAttempted || !outcome.RollbackSucceeded {
		t.Fatalf("Rollback outcome = %#v; want successful rollback", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(err, primary) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error = %v; want primary and Close failures", err)
	}
}
