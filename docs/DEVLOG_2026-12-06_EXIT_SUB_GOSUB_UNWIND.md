# 2026-12-06 — Exit Sub unwinds GoSub and loop error continuations

## Change

Added a source-level interpreter regression for a procedure that enters a GoSub from a For Each body, raises a trappable error in the GoSub target, and executes Exit Sub from the procedure-level error handler.

The test verifies that exiting the procedure:
- abandons the suspended GoSub return address rather than executing Return;
- does not execute the remaining GoSub body or the post-GoSub loop body;
- does not advance into another enumerator item or execute the post-loop statement;
- restores the caller's On Error Resume Next policy so the caller continues;
- leaves no active handler, call frame, or execution-depth state behind.

## Validation status

The test is committed but has not been executed in this environment. The latest Actions run before this change (run 47617113885, commit 78fa472) failed before runner allocation: both Go 1.23 jobs had runner_id=0 and empty steps. This is an infrastructure failure, not evidence that the test passes or fails. The new commit's own Actions run must be inspected before claiming validation.

## Architecture boundary

This is interpreter control-flow work only. GoVBA remains the VBA language/runtime implementation; Office object models continue to be supplied through Host Adapters and the user's existing Go Office kernel is not duplicated.
