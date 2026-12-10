# Environment clone cleanup queue synchronization — 2026-12-10

## Problem

`Environment.retainPendingCloneCleanup` appends failed clone-transaction rollback handles to an Environment-owned slice and deduplication map. Unlike `Declare`, several callers can reach this path while holding only an Environment read lease (notably concurrent `GetOwned` calls). Multiple readers are admitted concurrently, so the queue and set could be mutated concurrently.

The Close path also detaches a batch and invokes Host Release callbacks outside the queue mutation. Reentrant callbacks must still be able to register fresh cleanup obligations without corrupting the detached batch.

## Change

- Added `pendingCloneCleanupMu` to protect the Environment-level clone-cleanup queue and deduplication set.
- Serialized insertion and deduplication in `retainPendingCloneCleanup`.
- Detached the Close retry batch under the mutex, then invoked cleanup callbacks without holding the mutex.
- Serialized successful-handle removal and merged failed older handles ahead of callback-enqueued fresh work under the mutex.
- Added a locked queue-count helper and protected the diagnostic snapshot of the deduplication set.
- Kept variable-cell cleanup queues separate; they have their own ownership and lifecycle paths.

## Regression coverage

`TestEnvironmentPendingCloneCleanupConcurrentRetentionDeduplicatesHandle` launches 64 concurrent registrations of the same retry handle. It verifies one queue entry and one deduplication entry remain, Close retries the underlying Release exactly once, the queue drains, and the owner token completes.

The existing detached-batch reentrancy regression remains in place to verify that callback-enqueued new work is not retried prematurely in the active batch.

## Validation

GitHub Actions run `48468149146` completed with both Go 1.23 and Windows native Automation jobs marked failed, but the Jobs API returned `steps=null` and `logs_url=null`. No runner steps or test output are available. This is not evidence of a source-level test failure or a passing test run.

