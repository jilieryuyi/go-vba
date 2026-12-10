# Development status addendum — Select Case control-flow integration

Date: 2026-12-11

## Changes

Added two interpreter integration regressions:

### Resume Next boundary

`internal/interpreter/select_case_resume_next_test.go` verifies that a failure while evaluating a Case test is attributed to the whole Select Case statement. With `On Error Resume Next`, neither Case body executes and execution resumes at the first statement after `End Select`. The test also checks that the selector side effect occurs once and that `Err.Number` retains division-by-zero error 11.

### Exit For propagation

`internal/interpreter/select_case_loop_control_test.go` verifies that `Exit For` raised from the selected Case body propagates through Select Case and exits the enclosing For loop. It checks the loop variable, the selected-body side effect, and that statements after the Select Case in the exited iteration do not execute.

These are integration tests for the interaction between block execution, error handling, and loop control signals.

## Commits

- `94982d76747db2eb06aa19b91dd4110a50605f3f` — Resume Next boundary.
- `b9a222ab3d457db821bc5494371b1cc350dc81f1` — Exit For propagation.

## Validation

Not executed locally. The latest Actions jobs for the Resume Next commit failed before runner initialization; both Go and Windows jobs had `steps=null` and `logs_url=null`. No passing result is claimed. The loop-control test is newer and its CI result must be checked separately.

## Next

- Cover `Exit Do` propagation from a selected Case body.
- Cover Select Case nested in If and If nested in Select Case.
- Once runner allocation is healthy, run the complete interpreter package and race tests before treating this batch as validated.
