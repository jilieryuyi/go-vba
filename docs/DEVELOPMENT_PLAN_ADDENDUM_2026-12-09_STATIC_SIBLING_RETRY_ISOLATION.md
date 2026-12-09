# Development addendum — sibling Static cleanup retry isolation

Date: 2026-12-09

## Change

Added `TestEvaluationContextCloseRetriesFailedStaticSiblingWithoutReplayingCompletedSibling` to cover two module scopes whose Static Environments share the same root but have independent module parents.

The regression injects a one-shot release failure into one Static child and verifies that:

- Both Static siblings receive their first cleanup attempt.
- The failed Static Environment remains registered for retry.
- The successfully closed sibling is removed and is not released again.
- Neither module parent nor the shared root is released while the failed Static child remains pending.
- A later `EvaluationContext.Close` retries only the failed Static child, then closes both module parents and the shared root exactly once.

This extends the existing single-Static-parent and sibling module-variable coverage to the mixed-success Static-child case.

## Validation

- Commit: `0c58e7d738579b310fcbb5e00d5d7b591132d5a3`.
- The change was committed directly to `main`.
- No local Go test execution is available in this session. The regression is not claimed as passing until the focused interpreter tests and race suite run on a functioning CI runner.

## Next

1. Run the focused Static cleanup and Environment teardown tests.
2. Run `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23.
3. Continue the remaining shared-parent audit across module variables, procedure Static scopes, and retained activation frames. Preserve completed-sibling isolation across every retry pass.
