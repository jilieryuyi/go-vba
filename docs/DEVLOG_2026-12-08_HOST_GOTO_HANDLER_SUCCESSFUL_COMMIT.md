# 2026-12-08 — Host transaction commits after GoTo / Resume Next

## Regression

Added `TestHostTransactionCommitsAfterCalleeGoToHandlerResumeNext` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.

The public VBA procedure enables `On Error GoTo Handler`, changes a transactional Host ByRef argument, encounters an unknown identifier, transfers to its handler, executes `Resume Next`, and returns normally.

The test verifies that a handled procedure-local VBA error does not force a Host rollback: the staged ByRef value is committed, with Begin=1, Commit=1, Rollback=0, Close=1.

This complements the existing Resume Next success case and the separate tests proving that a subsequent Host Commit failure remains visible outside the VBA handler.

## Commits and verification

- `6800d11b` — initial regression.
- `4403c566` — remove an unnecessary assertion; keep the test focused on transaction outcome.
- Committed but not executed. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
