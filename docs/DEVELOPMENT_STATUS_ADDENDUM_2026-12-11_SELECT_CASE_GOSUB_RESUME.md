# Development status addendum — Select Case GoSub Resume semantics

Date: 2026-12-11

## Changes

Added two interpreter integration tests:

- `internal/interpreter/select_case_gosub_resume_label_test.go`
- `internal/interpreter/select_case_gosub_resume_retry_test.go`

### Named Resume from a GoSub error handler

A selected Case calls a GoSub target that raises a VBA error. The procedure-level handler performs `Resume Recovery`; the recovery label returns from the active GoSub. The test checks that execution resumes after the original GoSub call inside the selected Case, does not enter Case Else, completes the Select Case block, clears Err metadata, and leaves no procedure or continuation state behind.

### Resume retry from a GoSub error handler

A selected Case calls a GoSub target whose assignment initially divides by zero. The handler repairs the divisor and executes bare `Resume`. The test verifies that the faulting assignment is retried, the worker continues, Return resumes the Case body, and the remaining Case/procedure statements execute exactly once.

## Commits

- `d6d7e829dce21331f85ccd9d9df6488d0eae0013` — named Resume label recovery.
- `4f408b03c82633a05c494bdc079a5cfa7d34d229` — Resume retry semantics.

## Validation

Committed but not locally executed. Previous workflow jobs failed before runner initialization and returned no step logs. These new tests remain unverified until CI can actually run them.

## Next

- Verify Resume Next and named Resume when the failing operation is nested inside a Case body rather than a GoSub target.
- Test errors raised by a Case test expression while an outer GoSub frame is suspended.
- Inspect CI runner provisioning separately from source-level test outcomes.
