# Automation reference cleanup status and active snapshots — 2026-12-10

## Finding

`AutomationOwnedReferenceCell.RetryCleanupStatus` determined completion from pending owner/scope queues and the active owner's `closing` flag. It did not account for an in-flight snapshot pin, a deferred close request, or a final-snapshot cleanup that had been scheduled but not yet run. The method could therefore report `complete=true` while the active owner still had lifecycle work in progress.

## Change

The active-owner completion predicate now also checks:
- `activeSnapshots != 0`
- `cleanupPending`
- `closeRequested`

Added `TestAutomationOwnedReferenceCellRetryCleanupStatusWaitsForActiveSnapshot`, which pins a source snapshot, verifies the status remains incomplete, releases the pin, and verifies a subsequent status check completes.

Commits:
- `ffe9d6cd5dba8886e04c15dd6bea48b0dd37ee85` — include active owner lifecycle flags in completion.
- `49342d9f3bd8db1c25e919845f72f7baacdd7a94` — add active-snapshot regression test.

## Validation

No successful local Go execution is claimed. Recent Actions runs have failed before runner steps were recorded (`steps: []`, `runner_id: 0`); those runs do not establish a code-level test failure or pass.

Recommended validation:

```sh
gofmt -w internal/runtime/automation_owned_reference.go internal/runtime/automation_owned_reference_cell_retry_status_test.go
go test ./internal/runtime -run 'TestAutomationOwnedReferenceCellRetryCleanupStatus(WaitsForActiveSnapshot|ReportsReentrantPassIncomplete)' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedReferenceCellRetryCleanupStatus(WaitsForActiveSnapshot|ReportsReentrantPassIncomplete)' -count=30
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Continue auditing cleanup completion reporting across transaction and cell layers, ensuring "complete" means no queued obligations and no active pins or teardown transitions remain.
