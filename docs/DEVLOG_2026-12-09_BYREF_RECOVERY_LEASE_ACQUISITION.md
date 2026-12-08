# P10-8 — recovery lease acquisition retry

Date: 2026-12-09

## Defect addressed

P10-7 retained the optional recovery-lease capability, but if the initial lease acquisition itself failed, the task was queued without a release callback and a later retry could proceed directly to `ArgumentReference.Write`. That bypassed the adapter's requested storage pinning exactly when the pin was still unavailable.

## Changes

- Retained the `ArgumentReferenceRecoveryLease` capability on each compensation task, independently of the release callback.
- A retry must acquire the recovery lease before attempting the restore whenever the capability is present and no lease is currently held.
- Failed acquisition and a nil release callback leave the task queued, perform no restore write, and are classified as `acquire_error`.
- A later retry may reacquire the lease and proceed. Once acquired, the release callback remains attached to the task until restore succeeds and release succeeds.
- Panic handling now records the active callback phase: acquisition panic is `acquire_error`, restore panic remains `panic`, and release panic is `release_error`. The `restoreCompleted` marker prevents replaying a restore when release panics.
- Exported `HostByRefCompensationFailureAcquireError` and `HostByRefCompensationFailureReleaseError` from the public package.

## Regression coverage

- Added `TestHostByRefRecoveryLeaseAcquisitionFailureRetriesBeforeRestore`: failed acquisition causes zero writes; after acquisition becomes available, retry acquires, restores once, releases once, and removes the task.
- Updated `TestHostClassByRefFailedCompensationCanBeRetried` to cover the complete real writeback/rollback path where initial recovery-lease acquisition fails and a later retry succeeds.
- Existing release retry test continues to ensure no duplicate restore write.

## Commits

- Retry acquisition before restore: `6d202d2`
- Acquisition lifecycle tests: `b7115ff`
- Public failure-kind constants: `9833214`

## Verification

The associated GitHub Actions run is recorded separately in the development status. A failed workflow conclusion without job steps/logs is not evidence of a source-level failure and is not a passing test result.


## Final review

- Added release-panic regression coverage (`38346a5`).
- Preserved the historical `panic` classification for a panicking restore Write callback while keeping acquire/release phase-specific classifications (`c714426`).
- Latest workflow lookup returned no run; earlier run `48125377388` exposed no steps/logs, so CI verification remains unavailable.
