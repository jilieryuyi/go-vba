# 2026-12-22 — Owned-reference transaction timeout continuation

## Repository state

- Repository: `jilieryuyi/go-vba`
- Target branch: `main`
- HEAD inspected before this note: `23a3ac774b7933d3db2a92b683e7c74ce7193ad1`
- Latest commit: `docs: record StageBatch cleanup retry fix`
- CI is intentionally excluded from development decisions per user instruction.

## Plan and progress

| Item | Status | Progress |
|---|---|---:|
| Reconcile current-main source and prior failure report | Complete | 100% |
| Preserve the StageBatch partial-clone cleanup retry fix | Complete (source-reviewed; execution not verified here) | 100% |
| Identify the remaining Commit/Read/Close timeout wait site | Blocked on complete goroutine dump and exact failing checkout SHA | 40% |
| Apply the smallest synchronization correction, if a lock cycle is proven | Not started | 0% |
| Extend the existing owned-reference regression tests | Not started; keep in `internal/runtime/automation_owned_reference_test.go` | 0% |
| Run focused and full local Go tests where an exact checkout is available | Not run in this environment | 0% |

## Findings

1. The preceding StageBatch regression was fixed in commit
   `2fef539c0f8458295cb379bdbc2f846b68245a67`. When a batch clone partially
   fails, its cleanup scope and already-cloned owners are enqueued and the
   shared ordered cleanup drain is now attempted. The cleanup queue sorts
   owners and clone scopes by their common acquisition sequence and releases
   newest resources first.
2. Current source keeps the transaction implementation and its tests together
   in `internal/runtime/automation_owned_reference.go` and
   `internal/runtime/automation_owned_reference_test.go`; no new test file is
   needed.
3. Reviewed `Commit`, `closeOwners`, `RetryCleanupStatus`, transaction
   `Begin`, and cell `Read`. Commit releases cell locks and the global
   commit mutex before invoking Release callbacks. Cleanup uses a non-blocking
   `TryLock` to avoid waiting on a callback that re-enters cleanup.
4. The remaining named regression,
   `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases`,
   follows Begin → Stage → Commit → Read → Close synchronously in its test
   body. The previously supplied timeout excerpt did not include the blocked
   test goroutine's frame. Current source review alone does not prove a lock
   cycle or justify changing synchronization.
5. Prior test summaries have varied substantially (including broad failure
   counts and a single named timeout), and the supplied excerpts do not
   establish that the test process was built from the current remote HEAD.
   Treating a failure count without the exact checkout SHA as a source defect
   would risk changing correct code to match stale output.

## Next actions

1. Obtain the exact checkout SHA used by the failing `go test` invocation.
2. Capture the complete, untruncated timeout goroutine dump, especially the
   test goroutine and all goroutines holding or waiting on transaction, cell,
   owner, and cleanup locks.
3. Reproduce the named test against that exact revision, then against current
   `main`.
4. Only after the blocked frame establishes a concrete lock-order or lifecycle
   defect, make the minimal fix and add the regression case to the existing
   `automation_owned_reference_test.go`.
5. Run focused tests and then `go test ./... -count=1` locally when the
   checkout is available. Do not inspect or use CI results.

## Validation boundary

- Source review completed for the current remote branch.
- No local Go test, build, vet, or gofmt result is claimed because this
  environment cannot obtain a local checkout from github.com.
- No speculative synchronization change was made.


## Follow-up failure report — 2026-12-22

User supplied a new local run summary: 176 failing tests, including:

- `TestAutomationOwnedReferenceFailedStageBatchDoesNotCompleteWhileAnotherBatchIsInFlight`: observed only one partial-clone Release attempt instead of the expected immediate retry.
- `TestAutomationOwnedReferenceStageBatchCloneFailureUsesUnifiedLIFOCleanup`: observed only `PartialStageCandidate`, missing its retry and the earlier successful candidate cleanup.
- `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases`: timed out after 10 seconds; the supplied stack is truncated in the middle of the timeout alarm goroutine and does not include the blocked test goroutine's frames.

### Reassessment

