# AutomationOwnedValue Take during cleanup retry — 2026-12-10

## Finding

A lifecycle audit found that `AutomationOwnedValue.RetryPendingCleanup` marks the owner as `closing` while it drains rejected-transfer cleanup scopes. `Snapshot` and `Replace` reject that state, but `Take` previously checked only `closed` and active snapshots. Consequently, callers could transfer the currently owned value while the owner was in a cleanup retry pass.

That made the transfer contract inconsistent with the other ownership-mutating operations and allowed an ownership handoff during a lifecycle transition.

## Change

- `Take` now rejects calls while `closed`, `closing`, or `closeRequested`.
- Added `TestAutomationOwnedValueTakeRejectsDuringPendingCleanupRetry`. The test blocks a pending cleanup callback, attempts `Take` while the retry is active, then verifies that the retry completes and the original value remains owned until the subsequent `Close`.

Commits:
- `d03bedfc213bc694dad43025ca0d3150c8e3ba29` — guard `Take` during cleanup retry.
- `e26b3e99d5eda162f51416f62cfe3d060076b87a` — add the deterministic concurrency regression.

## Validation

GitHub Actions run `48401101749` was created for the test commit. Both Go 1.23 jobs completed as failures with empty `steps` arrays and no runner execution details. This does not establish a source-level test failure, but it is also not a passing validation result. No local Go test, race test, or gofmt execution is claimed.

When a functioning runner is available, run:

```sh
gofmt -w internal/runtime/automation_owned_value.go internal/runtime/automation_owned_value_cleanup_test.go
go test ./internal/runtime -run 'TestAutomationOwnedValue(TakeRejectsDuringPendingCleanupRetry|ConcurrentCloseIsNotLostDuringPendingRetry)' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedValue(TakeRejectsDuringPendingCleanupRetry|ConcurrentCloseIsNotLostDuringPendingRetry)' -count=30
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Audit other ownership-transfer APIs for symmetry across `closed`, `closing`, active-use, and deferred-close states. Prefer a single explicit state-transition invariant over adding duplicate guards without a concrete failing interleaving.
