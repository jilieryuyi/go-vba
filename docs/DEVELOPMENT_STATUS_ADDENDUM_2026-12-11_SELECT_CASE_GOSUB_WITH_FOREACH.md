# Development status addendum — Select Case recovery across GoSub, With and For Each

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_gosub_with_foreach_recovery_test.go`.

The integration test composes three execution contexts:

- A For Each enumerator with two items.
- A With receiver active around the GoSub call.
- A Select Case statement evaluated inside the GoSub target.

The first iteration faults while evaluating the Select Case selector. The procedure-level error handler repairs the divisor and uses `Resume Next`, which must skip the failed Select Case statement rather than re-enter it. The GoSub worker then reaches Return, restoring the caller's With body and the active For Each cursor. The second iteration evaluates the Select Case successfully and exercises the With member write.

Assertions cover exact side-effect counts, enumerator acquisition count, With stack cleanup, GoSub and continuation cleanup, handler cleanup, and procedure-frame restoration.

## Commit

- `21c084b36a82129dacd92bf65b1bc1ae9e6f750d` — combined Select Case / GoSub / With / For Each recovery test.

## Validation

Committed but not locally executed. The most recent Actions runs still report runner jobs as failed with no step list and no log URL. This is insufficient evidence to classify the test as passing or failing.

## Next

- Review the execution engine's continuation snapshot/restore implementation for a concrete production-code defect exposed by the combined control-flow scenarios.
- Add targeted regression coverage only when the expected VBA semantics and state transitions are established.
- Restore a usable CI execution path and run the full suite before treating these tests as verified.
