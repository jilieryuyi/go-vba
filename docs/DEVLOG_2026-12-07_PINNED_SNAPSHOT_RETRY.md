# Devlog — retain pinned source owners after Begin unwind failures (2026-12-07)

## Implementation

Updated `internal/runtime/automation_owned_reference.go`:

- Added idempotent `retainPendingOwner` on the owned reference cell.
- When Begin unwinds a partially pinned set, a failed `finishSnapshot()` now transfers the source owner to the cell's retry queue.
- When cloning the current Begin snapshot fails during `snapshotPinned`, the current source owner is retained if final-snapshot cleanup also fails.
- The same retention rule is applied to later pinned owners released while unwinding snapshot-adoption failure.
- Duplicate owner pointers are not queued twice when cell Close and snapshot completion race.

Added `internal/runtime/automation_owned_reference_pinned_finish_snapshot_retry_test.go`:

- Re-enters Cell.Close from the snapshot clone callback.
- Injects a one-shot Release failure when the final active snapshot completes.
- Verifies the source owner remains reachable from the closed cell and RetryCleanup successfully retries it.

## Verification

Changes are committed. CI status is pending/not yet confirmed; no local gofmt, test, race, or vet result is claimed.

## Next

Inspect whether `snapshotPinned`'s clone-cleanup error can itself be retained independently when closing the returned snapshot fails, and audit all callers of `finishSnapshot()` for the same lost-owner pattern. Then run the full Go 1.23 and Windows native Automation suites.
