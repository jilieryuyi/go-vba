# 2026-12-07 — transaction cleanup acquisition order

## Finding

The deterministic-order change exposed a second ordering issue in private-owner detachment. A transaction snapshot is acquired at Begin; staged replacements are acquired later. The cleanup list must therefore be stored in acquisition order as:

1. snapshots, in stable cell identity order;
2. staged owners, in stable cell identity order.

The existing `closeOwners` walks that list backwards. Keeping staged owners before snapshots would release snapshots first, violating reverse acquisition order even though each group was internally deterministic.

## Fix

`detachPrivateOwnersLocked` now appends snapshots before staged owners. This makes Rollback and conflict cleanup release staged owners first, followed by snapshots, each group in reverse stable identity order. Commit's already-published staged values are detached from the staged map and are not accidentally released.

## Regression

Added `TestAutomationOwnedReferenceRollbackCleanupUsesReverseAcquisitionOrder`. It supplies cells in reverse input order, records callbacks from staged values and begin-time snapshots, and requires:

`staged-B, staged-A, snapshot-B, snapshot-A`

The original cell owners are closed separately after the assertion.

## Commits

- Ordering correction: `2dc18a397b67c0bc9be5d5d05d6175309383c8db`
- Rollback regression: `cdf5db0f16faec01b7ddf20d895648a269597d38`

## Verification

No local Go toolchain was run. CI execution remains unverified; do not infer a passing build or test result from successful GitHub file commits.

## Next

Continue with multi-cell conflict cleanup ordering and deterministic cleanup for transaction-construction failure paths. Then exercise concurrent RetryCleanup while Commit's post-publication callbacks are blocked, checking that detached in-flight owners are never double-released and reentrant pending additions are not lost.
