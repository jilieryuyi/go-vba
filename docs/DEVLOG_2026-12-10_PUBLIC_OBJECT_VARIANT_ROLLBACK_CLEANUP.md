# Public object-bearing Variant Rollback failure and Close retry

Date: 2026-12-10

## Coverage

Extended the external public Session transaction fixture to inject a Rollback error and a sequence of Close outcomes.

Added `TestExternalSessionObjectVariantRollbackFailureRetainsCloseRetry`:

1. VBA mutates a scalar field in a UDT containing a nested Host object.
2. Host Stage returns an injected error.
3. Host Rollback returns an error, leaving private staged state owned by the adapter.
4. The first Host Close also fails.
5. The invocation error must preserve Stage, Rollback, and Close causes.
6. The staged scalar and nested object identity remain inspectable after failed Rollback.
7. Session.Close retries only the pending Close; it must not retry Rollback or Commit.
8. The second Close succeeds.

## Expected lifecycle

`Begin -> Read -> Stage(error) -> Rollback(error) -> Close(error) -> Session.Close -> Close(success)`

Commit count must remain zero, Rollback count exactly one, and Close count two.

## Validation

Committed as `7c70b9e`. Tests were not executed locally; CI status is pending. Do not claim a passing test.

## Next

Test repeated Session.Close after a transient cleanup failure and inspect the ownership/release contract for private staged object graphs that survive a failed Rollback.


- CI update: Actions run `48546819136` completed with both Go 1.23 jobs failing. GitHub again returned `steps: null` and `logs_url: null`; the failure reason remains unavailable. The new test is not verified as passing.

## Repeated Session.Close retry coverage

Extended `TestExternalSessionObjectVariantRollbackFailureRetainsCloseRetry` to cover a second transient failure during `Session.Close` itself. The sequence is now: invocation cleanup Close fails, the first explicit Session.Close retry fails, the next Session.Close succeeds, and a subsequent Session.Close remains idempotent.

The assertions require the same pending transaction Close obligation to survive both failures; Rollback remains exactly once and Commit remains zero. Transaction Close is called exactly three times, with no extra call after successful cleanup.

- Commit: `ca06e37`.
- Validation: CI triggered by the test commit; no local Go execution was available. Do not claim a passing test until the workflow provides actionable logs.
- Next: audit whether adapter-owned staged object snapshots have a clearly documented release path after failed Rollback, and add an observable lease-balance regression where the public fixture can model owned native references.

## Close callback panic retry coverage

Extended the repeated cleanup regression to inject a panic from the underlying Host transaction `Close` callback during an explicit `Session.Close` retry. The panic carries a sentinel error and must remain discoverable with `errors.Is`; the following retry must successfully close the same pending transaction, while a later Session.Close remains idempotent.

The fixture preserves the earlier invocation-cleanup Close error, then exercises the panic on the first explicit retry and success on the next retry. Rollback remains exactly once and Commit remains zero.

- Test commits: `d7e8f22`, corrected callback sequence in `12715b7`.
- CI for `12715b7`: queued at documentation update time; previous CI runs fail almost immediately before exposing job steps or runner details. Do not claim test success until a runner executes it.
- Next: use the Actions run details/logs to determine whether CI is failing before checkout/runner allocation or during Go tests; continue auditing adapter-owned native object lease accounting.

## Cleanup dependency edge/owner reconciliation

Hardened `publicHostArgumentTransactionAdapter.validateCleanupQueueLedger`. It now cross-checks each dependency edge's dependent and prerequisite IDs against the same atomic pending-token snapshot, and verifies that both edge owner labels exactly match the owners recorded for those IDs. A missing endpoint, empty label, or stale/mismatched owner now fails closed before the underlying Host transaction Close callback can run.

Added `TestPublicHostTransactionCleanupLedgerValidatesDependencyEdgeOwnership`, which builds a real Stage-snapshot prerequisite and Clone-Rollback dependent, places both obligations in their corresponding adapter retry queues, and verifies the complete queue/token/edge ledger is accepted and remains registry-valid.

- Implementation commit: `34b6cd5`.
- Regression test commit: `c9028be`.
- CI run `48548723287` failed before allocating a runner (both jobs have empty runner names and zero steps). This is not evidence of a Go test failure; local execution remains unavailable in this workflow.
- Next: strengthen fault-injection coverage for cleanup dependency handoff/queue reconciliation, and investigate repository Actions execution availability independently from code validation.

## Adversarial cleanup queue/token ledger drift coverage

Added `TestPublicHostTransactionCleanupLedgerRejectsQueueTokenDrift` with four independently constructed invalid ledgers:

- one cleanup token is represented in two retry queues;
- the registry contains an outstanding obligation that no retry queue owns;
- a token is attached to a queue whose owner does not match its registry owner;
- a cleanup payload exists without its corresponding token.

Each case asserts that adapter reconciliation rejects the state with `ErrCleanupDependencyInvariant`. This complements the valid Clone Rollback → Stage Snapshot dependency-edge fixture and the implementation's edge endpoint/owner cross-check.

