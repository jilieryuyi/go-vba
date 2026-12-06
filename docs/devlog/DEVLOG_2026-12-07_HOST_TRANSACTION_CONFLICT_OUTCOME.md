# Multi-location Host transaction conflict outcome coverage

Date: 2026-12-07

## Change

Extended the public-procedure integration test that stages writes to two Host locations and then observes a competing writer changing one location after the transaction snapshot.

The test now inspects HostArgumentTransactionError.Outcome and verifies:

- Commit was attempted and definitively failed with a transaction conflict; it was not classified as an unknown publication outcome.
- The original conflict error remains available as CommitError.
- Rollback is not attempted after Commit has been invoked, because the adapter's terminal operation has already returned a definite failure.
- Close is attempted and succeeds independently of the Commit failure.
- The unconflicted location retains its pre-invocation value, while the competing writer's value remains intact at the conflicted location.

Existing lower-level coverage also exercises overlapping snapshots, disjoint concurrent snapshots, and scalar-plus-array conflict without partial publication. This batch makes the public structured outcome contract explicit for the multi-location case.

## Validation

No local Go execution result is available. GitHub Actions status must be checked separately; commits are not test evidence.
