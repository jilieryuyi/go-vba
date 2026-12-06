# 2026-12-07 — Preserve committed outcome when Host transaction Close panics

## Coverage gap

The transaction lifecycle already had regression coverage for a returned `Close` error after a successful `Commit`. The corresponding panic path was implemented by the same cleanup boundary but did not have an end-to-end assertion that the original panic cause remains discoverable while the published Host value stays committed.

## Regression added

Added two regressions: `TestHostProcedurePreservesCommittedHostValuesWhenClosePanics` and `TestHostArgumentTransactionErrorPreservesRollbackAndClosePanicCauses`.

The test drives a real VBA procedure through the Host ByRef transaction path, lets Commit publish the incremented value, then makes adapter Close panic with a sentinel error. It verifies that:

- the panic cause remains discoverable through `errors.Is`;
- the returned error retains the structured `HostArgumentTransactionError` outcome;
- the terminal state remains `committed`, not rollback-failed or commit-unknown;
- Close is recorded as attempted and failed;
- Rollback is not attempted after a successful Commit;
- the Host value remains published and the adapter lifecycle is exactly Begin/Commit/Close once.

The companion scope-level test forces Rollback to return an error and Close to panic. It verifies that the original VBA failure, Rollback failure, and panic cause all remain discoverable through `errors.Is`, with the structured outcome retaining both cleanup failures.

## Validation

The regression and this development log are committed. The GitHub Actions run for the test commit is queued at the time of writing. No local `gofmt`, `go test`, `go test -race`, or `go vet` execution is claimed; validation must be updated after a runner executes the jobs.
