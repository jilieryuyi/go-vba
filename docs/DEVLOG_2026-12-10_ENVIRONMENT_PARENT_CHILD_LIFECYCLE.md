# Environment parent-child teardown regression — 2026-12-10

## Coverage added

Added `internal/interpreter/environment_parent_lifecycle_regression_test.go` with two focused regressions:

- `TestEnvironmentParentWaitsForLiveChildAndReleasesOwnership` verifies that a parent cannot complete while a child Environment remains live, that the child can close independently, and that the parent can then retry and complete.
- `TestEnvironmentRejectsChildCreationAfterParentClose` verifies that the checked child constructor returns `ErrEnvironmentParentClosed` and no child after parent teardown.

These tests lock down the ownership graph maintained by `NewChildEnvironmentChecked`, `Environment.Close`, and the parent's `children` set. They intentionally test the public lifecycle contract rather than reaching into internal maps.

## Validation

- Test commit: `b19e7707197db31a41459ead32260cf4af194aea`.
- No local Go test execution is claimed.
- Prior GitHub Actions runs have returned failed Linux/Windows jobs with `steps=null` and `logs_url=null`, so they do not provide actionable source diagnostics. Check this commit's run before treating the regression as verified.

## Next

- Add a failure/retry variant where a child's owned cleanup fails once, proving the parent remains blocked until the child actually completes.
- Inspect Environment l-value and clone cleanup token handoff to ensure failed child cleanup retains the same token and exact resource batch.
- Run the Environment and Context.Close lifecycle regressions under `go test -race` when a usable runner is available.
