# Host transaction fixture rollback on durable commit failure (2026-12-10)

## Change

Added `TestAtomicMutationTestStoreRollsBackMemoryWhenDurableCommitFails` to the restartable Host atomic-mutation contract fixture.

The fixture now routes persistence through `commitLocked`. It snapshots all transaction-owned fields before persistence and restores them if the durable commit reports an error. The test injects a commit failure after the adapter has entered the mutation path and verifies:

- ExpectedBefore remains authoritative in memory.
- ownership token and fencing epoch do not advance;
- applied-side-effect count and idempotency outcomes remain unchanged;
- no initial durable snapshot is left behind;
- a later retry commits ExpectedAfter and one idempotency outcome;
- a fresh store instance reopens that committed result.

## Scope

This is a test-fixture contract check, not a production Host store implementation. The fixture's persistence error is injected before the filesystem publication sequence; it does not prove rollback after an ambiguous post-rename directory-sync failure. A production Host must provide a real transaction that atomically commits side effects and the idempotency ledger. A process-local mutex is not cross-process serialization.

## CI

The preceding receipt-sync workflow and its retry both failed. Job log retrieval returned `BlobNotFound`, preventing diagnosis. The new commit's workflow must be inspected separately; no local test result is claimed.

## CI result

The push workflow for test commit `99b226a` ran as `48569650346` and completed with both jobs failed: Go 1.23 (`149233853706`) and Windows native Automation (`149233853911`). The GitHub job-step endpoint returned empty step arrays and the job-log endpoint is unavailable for the preceding workflow attempts. This prevents attributing the failures to the new test or to runner/setup infrastructure. The repository CI state remains red/unexplained; no test pass is claimed.


## Rename failure-window coverage

Extended the same test fixture with two deterministic boundaries:

- `TestAtomicMutationTestStoreRollsBackBeforeRenameFailure`: a failure before rename leaves the previous snapshot authoritative; in-memory state, fencing owner, epoch, side-effect count, and idempotency ledger roll back. A subsequent retry commits once.
- `TestAtomicMutationTestStoreReconcilesAmbiguousPostRenameCommit`: a failure immediately after rename returns an error because directory durability is unconfirmed, but the complete new snapshot is already visible. The fixture reloads that snapshot into memory, and an idempotent retry does not duplicate the Host side effect.

The staging file is explicitly closed on the injected pre-rename failure so cleanup is portable to Windows.

These remain deterministic test-fixture scenarios. The post-rename test establishes visible-snapshot reconciliation, not survival across power loss or a filesystem crash. File Sync and Directory Sync failures still need independent, real-operation seam coverage.


## Transaction snapshot timing correction

A review of the expanded fixture found that rollback snapshots must be captured before any mutation, not inside the commit helper after state has already been changed. The fixture now captures state, ownership token, fencing epoch, applied count, and a copy of the idempotency map immediately after acquiring the transaction mutex; the commit helper receives that pre-mutation snapshot. On persistence error it either restores that snapshot (pre-publication failure) or reloads the visible new snapshot (post-rename ambiguity). This correction is included in commit `7af4b3f`.

The workflow for the snapshot-timing correction commit `7af4b3f` ran as `48570260346`; both Go 1.23 (`149236049730`) and Windows native Automation (`149236048960`) failed. Job logs again returned `BlobNotFound`, and step summaries were empty. The failure remains unexplained; no successful test run is available.


## Staging and directory-sync failure coverage

Added table-driven pre-publication checks for failures after temp-file write, after temp-file sync, and immediately before rename. Each verifies that the in-memory transaction fields return to their pre-mutation values and that no snapshot is published.

Added `TestAtomicMutationTestStoreReconcilesDirectorySyncError` on non-Windows platforms. It injects an error after the directory sync operation has been invoked, checks that the already-renamed snapshot is reconciled into memory, and verifies an idempotent retry does not duplicate the side effect.

The directory-sync error is injected after the real directory Sync call in this fixture. It exercises the ambiguous-error handling path, but is not a faithful simulation of every filesystem's failure semantics. There is still no injected OS-level Close failure, nor a process-crash/power-loss test.

Implementation commit: `ea9b9d7`.


## Close boundary and snapshot identity hardening

Added an injected failure immediately after the staging file's real Close and included it in the pre-publication rollback table.

More importantly, ambiguous-commit reconciliation now compares the reopened snapshot against the complete intended transaction image (state, owner token, fencing epoch, side-effect count, and idempotency outcomes). A merely valid but stale snapshot is no longer accepted as proof that the current transaction was published.

Added `TestAtomicMutationTestStoreDoesNotMistakeOldSnapshotForPublishedMutation` to preserve this distinction when a prior committed snapshot already exists. This is a test-fixture correction, not production storage code.

Implementation commit: `388f33d`.

The workflow for `388f33d` ran as `48570806557`; Go 1.23 (`149237991581`) and Windows native Automation (`149237992257`) both failed. Step summaries were empty and both log downloads returned `BlobNotFound`. The result is recorded as unexplained; no test pass is claimed.
