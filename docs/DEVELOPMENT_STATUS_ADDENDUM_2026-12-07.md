# GoVBA development status addendum — 2026-12-07

This addendum records the WAL append-validation and unchanged-generation refresh-cache batch without rewriting the large chronological `docs/DEVELOPMENT_STATUS.md` history.

See [the implementation devlog](DEVLOG_2026-12-07_WAL_APPEND_INDEX.md), [Snapshot v2 integration contract](WAL_SNAPSHOT_V2_INTEGRATION.md), and [session handoff](SESSION_HANDOFF_WAL_APPEND_INDEX_2026-12-07.md) for code paths, regression coverage, commits, CI evidence, limitations, and next acceptance criteria.

The current plan contains additional unchecked acceptance items covering indexed append validation, WAL generation caching, snapshot publication durability, Snapshot v2 overlap verification, repeatable compact-baseline advancement, and compact checkpoint lifecycle integration. They remain unchecked because Actions did not allocate a runner and no local Go test execution was available.

The plan's task-checkbox count after these additions is 1,190 completed / 1,943 total (61.25%). This is the completion rate of currently registered plan tasks only; it is not a VBA compatibility percentage, Office compatibility claim, or release-readiness measure.


## Automation cleanup panic classification — 2026-12-07

Added `ErrAutomationResourceCleanupPanicked` and regression coverage proving error-valued panic causes remain discoverable, non-error panic payloads remain diagnosable, and failed cleanup remains retryable. See [the implementation devlog](DEVLOG_2026-12-07_AUTOMATION_CLEANUP_PANIC_CLASSIFICATION.md).

The implementation and tests are committed. Do not mark this item validated until the corresponding GitHub Actions run executes test steps; the previously observed Linux and Windows jobs failed before runner allocation.


### Dependency-aware cleanup panic retry — follow-up

Added a regression covering a prerequisite cleanup panic followed by a successful retry. The dependent resource must remain pending during the failed pass and execute only after the prerequisite succeeds. Both the panic category and original panic cause are asserted with `errors.Is`. See `internal/runtime/automation_resources_panic_dependency_retry_test.go` and the expanded cleanup-panic devlog.

Validation remains pending: GitHub Actions jobs observed for the previous commits failed before runner allocation (runner ID 0, zero steps). The new commits must be evaluated by a successfully allocated CI runner before this change is marked green.


### Owned COM leaf panic retry regression — 2026-12-07

Added `internal/runtime/automation_owned_value_panic_retry_test.go`. This drives a first-release panic through `AutomationOwnedValue.Close` for a nested VARIANT array and asserts that only the failed COM leaf is retried, while already released leaves remain discharged. The panic sentinel and original panic cause are both checked via `errors.Is`. Implementation behavior is exercised through the existing resource-scope recovery path; this commit adds regression coverage, not a new ownership API.

Validation is pending a CI run with allocated runners. Previous Actions attempts for this batch reported runner ID 0 and zero executed steps.


### Isolated pending cleanup retry API — 2026-12-07

Added `AutomationOwnedValue.RetryPendingCleanup` for cleanup scopes retained after rejected ownership transfers. It retries only those pending scopes; it does not close the value currently owned by the instance. Failed scopes remain queued, and callbacks execute outside the owner mutex. Tests cover retry failure, subsequent success, idempotence, nil receiver, and continued usability of the current value.

CI validation remains pending successful runner allocation.


### Concurrent Close preservation during cleanup — 2026-12-07

Fixed a lost-close race in `AutomationOwnedValue`: a Close arriving while pending cleanup or snapshot-finalization cleanup is active is now remembered and drained after the active callback sequence, rather than being silently treated as a recursive no-op. This preserves non-blocking callback reentrancy while ensuring a concurrent caller's close intent is not lost. Added a deterministic channel-coordinated regression test.

CI validation is pending; this commit must be tested on allocated Linux and Windows runners.


Follow-up refinement: deferred Close requests are recorded only while `RetryPendingCleanup` is operating on an otherwise-active owner. Re-entrant Close during an already-started Close remains a no-op, preventing accidental immediate retries of failed Release callbacks and preserving explicit retry semantics.


### Owned reference Write/Close race — 2026-12-07

