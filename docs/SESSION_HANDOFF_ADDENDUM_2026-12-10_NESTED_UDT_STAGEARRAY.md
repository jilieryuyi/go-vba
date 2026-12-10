# Nested UDT / object-array StageArray handoff — 2026-12-10

The StageArray test suite now includes a deep ownership graph:
`Array -> OuterRecord -> InnerRecord -> Reference` plus `InnerRecord.References[0]`, with the same graph independently present in HostArrayArgumentMetadata.ElementDefault.

The test asserts four native object edges in the source array/default pair and four corresponding edges in callback snapshots. It verifies all four callback leases are released at callback return and all source leases are released when the source values are closed.

No production change was made. Next, add partial-retain failure injection for recursive cloning: fail acquisition at a later nested object leaf, verify already acquired earlier leases are rolled back or retained as retry obligations, and ensure the Host transaction is not closed before cleanup completes. Then exercise the graph end-to-end through transactional ReadArray and interpreter staging.

Validation is still blocked by Actions jobs that report failure with `steps: null` and `logs_url: null`. Run 48461424655 was re-run; inspect its retry/attempt before treating CI as evidence. No local compilation or test pass is claimed.

## Latest addition: partial recursive clone rollback failure

A new test injects a second-leaf Retain failure in a nested UDT and a first-leaf rollback Release failure. The test verifies the clone error retains a `PendingObjectReferenceCleanup` handle and that Retry releases the pending lease exactly once. The source graph uses non-owning `ObjectValue` leaves; ownership is acquired by the clone, not by construction.

Latest test commit: `3dae5e2c93135558a1f1fad5f5da5dd69959ff78`.
The initial workflow for the preceding commit was queued; check the workflow associated with the latest commit before drawing CI conclusions. No local compile/test execution is claimed.

## Owner-token shutdown regression

Added `TestOwnerTokenWaitsForPendingRecursiveCloneRollbackCleanup`. The test performs an owner-aware recursive clone, injects a later Retain failure and a rollback Release failure, closes owner admission, and asserts the owner token's Done channel remains open while the pending lease exists. After `PendingObjectReferenceCleanup.Retry` succeeds, Done closes and outstanding ownership reaches zero. This establishes the contract between retryable clone rollback and owner-token teardown; it does not yet prove every EvaluationContext path registers and retries pending cleanup automatically.

## Owner-managed pending cleanup registry

The receiving `ObjectReferenceOwnerToken` now registers a `PendingObjectReferenceCleanup` extracted from an owner-aware clone rollback error. It exposes `PendingCleanupStatus` for teardown diagnostics and `RetryPendingCleanups` to retry registered handles; successfully completed handles are pruned. Registration is allowed after admission closes because an acquisition that started before shutdown can finish afterward, and the retained lease keeps the owner token outstanding until released.

The regression test now exercises the owner-managed path rather than manually retrying the error handle: it checks registry counts, invokes `RetryPendingCleanups`, and verifies the owner token drains. This is a runtime-level lifecycle primitive. It is not yet wired into the concrete EvaluationContext/Environment teardown path; next identify that owner and call the sequence `CloseAdmission -> wait in-flight acquisitions -> RetryPendingCleanups`, preserving failed cleanup handles for another retry.

Panic-path follow-up: the owner-aware clone panic-recovery branch now also extracts and registers a `PendingObjectReferenceCleanup` returned by rollback before re-panicking. This closes the same cleanup-ownership gap for rollback failures triggered while unwinding a Host Retain panic.

## Retain-drain boundary and Environment integration

Added `ObjectReferenceOwnerToken.AcquisitionsDone()`, a separate notification that closes when admission is closed and all in-flight Retain callbacks have completed; unlike `Done()`, it does not wait for active leases to be released. `RetryPendingCleanups` now rejects calls until admission is closed and acquisition count reaches zero, preventing a retry pass from racing a late rollback registration.

Integrated the boundary into `Environment.Close`: after closing owner admission, teardown verifies acquisition drain before invoking ordered cleanup callbacks. The Environment continues to own the ordered per-cell and Environment-level retry queues; after those queues run, it calls `PruneCompletedPendingCleanups` to remove handles completed by that existing queue without issuing a second Host Release attempt in the same Close pass. This avoids duplicate retries and keeps the token registry from retaining completed handles indefinitely.

Added tests for the distinction between acquisition drain and full lease drain, rejection of early cleanup retries, and pruning a handle completed by an external ordered cleanup queue. The concrete EvaluationContext still coordinates its own separate clone-rollback queue; the next audit must verify that Environment-owned and Context-owned handles are not double-registered or double-retried across teardown phases.

## Correction: drain the entire clone transaction

A follow-up race audit found that counting only active Retain callbacks was insufficient: the final Retain can finish before the enclosing recursive Variant clone has completed its tree-copy or rollback path and registered a pending cleanup handle. The owner token now also counts complete owner-aware clone transactions. `AcquisitionsDone` and the full `Done` signal wait for those transactions to exit; `RetryPendingCleanups` rejects while either a Retain reservation or clone transaction remains active. Scalar-only clones remain usable after admission closes because they acquire no object references.

