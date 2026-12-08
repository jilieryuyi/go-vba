# Development status addendum — staged Host ByRef alias revision publication

Date: 2026-12-09

## Implemented

- Added `variable.publishStagedAliasSnapshot` to centralize publication of closure-backed Host ByRef group snapshots into parameter cells.
- Initial group staging publishes without advancing a revision.
- During a write, the initiating cell is not advanced twice because `variable.assignValue` already advanced its revision before invoking the write callback.
- Every other alias cell advances its own revision when the shared staged value is mirrored into its local snapshot.
- Added `TestVariablePublishStagedAliasSnapshotAdvancesOnlyChangedAliasRevision` to assert that the initiating cell advances once and the sibling alias advances once.

## Commits

- Helper: `d0ae8110e9a9ec1a10514cfe576a6e1b508da853`
- Host ByRef integration: `6ff1d098e99676ee014a25a082a608b0c6b250e6`
- Closure revision fix: `b9b96c5c914c51d07cfb40e38f47c15359942abf`
- Regression: `0d4e1e104363dd172edeba5e8cb03dc01d456bb0`
- Inventory update: `a8812aff873c2fa2b7eb20bfb3853a1b3d3905d1`

## Verification boundary

This is a focused local revision-accounting change. It does not establish thread safety for closure-backed groups, Environment variables, or proxy l-values; it does not make sequential multi-reference host write-back atomic. CI and Go test execution are pending.

## Next

- Exercise revision propagation through the real duplicate-ByRef class Host invocation path, not only the publication helper.
- Audit every remaining direct write to `variable.value` and classify it as initialization, transaction staging, commit, or cleanup.
- Design the shared storage protocol around callback-free state transitions and explicit reentrancy behavior before adding locks.

## CI observation

- Push workflow run #17909 for the regression commit completed with failure in both Go 1.23 and Windows native Automation jobs.
- GitHub returned no job step summaries and both job-log downloads returned `BlobNotFound`. The failed step and cause are therefore unknown.
- The Go job and Windows job were individually re-queued for another attempt; the latest query showed them queued. Until an attempt returns readable steps and a successful conclusion, this change remains unverified.