Updated `AutomationOwnedReferenceCell.Write` so a failed Release of the superseded owner, arriving after concurrent Close has already drained pending cleanup, triggers another serialized cleanup drain. Added a deterministic blocked-callback regression test asserting the old owner is retried and no pending cleanup remains. The first Release failure is still returned to the Write caller, preserving accurate error reporting.


### Rejected Write cleanup after Close — 2026-12-07

Unified rejected candidate cleanup through `retainRejectedOwner`. Closed-cell and declared-type rejection now retain failed candidate releases and immediately retry when teardown has already closed the cell. Added `automation_owned_reference_rejected_write_close_test.go` covering a failed Release from a candidate submitted after Close completed.


### StageBatch partial-construction failure coverage — 2026-12-07

Added `TestAutomationOwnedReferenceStageBatchPartialConstructionFailureRetainsCleanup`. It verifies a later invalid batch member does not publish earlier candidates, a prior candidate's failed Release is retained and retried, and source cell values remain unchanged.


### Transaction-terminal StageBatch rejection coverage

Added a regression test that rolls back a transaction, then attempts a two-cell StageBatch using candidates whose first Release attempts fail. The test verifies the closed transaction publishes no staged entries, retains both failed candidate cleanup obligations, drains them through RetryCleanup, and leaves both source cells unchanged.


### Empty StageBatch terminal-state consistency — 2026-12-07

`AutomationOwnedReferenceTransaction.StageBatch` now checks the transaction state even when the supplied batch is empty. Empty batches remain valid no-ops while the transaction is active, but return the same terminal-state error after Commit or Rollback as non-empty batches. Added a table-driven regression covering nil and explicitly empty maps after both terminal operations. The implementation and regression are committed; execution remains unverified until CI actually runs Go steps.


CI follow-up for the empty-batch terminal-state fix: Actions run `47756625202` created Linux and Windows jobs, but both completed before runner assignment (`runner_id=0`, `steps=[]`). No formatting, compilation, or tests executed. The implementation and regression remain unverified; this is an infrastructure startup failure, not a code-level test failure or pass.


### StageBatch replacement cleanup failure regression — 2026-12-07

Added `TestAutomationOwnedReferenceStageBatchReplacementCleanupFailureKeepsNewBatch`. It stages an object-bearing batch, replaces it with a scalar batch while the superseded object's Release fails, asserts the typed `AutomationOwnedReferenceStageCleanupError`, verifies both new staged values remain visible together, retries the retained cleanup, and commits the new batch. Test commit: `8d73af03`.

CI run `47756914534` again failed before runner assignment on both Linux and Windows (`runner_id=0`, `steps=[]`). No Go formatting, compilation, or test execution occurred; this regression is committed but unverified.


### StageBatch concurrent Rollback boundary — 2026-12-07

Added `TestAutomationOwnedReferenceStageBatchConcurrentRollbackRejectsLateBatch`. The test blocks candidate cloning before StageBatch acquires the transaction mutex, completes Rollback concurrently, then allows cloning to finish. It asserts the late batch is rejected, no staged or pending owners remain after successful candidate cleanup, and the source cell value/version remain unchanged. Test commit: `d949ced3`. CI for this commit has not yet been observed; no Go execution is claimed.


### Stage / StageBatch concurrent terminal transitions — 2026-12-07

Added three deterministic lifecycle regressions:
- `TestAutomationOwnedReferenceStageBatchConcurrentCommitRejectsLateBatch`: Commit an empty transaction while StageBatch is blocked in candidate Clone; the late batch must be rejected and must not resurrect staged state.
- `TestAutomationOwnedReferenceStageBatchConcurrentRollbackRejectsLateBatch`: same boundary for Rollback.
- `TestAutomationOwnedReferenceStageConcurrentTerminalRejectsLateCandidate`: table-driven Commit/Rollback coverage for the single-value Stage path.

Each test verifies terminal transition does not wait for external Clone code, late candidates are cleaned, no staged/pending owners remain after successful cleanup, and the original cell value/version remain unchanged. Commits: `52435c5a` (StageBatch/Commit), `2f8a873f` (Stage/Commit+Rollback; includes the preceding StageBatch/Commit test in main).

CI run `47757291033` for `2f8a873f` and run `47757245108` for `52435c5a` both failed before runner assignment on Linux and Windows (`runner_id=0`, `steps=[]`). No Go formatting, compilation, unit tests, race tests, or vet ran. Treat the tests as committed but unverified.


