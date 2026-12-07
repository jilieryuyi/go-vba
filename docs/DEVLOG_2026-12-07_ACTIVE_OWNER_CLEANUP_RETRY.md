# Active Automation cell owner cleanup retry — 2026-12-07

A failed nested COM clone during `AutomationOwnedReferenceCell.Read` can leave rollback cleanup attached to the still-active source `AutomationOwnedValue`. The cell-level `RetryCleanup` previously drained detached owners and cell-level scopes only, so callers had to close the cell before the active owner's retained rollback scope could be retried.

`AutomationOwnedReferenceCell.RetryCleanup` now also invokes `RetryPendingCleanup` on the active owner, outside the cell mutex and under the existing serialized cell cleanup pass. Added `TestAutomationOwnedReferenceCellRetryCleanupDrainsActiveOwnerSnapshotRollback` to force a nested clone failure after one acquired reference, fail its rollback Release once, and verify the cell-level retry drains the obligation without closing the cell.

Validation: pending runner-backed Go, race, vet, and Windows Automation execution. The latest Actions runs observed before this change failed with `runner_id=0` and no job steps, so those failures did not execute tests.


## Reentrant Close during active-owner cleanup retry

Added `TestAutomationOwnedReferenceCellRetryCleanupReentrantCloseDuringActiveOwnerRetry`. The nested snapshot rollback Release callback re-enters `cell.Close()` while the cell-level cleanup pass is already active. The regression asserts that the cell closes without deadlock, the rollback clone is released exactly once, the source owner is subsequently released exactly once, and a later retry is idempotent.

Commit: `c4eb43a0`. Validation remains pending because recent GitHub Actions jobs have failed before runner allocation (`runner_id=0`, no job steps); no successful Go/race/vet/Windows result is claimed.


## Cell cleanup completion status API

Added `AutomationOwnedReferenceCell.RetryCleanupStatus() (complete bool, err error)`, matching the transaction cleanup-status contract. `RetryCleanup()` remains source-compatible and delegates to the status API. A concurrent/re-entrant pass now reports `complete=false` rather than returning a nil error that callers could mistake for a fully drained cell. Completion also checks the active owner's retained cleanup scopes and in-progress state; any cleanup error keeps the status incomplete for that pass.

Regression: `TestAutomationOwnedReferenceCellRetryCleanupStatusReportsReentrantPassIncomplete` forces a nested clone rollback Release failure, retries it, and checks that a callback re-entering the status API sees an incomplete pass while the outer pass eventually reports complete. Commits: `b1674c0d` (API), `c9d214e0` (test), `8c5ef2f4` (conservative completion result).

Validation: the latest test and API Actions runs failed before runner allocation (`runner_id=0`, zero steps). No Go test, race, vet, or Windows native test has been executed by those runs.


## Serialize single-owner transaction cleanup with status queries

Fixed a status-observability race in `AutomationOwnedReferenceTransaction.closeOneOwned`. Stage replacement and rejected-stage cleanup previously called `owner.Close()` without acquiring the transaction `cleanupMu`, unlike batch cleanup and `RetryCleanupStatus`. A concurrent status query could therefore acquire the mutex, observe empty pending queues, and report completion while the single-owner Release callback was still running.

Single-owner cleanup now uses `cleanupMu.TryLock`. If another cleanup pass is active (including callback re-entry), it reserves the owner's stable cleanup order and queues the owner under `tx.mu` instead of blocking or invoking Release concurrently. Otherwise it holds the cleanup mutex across the external callback and pending-state update. Added `TestAutomationOwnedReferenceRetryCleanupStatusObservesStageReplacementRelease`, which blocks a superseded staged owner's Release and asserts the status query reports incomplete until the callback returns.

Commits: `e6db7acd` (fix), `f31bac87` (regression test). CI validation is pending; runner allocation failures have prevented the recent Go and Windows jobs from executing.


## Re-entrant Stage cleanup is deferred behind the active Release

The single-owner cleanup serialization changes callback re-entry semantics intentionally: when a Release callback re-enters Stage and that Stage candidate must be rejected/closed, `closeOneOwned` cannot invoke a second Release concurrently. It queues the new owner in the transaction cleanup queue and lets the outer cleanup pass finish. Updated `TestAutomationOwnedReferenceCommitRetainsReentrantRejectedStageCleanup` to assert only the outer callback runs during Commit cleanup; the subsequent retry releases queued owners in reverse acquisition order (`N`, then `O`).

Regression expectation update: `49a46711`.


## Transaction lifecycle is distinct from cleanup completion

