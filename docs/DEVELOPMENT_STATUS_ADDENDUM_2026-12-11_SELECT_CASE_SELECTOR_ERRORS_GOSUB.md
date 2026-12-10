# Development status addendum — Select Case selector failures inside GoSub

Date: 2026-12-11

## Changes

Added two interpreter integration tests:

- `internal/interpreter/select_case_gosub_selector_error_test.go`
- `internal/interpreter/select_case_gosub_selector_handler_test.go`

### Resume Next policy

The first test enables `On Error Resume Next` and evaluates a Select Case selector that divides by zero inside a GoSub target. It verifies that the failed Select Case is skipped as one statement, neither Case body executes, the GoSub target continues after End Select, Return restores the caller, and the caller continues after the GoSub call.

### Label-based handler policy

The second test configures `On Error GoTo Failed`. The selector failure transfers control to the procedure-level handler, which executes `Resume Next`. The test checks that the nested GoSub continuation is restored, the worker's statements after Select Case run, and Return resumes the original caller position.

Both tests check handler, GoSub, continuation, retry, loop, and procedure-frame cleanup.

## Commits

- `39dca723621eb2a9d9b913548a9259c86fc7e513` — Resume Next selector failure.
- `e4464308b4aec055aac044ce9f78ef311f8d1b01` — label-based handler recovery.

## Validation

Committed but not locally executed. Recent GitHub Actions jobs continue to fail before exposing runner steps or logs. This does not establish a source-level test failure or a passing test result.

## Next

- Exercise Case expression failures with nested loop continuations and active With receiver state.
- Add a direct regression test for error-handler transfer when the handler label is missing in the current nested execution frame.
- Diagnose runner provisioning independently; do not infer test outcomes from jobs that never start.