### Commit vs Rollback single-winner semantics — 2026-12-07

Added `TestAutomationOwnedReferenceCommitAndRollbackHaveSingleWinner`. It stages a replacement, releases Commit and Rollback concurrently from a shared start barrier, and asserts exactly one terminal operation succeeds while the other observes the closed transaction. The test then verifies the cell state/version correspond to the winning operation: Commit publishes the staged value and increments the version once; Rollback preserves the original value and version. It also drains transaction cleanup before closing the cell.

Test commit: `1f9d1af7`; follow-up import correction: `de86da6f`. CI run `47757506677` for `de86da6f` failed before runner assignment on Linux and Windows (`runner_id=0`, `steps=[]`). No Go command ran, so this test remains unverified.


### Transaction RetryCleanup reentrancy/concurrency regressions — 2026-12-07

Added two transaction-level cleanup tests in `internal/runtime/automation_owned_reference_rejected_cleanup_test.go`:

- `TestAutomationOwnedReferenceRetryCleanupReleaseCanReenterTransaction`: a failed staged-candidate Release is retained; the retry's Release callback re-enters `tx.RetryCleanup()`. The nested call must return without deadlock or a duplicate release.
- `TestAutomationOwnedReferenceConcurrentRetryCleanupDoesNotDoubleRelease`: pause the retry Release callback after the pending owner is detached, call RetryCleanup concurrently, and assert the second call returns without blocking on external Release or invoking the same owner's Release again.

The concurrency fixture explicitly lets the initial failed cleanup callback return before installing the blocking gate for the retry callback. This keeps the test focused on the in-flight retry window.

Commits: `5debb73c08080743ec98fd8b505a6a2c2cb3e8db` (tests), `59e5d91cce0b0fb8258540ccd9bfe6b1460a2152` (correct callback gate). CI run `47757721613` for the initial test commit failed before runner allocation on both platforms (`runner_id=0`, `steps=[]`); no Go commands ran. The corrected latest test commit has not yet produced an observed CI run. Do not claim these tests pass until they execute.


### Transaction cleanup panic recovery — 2026-12-07

Added `TestAutomationOwnedReferenceTransactionRetryCleanupRetainsPanickingOwner`. The test injects a scope-owned cleanup callback that panics on its first attempt and succeeds on retry, then places that owner in the transaction's pending cleanup queue. It asserts the first retry exposes both `ErrAutomationResourceCleanupPanicked` and the original panic cause, keeps the same owner pending, and does not mark the resource done. A second retry must discharge the resource and empty the pending queue.

The implementation already classifies cleanup panics at the `AutomationResource` boundary (`runAutomationResourceCleanup`), so this batch adds transaction-level regression coverage rather than a redundant recover layer around `RetryCleanup`. Test commits: `4dfd18609794af2e9b4ebc0b7472ea5220234f29` and import correction `24a39eeddacdfc78846a29a8709a600380931546`. No CI result for these commits has been observed yet. The most recent observed CI runs still failed before runner allocation (`runner_id=0`, `steps=[]`); no Go tests ran.


### Multi-owner cleanup failure ordering — 2026-12-07

Added `TestAutomationOwnedReferenceRetryCleanupContinuesAndPreservesFailureOrder`, covering four pending owners in acquisition order A/B/C/D. The first cleanup pass must visit D/C/B/A; D and A succeed, C panics, and B returns an ordinary error. The test verifies all four callbacks are attempted, both error causes remain discoverable, successful resources are not retried, and only B/C remain pending.

The test exposed a retry-order defect: RetryCleanup traversed pending in reverse order but stored failed owners in traversal order, causing the next reverse pass to invert their intended order. Fixed by reversing the failed slice before merging it back. The next retry now visits C/B, preserving the original reverse-release order among outstanding owners.

Commits: test `3d9275a4bdad6c1944402d0bf6c9d8d89a1afebe`; implementation `120e9ae6129b2ea2aec50e67cb5004824a5b6a81`; missing test import correction `177206c7dce62b63b66ad8f9bfa5cc6153f562f5`. CI runs observed so far fail before runner allocation; no Go test pass is claimed.


