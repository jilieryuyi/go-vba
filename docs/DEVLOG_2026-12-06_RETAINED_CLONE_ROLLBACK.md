# Development Log: Retained Automation Clone Rollback

Date: 2026-12-06

## Change

Reworked `CloneOwnedAutomationValue` into a top-level clone transaction with a shared acquisition ledger across nested SAFEARRAY elements.

- Each successfully cloned COM wrapper is recorded as soon as ownership is acquired.
- Any later clone failure rolls back all acquired wrappers in reverse acquisition order.
- Successful rollback releases are not registered again.
- Failed rollback releases are retained in an `AutomationResourceScope` attached to a typed `AutomationCloneError`.
- Callers can use `errors.As` to obtain `*AutomationCloneError` and invoke `RetryCleanup`; the scope retains only failed releases and supports repeated retry after transient errors.
- Nested cloning shares the same ledger, avoiding nested transactions that could lose rollback ownership.

Added `TestCloneOwnedAutomationValueRetainsFailedRollbackForRetry`. It verifies a successful rollback is not repeated, a failed release remains reachable, a retry can complete it, and subsequent retries are idempotent.

## API behavior

The existing `CloneOwnedAutomationValue(value) (AutomationValue, error)` signature remains unchanged. On rollback failure, the returned error is `*AutomationCloneError` and supports `errors.As` plus `RetryCleanup()`. Callers that may encounter native Release failures should preserve and inspect this typed error instead of discarding it.

## Validation

No actual Go runner execution is confirmed. Run:

```sh
gofmt -w internal/runtime/automation_value.go internal/runtime/automation_value_test.go
go test ./internal/runtime -run '^TestCloneOwnedAutomationValue' -count=1
go test -race ./internal/runtime -run '^TestCloneOwnedAutomationValue' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains in the user's existing Go Office kernel and is intended to connect through a future Host Adapter.
