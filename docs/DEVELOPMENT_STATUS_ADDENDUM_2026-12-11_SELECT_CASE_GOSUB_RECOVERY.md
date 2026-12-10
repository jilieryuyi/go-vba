# Development status addendum — Select Case nested GoSub and recovery

Date: 2026-12-11

## Changes

Added `internal/interpreter/select_case_gosub_recovery_test.go`.

### Nested GoSub return order

The test starts an outer GoSub from a selected Case body, then starts an inner GoSub from the outer target. It records the execution sequence and verifies that:

- The inner Return resumes the outer GoSub target.
- The outer Return resumes the selected Case body.
- The Case body continues after the GoSub call.
- Case Else is not executed.
- Procedure and continuation state are restored after completion.

### Resume Next from a GoSub target

The second test enables On Error Resume Next in the caller, enters a selected Case, and calls a GoSub target. The target deliberately references an undeclared identifier between two valid statements. The test verifies that execution continues after the failing statement, Return resumes the Case body, the remaining Case and procedure statements execute, and handler/continuation state does not leak.

The assertion checks that Err.Number is non-zero rather than hardcoding an error number for the undeclared-identifier mapping.

## Commits

- `e37b65319c6d4715356d68d633f003c8d8c807a8` — initial nested GoSub and Resume Next regression coverage.
- `e82ce05de66018d318a167c591f02253955e9ff1` — avoid assuming a specific Err.Number for unknown identifiers.

## Validation

Committed but not locally executed. Earlier Actions jobs failed before runner initialization and exposed no test steps or logs. The current commits must be treated as unverified until a runner executes the tests.

## Next

- Check the latest Actions jobs for runner recovery.
- Add GoSub error-handler and Resume label coverage from inside a selected Case.
- Audit the Select Case/GoSub continuation paths for stale cursor, handler, and loop-continuation state.
