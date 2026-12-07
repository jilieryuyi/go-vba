# 2026-12-07 — Resume across mixed loop and GoSub nesting

## Change

Added `internal/interpreter/gosub_mixed_loop_resume_test.go`.

The new procedure combines an outer numeric `For`, an inner `Do While`,
and a `GoSub` worker. The worker raises a recoverable error once on each
visit; the procedure handler repairs the condition and uses `Resume` to retry
the faulting statement.

The assertions cover:
- four worker visits and four handler entries;
- correct accumulation using both enclosing loop variables;
- exactly one return to the caller after each successful worker;
- both loops completing their expected number of iterations;
- no leaked procedure, handler, GoSub, or Resume continuation state.

This is a new mixed-control-flow combination, rather than another isolated
With-stack cleanup test.

## Follow-up cleanup

The immediately preceding With lifecycle test file duplicated existing
coverage in `resume_continuation_context_test.go`; it was removed rather
than retaining redundant tests.

## Commits

- `5a1ae5ec604f3b75bd11c741edf847a28675c048` — add mixed-loop regression
- `ded8ae2323da4f2602da40f643b98d0ef40161ac` — correct aggregate expectation
- `782c2f354faabc1b2571a5ad50c9f44d9411abbe` — remove duplicate test

## Verification

Not run locally. Await GitHub Actions execution; queued or pre-runner failures
do not constitute a successful test run.
