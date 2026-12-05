# Do condition retry recovery

Date: 2026-12-05

## Change

Hardened the saved loop continuation for both Do preconditions and postconditions.

- A failed precondition retains a retry closure. If the retry faults again, the closure is re-armed before redispatch so the next handler entry can retry the same condition phase.
- A failed postcondition uses the same re-arming behavior. A successful retry that evaluates true continues with the next Do iteration; a false result exits the loop.
- `Resume Next` continues to skip a failed precondition or postcondition without replaying the already completed loop body.
- No Office-kernel dependency was introduced.

## Regression coverage

- `TestOnErrorResumeRearmsDoPreConditionAfterRepeatedFault`: first retry faults again; second retry succeeds; body executes once.
- `TestOnErrorResumeRearmsDoPostConditionAfterRepeatedFault`: postcondition retry faults again; second retry succeeds; the next iteration executes once and terminates.

## Validation

The tests are committed but have not been run locally. GitHub Actions in this repository has recently failed before runner allocation (`runner_id=0`, empty steps), which is infrastructure evidence rather than a Go test result. Do not report the tests as passing until a runner executes them.

## Next

Review continuation composition when a Do condition retry is nested under another loop continuation. Then consolidate the duplicated condition retry/re-arm logic only after the semantics are covered by tests.
