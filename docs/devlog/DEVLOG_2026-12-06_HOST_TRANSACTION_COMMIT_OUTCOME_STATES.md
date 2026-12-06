# Host transaction terminal Commit outcome states

## Change

The interpreter now records the terminal result of every Commit attempt instead of leaving every failed attempt in the generic CommitAttempted state.

Internal lifecycle states now distinguish:

- `Committed`: adapter Commit returned nil.
- `CommitFailed`: adapter returned a definitive error that does not wrap `ErrHostArgumentCommitOutcomeUnknown`.
- `CommitOutcomeUnknown`: adapter explicitly reported an ambiguous outcome, or Commit panicked after invocation.
- `RolledBack`: pre-Commit Rollback returned nil.
- `RollbackFailed`: pre-Commit Rollback returned an error or panicked.

The existing `CommitAttempted` state remains the in-flight marker while the adapter callback is executing.

## Safety invariants

- Commit is invoked at most once.
- No Rollback is attempted after Commit has been invoked, regardless of its result.
- A definitive Commit failure is not mislabeled as an unknown outcome.
- A panic during Commit is classified as unknown because publication may already have happened.
- Close errors remain cleanup errors and do not rewrite the established Commit/Rollback result.

## Regression coverage

Added `internal/interpreter/host_procedure_transaction_commit_state_test.go` covering success, definitive failure, explicit unknown outcome, and panic. Every case asserts exactly one Commit and zero Rollback calls.

## Commits

- `e47bfb57` — classify returned Commit outcomes.
- `de20f5f3` — mark Commit panic as unknown.
- `df589331` — add terminal outcome tests.

## Verification

Committed to `main`. GitHub Actions is still returning failed jobs whose log blobs are unavailable through the current API integration. The new tests have not yet been confirmed by a green CI run.
