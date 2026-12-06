# 2026-12-07 — Mixed Versioned Array and Scalar CAS panic recovery

## Coverage gap

The fallback ByRef write-back path already compensates previously committed versioned arrays when a later write fails. Existing tests covered a later array CAS panic and a later scalar CAS conflict, but did not exercise a scalar CAS that publishes its value and then panics after an earlier array has committed.

## Regression

Added `TestHostProcedureScalarCASPanicPreservesEarlierArrayCompensation`.

The scalar fixture mutates its value and advances its version token, then panics before returning the token. The test verifies:

- the scalar's outcome is reported as unknown and is not blindly retried;
- the original panic remains discoverable;
- the earlier array is compensated using its post-commit version token;
- the array's original bounds and metadata are restored;
- the aggregate error reports possible storage inconsistency because the scalar publication outcome is unknown.

## Contract matrix

Updated `docs/HOST_ADAPTER.md` with the mixed Scalar/Array failure scenario.

## Validation

Regression test and documentation are committed. No local Go test execution was available in this session. The latest Actions status must be checked on the resulting HEAD; earlier Actions runs failed without runner steps, so they did not provide a valid compile/test result.
