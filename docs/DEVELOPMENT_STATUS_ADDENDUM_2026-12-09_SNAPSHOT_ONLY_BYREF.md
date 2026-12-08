# Development status addendum — snapshot-only ByRef revision leases

Date: 2026-12-09

## Implemented

- Fixed revision preflight so a reference implementing `DispatchReferenceSnapshot` can expose its current revision without also redundantly implementing `DispatchReferenceVersion`.
- The locked lease revision is now required whenever Bind captured a revision, including snapshot-only references. The runtime no longer gates this safety check on the separate version interface.
- Added a snapshot-only lease fixture and regression test covering successful version validation and write-back.
- Removed an unused type-assertion binding identified during source review.

## Verification boundary

- Runtime changes and regression test are committed.
- GitHub Actions returned no push workflow run for the latest commit. Compilation and tests have not been confirmed by CI.
- The test fixture is still not a production Office/COM storage adapter. This change improves the generic adapter contract and compatibility; it does not claim native COM integration is complete.

## Next

Inventory actual production `DispatchReference` implementations and their backing storage. Build adapter-specific leases only where same-location locking, revision access, lifecycle invalidation, and COM apartment rules can be proven.


## Latest CI observation

- Push workflow run `48109364027` completed with conclusion `failure` for both the Go 1.23 and Windows native Automation jobs.
- GitHub returned no job steps for either job, and the job-log endpoint returned a 404 BlobNotFound response. Therefore the failure cause is not observable from the available run metadata; it must not be labeled as either a code failure or a runner failure without logs.
- Follow-up required: obtain a fresh CI run with accessible job logs and resolve any reported compiler/test failures before treating this batch as verified.
