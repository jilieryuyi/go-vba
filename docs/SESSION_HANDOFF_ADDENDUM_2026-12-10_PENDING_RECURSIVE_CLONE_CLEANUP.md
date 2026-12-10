# Session handoff — pending recursive clone cleanup ownership (2026-12-10)

## Production fix

The public Host transaction adapter previously lost retryable cleanup handles when `runtime.CloneOwnedObjectReferences` failed after a partial recursive Retain and its rollback Release also failed.

The adapter now extracts `*runtime.PendingObjectReferenceCleanup` from clone errors with `errors.As`, stores the handle, and retries it during adapter Close before calling the underlying Host transaction Close. Failed retries remain registered for a later Close attempt.

The shared path covers:
- scalar Host Read snapshots;
- scalar Host Stage snapshots;
- array Host ReadArray value and metadata-default snapshots;
- array Host StageArray value and metadata-default snapshots.

The adapter waits for active operations to drain before retrying cleanup. Retry panics are converted into cleanup errors; the pending handle is retained for another Close attempt, and the underlying Host Close remains blocked. Existing callback-snapshot Variant cleanup remains a separate queue and is processed after clone-rollback handles.

## Regression coverage

Added `host_argument_stage_array_partial_nested_clone_failure_test.go`:
- StageArray: later nested Retain fails, rollback Release fails, Host callback is not invoked, adapter Close retries the retained cleanup handle, then Host Close runs.
- ReadArray: the same partial recursive clone failure is retained and retried before Host Close; no partially owned value/metadata is returned.

The fixtures assert Retain/Release deltas and source-value ownership after the adapter cleanup.

## Commits

- `667b476` — retain partial StageArray clone rollback cleanup.
- `d20c0b9` — generalize retryable clone cleanup to scalar and array Read/Stage paths.
- `209ab20` — add ReadArray partial recursive clone rollback regression.
- `d1076af` — contain cleanup retry panics without losing pending handles.
- `3f3e2e6` — verify pending clone cleanup survives a failed Close retry and is released on a later Close.
- `1338bbc` — update implementation plan/status.

## Validation

Latest relevant Actions run: `48478167224`. Both Go 1.23 and Windows native Automation jobs report failure, but both job records have `steps: null` and `logs_url: null`; fetching either job log returns `BlobNotFound`. This is not actionable evidence of a source-level failure and is not a passing test. No local Go test or formatting run is claimed.

## Next work

1. Obtain actionable runner output and run the focused StageArray/ReadArray regressions.
2. Add a dedicated retry-panic regression to verify panic conversion and pending-handle retention across adapter Close calls.
3. Cover metadata-default clone failure after the array snapshot clone succeeded, including simultaneous pending cleanup in both trees.
4. Audit other adapter call sites for lost `PendingObjectReferenceCleanup` handles.
5. Run full Go 1.23 tests, race, vet, gofmt, and Windows Automation.

Keep the project scoped to the VBA runtime and host-neutral adapter. Office document behavior remains delegated to the user's existing Go Office kernel.


## CI retry follow-up

The failed jobs in run `48478412885` were explicitly re-run. The new attempt again reports both Go 1.23 and Windows Automation jobs as failed with `steps: null` and `logs_url: null`. The runner still provides no step-level evidence; this does not establish a source-level failure. The workflow definition already uploads diagnostic artifacts on `if: always()`, but the run reports no artifacts. Investigate repository Actions runner/installation permissions or GitHub execution service availability before treating these failures as code regressions.


## Metadata-default failure regression added

Commit `646a2de` adds `TestStageArrayMetadataDefaultCloneFailureRetainsBothCleanupQueues`. It targets the branch where the array snapshot clone succeeds but recursive cloning of `ElementDefault` fails. The fixture injects a rollback Release failure and a separate snapshot cleanup Release failure, then asserts that both cleanup queues are retained and drained before the underlying Host transaction Close callback.

This regression has been added to the repository but has not yet been confirmed by a successful CI or local test run. Its expected Retain ordering is based on the nested UDT fixture's two object-reference leaves in each cloned tree; verify this assumption against the first actionable Go test output.


## Retry-panic and dual-queue regressions added

- Commit `646a2de` adds `TestStageArrayMetadataDefaultCloneFailureRetainsBothCleanupQueues`. It exercises successful array snapshot cloning followed by metadata-default clone failure, with independent failures while releasing the partial metadata clone and the already-created array snapshot. Both cleanup queues must drain before Host Close.
- Commit `4c1cda2` adds `TestAdapterCloseRetainsPendingCloneCleanupAfterReleasePanic`. The first rollback Release panics; the runtime converts that panic into a retryable cleanup error, the adapter retains the pending handle and blocks Host Close, and the second Close retries the same lease successfully.

