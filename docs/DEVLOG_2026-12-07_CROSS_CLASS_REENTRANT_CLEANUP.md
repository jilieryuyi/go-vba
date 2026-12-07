# Cross-class cleanup callback reentrancy

Date: 2026-12-07

## Regression coverage

Added `internal/runtime/automation_owned_reference_cross_class_reentrant_cleanup_test.go`.

Two callback directions are exercised:

1. An OwnedValue cleanup callback enqueues an `AutomationCloneError` cleanup obligation while `RetryCleanupStatus` is executing.
2. A clone rollback cleanup callback transfers an OwnedValue obligation into the transaction queue through `retainPending`.

For each direction the test verifies:

- The callback does not deadlock while the cleanup pass holds its serialization lock.
- The newly enqueued obligation is not executed recursively in the same detached batch.
- The first pass reports incomplete even though its original detached batch succeeded.
- A subsequent retry executes the newly queued opposite-class obligation exactly once.
- The transaction reports complete only after both classes are drained.

## Production assessment

The shared sequence and detached-queue merge introduced in the preceding change already support both callback directions. This batch adds focused regression coverage rather than changing production code without evidence of a defect.

## Validation

No local Go toolchain execution was available. CI runner-backed compile, unit, race, and Windows Automation checks remain required.
