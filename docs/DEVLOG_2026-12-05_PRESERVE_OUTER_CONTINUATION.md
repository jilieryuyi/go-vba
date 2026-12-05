# Preserve outer loop continuation after an inner retry fault

Date: 2026-12-05

## Problem

The closure-composition chain executes inner continuations before outer continuations. However, the procedure-level Resume dispatcher temporarily clears `resumeLoopContinuation` before invoking the saved chain. If an inner continuation faults again and re-registers itself, the new registration can replace the context slot while the suspended outer closure remains only on the active call stack. Returning the error would then leave the next Resume with the inner retry but without the pending outer continuation.

## Change

Updated `pushLoopContinuation` composition so that when a previously composed (inner) continuation returns an error and has re-armed a continuation in the context, the suspended outer continuation is appended behind that newly re-armed chain.

Added `TestPushLoopContinuationPreservesOuterAfterInnerRearmsOnFault`:
- First inner invocation re-arms itself and returns an error.
- Outer continuation must not execute during that failed attempt.
- Second invocation completes the inner continuation, then executes the outer continuation exactly once.
- Expected order: inner, inner, outer.

This is a targeted lifecycle fix while retaining the existing closure API. It is not yet the explicit typed-frame refactor.

## Validation

Committed but not locally executed. GitHub Actions runner allocation has been failing before any job steps; inspect the latest run before treating CI as validation.

## Next

Add a three-level inner/middle/outer regression test, then cover Resume Next and Exit For/Exit Do interactions across a re-armed chain. Only after those lifecycle invariants are pinned should the implementation migrate to explicit continuation frames.