- Current remote `main` is `4aacfd30c0f86a78b3ed39f6ffec72f3e18bd90c`; the owned-reference implementation and test blobs are unchanged from the prior review.
- Current `StageBatch` failure path explicitly enqueues the partial-clone scope and earlier successful owners, then calls `RetryCleanupStatus`. That method uses `cleanupMu.TryLock`; when another cleanup pass owns the mutex it deliberately returns `(false, nil)` without waiting. The new observed single-attempt result is consistent with the drain being skipped because the mutex is busy, but the test's blocked peer is in a Clone callback, not visibly in a cleanup callback. The local checkout SHA and full call/lock trace are needed to distinguish a stale/different checkout from an actual unexpected cleanup owner.
- The mixed LIFO case should flow through one sequence-sorted queue: the partial clone's reserved batch sequence is later than the earlier successful candidate's sequence. Since the observed result omits both the retry and earlier candidate, instrument/inspect the exact local revision's queue contents and cleanup-lock ownership before changing ordering.
- The Commit timeout test body is a straight-line Begin → Stage → Commit → Read → Close case using a fixture whose Close callback only increments a counter. The remote source review does not reveal a conclusive lock cycle. The truncated alarm goroutine is not diagnostic.

### Updated plan

| Item | Status | Progress |
|---|---|---:|
| Reconcile current remote source with new three-test report | Complete | 100% |
| Explain StageBatch queue/drain path and isolate the TryLock branch | In progress; needs local checkout SHA and lock trace | 65% |
| Confirm LIFO sequence values at enqueue and drain on failing checkout | Blocked on exact checkout / focused reproduction | 35% |
| Diagnose Commit timeout from blocked goroutine frames | Blocked on complete timeout dump | 20% |
| Apply minimal source fix and extend existing grouped tests | Not started; no speculative change | 0% |
| Local focused/full test verification | Not run; repository cannot be cloned in this execution environment | 0% |

### Required diagnostic input

To make a safe code change, the next report needs:
1. `git rev-parse HEAD` from the checkout that produced the 176 failures.
2. The complete, untruncated `go test` timeout dump from the first `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases` timeout, including every goroutine after the alarm goroutine.
3. If available, a focused run of the three named tests with `-count=1 -v`; CI remains excluded.

No implementation change is justified until these establish whether the local checkout matches remote `main` and identify the cleanup lock owner / blocked Commit frame.


## Repeated report — 2026-12-22 (same three failures)

The user repeated the same 176-failure summary and the same truncated timeout excerpt. No local checkout SHA or additional goroutine frames were included, so this is not new diagnostic evidence.

### Current source cross-check

- Inspected branch HEAD: `b500ad709ab88b79c23128b36ae2a7b1b68ad0e9`.
- `StageBatch` does enqueue the `AutomationCloneError.Cleanup` scope and already-cloned batch owners before calling the shared `RetryCleanupStatus` drain.
- `RetryCleanupStatus` uses `cleanupMu.TryLock()`; if another drain owns the mutex it returns `(false, nil)` immediately. This is intentional for Release-callback re-entry, but means an external caller can leave the just-enqueued obligations pending until a later retry. Changing this to a blocking lock without a re-entry-safe design can deadlock a Release callback that re-enters Stage/cleanup.
- The LIFO queue sorts owner and partial-clone cleanup obligations by acquisition sequence, descending. The expected sequence in the supplied regression is partial clone (newer) retry, then earlier staged candidate.
- `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases` is straight-line and uses a fixture with non-blocking Clone/Close callbacks. The current source does not establish which operation is blocked. The supplied output again ends before the test goroutine stack.

### Plan update

| Item | Status | Progress |
|---|---|---:|
| Recheck current main against repeated three-failure report | Complete | 100% |
| Make StageBatch cleanup drain safe under concurrent/re-entrant cleanup | Needs a reproducible lock-owner trace; no safe change proven | 65% |
| Verify unified LIFO acquisition sequence in failing local checkout | Blocked on exact checkout SHA | 35% |
| Locate Commit timeout frame and lock owner | Blocked on untruncated stack | 20% |
| Minimal code fix and focused regression validation | Not started; no speculative patch committed | 0% |

