# While condition error recovery

Date: 2026-12-05

## Change

`executeWhile` now records a loop continuation when evaluating the `While` condition raises a runtime error.

- Plain `Resume` retries the failed condition. If it succeeds, execution enters the body exactly once and then returns to normal condition evaluation.
- `Resume Next` skips the failed `While` statement without entering its body.
- If the retried condition fails again, the continuation is re-armed before the error is re-dispatched. A subsequent handler entry therefore retains the condition phase instead of losing the loop.
- The body execution is factored into `executeWhileIteration` so a condition retry cannot replay a completed body.

## Regression coverage

- `TestOnErrorResumeRetriesWhilePreConditionBeforeExecutingBody` repairs a division-by-zero condition in the handler and verifies the body runs once.
- `TestOnErrorResumeNextSkipsWhileAfterPreConditionFailure` verifies that Resume Next skips the loop body and proceeds after Wend.


- Added `TestOnErrorResumeRearmsWhileConditionAfterRepeatedFault`: the first retry faults again, re-enters the handler, and the second retry succeeds; the body executes exactly once.

## Validation

The changes are committed to `main`. GitHub Actions has repeatedly failed before allocating a runner (`runner_id=0`, no steps/logs) in recent runs. No local checkout is available in this session, so gofmt, compilation, interpreter tests, full tests, race, and vet have not been executed. These tests are added but are not claimed as passing.

## Next

Extend the same condition-phase recovery audit to `Do` pre/post conditions and mixed nested `While`/`Do` continuations, especially repeated faults during condition retries.
