# Atomic Automation Resource Group Transfer

Date: 2026-12-07

## Context

Single-resource `TransferTo` intentionally rejects resources participating in dependency links. Moving only one node would leave a prerequisite or dependent resource in the old scope, splitting one cleanup graph across two independent close passes.

## Implementation

Added `AutomationResourceScope.TransferResourcesTo(target, resources...)`.

The operation:

- Rejects nil, duplicate, empty, unowned, closed, closing, or currently-cleaning resources.
- Rejects transfer while the source scope has active `BeginUse` leases.
- Requires every dependency edge touching the selected set to remain entirely inside the set. This checks both selected prerequisites and outside resources that depend on selected resources.
- Validates the entire operation before mutating either scope.
- Moves the selected resources in their original source-registration order and updates each resource's owner while the scope locks are held.
- Preserves cleanup callbacks and dependency pointers; the target scope's existing topological cleanup scheduler remains responsible for release order.

The API deliberately rejects identical source and target scopes rather than treating a group transfer as a no-op. Single-resource `TransferTo` retains its existing same-scope idempotency behavior.

## Regression coverage

Added tests for:

- Transferring a three-node prerequisite chain with the input slice in a different order, then verifying reverse dependency cleanup order.
- Rejecting a partial transfer when the selected resource has a dependent outside the set.
- Rejecting a partial transfer when a selected dependent references a prerequisite outside the set.
- Rejecting empty, nil, and duplicate resource sets without mutation.
- Rejecting transfer during an active source-scope use and allowing it after the lease is released.

## Verification

Changes were committed through the GitHub repository API. No local Go toolchain execution is available in this session. GitHub Actions results must be inspected separately; no test or race-detector pass is claimed.

## Follow-up

- Review whether the API should expose a typed sentinel error for partial dependency groups.
- Add stress/race coverage for concurrent group transfer attempts and target-scope close.
- Audit all call sites that currently work around the single-resource dependency restriction.

## Follow-up hardening

- Added exported sentinel errors: `ErrAutomationResourceTransferGroupIncomplete`, `ErrAutomationResourceInvalidTransferGroup`, and `ErrAutomationResourceScopeInUse`. Callers can now classify rejected transfers with `errors.Is` rather than parsing error text.
- Added typed-error regression coverage.
- Added a 128-iteration race test for group transfer versus target-scope `Close`. The test checks that either the target receives and cleans the whole group, or the source retains and cleans the whole group; both resources must be cleaned exactly once.

## CI diagnostics limitation

The recent GitHub Actions runs report both Linux and Windows jobs as failed. The job-log download endpoint currently returns HTTP 404 and the runs expose no diagnostic artifacts, so the failure cause cannot be established from the available GitHub data. The code has not been represented as passing CI.

- Added a competing-target race test: two goroutines attempt to transfer the same dependency group into different scopes. Across 128 iterations, exactly one transfer must succeed, the winning target must own the complete group, the losing target must remain empty, and cleanup must execute exactly once per resource.

## Owned-value handoff hardening

- `disownAutomationResources` now validates the complete resource set before changing any state. It rejects nil entries, duplicate pointers, resources already closing, resources already discharged, and resources without a cleanup obligation.
- Added `ErrAutomationResourceOwnershipUnavailable` so callers and tests can classify rejected handoffs with `errors.Is`.
- Added regression coverage proving `Replace` and `Take` do not partially disown a live sibling when another resource is already discharged.
- Added a duplicate-pointer test with a timeout to guard against self-deadlock while acquiring resource locks.

## ByRef transaction commit-result semantics

- Audited `AutomationOwnedReferenceTransaction`: Commit publishes all staged cell owners only after every cell version validates; superseded values and private snapshots are then released outside the transaction/cell locks.
- Identified an API ambiguity: a cleanup failure after publication made `Commit` return an ordinary error, which callers could mistake for an uncommitted transaction even though writes were already visible.
- Added `AutomationOwnedReferenceCommitCleanupError`, which explicitly means the transaction committed and only post-commit cleanup failed. The underlying cleanup error remains available through `errors.Unwrap` / `errors.As`.
- Added a regression test that reads the committed value after a cleanup error and retries the retained old-value cleanup.
- This preserves the existing transactional rule: version conflicts publish nothing; post-publication cleanup failures never imply rollback.

## Call-level ByRef batch staging

