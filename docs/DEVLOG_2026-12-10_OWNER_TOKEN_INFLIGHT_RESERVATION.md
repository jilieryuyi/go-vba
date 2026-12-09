# Development log — owner-token in-flight retain reservations

Date: 2026-12-10

## Change

Extended the ownership audit to the race between Environment teardown and a Host retain callback.

Previously, the owner token only counted a lease after the Host callback returned. If teardown called `CloseAdmission` while that callback was blocked, the token could appear drained and close `Done` before the Host returned a newly acquired lease. The later lease would then need an out-of-band rollback.

The token now tracks in-flight retain reservations:

1. Runtime reserves an acquisition before calling token-aware or legacy Host retain code.
2. `CloseAdmission` closes admission to new operations but includes in-flight reservations in its outstanding count; `Done` cannot close while a callback is still running.
3. If the callback returns after admission has closed, the lease is temporarily registered with the token and returned with `ErrObjectReferenceOwnerClosed`. The clone transaction rolls it back through the tracked lease, so a failed rollback remains visible to token drain and retry.
4. A retain callback that returns no lease or panics cancels its reservation and allows drain notification to complete.

This preserves the existing teardown policy: operations that finish acquisition after admission closes are rejected and rolled back, rather than being published into a closing Environment.

## Regression coverage

- Updated `TestCloneOwnedObjectReferencesForRollsBackLeaseWhenAdmissionClosesDuringRetain` to assert the in-flight reservation is counted.
- Added `TestOwnerTokenWaitsForInFlightRetainAcrossAdmissionClose`: blocks Host retain, closes admission, verifies `Done` remains open, then verifies the late lease is rejected, released once, and the token drains.

## Commits

- `df1ee561` — add in-flight owner retain reservations.
- `a251da2e` — reserve token before Host retain callbacks.
- `494c2be3` — initial in-flight reservation regression.
- `68c7d738`, `500c9db0`, `d6522be4` — reject late retain completion and preserve rollback.
- `e56b9724`, `bb4fb1be`, `f8ac1503` — update and refine concurrency regressions.
- `0c92fb15` — clarify owner-token lifecycle contract.

## Validation

No local Go test, race, vet, or gofmt result is claimed. This batch is committed but awaits a successful CI runner.

## Next

Review whether Environment.Close must explicitly wait for token drain or whether dispatch/operation admission already excludes every retain callback. Verify all clone entry points use the reservation helper, including compatibility paths, and add race tests for callback panic/error while admission closes.
