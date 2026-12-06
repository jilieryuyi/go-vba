# Host transaction lifecycle state and cleanup idempotency

Date: 2026-12-07

## Changes

- Hardened rollback context construction: a nil scope context now falls back to context.Background before detaching cancellation for cleanup.
- Added lifecycle regression coverage for every non-active transaction state. finish must never issue Rollback after a terminal/commit-attempted state, must Close exactly once, and must remain idempotent when called repeatedly.
- Added an active-scope test proving finish performs exactly one Rollback and one Close across repeated calls.
- Added a nil-context rollback test.

## Validation

Changes are committed but no local Go toolchain execution is available in this workflow. CI status must be inspected; do not infer passing tests from successful commits.
