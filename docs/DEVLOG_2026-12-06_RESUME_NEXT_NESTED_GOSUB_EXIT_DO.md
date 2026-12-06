# 2026-12-06 — Resume Next followed by nested GoSub Exit Do

## Change

Added `TestResumeNextThenExitDoFromNestedGoSubTargetUnwindsBothFrames` in `internal/interpreter/gosub_resume_next_nested_exit_do_test.go`.

The test exercises a Do While loop that calls an outer GoSub, which calls an inner GoSub. The inner target raises an error; the procedure-level handler executes Resume Next. Execution continues after Err.Raise in the inner target and exits the enclosing Do loop.

Assertions cover the resumed statement, abandonment of both GoSub Return paths, skipping inner/outer target tails and the original call-site continuation, execution after the loop and in the caller, inactive handler state, clean procedure frames, and empty Resume/loop/GoSub continuation state.

## Validation

The regression has been committed but has not yet been confirmed by an allocated CI runner with retrievable logs. No passing test result is claimed.

## Architecture boundary

This is interpreter control-flow/error-recovery behavior. Office integration remains outside the language runtime and is reserved for the Host Adapter to the user's existing Go Office kernel.
