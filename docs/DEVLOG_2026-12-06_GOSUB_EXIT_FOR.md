# 2026-12-06 — Exit For from a GoSub target

## Change

Added `TestExitForInsideGoSubUnwindsForEachAndSkipsReturn` in `internal/interpreter/gosub_exit_for_foreach_test.go`.

The test calls a GoSub target from inside a procedure's For Each loop. The target executes `Exit For` before its `Return`. Assertions specify the required same-procedure control-flow behavior:

- the active For Each is exited immediately;
- the GoSub tail and Return are not executed;
- the statement following the GoSub call is skipped because the loop is exited;
- execution continues after the loop;
- the caller continues after the procedure returns;
- procedure call/execution frames are cleaned up.

This probes an important boundary: GoSub is an intra-procedure transfer, not a nested procedure activation, so loop-exit signals must unwind the suspended GoSub return address when they leave its loop.

## Validation

The regression is committed but has not been executed in a working Go runner. Wait for an allocated Actions runner and inspect its logs before treating the test as passing.

## Architecture boundary

This remains language-runtime behavior in GoVBA. Office object-model operations continue to be supplied through the Host Adapter and the user's existing Go Office kernel.
