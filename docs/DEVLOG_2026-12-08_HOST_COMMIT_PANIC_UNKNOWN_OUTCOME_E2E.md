# 2026-12-08 — End-to-end Host Commit panic and unknown publication outcome

## Regression

Added `TestHostTransactionCommitPanicPropagatesUnknownOutcomeWithoutRollback` to `internal/interpreter/host_procedure_transaction_outcome_test.go`.

This moves beyond testing the transaction scope in isolation. A real VBA procedure is invoked with a transactional Host ByRef argument, stages a mutation, and reaches the Host adapter's Commit. The adapter fixture simulates crossing its publication point (the Host value becomes 11) and then panics with a known cause.

The test asserts:

- The public invocation returns `*HostArgumentTransactionError`.
- The outcome is `commit-outcome-unknown`, with Commit attempted but not reported as successful.
- The original panic cause remains discoverable through `errors.Is`.
- Rollback is never attempted after Commit dispatch because it could overwrite a successfully published Host value.
- Close is still attempted exactly once and succeeds.
- The Host-side value remains 11, demonstrating why the outcome must not be mislabeled as a definite failure or rolled back.

Expected adapter lifecycle: Begin=1, Commit=1, Rollback=0, Close=1.

## Commits

- `0b2e0d09` — add end-to-end Commit panic test.
- `47bee410` — model a panic after the simulated publication point.

## Verification

The regression is committed but has not been executed. No gofmt, focused test, full suite, race detector, vet, or Windows/amd64 result is claimed.

## Next

- Run the focused test on Go 1.23.
- Extend the same public-invocation coverage to panic/error during Stage, Rollback panic, and Close panic while preserving all causes in the outcome.
- Then add a script-level `On Error` interaction test proving that handled procedure errors commit while unhandled errors roll back, without confusing adapter Commit uncertainty with a VBA runtime error.
