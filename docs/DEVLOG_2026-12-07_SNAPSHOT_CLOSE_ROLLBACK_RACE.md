# 2026-12-07 — snapshot rollback cleanup racing owner Close

## Finding

`AutomationOwnedValue.snapshotPinned` can finish an active snapshot after a concurrent `Close` has already completed its deferred teardown. If the nested SAFEARRAY clone failed and its rollback Release also failed, the snapshot path appended the retry scope to `pendingCleanup` only after the owner's final cleanup pass had returned. The obligation remained reachable through the owner, but no automatic drain was initiated; a caller that had already completed its concurrent Close could reasonably assume teardown was finished.

The same late-registration pattern existed in `retainSnapshotCleanup` when conversion cleanup failed while the owner was already closed.

## Change

- Added `AutomationOwnedValue.retainPendingCleanup` as the single queue-transfer boundary.
- The helper registers the cleanup scope under the owner mutex, then checks lifecycle state without holding the lock across callbacks.
- If the owner is already closed and no cleanup pass is active, it immediately calls `Close` to drain the newly retained obligation.
- If a cleanup pass is active, the scope remains queued and is merged by that pass's existing completion path.
- Routed nested clone rollback and conversion-snapshot cleanup through the helper.

## Regression

Added `TestAutomationOwnedValueSnapshotRetainsRollbackAfterConcurrentClose`. It blocks a nested clone, closes the owner while the snapshot is active, then allows the later clone to fail and injects a one-time rollback Release failure. The test requires the newly retained scope to be retried automatically after the deferred owner teardown, with no pending scope left and no duplicate Release after a subsequent idempotent Close.

## Validation

The implementation and deterministic regression are committed. CI must execute the Go test steps before this change is marked validated. No local Go test, race, vet, or Windows Automation result is claimed in this session.

## Commits

- Runtime lifecycle fix: `24bbb89a458a6458cc94296f3850e14a0518b773`
- Concurrent snapshot/Close regression: `749e47726b38f6a0fdf2d7e15036789703a099f7`


## Follow-up correction

The final implementation centralizes the helper itself and routes both nested-clone rollback and failed conversion/snapshot release through it. The regression fixture uses a distinct counter for the partially cloned object so source-owner teardown cannot accidentally satisfy the rollback-retry assertion.

Additional commits: helper implementation `10173960b4d49c1429feb7b17690069200e13249`; regression fixture correction `546acbfe4a6a5f43055f78ba92d838dceac20631`.


## Interpreter teardown queue integration follow-up

Added two focused regressions for late queue registration during `EvaluationContext.Close`: Variant cleanup callback -> pending Variant cleanup, and procedure-frame cleanup callback -> pending frame cleanup. Both assert retryable sealed state after the first Close and exactly-once discharge after the second. This validates the shared detached-batch + final-obligation-guard behavior at the actual interpreter integration boundary; no production change was required.

Test commit: `7eb95b3158f60925cf72c30cf4690e6e8e2630b0`. CI failed jobs were re-run after this commit; runner execution remains to be confirmed.


## Environment teardown reentrancy follow-up

The ownership audit found a real reentrancy hole in `Environment.Close`: unlike the EvaluationContext and Automation owner teardown guards, it marked the scope closed but did not mark teardown in progress. A host Release callback could recursively enter Close and revisit the same variable ownership graph. Added an explicit in-progress state and deterministic `ErrEnvironmentClosing` rejection for recursive entry. Later calls remain allowed after the outer pass exits, preserving retry after partial Release failures.

Regression `TestEnvironmentCloseRejectsReentrantCloseFromReleaseCallback` checks the nested sentinel, exactly-once Release, final lifecycle flags, and idempotent subsequent Close. Commits: `a32aeb0dd8acb9239108d4214491cb2624858269`, `365fe73f6cedda123f581ef49e004841499a62a3`.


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
