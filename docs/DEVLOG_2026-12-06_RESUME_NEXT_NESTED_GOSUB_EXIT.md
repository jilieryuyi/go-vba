# 2026-12-06 — Resume Next followed by nested GoSub Exit For

## Change

Added `TestResumeNextThenExitForFromNestedGoSubTargetUnwindsBothFrames` in `internal/interpreter/gosub_resume_next_nested_exit_for_test.go`.

The test creates a three-level control-flow interaction: a For Each loop calls an outer GoSub, the outer target calls an inner GoSub, and the inner target raises an error. The procedure-level handler uses Resume Next. Execution resumes at the statement after Err.Raise inside the inner target, increments a marker, then executes Exit For.

The test asserts that both suspended GoSub Return paths are abandoned, both target tails and post-call continuations are skipped, code after the loop and in the caller executes, handler state is inactive, procedure frames are clean, and Resume/loop/GoSub continuation state contains no stale entries.

## Validation

The regression is committed but has not been executed on an allocated runner with retrievable logs. CI status alone is not considered proof of test execution.

## Architecture boundary

This remains language-runtime error-recovery and control-flow behavior. Office integration remains through the Host Adapter to the user's existing Go Office kernel.