- Added `AutomationOwnedReferenceTransaction.StageBatch` for call frames that collect several ByRef outputs before publication.
- Every supplied value is independently cloned first. Transaction membership and declared VARTYPE constraints are then checked for the complete set before any staged pointer is replaced.
- A clone/validation/membership failure leaves the previous staged set unchanged; successful staging replaces all supplied cells together. The existing `Commit` remains the single publication point and validates every captured cell version before changing any cell owner.
- Added tests for multi-cell commit and all-or-nothing behavior when one member of a batch is invalid.
- The batch uses cell identity ordering for deterministic validation/cleanup; repeated aliases are naturally represented by one cell map entry, so one variable receives one final staged value.

## Windows COM ByRef result synchronization

- Reworked `NativeAutomationDispatchParameters.SyncByReferences` into a decode-first pipeline: each unique native ByRef cell is decoded and retained before any runtime reference cell is updated.
- Owned reference cells are collected into one `StageBatch` and committed through one `AutomationOwnedReferenceTransaction`. A malformed later native VARIANT therefore cannot leave earlier owned cells published.
- Non-owned reference cells are written only after all native results have decoded successfully. Their external `Write` methods do not currently expose a shared transaction interface, so a failure during this final mixed-cell phase can still leave earlier non-owned cells updated; this remains an explicit integration limitation.
- Caller-storage writebacks remain after runtime-cell publication. Per-argument completion flags make successful writes retryable without repeating already completed cell writes or caller callbacks.
- Retained the transaction after a typed post-commit cleanup error. A later synchronization retry first retries cleanup and does not publish the already-committed batch again.
- Added a Windows regression that supplies one valid owned ByRef scalar followed by an unsupported native VARIANT and verifies neither owned cell is modified.
- Windows CI/build validation is still required; this environment does not provide a local Go toolchain.

- Follow-up compatibility hardening preserves the previous best-effort writeback contract: a failed caller-storage callback no longer prevents independent later ByRef callbacks from running. Successful callbacks are marked complete and are not repeated on retry; only failed callbacks are retried.

## Ordinary ByRef reference transaction batching

- Added `AutomationReferenceTransaction.StageBatch`. It validates the entire ordinary-cell batch (transaction membership, non-ByRef values, Automation validation, and declared VARTYPE) before replacing any staged entry.
- Added regressions for all-or-nothing staging after a later member is invalid and successful multi-cell commit with alias deduplication.
- Updated Windows native ByRef synchronization to publish concrete `AutomationReferenceCell` results through one ordinary-reference transaction instead of calling `Write` once per cell. Custom `AutomationReference` implementations without a concrete transaction adapter retain the compatibility write path.
- Important remaining boundary: ordinary and owned-resource cells still use separate transaction implementations and are currently committed in separate phases. This does not yet provide atomicity across a mixed ordinary/owned call. Also, the Windows adapter currently constructs these result transactions during synchronization, after native Invoke; preserving pre-Invoke snapshots across the full native call is the next required correction.

## Pre-Invoke ByRef snapshots

- `BuildNativeAutomationDispatchParameters` now gathers all concrete ordinary and owned reference cells after native argument construction and opens their transactions before returning DISPPARAMS to the caller. This moves version capture to the pre-Invoke boundary.
- `SyncByReferences` stages decoded native results into those retained transactions instead of taking fresh snapshots after Invoke. A concurrent write between DISPPARAMS construction and result synchronization now produces a transaction conflict rather than being silently overwritten.
- Added a Windows regression that mutates an ordinary reference cell after Build and verifies Sync reports a conflict and preserves the concurrent value.
- Transactions are still committed in two phases (owned-resource first, ordinary second). Mixed ordinary/owned all-or-nothing publication is not yet guaranteed; a unified commit coordinator remains the next task. Build-time snapshot acquisition also requires careful cleanup handling if a later native-call setup step aborts without invoking Sync; lifecycle cleanup must own those open transaction snapshots.

- Added `NativeAutomationDispatchParameters.CloseTransactions` and registered it with the Automation call scope in `InvokeNativeAutomationDispatch`. If setup fails before Invoke, decoding fails before commit, or a prepared call is abandoned, the scope now rolls back retained snapshots and retries retained owned-value cleanup.
- Added a Windows regression covering explicit cleanup of an abandoned pre-Invoke ordinary reference snapshot.
- Remaining limitation: ordinary and owned-resource transactions are captured before Invoke but still commit in separate phases. A shared commit coordinator is needed before mixed batches can guarantee cross-kind all-or-nothing publication.