No source or test file was changed in this follow-up. The repeated truncated report does not justify a safe synchronization change. CI remains excluded.


---

## Follow-up report — 2026-12-24: StageBatch re-entry, Replace close-window, and retry completion

The latest supplied local report names three failures on the user's checkout:

- `TestAutomationOwnedReferenceTransactionStageBatchCleanupPanicReentryQueuesDisplacedOwner`: the rejected candidate's cleanup callback is followed by `initial-staged` during the same rejected `StageBatch` call.
- `TestAutomationOwnedValueReplaceRetainsCleanupWhenOwnerClosesBeforeEnqueue`: the owner is closed but still has one pending cleanup scope after the replacement close-window race.
- `TestAutomationOwnedReferenceLifecycleStatusRetainsReentrantRetryIncompleteState`: after the deferred reentrant retry, `LifecycleStatus` reports `(rolled_back, true)` instead of `(rolled_back, false)`.

### Current remote-main inspection

- Remote `main` was rechecked at `24cc3813516d7165f49d7301444b7f25aa3fb499`.
- The StageBatch failure path calls `closeOwners` for rejected candidates. A reentrant StageBatch can replace an existing staged owner, and `closeOwners` can start a nested cleanup pass while another cleanup callback is active. This is the concrete path to investigate for the unexpected `initial-staged` callback; the required isolation boundary must preserve acquisition order and not suppress cleanup obligations.
- `AutomationOwnedValue.retainPendingCleanup` already sets `closeRequested` when an owner is both closed and closing, and a closed, non-closing owner immediately calls `Close`. The Replace report therefore needs the exact owner/scope state at the point the replacement scope is retained; the current assertion only shows the final stranded count.
- `retryCleanupStatus` deliberately permits overlapping cleanup passes so an independent retry can make progress while another provider callback is blocked. It increments `cleanupPassGeneration`, and the outer pass compares the captured epoch before reporting completion. However, the final lifecycle query derives completion only from active counters and pending queues. The regression's required distinction between a reentrant retry and an independent concurrent retry must be resolved without regressing the existing independent-progress contract.

### Updated plan

| Work item | Status | Progress |
|---|---|---:|
| Reconcile the three new assertions with current remote-main source | Complete | 100% |
| Identify StageBatch nested cleanup entry point | Source path identified; synchronization contract still needs focused reproduction | 70% |
| Trace Replace pending scope admission through close completion | Existing closeRequested guard verified; exact interleaving still unproven | 60% |
| Preserve incomplete lifecycle observation after reentrant retry without blocking independent retries | Contract conflict identified; implementation not yet proven | 40% |
| Apply minimal production fixes and add/adjust grouped Runtime regressions | Not started pending safe synchronization design | 0% |
| Run focused Runtime tests and full local suite on exact synchronized checkout | Not run in this GitHub-only environment | 0% |

### Verification boundary and next action

The supplied assertions are treated as local test evidence, but no Go execution is available in this GitHub-only editing session. Do not infer a test pass from source inspection or CI. On the Windows checkout that produced the report, synchronize to the exact `main` SHA above and run the three tests individually with `-count=1 -v`, capturing the complete output and checkout SHA. Then run the three tests together in one process. Use the first isolated failure's exact state to implement the narrowest fix; keep all regression coverage in `internal/runtime/automation_owned_reference_test.go` and `internal/runtime/automation_owned_value_test.go` (or the existing grouped file already containing the Replace test). Ignore CI results.


## Implementation update — 2026-12-24 (main)

Production changes committed at `e8d57e14ae1e6b3f567ddc22356a7024d952bfc4`:

1. The two StageBatch validation-rejection paths (cell outside transaction and declared VARTYPE mismatch) now use `closeOwnersIsolated`. This keeps cleanup of rejected candidates isolated from older queued staged owners, including owners displaced by callback re-entry.
2. Added transaction-level `cleanupRetryDeferred`. A retry started while another cleanup pass is active sets this marker. `LifecycleStatus` remains incomplete after the overlapping passes drain their queues; a subsequent non-overlapping pass clears the marker only when it proves quiescence.

