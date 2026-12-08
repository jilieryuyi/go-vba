# Development status addendum — callback-enqueued Environment cleanup

Date: 2026-12-09

## Completed

- Added the internal `retainLValueSnapshotFromCleanup` path. Normal execution still uses the dispatch-lease API and cannot add new work to a closing Environment; a Release callback may transfer a new snapshot through the narrow cleanup-only path while the detached batch is being drained.
- Environment.Close now returns `ErrEnvironmentCleanupPending` when a callback leaves new l-value or clone cleanup work in the live queue. This ensures EvaluationContext does not mark the Environment released or detach its parent while callback-enqueued work remains.
- Added `TestEnvironmentCloseRetainsCallbackEnqueuedLValueSnapshot` to verify the detached batch does not overwrite newly registered work and a second Close drains it.
- Added `TestEvaluationContextRetainsRootAfterCallbackEnqueuesEnvironmentLValue` to verify context teardown retains the root Environment and its dependency token across the retry.
- Commits:
  - cleanup-only registration path: `e50df62568d69085bbfb14f03286c36a3abd6907`
  - Environment regression: `0d0809a0bf4fe267df8a03435c1010ee294a7fb9`
  - pending-work propagation: `4391e50be0955f310c51b8ac970696dcb96a5025`
  - retry assertion: `44283a04f474bc6b2aff582a31cfb4c1b37f7ab0`
  - context-level regression: `0036dc58dd106e427d2e9cf61fe0d209f802f0ed`

## CI

- Workflow run #17843 completed with failure in both Windows native Automation and Go 1.23 test jobs.
- GitHub returned no job steps; log download returned BlobNotFound for both jobs. The failure cause is therefore unknown and cannot be attributed to these changes from available evidence.
- No local test result is available in this session. Compile/test/race validation remains unverified.

## Next

- Review the Environment cleanup-only registration API for all possible callback owners, especially clone rollback and variable object cleanup.
- Add a focused context-level regression for callback-enqueued cleanup from module/static scopes.
- Obtain usable CI logs or run focused and full Go tests, vet, and race validation.
