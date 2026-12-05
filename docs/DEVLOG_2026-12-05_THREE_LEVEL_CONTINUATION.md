# Three-level loop continuation recovery coverage

Date: 2026-12-05

## Test fidelity correction

The procedure Resume dispatcher takes the saved loop continuation and clears the context slot before invoking it. Updated the earlier single-level continuation regression test to mirror that lifecycle. This ensures an inner callback that calls `pushLoopContinuation` observes the same empty-slot state as production Resume dispatch.

## Added coverage

- `TestPushLoopContinuationPreservesMiddleAndOuterAfterInnerRearms`: a three-level chain faults and re-arms at the inner level; the next dispatch must execute inner, middle, and outer in that order, exactly once each for the pending middle/outer work.
- `TestPushLoopContinuationPropagatesResumeNextAfterRearm`: the second dispatch passes `skipFault=true`; the re-armed inner continuation and the outer continuation must both receive it.
- Existing single-level regression now explicitly clears the context slot before each dispatch.

## Validation status

The commits are present on `main`. GitHub Actions continues to fail before any job step starts: latest inspected run reports `runner_id=0` and `steps=0`. This is infrastructure/runner allocation evidence, not a test failure or a passing test result. No local Go toolchain is available in this workflow, so execution remains unverified.

## Next

Move from closure-only unit tests to interpreter-level tests that exercise nested Do / For Each recovery with a repeated inner fault, and assert that the outer enumerator advances exactly once per item. Then test nearest-loop Exit semantics and cleanup on normal completion and Resume label.
