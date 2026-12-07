# 2026-12-07 — Nested For Each recovery coverage

## Change

Added `internal/interpreter/foreach_nested_recovery_test.go`.

The new table-driven-by-subtest regression coverage executes nested host-provided For Each loops. Each inner enumerator raises two transient `Next()` errors before yielding its values. Both `Resume` and `Resume Next` are exercised.

The assertions verify:

- the outer provider creates one enumerator for the entire outer loop;
- the inner provider creates one enumerator per outer iteration, not one per retry;
- each inner enumerator retains its position across repeated handler entries;
- all expected inner-loop values are processed exactly once;
- the outer loop continues after each inner loop completes; and
- handler and loop-continuation state is cleared after completion.

## Commit

- Test: `8cb481975753b49f228372960eaed1c254b60b37`

## Validation

The test is committed, but no claim is made that it compiles or passes: this session has no local Go execution, and the recent Actions attempts failed before runner allocation (zero runner ID and no steps). Formatting, focused execution, full Linux tests, race, vet, and Windows Automation remain unverified.

## Next work

After a runner-backed test result is available, extend coverage to mixed nested-loop control flow: inner `Exit For`, `GoSub` return, and `With` scope restoration while an outer enumerator remains suspended.