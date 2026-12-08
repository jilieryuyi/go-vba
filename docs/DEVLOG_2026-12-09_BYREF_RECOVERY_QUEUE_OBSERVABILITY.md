# P10-9 — Recovery Queue task observability

Date: 2026-12-09

## Changes

- Extended the read-only `HostByRefCompensationTask` snapshot with `RecoveryLeaseSupported`, `RecoveryLeaseHeld`, and `RestoreCompleted`.
- The snapshot now distinguishes a legacy adapter (no recovery-lease capability), an adapter whose lease acquisition has not succeeded, a task currently holding a lease, and a task whose restore succeeded but lease cleanup remains pending.
- Updated the retry path to mutate lease-held and restore-completed state under `byRefRecoveryMu`, so task snapshots can safely inspect these lifecycle fields while a retry callback is in progress.
- The public `govba.HostByRefCompensationTask` alias automatically exposes the additional fields without introducing a second representation.

## Tests

- Extended the acquisition-failure test to assert that lease support is known, no lease is held, and restore is incomplete.
- Added `TestHostByRefRecoveryTaskSnapshotExposesLeaseCleanupState`: during a release failure the snapshot must report lease supported, lease held, restore completed, and `release_error`; after release retry the task is removed without another restore write.

## Commits

- Snapshot and synchronized lifecycle state: `2536b18`
- Regression tests: `d3f420a`

## Verification

Workflow lookup for the test commit returned no run at lookup time. No local Go toolchain execution was performed through this GitHub-only workflow. Treat the new code/tests as unverified until CI provides usable logs.


## CI observation

Workflow run `48126255725` reports both Go 1.23 jobs failed, but both job records have no steps and no logs URL. The implementation remains unverified; do not infer a source-level failure or a pass.
