# Session handoff — Class_Terminate panic after child construction (2026-12-08)

## Changes

Code commit: `e53cbd8e9321c215ade4ffb121af697ebf835471`.

Updated `internal/interpreter/context_class_terminate_new_instance_test.go`:

- Added the missing standard-library `errors` import required by the previously added returned-error regression, which uses `errors.New` and `errors.Is`.
- Added `TestEvaluationContextCloseRetainsInstanceCreatedBeforeClassTerminatePanic`.
- The test constructs a child instance from the original object's Class_Terminate callback and then panics with a sentinel error.
- It verifies the panic is surfaced as an error that unwraps to the original payload, both original and child remain registered, the child is not terminated during the original snapshot, and a later Close completes without repeating the spawn callback.

This makes the returned-error and panic paths parallel, while explicitly checking preservation of the panic payload.

## Validation

No local Go compilation, tests, gofmt, race, or vet were executed. CI must be inspected for this exact commit; jobs without an allocated runner and executed steps do not constitute test results.

## Next

- Inspect Static-local storage lifecycle and test mutation/reset during Class_Terminate.
- Test cleanup failure after successful termination and ensure retries do not rerun Class_Terminate or repeat completed releases.
- Validate focused and full Linux/Windows test suites on real runners.

## Architecture boundary

The work remains host-neutral VBA runtime lifecycle behavior. Office object-model integration belongs in a Host Adapter for the user's existing Go Office kernel.
