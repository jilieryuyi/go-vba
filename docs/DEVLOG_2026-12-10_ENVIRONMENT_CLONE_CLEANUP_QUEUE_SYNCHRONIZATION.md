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
