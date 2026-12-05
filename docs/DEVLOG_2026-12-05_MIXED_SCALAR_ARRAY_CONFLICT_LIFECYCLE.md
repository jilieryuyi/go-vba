# 2026-12-05 — Mixed scalar/array conflict lifecycle assertion

## Change

- Tightened `TestExternalHostAdapterRejectsMixedScalarArrayConflictWithoutPartialCommit` to assert the transaction reaches Commit exactly once when the array snapshot is stale.
- The test now distinguishes a Commit attempt from a published Commit: expected counts are one attempt, zero published commits, zero Rollback callbacks, and one Close.
- Existing assertions continue to verify that the scalar write does not leak and that the competing array value, bounds, metadata, and version remain intact.

## Commit

- `5b0ebf7f0f977a97f39fe82791730e4cd9f1b7a8`
- Development plan updated in this change.

CI pending; no local Go test execution is claimed.