- Regression test commit: `07194bf`.
- The test is committed but has not been executed locally. GitHub Actions runs in this repository continue to terminate before runner allocation; the job-log endpoint currently returns 404 because no runner log artifact exists.

## Dependent Stage snapshot panic/retry ordering

Added `TestDependentStageSnapshotReleasePanicPreservesDependencyAndRetries`.

The regression constructs a real owned object-reference snapshot and a Clone Rollback → dependent Stage Snapshot cleanup edge. It verifies:

1. The dependent Stage snapshot cannot be released while Clone Rollback remains pending.
2. Once the prerequisite completes, a panic from the snapshot's native Release callback is recovered and the dependent cleanup obligation remains in its retry queue.
3. The Token returns to its retryable owner after the panic.
4. A later retry releases the lease exactly once, removes the queue entry, and discharges the final registry obligation.
5. An additional close of the already released snapshot does not double-release the native lease.

- Test commits: `8236748` and `7e23ed9` (the latter adds the required `errors` import).
- The test has not been run locally; GitHub Actions runner allocation remains unavailable. No passing test result is claimed.

## Retryable cleanup-token completion after callback re-entry

Fixed a ledger recovery gap in all three Host cleanup queues (Clone Rollback, Stage snapshot, and dependent Stage snapshot).

Previously, a cleanup callback could re-enter the cleanup registry and add a dependent obligation after the queue's `CanComplete` check but before `Complete`. The native resource release could therefore succeed while token completion was blocked. The old path recorded a sticky invariant error and dropped the payload from its queue, leaving a pending token without a retry entry.

The new behavior restores the token from its in-flight owner to its queue owner and retains the payload whenever `Complete` is blocked. A later pass can retry the already-released handle/snapshot idempotently and complete the token after the newly registered blocker is discharged. A failed completion is treated as a retryable dependency block rather than a permanent registry corruption.

Regression coverage:
- `TestCloneRollbackTokenCompletionBlockRetainsRetryQueueEntry`
- `TestStageSnapshotTokenCompletionBlockRetainsRetryQueueEntry` (covers both ordinary and dependent Stage queues)

The tests inject a dependency from inside the native Release callback, precisely between the readiness check and token completion. They verify queue retention, owner restoration, successful convergence after blocker completion, and no duplicate native Release.

Implementation commit: `80f5952`.
Test commits: `38adcc2`, `43c145e`.
GitHub Actions run `48550764133` failed immediately with empty steps and `runner_id=0`; no Go test output was produced. Tests have not been run locally, so passing status is not claimed.

## Partial failure across sibling dependent Stage snapshots

Added `TestDependentStageSiblingCleanupFailureDoesNotRepeatSuccessfulRelease`.

The test creates two dependent Stage snapshots sharing one Clone Rollback prerequisite. One native Release callback fails on its first attempt while the sibling succeeds. It verifies that the successful sibling is removed and its Token completed, the failed sibling alone remains queued with its original owner, and the shared Clone Rollback prerequisite remains blocked. A later retry releases only the failed sibling; the successful sibling's native Release is not repeated. The dependency registry validates after both the partial and final drain.

Test commit: `0a54971`.

## Multi-layer dependency DAG with failure at every cleanup level

Added `TestStageCleanupRetriesMultiLayerDependencyDAGInOrderAcrossFailures`. Three Stage snapshots form a strict chain (A before B before C), while the retry queue is scanned in reverse. Each native Release fails once when its node first becomes eligible. Six retry passes verify that blocked prerequisites are not released early, each level retains its token owner until successful completion, only the currently eligible level is retried, and completed levels are never released again. The registry validates after every pass and reaches zero pending obligations at the end.

Test commits: `0a3f649`, `3002698`, `8c1c664`.

## Fork-join cleanup DAG and native Release panic recovery

Added two regression tests:

- `TestStageCleanupRetriesForkJoinDependencyDAGAcrossFailures` builds a diamond dependency graph: one root prerequisite waits for two sibling branches, and both branches wait for a shared leaf. Each eligible node fails on its first native Release attempt. The retry pass assertions verify that the leaf and branches discharge in dependency order, the root remains blocked until both branches complete, the queue shrinks monotonically, and the registry reaches zero pending obligations.
- `TestStageSnapshotReleasePanicRetainsQueueAndRetries` injects a panic from the native Release callback. It verifies panic-to-error recovery, preservation of the Stage queue entry and token owner, registry validity, successful retry, and final convergence without losing the cleanup obligation.

Test commits: `1c5de20`, `000493c`.

## Cross-queue Clone Rollback → Dependent Stage regression

Added `TestCrossQueueCloneRollbackPrerequisiteBlocksDependentStageUntilRetry`. It creates a real partial-clone rollback handle and a separately queued dependent Stage snapshot, then links their cleanup tokens across queue domains. The test verifies that the dependent Stage queue cannot release early, the Clone Rollback first retry can fail without losing its owner/queue record, and the dependent Stage remains blocked until the Clone Rollback retry succeeds. It then checks exactly-once dependent release, zero pending tokens, registry validity, and idempotent snapshot close.

Test commit: `7a269a5`.
