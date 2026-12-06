# Development Log: Rejected Owned ByRef Value Cleanup

Date: 2026-12-06

## Finding

A lifecycle audit of `AutomationOwnedReferenceCell.Write` and `AutomationOwnedReferenceTransaction.Stage` found a second class of cleanup gaps. Both methods clone the incoming value before checking whether the destination is closed, whether the cell belongs to the transaction, or whether its declared VARTYPE accepts the value. On rejection they attempted to close the newly cloned owner but discarded a failed Release error and lost the only retry handle.

## Change

- Rejected values in `AutomationOwnedReferenceCell.Write` are now retained in the cell's pending cleanup list if their cleanup fails.
- Rejected values in `AutomationOwnedReferenceTransaction.Stage` are retained in the transaction's pending cleanup list if cleanup fails.
- Both methods return the validation/state error joined with the cleanup error.
- Existing `RetryCleanup` paths now own the retained rejected values and can retry only the outstanding releases.

## Regression tests

Added `internal/runtime/automation_owned_reference_rejected_cleanup_test.go` covering:
- Write to a closed cell where cleanup of the rejected clone fails.
- Write with a VARTYPE mismatch where cleanup fails.
- Stage with a VARTYPE mismatch where cleanup fails, followed by Rollback and RetryCleanup.

Each case verifies that the rejected clone is retained, a later retry completes the release, and successful cleanup is not repeated.

## Validation

No actual Go runner execution is confirmed. Run:

```sh
gofmt -w internal/runtime/automation_owned_reference.go internal/runtime/automation_owned_reference_rejected_cleanup_test.go
go test ./internal/runtime -run 'RejectedValueCleanupCanBeRetried|RejectedStageCleanupCanBeRetried' -count=1
go test -race ./internal/runtime -run 'RejectedValueCleanupCanBeRetried|RejectedStageCleanupCanBeRetried' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains in the user's existing Go Office kernel and is intended to connect through a future Host Adapter.