Follow-up correction: the initial ordering patch matched the shared `closeOwners` merge block, not the separate public `RetryCleanup` implementation. The same failed-slice reversal is now applied directly inside `RetryCleanup` as well (commit `450258583795429f347ab7a3b5a3262fb04c0c9f`). Both cleanup paths now restore acquisition order before re-queueing failed owners.


### Reentrant pending additions during RetryCleanup — 2026-12-07

Added `TestAutomationOwnedReferenceRetryCleanupPreservesReentrantPendingOwner`. The detached cleanup batch contains A then B; B's external cleanup callback re-enters `tx.Stage` with an incompatible value, causing a new cleanup owner N to be retained in `tx.pending`. During the same pass, A returns a transient cleanup error. The test verifies the pass completes B/N/A callbacks, preserves both A and N, and the next reverse-release pass runs N then A. This establishes that failures from the detached batch are merged ahead of obligations queued reentrantly, without dropping either group or changing the intended LIFO cleanup order.

Commits: initial test `2c53f914905852c700cfbcc92712ec2c5c4a7d9f`; callback isolation correction `f44ffd71ddf174a0c47c7fba3cbba7d72a3162cf`; expanded ordering assertions `32d0ea7ab995d4fab09ecbb6caa63c998556facf`. CI for this batch has not yet been confirmed.


### Concurrent RetryCleanup with reentrant pending work — 2026-12-07

Added `TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss`. The first retry detaches A/B and blocks in B's external cleanup callback after reentrant `Stage` queues N. A second retry is then allowed to run concurrently and discharge N without waiting for the first callback. When the first pass resumes, A fails and is merged back; a final retry discharges A. Assertions cover nonblocking concurrent retry, queue contents at each synchronization point, callback order B/N/A/A, no lost owners, and exactly one retry for A. This is concurrency coverage of the existing detach-and-merge design; no production behavior change was needed.

Commits: test `bbbdf15111b8f4cad5332307c8bde26a174d6816`; sync import `ee08584c1d8fb2db5df7a7d158d667c855db2913`. CI/test execution remains unverified until a runner actually starts.


### Rollback terminal cleanup re-entering Stage — 2026-12-07

Added `TestAutomationOwnedReferenceRollbackRetainsReentrantRejectedStageCleanup`. A staged owner's Release callback re-enters `Stage` after Rollback has atomically marked the transaction closed. The new candidate is rejected, its own Release fails, and the original staged owner's Release also fails. The test verifies both cleanup obligations are retained and the subsequent retry releases the newly acquired rejected candidate before retrying the original owner. This confirms `closeOwners` merges terminal-cleanup failures with reentrant `pending` work without losing either obligation. No production change was necessary.

Commit: `33ab8f5dbb0f6d57b7a4a56d9478faa5e8c0d63c`. Test execution is not yet verified by a runner.


## Snapshot rollback cleanup registered after concurrent Close — 2026-12-07

Fixed a late cleanup-registration gap in `AutomationOwnedValue`. A nested SAFEARRAY clone may fail after a concurrent Close has deferred teardown for an active snapshot; if rollback Release also fails, the retry scope was previously appended only after the owner's final cleanup pass. The new `retainPendingCleanup` boundary immediately drains late scopes when the owner is already closed and no cleanup pass is active, while allowing an in-progress pass to merge newly registered scopes safely. The same path now handles failed conversion-snapshot cleanup.

Regression: `TestAutomationOwnedValueSnapshotRetainsRollbackAfterConcurrentClose` blocks nested cloning, closes the owner during the active snapshot, then injects clone and rollback-Release failures. It asserts automatic retry, an empty pending queue, and idempotent subsequent Close.

Commits: `24bbb89a458a6458cc94296f3850e14a0518b773` (fix), `749e47726b38f6a0fdf2d7e15036789703a099f7` (regression). CI execution remains pending; no Go test/race/vet/Windows pass is claimed.


Follow-up implementation audit: the final helper was added in `10173960b4d49c1429feb7b17690069200e13249`, and the regression fixture was corrected in `546acbfe4a6a5f43055f78ba92d838dceac20631` to count only rollback-object releases. The change remains unverified until CI executes Go steps.


## Current registered-plan recount — 2026-12-07

