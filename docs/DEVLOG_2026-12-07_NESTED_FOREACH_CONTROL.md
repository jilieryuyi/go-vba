# 2026-12-07 — Nested For Each control-flow targeting

## Change

Added `internal/interpreter/foreach_nested_control_test.go` to verify that `Exit For` inside nested `For Each` loops exits only the innermost loop.

The test runs three outer elements and three inner elements, exits the inner loop at its second element, then verifies that the outer loop continues through all three outer elements. It checks the exact body count, aggregate, post-inner-loop count, and statement after the outer loop.

This complements the nested enumerator error-recovery tests: recovery preserves enumerator identity, while this test verifies loop-control target selection after nesting.

## Commits

- `f69b514daec39c53127914e6291df05863c0aa12` — initial regression test
- `24723e39f274b95b22304b39f9dc9fe1e9c40ea5` — corrected aggregate expectation (135)

## Validation status

The test has not been executed in this session. No local Go toolchain execution is available. GitHub Actions must allocate a runner and report actual test steps before this change can be considered verified. A queued workflow or a pre-runner failure is not a test result.

## Next acceptance work

1. Run focused nested For Each tests and the full interpreter suite on Linux.
2. Run Windows native Automation tests.
3. Add mixed `GoSub/Return` and `With` recovery coverage while an outer enumerator remains suspended.
4. Fix implementation defects only when reproduced by runner-backed tests; avoid speculative runtime changes.
