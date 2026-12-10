# Host Close reentrant cleanup finalization

## Problem

The transaction adapter already retried cleanup queues before invoking the underlying Host transaction's `Close`. A final queue check prevented a Release callback from registering new work during those retry passes and then allowing Host teardown to proceed.

That check did not cover the Host `Close` callback itself. A Host implementation may release native resources during Close, and those releases can re-enter adapter-owned cleanup registration. The old implementation would then mark the adapter closed even though a new cleanup obligation had arrived after the pre-Close check. Because subsequent adapter Close calls were idempotent, that obligation could become unreachable.

## Change

- Track `hostCloseComplete` separately from adapter `closed`.
- After a successful underlying Host Close, inspect both pending cleanup queues while holding the adapter lifecycle mutex.
- If the Host callback registered cleanup, return a retryable barrier error and leave the adapter not-closed.
- A later Close drains the new cleanup and does not invoke the already-successful underlying Host Close a second time.
- Keep the existing behavior when the underlying Host Close itself fails: it remains retryable and may be called again.

## Regression

`TestPublicHostTransactionAdapterRetriesCleanupRegisteredByHostClose` makes the underlying Host Close retain a real native object-reference lease and register its owned Variant for cleanup. It verifies the first Close reports the barrier while the lease remains outstanding, the second Close releases that lease without repeating Host Close, and a third Close is idempotent. The regression asserts exactly one Retain and one successful Release. A second regression injects a one-time Release failure after Host Close has completed: the next adapter Close must preserve the pending cleanup, and a subsequent Close must release it without invoking Host Close again. A third regression makes the Host Close callback panic once and verifies the adapter does not mark Host Close complete, then retries the callback successfully on the next Close. A fourth end-to-end regression forces `StageArray` snapshot cloning to fail on its second native Retain, then forces rollback Release to fail once; it verifies the adapter adopts the pending cleanup handle, retries it before Host Close, and releases the source leases exactly once. A fifth table-driven lifecycle regression blocks `Commit` and `Rollback` independently while another goroutine requests adapter Close; it verifies Close publishes its request, waits for the active terminal callback, and does not invoke the underlying Host Close until that callback exits.

## Validation

The change and regression are committed to the work branch. They have not been executed locally in this session. The latest Actions attempt still fails before exposing any job steps or logs; this is not actionable source-level test evidence. Do not claim gofmt, focused tests, full tests, race tests, or vet passed until a usable Go runner reports those results. Recent repository Actions runs have frequently failed before exposing job steps or logs; that infrastructure state is not evidence of a source-level test failure.


## Additional transaction-terminal synchronization coverage

`TestPublicHostTransactionAdapterCloseWaitsForCommitAndRollback` exercises both terminal operations through the public adapter. Each callback blocks after entry while another goroutine calls Close. The test observes the adapter's close-request and active-operation state, verifies Host Close has not started, releases the callback, and then verifies Close completes exactly once and remains idempotent. This protects the same lifecycle barrier already exercised for StageArray across Commit and Rollback.


## Terminal callback outcome semantics

`TestPublicHostTransactionAdapterPreservesTerminalCallbackOutcome` now covers three terminal failure modes: a Commit panic must carry `ErrHostArgumentCommitOutcomeUnknown`; a returned Commit error must preserve its cause without being mislabeled as an unknown outcome; and a Rollback panic must be converted to a callback error rather than escaping. All three paths then close the underlying Host transaction once. The concurrent Commit/Rollback close test uses atomic callback counters so its assertions do not introduce a race while checking that Host Close remains blocked.


## Conflicting concurrent recovery results

`TestRecoveryCoordinatorRejectsConflictingConcurrentPublicationTokens` places two recovery workers behind the same publication barrier after both have observed the durable CommitDecided state. The workers then report different result tokens for one OperationID. Exactly one token may become the durable Committed result; the other worker must receive `ErrHostArgumentTransactionStateConflict`. This makes the idempotent-publisher contract observable and prevents conflicting publication receipts from being silently accepted.


## Fencing epoch atomicity and test compile repair

A compile-time defect in `TestFileMutationBatchRecoveryLeaseExcludesCompetingOwner` was found during review: the first acquired lease was stored in `first`, but the epoch assertion referenced an undefined `lease` identifier. The assertion now reads the epoch from `first`, validates both lease epoch-provider interfaces explicitly, and checks epochs 1 then 2.

Added `TestMemoryOperationRegistryFencingEpochRejectsStaleMutationsAtomically`. It advances an operation to epoch 4, verifies same-epoch replay is idempotent and lower-epoch advancement is rejected, then proves a stale epoch cannot publish a Committed result or alter the decision/state/token. The current epoch can still complete the transition, and a stale terminal replay cannot replace the committed result.

The existing cross-WAL delayed-owner test remains the integration-level check: owner 1 is delayed, owner 2 publishes epoch 2, and owner 1 must fail active-lease validation before it can mutate Host state. The fencing epoch is a registry guard; the publisher must still enforce the token and epoch atomically at the Host mutation boundary.


## WAL fencing epoch durability

Added `TestWALOperationRegistryPersistsFencingEpochAndRejectsUnfencedMutation`. It reserves and decides an operation, advances its durable recovery epoch to 7, and verifies the legacy unfenced transition API cannot publish a terminal result after fencing has been activated. After closing and reopening the WAL, the test checks that the CommitDecided state, decision marker, and epoch 7 all replay intact; epoch 6 is still rejected, while epoch 7 can complete the commit. This complements the in-memory atomicity test with a persistence/reopen boundary.


## WAL adapter uncertain-Sync recovery

Added two fault-injection tests at the WAL-backed operation-registry layer.

- `TestWALRegistryFencingEpochSyncFailureRequiresReopenAndReconciles` injects a Sync failure after the fencing-epoch frame has been written. The adapter must not report a successful epoch advance or continue serving its stale in-memory view: reads fail closed while the WAL is poisoned. After close/reopen, the surviving epoch 9 record is reconciled, epoch 8 remains rejected, and retrying epoch 9 is idempotent.
- `TestWALRegistryCommitSyncFailureReopensToSingleCommittedResult` injects a Sync failure after a Committed result frame has been written. Reopen discovers the stable result token and recorded commit decision. A same-token terminal replay is accepted, while a conflicting token is rejected without replacing the recovered result.

These tests model the observable outcome when a complete frame survives a failed Sync. They do not simulate power-loss durability or prove that an external Host side effect and the WAL append are one atomic transaction; publisher idempotency by OperationID remains required.


## Cleanup registered during a cleanup retry

Added `TestPublicHostTransactionAdapterRetriesCleanupRegisteredDuringCleanupRetry`. The first Host Close callback registers one native cleanup lease. During the next adapter Close, releasing that lease re-enters the adapter and registers a second, distinct lease while the retry helper is processing its detached batch.

The regression asserts that the second Close returns the cleanup-registration barrier instead of publishing `closed`, while preserving `hostCloseComplete` and never invoking the already-successful Host Close again. A third Close drains the newly registered lease and completes idempotently. Expected native ownership counts are two Retains and two successful Releases, with exactly one underlying Host Close call.

The test is committed but has not been executed. No local gofmt, focused test, full test, race, vet, or Windows Automation result is claimed; the repository's current Actions runner diagnostics remain unavailable.
