# Preserve VBA Err metadata across Host transaction cleanup failures

## Regression scenario

A public Host-backed VBA procedure stages a ByRef mutation and then raises a VBA runtime error. During unwinding, the Host adapter's Rollback and Close callbacks both panic.

## Assertions

- The original VBA error remains primary: Number 728, Source `vba.primary.source`, Description `primary VBA failure`.
- Both Rollback and Close panic causes remain discoverable through `errors.Is`.
- `HostArgumentTransactionError.Outcome.PrimaryError` independently maps to the same VBA metadata.
- The structured outcome reports failed Rollback and failed Close, retains each panic cause, and confirms Commit was never attempted.
- The Host value remains at its pre-invocation value; transaction lifecycle is Begin/Rollback/Close exactly once.

## Commits

- `449d3d9e5e4d7b72d792262316cb2adefd6dea63` — initial end-to-end regression.
- `e258b894ea73c929dc8dbd2d20f49a9af157b1f2` — assert the primary error in the structured outcome.
- `7d053269102659bd1f1d09e85bae6c6659c15377` — assert structured Rollback/Close failure state.

## Validation status

The workflow associated with the preceding test commit `e258b894ea73c929dc8dbd2d20f49a9af157b1f2` completed with failure for both Go 1.23 jobs, but the jobs endpoint exposed no steps and log downloads returned BlobNotFound. The latest commit has no reported status checks at the time of writing. No successful test execution is claimed.

## Additional returned-error path

Added `TestHostTransactionReturnedCleanupErrorsPreserveOriginalVBAMetadata` for the same scenario when Rollback and Close return ordinary errors instead of panicking. It checks Number 729, Source `vba.returned.cleanup`, Description `primary returned-cleanup failure`, both cleanup causes, structured outcome metadata, no Commit, unchanged Host value, and exactly one Begin/Rollback/Close.

Additional commits: `d771a93f459514b6f577c0fbe0dada6230ad53dc`, `2d1fd72733a506e6451b752cd53ea19a38f0e4fb`.

Latest test commit has no status checks at handoff time. Earlier workflow `47973632360` returned two failed jobs without step summaries or retrievable logs. Validation remains unconfirmed.
