# Development Log: Rejected Owner Replacement Cleanup

Date: 2026-12-06

## Finding

A follow-up ownership audit found that `AutomationOwnedValue.Replace` correctly rejected a replacement after the owner had been closed, but it had no place to retain the replacement's cleanup obligation if the immediate rejection cleanup failed. The replacement had already been adopted into a cleanup scope, so dropping that scope would make a failed COM Release non-retryable.

## Change

- A closed owner's rejected replacement is now attached to the owner's pending cleanup scope.
- The first rejection path attempts cleanup immediately.
- If cleanup fails, a subsequent `AutomationOwnedValue.Close` retries the outstanding leaves.
- Successful rejected cleanup clears the pending scope; repeated Close calls do not repeat completed releases.

## Regression test

Added `TestAutomationOwnedValueRejectedReplaceRetainsFailedCleanup`, which closes an owner, attempts to replace it with a COM wrapper whose first Release fails, then verifies a later Close retries and completes the release exactly once after success.

## Validation

No actual Go runner execution is confirmed. Run:

```sh
gofmt -w internal/runtime/automation_owned_value.go internal/runtime/automation_owned_value_rejected_replace_test.go
go test ./internal/runtime -run 'AutomationOwnedValue' -count=1
go test -race ./internal/runtime -run 'AutomationOwnedValue' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains in the user's existing Go Office kernel and is intended to connect through a future Host Adapter.
