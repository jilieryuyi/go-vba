# Owner acquisition drain waits for clone rollback

Date: 2026-12-11

## Regression added

Added `TestOwnerAcquisitionsDoneWaitsForCloneRollbackAfterAdmissionClose` in `internal/runtime/object_reference_owner_clone_rollback_admission_test.go`.

The test exercises the gap between the final successful Retain and completion of the full nested clone transaction:
1. The first nested object acquires an owner-aware lease.
2. A later object's clone callback panics.
3. Rollback enters the first lease's Release callback and blocks.
4. The receiving owner closes admission while rollback is still active.
5. Both `AcquisitionsDone` and `Done` must remain open until rollback completes.
6. After Release resumes, the original provider panic remains observable, the lease is released exactly once, and both drain notifications close.

This directly verifies that the owner token's clone-transaction reservation spans rollback callbacks, not merely individual Retain callbacks.

## Commits

- `12477ee8e45b8e81d9570d22be86c30518bc6b72` — initial regression.
- `db362cf5ef27a87315dfe52142b30e25da1a00f4` — avoid helper-name collision.

## Validation

Not run locally. Recent GitHub Actions runs complete as failures within seconds and expose no job steps or downloadable logs. The test must be treated as unverified until an execution environment provides actual Go test output.
