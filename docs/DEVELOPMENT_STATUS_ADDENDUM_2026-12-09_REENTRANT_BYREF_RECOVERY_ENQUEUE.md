# Development status addendum — reentrant Host ByRef recovery enqueue

Date: 2026-12-09

## Delivered

- Added context-wide multi-instance recovery regression `TestContextByRefRecoveryAttemptsAllInstancesAndAggregatesFailures`: both registered instances are attempted even when each restore callback fails; both errors remain discoverable with `errors.Is`; queue statistics retain both failed obligations; a later context retry restores both values and drains both queues.
- Multi-instance aggregation test commit: `cb0d5d449b4dd4869d158f2225da9dda60682095`.

- Added Context.Close integration regression `TestContextCloseRetainsClassWhenTerminateEnqueuesByRefRecovery`: Class_Terminate publishes a retained Host ByRef restore; the first Close must keep the instance registered and dependent environments alive; `RetryHostByRefCompensations` restores the Host value; the second Close completes without replaying termination.
- Context Close integration test commit: `c7e6b18478fc40d5a9ba556b7dcec863912fa629`.

- Fixed a disposal barrier gap: `finishDisposeUnderGuard` now includes retained Host ByRef compensation tasks in its completion predicate and returns `ErrClassInstanceByRefRecoveryPending` while any remain. This prevents an instance from being marked disposed/unregistered after `Class_Terminate` enqueues a new compensation obligation.
- Added `TestClassTerminateByRefRecoveryKeepsInstanceRegisteredUntilRetry`: `Class_Terminate` reentrantly publishes a recovery task; first `ReleaseObject` must remain retryable, the retained restore is retried, and a second release completes without replaying `Class_Terminate`.
- Implementation commit: `bd13560fdb4143fcddb18ad8f6e88728079f81a0`; regression test commits: `a510ba39cf8ed7f537a1844e086320ae9473500`, `3f93b62e3c1440d0d37d1db2aef070343eb37ea8`.

- Added `TestByRefRecoveryPreservesTaskEnqueuedReentrantlyDuringLeaseRelease`: the lease release callback re-enters the same instance, verifies a nested batch retry is rejected while the outer batch is active, and enqueues a new recovery obligation. The outer batch completes only its initial snapshot; the new obligation remains Pending and is drained by the next retry.
- Lease-release reentrancy regression commit: `28b0151673a746d1239bdf959bd05631da7dcc8d`.

- Added `TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackPanics`: a Host `Write` callback enqueues a second obligation and panics. The implementation converts the callback panic into `HostByRefCompensationPanicError`; the test verifies the interrupted original task is retained as Failed/Panic, the new task remains Pending and unattempted, and a subsequent retry drains both obligations.
- Initial panic regression commit: `5258fb80e0bf9671efab97c21468c0f4c1c38649`. Corrected panic contract and full retry assertions: `a9019bc4b79ccb7b4a91b9e8f4b6261ff92344aa`.

- Added callback-error coverage: the Host callback enqueues a second obligation and then returns an error. The original task is asserted Failed, the newly enqueued task remains Pending, and a subsequent retry must restore both exactly once.
- Additional commits: `2ec3f61caaf5f47234d89e66667e8d64f839e7c6` and `7deab9da20ec596fb700c8abfea62a0c1c109453`.

- Added `TestBatchByRefRecoveryPreservesTaskEnqueuedReentrantlyByHostCallback` in `internal/interpreter/class_byref_recovery_reentrant_enqueue_test.go`.
- Added `TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackFails`: a callback enqueues a second obligation and then returns an error; the test checks that the original task is retained as Failed, the new task remains Pending, and a later retry drains both obligations.
- Commits: `c05a4a3780f35f298e862e473b1d787963095f48`, `2ec3f61caaf5f47234d89e66667e8d64f839e7c6`, `7deab9da20ec596fb700c8abfea62a0c1c109453`.
- The first retained compensation task invokes a Host `Write` callback. During that callback, the adapter synchronously enqueues a second recovery obligation on the same class instance.
- The regression asserts that the active batch completes only its original snapshot, preserves the newly enqueued task as Pending, and does not execute that task prematurely.
- A subsequent batch restores the second Host location exactly once and drains the queue.
- Commit: `c05a4a3780f35f298e862e473b1d787963095f48`.

## Delivered — context-wide cross-instance enqueue ordering

- Added `TestContextByRefRecoveryCrossInstanceEnqueueFollowsInstanceSnapshotOrder` in `internal/interpreter/context_byref_recovery_cross_instance_enqueue_test.go`.
- The first registered instance's Host callback enqueues work for the second, not-yet-visited instance; that new task is observed and completed in the same context pass.
- The second instance's callback then enqueues work for the first, already-visited instance; that task remains queued until the next context pass.
- The test verifies restored values, per-instance pending counts, aggregate stats, and that the next pass drains the earlier instance's deferred obligation.
- Commits: `8173ea54b47094a42faf3e6d2600ebd24f39c70a` (test), `b8bb308545e3b35857a03635f14115ea8cbaa15c` (one-shot callback correction).

## Delivered — instance registration during an active context retry

- Added `TestContextByRefRecoveryDefersNewlyRegisteredInstanceUntilNextPass` in `internal/interpreter/context_byref_recovery_new_instance_snapshot_test.go`.
- A recovery callback registers a new class instance and publishes a ByRef recovery obligation to it.
- The new instance is visible in context registry/statistics immediately, but is not visited by the already-captured instance snapshot; its task remains pending and untouched until the next context retry.
- The next retry discovers the registered instance, restores its Host value once, and drains its queue.
- Commit: `2c32e9f256fd4c477eebee7e3540c4bc23fa2f4d`.

## Verification

- No workflow run was returned immediately after the push-triggered lookup for the latest test commit. The previous run `48240884082` failed both jobs before any step was reported; job logs returned 404 (`BlobNotFound`).
- Local Go execution is unavailable in this session. Compilation, focused tests, full suite, race detector, and vet are therefore **unverified**.
- The latest workflow run observed during this pass is `48243041354` (newly registered instance snapshot regression commit `2c32e9f2`). Both Linux and Windows jobs failed with empty step lists; downloading either job log returned HTTP 404 (`BlobNotFound`). The same failure pattern appeared in `48242845785`, `48242637259`, `48242433198`, `48242207853`, `48241915021`, `48241687606`, `48241451555`, and `48241189172`. This is an infrastructure/runner diagnostic gap, not evidence that the source tests passed or failed.

## Scope

This is an interpreter lifecycle regression for Host ByRef compensation queue ownership. It does not change VBA language semantics or claim Office/COM compatibility. The language runtime remains independent of the user's existing Go Office kernel; Office integration remains an adapter concern.

## Next

- Confirm the new regression is compiled and run by a functioning Go 1.23 runner.
- Run focused recovery tests, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- Continue validating recovery-lease acquisition/release panic paths and callback reentrancy while lease cleanup is in progress; the core Write-panic path now has explicit retry-after-panic coverage.
