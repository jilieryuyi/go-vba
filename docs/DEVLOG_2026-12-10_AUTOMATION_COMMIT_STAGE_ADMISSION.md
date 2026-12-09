# Automation transaction Commit admission during Stage — 2026-12-10

## Finding

Tracking in-flight operations fixed premature cleanup-completion reports, but a separate semantic race remained: `Commit` could publish the transaction while `Stage` was still cloning its candidate outside `tx.mu`. The Stage would later observe the closed transaction and reject its candidate, while Commit had already returned success without including that Stage call.

## Change

Added a dedicated `activeStages` counter, separate from `activeOperations`:
- Stage increments both counters before invoking Clone and decrements them only after candidate acceptance/rejection and cleanup handling.
- `AutomationOwnedReferenceTransaction.Commit` rejects with an explicit in-progress error while any Stage operation remains active. The transaction stays active, allowing the caller to retry Commit after Stage returns.
- The combined ordinary/owned ByRef transaction coordinator applies the same admission rule before acquiring publication locks.

Read operations remain tracked for cleanup completion but do not block Commit: their source snapshot pins preserve resource lifetime while publication proceeds.

## Regression test

Added `TestAutomationOwnedReferenceCommitRejectsInFlightStage`:
- blocks candidate Clone;
- verifies Commit is rejected and transaction remains active;
- releases Clone and verifies Stage succeeds;
- retries Commit and verifies the staged value is committed.

Commits:
- `4343c60fd2f25ed79042ab09852781425aa56981` — reject Commit while Stage is in flight.
- `31a3b4c89322a3a877dfa6b711e20863fc9cc7c9` — add Commit/Stage race regression test.

## Validation

No local Go execution is claimed. Run:

