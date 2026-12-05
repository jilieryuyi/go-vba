# 2026-12-05 — Final-location stale transaction conformance

## Change

- Strengthened the external adapter multi-location stale-snapshot test so the competing writer changes the second location in deterministic identity order, after the earlier location has already been staged.
- Added an explicit Commit-attempt counter to the conformance fixture. The regression asserts exactly one Commit attempt, zero published commits, zero Rollbacks, and exactly one Close.
- The earlier location remains at its original value/version while the competing writer's later-location value/version is preserved. This directly detects an adapter that partially publishes an earlier staged location before discovering a later conflict.

## Commit

- `b00f89e2aa7a5fa51db4eb403eb7723918410230`
- Development plan updated in this change.

CI status must be checked separately; no local Go test execution is claimed.