After the snapshot/Close race acceptance items were added, the current `docs/DEVELOPMENT_PLAN.md` contains 1,252 completed tasks out of 2,038 registered tasks (61.43%). This recount supersedes the earlier 1,190/1,943 snapshot near the top of this addendum. It remains a registered-task delivery ratio, not a VBA or Office compatibility percentage.

Latest code CI: Actions run `47767135678` for `10173960b4d49c1429feb7b17690069200e13249` failed before runner allocation on both Go 1.23 Linux and Windows native Automation jobs (`runner_id=0`, `steps=[]`). No formatting, compilation, test, race, vet, or Windows Automation command executed; the code and regression remain unverified.


## Interpreter teardown callback reentrancy — 2026-12-07

Added `internal/interpreter/context_cleanup_reentrant_variant_frame_test.go` with two integration regressions. A temporary Variant's Release callback registers a new pending Variant cleanup after that queue's detached batch has been drained; a retained procedure-frame object's Release callback similarly registers a second frame. Both tests assert that the first Context.Close remains sealed and retryable, does not execute the late obligation in the wrong pass, and that a second Close releases it exactly once.

Commit: `7eb95b3158f60925cf72c30cf4690e6e8e2630b0`. The latest workflow's failed jobs were explicitly re-run (GitHub accepted the rerun); execution results are pending. No Go test pass is claimed yet.


## Environment.Close reentrant Release guard — 2026-12-07

Cross-module ownership audit found that Environment.Close supported retry after failed Release but did not distinguish an in-progress teardown from a completed/failed prior pass. A host object's Release callback could recursively call the same Environment.Close and walk the same ownership graph again. Added `Environment.closing`, set it before invoking host callbacks and cleared with defer; recursive calls now return `ErrEnvironmentClosing`, while later calls after the outer pass remain valid for retry/idempotence.

Regression: `internal/interpreter/environment_close_reentrant_release_test.go` asserts nested Close returns the sentinel, the host object is released exactly once, and a subsequent Close is idempotent. Commits: `a32aeb0dd8acb9239108d4214491cb2624858269` (fix), `365fe73f6cedda123f581ef49e004841499a62a3` (test). CI execution pending; no test pass claimed.


## Class reference lease concurrent Close — 2026-12-07

A concurrency audit found that `classInstanceReferenceLease.Close` released its mutex after committing the reference decrement but before calling `classInstance.dispose`. A second goroutine calling Close on the same lease could observe the committed decrement and enter dispose concurrently. Added a per-lease `closing` guard and exported `ErrClassInstanceReleaseInProgress`; the mutex is not held while running lifecycle callbacks or field cleanup, avoiding callback deadlocks. Failed disposal clears the in-progress marker while preserving the one-time decrement, so a later call can retry; successful release remains idempotent.

Regression: `internal/interpreter/class_instance_reference_lease_concurrency_test.go` blocks an owned object's Release, races a second Close, checks the sentinel and exactly-once Release, then verifies final state and idempotence. Production commit: `ee27f8b7e7011de77c005a6b444e8e53ed1953dd`; test commit: `13e8ecfceb22621ea1ba5286d53b03f779e4d6ed`. CI execution not yet verified; no Go test pass claimed.


## Cross-path class instance disposal serialization — 2026-12-07

A follow-up audit found that per-lease serialization alone was insufficient: a second lease or explicit `EvaluationContext.ReleaseObject` could enter `classInstance.dispose` while the first teardown was blocked. The previous `disposing` fast path returned nil, which could cause the second caller's lease to be marked closed even though the first cleanup had not finished. The instance-wide guard now uses `referenceMu`, returns `ErrClassInstanceDisposalInProgress` on overlapping or reentrant disposal, and prevents new reference leases once disposal starts. The guard is released after failed cleanup so the original lease can retry.

Extended regression in `internal/interpreter/class_instance_reference_lease_concurrency_test.go`: while the first lease is blocked inside owned-object Release, a second direct disposal attempt must receive the sentinel and must not report the instance disposed prematurely. Commits: `de0b49f1c1fa15de3a4640e726ce99718dc23673` (implementation), `eda7df2be7213dfd9c30b05f3e3a7a0226b33b44` (regression). CI execution remains unverified; no test pass claimed.


### Disposal state synchronization follow-up

