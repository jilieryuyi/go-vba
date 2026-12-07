# Active Automation cell owner cleanup retry — 2026-12-07

A failed nested COM clone during `AutomationOwnedReferenceCell.Read` can leave rollback cleanup attached to the still-active source `AutomationOwnedValue`. The cell-level `RetryCleanup` previously drained detached owners and cell-level scopes only, so callers had to close the cell before the active owner's retained rollback scope could be retried.

`AutomationOwnedReferenceCell.RetryCleanup` now also invokes `RetryPendingCleanup` on the active owner, outside the cell mutex and under the existing serialized cell cleanup pass. Added `TestAutomationOwnedReferenceCellRetryCleanupDrainsActiveOwnerSnapshotRollback` to force a nested clone failure after one acquired reference, fail its rollback Release once, and verify the cell-level retry drains the obligation without closing the cell.

Validation: pending runner-backed Go, race, vet, and Windows Automation execution. The latest Actions runs observed before this change failed with `runner_id=0` and no job steps, so those failures did not execute tests.


## Reentrant Close during active-owner cleanup retry

Added `TestAutomationOwnedReferenceCellRetryCleanupReentrantCloseDuringActiveOwnerRetry`. The nested snapshot rollback Release callback re-enters `cell.Close()` while the cell-level cleanup pass is already active. The regression asserts that the cell closes without deadlock, the rollback clone is released exactly once, the source owner is subsequently released exactly once, and a later retry is idempotent.

Commit: `c4eb43a0`. Validation remains pending because recent GitHub Actions jobs have failed before runner allocation (`runner_id=0`, no job steps); no successful Go/race/vet/Windows result is claimed.