Plan status after this commit:

| Work item | Status | Progress |
|---|---|---:|
| StageBatch reentrant rejected-candidate cleanup isolation | Implemented; focused test not executed | 90% |
| Reentrant retry lifecycle status remains incomplete until a fresh pass | Implemented; focused test not executed | 90% |
| Replace close-before-enqueue handoff | Still unresolved; do not mark complete | 60% |
| Add/adjust grouped Runtime regressions | Existing three regression tests already cover the reported cases; no extra test files added | 80% |
| Focused tests and full local suite | Not run; GitHub editing environment has no Go test execution | 0% |

The Replace assertion remains the next implementation target. Its failing test has a concrete interleaving: the old resource is already closing; the rejected replacement's Release callback calls owner.Close, releases the old callback, and waits for it; the replacement cleanup then fails once. The current `retainPendingCleanup`/Close handoff is intended to request a follow-up drain, but the observed final owner still contains one pending scope despite two replacement Release attempts. Before changing this path, inspect `AutomationResourceScope.Close`'s concurrent-closing semantics and preserve the rule that a scope currently being closed is not treated as successfully discharged merely because a concurrent Close call returns nil.

Verification: source edits were committed directly to `main`; no Go tests were run in this environment. Do not interpret the commit or CI status as a test pass.


## Replace handoff investigation — 2026-12-24

Further source inspection of `automation_owned_value.go` and `automation_resources.go` confirms the key concurrency contract:

- `AutomationResource.Close` returns immediately when the same resource is already closing; it does not wait for the active callback.
- `AutomationResourceScope.Close` checks whether each resource actually reached `done`. A concurrently closing resource is retained in the scope and contributes `ErrAutomationResourceCleanupInProgress`.
- `AutomationOwnedValue.Close` transfers failed scopes into `pendingCleanup`; `retainPendingCleanup` should trigger another owner close when the owner has become closed and is no longer closing.

The failing Replace test's handoff sequence is therefore: a direct resource close is in flight; rejected replacement cleanup re-enters owner Close; the original scope retains the in-flight resource; the test then allows that resource to finish; replacement cleanup fails once; Replace retains the replacement scope. The intended follow-up owner Close must drain both the now-empty original scope and the failed replacement scope. The observed remaining pending scope means the implementation's exact handoff timing is still not reconciled with the expected path.

Do not change resource Close to wait for the in-flight attempt: the replacement callback itself releases the channel that lets the independent resource callback finish, so waiting from that callback can deadlock. The next useful diagnostic is a focused trace around `AutomationOwnedValue.Close`'s detached `scopes`, `failed`, `closeRequested`, and `pendingCleanup` transitions, plus `AutomationResourceScope.Status()` before and after the independent resource completes. Keep the existing test in the grouped owned-value Runtime test file; do not create another test file.

Progress: source-level concurrency contract clarified (80%); exact failing handoff interleaving identified but not reproduced in an executable local checkout (65%); production fix and regression validation remain pending (0%). No additional production change is made in this investigation.


## Replace close-before-enqueue fix — 2026-12-24

Production fix committed at `4f7dcfae42096a6b6dbc2733ce98f000c4dd719c`:

- `AutomationOwnedValue.Close` now treats `ErrAutomationResourceCleanupInProgress` as a deferred obligation rather than a failed Release. It still retains the scope in `pendingCleanup`, but returns without surfacing this transient marker to the reentrant callback.
- Other cleanup errors remain reportable. For joined errors, only the in-progress marker is filtered; unrelated causes are preserved.
- This is necessary for the reported Replace interleaving: the replacement Release callback calls owner.Close, then releases the channel on which the independently closing old resource waits. Returning the transient in-progress error from owner.Close caused that callback to exit before releasing the channel, preventing the old resource from finishing and defeating the subsequent pending-scope drain.
- No new test file was added. The existing `TestAutomationOwnedValueReplaceRetainsCleanupWhenOwnerClosesBeforeEnqueue` remains the regression test.

Updated progress:

