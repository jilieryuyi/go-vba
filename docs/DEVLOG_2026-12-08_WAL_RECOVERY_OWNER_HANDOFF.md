# Cross-handle recovery owner handoff and stale-worker fencing

Date: 2026-12-08

## Scenario

Two independently opened WAL registry handles share one durable operation journal. Recovery owner 1 acquires lease epoch 1 and blocks inside the Host publisher. A simulated supervisor reclaims the stale lease marker; owner 2 acquires epoch 2 through a separately opened lease-store handle and commits through the second WAL registry handle. Owner 1 is then resumed and attempts to commit its delayed result.

## Regression coverage

Added `host_argument_transaction_recovery_coordinator_lease_wal_test.go` with `TestRecoveryCoordinatorLeaseFencesDelayedOwnerAcrossWALHandles`.

The test asserts:

- Both WAL handles observe the same durable operation state.
- Owner 1 receives epoch 1 and reaches the publisher before handoff.
- Owner 2 receives epoch 2 and observes epoch 2 already published before its publisher executes.
- Owner 2 commits the authoritative result through the second WAL handle.
- When owner 1 resumes, its exact-epoch transition is rejected as stale.
- Owner 1 re-reads and returns the epoch-2 committed resolution rather than overwriting it.
- The final WAL state and lease counter both remain at epoch 2.

## Important scope

The test deliberately simulates premature or incorrect supervisor reclamation while the former worker is still delayed. This is an adversarial fencing test, not an endorsement of reclaiming a lease while its owner may still be alive. The production cleanup API still requires independently verified owner termination. Host-side adapters exposed to writers outside this lease protocol must enforce their own fencing checks; a registry fence alone cannot undo an external Host write that was already accepted.

## Validation

The regression source is committed. Go formatting and test execution have not been run locally. GitHub Actions has repeatedly failed before runner allocation with empty step arrays; do not claim this test passes until a runner executes it.
