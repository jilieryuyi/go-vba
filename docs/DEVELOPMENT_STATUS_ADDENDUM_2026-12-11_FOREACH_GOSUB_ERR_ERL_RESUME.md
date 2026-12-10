# Development status addendum — For Each / GoSub Err.Erl recovery

Date: 2026-12-11

## Change

Added `internal/interpreter/foreach_gosub_err_erl_resume_test.go`.

The test exercises source-line tracking through a nested execution path:

- A procedure enters a GoSub target.
- The target iterates a For Each collection.
- A numbered executable statement inside the loop fails because its divisor is zero.
- The procedure-level error handler reads `Err.Erl`, repairs the divisor, and executes `Resume`.
- The interpreter retries the suspended loop-body statement, completes both iterations, returns from GoSub, and finishes the procedure.

Assertions cover the original numbered line (120), the handler activation count, the final loop result, and cleanup of procedure, handler, GoSub, and continuation state.

This is regression coverage; no production behavior was changed because the inspected error propagation path already carries the nested continuation's source line when present.

## Commit

- `2c39c7e04f2ef950dc36b3b6880397174374cfea` — preserve Err.Erl through For Each / GoSub Resume.

## Validation

The test has not been executed in this session. GitHub Actions has previously reported failed jobs without step records, so those runs do not reveal whether tests compiled or ran. A new workflow run should be inspected for runner steps before drawing conclusions.

## Next

- Extend numbered-line checks to recursive procedure calls that cross a GoSub and loop continuation.
- Revisit the runtime line-selection precedence where both an outer statement and a nested continuation carry Erl metadata.
- Make production changes only if a focused test demonstrates incorrect behavior.
