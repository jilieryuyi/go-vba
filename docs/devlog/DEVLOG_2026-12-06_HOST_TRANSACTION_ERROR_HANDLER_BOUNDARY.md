# Host transaction and VBA error-handler boundary

## Change

Added end-to-end interpreter tests for the interaction between a Host ByRef transaction and a VBA procedure's own error handler.

The tests exercise the public Host-argument invocation path, not only the transaction scope in isolation.

## Required behavior

1. When a callee executes `On Error Resume Next`, handles a later statement error, and returns normally, the Host ByRef transaction commits the successful staged mutation.
2. When the same mutation is followed by an unhandled runtime error, the error propagates out of the procedure call and the Host ByRef transaction rolls back.
3. The transaction is closed exactly once in both cases.
4. The handled-error case must not invoke Rollback; the propagated-error case must not invoke Commit.

## Regression tests

- `TestHostTransactionCommitsWhenCalleeHandlesErrorWithResumeNext`
- `TestHostTransactionRollsBackWhenCalleeErrorPropagatesToCaller`

Both tests assert the final Host storage value and the complete Begin/Commit/Rollback/Close call counts.

## Design boundary

The Host transaction is scoped to one external invocation. VBA's error handler decides whether an execution error remains an invocation failure. An error consumed by the callee's `On Error Resume Next` does not escape the invocation and therefore does not force rollback. An unhandled error escapes and is passed to the transaction scope's deferred finalizer, which rolls back before closing.

## Verification

The tests and this devlog are committed to `main`. GitHub Actions must complete successfully before these new cases can be reported as passing.
