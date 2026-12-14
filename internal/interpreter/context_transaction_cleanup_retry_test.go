package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Rejected-Begin transaction cleanup callbacks may enqueue additional work
// while Close is draining a detached batch. Failed older obligations must
// remain ahead of newly registered work on the next Close attempt.
func TestEvaluationContextCloseRetriesRejectedTransactionCleanupBeforeReentrantWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	primaryFailure := errors.New("partial Begin handle still busy")
	oldCalls := 0
	newCalls := 0
	registered := false

	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
		oldCalls++
		if !registered {
			registered = true
			ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
				newCalls++
				return nil
			}))
		}
		if oldCalls == 1 {
			return primaryFailure
		}
		return nil
	}))

	initialTokens := ctx.cleanupDependencies.PendingTokens()
	if len(initialTokens) != 1 || initialTokens[0].Owner != cleanupOwnerTransaction {
		t.Fatalf("initial transaction token snapshot = %#v, want one transaction token", initialTokens)
	}
	stableTokenID := initialTokens[0].ID

	err := ctx.Close()
	if !errors.Is(err, primaryFailure) {
		t.Fatalf("first Close error = %v, want original rejected-Begin cleanup failure", err)
	}
	if oldCalls != 1 || newCalls != 0 {
		t.Fatalf("first Close calls old/new = %d/%d, want 1/0", oldCalls, newCalls)
	}
	afterFailure := ctx.cleanupDependencies.PendingTokens()
	if len(afterFailure) != 2 || afterFailure[0].ID != stableTokenID || afterFailure[0].Owner != cleanupOwnerTransaction {
		t.Fatalf("failed retry changed original transaction token identity: before=%#v after=%#v", initialTokens, afterFailure)
	}
	if len(ctx.pendingTransactionCleanup) != 2 || ctx.closed || !ctx.closing {
		t.Fatalf("first Close state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if oldCalls != 2 || newCalls != 1 {
		t.Fatalf("retry calls old/new = %d/%d, want 2/1", oldCalls, newCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("final Close state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 0 {
		t.Fatalf("successful retries left %d transaction cleanup token(s) pending, want 0", got)
	}
}


func TestEvaluationContextPreservesTransactionCleanupErrorsAfterSuccessfulRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstFailure := errors.New("transaction adapter remained busy")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			return firstFailure
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, firstFailure) {
		t.Fatalf("first Close = %v, want original cleanup failure", err)
	}
	history := ctx.HostTransactionCleanupErrors()
	if len(history) != 1 || !errors.Is(history[0], firstFailure) {
		t.Fatalf("diagnostic history after failed attempt = %#v, want original failure", history)
	}

	// The accessor must not expose the context's backing slice.
	history[0] = errors.New("caller mutation")
	if got := ctx.HostTransactionCleanupErrors(); len(got) != 1 || !errors.Is(got[0], firstFailure) {
		t.Fatalf("diagnostic history changed through returned slice: %#v", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should finish cleanup: %v", err)
	}
	if calls != 2 || !ctx.closed {
		t.Fatalf("cleanup calls/closed = %d/%v, want 2/true", calls, ctx.closed)
	}
	history = ctx.HostTransactionCleanupErrors()
	if len(history) != 1 || !errors.Is(history[0], firstFailure) {
		t.Fatalf("successful retry discarded historical failure: %#v", history)
	}
}

func TestEvaluationContextRecordsEachFailedTransactionCleanupAttempt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstFailure := errors.New("adapter still closing transaction handle")
	secondFailure := errors.New("adapter transaction handle close timed out")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		switch calls {
		case 1:
			return firstFailure
		case 2:
			return secondFailure
		default:
			return nil
		}
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, firstFailure) {
		t.Fatalf("first Close = %v, want first failure", err)
	}
	if err := ctx.Close(); !errors.Is(err, secondFailure) {
		t.Fatalf("second Close = %v, want second failure", err)
	}
	history := ctx.HostTransactionCleanupErrors()
	if len(history) != 2 || !errors.Is(history[0], firstFailure) || !errors.Is(history[1], secondFailure) {
		t.Fatalf("history after two failed attempts = %#v, want both failures in order", history)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should complete cleanup: %v", err)
	}
	if calls != 3 || !ctx.closed {
		t.Fatalf("cleanup calls/closed = %d/%v, want 3/true", calls, ctx.closed)
	}
	history = ctx.HostTransactionCleanupErrors()
	if len(history) != 2 || !errors.Is(history[0], firstFailure) || !errors.Is(history[1], secondFailure) {
		t.Fatalf("successful retry changed failure history: %#v", history)
	}
}

