# 2026-12-07 — Retain detached cell Read owner after Write

## Defect

A direct cell Read pins the current owner and clones its snapshot outside the cell mutex. A concurrent Write can publish a replacement and call Close on the old owner while the Read pin is active. The old owner's Close is deferred until the Read finishes. If that final Release fails, the Read returns an error but the old owner was no longer referenced by `cell.owner`; before this fix it was not reattached to the cell's retry queue.

This is the direct-cell counterpart of the transaction Read/Rollback cleanup reachability issue.

## Fix

After `snapshotPinned` reports an error, `AutomationOwnedReferenceCell.Read` checks whether its pinned owner has been detached. A detached owner is added to `cell.pending` once. If the cell has already closed, Read immediately invokes `RetryCleanup` so an obligation registered after Close's final drain cannot remain stranded. An owner that is still current remains reachable through `cell.owner` and is not redundantly queued.

## Regression

Added `internal/runtime/automation_owned_reference_cell_read_write_cleanup_test.go`. It blocks a direct Read's snapshot clone, replaces the cell value with Write, then allows the pinned owner's deferred Release to fail. The test verifies the detached owner is retained exactly once and RetryCleanup drains it.

## Verification

Source and regression test committed. Runner-backed execution is pending.
