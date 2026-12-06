# Structured Host transaction outcomes

## Change

Added an inspectable transaction outcome to the interpreter's Host ByRef transaction failure path.

The public interpreter package now exposes:

- `HostArgumentTransactionState` and its stable state constants;
- `HostArgumentTransactionOutcome`;
- `HostArgumentTransactionError`.

When invocation or transaction cleanup fails, the returned error can be inspected with `errors.As`. Its `Outcome` snapshot reports:

- terminal state (`committed`, `commit-failed`, `commit-outcome-unknown`, `rolled-back`, `rollback-failed`, or `begin-failed`);
- whether Commit was attempted, succeeded, or had an unknown outcome;
- whether Rollback was attempted and succeeded;
- whether Close was attempted and succeeded;
- the original invocation error, Commit error, Rollback error, and Close error as separate fields.

The error implements multi-error unwrapping for the primary invocation, Commit, Rollback, and Close errors. Duplicate Commit causes already contained by the primary error are not redundantly rendered. Existing `errors.Is` / `errors.As` checks continue to work; callers no longer need to parse adapter error strings to determine whether publication is uncertain or cleanup failed.

## Lifecycle invariants

- Commit is terminal once invoked. An unknown Commit outcome never triggers Rollback.
- A pre-Commit failure triggers one Rollback attempt.
- Close is attempted at most once, including partial Begin failure handles.
- A successful Rollback and a failed Close remain distinguishable.
- Cleanup failures do not replace the primary execution failure.
- Successful transactions continue returning nil; structured error metadata is attached only when an invocation or lifecycle operation fails.

## Regression coverage

Added `internal/interpreter/host_procedure_transaction_outcome_test.go`:

- unknown Commit outcome with successful Close;
- primary execution error combined with Rollback and Close failures;
- successful Rollback combined with failed Close;
- partial Begin failure with a returned transaction handle and failed Close, verifying that the partial handle is closed exactly once without Commit or Rollback.

The tests compare against the exported typed state constants rather than string literals.

## Verification

Changes are committed to `main`. CI has repeatedly reported immediate failures before runner allocation: the latest inspected jobs have `runner_id=0`, empty `runner_name`, zero steps, and complete within about two seconds. Their log downloads return `BlobNotFound`. This points to a GitHub Actions scheduling/service-side failure rather than a Go test failure, but the source changes remain unverified because no job reached a runner. No local Go execution was available in this session, so the new tests are not yet claimed as passing. The partial-Begin regression test was added in a follow-up commit.
