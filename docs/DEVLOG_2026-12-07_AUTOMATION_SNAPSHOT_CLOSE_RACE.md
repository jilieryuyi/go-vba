# 2026-12-07 — Snapshot cleanup racing cell close

## Defect

An owned ByRef snapshot can outlive its reference cell. If its Release callback fails after the cell's Close has completed its final cleanup drain, the old `closeSnapshot` path retained the failed owner in `cell.pending` but did not trigger another drain. The obligation remained reachable but stranded on a closed cell until an unrelated caller explicitly invoked RetryCleanup.

## Fix

`AutomationOwnedReferenceCell.closeSnapshot` now checks the cell's closed state after retaining a failed snapshot owner or fallback cleanup scope. When already closed, it immediately invokes the serialized RetryCleanup path. This mirrors the late-cleanup handling already used by Write and rejected writes; callbacks still execute outside cell.mu.

## Regression

Added `internal/runtime/automation_owned_reference_snapshot_close_race_test.go`. It blocks a snapshot Release callback, closes the cell concurrently, then makes the snapshot Release fail. The test verifies the late cleanup triggers another drain and leaves no pending owner/scope.

## Verification

Committed regression coverage. CI/test execution must be confirmed by a runner-backed job; queued jobs that fail before runner allocation do not constitute test results.
