# Runtime Host Transaction Cleanup Ownership

## Problem

The public idempotent transaction request API already exposed a typed rejected-Begin cleanup error and an explicit ownership-transfer method. However, normal interpreter Host ByRef invocation uses the separate `internal/runtime.HostArgumentTransactionCoordinator` path. Its `hostArgumentTransactionScope.close` attempted Close once, then retained only the error outcome; a failed or panicking Close handle was not registered with the active EvaluationContext.

This meant the context cleanup registry did not yet protect the production interpreter transaction path.

## Implementation

- `beginHostArgumentTransaction` now receives the owning `*EvaluationContext`.
- When Begin returns a partial transaction and an error, the interpreter still does not Rollback the never-opened transaction. It attempts Close once; if that Close fails or panics, it transfers a retry callback to the current EvaluationContext.
- For successfully begun transactions, the invocation's deferred terminal cleanup still performs Rollback when appropriate and Close once. If Close fails or panics, a callback retaining that exact transaction handle is queued with the owning EvaluationContext.
- The callback retries only Close; it never repeats Commit or Rollback. It remains queued when Close fails and becomes a no-op after a successful retry.
- Close panic conversion is centralized in `callHostTransactionClose`, so both the invocation attempt and context retry turn panics into errors without losing the handle.
- The internal runtime adapter contract now explicitly requires a transaction handle to remain valid and retain unreleased resources after an unsuccessful Close, allowing later Close retries.

## Regression coverage

- `TestHostProcedureRetainsFailedTransactionCloseUntilContextTeardownRetry`: Close fails at invocation unwind and again during the first context Close; the second context Close succeeds; subsequent Close is idempotent.
- `TestHostProcedureRetainsPanickingTransactionCloseForContextRetry`: invocation-boundary Close panics, the panic is converted to an error, and Context.Close retries the same handle successfully.
- `TestHostProcedureClosesPartiallyInitializedTransactionWhenBeginReturnsError` now also verifies that a partial Begin handle whose initial Close fails is retained and retried by Context.Close, without Rollback.

## Architectural boundary

This is interpreter lifecycle management, not an Office storage implementation. The adapter still owns transaction semantics, atomicity, thread/apartment dispatch, and the validity of its retryable handle. GoVBA only retains and retries Close through the EvaluationContext lifecycle.

## Validation

No local Go commands were executed in this environment. The new tests are committed but must not be described as executed or passing until a supported Go 1.23 CI runner actually runs the test steps. Recent Actions jobs have failed without step metadata or downloadable logs.

- Follow-up assertion commit `b11ed6a` additionally proves that context cleanup retries do not repeat the already-completed Commit or introduce a Rollback; expected terminal call counts remain Commit=1, Rollback=0 while Close is retried.
