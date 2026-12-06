# 2026-12-06 — Exit Function unwinds GoSub and loop error continuations

## Change

Added `TestExitFunctionFromErrorHandlerUnwindsGoSubInsideForEach` as the Function counterpart to the existing Exit Sub regression. The procedure assigns its result, enters a For Each loop, jumps into a GoSub target, raises a trappable error, and exits the Function from its procedure-level handler.

The assertions cover:
- the function's previously assigned return value is preserved;
- GoSub tail and Return are not executed after Exit Function;
- the remainder of the current loop body, subsequent enumerator items, and post-loop code are skipped;
- the caller remains executable and the callee's handler/call/execution state is restored.

## Validation

Committed as a regression test. It has not been executed locally. Recent Actions runs continue to fail before useful runner steps/logs are available; inspect the run for the latest commit before treating the test as verified.

## Compatibility boundary

This extends VBA procedure-control-flow coverage only. Office object models remain outside the language runtime and are provided through Host Adapters to the existing Go Office kernel.
