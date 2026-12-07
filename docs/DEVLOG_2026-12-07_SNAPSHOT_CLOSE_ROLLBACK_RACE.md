# 2026-12-07 — snapshot rollback cleanup racing owner Close

## Finding

`AutomationOwnedValue.snapshotPinned` can finish an active snapshot after a concurrent `Close` has already completed its deferred teardown. If the nested SAFEARRAY clone failed and its rollback Release also failed, the snapshot path appended the retry scope to `pendingCleanup` only after the owner's final cleanup pass had returned. The obligation remained reachable through the owner, but no automatic drain was initiated; a caller that had already completed its concurrent Close could reasonably assume teardown was finished.

The same late-registration pattern existed in `retainSnapshotCleanup` when conversion cleanup failed while the owner was already closed.

## Change

- Added `AutomationOwnedValue.retainPendingCleanup` as the single queue-transfer boundary.
- The helper registers the cleanup scope under the owner mutex, then checks lifecycle state without holding the lock across callbacks.
- If the owner is already closed and no cleanup pass is active, it immediately calls `Close` to drain the newly retained obligation.
- If a cleanup pass is active, the scope remains queued and is merged by that pass's existing completion path.
- Routed nested clone rollback and conversion-snapshot cleanup through the helper.

## Regression

Added `TestAutomationOwnedValueSnapshotRetainsRollbackAfterConcurrentClose`. It blocks a nested clone, closes the owner while the snapshot is active, then allows the later clone to fail and injects a one-time rollback Release failure. The test requires the newly retained scope to be retried automatically after the deferred owner teardown, with no pending scope left and no duplicate Release after a subsequent idempotent Close.

## Validation

The implementation and deterministic regression are committed. CI must execute the Go test steps before this change is marked validated. No local Go test, race, vet, or Windows Automation result is claimed in this session.

## Commits

- Runtime lifecycle fix: `24bbb89a458a6458cc94296f3850e14a0518b773`
- Concurrent snapshot/Close regression: `749e47726b38f6a0fdf2d7e15036789703a099f7`
