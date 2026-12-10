# Development status addendum — 2026-12-10 mixed cleanup queues

## Implementation

- Updated `publicHostArgumentTransactionAdapter.Close` to retry pending clone-rollback cleanup and staged-snapshot cleanup during the same Close pass.
- The previous sequential early-return behavior could starve the stage queue whenever clone rollback failed (or vice versa, if the order changed). Close now invokes both retry helpers and joins their errors.
- Each retry helper continues to restore only failed entries. Successful entries are not requeued.
- The existing post-retry queue check remains the Host Close barrier, including cleanup obligations registered reentrantly while either batch is running.

## Regression

Added `TestPublicHostTransactionCloseRetriesBothCleanupQueuesInOnePass` in `host_argument_transaction_mixed_cleanup_test.go`.

The test prepares:
- a pending recursive clone rollback whose immediate rollback and first Close retry fail;
- an independent staged snapshot whose first Close retry fails.

It asserts that one Close pass attempts both queues, both failed obligations remain queued, Host Close is withheld, a later pass drains both queues, and Host Close is invoked exactly once. It also checks the caller-owned source array's independent lease accounting and Close idempotence.

## Commits

- `328998a` — retry both cleanup queues in each Close pass.
- `0f80724` — add mixed-queue regression.
- `4e2dbeb` — correct deterministic failure budgets in the fixture.
- `9d2fc9a` — correct final source lease accounting assertion.

## Validation status

The GitHub connector currently reports no commit status entries for the latest commit. No local Go toolchain execution is available through this workflow, and no passing test, race, vet, or Windows Automation result is claimed. The regression is committed but remains unverified until it is executed by CI or locally.

## Next

- Inspect the next cleanup edge: when one queue succeeds while the other queue's callback registers new work into the already-drained queue.
- Add a mixed success/failure/reentrant-registration regression to prove the final queue barrier catches both same-queue and cross-queue additions.
- Restore actionable CI logs and run focused tests before broad validation.

## Cross-queue reentrant registration follow-up

Added `TestPublicHostTransactionCloseBarrierCatchesCrossQueueRegistration` to `host_argument_transaction_mixed_cleanup_test.go`.

The staged-snapshot Release callback registers a pending clone rollback after the Clone queue has already been processed in that Close pass. The test asserts that the final queue barrier detects the new Clone obligation, withholds Host Close, and allows a subsequent Close to drain it before closing the Host transaction.

Validation update:
- GitHub Actions run `48500568104` was created for this change.
- Both Go 1.23 and Windows native Automation jobs reported failure, but GitHub returned `steps: null` and `logs_url: null`; downloading either job log returned `BlobNotFound`.
- The failure therefore cannot be attributed to a source/test assertion from available evidence. No passing CI or local Go test result is claimed.

## Bidirectional cross-queue registration coverage

Expanded `host_argument_transaction_mixed_cleanup_test.go` with two complementary cases:

- `TestPublicHostTransactionCloseDrainsLaterQueueRegisteredByEarlierQueue`: successful Clone Rollback Release registers a new Stage snapshot cleanup. Since Stage is processed later in the same pass, Close drains it immediately.
- `TestPublicHostTransactionCloseBarrierCatchesCrossQueueRegistration`: successful Stage snapshot Release creates a *new* partial Clone rollback obligation after the Clone queue was already drained. The final barrier must reject Host Close, and the next Close retries the new handle before closing the Host transaction.

The fixtures now use actual independently retained object-reference leases for Stage snapshots and check the native lease accounting against the clone rollback only; ordinary source object references are not treated as owned leases.

Validation update:
- Latest test commit: `e4a8cd6`.
- GitHub Actions run `48501409376`: Go 1.23 and Windows native Automation jobs both report failure.
- Job metadata again has `steps: null` and `logs_url: null`. No actionable logs are available, so the source-level cause remains unknown. No passing test result is claimed.

## Host Array metadata clone dependency ordering

The public Host transaction adapter now preserves reverse-acquisition cleanup order for array snapshots:

- `ReadArray` and `StageArray` first acquire an independently owned array snapshot, then acquire the metadata `ElementDefault` clone.
- If the later metadata-default clone partially fails and its rollback Release also fails, cleanup of the earlier array snapshot is retained in a dedicated dependent queue.
- Adapter `Close` retries Clone Rollback first. The dependent snapshot queue is retried only after the Clone queue has completed without error and remains empty, including after the independent Stage queue has run.
- If the prerequisite rollback still fails, the earlier snapshot remains untouched and Host `Close` is not called. A later `Close` retries the prerequisite and then the dependent snapshot.
- Independent Stage snapshot obligations continue to be attempted even when Clone Rollback fails; only explicitly dependent snapshots are blocked.

