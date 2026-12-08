# Partial side effects before a later Optional default failure

Date: 2026-12-08

## Change

Added `internal/interpreter/procedure_optional_default_partial_failure_test.go`.

The test evaluates a side-effecting explicit argument, then a side-effecting first Optional default, then raises an error while evaluating a later Optional default. It asserts:
- the two completed side effects remain observable (sequence = 2);
- the callee body is not entered (ByRef target remains 50);
- the caller's Resume Next handler continues;
- error metadata and procedure-frame cleanup are preserved.

Commit: `a748256c13987b25bea191801dc6b34bcf3e9990`.

This captures ordinary sequential evaluation semantics; it does not introduce transactional rollback of arbitrary VBA side effects.

## Validation

Not compiled or executed. GitHub Actions jobs have not exposed steps or logs.

## Next

Exercise nested ByRef forwarding where the nested callee itself raises after mutating the forwarded parameter, and characterize whether mutations performed before the error are visible to the original caller.