| Work item | Status | Progress |
|---|---|---:|
| StageBatch rejected-candidate reentry isolation | Implemented; tests not run | 90% |
| Reentrant retry lifecycle status | Implemented; tests not run | 90% |
| Replace close-before-enqueue handoff | Fix committed; test not run | 95% |
| Grouped Runtime regression coverage | Existing test retained in grouped file | 90% |
| Focused tests and full local suite | Not run in this environment | 0% |

Verification remains pending. In particular, run the Replace regression and the two StageBatch/LifecycleStatus regressions with `-count=1 -v` before treating these fixes as complete. Then run the full local suite; do not use CI status as a substitute.


## Repeated three-regression report and follow-up fixes — 2026-12-24

The user reran the three named regressions and all three still failed after the earlier commits. Reinspection of current source found three concrete omissions:

1. **StageBatch re-entry:** the validation rejection path correctly used `closeOwnersIsolated`, but the callback's reentrant successful `StageBatch` displaced the original staged owner through ordinary `closeOwners`. That helper did not account for an already-active cleanup callback and synchronously released the displaced owner. `closeOwners` now queues newly displaced owners whenever `activeCleanupOperations != 0`; the outer cleanup boundary remains isolated and the displaced owner is left for the explicit retry.
2. **Replace handoff:** `AutomationOwnedValue.Close` filtered `ErrAutomationResourceCleanupInProgress` out of the returned error but still unconditionally appended that scope to `pendingCleanup`. The resource is already independently closing and remains attached to its scope until its callback completes; retaining the whole scope on the owner left a stale pending entry. The scope is now retained only when filtering leaves a substantive cleanup error. Joined errors still preserve all non-in-progress causes.
3. **Reentrant retry lifecycle:** an outer retry could start with `cleanupRetryDeferred=false`; a nested retry set it to true, but the outer pass then cleared it on its own successful queue drain. The retry now records whether the deferred marker existed at pass start. A pass that first observes the nested retry remains incomplete; only a later non-overlapping pass that began with the marker set can clear it after proving quiescence.

Commits:
- `fb1b22f8129d1e0bebea291e4ff1fef98fa2d70f` — isolate reentrant staged owner cleanup and preserve the retry-deferred marker.
- `69d3be0dc9de3591a296136b5159590cdae310ae` — avoid retaining scopes whose only remaining condition is an independently in-flight resource release.

Progress (source changes committed; no Go execution available here):

| Work item | Status | Progress |
|---|---|---:|
| StageBatch rejected-candidate re-entry isolation, including displaced owner | Implemented; focused regression not run | 95% |
| Replace close-before-enqueue stale-scope retention | Implemented; focused regression not run | 95% |
| Reentrant retry lifecycle deferred marker | Implemented; focused regression not run | 95% |
| Existing grouped Runtime regression coverage | Reused; no test files added | 90% |
| Focused tests and full local suite | Not run in this environment | 0% |

Required validation on the user's checkout: synchronize to the latest main SHA, run each of the three tests individually with `-count=1 -v`, then run all three together, and only then run `go test ./... -count=1`. The previously reported 190 failures remain unverified against these new commits. Ignore CI results.


## Snapshot-finalization consistency follow-up — 2026-12-24

A further static review found the same in-progress-scope retention pattern in `AutomationOwnedValue.finishSnapshot` that was corrected in `Close`. When the final snapshot pin triggers owner cleanup while a resource is independently closing, retaining a scope whose only error is `ErrAutomationResourceCleanupInProgress` can leave a stale `pendingCleanup` entry after the resource detaches.

Commit `ea2a9b3f59f08cb67bb1a307707f60571617b37d` applies the same error filtering in `finishSnapshot`: preserve substantive cleanup errors and their scopes, but do not retain a scope solely for an independently in-flight Release. This is a consistency hardening change; no new test file was added.

Latest source status:
- Three reported regression paths have corresponding code changes on main (`fb1b22f`, `69d3be0`).
- Snapshot finalization now uses the same in-progress handoff rule (`ea2a9b3`).
- Existing grouped regression tests remain unchanged.
- No Go test/build/gofmt run is available in this session. An attempted local clone failed because the environment cannot resolve github.com. Treat all code fixes as unverified until tested against the exact latest main SHA.

