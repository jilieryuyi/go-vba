# Development status addendum — explicit disposal racing the final reference lease

Date: 2026-12-09

## Change

Added \`class_explicit_dispose_reference_lease_race_test.go\` with two deterministic interleaving tests.

Both tests start explicit \`EvaluationContext.ReleaseObject\` and block inside an owned field object's \`Close\` callback. While the explicit disposal owns the teardown, the final Reference Lease is closed from the test goroutine.

### Successful teardown

Verifies the lease decrement is committed while explicit disposal is active, the instance is not reported disposed prematurely, and the outer disposal completes exactly once.

### Failed teardown and retry

The first owned-object \`Close\` returns a transient error after the concurrent lease decrement. Verifies that:

- The reference count remains zero; the lease decrement is not repeated.
- The lease is closed because the explicit disposal attempt owned teardown at the time.
- The instance and failed Environment remain available for explicit retry.
- A second \`ReleaseObject\` completes cleanup without another reference decrement.
- Repeated lease close does not trigger another cleanup attempt.

## Validation

Committed to \`main\`. No local Go test or race-detector execution is claimed in this session. CI results must be checked for the new commit.

## Next

Expand the same interleaving to a real VBA class with \`Class_Terminate\`, and verify the terminator remains one-shot when the concurrent lease decrement coincides with a failed resource cleanup.
