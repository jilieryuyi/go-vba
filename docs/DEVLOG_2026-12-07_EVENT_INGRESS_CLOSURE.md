# Event dispatch stops when ingress closes (2026-12-07)

## Implementation

Updated `internal/interpreter/events.go`:

- Added `classInstance.isEventClosed`, reading the ingress-closed state under `eventMu`.
- Changed `RaiseEvent` snapshot iteration to stop as soon as event ingress is closed, rather than waiting for the object to become fully disposed.

This matters during teardown: `detachWithEvents` closes event ingress before it runs unsubscribe cleanup. A callback already in a stable dispatch snapshot must not cause later snapshot handlers to run after that lifecycle boundary.

## Regression test

Added `TestRaiseEventStopsSnapshotWhenEventIngressCloses` in `internal/interpreter/events_dispatch_test.go`. The first handler closes event ingress by calling `detachWithEvents`; the second handler must not run. The test also verifies that closing ingress alone does not mark the source object disposed.

## Commits

- Implementation: `3ff96cfbfdd9717f91f15bcf0ddde3eaa70c437f`.
- Regression test: `15083fc16c3467f060ccc1367da1cacb26ad1e85`.

## Verification

At the time this note was written, the GitHub Actions push-run lookup returned no run for the test commit. Compilation, unit tests, and race detection remain unverified.