No local Go checkout is available in this execution, so `gofmt`, focused tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` remain unverified.


## Follow-up: registration during an active detached retry

Added `TestEnvironmentCloneCleanupRetentionDuringDetachedRetryPreservesBothBatches`. The first cleanup handle blocks inside its Release callback after Environment.Close detaches the batch. A second goroutine then transfers a distinct retry handle into the live queue. After the first callback is released, the test verifies the failed older handle and the callback-era handle are both retained for the next Close pass, neither is retried prematurely, and both owner tokens drain after the retry.

The test commit is `f59529b780d9defddc4121fa6bf3e13376c5784c`. Actions run `48468326450` again returned both Go 1.23 jobs as failed with `steps=null` and `logs_url=null`; no runner steps or test output are available. Validation remains unverified.


## Follow-up: concurrent distinct-handle registration

Added `TestEnvironmentPendingCloneCleanupConcurrentDistinctHandles`. It creates 32 independent failed clone-rollback handles, transfers them concurrently into one Environment, verifies that all 32 queue entries and deduplication entries are retained, and then verifies Close retries every handle exactly once and drains every owner token. This complements the same-handle contention test: one covers deduplication under contention, the other covers loss/corruption risks when all concurrent registrations are distinct.

Test commit: `1a803da3be8c5b6499fbd58acb5c740ee1b639a8`. No workflow run was returned for this commit at the time of this update; no test result is claimed. Local Go validation remains unavailable.


## Follow-up: competing stale-owner handoffs

Added `TestCleanupDependencyTransferFromConcurrentStaleHandoffsHasSingleWinner`. Sixty-four goroutines concurrently attempt `TransferFrom` using the same expected source owner but distinct destination owners. The test requires exactly one winner, verifies all stale contenders receive `ErrCleanupDependencyOwnerMismatch`, checks the source/destination owner ledger and registry invariants, and confirms a stale follow-up transfer cannot overwrite the winning owner. This exercises the token's compare-and-transfer atomicity at the registry lock boundary.

Test commit: `bee28643ce1ee236ab14954413fe072faeb53183`. GitHub Actions run `48468888738` was queued when recorded; no result is claimed.


## Follow-up: transfer versus completion race

Added `TestCleanupDependencyTransferFromRacesWithCompletionAtomically`, running 64 barrier-synchronized races between `TransferFrom` and `Complete` on the same token. Completion must always discharge the obligation; the transfer may either linearize first (and then completion follows it) or lose and report `ErrCleanupDependencyCompleted`. Every round checks the source/destination owner counts, empty pending ledger, empty completed-token owner, event ordering, and `Validate()` invariants. This directly covers the handoff/teardown boundary where a stale queue transfer can race with final resource release.

Test commit: `38ce007070000aa7c863f4430ae2e52ac4006d90`. CI status was not yet queried when this entry was written; no local Go test result is claimed.


## Follow-up: stale completed-handle handoff

A further audit found that per-Environment deduplication alone did not prevent a completed `PendingObjectReferenceCleanup` from being re-enqueued when an older propagated error was observed again after its original queue had drained. `Environment.retainPendingCloneCleanup` now checks the handle's synchronized status and ignores a completed handle before queue insertion. In-flight handles are deliberately not filtered: their active retry may still fail and must remain eligible for ownership transfer.

Added `TestEnvironmentDoesNotRequeueCompletedCloneCleanupFromStaleError`. It captures the original propagated error, lets `Environment.Close` complete the pending handle, then feeds the stale error back into the same Environment. The test checks that neither queue nor deduplication set is resurrected and that a second Close does not invoke Release again.

Code commits: `dcf42fa31abcaa9dceb9c4ab13c7accbc218af27`, `51bb7315f91e53eb64990a8b6b4a801013318449`; regression test: `88353fba5ec3c85fa950f6a9fff02267a2535a9f`. CI run was not returned for the test commit; no local Go test or race result is claimed.


## Follow-up: completed cleanup must not cross into another owner

Added `TestEnvironmentRejectsCompletedCloneCleanupTransferredAcrossOwners`. The test creates a failed partial-clone rollback owned by one Environment, lets that Environment successfully drain the handle, then propagates the original error to a second Environment. The receiving owner must reject the already-completed handle without populating either its pending queue or deduplication set, and its Close must not repeat the Release callback. This extends the stale-error regression from same-owner replay to cross-owner propagation.

Test commit: `8218b67c0b99d6b049758cf94c18389676d42c6e`. No CI run or local Go test result is claimed.


## Follow-up: EvaluationContext rejects completed clone-cleanup handoffs

The same stale-handle issue also existed at the EvaluationContext queue boundary. `retainPendingCloneCleanup` now checks the synchronized `PendingObjectReferenceCleanup.Status()` before creating a queue entry or cleanup-dependency token. It filters only completed handles; retrying/in-flight handles remain eligible for ownership transfer. Added `TestEvaluationContextDoesNotRequeueCompletedCloneCleanupFromStaleError`, which completes a partial-clone rollback through an external owner and then replays its old handle into a context, asserting that neither the clone queue, retained-set, nor dependency registry gains a phantom obligation.

Implementation commit: `545d6ea907de9a3a1e88f706b8ac7e3f9b88512b`; test commits: `35677fdd8da81437eca8f305d511d102a8b96f3a`, `18f0f918240b6e4356743deea16d54688276ff4b`. Local Go validation remains unavailable.


## Follow-up: preserve an in-flight cleanup handoff

Added `TestEvaluationContextRetainsInFlightCloneCleanupHandoff`. The test blocks a concurrent `PendingObjectReferenceCleanup.Retry()` inside the acquired lease's Release callback, transfers the still-retrying handle to an EvaluationContext, and verifies the queue, retained set, and dependency token are all created. After the external retry completes, Context.Close must drain the transferred handle and complete the token without invoking Release a third time. This explicitly protects the distinction between `retrying` and `complete`: only completed handles are rejected at admission.

Test commit: `b88ea245fa0ae7f9ea813b11d3eaf925272511e8`. Local Go validation remains unavailable.


## Follow-up: Close while another owner is retrying the same handle

Strengthened `TestEvaluationContextRetainsInFlightCloneCleanupHandoff`: after the external retry enters its blocking Release callback and the handle is retained by the context, the test now calls `EvaluationContext.Close` before unblocking that retry. The context must receive `runtime.ErrObjectReferenceReleaseInProgress`, preserve exactly one queue entry, retained marker, and dependency token, and report no queue/token diagnostic mismatches. Once the external retry completes, a second Close must drain the now-completed handle, complete the original token, and avoid an extra Release. This covers the token/queue consistency boundary across an actual failed Close attempt, not only a handoff followed by a later successful retry.

Extended test commit: `2b7c00ad2a24e20242e46947caa627e5af86f645`. Local Go validation remains unavailable.
