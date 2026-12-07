# 2026-12-07 — Retryable cleanup for rejected idempotent transactions

## Change

- Added `HostArgumentTransactionRejectedCleanupError`. When idempotent Begin returns a partial handle with an error, or returns an invalid result containing a handle, GoVBA still attempts Close immediately.
- If that Close fails or panics, the typed error retains the exact transaction handle and exposes `RetryCleanup()`. The error preserves `errors.Is` / `errors.As` visibility for both the original Begin/validation cause and the initial cleanup failure.
- RetryCleanup serializes concurrent retries. It retains the handle after another failed Close, clears the retained handle after success, and makes subsequent calls no-ops so a successfully discharged obligation is not closed twice.
- Close panics are converted into cleanup errors and retain the handle for a later retry.
- Clarified the adapter contract: for a rejected idempotent Begin handle, a non-nil Close error must leave outstanding resources attached to the handle and permit a later Close retry. An adapter unable to guarantee this must not return a partial handle from idempotent Begin.
- Added regressions for first-Close failure, typed error discovery, errors.Is preservation, successful retry, idempotent repeated retry, and 32 concurrent RetryCleanup callers converging on exactly one successful Close retry.

## Commits

- Retain rejected handles: `5e737edbe11e17598c4df7ccbd88f54ebaaecee2`
- Synchronize error inspection: `236b6ef164350a90fe4eb343abb616634a95e113`
- Retry regression test: `0967da9aaf52b3f0c331f0a99d8850886882fcff`
- Test cleanup: `8305413c0aa5cac86b66c26f0ed938c6ac971c7f`
- Public Close contract: `005c5745e5328b5645cfbb726df701cb1746e34a`\n- Concurrent retry regression: `2a7dc13e3b742b80f5cf0b611c1f84258358f4da`

## Caller contract

Callers that receive `*HostArgumentTransactionRejectedCleanupError` should retain it until `RetryCleanup()` succeeds. Dropping the error while cleanup remains outstanding drops the only runtime-owned reference to the retry handle; GoVBA does not silently move this rejected handle into an unrelated EvaluationContext.

## Validation

The code, test, contract, and this log are committed. No Go command was executed in this session; gofmt, `go test ./...`, `go test -race ./...`, and `go vet ./...` remain unverified.

## Next

- Add panic-on-first-Close coverage and concurrent RetryCleanup coverage.
- Consider a context-owned cleanup transfer API so callers can attach a rejected transaction's retry obligation to EvaluationContext teardown instead of manually retaining the typed error.
