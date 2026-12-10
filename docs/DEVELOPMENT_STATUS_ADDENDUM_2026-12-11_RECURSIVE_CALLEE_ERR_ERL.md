# Development status addendum — recursive callee Err.Erl propagation

Date: 2026-12-11

## Change

Added `internal/interpreter/recursive_callee_err_erl_propagation_test.go`.

The regression test creates three recursive activations. The deepest activation disables its local error handler, enters a GoSub worker, and invokes a leaf procedure that raises error 751 on numbered line 100. The error crosses both the GoSub execution path and the procedure boundary before the next activation's handler observes it.

The handler checks:

- `Err.Erl` remains 100, rather than becoming the caller's numbered call line 200.
- `Err.Number` remains 751.
- The handling activation is depth 2.
- `Resume Next` continues with the statement after the failing nested call inside the GoSub worker, executes the worker tail and `Return`, then continues after the GoSub call; no return frame is leaked.
- The two receiving/outer activations complete, the deepest unhandled activation unwinds, and all procedure/recovery frames are restored.

The assertions distinguish the deepest failing activation from the two activations that resume and complete.

## Commit

- `25379830912ab1574745f8bacdebd6019ea30f28` — initial recursive callee Err.Erl regression test.
- `e988de23b086fc2c0cc3583e83b5b3381ad14dcf` — extend the regression through a GoSub worker and its suspended return frame.

## Validation

This test has been committed but has not been executed in this session. Prior Actions runs continue to report failures with missing step details; that is not evidence of a Go test assertion failure or success.

## Next

- Verify recursive handler re-entry and exact error-handler activation counts.
- Exercise the same propagation path with a GoSub frame in the receiving activation.
- Inspect and change production line-selection logic only if a failing test establishes a concrete regression.
