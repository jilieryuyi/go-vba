# 2026-12-08 — Concurrent and reentrant owned-reference cleanup callers

## Regressions added

Extended `internal/runtime/automation_owned_reference_cell_close_during_retry_test.go` with two tests.

### Concurrent RetryCleanup callers

`TestAutomationOwnedReferenceCellConcurrentRetryCleanupIsNonBlocking` blocks the first cleanup pass inside an external Release callback, starts a second `RetryCleanup`, and requires the second caller to return promptly rather than waiting on the callback. The status query during the active pass must report incomplete; after the first pass is unblocked, the Release callback must have run exactly once and status must become complete.

### Reentrant owner registration after Close

`TestAutomationOwnedReferenceCellReentrantRegistrationAfterCloseIsDrained` blocks a pending owner's Release callback, closes the cell concurrently (which queues the current cell owner), then has the active callback register another owned value after Close has returned. Registration must not deadlock or strand the new obligation on an already-closed cell. The active drain must consume all work in the expected order: active callback, reentrant owner, source owner.

These tests exercise the contract implemented by the non-blocking `cleanupMu.TryLock` path and the drain loop's re-check for work registered during external callbacks.

## Commits

- `6e1b8e3377ac3270e610e58b9e6cee9fcd348821` — initial concurrent-caller test draft.
- `b99ef4ac0f51aa723df495b9b12aac56fa80e6ea` — corrected concurrent-caller test.
- `7de4faaf9b46ad08ad8a5df9f490dfb7e29b3ad7` — reentrant registration-after-Close regression.

## Verification

Source changes are committed but not executed. No gofmt, test, race, vet, or Windows/amd64 build pass is claimed. Run the focused file test and full runtime suite on supported runners before treating these regressions as verified.

## Next

- Obtain an actual runner and resolve CI runner provisioning failures.
- Exercise reentrant registration when the newly registered owner's Release itself fails once, ensuring the next retry retains it exactly once.
- Audit the analogous ownership-aware transaction cleanup path for the same late-enqueue and simultaneous-retry guarantees.


## CI follow-up

Push workflows for the test and documentation commits completed with failure, but both Linux and Windows jobs expose no step summaries and no downloadable job logs (job logs endpoint returned 404 BlobNotFound). Therefore no formatting or Go command execution can be confirmed; this remains runner/CI infrastructure failure evidence, not a test result.
