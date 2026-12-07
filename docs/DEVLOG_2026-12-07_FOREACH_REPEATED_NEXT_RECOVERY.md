# 2026-12-07 — Repeated For Each enumerator failure recovery

## Change

Added `internal/interpreter/foreach_repeated_next_recovery_test.go` to exercise repeated transient failures from the same host enumerator's `Next()` method.

The new regression cases cover both `Resume` and `Resume Next`. Each enumerator fails its first two fetch attempts, then yields three values and reaches exhaustion. The tests assert:

- the original `VBAForEach()` provider is invoked exactly once;
- the same enumerator instance survives both handler entries;
- all three values are processed once, with the expected aggregate;
- the error handler runs exactly twice;
- the enumerator reaches the exhausted state; and
- no error-handler or loop-continuation state leaks after successful recovery.

## Commit

- Test: `73c52c88d20067dad610c80168576a810cee74b6`

## Validation status

No local Go toolchain execution is available in this session. The commit lookup did not yet return a push workflow run. Therefore gofmt, focused tests, `go test ./...`, race, vet, and Windows native Automation remain unverified.

The latest Actions evidence before this change showed both Linux and Windows jobs terminating before runner allocation (`runner_id=0`, no steps, no logs). This is infrastructure evidence only; it does not establish whether the implementation or tests pass.

## Next acceptance work

1. Obtain an Actions run that actually allocates Linux and Windows runners; do not treat pre-step failures as code test results.
2. Execute the focused For Each recovery tests and the full test suite.
3. Extend the recovery matrix to assignment failures and nested enumerators, preserving the current enumerator identity and GoSub/With continuation state.
4. Continue VBA Property Get/Let/Set and Automation dispatch compatibility without adding an Office object model to the runtime.