Important nuance: the runtime's rollback boundary catches Release panics and returns them as errors. Therefore this regression correctly asserts the runtime's panic-to-error behavior rather than expecting the adapter's outer panic guard to fire. The adapter-level panic guard remains defensive protection for an unexpected panic escaping `PendingObjectReferenceCleanup.Retry`.

These regressions are committed but remain unverified until a functioning CI run or local Go test execution is available.


## Multiple cleanup-handle retry ordering regression

Commit `c790649` adds `TestRetryPendingCloneCleanupContinuesAfterEarlierHandleFailure`. It creates two independent partial-clone rollback handles, registers them in acquisition order, and injects a retry failure into the earlier handle. The test asserts:

- Adapter retry visits handles in reverse registration order.
- A failure in the earlier handle does not prevent the later handle from being attempted.
- Only the failed handle remains queued after the pass.
- A subsequent pass completes that handle without replaying the already-completed handle.

The regression is committed but has not yet been confirmed by a successful test run.


## Multi-handle Close-barrier strengthening

The multi-handle regression was strengthened in commits `1bd74d7` and `bcb73ce`:

- Corrected the first handle's injected failure budget so it fails once and succeeds on the next retry.
- Exercised the public adapter `Close()` path rather than calling the internal retry helper directly.
- Asserted that Host transaction Close is not called after a partial cleanup pass.
- Asserted that a subsequent Close drains the remaining handle and invokes Host Close exactly once.

This makes the test cover both retry ordering/failure isolation and the transaction-close barrier. It remains pending execution by a functioning Go test runner.


## Committed transaction Close-retry integration regression

Commit `930fc91` adds `TestCommittedTransactionCloseRetryIsRetainedByEvaluationContext` in `internal/interpreter/host_procedure_transaction_commit_state_test.go`.

The regression covers the successful-Commit / failed-Close boundary:

- Commit succeeds exactly once.
- The first transaction Close fails and produces a retryable Close callback.
- The callback is retained by `EvaluationContext` under the transaction cleanup owner.
- Context teardown retries the same transaction Close and drains its cleanup token.
- Rollback is never attempted after Commit, and Commit is never repeated during cleanup retry.

The follow-up import correction is in `be560ae`. The test has not yet been executed because the current Actions runs expose no downloadable logs or diagnostics artifacts.


## CI follow-up for committed transaction Close-retry regression

The test commit `be560ae` triggered workflow run `48479944292`; the documentation follow-up `33febf0` triggered run `48479968310`. Both runs report the Linux Go 1.23 and Windows Automation jobs as failed, but the Jobs API returns empty step lists and null log URLs, and both runs have no artifacts. Direct job-log retrieval also returns GitHub's `BlobNotFound`. These results do not expose a Go compiler or test failure and must not be interpreted as proof that the new regression passed or failed at the source level.


## Transaction Close retry outcome synchronization

Commits `013d4c2`, `1799677`, and `dfcf3d9` strengthen the transaction Close retry contract.

Previously, the retained retry callback could successfully close the underlying transaction while leaving `hostArgumentTransactionScope.closeErr` populated and `closeSucceeded` false. That made the live scope diagnostics disagree with the actual resource state after context-level cleanup.

The retry callback now updates the owning scope on every attempt:
- A failed retry stores the latest retry error in `closeErr`.
- A successful retry sets `closeSucceeded` and clears `closeErr`.
- A completed callback is idempotent and does not call Host Close again.

Regression coverage asserts successful context-retained cleanup updates the original scope and that repeated retry failures are reflected until a later successful Close. The transaction's Commit/Rollback terminal state remains unchanged.


## Rollback failure + Close failure context integration

Commit `3d91c75` adds `TestRollbackAndCloseFailuresAreRetainedByEvaluationContext`.

The regression drives one transaction through all three relevant error layers:
- Procedure execution has a primary failure.
- Rollback fails and preserves adapter-private staging; the transaction remains in the explicit rollback-failed terminal state.
- The initial resource Close also fails, so only that Close obligation is transferred to `EvaluationContext`.

The Context Close retry must release the transaction handle without repeating Commit or Rollback, without erasing the unresolved private staging state, and without changing the Rollback failure outcome. It also checks that the transaction cleanup dependency token is completed and that the retained callback is idempotent after success.

Concurrency review: `EvaluationContext.Close` uses `closeActive.CompareAndSwap(false, true)` to reject overlapping or reentrant teardown passes with `ErrEvaluationContextCloseReentrant`. The retained transaction callback therefore runs in a serialized Context teardown pass. The callback and Scope lifecycle remain subject to the existing EvaluationContext contract that callers serialize lifecycle operations; no unsupported claim of arbitrary concurrent callback safety is made.


CI follow-up for rollback/Close integration commit `3d91c75`: workflow run `48480483743` completed with both Go 1.23 jobs reported failed. GitHub returned `steps: null`, `logs_url: null` for both jobs and no artifacts. This provides no test output and does not establish whether the new regression compiles or passes. Do not treat the red status as a source-level failure without diagnostics.
