# Rollback coverage for partial Host ByRef Stage mutations

## Purpose

A Host adapter may modify its private transaction staging buffer before reporting a Stage error or panicking. Public Host storage should remain unpublished, and a successful Rollback must discard all private staged scalar and array state.

## Changes

- Added deterministic scalar Stage fixture controls: fail on a selected call, panic on a selected call, and optionally mutate private staging state before failure.
- Added a two-argument test in which the second Stage mutates its private buffer and then returns an error. The test checks that Rollback empties the private staging map, Host values remain unchanged, and Commit is never called.
- Added a second-argument Stage panic test with the same partial-mutation behavior. It checks panic cause discoverability and successful rollback.
- Extended array Stage failure coverage so the test adapter writes both staged array data and staged metadata before returning an error. The existing array failure test now verifies Rollback clears both private maps and leaves Host array state intact.

## Commits

- `bc3288204c8cfe6dfffced6af79c6ca77202961e`
- `ba7201c424c46b76b0c8d26efc3989f74433a25e`
- `961848e07b513bdec6233627ffd46b2415818797`
- `3d20734d6977b05c507b600d2e36bde6e3d3c44e`

## Validation

No local Go test execution or inspectable CI runner result is confirmed. These changes are committed test coverage, not a claimed passing test run.
