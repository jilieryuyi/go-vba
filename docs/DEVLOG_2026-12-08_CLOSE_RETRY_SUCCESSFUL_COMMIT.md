# 2026-12-08 — Close retry preserves successful Commit outcome

## Regression added

Added `TestClosePanicRetryPreservesSuccessfulCommitOutcome` in
`internal/interpreter/host_procedure_transaction_outcome_test.go`.

The test exercises a transaction whose Commit succeeds, then whose first Close
panics while releasing adapter resources. A retained cleanup callback is
retried successfully and may be called again without repeating the underlying
Close operation.

The regression verifies:

- The transaction outcome remains `committed` after both the initial Close
  panic and the later cleanup retry.
- Commit remains attempted and successful; the outcome is never rewritten as
  unknown and no Commit error is introduced.
- Rollback is never attempted after a successful Commit.
- The initial structured transaction error preserves the Close panic cause.
- Commit/Rollback/Close call counts are exactly `1/0/2`.

This complements the existing unknown-Commit and failed-Rollback Close retry
regressions. It makes explicit that transaction publication outcome and
resource cleanup completion are independent state dimensions.

## Commit

- `70885ab748c2823fe522315b25d2a8efc37bfbfd` — add successful-Commit Close panic retry regression.

## Verification

Not executed. No gofmt, focused test, full `go test ./...`, race detector,
`go vet`, or Windows/amd64 Automation validation is claimed. The regression
must remain marked unverified until an actionable Go runner provides logs.

## Next

Extract a reusable Host transaction adapter conformance suite at the public
runtime boundary. Keep the suite independent of interpreter fixtures and cover
Commit success, Rollback success, Stage failure, definite Commit failure,
unknown Commit outcome, and cleanup retry semantics.
