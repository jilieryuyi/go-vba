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
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown || !outcome.CommitAttempted ||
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
	if outcome.State != HostArgumentTransactionStateRollbackFailed || outcome.CommitAttempted {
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
	if outcome.State != HostArgumentTransactionStateRolledBack || !outcome.RollbackAttempted || !outcome.RollbackSucceeded {
		t.Fatalf("Rollback outcome = %#v; want successful rollback", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(err, primary) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error = %v; want primary and Close failures", err)
	}
}

func TestHostArgumentTransactionErrorReportsPartialBeginAndCloseFailure(t *testing.T) {
	beginFailure := errors.New("adapter Begin partially allocated resources")
	closeFailure := errors.New("partial transaction Close failed")
	coordinator := &atomicHostTransactionCoordinator{closeErr: closeFailure}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionBeginFailed,
	}

	err := scope.finish(beginFailure)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateBeginFailed {
		t.Fatalf("state = %q, want %q", outcome.State, HostArgumentTransactionStateBeginFailed)
	}
	if outcome.CommitAttempted || outcome.RollbackAttempted || outcome.RollbackSucceeded {
		t.Fatalf("partial Begin must not Commit or Rollback: %#v", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("partial Begin Close outcome = %#v; want failed Close", outcome)
	}
	if !errors.Is(outcome.PrimaryError, beginFailure) || !errors.Is(err, beginFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error lost Begin or Close failure: %v", err)
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter calls Commit/Rollback/Close = %d/%d/%d, want 0/0/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionErrorPreservesRollbackAndClosePanicCauses(t *testing.T) {
	primary := errors.New("VBA execution failed")
	rollbackFailure := errors.New("adapter rollback failed")
	closePanic := errors.New("adapter Close panicked")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		panicCloseCause: closePanic,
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
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v, want retained rollback failure", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closePanic) {
		t.Fatalf("Close outcome = %#v, want retained Close panic", outcome)
	}
	for _, cause := range []error{primary, rollbackFailure, closePanic} {
		if !errors.Is(err, cause) {
			t.Fatalf("aggregate error %v does not preserve cause %v", err, cause)
		}
	}
	if coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 ||
		coordinator.commitCalls != 0 {
		t.Fatalf("transaction lifecycle Commit/Rollback/Close = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionCommitPanicPropagatesUnknownOutcomeWithoutRollback(t *testing.T) {
	commitCause := errors.New("adapter panicked after commit dispatch")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionCommitPanicOutcome",
		"value = value + 1",
	)
	coordinator.beforeCommit = func() {
		// Simulate an adapter whose publication point has already been crossed
		// before its transport/callback panics back into the interpreter.
		coordinator.values["cell-A1"] = runtime.Long(11)
		panic(commitCause)
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionCommitPanicOutcome",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after adapter Commit panic")
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want attempted unknown Commit", outcome)
	}
	if !errors.Is(outcome.CommitError, commitCause) || !errors.Is(err, commitCause) {
		t.Fatalf("Commit panic cause was not preserved: outcome=%v aggregate=%v", outcome.CommitError, err)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil {
		t.Fatalf("Rollback must not run after a panicking Commit: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("Close outcome = %#v, want successful Close", outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11 to prove Commit may have published before panic", got)
	}
}


func TestHostTransactionStagePanicRollsBackAndPreservesCauseEndToEnd(t *testing.T) {
	stageCause := errors.New("adapter panicked while staging Host write")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionStagePanic",
		"value = value + 1",
	)
	coordinator.panicStageCause = stageCause

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionStagePanic",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after adapter Stage panic")
	}
	if !errors.Is(err, stageCause) {
		t.Fatalf("invocation error %v does not preserve Stage panic cause", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10 after rollback", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionRollbackAndClosePanicsAggregateAtPublicBoundary(t *testing.T) {
	rollbackCause := errors.New("adapter rollback panicked")
	closeCause := errors.New("adapter close panicked")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionRollbackClosePanics",
		"value = value + 1\nmissingInCallee = 42",
	)
	coordinator.panicRollbackCause = rollbackCause
	coordinator.panicCloseCause = closeCause

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionRollbackClosePanics",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after procedure and cleanup panics")
	}
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("aggregate error %v does not preserve primary VBA error", err)
	}
	if !errors.Is(err, rollbackCause) || !errors.Is(err, closeCause) {
		t.Fatalf("aggregate error %v does not preserve Rollback/Close panic causes", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackCause) {
		t.Fatalf("Rollback outcome = %#v, want failed rollback with original panic", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeCause) {
		t.Fatalf("Close outcome = %#v, want failed Close with original panic", outcome)
	}
	if outcome.CommitAttempted {
		t.Fatalf("Commit must not run after unhandled VBA error: %#v", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestClosePanicRetryPreservesUnknownCommitOutcome(t *testing.T) {
	commitCause := errors.New("transport lost after commit dispatch")
	closePanicCause := errors.New("Close panicked while releasing adapter resources")
	coordinator := &atomicHostTransactionCoordinator{
		commitErr: errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, commitCause),
		panicCloseCause: closePanicCause,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	commitErr := scope.commit()
	if !errors.Is(commitErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown outcome", commitErr)
	}
	err := scope.finish(commitErr)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", err)
	}
	before := transactionErr.Outcome
	if before.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!before.CommitAttempted || before.CommitSucceeded || !before.CommitOutcomeUnknown {
		t.Fatalf("initial transaction outcome = %#v, want commit-outcome-unknown", before)
	}
	if !before.CloseAttempted || before.CloseSucceeded ||
		!errors.Is(before.CloseError, closePanicCause) {
		t.Fatalf("initial Close outcome = %#v, want retained Close panic", before)
	}
	if !errors.Is(err, commitCause) || !errors.Is(err, closePanicCause) {
		t.Fatalf("aggregate error lost Commit or Close cause: %v", err)
	}

	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected Close retry after panic")
	}
	coordinator.panicCloseCause = nil
	if err := retry(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed Close retry should be idempotent: %v", err)
	}
	if scope.state != hostArgumentTransactionCommitOutcomeUnknown ||
		!scope.commitOutcomeUnknown || scope.commitSucceeded ||
		!errors.Is(scope.commitErr, commitCause) {
		t.Fatalf("Close retry changed Commit outcome: state=%d unknown=%v succeeded=%v err=%v",
			scope.state, scope.commitOutcomeUnknown, scope.commitSucceeded, scope.commitErr)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestClosePanicRetryPreservesSuccessfulCommitOutcome(t *testing.T) {
	closePanicCause := errors.New("Close panicked after successful Commit")
	coordinator := &atomicHostTransactionCoordinator{
		panicCloseCause: closePanicCause,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state: hostArgumentTransactionActive,
	}

	if err := scope.commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if scope.state != hostArgumentTransactionCommitted || !scope.commitSucceeded ||
		scope.commitOutcomeUnknown || scope.commitErr != nil {
		t.Fatalf("Commit state before Close = state:%d succeeded:%t unknown:%t err:%v; want committed",
			scope.state, scope.commitSucceeded, scope.commitOutcomeUnknown, scope.commitErr)
	}

	err := scope.finish(nil)
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	before := transactionErr.Outcome
	if before.State != HostArgumentTransactionStateCommitted ||
		!before.CommitAttempted || !before.CommitSucceeded || before.CommitOutcomeUnknown {
		t.Fatalf("initial transaction outcome = %#v, want successful Commit", before)
	}
	if !before.CloseAttempted || before.CloseSucceeded ||
		!errors.Is(before.CloseError, closePanicCause) {
		t.Fatalf("initial Close outcome = %#v, want retained Close panic", before)
	}
	if before.RollbackAttempted || before.RollbackSucceeded || before.RollbackError != nil {
		t.Fatalf("Rollback must not run after successful Commit: %#v", before)
	}
	if !errors.Is(err, closePanicCause) {
		t.Fatalf("aggregate error lost Close panic cause: %v", err)
	}

	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("expected Close retry after panic")
	}
	coordinator.panicCloseCause = nil
	if err := retry(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("completed Close retry should be idempotent: %v", err)
	}
	if scope.state != hostArgumentTransactionCommitted || !scope.commitSucceeded ||
		scope.commitOutcomeUnknown || scope.commitErr != nil {
		t.Fatalf("Close retry changed successful Commit outcome: state=%d succeeded=%t unknown=%t err=%v",
			scope.state, scope.commitSucceeded, scope.commitOutcomeUnknown, scope.commitErr)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 2 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/2",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}
