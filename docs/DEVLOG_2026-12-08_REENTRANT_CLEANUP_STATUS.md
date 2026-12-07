# 2026-12-08 — Reentrant cleanup status during active owned-reference drain

## Regression strengthened

Extended `TestAutomationOwnedReferenceCellCloseDuringRetryDrainsNewOwner` in `internal/runtime/automation_owned_reference_cell_close_during_retry_test.go`.

The existing concurrency regression already blocks the newest pending owner's Release callback, races `AutomationOwnedReferenceCell.Close` with an active `RetryCleanup`, and verifies that the active drain picks up the source owner registered by Close. This pass adds two explicit non-blocking status checks:

- The active Release callback re-enters `RetryCleanupStatus`. It must return promptly with `complete=false` and no error rather than deadlocking on the cleanup mutex it is already executing under.
- An external caller queries `RetryCleanupStatus` while the same cleanup pass is blocked. It must also observe `(false, nil)`, not report a false success.

After unblocking, the test still requires exact reverse-release order `B → A → source`, final status `(true, nil)`, and idempotent Close with no extra Release callback.

## Commits

- `ecf80b04004f8410fdbb84bddeb099eb84aa5ace` — initial status assertions.
- `642974da2ea079666e33281ba3ba41c4d59c9ef6` — gofmt-style rewrite of the regression.
- `39fed993ab3b30c2d466d3dca7f1efd6aa3e3f8f` — declaration-scope correction.

## Verification

The test source is committed but has not been executed. No Windows, Linux, race, or vet pass is claimed. The repository's recent Actions jobs have failed before runner allocation; that is infrastructure evidence, not a source-test result.

## Next

- Add a separate regression for simultaneous external `RetryCleanup` calls while a Release callback is blocked; verify the second caller returns promptly and reports incomplete status.
- Exercise callback re-entry that registers another pending owner while the cell is already closed.
- Obtain actual runner execution before claiming validation.
