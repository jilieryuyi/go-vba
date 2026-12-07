# 2026-12-07 — Resume retry inside nested For Each GoSub

## Change

Added `TestResumeRetryInsideGoSubPreservesNestedForEachCursors` to
`internal/interpreter/foreach_nested_control_test.go`.

The procedure executes two nested `For Each` loops and invokes a GoSub worker
for each inner item. The worker raises an error on its first pass through a
guarded statement. The procedure-level handler changes the guard and executes
`Resume`, so execution retries the faulting statement in the suspended GoSub
target and must then execute `Return` to the exact inner-loop continuation.

Assertions verify:
- four worker entries and four handler invocations;
- all four GoSub calls return to the following statement;
- aggregate of outer and inner loop variables is 66;
- the procedure reaches completion;
- procedure frames, GoSub frames, handler state, and Resume continuations are
  cleared after completion.

The worker-entry count is four: Resume retries the failed guarded statement,
not the preceding increment.

## Commits

- `de70a84eab67b010e83a2113aafb2282aa2913a7` — add nested GoSub Resume test
- `2d6b3fb6979801974e5b379e7c121d4f86f5adbf` — correct worker-entry expectation

## Verification

Not executed locally in this session. The repository's GitHub Actions jobs
must allocate runners and execute the Go test steps before this regression can
be considered verified. A runner-allocation failure is not a test result.
