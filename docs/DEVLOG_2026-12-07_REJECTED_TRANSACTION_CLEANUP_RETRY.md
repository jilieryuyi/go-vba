# 2026-12-07 — Retryable cleanup for rejected idempotent transactions

## Change

- Added `HostArgumentTransactionRejectedCleanupError`. When idempotent Begin returns a partial handle with an error, or returns an invalid result containing a handle, GoVBA still attempts Close immediately.
- If that Close fails or panics, the typed error retains the exact transaction handle and exposes `RetryCleanup()`. The error preserves `errors.Is` / `errors.As` visibility for both the original Begin/validation cause and the initial cleanup failure.
- RetryCleanup serializes concurrent retries. It retains the handle after another failed Close, clears the retained handle after success, and makes subsequent calls no-ops so a successfully discharged obligation is not closed twice.
- Close panics are converted into cleanup errors and retain the handle for a later retry.
- Clarified the adapter contract: for a rejected idempotent Begin handle, a non-nil Close error must leave outstanding resources attached to the handle and permit a later Close retry. An adapter unable to guarantee this must not return a partial handle from idempotent Begin.
- Added regressions for first-Close failure, typed error discovery, errors.Is preservation after successful retry, idempotent repeated retry, 32 concurrent RetryCleanup callers converging on exactly one successful Close retry, and recovery from a Close panic.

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

## Follow-up hardening

- The cleanup error now stores the initial Close failure separately from retry attempts. A successful RetryCleanup discharges the resource obligation but does not erase the original cleanup failure from the error's Error/Unwrap chain.
- Removed mutable retry-error state that was not needed after each RetryCleanup call returns its own error.
- Added a regression assertion that errors.Is on the original Begin error still finds the first Close failure after cleanup succeeds.
- Added a panic-on-first-Close test proving that panic conversion retains the handle and a subsequent cleanup retry can succeed.

Follow-up commits:
- Preserve original cleanup cause: `2407462816f284af30b98de7a9b14ba5d45f99ae`
- Panic recovery regression: `f389b30e3e7bbe6336f717d62a1021a04ff895b9`
- Remove redundant mutable state: `6aa05e58d82f293050c671ca647bc1b19193351b`
- Normalize test imports: `a7a7b1c8827f0349bbbe263c97eee4a611126d13`

## CI observation for follow-up hardening

- Push workflow run `47724224011` was created for commit `52edf9ab08eff6603907cf719aef091a2c9ff797` and completed with failure in both the Go 1.23 test job and Windows native Automation job.
- GitHub's job-log download returned 404 (BlobNotFound), and the job-step endpoint returned no step details. The failure cause is therefore unavailable from the current GitHub responses; it is not safe to attribute the failure to these changes or to infrastructure.
- Local `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` were not run in this session. Treat validation as unresolved until logs or a successful local/CI run are available.
