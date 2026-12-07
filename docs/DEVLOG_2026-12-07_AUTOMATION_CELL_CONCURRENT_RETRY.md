# 2026-12-07 — Serialize concurrent Automation ByRef cell cleanup retries

## Coverage

Added `TestAutomationOwnedReferenceCellConcurrentRetrySerializesRelease` in `internal/runtime/automation_owned_reference_cell_concurrent_retry_test.go`.

The test first creates a retained cleanup obligation through an injected transient Release failure. It then blocks the next Release callback while a second goroutine calls `RetryCleanup`.

The assertions establish that:

- the second retry cannot enter or finish while the first cleanup callback is active;
- after the first pass succeeds, the waiting pass observes an empty queue rather than releasing the same owner twice;
- the owner receives exactly two Release attempts (the initial failure and one successful retry);
- both pending owner and resource-scope queues are empty afterward; and
- an additional retry is idempotent.

This exercises the cell-level `cleanupMu` contract independently of the transaction-level retry serialization tests.

## Verification

The test is committed as regression coverage. GitHub Actions has repeatedly failed before allocating runners for this repository; until a workflow exposes executed Go steps, do not claim this test or the package suite passed.