func TestEvaluationContextPreservesHostLeaseAndEnumeratorCleanupDiagnostics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	enumeratorFailure := errors.New("Host enumerator close failed")
	leaseCalls, enumeratorCalls := 0, 0

	ctx.retainPendingHostLeaseCleanup(func() error {
		leaseCalls++
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		enumeratorCalls++
		if enumeratorCalls == 1 {
			return enumeratorFailure
		}
		return nil
	})

	initialTokens := ctx.cleanupDependencies.PendingTokens()
	var enumeratorTokenID uint64
	for _, token := range initialTokens {
		if token.Owner == cleanupOwnerEnumerator {
			enumeratorTokenID = token.ID
		}
	}
	if enumeratorTokenID == 0 {
		t.Fatalf("initial cleanup token snapshot = %#v, want enumerator token", initialTokens)
	}

	// The enumerator depends on the lease, so this pass may only report the
	// enumerator failure: releasing the lease here would strand its dependent.
	closeErr := ctx.Close()
	if !errors.Is(closeErr, enumeratorFailure) || !errors.Is(closeErr, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want enumerator failure and ErrHostCleanupPending", closeErr)
	}
	leaseHistory := ctx.HostLeaseCleanupErrors()
	enumeratorHistory := ctx.HostEnumeratorCleanupErrors()
	// The lease cannot be released while its dependent enumerator is pending.
	// That blocking attempt is recorded, but its callback must not run.
	if len(leaseHistory) != 1 || !errors.Is(leaseHistory[0], ErrCleanupDependencyBlocked) {
		t.Fatalf("Host lease history = %#v, want one blocked-dependency error", leaseHistory)
	}
	if leaseCalls != 0 {
		t.Fatalf("Host lease callback ran while its dependent enumerator was pending: calls=%d", leaseCalls)
	}
	if len(enumeratorHistory) != 1 || !errors.Is(enumeratorHistory[0], enumeratorFailure) {
		t.Fatalf("Host enumerator history = %#v, want enumerator failure", enumeratorHistory)
	}
	foundSameEnumeratorToken := false
	for _, token := range ctx.cleanupDependencies.PendingTokens() {
		if token.Owner == cleanupOwnerEnumerator && token.ID == enumeratorTokenID {
			foundSameEnumeratorToken = true
		}
	}
	if !foundSameEnumeratorToken {
		t.Fatalf("failed enumerator cleanup did not retain token ID %d", enumeratorTokenID)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should recover both resources: %v", err)
	}
	if leaseCalls != 1 || enumeratorCalls != 2 || !ctx.closed {
		t.Fatalf("calls/closed = %d/%d/%v, want 1/2/true", leaseCalls, enumeratorCalls, ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 0 {
		t.Fatalf("successful enumerator retry left %d pending tokens, want 0", got)
	}
	if got := ctx.HostLeaseCleanupErrors(); len(got) != 1 || !errors.Is(got[0], ErrCleanupDependencyBlocked) {
		t.Fatalf("successful retry erased the blocked Host lease attempt: %#v", got)
	}
	if got := ctx.HostEnumeratorCleanupErrors(); len(got) != 1 || !errors.Is(got[0], enumeratorFailure) {
		t.Fatalf("successful retry erased enumerator history: %#v", got)
	}
}

func TestEvaluationContextRetriesHostByRefRecoveryAcrossRegisteredInstances(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &classInstance{}
	second := &classInstance{}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry empty context queues: %v", err)
	}
	if got := ctx.HostByRefRecoveryStats().RegisteredInstances; got != 2 {
		t.Fatalf("registered instances = %d, want 2", got)
	}

	// A failed Close leaves the context in closing state. Recovery must remain
	// available so the embedding application can reconcile work before retrying
	// teardown, but a completed context must reject further use.
	ctx.closing = true
	ctx.closingState.Store(true)
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry while context awaits Close retry: %v", err)
	}
	ctx.closed = true
	ctx.closedState.Store(true)
	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("retry after completed Close = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestEvaluationContextRejectsHostByRefRecoveryDuringExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1
	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("retry during execution = %v, want ErrResetDuringExecution", err)
	}
}
