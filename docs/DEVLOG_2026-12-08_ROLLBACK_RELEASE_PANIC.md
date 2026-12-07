# 2026-12-08 — Rollback Release panic containment

## Problem

The previous change converted a panic from `CloneAutomationObjectReference` into a clone error, allowing already acquired references to enter reverse-order rollback. However, the rollback loop called each provider's `Close` directly. If that Release callback panicked, it could escape the loop and prevent older acquisitions from being processed. The same issue existed when immediately releasing a malformed partial clone that implemented `Close` but not the full ownership interface.

## Change

- Execute immediate rollback Release callbacks through the existing `runAutomationResourceCleanup` panic boundary.
- A Release panic is represented by `ErrAutomationResourceCleanupPanicked`; if the panic payload is an error, its identity is retained in the error chain.
- Failed/panicked Release callbacks are retained in the existing `AutomationResourceScope`, so `AutomationCloneError.RetryCleanup` can retry them.
- Apply the same containment to malformed partial clone cleanup.

## Regression

`TestCloneOwnedAutomationValueRetainsRollbackReleasePanicForRetry` injects a clone panic in a later array element and a Release panic while rolling back an earlier acquired clone. It checks both panic causes with `errors.Is`, verifies cleanup remains attached, then retries and checks idempotence.

## Verification

Production commit: `863d1d818a85ffe8226a7d8e42a84fe30a131213`. Regression test updates: `14219c7d`, `404d4e1f`, `5462ce8b`, `e8ccd66c`.

No local Go toolchain was run. CI result must be checked separately; do not infer compilation or test success from successful GitHub commits.
