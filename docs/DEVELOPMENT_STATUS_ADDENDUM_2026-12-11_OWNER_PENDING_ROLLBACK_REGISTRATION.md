# Owner acquisition drain waits for pending rollback registration

Date: 2026-12-11

## Regression added

Added `TestOwnerAcquisitionsDoneWaitsForPendingRollbackRegistration` in `internal/runtime/object_reference_owner_pending_rollback_registration_test.go`.

The test drives a nested clone transaction through this sequence:
1. The first object acquires an owner-tracked lease.
2. A later object panics during cloning.
3. Rollback starts releasing the earlier lease and blocks.
4. Owner admission closes while rollback is in progress.
5. The rollback Release resumes but fails, producing a retryable pending-cleanup handle.
6. The clone transaction registers that handle before its clone reservation ends.
7. `AcquisitionsDone` closes only after registration; `Done` remains open while the failed Release is outstanding.
8. `RetryPendingCleanups` succeeds, drains the final owner lease, and closes `Done`.

The test also checks that the surfaced panic retains both the original clone panic and the rollback Release failure, and that Release is attempted exactly twice (initial failure plus one retry).

This complements `TestOwnerAcquisitionsDoneWaitsForCloneRollbackAfterAdmissionClose`: the earlier test covers an in-flight rollback that eventually succeeds immediately; this one covers rollback that fails and transfers retry responsibility to the owner registry.

## Commit

- `bebe1cbf5a0fbb7f700913db33ddba1df580c15e` — initial pending rollback registration regression.
- `8cd5a84d153f7130f4a98805d3ff266e0aede3ca` — correct the test lease source type.
- `d4db990b6ce7816ab0adea3fa0188874554fe5f4` — normalize the fixture formatting.

## Validation

Not run locally. The repository's recent GitHub Actions runs are failing without populated job steps or downloadable artifacts. This regression remains unverified until Go test output is available.
