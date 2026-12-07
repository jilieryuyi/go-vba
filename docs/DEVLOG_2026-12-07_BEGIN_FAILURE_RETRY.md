# Devlog — preserve failed cleanup after partial Begin (2026-12-07)

## Implementation

Updated `internal/runtime/automation_owned_reference.go`:

- Consolidated cleanup of snapshots accumulated before a later Begin snapshot fails.
- Cleanup still runs in reverse deterministic cell order.
- If closing a private snapshot fails, its `AutomationOwnedValue` is transferred to the corresponding source cell's pending cleanup queue.
- The caller can recover the failed Release through the existing `cell.RetryCleanup()` path even though Begin returns no transaction.

Added `internal/runtime/automation_owned_reference_begin_failure_retry_test.go`:

- Injects a clone failure on a later cell.
- Injects a one-shot Release failure while Begin unwinds an earlier private snapshot.
- Verifies the failed snapshot owner remains reachable from the source cell.
- Retries cleanup and verifies the pending obligation is removed.

## Verification status

The implementation and regression test were committed. No local Go test execution or CI result is available in this session; compilation, formatting, race, and vet status remain unverified.

## Follow-up

Audit the other partial-Begin unwind path: pinned source owners whose `finishSnapshot()` returns an error. Then add tests for cleanup failures during the failing snapshot's own clone/unwind, not only snapshots already installed in `tx.snapshots`.
