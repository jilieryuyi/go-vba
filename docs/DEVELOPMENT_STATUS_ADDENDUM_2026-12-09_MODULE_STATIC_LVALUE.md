# Development status addendum — Module and Static Environment retention

Date: 2026-12-09

## Completed

- Added `TestEvaluationContextRetainsModuleAndStaticEnvironmentsWhileLValueDependencyIsPending` to `internal/interpreter/environment_lvalue_cleanup_retry_test.go`.
- The fixture constructs the context root, a module variables Environment, a module-owned procedure Static Environment, and a context-owned procedure Static Environment.
- With an outstanding `cleanupOwnerEnvironmentLValue` token, the first context Close must remain retryable and preserve all four Environments and their registry links.
- After completing the exact token, the second Close must complete and close every Environment.
- Commit: `dd6347d7d35c5930693e13cc45c2d695007a6e2e`.

## Verification

- GitHub combined status returned no status entries and no push workflow run was returned for this commit.
- Compile/test/race validation is unverified. Do not claim the test passes until a runner provides usable output.

## Remaining work

- Add a callback-reentrancy regression where Environment l-value snapshot Release registers a fresh cleanup obligation during Close.
- Verify that the newly registered token is not lost and that dependent Module/Static/root Environments remain attached.
- Run focused interpreter tests, `go test ./...`, `go vet ./...`, and race tests with accessible logs.
