# Environment Clone Rollback stale-handle handling

Date: 2026-12-11

## Production change

Environment.Close now checks the authoritative `PendingObjectReferenceCleanup.Status()` before retrying a queued rollback handle. If another owner has already completed that exact handle, the Environment queue removes its deduplication marker and discards the stale entry. Handles that remain pending or in progress continue through the existing retry path.

## Regression coverage

Added `TestEnvironmentCloseDiscardsExternallyCompletedCloneRollbackHandle`. It injects a failed release, registers the exact rollback handle with the Environment queue, completes the handle through a secondary Retry, and then closes the Environment. Assertions cover no duplicate release, empty queue and owner diagnostic registry, closed Done notification, and completed teardown.

## Commits

- `53272c43ae6f39d4bfdf7197e2066e85f71f16c0` — production fix.
- `5cab8c527d494ec6ef03c7a27dacb48d300c4442` — regression test.

Local Go test/race/vet/gofmt validation is unavailable. CI must be checked for actual executed steps and logs.
