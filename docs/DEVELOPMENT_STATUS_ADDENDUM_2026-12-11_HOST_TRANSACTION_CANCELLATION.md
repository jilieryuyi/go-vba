# Host transaction cancellation boundary — 2026-12-11

## Regression coverage

Added `TestHostArgumentTransactionCancellationBeforeCommitRollsBack` in `internal/interpreter/host_procedure_transaction_commit_state_test.go`.

The test locks down the transaction boundary when cancellation is already visible immediately before Commit:

- Commit returns `context.Canceled` without invoking the adapter's Commit method.
- The transaction remains pre-commit and is rolled back exactly once.
- Rollback receives a cancellation-independent cleanup context.
- Close runs exactly once after Rollback.
- The structured `HostArgumentTransactionError` preserves the cancellation cause and reports a successful rollback terminal state.

This protects the distinction between a safe pre-publication cancellation and an attempted Commit whose publication outcome may be unknown.

## Validation status

The change was committed as `7418842ce9580feb397d63d66a047086e48655b6`. GitHub Actions for this commit failed before runner allocation; the job records report `runner_id=0` and no executed steps. The regression has therefore not yet been compiled or executed by CI.