The instance-wide disposal guard also requires the completion flag to share the same synchronization domain: `finishDispose` now publishes `disposed` under `referenceMu`, and `dispose` reads it under that mutex. This keeps `RetainObjectReference`'s disposed/disposal checks synchronized with teardown completion. Commit: `34884926491c09c260768445efd5c69ad5cc89a8`.


## Concurrent class event subscription lifecycle — 2026-12-07

Protected `classInstance.listeners` and `nextListener` with a dedicated `eventMu`. Subscribe/unsubscribe now mutate under the write lock; unsubscribe is independently serialized and idempotent. `RaiseEvent` obtains a registration-ordered handler snapshot under the read lock and invokes callbacks after releasing it, preserving the existing rule that callback subscription changes affect the next dispatch. Teardown marks the event source closed before detaching subscriptions and rejects late host subscriptions with `ErrObjectDisposed`. Added `internal/interpreter/class_event_subscription_concurrency_test.go` to race subscription/unsubscription against handler snapshots and verify late registration rejection.

Commits: `9a188b7cd1029a38dd4e848c9e8d66a0d064b189`, `8748fb45099689173bc7752ddf0aed8c806d3e88`, `7fb8bca560c2d55707244e83425cc5976962aeba`, `3b0dea8eda0310efe7c9baed1fdb144994608abb`, `d8e9873c94db9be22d457d4ae8345ef3f8b08375`, `1cfaa628ffe74f65c65cf385548eff9b2725039c`, `2a2e8f1eac98665e5e97e84ec496dfbefc960ffc`, `25a819ca45db7f29b8b6227c47a71d01224417c1`. CI/test execution not verified; no passing test claim is made.


### Disposal-state synchronization closure — 2026-12-07

A final race audit of the event work found remaining unsynchronized reads of `classInstance.disposed` in event callbacks, RaiseEvent dispatch, and `ensureAlive`. Added `isDisposed()` to read the state under `referenceMu`; event callback and dispatch checks now use it. The standalone `finishDispose` guard also acquires the same mutex before reading or setting `disposing`, covering initialization-failure cleanup paths that do not enter through `dispose`. Updated the concurrency regression to inspect disposal through the synchronized accessor. Commits: `01ae38cab1b45271cf4904f2951e0a23e4a2680e`, `7fb3aa46a7c413504c329f9fd658e5180fb75a37`, `f62e4b16f50702b063e999c361c2d34dc3a980d4`.


### WithEvents binding/teardown serialization — 2026-12-07

A follow-up race audit found that listener-map locking alone did not protect `withEventsGeneration` and `withEventsUnsubs`: a field replacement could race with instance teardown, and callbacks read generations concurrently with updates. Added `withEventsMu` to serialize binding replacement with detach. Generation reads and map transitions now use `eventMu`. Teardown takes the lifecycle mutex, marks the event source closed, detaches all subscription handles and invalidates generations under the state lock, then invokes unsubscribe callbacks after releasing the state lock. Added `internal/interpreter/class_with_events_lifecycle_concurrency_test.go` for repeated detach, generation invalidation, and concurrent generation checks.

Commits: `0afd85d514b0effe2b12341225f44c71292bb509`, `36dcb91b4ba197d1584222ebc07f1807180842fb`, `0a0c707f358a3c8e943b4e7c80e2810a58abc064`, `18f74ed001cd6992282cd01891725522ea466491`, `c713d3064c86ea4b753fad690fbd5a10c7676131`. CI currently fails before job steps start; tests have not been executed by GitHub Actions.


### Active WithEvents callback leases — 2026-12-07

Fixed a teardown window in which an event callback could pass its generation check and continue using the instance while `finishDispose` released fields and Static environments. Added an admission gate and active callback counter protected by `eventMu`. Both Automation and legacy event callbacks acquire a lease before touching the instance and release it after handler execution (including Automation ByRef write-back). `detachWithEvents` closes admission and invalidates generations. If cleanup observes active callbacks, `finishDispose` returns `ErrClassInstanceCallbacksInProgress` without releasing instance state; the existing disposal retry path can complete after callbacks exit. Added `internal/interpreter/class_with_events_callback_lease_test.go` for retry and post-detach admission behavior.

Commits: `af389f339b5ba7a7f089507834ab3c729a229da3`, `a77d86708a246772435af967a8165bcb8f01cf03`, `7d2f3273efc019405300ac706299ceaea74ee2f3`, `f8422977bcf37b3e6b919ac9498d18b456af2fe1`. Tests are authored but not yet executed by CI.


