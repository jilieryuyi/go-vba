# Development batch — 2026-12-05

## Forwarded ByRef fixed-length String and RSet

### Change

Added a forwarded ByRef regression in `internal/interpreter/fixed_string_byref_test.go`:

- Caller passes a fixed-width String array element to `Forward(ByRef target As String * 5)`.
- `Forward` passes the same parameter onward to `Assign(ByRef target As String * 5)`.
- `Assign` executes `RSet target = source`.
- The caller verifies the original array element is `"  abc"`.

This specifically exercises the alias chain across two procedure frames and the right-justified assignment path. Existing tests in the same file cover direct ByRef calls to array elements, UDT fields, and UDT-array-element fields.

### Runtime inspection

Inspected the current implementation paths:

- `bindProcedureArgumentValue` resolves ByRef arguments to caller l-value cells.
- Procedure invocation validates declared fixed String width against the target cell.
- `Environment.BindReference` binds the callee parameter name to the original variable cell rather than copying its value.
- Fixed-width normalization remains in `variable.assignValue`.

This is an inspection of source structure, not proof that the new tests pass.

### Commit

- `b1cbbc8208cd3ca48033d7c0b78c05d3b87707e3`

### CI status

The latest run for the preceding UDT ByRef tests (`47538088957`) again failed before any job step appeared. The job-log endpoint returned `404 BlobNotFound`; job metadata still reports empty `steps` and runner ID `0`. The failure cause remains unconfirmed and no test result is available.

### Verification

- No local Go test execution was performed.
- The forwarded ByRef/RSet test is unverified.

### Next

- Restore an Actions run that actually allocates a runner and executes steps.
- Confirm all direct and forwarded ByRef fixed-width tests.
- Then add negative coverage for mismatched fixed-width declarations and additional UTF-16 boundary cases.
