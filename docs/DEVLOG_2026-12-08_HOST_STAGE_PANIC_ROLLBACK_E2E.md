# 2026-12-08 — End-to-end Host Stage panic and rollback

## Regression

Added `TestHostTransactionStagePanicRollsBackAndPreservesCauseEndToEnd` to `internal/interpreter/host_procedure_transaction_outcome_test.go`.

The test invokes a public VBA procedure with a transactional Host ByRef argument. The procedure computes a changed value, then the adapter panics while the interpreter stages the Host writeback.

Assertions cover the full invocation boundary:

- The invocation returns an error and preserves the original panic cause through `errors.Is`.
- The Host value remains at its original value (10).
- Commit is not attempted.
- Rollback is attempted exactly once.
- Close is attempted exactly once.

Expected adapter lifecycle: Begin=1, Commit=0, Rollback=1, Close=1.

This complements the Commit-panic/unknown-outcome regression: a panic before Commit remains safely rollbackable; a panic during Commit must be treated as an unknown publication outcome and must not trigger Rollback.

## Commit

- `8b6c0cb7` — add public-invocation Stage panic regression.

## Verification

The test is committed but not executed. No formatting, focused test, full suite, race, vet, or Windows/amd64 pass is claimed.

## Next

- Add public-invocation coverage for Rollback and Close panic/error aggregation.
- Validate the focused regressions on an actionable Go 1.23 runner.
- Continue script-level `On Error` coverage separately from adapter lifecycle failures.
