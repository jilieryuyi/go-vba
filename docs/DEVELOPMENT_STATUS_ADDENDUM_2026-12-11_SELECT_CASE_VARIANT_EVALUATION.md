# Development status addendum — Select Case evaluation and Variant comparison

Date: 2026-12-11

## Changes

Added two interpreter integration test files.

### Evaluation order

`internal/interpreter/select_case_evaluation_order_test.go` verifies:

- The selector function is evaluated exactly once.
- Comma-separated Case tests are evaluated in source order.
- Once a test matches, later tests are not evaluated.
- Only the selected body runs; Case Else is skipped.

### Variant numeric comparison

`internal/interpreter/select_case_variant_comparison_test.go` verifies that Select Case uses the runtime's shared Variant comparison semantics for representative numeric coercions:

- Long selector compared with a Double Case value;
- Boolean True compared with numeric -1;
- Empty compared with numeric zero.

The tests exercise parsed VBA procedures through `EvaluationContext`, not only the runtime comparison helper.

No production code change was required in this increment: `executeSelect` already evaluates the selector once, short-circuits after a match, and delegates matching to `runtime.CompareValues`.

## Commits

- `8550fe2fa0c8c58ddea1a8fc2ba91c1b6a5b9496` — evaluation-order regressions.
- `3cbc53650651c45c120e93cdd110fe2dfc9048cf` — Variant numeric comparison regressions.
- `961eec0718455b2c3c200609b8e34ab6f208f83d` — evaluation-order handoff.

## Validation

The tests have not been executed locally. Actions runs for recent commits continue to fail before runner initialization: Linux and Windows jobs report `steps=null` and `logs_url=null`. No source-level compiler or test output is available, so no passing result is claimed.

## Next

1. Validate these tests on an initialized Go 1.23 runner; correct any syntax/semantic fixture issues revealed by execution.
2. Add error-path tests for selector and Case-test evaluation failures.
3. Cover Null and Error Variant behavior in Select Case according to VBA's documented error propagation and comparison rules.
4. Continue from Select Case into broader control-flow conformance rather than extending test-only work indefinitely.
