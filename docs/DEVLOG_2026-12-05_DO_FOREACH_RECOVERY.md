# Do precondition recovery inside For Each

Date: 2026-12-05

## Change

Added two mixed-loop regressions for a Do precondition fault while a For Each enumerator is active:

- `TestOnErrorResumeRetriesDoPreConditionInsideForEach`: plain Resume retries the failed Do condition, enters the body when true, and preserves the active enumerator without recreating it.
- `TestOnErrorResumeNextSkipsDoPreConditionInsideForEach`: Resume Next skips the failed inner Do statement for each current item and allows the outer For Each enumeration to proceed.

Both tests assert the enumerator factory is invoked exactly once and that no stale loop continuation remains after successful completion.

## Validation

The tests are committed but not locally executed. Recent GitHub Actions runs have failed before runner allocation; inspect the latest run before interpreting the result. No passing test claim is made.

## Next

Expand coverage for Resume Next at a Do postcondition nested inside For/For Each, and test repeated condition faults while both inner and outer loop continuations are pending. Only then consider replacing closure composition with explicit typed continuation frames.
