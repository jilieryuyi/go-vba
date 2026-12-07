# 2026-12-07 — EvaluationContext ownership for rejected transaction cleanup

## Problem

An idempotent Begin response can contain a transaction handle that GoVBA rejects. If the immediate Close attempt fails, `HostArgumentTransactionRejectedCleanupError` retains the handle and offers `RetryCleanup`. That is safe only while the caller keeps the error object alive. Dropping it would also drop the only retry reference.

EvaluationContext already owns retryable cleanup registries for Host leases, temporary values, procedure frames, and clone transactions. Rejected idempotent Begin handles need the same lifecycle guarantee without creating an independent resource manager.

## Change

- Added `EvaluationContext.RetainHostArgumentTransactionCleanup(func() error)`. It queues the callback for context teardown and never invokes it inline.
- Added a dedicated `pendingTransactionCleanup` registry. Close retries these obligations after Host lease release and before class termination or dependent object teardown. Failed callbacks remain registered; successful callbacks are removed.
- The registration method rejects nil callbacks, completed contexts, and a context whose Close is currently active (the latter returns `ErrEvaluationContextCloseReentrant`). A context that remains sealed after an earlier failed Close may accept additional obligations for the next Close retry. EvaluationContext lifecycle methods remain serialized; the context is not goroutine-safe.
- Context cleanup callback panics are converted to errors and the callback remains registered for a later retry.
- Added `HostArgumentTransactionCleanupOwner` and `HostArgumentTransactionRejectedCleanupError.TransferCleanupTo`. A successful transfer makes manual RetryCleanup return `ErrHostArgumentTransactionCleanupTransferred`; the context callback becomes the sole supported retry path. Failed transfer leaves caller ownership unchanged.
- The transfer callback and manual retry share the same mutex-protected error state, so the transaction handle cannot be closed concurrently through both paths.

## Regression coverage

- Root package: successful transfer, manual retry rejection after transfer, repeated owner callback idempotency, preservation of the original Close error, and failed-transfer caller retry.
- Cross-package integration: a real `internal/interpreter.EvaluationContext` adopts the typed error returned by `HostArgumentTransactionOperationRequest.Begin`; the adapter Close fails once during Begin and again during the first context Close, then succeeds during the second context Close. A third Close is a no-op and does not touch the released handle.
- Interpreter package: Close retries a failed transaction cleanup; a closed context rejects late adoption; a context left in retryable teardown can accept another cleanup obligation and discharge both on the next Close; callback panic is recovered and the retained callback is retried.

## Ordering and ownership contract

The rejected transaction cleanup is retried before class termination and parent environment cleanup. The adapter's Close retry contract remains unchanged: a failed Close must leave unreleased resources attached to the same handle and allow a later Close retry.

Callers should invoke `TransferCleanupTo` only after receiving the typed rejected-cleanup error. If transfer fails, the caller retains the error and must continue using `RetryCleanup` or transfer to another valid owner. After transfer succeeds, callers must not manually retry.

## Validation

The files and targeted tests are committed, but this session did not execute local `gofmt`, `go test ./...`, `go test -race ./...`, or `go vet ./...`. GitHub Actions must be checked for actual runner assignment and executed steps before claiming verification.

## Commits

- Real EvaluationContext integration regression: `fb1b488`
- Context cleanup registry: `d034aa4`, `aa3487a`
- Transaction error transfer API: `fbdaf02`
- Root transfer tests: `4624bf8`
- Context lifecycle tests: `a78a021`
- Shared panic guard: `4184e9e`, `9445d40`

## CI observation

- Push workflow run `47724888970` was created for the handoff head and completed with failure for both Go 1.23 and Windows native Automation jobs.
- Both jobs expose `steps: null`; downloading either job log returned GitHub storage `BlobNotFound` (404). The failure cause cannot be diagnosed from the available response.
- No local Go formatting, compile, test, race, or vet command was run in this session. The new regressions are committed but remain unverified until an actual runner executes them.

- Additional regression `TestEvaluationContextRejectsTransactionCleanupTransferDuringCloseCallback` distinguishes reentrant adoption from adoption after a completed Close.

Latest CI observation: Actions run `47725013983` for commit `d6b56707` reports both Go 1.23 and Windows native Automation jobs as failure with `steps: null`. No job logs are available from the workflow job API. This does not establish a Go test failure or a pass; no local Go commands were executed.
- Added `TestEvaluationContextRetriesTransactionCleanupAfterCallbackPanic` to verify a panicking cleanup callback is retained and can succeed on a later Close.

- Integration hardening commit `9c8e9d4`: the real-context test now verifies that a failed cleanup survives one complete teardown attempt and is retried successfully by the next Close, not merely that the first context Close succeeds.

## Re-run observation

- Re-ran failed jobs for workflow run `47725288360` (commit `9c8e9d44`) using GitHub Actions. The rerun again completed with failure in both Windows native Automation and Go 1.23 test jobs.
- The rerun job records still report `steps: null`, and both log downloads return storage `BlobNotFound` (404). This prevents distinguishing runner startup failure from a real build/test failure.
- The integration regression is committed, but no successful compile/test evidence is available. Do not mark this work as verified.

## Single-owner transfer invariant

- Added `TestHostArgumentTransactionRejectedCleanupCannotTransferToTwoOwners` in commit `fbe3c64`. It proves that after one owner accepts the callback, a second owner cannot register the same cleanup obligation; the first owner remains the only callback holder and can discharge the handle exactly once.
- This complements the existing tests for rejected transfer (caller retains ownership), successful transfer (manual retry is prohibited), and repeated callback invocation (idempotent after successful Close).
