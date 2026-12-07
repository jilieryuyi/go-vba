# Host setter reverse-order cleanup and selective retry

Date: 2026-12-07

## Change

Added `TestHostSetterCleanupContinuesInReverseOrderAndRetriesOnlyFailedSnapshot` to `internal/interpreter/host_member_ownership_test.go` (commit `ad75f05f`).

The test supplies two independently cloned object arguments to a Host setter. Cleanup of the second argument (the most recently acquired snapshot) fails once, while cleanup of the first succeeds. It verifies:

- cleanup proceeds in reverse acquisition order;
- a failure does not prevent cleanup of earlier snapshots;
- only the failed snapshot remains in `pendingVariantCleanup`;
- `EvaluationContext.Close` retries that snapshot without releasing the successful first snapshot again.

Expected Release order is `2, 1, 2`: reverse-order first pass, then retry of only the failed second snapshot.

## Verification

No local Go test or formatting result is claimed. Previous Actions runs failed before job steps were allocated; this commit requires a runner-backed CI result.
