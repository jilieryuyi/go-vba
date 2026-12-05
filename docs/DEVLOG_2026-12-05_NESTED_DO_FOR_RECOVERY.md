# Nested Do/For continuation regression

Date: 2026-12-05

## Change

Added a cross-loop regression for a Do postcondition fault inside an active For loop.

`TestOnErrorResumeComposesDoPostConditionInsideFor` verifies that:

- The Do body completes before the postcondition raises an error.
- Plain Resume retries the postcondition rather than replaying the completed body.
- A true retried postcondition starts the next Do iteration.
- When the Do loop exits, the suspended outer For advances and completes normally.
- The handler runs once and no stale loop continuation remains after successful execution.

This adds a mixed Do-postcondition/For continuation case to the existing nested For/While, Do/While, and nested For Each coverage.

## Validation

The regression is committed but has not been executed locally. GitHub Actions has repeatedly failed before runner allocation (`runner_id=0`, `steps=[]`). Treat this as an unverified test until an actual runner executes it.

## Next

Continue the mixed-loop matrix with Do precondition inside For Each and Resume Next at nested condition boundaries. Then consider a typed continuation-frame representation; avoid a broad refactor until the cross-loop semantics are executable as regression tests.
