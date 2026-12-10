# Public Session stale-version array write-back conflict

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefReDimPreserveVersionConflictDoesNotOverwriteConcurrentArray` to `host_array_argument_value_test.go`.

The test runs through `Session.InvokePublicProcedureWithHostArguments`. VBA takes a versioned array snapshot, performs `ReDim Preserve` and mutates elements. At commit time, the test Host adapter simulates a competing writer: it installs a different array value and metadata under a new version, then returns `ErrHostArrayVersionConflict` without applying the stale VBA candidate.

Assertions verify:
- the conflict error is preserved through the public Session API;
- exactly one atomic Host snapshot occurs;
- no unconditional Host `Write` fallback occurs;
- the concurrent Host version and bounds remain current;
- all concurrent values remain intact, including the original lower bound and shape.

This covers the no-lost-update boundary for versioned Host arrays. It does not claim automatic conflict retry: callers must decide whether to rerun VBA against a fresh snapshot, because replaying a procedure can repeat external side effects.

## Commit

- `de853a8b15cf4a040ebcb42a18395f09e4fb7e72` — stale-version Preserve write-back conflict regression.

## Validation

Committed as a regression test; no local Go execution is available in this workflow. CI runner allocation status must be checked independently; no passing result is claimed.
