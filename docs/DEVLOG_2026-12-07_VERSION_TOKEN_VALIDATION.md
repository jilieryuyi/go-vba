# 2026-12-07 — Versioned Host array token validation

## Problem

The public Host array adapter accepted an empty version token from an implementation of `VersionedHostArrayArgumentReference`. An empty token cannot identify a snapshot and cannot be used safely for compare-and-replace. A particularly important case is a successful write that has already changed Host storage but returns an empty new token: callers must not assume the write did not happen or retry it blindly.

## Changes

- Both public versioned-array adapter read paths reject an empty snapshot token with `ErrHostArrayVersionTokenInvalid`.
- Both compare-and-write adapter paths preserve adapter errors, but reject a successful write that returns an empty new token with the same sentinel.
- Added regression tests for an empty read token and an empty token returned after the Host has committed a write. The latter test verifies that the fixture's value and version were in fact advanced before the sentinel was returned.
- Documented the post-write uncertainty semantics in `docs/HOST_ADAPTER.md`.

## Validation

- Source inspection confirms both public adapter variants apply the checks.
- Regression tests are committed.
- A local `go test` run has not been performed in this environment.
- GitHub Actions status is checked separately; a workflow that has no runner/steps is not evidence of a test result.
