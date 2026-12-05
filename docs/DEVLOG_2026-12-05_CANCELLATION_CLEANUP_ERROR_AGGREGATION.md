# 2026-12-05 — Cancellation with Rollback and Close failures

## Change

- Added `TestExternalHostAdapterSessionCancellationPreservesRollbackAndCloseErrors` to the external-package transaction conformance suite.
- The test cancels the invocation context after the final successful Stage, then injects independent Rollback and Close errors.
- It verifies that `errors.Is` matches all three causes: `context.Canceled`, Rollback failure, and Close failure.
- It also verifies Commit is never attempted, Rollback and Close each run once, and the Host value/version remain unchanged in the conformance store.

## Contract

Pre-Commit cancellation remains the primary invocation failure, but cleanup failures are joined rather than replacing it. Cleanup continues from Rollback to Close even when Rollback reports an error.

## Validation

- Test commit: `89ae66abbfb1a34aa8df9719402fd064336acfcd`.
- CI pending; no local Go test execution is claimed.