### Unified class cleanup guard — 2026-12-07

Found that construction-failure paths call `finishDispose` directly, while normal object release enters through `dispose`. The previous `finishDispose` implementation noticed an existing `disposing` flag but continued cleanup anyway, allowing a second cleanup entry to overlap the active disposal owner. Split the implementation into `finishDispose` (acquires/releases the guard) and `finishDisposeUnderGuard` (runs cleanup for a caller that already owns it). Normal `dispose` uses the under-guard variant; constructor-failure cleanup uses the guarded entry. Added `TestFinishDisposeRejectsConcurrentDisposalOwner`.

Commits: `df2b30f629c90c0934977fda9104a94508b8d13c`, `6506785ecab45a756aa8e914192ed1dee12d9a39`, `1c004b2d8d885241d15386b734b1caf979847a4f`. CI execution remains unverified.


### Nested Host ownership failure-depth matrix — 2026-12-07

Added `TestNestedHostMemberRetentionFailureAtEveryDepthRollsBackOwnership` in `internal/interpreter/host_member_ownership_depth_test.go` (commit `164472dd`). The test constructs a four-level Host member invocation chain and injects AddRef failure at each of the four boundaries. Every case checks rollback of the raw result and all successfully retained intermediate results, release of all argument snapshots, empty pending cleanup queues, and idempotence under a subsequent EvaluationContext.Close. This complements the existing three-level outermost-failure case with coverage at every nesting depth.

The test is committed but remains unverified until a runner-backed Go test job actually starts and completes. A workflow failure before runner assignment is not a test result.

### COM outgoing event-interface identity regression coverage — 2026-12-07

Added Windows/amd64 regression tests for the validation boundary in `NewNativeAutomationEventSources`:

- Interface names that differ only by case are rejected as duplicates, matching VBA/COM case-insensitive name resolution.
- Two distinct outgoing interface names cannot claim the same IID.
- Blank or whitespace-only outgoing interface names are rejected before event routing is constructed.

These tests pin the constructor's identity invariants independently of live COM activation. They do not claim that Windows COM connection-point integration has been exercised. The tests are committed in `2593a2d1`; validation remains pending an Actions runner that actually executes the Windows test job.

### COM outgoing event routing: per-event default-source regression — 2026-12-07

Added `TestNativeAutomationEventSourcesDefaultSelectionIsPerEvent`. The fixture contains three outgoing interfaces: one default source and two non-default sources. It verifies that a duplicate event name resolves to the sole default source, while unique event names continue routing to whichever interface declares them—including unique members on non-default interfaces. This guards against accidentally treating the default-source flag as a global interface preference rather than a per-event ambiguity rule.

The regression is committed in `428c1c26`. It is a metadata/routing unit test and does not exercise a live COM server. Windows execution remains pending runner-backed CI.

### COM Connection Point concurrent Unadvise lifecycle regression — 2026-12-07

Added `TestNativeAutomationEventSubscriptionRejectsConcurrentUnadviseAndRemainsRetryable` in `internal/runtime/automation_connection_point_windows_test.go`.

The test blocks the first native Unadvise call and verifies that:
- A second Unadvise attempt is rejected as already in progress instead of issuing a duplicate native call.
- The Advise cookie remains available while the first Unadvise is unresolved.
- The connection point cannot be closed while the subscription is still active.
- Once the first Unadvise succeeds, the cookie and active-subscription count are cleared and the connection point can close.

The fake native release callback is isolated so the test never invokes a real COM vtable. This is a deterministic Windows/amd64 lifecycle unit test; it is not evidence of live Office integration. Commit: `f6deb7d7` (test implementation and harness isolation). Runner-backed Windows execution is still pending.

### COM Advise/Unadvise panic containment and cleanup preservation — 2026-12-07

Hardened the native connection-point calls in `internal/runtime/automation_connection_point_windows.go`:

- A panic from `IConnectionPoint::Advise` is converted into a Go error instead of escaping the runtime.
- If the Advise call wrote a non-zero cookie before panicking, the runtime retains that cookie in `NativeAutomationAdviseError` and keeps the active-subscription reservation. The caller can clean it up through `RetryCleanup`.
- A panic from `IConnectionPoint::Unadvise` is converted into an error. The subscription cookie and active-subscription count remain intact, and the in-progress flag is cleared so the caller can retry.

