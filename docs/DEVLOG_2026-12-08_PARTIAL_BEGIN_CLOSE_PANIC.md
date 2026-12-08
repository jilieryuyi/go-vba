## 2026-12-08 — partial Begin handle Close panic

Added `TestHostProcedureRetainsPartiallyInitializedTransactionWhenClosePanics`
in `internal/interpreter/host_procedure_transaction_test.go`.

The test covers the combined failure path: Begin allocates and returns a
transaction handle together with an initialization error; the caller must not
Rollback that partial handle; its first Close panics; EvaluationContext retains
the cleanup obligation; and context teardown retries Close successfully.
Assertions preserve both the original Begin error and the Close panic cause,
verify Begin/Rollback/Close counts of 1/0/2, and confirm Host values remain
unchanged.

The test uses a wrapper transaction that panics only on its first Close, then
delegates to the underlying fixture. It does not claim to validate a production
adapter.

Implementation/test commit: `5872575680ea386ee96a3184eedea7efd52e5f73`.
Formatting follow-up: `1177a6ef25a7391a429efa53032d2035bd9e43f8`.

Validation: workflow lookup returned no push run for this commit. No gofmt,
focused test, full suite, race, vet, or Windows Automation pass is claimed.

Next: extend Begin cleanup coverage to the recoverable BeginOperation path and
verify that cleanup ownership is retained when the operation coordinator
returns a partial handle plus error.
