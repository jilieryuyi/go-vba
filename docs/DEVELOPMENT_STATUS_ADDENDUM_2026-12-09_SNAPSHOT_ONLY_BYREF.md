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
