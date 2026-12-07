# 2026-12-07 — partial Begin cleanup order

## Finding

A failed transaction Begin can occur after all source owners have been pinned and some independent snapshots have already been cloned and adopted. The previous failure branches released the remaining source pins before closing prior snapshots, and ranged over the snapshot map when closing prior clones. That did not express reverse acquisition order and could make callback order nondeterministic.

## Fix

In `BeginAutomationOwnedReferenceTransaction`:

- A pin failure now finishes already-acquired source pins in reverse order.
- A snapshot-clone or snapshot-adoption failure closes successfully created snapshots in reverse stable cell-identity order.
- Remaining source pins are then finished in reverse order.
- The currently failing snapshot clone is closed before earlier adopted snapshots when adoption itself fails.

This preserves the separation between transaction-private snapshot cleanup and the original Cell owners. Failed Begin does not consume or close the original Cell values.

## Regression

Added `TestAutomationOwnedReferenceBeginFailureClosesPriorSnapshotsInReverseOrder`. It passes cells in reverse input order, allows the first two snapshots to clone, injects a clone failure for the final identity, and asserts the already-created snapshots close in B-then-A order. It then closes all original cells and verifies their owners remain independently live.

## Commits

- Begin failure unwind fix: `cdc5b38e28e7ba782419307484a1873968e4b3c1`
- Regression test: `e0559e48e4b1849838f1f66bad7e6ccb68026121`

## Verification

No local Go toolchain was run. CI execution has not yet been confirmed. Formatting, compilation, unit tests, race, vet, and native Windows COM behavior remain unverified.

## Next

Inspect the remaining Begin failure edge cases (pin failure after a partial pin set and snapshot adoption cleanup failure), then add a concurrent RetryCleanup test with blocking Release callbacks to prove that detached in-flight owners are not retried twice and reentrant pending work is retained.
