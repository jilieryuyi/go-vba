# Close panic retry preserves unknown Commit outcome

## Scenario

An adapter Commit returns the sentinel `ErrHostArgumentCommitOutcomeUnknown`. The first Close panics while releasing resources. A later explicit Close retry succeeds.

Added `TestClosePanicRetryPreservesUnknownCommitOutcome` to verify:

- The terminal state remains `commit-outcome-unknown`.
- Commit remains attempted and is not reported as successful.
- The original Commit cause and Close panic cause remain discoverable through the aggregate error.
- Rollback is never attempted after Commit has been invoked.
- Close is called exactly twice (initial panic plus explicit retry).
- Repeating the completed retry callback is a no-op.

This complements the Rollback-failure cleanup test: retrying resource cleanup must not rewrite transaction publication status.

## Commit

- `5b84c3251551dbe02f35b7026b92ddd26cdd0e12`

## Validation

No local Go test execution is confirmed. Inspect CI before claiming a pass.
