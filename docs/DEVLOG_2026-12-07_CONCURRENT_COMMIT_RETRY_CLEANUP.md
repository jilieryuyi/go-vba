# 2026-12-07 — concurrent RetryCleanup during Commit Release

## Coverage added

Added `TestAutomationOwnedReferenceCommitRetryCleanupDoesNotRaceInflightRelease`.

The test starts Commit on a cell whose superseded owner blocks inside its first Release callback and is configured to fail that first attempt. While the callback is blocked, another goroutine calls `tx.RetryCleanup()`.

The assertions establish:

- Concurrent RetryCleanup returns without invoking Release on the owner already detached and in-flight in Commit.
- The callback count remains exactly one while the first attempt is blocked.
- Commit reports `AutomationOwnedReferenceCommitCleanupError` after the injected failure and retains exactly one pending owner.
- A subsequent RetryCleanup invokes the callback exactly once more and drains the pending obligation.
- The newly committed VT_I4 value and version remain visible.

This test documents the current detach-before-callback ownership boundary: an in-flight owner is owned by the active cleanup pass, not the pending queue. A concurrent retry may find no queued work, but must not double-release the in-flight owner.

## Commit

- Regression test: `6bf0460f10bc874ff80e6ebaeb8d856556a4f20e`

## Verification

No local Go toolchain was run. CI status must be checked independently; do not claim formatting, compilation, unit, race, vet, or native Windows Automation passed without executed steps.

## Next

Add a stronger interleaving test in which a Release callback re-enters Stage/RetryCleanup while a second RetryCleanup runs concurrently. Verify that callback-created rejected candidates and failed in-flight owners are merged without loss and retain reverse-acquisition order.