| Work item | Status | Progress |
|---|---|---:|
| StageBatch reentrant displaced-owner isolation | Implemented; focused test pending | 95% |
| Replace close-before-enqueue pending-scope handoff | Implemented; focused test pending | 95% |
| Reentrant retry LifecycleStatus marker | Implemented; focused test pending | 95% |
| Snapshot-finalization in-progress cleanup consistency | Implemented; no dedicated regression yet | 90% |
| Focused Runtime tests | Not run | 0% |
| Full local Go suite | Not run | 0% |

Next validation remains: run the three existing named tests individually and together, then run the full local suite. If the Replace test passes but a related snapshot-pin test fails, add the case to the existing grouped Runtime test file rather than creating another file. CI remains excluded.


## Snapshot final-pin / independent Release regression coverage — 2026-12-24

Added `TestAutomationOwnedValueFinishSnapshotDoesNotRetainInFlightResourceScope` to the existing grouped file `internal/runtime/automation_owned_reference_test.go` (commit `5049a81677f7a12d85296d2c0c33a5c3b9f9acc1`). The test holds an independently-started resource Release callback, closes the owner while a snapshot pin is active, then finishes the final pin while that Release remains in flight. It asserts that the owner does not retain a stale pending scope, the independent Release completes, and the scope reaches CleanupComplete.

This covers the exact transient-in-progress branch added to `finishSnapshot`; it does not replace the existing substantive-failure retry tests. No new test file was created.

| Work item | Status | Progress |
|---|---|---:|
| Snapshot-finalization in-progress cleanup consistency | Implemented and regression added; test not run | 95% |
| Existing grouped Runtime regression coverage | Extended in existing file | 95% |
| Focused Runtime tests | Not run in this environment | 0% |
| Full local Go suite | Not run in this environment | 0% |

Validation still requires a local run of the new test plus the three reported regressions, followed by the full suite. No CI result is used.


## Pending-retry in-flight scope consistency — 2026-12-24

Static review found a third owner-level path with the same stale-scope pattern: `AutomationOwnedValue.RetryPendingCleanup` retained every scope whose `Close` returned an error, including the transient `ErrAutomationResourceCleanupInProgress` marker. That could leave an owner-level pending entry after the independently running resource callback completed and detached itself.

The retry loop now applies `automationOwnedCleanupError` and retains a scope only when a substantive cleanup error remains. It also omits the transient-only marker from the returned retry error. Substantive failures continue to be returned and retained for a later retry.

Added `TestAutomationOwnedValueRetryPendingCleanupDoesNotRetainInFlightScope` to the existing grouped `internal/runtime/automation_owned_reference_test.go`. It starts an independent resource Release, retries an owner-retained scope while that Release is in flight, verifies the owner queue drains without waiting, then completes the Release and checks the scope reaches CleanupComplete. No new test file was added.

Commits:
- `b04ec38e` — initial RetryPendingCleanup filtering change.
- `4cd86957` — ensure transient-only errors are not wrapped as a non-nil retry error.
- `7998ddad` — add the grouped regression test.
- `b7334845` — capture the resource directly from Own rather than inspecting the scope registry.

| Work item | Status | Progress |
|---|---|---:|
| RetryPendingCleanup in-progress scope handoff | Implemented; focused test not run | 95% |
| Existing grouped Runtime regression coverage | Extended in existing test file | 98% |
| Focused Runtime tests | Not run in this environment | 0% |
| Full local Go suite | Not run in this environment | 0% |

Validation must run the new RetryPendingCleanup test, the Snapshot final-pin test, and the three previously reported regressions individually and together, then the full local suite. No CI result is used.


## New Runtime report — 2026-12-24: Rollback callback count, reentrant Commit, and StageBatch ordering

The latest supplied local report (187 failures, full-suite timeout) identifies three Runtime assertions:

