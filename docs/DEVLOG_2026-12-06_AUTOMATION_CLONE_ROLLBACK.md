# Development Log: Automation Clone Rollback Errors

Date: 2026-12-06

## Finding

A source review of `CloneOwnedAutomationValue` found that when cloning a nested SAFEARRAY failed, rollback called `CloseOwnedAutomationValue` for previously cloned elements but discarded every cleanup error. The caller saw only the clone failure, even when rollback itself failed to release a native COM reference.

## Change

- Roll back successfully cloned array elements in reverse order.
- Aggregate each rollback failure with `errors.Join`, preserving both the original clone error and contextual element index for failed cleanup.
- Added `TestCloneOwnedAutomationValueReportsRollbackReleaseFailure`, which injects both a later clone failure and an earlier cloned wrapper's Release failure.
- Kept the source value's ownership untouched; rollback only targets wrappers acquired by the failed clone attempt.

## Validation

No actual Go runner execution is confirmed. Run:

```sh
gofmt -w internal/runtime/automation_value.go internal/runtime/automation_value_test.go
go test ./internal/runtime -run '^TestCloneOwnedAutomationValue(ReportsRollbackReleaseFailure|CleansPartialArrayOnFailure)$' -count=1
go test -race ./internal/runtime -run '^TestCloneOwnedAutomationValue' -count=1
go test ./...
go test -race ./...
go vet ./...
```

A surfaced rollback error improves diagnostics but does not by itself provide a retained retry handle for a wrapper whose Release failed during this failed clone. A future ownership transaction should retain failed rollback resources until retry or explicit transfer.

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model behavior belongs to the user's existing Go Office kernel and will be connected through a future Host Adapter.
