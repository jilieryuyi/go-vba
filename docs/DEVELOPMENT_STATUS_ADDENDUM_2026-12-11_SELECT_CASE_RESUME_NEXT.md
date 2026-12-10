# Development status addendum — Select Case and Resume Next boundary

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_resume_next_test.go`.

The new integration test runs a procedure with `On Error Resume Next` and a Select Case whose Case test raises division-by-zero. It verifies the VBA statement-level recovery boundary:

- The selector function executes once before the failing Case test.
- The failing Select Case does not execute either its matching body or Case Else.
- Resume Next advances to the statement following the entire Select Case block.
- The procedure continues and can inspect `Err.Number` (expected VBA error 11).

This covers interaction between Select Case evaluation, error propagation, and procedure-level Resume Next rather than only testing the evaluator in isolation.

## Commit

- `94982d76747db2eb06aa19b91dd4110a50605f3f` — Select Case Resume Next boundary regression.

## Validation

Committed but not executed locally. The most recent workflow jobs still fail before runner initialization and provide neither steps nor logs. No test pass is claimed.

## Next

- Add a handler-label/Resume Next case for a Select Case failure, ensuring the handler is entered once and Resume Next resumes after the whole block.
- Then move coverage to interactions between Select Case and loop exits / nested control-flow blocks.
