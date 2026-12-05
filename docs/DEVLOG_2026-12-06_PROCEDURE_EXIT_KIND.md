# 2026-12-06 — Procedure exit signals are constrained by procedure kind

## Finding

The procedure invocation boundary consumed matching `Exit Sub` and `Exit Function` signals, but mismatched procedure-exit signals could continue unwinding. This created the same class of scope leak previously addressed for loop-exit signals: a child procedure could potentially affect its caller's control flow.

## Change

- Keep `Exit Sub` valid only for Sub procedures.
- Keep `Exit Function` valid only for Function procedures.
- Accept `Exit Property` for Property Get, Property Let, and Property Set procedures.
- Convert mismatched procedure-exit signals to `ErrInvalidExitTarget` at the invocation boundary.
- Add regression tests for `Exit Function` and `Exit Property` inside a Sub, including execution-frame restoration checks.

## Validation

The source and regression tests are committed. GitHub Actions has historically failed before allocating a runner (`runner_id=0`, no steps); this change is not considered test-passing until the workflow actually executes.

## Architectural boundary

This is VBA interpreter control-flow semantics only. It adds no Office object model or document-kernel implementation and preserves the future adapter boundary to the user's existing Go Office kernel.
