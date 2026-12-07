# Devlog — Variant snapshot conversion cleanup recovery (2026-12-07)

## Change

Audited `SnapshotAutomationVariantResult`. It obtains an independently owned Automation snapshot and then converts it to a language-level Variant. If conversion fails, the old path called `CloseOwnedAutomationValue(snapshot)` directly. A failed native Release at that point had no surviving owner or retry entry point.

Added `AutomationOwnedValue.retainSnapshotCleanup`:

- Builds a cleanup scope for the snapshot's explicitly owned COM leaves.
- Attempts immediate cleanup.
- On failure, transfers the still-pending scope to the source owner's `pendingCleanup`.
- Reuses `RetryPendingCleanup` / `Close` for recovery.

`SnapshotAutomationVariantResult` now routes conversion-failure cleanup through this helper.

## Regression coverage

Added `automation_owned_value_variant_conversion_retry_test.go`, injecting a one-shot Release failure and verifying that the pending scope remains attached to the owner and succeeds on retry.

## Verification

The latest GitHub Actions records still show jobs ending before runner assignment (runner ID 0, no steps). No passing CI result is claimed. New test source is gofmt-shaped; full Go test, race, and vet runs remain pending a functioning runner or local execution.

## Next

Continue auditing result conversion and adoption boundaries, especially `AdoptAutomationVariantResult` where no owner exists yet to receive failed cleanup, and define an error-owned cleanup contract for failed adoption.
