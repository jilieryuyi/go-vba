# Loop continuation composition order

Date: 2026-12-05

## Change

Added `TestPushLoopContinuationComposesInnerBeforeOuter`.

The test pins the ordering invariant of `pushLoopContinuation`: a nested (inner) loop continuation is registered first and must execute before the outer loop continuation. If the inner continuation fails, the outer continuation must not run prematurely.

This is a narrow invariant test for the existing closure-based implementation. It does not claim to solve continuation re-arming across a repeated fault.

## Refactor note

A proposed consolidation of the For and For Each body paths into the generic resumable-loop helper was reverted. The helper's existing exit-signal consumption semantics are designed around Do/While and cannot be substituted into For/For Each without preserving the nearest-loop `Exit For` boundary. The revert is intentional; no behavior change from that experiment remains in the source.

## Validation

Committed but not locally executed. CI runner allocation remains an external validation blocker; no passing test claim is made.

## Next

The next refactor should replace the opaque composed closure with an explicit continuation stack/frame model. It must preserve:
- innermost-to-outermost execution order;
- nearest-loop Exit For/Exit Do handling;
- outer continuation retention when an inner retry faults and re-arms;
- exact enumerator identity across For Each recovery;
- cleanup on Resume label, procedure return, and successful completion.