Regression coverage:
- `TestStageArrayMetadataDefaultCloneFailureRetainsBothCleanupQueues` now asserts that a failed later metadata clone blocks release of the earlier array snapshot until retry succeeds.
- `TestReadArrayMetadataDefaultCloneFailureBlocksEarlierSnapshotCleanup` covers the equivalent ReadArray ownership path. Both tests inject failures into every nested snapshot leaf and the first prerequisite retry, then verify that the dependent snapshot remains pending until the prerequisite succeeds.
- The final Close barrier includes the dependent snapshot queue.

Latest implementation commits: `e659a6b`, `de9836b`, `124aee7`, `1b95243`, `fcdae2d`.

Latest test-fixture correction: `a44e71a` sets the injected Release-failure budget to cover the partial metadata rollback, both nested array-snapshot leaves, and the first adapter retry. This ensures the regression actually observes the blocked state before the successful retry.

CI diagnostics for the dependency-ordering batch:
- Workflow run `48502538080` reports failure for both Go 1.23 and Windows native Automation jobs.
- Both jobs expose `steps: null` and `logs_url: null`; downloading the job log returns GitHub storage `BlobNotFound`.
- This is not sufficient evidence to attribute the failure to the new code or to claim a test pass. Local Go test execution was not available in this work session.

## Host Adapter integration with CleanupDependencyRegistry

The Host transaction adapter now uses the existing interpreter `CleanupDependencyRegistry` as an explicit lifecycle ledger for its pending cleanup obligations:

- Every pending Clone Rollback and Stage snapshot receives a stable dependency token with a queue-specific owner.
- When an array metadata-default clone rollback fails, the Clone token is registered as a dependent of the earlier array snapshot token. The registry therefore refuses to complete the Stage snapshot token while Clone Rollback remains pending.
- Each Close retry transfers tokens from their queue owner to a dedicated in-flight owner before invoking the cleanup callback.
- Failed cleanup records the failure and transfers the token back to its retry-queue owner. Successful cleanup completes the token.
- Dependent Stage cleanup checks `CanComplete` before releasing the snapshot.
- Before the underlying Host transaction Close callback, the adapter validates the registry and requires its pending count to be zero. Registry registration or invariant failures fail closed rather than crossing the Host Close boundary.

Regression tests now verify both StageArray and ReadArray paths:
- The dependency registry reports the earlier snapshot as blocked while metadata Clone Rollback is pending.
- Failed retries return token ownership to the appropriate retry queues.
- Successful retries leave a valid registry with zero pending tokens.

Implementation commits for this integration: `1bdf0ed`, `83ba4be`, `88b2464`, `c6fa3ef`, `590a90f`, `595d18c`, `70701c5`.

CI diagnostics for the registry integration:
- Code/test commit `70701c5` triggered workflow run `48503704388`.
- Both Go 1.23 and Windows native Automation jobs report failure, but both expose `steps: null` and `logs_url: null`.
- Direct job-log retrieval returns GitHub storage `BlobNotFound`. A retry of the preceding run also produced the same no-step/no-log failure.
- No local Go test execution was available in this session. The new integration and regression assertions therefore remain unverified by an executable test result; no passing status is claimed.

## Queue/token ledger reconciliation

A further Host Close invariant now reconciles the retry payload queues with the dependency registry:

- Every queued cleanup payload must have exactly one non-nil token.
- Each token must still be owned by the queue that stores its payload.
- Registry owner counts must exactly match queue lengths.
- No in-flight token may remain when Host Close is considered.
- Unknown registry owners and payload queues without a registry are rejected.

The validation is performed after retry callbacks have completed and immediately before the underlying Host transaction Close callback. It prevents a bookkeeping defect (for example, a lost token slice entry) from silently allowing an untracked native lease to cross the Close boundary.

Regression coverage: `TestHostCleanupLedgerRejectsMissingQueueTokenAndRecovers`. It deliberately detaches a Stage token, verifies that the ledger detects the mismatch, restores the exact token, then exercises a one-shot Release panic and successful subsequent Close retry.

Implementation commits: `b4cee86`, `5802f1e`, `5453b31`, `6d75f42`.

CI for the queue/token ledger regression commit `6d75f42`:
- Workflow run: `48504432239`.
- Go 1.23 and Windows native Automation jobs both report failure.
- Both jobs again expose `steps: null` and `logs_url: null`; there is no diagnostic output establishing a source or test failure.
- Failed jobs were re-run once; no successful test result has been observed at the time of this note.
- Local `go test` was not executed in this session. The ledger reconciliation and new regression test remain unverified by an executable test result.

## Atomic dependency-graph snapshots and Host ledger reconciliation

The dependency registry now exposes `SnapshotWithDependencies()`, which captures pending token identities/owners, dependency edges, lifecycle events, and invariant validation under one registry lock. Token and edge slices are deterministically ordered and detached from registry state.

