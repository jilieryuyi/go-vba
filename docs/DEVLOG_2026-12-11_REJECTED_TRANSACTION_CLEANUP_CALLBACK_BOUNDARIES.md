# Rejected transaction cleanup callback boundaries

## Additional defects

A follow-up review found that the cleanup-owner retry callback still compared interface values directly. An adapter may provide a transaction whose dynamic value is not comparable, making that comparison panic. Error formatting also called the original error's `Error()` method while holding the cleanup state mutex. Finally, a cleanup owner that invoked its callback before registration returned could bypass the transfer-in-progress guard.

## Changes

- Removed the remaining transaction interface equality check; successful Close discharges the retained obligation directly.
- Snapshot error values under lock and format them after releasing the lock.
- Guard owner-driven cleanup against both active Close and active ownership registration.
- Recover panics from cleanup-owner registration and restore caller ownership when registration fails.
- Added regressions for reentrant error formatting, owner registration panic, and early invocation of the registered callback.

## Contract

Cleanup owners must queue callbacks and invoke them only during owner teardown, after registration has returned. GoVBA still defensively rejects early callback execution while transfer is in progress.

## Validation

Changes and regression tests are committed. No local test execution is claimed; the associated GitHub Actions run is the authoritative pending validation.