Added the exported `AutomationOwnedReferenceTransactionState` values `Active`, `Committed`, `RolledBack`, and `Conflicted`, plus `LifecycleStatus() (state, cleanupComplete)`. The transaction's existing `closed` guard remains for source/internal compatibility; the explicit state records the terminal business outcome. Commit sets `Committed` at publication, before external Release callbacks run; a post-publication cleanup failure therefore reports `(Committed, false)` until `RetryCleanupStatus` drains the outstanding work. Conflict and Rollback receive distinct terminal states. LifecycleStatus is non-blocking with respect to active cleanup callbacks.

Regression coverage verifies Active, Committed-with-pending-cleanup, Committed-after-retry, RolledBack, Conflicted, and lifecycle observation during an in-flight Commit Release callback. Commits: `18e6d8de` (API), `f89edd63` (state tests), `3a70e00a` (assertion cleanup), `ead85f90` (in-flight status test).

CI has not yet executed these tests; recent workflow jobs have failed before runner allocation.


## Multi-cell commit atomicity regression coverage

Added `automation_owned_reference_multicell_atomicity_test.go` with two transaction-level regressions:

- A successful two-cell `StageBatch`/Commit publishes both staged values and advances both cell versions exactly once.
- A version conflict in the later identity-sorted cell prevents publication to every staged cell; the earlier cell retains its original value/version while the independently written conflicting cell retains its external update.

Both tests also assert the terminal transaction lifecycle and cleanup completion. Commit: `96f6bf2d`.

The tests are committed but have not run in CI: the latest Actions jobs continue to terminate with `runner_id=0` and zero steps, before Go test execution.


## Terminal transaction outcomes survive failed rollback/conflict cleanup

Extended lifecycle regression coverage to the remaining terminal paths. A Rollback whose snapshot Release fails remains `RolledBack` with cleanup incomplete; after retry it remains `RolledBack` with cleanup complete. A version conflict that also encounters snapshot Release failure remains `Conflicted` throughout retry. The conflict test also verifies the concurrent Write publishes its new value/version even though releasing the superseded owner reports an error, so Commit must not mistake that cleanup error for an unpublished Write.

Commits: `5b05e887` (rollback/conflict lifecycle tests), `945854a3` (assert publication-before-release-error semantics). Tests are committed but have not yet been executed by a functioning CI runner.


Test refinement: the rollback lifecycle regression now separately verifies that the still-active source Cell owner has its own independent fail-first Release obligation after the transaction snapshot has been retried. Cell.Close surfaces that late failure and Cell.RetryCleanupStatus drains it. Commit: `8fe073ed4098c17c75b495d881913825525b0e47`.

The conflict-path regression additionally reads the Cell after Write reports the injected old-owner Release failure and asserts that value/version are already published as `(2, 1)`. Commit: `f03ff8c55ed10f2a854a2216fde96ac30dae4d8c`.


## Recoverable invocation fingerprint uses the preflight identity snapshot

Fixed a repeated adapter callback in `beginHostArgumentTransaction`: the coordinator identity is now captured from the already validated descriptor and reused when computing the recoverable invocation fingerprint. Fingerprint preparation no longer calls `Coordinator.Identity()` a second time after preflight. This avoids stateful/panicking adapter callbacks being re-entered at a later phase and keeps the fingerprint tied to the exact identity snapshot validated for this invocation.

Added `TestRecoverableHostTransactionFingerprintReusesPreflightCoordinatorIdentity`, using a coordinator that panics if `Identity()` is called more than once. It verifies one preflight identity sample, one `BeginOperation`, no fallback `Begin`, and a populated fingerprint.

Commits: `186605a6aedceb7936970277c20cae234606d73b` (fix), `a73eac1d8c1797d45793d6f6a9aee289b772ff2c` (regression test). CI has not yet executed test steps on allocated runners.


## Forwarded transactional scalar aliases across nested VBA frames

Added `TestHostProcedureTransactionPreservesForwardedScalarAliasesAcrossFrames`. The test passes one Host-owned scalar location through two ByRef parameters into an outer procedure, forwards both aliases into a nested procedure, and mutates through each alias. It verifies live alias semantics (the second write observes the first), one canonical transaction location, one Commit/publication/version increment, and exactly one transaction lifecycle.

This extends existing source-level alias coverage into the Host transaction boundary. No runtime implementation change was needed: the current per-invocation location registry and shared procedure reference cells correctly preserve aliasing across nested frames.

Commit: `aa934a88c91821de1f112a2a9d0934ca5282b93b`. CI runner allocation remains unavailable; test execution is pending.
