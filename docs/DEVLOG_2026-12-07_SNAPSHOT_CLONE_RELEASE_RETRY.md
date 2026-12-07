# Devlog — retain failed snapshot clone cleanup (2026-12-07)

## Change

Updated `internal/runtime/automation_owned_value.go`:

- `snapshotPinned` previously attempted to close a successfully cloned snapshot when `finishSnapshot` failed, but a failed snapshot Release had no surviving owner.
- It now creates an explicit `AutomationResourceScope` for that snapshot and queues the scope in the source owner's `pendingCleanup` when Release fails.
- The cleanup obligation can then be retried through the existing owner cleanup path; Begin's source-owner retention keeps that owner reachable when the caller receives no transaction.

Added `internal/runtime/automation_owned_reference_snapshot_clone_release_retry_test.go`:

- Re-enters Cell.Close during snapshot cloning.
- Injects failures into both source-owner finalization and the newly cloned snapshot's Release.
- Verifies both failed cleanup scopes survive and are retried successfully.

## Verification

GitHub Actions has repeatedly reported failures in both Go 1.23 and Windows native Automation jobs. The available job-log endpoint returns a missing-blob 404, so the underlying CI failure is not yet diagnosed. No passing test result is claimed.

## Follow-up

- Obtain actionable CI logs or reproduce locally.
- Audit other helpers that clone an AutomationValue and then discard it after cleanup failure.
- Add failure-injection coverage for partial clone construction and resource-scope ownership transfer.
