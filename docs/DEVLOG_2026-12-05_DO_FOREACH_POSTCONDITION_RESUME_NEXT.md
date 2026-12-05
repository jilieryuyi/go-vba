# Resume Next at a nested Do postcondition

Date: 2026-12-05

## Change

Added `TestOnErrorResumeNextSkipsDoPostConditionInsideForEach`.

The test raises a division error while evaluating a Do postcondition after the body has completed, with the Do nested inside an active For Each enumerator. It verifies that Resume Next:

- Does not replay the completed Do body.
- Skips the failed Do postcondition/loop phase.
- Returns control to the outer For Each so the next item is processed.
- Does not recreate the enumerator.
- Leaves no stale loop continuation after completion.

Expected execution is one body execution and one handler entry for each of the two enumerated items.

## Validation

The test is committed but has not been run locally. GitHub Actions failures seen in this workstream have occurred before runner allocation (`runner_id=0`, empty steps); no passing test claim is made.

## Next

Test repeated faults during an inner condition retry while an outer For Each continuation is suspended. Then audit continuation ordering and stale-frame cleanup before introducing explicit typed frames.
