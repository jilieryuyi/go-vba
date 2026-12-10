# Development status addendum — 2026-12-10 Close active-operation barrier

## Change

Added `TestPublicHostTransactionCloseWaitsForActiveRead` to `host_argument_transaction_lifecycle_test.go`.

The regression test blocks an admitted Host Read callback, starts adapter Close concurrently, and asserts the underlying Host Close callback does not enter until Read has returned. It then verifies Close proceeds.

This exercises the existing `activeOperations` / `lifecycleCond` barrier from the caller-visible lifecycle path. No production lifecycle implementation was changed in this increment.

## Commits

- `cd835df4824a05fc506f0b816edcd22fcc8e6f1d` — add active Read barrier regression.
- `87c5663e9180347d778732da885ac6e19fe5313b` — add runtime transaction-location import.

## CI

Workflow run `48490093365` completed with failure in both:
- Test (Go 1.23)
- Windows native Automation (Go 1.23)

The GitHub job-log endpoint returned HTTP 404 `BlobNotFound`, so the failing step and test are not identifiable from the available run metadata. No passing test or race-detector result is claimed.

## Next

- Verify the new test under Go 1.23 and `go test -race` when actionable execution logs or a local checkout is available.
- Add equivalent coverage for Stage/Commit/Rollback admission and callback completion.
- Resolve the CI log retrieval issue before attributing the repeated failures to code changes.
