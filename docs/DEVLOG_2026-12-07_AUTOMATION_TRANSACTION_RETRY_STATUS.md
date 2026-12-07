# Automation transaction cleanup retry status

Date: 2026-12-07

## Change

Added `AutomationOwnedReferenceTransaction.RetryCleanupStatus` while
preserving the existing `RetryCleanup() error` API.

The status method reports whether retryable cleanup work is drained at the
end of its non-blocking pass:

- `complete == false` when another cleanup pass currently owns the cleanup
  lane;
- `complete == false` when failed or re-entrantly queued obligations remain;
- `complete == true` when no pending owned-value or clone cleanup remains;
- callback failures are still returned as errors.

This makes the existing non-blocking behavior observable without changing
legacy callers that rely on `RetryCleanup` returning nil when a callback
re-enters an already active cleanup pass.

## Regression coverage

Added a concurrency regression that blocks Commit's external Release callback,
checks that the status API reports an active/incomplete pass without blocking,
then verifies that a subsequent retry drains the failed owner.

## Verification

The source, test, and README index are committed. The GitHub Actions workflow was
triggered for the commits, but the observed runs failed before exposing any job
steps or diagnostic logs; the logs endpoint returned no artifact. This is not a
passing test result, and the failure cannot be attributed to the code from the
available evidence. No local Go toolchain checkout is available in this session.
Run:

```sh
gofmt -w internal/runtime/automation_owned_reference.go internal/runtime/automation_owned_reference_retry_status_test.go
go test ./internal/runtime -run '^TestAutomationOwnedReferenceRetryCleanupStatusReportsActivePass$' -count=1
go test -race ./internal/runtime -run '^TestAutomationOwnedReferenceRetryCleanupStatusReportsActivePass$' -count=1
go test ./...
```



## Follow-up source review

A post-commit source review found a stale clone-cleanup merge block inside
`closeOwners` that referenced `failedCloneCleanup`, which is not in that
function's scope. Clone-cleanup retry ownership is handled by
`RetryCleanupStatus`; `closeOwners` only receives owned-value cleanup
obligations. Removed the misplaced block in commit
`ec0ac523e024be20223b9eb8c2b3df0026636ef3`.

The subsequent GitHub Actions run still reported failure within seconds and
did not expose job steps or usable logs through the available GitHub interface.
Therefore formatting, compilation, tests, race detection, and vet remain
unverified. The next validation must inspect the actual Actions annotations or
run the workflow on a Go 1.23 runner; do not infer a passing result from the
source correction alone.
