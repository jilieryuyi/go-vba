# 2026-12-07 — Late pinned snapshot cleanup after cell close

## Defect

Transaction Begin pins source owners while it creates independent snapshots. If a pin is later released after its source cell has already completed Close's final cleanup drain, a failed `finishSnapshot` cleanup was queued on the closed cell without triggering another drain. This could strand a cleanup obligation until an unrelated explicit RetryCleanup.

## Fix

Changed `AutomationOwnedReferenceCell.retainPendingOwner` to return an error and, after deduplicated retention, inspect the cell's closed state. If already closed, it immediately invokes the serialized RetryCleanup path. All Begin failure paths now join the retry error into their returned error instead of discarding it.

## Regression

Added `internal/runtime/automation_owned_reference_late_pinned_cleanup_test.go`. It simulates a late pinned-owner cleanup registration after Close, injects a first Release failure, and verifies the immediate retry drains the queue.

## Verification

Changes are committed. Do not treat workflow failures with runner_id=0 and no executed steps as Go test results; await a runner-backed job.
