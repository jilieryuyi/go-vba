# Structured Host transaction outcome assertions

Date: 2026-12-07

## Change

Extended integration tests to inspect HostArgumentTransactionError through errors.As rather than relying only on error strings and errors.Is:

- Definite Commit failure: state is commit-failed, CommitAttempted is true, CommitSucceeded and CommitOutcomeUnknown are false, the original CommitError is retained, Rollback is not attempted, and a failed Close is represented in CloseError.
- Commit panic / ambiguous result: state is commit-outcome-unknown, the unknown-outcome sentinel remains discoverable, Rollback is not attempted, and the Close failure is retained.
- Successful Commit followed by failed Close: state remains committed, CommitSucceeded remains true, the published Host value is retained, and CloseError is independently observable.

These cases protect the distinction between publication outcome and resource cleanup outcome. A Close failure must never rewrite a successful Commit into a failed/unknown publication state.

## Validation

Only test assertions and documentation changed in this batch. No local Go execution result is available; GitHub Actions must be inspected independently and is not presumed successful.