1. `TestAutomationOwnedReferenceTransactionRollbackReleaseCanReenter` reports two callback observations after Rollback, while its intended count is one. Static inspection shows the test itself calls `AutomationOwnedByRefValue` before the transaction; that validation creates and closes a temporary snapshot and invokes the same shared callback. The test did not reset its callback counter after validation, so the assertion mixed setup activity with the Rollback attempt. The existing test now resets the observation counter immediately after successful ByRef validation; the injected first Release failure is still enabled only afterward. This is a test-baseline correction, not a production cleanup change.
2. `TestAutomationOwnedReferenceTransactionReentrantStageReleaseFailureIsRetryable` reports that Commit does not finish after the callback's release gate opens. Source inspection confirms the rejected reentrant Stage should publish its candidate as pending and return without waiting while a cleanup pass is active. The supplied excerpt does not include the goroutine dump needed to identify where Commit or the callback is actually blocked; no synchronization change is justified from the assertion alone.
3. `TestAutomationOwnedReferenceTransactionStageBatchCleanupCallbackCanReenterStageBatch` reports `[initial-b outer-b outer-a initial-a]` rather than `[initial-b initial-a outer-b outer-a]`. The intended behavior is to finish the already-detached outer cleanup batch before draining owners displaced by the nested StageBatch. The current `closeOwners` path attempts to queue displaced owners while another cleanup pass is active, but the reported interleaving does not match that source-level expectation. The exact checkout and complete focused trace are needed before changing queue admission or drain ordering.

Commit:
- `da82c8b6` — reset the Rollback test's callback counter after the temporary ByRef validation snapshot has been closed.

| Work item | Status | Progress |
|---|---|---:|
| Rollback callback-count assertion baseline | Corrected in existing grouped test; not run | 95% |
| Reentrant Stage during Commit timeout | Source path inspected; blocked frame unavailable | 55% |
| StageBatch nested cleanup ordering | Expected queue boundary identified; observed interleaving unresolved | 60% |
| Focused Runtime tests | Not run in this environment | 0% |
| Full local Go suite | Not run in this environment | 0% |

Before changing the two unresolved production paths, capture `git rev-parse HEAD` from the failing checkout and run the two named tests individually with `-count=1 -v`. For the Commit timeout, include the complete timeout goroutine dump. The full-suite summary says 187 failures, but only these three are available; do not infer the other 184. Continue to ignore CI results.


## Nested StageBatch cleanup boundary follow-up — 2026-12-24

The latest StageBatch trace was `[initial-b outer-b outer-a initial-a]`, while the regression expects the outer StageBatch's displaced owners to finish in reverse acquisition order before the nested callback's displaced owners. The existing `closeOwners` guard relied only on `activeCleanupOperations`. That counter describes shared cleanup/retry passes, but does not by itself express the stronger lexical boundary that an outer StageBatch is still active while its Release callback re-enters StageBatch.

The guard now also defers displaced-owner cleanup when `activeStageBatches > 1`. This is deliberately limited to nested StageBatch calls: the nested call reserves and queues its displaced owners, returns to the Release callback, and leaves the outer batch to finish its own detached sequence. A later explicit RetryCleanup drains the nested displaced owners. Existing cleanup ordering and queue deduplication continue to use the shared acquisition sequence.

Commit:
- `a2df6237` — preserve the nested StageBatch cleanup boundary.

The Commit timeout remains unresolved. Static inspection confirms the rejected Stage path queues its cloned candidate and returns when an ordinary cleanup pass is active, but the supplied test result has no goroutine dump and does not establish which frame is blocked. No speculative synchronization change was made for that case.

| Work item | Status | Progress |
|---|---|---:|
| Rollback callback-count assertion baseline | Corrected in grouped test; not run | 95% |
| Nested StageBatch cleanup ordering | Added nested-batch boundary guard; not run | 85% |
| Reentrant Stage during Commit timeout | Source inspected; blocked frame still unknown | 55% |
| Focused Runtime tests | Not run in this environment | 0% |
| Full local Go suite | Not run in this environment | 0% |

Required local verification: run the three tests from the 2026-12-24 report individually with `-count=1 -v`. If the Commit test still times out, capture the complete goroutine dump (for example, rerun with a test timeout short enough to emit Go's timeout stack) and the exact `git rev-parse HEAD`. Do not use CI results.