```sh
gofmt -w internal/runtime/automation_owned_reference.go internal/runtime/automation_owned_reference_commit_inflight_stage_test.go
go test ./internal/runtime -run 'TestAutomationOwnedReferenceCommitRejectsInFlightStage' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedReferenceCommitRejectsInFlightStage' -count=30
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up: StageBatch admission gap

A follow-up audit found that `StageBatch` clones candidates directly rather than delegating to `Stage`, so the original in-flight counter did not cover batch cloning. A concurrent Commit could therefore publish before the batch was installed.

The batch path now acquires the same `activeOperations` and `activeStages` admission counters before cloning and releases them on every return path. This preserves the same retryable Commit behavior as single-value Stage.

Added `TestAutomationOwnedReferenceCommitRejectsInFlightStageBatch`, which blocks a batch candidate clone, verifies Commit is rejected while the transaction remains active, then releases the clone and verifies a subsequent Commit succeeds.

Commits:
- `f6d782963f46b68d90a59c8530b0ac6cfb6c0180` — track in-flight batch stages.
- `dc11ab9b88966ae990676e9143a794cd6cebc079` — cover Commit racing StageBatch.

## StageBatch failure atomicity regression

Reviewed the batch implementation's prepare/publish boundary. Candidates are cloned into a private map first; existing `tx.staged` entries are replaced only after every candidate clone and validation succeeds under `tx.mu`. Added a regression test that first stages two values, then makes the second candidate clone fail in a replacement batch. The test verifies the first candidate did not partially overwrite the old staged value, both original staged values remain readable, and a later Commit publishes those original values.

Commit:
- `873900880752f92a97308f8004d1ba2dc7aa4a87` — verify StageBatch failure atomicity.

No local Go test execution is claimed. Run the focused StageBatch tests repeatedly and under the race detector, then run the full suite.

 
## Overlapping StageBatch operations

Added `TestAutomationOwnedReferenceCommitWaitsForEveryConcurrentStageBatch` to cover the multi-operation admission boundary rather than only a single blocked batch:

- Starts two StageBatch calls against separate cells and blocks both candidate clones.
- Releases the first batch and waits for it to publish while the second remains in flight.
- Verifies Commit is still rejected and LifecycleStatus remains active/incomplete.
- Releases the second batch, then verifies Commit succeeds and cleanup is complete.

This protects the counter semantics when StageBatch calls overlap: Commit must wait for the entire active-stage set to drain, not merely observe that one batch completed.

Commit:
- `61fadbd45bb9c0186b597a8dd586845ae87eda27` — cover overlapping StageBatch admission.

Validation remains pending; no local Go test or race-detector result is claimed.


## Rollback while multiple StageBatch clones are in flight

Added `TestAutomationOwnedReferenceRollbackDuringConcurrentStageBatches`:

- Starts two independent StageBatch operations and blocks both candidate clones.
- Calls Rollback while both operations are admitted but have not published candidates.
- Verifies the transaction outcome becomes RolledBack while cleanup remains incomplete (the in-flight operations are still outstanding).
- Releases both clones and verifies each StageBatch rejects its candidate because the transaction is terminal.
- Retries cleanup and verifies the lifecycle reaches (RolledBack, true).

This documents and tests the intended distinction between transaction outcome and cleanup completion: Rollback may establish the terminal outcome immediately, but lifecycle cleanup cannot be reported complete until all admitted Stage operations have finished and their rejected candidates have been disposed.

Commit:
- `bd6136a558cc656e91b45eeed39c3cbc5613eb8f` — cover Rollback during concurrent StageBatch.

Validation remains pending; this change has not been run locally or confirmed by CI.


## Rollback/StageBatch ownership accounting

Strengthened the concurrent rollback regression after reviewing the existing single-Stage rollback race test. The multi-batch test now captures each cell's Release count immediately after Rollback, then verifies that each rejected batch contributes exactly one candidate release. It also inspects the terminal transaction to ensure there are no residual pending owners, clone-cleanup scopes, staged owners, or snapshots before declaring cleanup complete.

This makes the test assert resource ownership accounting, not only the terminal state and error return.

Commit:
- `0afaa5a68ca8bda38ca05f97a49c6e7a2d3aa8ea` — assert rejected StageBatch candidates are released.

## CI diagnostic review

The repository's `.github/workflows/ci.yml` already runs formatting, the full Go 1.23 test suite, Linux race detection, and `go vet`; the Windows job runs formatting, tests, and vet. Both jobs are configured to upload diagnostic logs as artifacts even after failure.

The previously observed failed run (`48404111261`) has no listed artifacts, and its job-log endpoint returned a missing-blob response. Therefore the failure cause remains unverified. No workflow change or passing result is claimed.


## Failed StageBatch while a peer batch remains in flight

Added `TestAutomationOwnedReferenceFailedStageBatchDoesNotCompleteWhileAnotherBatchIsInFlight`:

- Runs two StageBatch calls concurrently against separate cells.
- The first batch fails during provider cloning and returns a partial clone whose first Release attempt fails.
- Verifies the partial-clone cleanup is retried in acquisition order and the failed batch returns its provider error.
- Keeps the second batch blocked and verifies the transaction remains Active with cleanup incomplete.
- Verifies Commit remains rejected while that independent StageBatch is in flight.
- Releases the second clone, confirms that batch can still stage successfully, then rolls the transaction back and checks terminal cleanup completion.

The test covers the important distinction between a failed StageBatch and the lifetime of its peer operation: one batch's failure must neither publish partial candidates nor make the transaction appear quiescent while another admitted batch is still active.

Commit:
- `066edd90a4dc5661ef742d1dad28404f2bc58fd3` — cover failed StageBatch concurrent with an in-flight batch.

Validation remains pending; no local Go or race-detector execution is claimed.


## CI result for the concurrent failure regression

The push run for commit `066edd90a4dc5661ef742d1dad28404f2bc58fd3` was observed:

- Run: `48405087800`
- Linux `Test (Go 1.23)`: failed
- Windows `Windows native Automation (Go 1.23)`: failed
- No workflow artifacts were listed; job-step and log endpoints did not expose diagnostic content.

The failure is real, but its cause cannot be established from the available GitHub run metadata. In particular, this record does not attribute the failure to the new regression test or claim that the test passed. A follow-up must obtain the actual job output or reproduce the run in an environment with the repository checked out before changing runtime behavior.


## Retained partial-clone cleanup panic with a peer StageBatch in flight

Extended `automation_owned_reference_stage_batch_failure_inflight_test.go` with `TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight`:

- One StageBatch receives a provider error together with a partially allocated clone.
- The partial clone's first cleanup attempt panics; the runtime must classify the panic and retain the cleanup scope for retry.
- A second StageBatch remains blocked in its Clone callback throughout the first batch's failure and cleanup attempt.
- The transaction must remain Active / cleanup incomplete, and Commit must remain rejected while that peer operation is admitted.
- After the peer batch finishes, Rollback retries the retained partial-clone cleanup, empties the cleanup queue, and reaches RolledBack / cleanup complete.

This complements the transient-Release-error case by verifying that panic recovery does not discard ownership obligations or prematurely declare quiescence.

Commit:
- `613de88053a6990bc9bc7f86afbcf3c7056dc41b` — retain partial-clone cleanup panic while a peer batch is in flight.

No matching push workflow run was visible when checked; this test has not been reported as passing.


## StageBatch failure queues cleanup during an already-running Release pass

Added `TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass` to `automation_owned_reference_stage_batch_failure_inflight_test.go`.

The test uses a blocking Release callback to hold one cleanup drain open while a concurrent StageBatch encounters a provider error and a partially allocated clone whose first cleanup attempt fails. It verifies:

- the second StageBatch returns its provider failure without waiting for the active cleanup pass;
- its partial-clone cleanup obligation is retained exactly once in `pendingCloneCleanup`;
- completion of the first pass does not overwrite or lose the newly queued obligation;
- Rollback subsequently retries and drains that obligation, with exactly two total cleanup attempts and an empty clone-cleanup queue.

This exercises the detached-queue merge boundary directly: work admitted while callbacks are running must survive the current pass and remain available to the next one.

Commits:
- `e4990da77031f88e30ab629bf910c8d1d9683a5c` — add the interleaving regression.
- `f1275a085ec95509e5b6db6569ce41c60d97acb3` — add the synchronization import required by the test.

The test has not been executed locally; CI status must be checked separately.


The interleaving regression also now registers a test cleanup guard for its blocking Release callback. If an assertion fails before the normal release point, the callback is still unblocked, preventing a leaked goroutine from obscuring the original failure.

- `ac8ab52d12a28f428db872b8b3abf26cbc17dcdd` — guarantee callback release on test failure.


The two peer-StageBatch barrier tests in `automation_owned_reference_stage_batch_failure_inflight_test.go` now use a shared `sync.Once`-guarded release helper registered with `t.Cleanup`. This ensures both blocked Clone callbacks are released on assertion failure as well as on the normal path, without double-closing the channel. The earlier blocking-Release interleaving test retains its own equivalent guard.

- `89a657ee5e177d3bdb16192f9b961523a457b9e5` — guarantee StageBatch clone barriers are released when tests fail.


The same idempotent test guard is now used by the blocking-Release interleaving test as well. All three tests in this file share `registerStageBatchGateRelease`, so normal-path unblocking and `t.Cleanup` cannot race into a double close.

- `01d4fde326140f1c1fdd9e70852c4ecc8743fee7` — use the common idempotent barrier guard in all three interleaving tests.


## Cleanup metadata drain invariants

Extended the in-flight Rollback and partial-clone-panic regressions to assert that a completed cleanup leaves no transaction bookkeeping behind: `pending`, `pendingCloneCleanup`, `pendingOrder`, `pendingCloneOrder`, and `inFlightCloneCleanup` must all be empty after rejected in-flight candidates and retained partial-clone scopes have been drained. This checks not only resource release, but also that acquisition-sequence identities do not remain attached to a terminal transaction.

- `5c0f0dbe11d3a575835c6b69879a2dafb8afe4f3` — assert all owner/clone cleanup tracking is cleared after concurrent Rollback drains rejected StageBatch candidates.
- `c23f931e8159b2d0a098499f05b503c11b006637` — assert the same bookkeeping invariant after retrying a retained partial-clone cleanup panic.


## Preserve Stage admission order across concurrent Clone completion

A concurrency audit found that cleanup sequence numbers were assigned after `NewAutomationOwnedValue` returned. Because provider Clone callbacks execute outside the transaction lock, two overlapping Stage operations could complete in the opposite order from their admission; the later-completing operation would incorrectly receive the newer sequence and be released first during Rollback. The same completion-order issue existed for each candidate inside StageBatch.

The transaction now reserves a sequence immediately before invoking each provider Clone and transfers that exact sequence to either the successful owner or a partial-clone cleanup scope. This keeps the transaction's deterministic LIFO policy independent of callback latency, while retaining the existing rule that provider callbacks run outside `tx.mu`.

Added two deterministic regressions:
- `TestAutomationOwnedReferenceRollbackUsesStageAdmissionOrderNotCloneCompletionOrder`
- `TestAutomationOwnedReferenceRollbackUsesStageBatchAdmissionOrderNotCloneCompletionOrder`

Both start operation A first, block both provider callbacks, let B finish first, then verify Rollback still releases B before A because B was admitted later.

Commits:
- `9374f674dce2512f707f65e52bfadc18b4e267d3` — reserve cleanup order before provider Clone and preserve it for partial clone rollback.
- `caa5e17df3840e90659f3a5d849cbb45f6047630` — cover concurrent Stage completion inversion.
- `3df157a9fdc630164788726b71bfc813d9190445` — cover concurrent StageBatch completion inversion.

Validation: source and test files were read back from GitHub after each change. No local Go test or race-detector execution is claimed; run the focused tests repeatedly and under `-race`, then the full runtime suite.


CI follow-up for this change set: GitHub Actions created runs `48407062066`, `48407154374`, `48407209796`, and `48407257819`; each reports failure for both the Go 1.23 test job and the Windows native Automation job. The corresponding job-log download endpoints currently return `404 BlobNotFound`, and the job-step summaries are empty, so the failure cause cannot be established from the available run metadata. Treat CI as failed/unresolved, not as a passing validation. The focused regression tests and full suite still require an executable test run with accessible output.
