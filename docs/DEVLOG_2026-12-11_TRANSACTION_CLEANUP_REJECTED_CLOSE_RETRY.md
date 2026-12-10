# Transaction cleanup after rejected Close

## Scope

The transaction cleanup admission tests now exercise the public lifecycle sequence rather than setting the active-operation counter directly.

## Regression

`TestTransactionCleanupTransferSurvivesRejectedCloseAndRetries` verifies:

1. An active operation lease makes `EvaluationContext.Close` return `ErrEvaluationContextCloseReentrant` without tearing down the context.
2. The operation can still transfer a rejected Host transaction cleanup obligation after that Close attempt is rejected.
3. The first later Close attempts the callback, retains the obligation after a transient failure, and keeps the context open.
4. A subsequent Close retries the same obligation, completes teardown, and preserves the original cleanup error in the diagnostic history.

This complements the admission-lock serialization test and the active-operation transfer test. It does not claim that `EvaluationContext` is generally goroutine-safe; lifecycle calls still require caller serialization outside the explicitly leased operation boundary.

## Validation

The new regression is committed on `main`. CI must execute it before this work is considered validated. The preceding push run `48646241000` reported failed jobs but exposed no step details or downloadable logs, so its failure cause remains undiagnosed.
