# 2026-12-07 — Mixed Array/Scalar rollback continuation

## Regression gap

The fallback Host ByRef path already continued compensating earlier locations after a rollback failure, and array-only tests covered multiple compensation conflicts. The mixed Array/Scalar sequence lacked a regression proving that a failed Scalar compensation cannot prevent restoration of an earlier Versioned Array.

## Regression added

Added `TestHostProcedureMixedArrayScalarRollbackContinuesAfterScalarCompensationFailure`.

The scenario commits an Array and a Scalar, then the next Scalar publishes and panics before returning its version token. During reverse compensation, the committed Scalar's CAS compensation returns a version conflict. The test asserts that:

- the third Scalar is reported as an unknown commit outcome and is not retried;
- the second Scalar compensation failure is retained;
- rollback diagnostics are ordered in reverse commit order;
- the earlier Array compensation still runs with its post-commit token and restores its original value and bounds;
- the aggregate error preserves both the primary panic and compensation failure;
- Host storage is marked potentially inconsistent because two Scalar locations remain changed/unknown.

## Documentation

Updated the Host Adapter regression matrix to include this mixed failure sequence.

## Validation

Code and regression coverage are committed. No local Go test execution was performed in this session. CI status on the resulting commit must be checked independently; prior workflow failures had no runner steps and are not evidence of a Go test failure or success.
