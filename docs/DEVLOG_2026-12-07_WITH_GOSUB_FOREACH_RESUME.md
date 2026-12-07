# 2026-12-07 — Resume across With, GoSub, and For Each

## Change

Added `internal/interpreter/with_gosub_foreach_resume_test.go` with
`TestResumeInsideGoSubRestoresWithReceiverAndForEachCursor`.

This combines three execution contexts in one procedure:

- a host-object `For Each` enumerator;
- an implicit member access inside a nested `With` scope;
- a `GoSub/Return` worker with procedure-level error handling.

The first worker invocation faults during the implicit `.Value` assignment.
The handler changes the divisor and uses `Resume`. The failed assignment must
be retried with the same With receiver and current loop item; then GoSub must
return to the statement after the call and the outer enumerator must continue
to the next item.

The test checks the final host-object value, worker and handler counts, return
continuation, one-time enumerator creation, and cleanup of With, GoSub,
procedure, and Resume state.

## Commit

- `34f6696ad83b5b8d80fb1d2bbd205e53a98ddb54` — add combined regression test

## Verification

Not run locally. The GitHub Actions run must allocate runners and execute the
Go test jobs before this test can be marked verified. A workflow failing before
runner allocation does not establish a source or test failure.
