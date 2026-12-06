# Automation reference transaction Release reentrancy

Date: 2026-12-07

## Problem

The owned ByRef transaction called staged/snapshot `AutomationOwnedValue.Close` while holding its transaction mutex in `Stage`, `Commit`, `Rollback`, and `RetryCleanup`. A COM Release callback that re-entered `Read` or another transaction operation could deadlock. Cleanup failure handling also needed to retain obligations queued by a callback while an earlier pending list was being retried.

## Change

- Refactored `Stage` so rejected and replaced staged owners are closed after releasing `tx.mu`; failed closes are re-registered in `tx.pending`.
- Refactored `Commit` to publish staged owners while holding the normal commit/cell locks, detach private snapshots, release all locks, and only then close replaced owners and snapshots.
- Refactored conflict and `Rollback` paths to detach private owners under `tx.mu` and release them outside the lock.
- Refactored `RetryCleanup` to detach pending owners before callbacks and merge failures back without overwriting cleanup queued by reentrant callbacks.
- Added regressions for reentrant transaction reads during Rollback and Commit Release callbacks, including a transient Release failure followed by a successful retry.
- Added a 64-iteration concurrent Stage/Commit/Rollback race regression. Exactly one terminal operation must win, and the cell must remain readable with either its original or committed value.

## Validation

- Runtime and regression changes committed to `main`.
- Not execution-verified. GitHub Actions currently reports failed jobs with no step summaries or downloadable job logs; no Go test, race, vet, or Windows Automation pass is claimed.

## Follow-up

- Review `AutomationOwnedValue.Close` and `AutomationResourceScope.Close` for callbacks that re-enter the same owner/scope directly; cell/transaction lock release does not by itself make same-owner recursive Close safe.
- Add transaction stress coverage for concurrent Stage/Commit/Rollback and pending cleanup retry.

## Follow-up: owner and scope recursive cleanup

The follow-up hardens `AutomationOwnedValue`, `AutomationResourceScope`, and `AutomationResource` against recursive Close from external Release callbacks. Cleanup scopes are detached before callback execution; failed scopes remain retryable. Recursive Close returns immediately while an attempt is active. Regression tests cover owner Snapshot/Close reentry, retry after transient failure, and recursive resource/scope Close. This change is committed but not execution-verified.

## Follow-up: Snapshot AddRef reentrancy and lifetime pinning

`AutomationOwnedValue.Snapshot` now pins its source tree with an active-snapshot count, performs `CloneOwnedAutomationValue` outside `owned.mu`, and lets Close defer releasing the source until the final snapshot exits. Replace and Take reject while snapshots are active. A rejected replacement's failed cleanup is retained for retry. Tests cover Clone callback reentry into Close, deferred source release, and Replace/Take rejection. Commit series: `9131e29b`, `ea4a7aeb`, `1e885ce7`. The GitHub Actions run `47682984716` failed for both Go and Windows native Automation jobs; the API exposed no job steps/logs, and local Go validation has not been run.

## Follow-up: Cell and transaction reads no longer clone under locks

Introduced `beginSnapshot` and `snapshotPinned` so cell/transaction state locks can pin an owned value without executing COM callbacks. `Cell.Read` and transaction `Read` now clone after unlocking. Transaction begin captures cell versions and pins all source owners under commit/cell locks, then releases all locks before cloning; failure paths discharge unused pins and temporary owners. Reentrancy tests cover Cell.Close from a Cell.Read Clone callback, Rollback from a transaction Read Clone callback, and Cell.Close from BeginTransaction cloning. Commits: `90cda2b2`, `35a47ad7`, `bfcc77bc`, `b94e8d2d`, `f7f37ef3`. Actions run `47683309084` failed in both Go 1.23 and Windows native Automation jobs, but the Jobs API exposed no steps/logs. Local formatting and test commands remain unexecuted.

## Follow-up: ByRef descriptor validation outside cell locks

`AutomationOwnedByRefValue` now pins the current owner and captures the cell version under `cell.mu`, then clones/releases the validation snapshot outside the lock. It reacquires the lock and registers the declared VARTYPE only if the cell still references the same owner at the same version. Added tests for Clone callback reentry into Cell.Close and concurrent Write during validation. Commits: runtime `0776dbc5`, tests `f8cf68be`. `automation_owned_reference.go` no longer contains direct `.Snapshot()` calls. Actions run `47683605217` reports both Go and Windows jobs failed, but the Jobs API exposes no steps/logs; local Go validation remains pending.

## Follow-up: late Own and Disown/Close race coverage

Added `TestAutomationResourceScopeRetainsLateOwnFailureDuringClose` to prove a late registration whose immediate cleanup fails remains reachable after the active Close pass finishes and is retried by a later Close. Added `TestAutomationResourceDisownAndCloseRaceHasSingleOwner` (128 iterations) to assert exactly one ownership outcome between concurrent Disown and Close. Test commit: `fa55fe0a`. Not gofmt/test/race/vet verified.

## Follow-up: atomic resource transfer in OwnedValue Replace/Take

Found that iterating `AutomationResource.Disown` could partially transfer old cleanup obligations if a later resource was already closing. Added `disownAutomationResources`, which locks the resource set, validates the entire transfer before mutating any entry, and then disowns atomically. `Replace` now also cleans a rejected replacement outside the owner lock and retains failed cleanup for retry. Added `TestAutomationOwnedValueReplaceAndTakeDoNotPartiallyDisown`. Commits: runtime `00f92831`, test `87bc5263`. Actions run `47683919985` shows both jobs failed but exposes no steps/logs; no local Go validation has been performed.

## Follow-up: concurrent Snapshot drain and CI runner diagnosis

Added `TestAutomationOwnedValueCloseWaitsForAllConcurrentSnapshots`, covering two overlapping clone callbacks while Close defers source release until the final snapshot completes. Test commit: `c7eba266`. Further inspection of raw Jobs API for run `47683919985` shows both jobs had empty `steps`, `runner_id=0`, and empty `runner_name`, failing within 2–3 seconds; the run's artifact list is empty. This is evidence of no runner assignment, not evidence of a Go compilation/test failure. No local gofmt/test/race/vet has been run.

## Follow-up: propagate owned VT_BYREF snapshot cleanup failures

`AutomationValue.Validate` previously deferred `CloseOwnedAutomationValue(current)` for owned VT_BYREF snapshots but discarded the Release error. It now joins validation and cleanup errors, including base-type mismatch. `AutomationValueToVariant` now closes owned ByRef snapshots on type mismatch, validation failure, or conversion failure; successful conversion transfers the cloned references to the returned Variant for caller cleanup. Added `TestAutomationValueValidatePropagatesOwnedByRefSnapshotReleaseFailure` and `TestAutomationValueToVariantClosesOwnedByRefSnapshotOnTypeMismatch`. Commits: `8a25a1df`, `121d87bb`, `82d8de08`, `1c82ab58`. No local Go validation performed.

## Owned VT_BYREF SAFEARRAY nested conversion failure

Added TestAutomationValueToVariantReleasesOwnedByRefArraySnapshotOnNestedConversionFailure. The test builds an owned ByRef SAFEARRAY whose first element is an explicitly owned COM wrapper and whose following Decimal value exceeds VBA Decimal range. Recursive conversion fails after visiting the object. The outer ByRef conversion must close the complete independent snapshot exactly once while leaving the cell's original wrapper untouched; closing the cell then releases the original exactly once. Test commit: 48236b6359c0ac64c395e09d238d6344ca17a2de. No local Go tests or formatting commands were run.
