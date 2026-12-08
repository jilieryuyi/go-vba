# Close retry isolation after failed Rollback

## Scenario

An adapter's Rollback fails and leaves its private staging unresolved. The initial Close also fails, so EvaluationContext may need to retry resource cleanup later.

Added `TestCloseRetryDoesNotChangeFailedRollbackOutcomeOrRepeatTerminalOperation` to verify:

- The structured outcome remains `rollback-failed` after Close retry succeeds.
- The original Rollback error remains discoverable.
- Commit is never called and Rollback is called exactly once.
- Close is called once initially and once on retry; repeating the completed retry callback is a no-op.
- Close retry does not implicitly publish or erase the adapter's unresolved staged values.

## Contract clarification

The runtime Host transaction contract now explicitly requires Close to remain callable after Rollback returns an error or panics. Close must release resources without publishing staged values or attempting another terminal operation. Transaction outcome and resource cleanup remain distinct.

## Commits

- `9cd3ee4873e9b0738866d4689b7913d3a585457f`
- `c44df0bca8404d5094c9477fa9f6285bac665e40`

## Validation

No local Go test execution is confirmed. CI status must be inspected; do not infer success from commits alone.