Added Windows/amd64 regression tests for both panic paths, including the difficult Advise case where the native call writes a cookie before panicking. These tests use injected native-call functions; they do not replace live COM/Office integration testing. Windows runner execution remains unconfirmed.

### Native event sink QueryInterface reference acquisition — 2026-12-07

Updated `nativeEventQueryInterface` in `internal/runtime/automation_event_sink_windows.go` so registry lookup, outgoing-IID validation, and reference acquisition occur under one registry lock. This prevents a successful QueryInterface result from being published after the sink has disappeared from the registry, and follows the same lifetime rule already enforced by AddRef/Release.

The acquisition also rejects zero (already-dead) and saturated reference counts rather than resurrecting a dead state or wrapping the ULONG count. Regression coverage now verifies that unsupported IIDs and QueryInterface after final Release both return `E_NOINTERFACE` and leave the output pointer NULL, while the existing successful QueryInterface reference-count path remains covered.

This is a Windows/amd64 COM sink unit-test change. No Windows Actions run has yet been observed for these commits; test execution remains unverified.

### Native event sink AddRef overflow protection — 2026-12-07

Aligned `nativeEventAddRef` with the saturated-reference handling already used by `nativeEventQueryInterface`. It now rejects both zero-reference (dead) states and `math.MaxUint32` states rather than incrementing through wraparound. Added `TestNativeAutomationEventSinkAddRefRejectsReferenceCountOverflow`, which forces the boundary condition, verifies AddRef returns zero without wrapping, restores the owner reference, and confirms normal Close removes the sink from the registry.

The earlier workflow run (run 13678) had both jobs fail before any runner was assigned (`runner_id: 0`, empty `steps` arrays). Failed-job rerun was requested; result is being checked separately. The new commits trigger a fresh workflow run. Windows execution is not yet claimed as passing.

### Native event sink in-flight callback lifetime — 2026-12-07

Added nativeEventAcquireState, which atomically looks up a registered event sink and increments its COM reference count under the registry lock. IDispatch::Invoke and GetIDsOfNames now hold this temporary reference for the full duration of their native entry-point work and release it on every return path. This prevents a concurrent final Release/owner Close from unregistering and freeing the native COM allocation while a callback is still executing.

Added TestNativeAutomationEventSinkInvokePinsSinkUntilHandlerReturns. The test blocks inside the event handler, closes the owning Go sink concurrently, verifies the temporary callback reference keeps the sink registered, then unblocks the handler and verifies the final temporary release removes the sink. Windows execution remains subject to the current Actions runner-allocation issue; no passing test result is claimed.

### Event sink Advise argument validation — 2026-12-07

Hardened both STA and MTA `AdviseEventSink` entry points. They now reject a nil apartment and nil `IConnectionPoint` before dereferencing the point's outgoing IID or attempting to pin the sink. Added `TestNativeAutomationAdviseEventSinkRejectsNilArguments` to cover nil STA/MTA receivers and nil connection-point arguments. This closes a public-API panic path and makes invalid lifecycle inputs return ordinary errors consistently.

### IDispatch unknown-name output contract — 2026-12-07

`nativeEventGetIDsOfNames` now initializes every output slot to `DISPID_UNKNOWN` (`-1`) before resolving names. If a later member-scoped parameter name is unknown, already-resolved entries retain their DISPIDs and unresolved entries are guaranteed to contain `-1`, rather than caller memory's previous contents. Added `TestNativeAutomationEventGetIDsOfNamesMarksUnknownEntries` to cover a valid event member followed by an unknown parameter name.

### Optional event arguments encoded as DISP_E_PARAMNOTFOUND — 2026-12-07

`NativeAutomationEventCall.AutomationArguments` now recognizes the Automation convention `VT_ERROR` with `DISP_E_PARAMNOTFOUND` (`0x80020004`) as an omitted optional argument, even when the argument slot is present in `DISPPARAMS`. It materializes VBA `Missing` when no default exists, applies the declared default when present, and rejects the marker for required parameters. Added `TestNativeAutomationEventCallNormalizesDispEParamNotFound` for all three cases. This complements the existing handling of optional parameters omitted from the trailing `DISPPARAMS` slots.
