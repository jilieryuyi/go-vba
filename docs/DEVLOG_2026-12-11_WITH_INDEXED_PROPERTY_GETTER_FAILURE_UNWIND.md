# Indexed With receiver failure unwind

Added `TestWithIndexedPropertyGetterFailureDoesNotLeakReceiverScope` to `internal/interpreter/with_statement_test.go`.

The test drives an indexed Property Get through a real class module. The index expression and getter body each have independent counters; the getter deliberately returns a sentinel error before producing its object result.

The regression requires:
- the index expression to execute exactly once;
- the getter body to execute exactly once;
- the original getter error to remain discoverable with `errors.Is`;
- no With receiver, With cell, execution-depth, call-depth, or call-stack state to leak when receiver evaluation fails.

Together with `TestWithIndexedPropertyReceiverEvaluatesIndexAndGetterExactlyOnce`, this covers both the successful and failing indexed Property Get receiver paths.

## Validation

Committed regression tests are not evidence of a passing run. The latest available Actions run has reported failed jobs without step details or logs; rerun and inspect the CI jobs when GitHub exposes diagnostics. No local Go test execution was available during this pass.

## Next

Continue the receiver matrix with nested indexed Property Get chains and ensure failures at each intermediate getter preserve the original error and unwind every acquired object lease.