Added a deterministic runtime test that holds a clone transaction open after admission closes, verifies that the drain signal stays open and cleanup retry is rejected, then completes the transaction and verifies both drain signals. The Environment teardown integration checks the acquisition/transaction drain before invoking its ordered cleanup queues. Local execution is still unavailable; no formatting or test pass is claimed.

CI follow-up for latest main commit `361708c712b8ff5c6ea88a6489ae7097f5d2fbf5`: Go workflow run `48463723800` completed with failure for both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)`. Both jobs again expose `steps: null` and `logs_url: null`; fetching job logs returns `BlobNotFound`. This is not actionable evidence of a source-code test failure or a passing test. Local clone/test remains blocked by DNS resolution failure for github.com.

## Environment-level owner registry integration regression

Extended the Environment composite partial-Retain rollback regression to assert the complete lifecycle across the actual `Environment.Close` retry path. After recursive clone rollback fails, the Environment queue and Owner Token diagnostic registry both report the same pending cleanup handle/reference and the token retains the outstanding owner lease. After Environment.Close retries the Environment-owned ordered queue, the token prunes the now-completed handle, active leases reach zero, and both `AcquisitionsDone` and `Done` are closed. This explicitly verifies the intended split of responsibility: Environment queue performs the Host Release retry; Owner Token registry tracks and diagnoses the obligation but does not issue a duplicate retry.

The regression is authored but has not been run locally or confirmed by CI.

## Shared Context/Environment rollback-handle regression

Added `TestEvaluationContextAndEnvironmentShareCloneRollbackHandleWithoutDoubleRelease`. It creates a failed recursive clone rollback owned by the Context's root Environment, deliberately hands the exact same `PendingObjectReferenceCleanup` pointer to the Context queue, then closes the Context. The Context clone-rollback phase retries the handle first; the later Environment teardown still sees its retained queue entry but must not issue a second Host Release because the handle is already complete. The test asserts exactly two Release attempts total (initial rollback plus one successful retry), both queues drained, and both lifecycle owners completed. This is a deterministic regression for cross-queue shared-handle idempotence, not a redesign of queue ownership. Test is committed but not executed.

## Child Environment shared clone rollback handoff

Added `TestChildEnvironmentSharedCloneRollbackHandleSurvivesContextRetryAndReentrantHandoff`. The test creates a child Environment under the Context project Environment, injects a partial Retain whose rollback Release fails, and deliberately places the exact retry handle in both the child Environment queue and Context clone-cleanup queue. The first Context.Close retry fails and its Release callback re-enters Context registration with the same handle; deduplication must preserve one queue entry and the original Context cleanup token. The second Context.Close retry succeeds, after which child and parent Environment teardown must finish without a second successful-leaf Release. Assertions cover 3 total Release attempts (initial rollback, one failed Context retry, one successful retry), stable token identity, pending dependency counts, child Owner Token registry pruning, and parent/child ordering. Test is committed but not executed.

## Environment detached clone-batch reentrancy regression

Added `TestEnvironmentCloneCleanupDetachedBatchPreservesReentrantSameAndNewHandles`. The first rollback handle's successful retry callback re-registers the exact active handle and transfers a distinct second pending handle while `Environment.Close` is processing its detached batch. The test verifies that the active handle is deduplicated, the distinct handle remains in the live queue for the next Close pass, the completed first handle is removed from the deduplication set, the second handle is not retried prematurely in the current detached batch, and Environment does not mark itself complete while fresh work remains. The next Close retries the second handle and drains both the queue and set. The second handle is created under a separate owner token to model a legitimate callback transfer after this Environment has closed its own admission. Test is committed but not executed.


## StageArray callback panic + snapshot Release failure composition

Added `TestStageArrayCallbackPanicAndSnapshotReleaseFailureRemainRetryable` in `host_argument_stage_array_panic_release_retry_test.go`.

The regression uses the nested UDT/object-array graph and injects two failures in one call:
1. The Host `StageArray` callback panics.
2. One native Release fails while the adapter closes its callback-scoped snapshot.

Assertions verify that the callback panic is converted to an error, the failed Release remains queued, the Host transaction's `Close` callback is not invoked early, a later Adapter.Close retries the pending lease, and source-array/metadata-default leases remain independently owned.

Commit: `160e9f48e7b2e83cb5d93085c7d587c729c3f0f9`.

Validation remains open. Actions run `48481212598` reports failure for both Go 1.23 jobs, but step summaries are empty and log downloads return `BlobNotFound`. A local clone/test attempt also failed before compilation because this environment could not resolve `github.com`. Do not treat this as a source-level diagnosis or a passing test.

The redundant temporary test file `host_argument_stage_array_partial_clone_cleanup_test.go` was removed; the existing `host_argument_stage_array_partial_nested_clone_failure_test.go` already contains broader coverage for the same partial-clone cleanup barrier.
