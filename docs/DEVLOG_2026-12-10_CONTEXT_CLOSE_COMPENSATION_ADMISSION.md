# Reject compensation retry after teardown admission — 2026-12-10

## Finding and fix

The follow-up lifecycle audit found that
`RetryHostByRefCompensations` checked whether the context was completed and
whether a Close pass was currently active, but did not check the persistent
`closingState`.

After a failed Close returned, `closeActive` was false while
`closingState` remained true. The public compensation-retry operation could
therefore still run against a context sealed for teardown retry.

The method now returns `ErrEvaluationContextClosed` in that interval. It
continues to return `ErrEvaluationContextCloseReentrant` when called from an
active teardown callback, preserving the more specific reentrancy diagnostic.

## Regression

Added
`internal/interpreter/context_close_compensation_admission_test.go`,
`TestContextRejectsHostByRefCompensationRetryBetweenCloseAttempts`.

The test forces the first Close to fail, checks the retryable closing state,
verifies compensation retry is rejected without replaying cleanup, and then
confirms a subsequent Close can retry and complete the original obligation.

## Validation

- Implementation commit: `7ce1857d85c26e6543a2d2040308d679b36f4ffa`.
- Regression commit: `b7934b98973479e6f71aeac20c6a7c4a4c6f5e29`.
- No local Go test execution is claimed. Earlier runs for the preceding
  admission fixes failed both Linux and Windows jobs with null step/log
  metadata, so no source-level diagnosis was available.

## Audit result

Within `context_lifecycle.go`, the two public ownership/retry entry points
that explicitly gate on `closeActive` are now also aligned with persistent
`closingState`: transaction-cleanup retention and Host ByRef compensation
retry. Internal retain helpers remain available to teardown callbacks because
they are part of the retry/handoff machinery; they are not public admission
APIs and must not be blanket-disabled during teardown.

## Next

- Audit other exported methods across the interpreter package for teardown
  admission semantics, not only methods in this file.
- Execute all three Close-admission regressions under the race detector and
  repeat them.
- Do not broaden concurrency guarantees beyond the serialized lifecycle
  contract without a separate synchronization design.
