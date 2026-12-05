# 2026-12-06 — Prevent loop-exit signals crossing procedure boundaries

## Finding

Loop executors consume `Exit For` and `Exit Do` when the matching loop is active. A control-flow signal that reaches the procedure invocation boundary has therefore escaped the procedure that emitted it. Previously, the signal could continue unwinding into the caller and be consumed by an unrelated caller loop.

## Change

- Added `ErrInvalidExitTarget` for an Exit signal that has no matching construct in the current procedure.
- At the procedure boundary, reject escaped `Exit For` and `Exit Do` signals instead of returning them to the caller.
- Added regression coverage for a child Sub containing each loop-exit statement while the caller is itself inside the corresponding loop.
- The tests also assert that procedure and execution frames are restored after the error.

## Validation

The implementation and tests are committed. GitHub Actions execution is still affected by the repository's runner-allocation failures; do not treat the tests as passing until a runner executes them.

## Compatibility boundary

This change keeps loop control local to the procedure that owns the loop. It does not alter the user's separate Go Office kernel or introduce Office-host dependencies into the VBA runtime.
