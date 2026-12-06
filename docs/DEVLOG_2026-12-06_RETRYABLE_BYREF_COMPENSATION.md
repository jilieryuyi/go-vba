# Development Log: Retryable ByRef Compensation

Date: 2026-12-06

## Finding

The platform-neutral dispatch ByRef writeback path attempted best-effort compensation when a later caller-storage write failed. It correctly reported a failed compensation, but discarded the binding whose restoration failed. Since the reference set was already closed after WriteBack, callers had no supported way to retry restoring that caller storage after a transient host failure.

## Change

- `AutomationDispatchReferenceSet` now retains bindings whose compensation writes fail.
- Added `RetryCompensation`, which retries only those failed restorations using the original pre-invocation snapshots.
- Successful restorations are removed from the pending list and are never repeated.
- The set remains closed to new WriteBack/Discard operations; retry is limited to outstanding compensation.

## Regression coverage

Extended `TestAutomationDispatchReferenceSetReportsCompensationFailure` to verify that a transiently rejected restoration can be retried, that the caller value returns to its original value, and that a subsequent retry is idempotent.

## Validation

Actual Go execution is not confirmed because GitHub Actions jobs currently receive no runner. Run:

```sh
gofmt -w internal/runtime/automation_dispatch_reference.go internal/runtime/automation_dispatch_reference_test.go
go test ./internal/runtime -run 'AutomationDispatchReferenceSet' -count=1
go test -race ./internal/runtime -run 'AutomationDispatchReferenceSet' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture boundary

The change is in the platform-neutral dispatch bridge. GoVBA remains responsible for VBA language semantics; the user's existing Go Office kernel remains the document model and will be connected through a future Host Adapter.
