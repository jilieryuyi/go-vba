# Reject cleanup retention after teardown admission — 2026-12-10

## Finding and fix

Audited `EvaluationContext.RetainHostArgumentTransactionCleanup` against
`EvaluationContext.Close` admission.

The method already rejected a completed context and an actively executing
Close pass. It did not reject the interval after a failed Close returned:
`closeActive` had been cleared by its defer, while `closingState` remained
true to seal the context against new work. A caller could therefore transfer
a new rejected-Begin cleanup callback into a context that had already entered
retryable teardown. That contradicted the method's documented ownership rule
and could strand work outside the original Close pass.

The method now checks `closingState` after preserving the more specific
`ErrEvaluationContextCloseReentrant` result for callbacks that attempt
retention during an active Close. Once teardown has started, a new transfer
returns `ErrEvaluationContextClosed`; ownership remains with the caller.

## Regression

Added
`internal/interpreter/context_close_retention_admission_test.go`,
`TestContextRejectsCleanupRetentionBetweenFailedCloseAttempts`.

The test makes the original cleanup fail once, verifies the context is in the
retryable closing state with no active Close owner, attempts a late transfer,
and checks that it is rejected. A subsequent Close retries only the original
callback and completes without invoking the rejected callback.

## Validation

- Implementation commit: `3fc7a5498cc8b5c03564a3cb22de13f851fd58e7`.
- Regression commit: `fdf8e18260bb9a039e5540daa71a5d4d894c2a7a`.
- No local Go test execution is claimed.
- The immediately preceding concurrent-admission test workflow failed on both
  Linux and Windows with `steps=null` and `logs_url=null`; no source-level
  diagnostics were available. Check the new commits for a usable run before
  treating either regression as verified.

## Next

- Execute both Context.Close admission tests with the race detector and repeat
  them under load.
- Audit other public ownership-transfer APIs for the same distinction
  between `closeActive` and persistent `closingState`.
- Keep the serialized-lifecycle contract explicit. Do not broaden the API's
  concurrency guarantees without a separate lock/ownership design and
  deterministic race tests.
