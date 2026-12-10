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


## Follow-up: panic(nil) during pending cleanup retry

A review found that `PendingObjectReferenceCleanup.Retry` used `recover() != nil` to detect a panic. Under `GODEBUG=panicnil=1`, `panic(nil)` makes `recover()` return nil, which could leave the cleanup handle permanently marked as retrying and its detached batch unavailable.

The retry boundary now uses an explicit completion flag, matching the lifecycle-safe pattern used elsewhere. Added `TestPendingObjectReferenceCleanupRetryRestoresBatchAfterPanicNil`, which verifies that the handle becomes retryable and a subsequent Release succeeds.

Commits:
- `2ce8e2895efa622cab77bc525587609f8d1b27a5` — restore pending cleanup state after any panic, including panic(nil).
- `89bbbcf424ccb079af99918c311346bedcfb5e9f` — add panic(nil) retry regression.

Validation remains pending; no local Go test execution is available, and the repository's Actions runs have not produced usable job logs.


## Extended panic(nil) audit

The same recovery anti-pattern was present in the shared owned-reference close state and Variant pending-cleanup drain state. Both now use explicit completion flags so panic(nil) cannot strand a resource in closing or draining.

Added `TestObjectReferenceCloseStateRestoresRetryAfterPanicNil` to verify the close callback can be retried after panic(nil).

Additional commits:
- `f18e77aeee7659e873d896e426ce22a9c5c7d75c` — make shared close and pending-drain recovery nil-safe.
- `a96a4fe4882439a7fe8fa53d5cce18cc13ce28da` — add close-state panic(nil) regression.


## Verify legacy panic(nil) semantics explicitly

Added `internal/runtime/panicnil_lifecycle_subprocess_test.go`. It reruns the pending-cleanup retry and owned-reference close-state regressions in subprocesses with `GODEBUG=panicnil=1`. This matters because modern Go defaults convert `panic(nil)` into a non-nil runtime panic value; without the subprocess, the regression tests would not exercise the historical `recover() == nil` behavior.

Commit:
- `18690292edf3e354cb664671a4ff292960abdbe0` — add explicit legacy panicnil subprocess coverage.
