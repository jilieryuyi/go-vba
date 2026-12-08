# Development status addendum — callback-enqueued variable cleanup

Date: 2026-12-09

## Completed

- Added `variable.hasPendingCleanupObligations` to detect clone rollback and object-reference cleanup entries registered reentrantly while detached cleanup batches are being retried.
- `Environment.Close` now checks each owned variable after its cleanup pass and returns `ErrEnvironmentCleanupPending` if a callback left fresh variable cleanup work queued. This propagates to `EvaluationContext` and prevents premature detachment of the variable Environment and its parent.
- Added `TestEvaluationContextRetainsEnvironmentForCallbackEnqueuedVariableCleanup`. It injects a fresh object cleanup entry from an object's Close callback and verifies first Close is retryable, both owner and root remain open, and second Close drains the new entry.
- Commits:
  - implementation: `0f2048c1b148dac7607ff6c2a4a23ca4c9f9a8ab`
  - regression test: `fbffe26fbc55bc46435b08fd14b79032088f462c`

## Verification

- No workflow run was returned yet for the latest test commit. Local Go execution is unavailable in this task context. Test/compile/race validation remains unverified.

## Remaining

- Audit reentrant clone cleanup registration at Environment and context level.
- Add Module and Static scope coverage for variable cleanup callback reentrancy.
- Obtain usable GitHub Actions logs and run focused interpreter tests, full test suite, vet, and race validation.
