# Development status addendum — concurrent staged commit recovery (2026-12-08)

## Change

Added an end-to-end concurrency regression test for `RecoverStagedHostArgumentTransactionCommit`.

Two recovery workers share the same staged payload, immutable mutation manifest, receipt store, and operation registry. The test deliberately holds both Host publisher calls until both workers have entered, then releases them with the same stable result token.

Assertions:
- Both workers are allowed to reach the Host publisher concurrently; GoVBA does not claim to serialize external side effects across processes.
- Both workers converge on the same durable `Committed` operation resolution.
- The committed result token is identical and the commit decision remains recorded.
- The test therefore makes the Host-side idempotency contract observable at the staged-recovery API boundary.

## Design constraint

Concurrent publication is safe only when the Host adapter deduplicates by the stable operation identity and returns the same durable result token for a repeated publication. The Go registry CAS protects the durable decision record; it cannot by itself make arbitrary external side effects exactly-once.

## Validation

- Added: `TestRecoverStagedCommitConcurrentWorkersConvergeOnIdempotentPublication`.
- CI for the preceding cancellation-test commit completed with failure but exposed no job steps; the GitHub Actions log endpoint returned an unavailable log artifact. That failure is unresolved and must not be represented as a test failure or pass for a specific Go assertion.
- This environment did not execute `go test` locally. The new commit will trigger a fresh CI run.

## Commit

- `276465948dff4ff030f01fd8d35b52cb92031a8a` — test(recovery): cover concurrent staged commit recovery
