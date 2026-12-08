# Development status addendum — Environment l-value cleanup dependency gate

Date: 2026-12-09

## Completed

- Extended `EvaluationContext.hasPendingCleanupObligations` to include context-registered `cleanupOwnerEnvironmentLValue` tokens.
- A pending Environment l-value snapshot now blocks teardown of the root/module/static Environment graph, rather than being detected only by the final context-close guard after dependent environments may already have been released.
- Added `TestEvaluationContextRetainsEnvironmentWhileLValueDependencyIsPending`. It verifies the root Environment remains open and attached after a failed Close, then verifies a later Close completes after the exact dependency token is discharged.
- Commits: implementation `c4d1ad91`; regression `cfec393c`.

## Verification

- No push workflow run was returned for `cfec393c` at the time of this update.
- The implementation and regression are committed, but compile/test/race validation is **pending**. Do not report this change as test-passing until a usable Go runner returns actual steps and logs.

## Remaining work

- Exercise the same dependency gate with module, procedure Static, and nested parent Environments.
- Verify callback-enqueued Environment l-value cleanup is retained across repeated Close passes.
- Run focused interpreter tests, `go test ./...`, `go vet ./...`, and race tests when CI logs are available.