The Host Adapter's queue-ledger validator now consumes this atomic graph snapshot rather than combining separate `Validate()` and `PendingOwners()` observations. This avoids reconciling queue payloads against owner counts captured from different registry moments. It also verifies that every dependency edge resolves to live token owners before the underlying Host Close boundary.

Regression coverage:
- `TestCleanupDependencySnapshotWithDependenciesIsAtomicDetachedAndOrdered` validates deterministic token/edge ordering, owner capture, detached snapshots, and event history.
- `TestStageArrayMetadataDefaultCloneFailureRetainsBothCleanupQueues` and `TestReadArrayMetadataDefaultCloneFailureBlocksEarlierSnapshotCleanup` now assert the exact Host Clone Rollback -> dependent Stage Snapshot graph edge.

Implementation commits: `49b4f0c`, `2d6241d`, `841766a`, `fe28fb7`.

CI diagnostics for the atomic dependency snapshot changes:
- Regression code commit `fe28fb7` triggered workflow run `48504925232`.
- Go 1.23 and Windows native Automation jobs both report failure, but both expose `steps: null` and `logs_url: null`.
- The failed jobs were re-run once; no usable step output or successful test result was available when this note was written.
- No local Go test execution was available in this session. The atomic snapshot API and new graph assertions therefore remain unverified by an executable test result.

## Dependency readiness projection and one-to-one queue reconciliation

The registry's `CleanupDependencyInfo` now includes a `Ready` projection. It is computed under the same lock as the token snapshot and is true only when no pending dependent obligation must complete before that token. This gives a future cleanup scheduler a stable readiness signal without re-reading individual tokens or interpreting dependency edges independently.

The Host Adapter ledger now enforces a strict one-to-one mapping:
- A token ID cannot appear in more than one queue entry.
- Every queue token must exist in the atomic Registry snapshot and have the expected owner.
- The number of unique queue token IDs must equal the total pending Registry token count.

This closes a subtle hole where a duplicated token could satisfy queue length and aggregate owner-count checks while another pending token was absent from the payload ledger.

Regression coverage:
- `TestCleanupDependencySnapshotWithDependenciesIsAtomicDetachedAndOrdered` additionally verifies dependent tokens are Ready while their prerequisite token is not.
- `TestHostCleanupLedgerRejectsDuplicateTokenAcrossPayloads` verifies duplicate identity is rejected and a restored one-to-one mapping passes validation.

Implementation commits: `42e4704`, `d8d7c2c`, `6f6d5ba`, `ccbae19`.

CI diagnostics for the readiness and duplicate-ledger regression changes:
- Code/test commit `ccbae19` triggered workflow run `48505402515`.
- Go 1.23 and Windows native Automation jobs both report failure, but both expose `steps: null` and `logs_url: null`.
- Failed jobs were re-run; this run still provides no usable step output. No local Go test execution was available.
- The readiness projection and duplicate-token regression therefore remain unverified by an executable test result.

## Host cleanup readiness is now enforced at dispatch boundaries

The Host cleanup dependency edge is oriented as `Clone Rollback (dependent) -> Stage Snapshot (prerequisite)`. Under the registry's established cleanup semantics, dependent obligations are discharged before their prerequisite obligations. Consequently, Clone Rollback is Ready first and the Stage snapshot prerequisite remains blocked until Clone Rollback completes. The separately named dependent Stage snapshot is similarly blocked behind its Clone Rollback token.

An earlier graph assertion added during the snapshot work described this edge in the opposite direction. The assertion has now been corrected to match the registry contract and the existing Host retry behavior. Both nested array failure tests explicitly assert the Clone Rollback token is Ready and the dependent Stage token is blocked.

The Clone Rollback and independent Stage retry helpers now check `CanComplete()` before transferring ownership or invoking cleanup. The dependent Stage helper already performed this check. This means readiness is enforced at every Host queue dispatch boundary rather than being a diagnostic-only projection.

New regression:
- `TestHostStageCleanupSchedulerRunsReadyTasksAndDefersBlockedPrerequisites` creates two Stage obligations with a dependency, verifies the ready task is released while the prerequisite remains queued, then verifies the prerequisite becomes eligible and is released on the next pass.

Implementation commits: `07c3a53`, `42d85c4`, `b489c07`.

CI diagnostics for the Host readiness-dispatch changes:
- Initial scheduler regression commit `b489c07` triggered workflow run `48506016782`.
- Both Go 1.23 and Windows native Automation jobs reported failure, but the job response again contained `steps: null` and `logs_url: null`; failed jobs were re-run without obtaining diagnostic output.
- The scheduler test was then corrected to use a non-panicking counting lease, so the test specifically measures dependency readiness rather than one-shot Release panic behavior. This follow-up commit is `4e6958f`; no workflow run was returned for that commit at the time of this note.
- No local Go test execution was available. These changes must be treated as unverified until a CI run exposes executable test results.
