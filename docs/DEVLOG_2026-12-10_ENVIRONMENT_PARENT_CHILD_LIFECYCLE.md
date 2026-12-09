# Environment parent-child teardown regression — 2026-12-10

## Coverage added

Added `internal/interpreter/environment_parent_lifecycle_regression_test.go` with two focused regressions:

- `TestEnvironmentParentWaitsForLiveChildAndReleasesOwnership` verifies that a parent cannot complete while a child Environment remains live, that the child can close independently, and that the parent can then retry and complete.
- `TestEnvironmentRejectsChildCreationAfterParentClose` verifies that the checked child constructor returns `ErrEnvironmentParentClosed` and no child after parent teardown.

These tests lock down the ownership graph maintained by `NewChildEnvironmentChecked`, `Environment.Close`, and the parent's `children` set. They intentionally test the public lifecycle contract rather than reaching into internal maps.

## Validation

- Test commit: `b19e7707197db31a41459ead32260cf4af194aea`.
- No local Go test execution is claimed.
- Prior GitHub Actions runs have returned failed Linux/Windows jobs with `steps=null` and `logs_url=null`, so they do not provide actionable source diagnostics. Check this commit's run before treating the regression as verified.

## Next

- Add a failure/retry variant where a child's owned cleanup fails once, proving the parent remains blocked until the child actually completes.
- Inspect Environment l-value and clone cleanup token handoff to ensure failed child cleanup retains the same token and exact resource batch.
- Run the Environment and Context.Close lifecycle regressions under `go test -race` when a usable runner is available.


## Retry and nested-scope coverage

Follow-up tests added in commit `d986879125429f5f56a5a52c7f560a34f88b3c61`:

- `TestEnvironmentParentRemainsBlockedUntilChildCleanupRetrySucceeds` gives a child-owned object a one-shot Release failure. The child remains incomplete, parent Close remains blocked, the child retries the exact retained owned value, and only then can the parent close.
- `TestEnvironmentGrandparentWaitsForNestedChildTeardown` checks a three-level Environment hierarchy. Neither ancestor may complete while a descendant remains live; leaf-to-root teardown then completes successfully.

These are deterministic failure/retry and hierarchy tests; they do not introduce production behavior changes. Local execution remains unavailable in this workflow, so test results are not claimed until CI provides usable job output.


## Cleanup token identity across child retries

Added `TestEnvironmentChildLValueCleanupKeepsTokenIdentityAcrossRetry` in commit `a13be183c2c13c7a2450ae2a8bd03a1aaa991336`.

The test registers a child Environment l-value snapshot in an explicit `CleanupDependencyRegistry`, captures the acquisition-time token pointer and ID, then injects a one-shot Release failure. It verifies:

- The child retains the exact same token pointer and ID after failed Close.
- The token remains owned by `cleanupOwnerEnvironmentLValue` and the registry reports exactly one pending obligation.
- Registry validation succeeds both before and after the failed cleanup attempt.
- The parent remains blocked while the child token is pending.
- Successful retry completes that same token, empties the child queue, and permits parent teardown.

This is a test-only hardening change; no production code was modified. Local Go tests were not run, and CI must be checked for actionable diagnostics before claiming verification.



## Child clone rollback and context-token retry identity

Commit `f5d8d682e70266cceb118166c2a48aa55fe3726a` adds `TestChildEnvironmentCloneRollbackKeepsContextTokenAcrossRetry` to `internal/interpreter/environment_pending_clone_cleanup_test.go`.

The regression creates a context-owned parent/child Environment chain and injects repeated partial-clone rollback Release failures. It verifies that the child Environment's context cleanup token is transferred to the retry owner once, remains the same token through the retry, and is completed/detached only after the child cleanup succeeds. The parent remains blocked while the child rollback obligation is outstanding. Registry invariants are checked before and after successful retry.

This is test-only hardening; no production code changed. Local Go tests were not run. The GitHub Actions result must be reported separately from source-level verification.


## Reentrant Variable-owned Clone Cleanup across Context teardown

Commit `f3fec1cad87dd08ba567ad177898cf749750b4ee` adds `TestEvaluationContextRetainsVariableCloneCleanupEnqueuedDuringRetry` to `internal/interpreter/environment_reentrant_clone_cleanup_test.go`.

The test exercises the complete Variable → Environment → EvaluationContext path. A Variable-owned pending clone rollback fails during context teardown and registers a second pending rollback reentrantly on the same Variable. The test verifies that both handles remain queued in deterministic retry order, the failed handle retains its deduplication marker, the child Environment's original context token remains with the retry owner, and the context does not detach the child while cleanup is pending. A subsequent Close retries both handles, clears the queue and deduplication marker, completes the original Environment token, and leaves the dependency registry valid and empty.

This is regression-test coverage only; production code was not changed. Local Go tests were not run.


## Runtime pending cleanup concurrent Retry admission

Commit `a73c1643654261d94b1eee500a324b52831b4715` adds `internal/runtime/pending_object_reference_cleanup_concurrency_test.go`.

The test creates a pending rollback handle after an injected initial Release failure, then blocks the next Release callback while a Retry is active. A concurrent Retry must return `ErrObjectReferenceReleaseInProgress` without invoking another Release. Once the active retry succeeds, a later Retry remains idempotent and does not invoke Release again. The test synchronizes with channels and protects its call counter, avoiding timing-based sleeps.

This is test-only coverage; the Runtime implementation was not changed. Local Go tests were not run.


## PendingObjectReferenceCleanup status observability

Runtime production change `8c703c8f47180438f6eaf06d4adb8d923234b662` adds `PendingObjectReferenceCleanup.Status()`, returning tracked pending count, retry-in-progress state, and completion state. The handle now tracks the detached in-flight batch separately, so status and `Error()` do not incorrectly report an empty queue while Host Release callbacks are still executing. Panic recovery restores the batch and clears in-flight state; normal completion records only failed values.

Regression assertions were added in commits `30ff6eb757e36bbe1db1fafa8efb8ee83f7d9fa4` and `62eb2b852cfa2decbb7a1dc338415616435ea563`:
- in-flight cleanup remains counted and is reported as retrying;
- panic restores a retryable pending state;
- successful retry reports complete;
- repeated Retry remains idempotent.

Local Go tests were not run.


## Interpreter diagnostics for detached Runtime clone cleanup

Commit `eb9d7775252431db36892885b7b148721cd0cb31` extends `CleanupDiagnostics` with aggregate retained clone-cleanup status: handle count, pending acquired-reference count, retrying handle count, and completed handle count. The snapshot is derived from the retained-handle deduplication set, not only the live queue, because teardown detaches queue batches while invoking Host callbacks.

Regression commit `3e260483b4cbdbb9daa0686e86866189fbb60a62` checks diagnostics from inside the Release callback while the context queue is detached. It asserts that the handle and in-flight reference remain visible, and that the diagnostics return to zero after successful teardown. Local Go tests were not run.


## Legacy child-constructor rejection after failed parent Close

Added `TestLegacyChildConstructorReturnsInertScopeAfterFailedParentClose` in `internal/interpreter/environment_parent_failed_close_admission_test.go`.

The checked constructor already reports `ErrEnvironmentParentClosed` after a failed parent teardown. The legacy `NewChildEnvironment` API cannot return an error, so its documented compatibility behavior is to return an inert child carrying the admission error. The regression verifies that both `Declare` and `Close` on that rejected scope preserve the original error, that the parent child registry is unchanged, and that the rejected scope does not accidentally retry or take ownership of the parent's pending Host Release. The parent can then complete its own retry.

This is test-only contract coverage; production behavior is unchanged. Local Go tests and a usable CI result are still required before marking it verified.

## Rejected legacy child API consistency

A rejected legacy child Environment stores the parent admission error in `parentErr`. Before this change, several operations did not consult that field: `Get` and `Assign` returned the generic closed-scope error, `BindReference` returned a closing error, and lookup-based metadata paths could report unknown variables. This made the legacy constructor's inert-scope contract inconsistent.

The implementation now checks the stored admission error at the common variable lookup boundary and at direct operations that bypass it. The change covers binding, reads, writes, local-cell access, and lookup-backed metadata helpers. Declaration paths already routed through `declare` retain their existing guard.

Regression coverage asserts that the rejected scope consistently returns `ErrEnvironmentParentClosed` and cannot bind, read, write, or mutate declaration metadata. The test has been committed but has not yet been executed in a Go test environment; CI did not report a run for the latest commit.


## Environment read and owned-snapshot leases

Environment reads and writes can invoke proxy callbacks, including Host adapters. A plain closed-flag check does not prevent Close from beginning teardown after the check but before the callback finishes. `Get` and `Assign` now acquire a non-blocking lifecycle read lease and retain it through the operation. This uses TryRLock so reentrant Close does not deadlock; it receives `ErrEnvironmentClosing` while an operation is active.

`GetOwned` now performs its source read and reference clone under one lease. This closes a lifetime gap in the previous implementation, where the borrowed value was returned from `Get` before its COM references were independently retained.

A regression test exercises a blocked proxy read and verifies that Close cannot pass the active read lease. The code and test are committed, but no CI run has yet been observed for the newest commits. Validation remains pending.


## 2026-12-10 — Declaration and metadata lifecycle leases

- Added non-blocking lifecycle read leases to `Declare`, `DeclareTyped`, `DeclareUserDefinedType`, `DeclareVariant`, `DeclareFixedLengthString`, and `IsDeclaredVariant`.
- UDT and Variant declaration metadata is now committed while the same lease protects the cell; this closes the prior gap between inserting a variable and setting its declaration metadata.
- Added `TestEnvironmentDeclarationAndMetadataAPIsRespectLifecycleLease`: each API is checked while the exclusive lifecycle lock is held and after Close.
- Code commit: `89936d21fb0c308718e94ec3e9de577bc4e72ec9`. Test commit: `5d369839a9f6a44456eaf20dc0ce341bd8f12389`.
- Validation remains pending; the preceding commits had no workflow run returned by the repository workflow query.


## Follow-up correction — serialize declaration mutations

The declaration APIs mutate shared `values`/`order` maps or declaration metadata. A shared read lease would protect them from Close but would still permit two concurrent declarations to mutate the same map. The five mutating declaration APIs therefore use an exclusive non-blocking dispatch lease (`TryLock`), matching `BindReference`; `IsDeclaredVariant` remains a read lease. This serializes declaration mutations against each other and against Get/Assign/Close, while preserving the non-blocking reentrancy behavior.

- Correction commit: `f1406550741856d8f28ca6d04b872d97869df271`.
- The prior CI run `48372943650` failed on both jobs before any runner was assigned: both jobs report empty steps, runner_id=0, and complete within 2–3 seconds. Job logs return BlobNotFound and the run has no artifacts. The workflow itself is active. This is not evidence of a Go test failure; CI infrastructure/dispatch remains unresolved.


## 2026-12-10 — Variable-cell access serialization

- Added `variable.accessMu sync.RWMutex` to separate cell-value safety from Environment lifetime safety.
- `currentValue` uses `TryRLock`; `assignValue` uses `TryLock`. Concurrent access to the same cell is rejected with the new `ErrVariableBusy` instead of racing over the Variant, ownership flags, cleanup queues, or proxy callbacks.
- Try-lock behavior is intentional: Host/Proxy callbacks can re-enter the same cell. A blocking mutex could deadlock; a busy error makes the contention explicit.
- Added deterministic tests for a blocked read callback versus Assign and a blocked write callback versus Get.
- Code commit: `f19b3f7975c54bb982168cb5c41760013b281ead`. Test commit: `52682a976064ce3d890a60723fb3e44aa5e0d45a`.
- Important remaining ownership issue: a ByRef alias in a different Environment borrows a cell whose owner may close independently. The cell mutex serializes cell operations, but it does not yet register a lifetime dependency between alias Environment and owner Environment. This must be addressed before claiming cross-scope alias teardown is race-safe.
- Validation remains pending; no local Go runtime is available through the GitHub connector. CI runner dispatch/log issue persists.


## 2026-12-10 — Cross-Environment ByRef lifetime dependencies

- Added an owner-side borrower registry protected by the existing Environment relationship mutex.
- `BindReference` now registers the borrowing Environment while holding the owner's lifecycle read lease. Duplicate-name rejection occurs before registration, preventing leaked dependencies on failed binds.
- Owner `Close` refuses teardown with `ErrEnvironmentCleanupPending` while any registered borrower has not completed teardown.
- A borrower releases owner registrations only after its own Close has completed successfully. Failed/retryable cleanup therefore continues to keep borrowed cells alive.
- Added regression tests for owner-close rejection, successful borrower-then-owner teardown, and duplicate-bind registration rollback.
- Code commits: `48170b408398654df090966919b251fc656e9467`, `da9c69b7ecf4c33e19bd11688698e305f912ef5c`. Tests: `e9e51917dc4d5da476a63503853aa937c193b302`.
- Remaining audit: alias registrations currently model Environment-level borrowing (one dependency per borrower/owner pair), not individual alias counts. This is sufficient while bindings are immutable until Environment.Close; any future unbind/rebind API must update the registry transactionally. Direct internal cell pointer retention outside BindReference also needs auditing.
- CI validation pending; previous runs fail before producing runner steps/logs, so do not infer a code failure or a pass.


## 2026-12-10 — ByRef binding-path audit and retry coverage

- Audited the procedure activation path: `invokeProcedureDeclaration` installs retained ByRef argument cells through `frame.BindReference`, so ordinary VBA procedure ByRef parameters enter the owner/borrower registry rather than bypassing it.
- Project-level `VariableReference` arguments also flow through the same procedure activation binding for ByRef parameters. ParamArray references are read as values and do not remain aliases.
- Added a regression test with two aliases from one borrower to two cells in the same owner. It verifies the dependency is Environment-scoped (one registration), survives a failed borrower Close, and is removed only after a successful retry.
- Test commit: `c8db36d4d8268227a0fd22098c6bfa2419a59665`.
- Remaining edge to investigate: project `VariableReference` reads happen before the callee frame registers its ByRef alias. A caller-context teardown racing that pre-bind read needs an explicit acquisition lease or an atomic reference-admission helper. The cell owner dependency protects the retained callee alias after binding, not necessarily the argument-evaluation-to-bind interval.
- CI remains unverified; previous workflow jobs terminate without runner steps/logs.


## 2026-12-10 — Direct cell access owner leases

- Closed the project-reference pre-bind read gap at the cell boundary: `variable.currentValue` and `variable.assignValue` now acquire a non-blocking read lease from `ownerEnvironment` when one exists, even when called through a retained internal cell pointer rather than `Environment.Get/Assign`.
- This protects the argument snapshot/refresh before a procedure frame has installed its ByRef alias. If owner teardown wins admission first, direct access returns `ErrEnvironmentClosing` or `ErrEnvironmentClosed`; if cell access wins, owner Close cannot pass its exclusive lifecycle transition until the operation finishes.
- Cells without an Environment owner (temporary Host/class/proxy cells) continue to rely on their existing EvaluationContext/class-instance lifecycle guards; those paths remain a separate audit item.
- Added `TestDirectVariableCellAccessRequiresOwnerLifecycleLease` for direct read/write attempts during owner transition and after Close.
- Code commit: `b89a320137f5907c5e55fa77cabad531f26ce647`. Test commit: `f72e3ca22b8e67512d10f614ad13ce4bccaecde2`.
- Validation is still pending; GitHub Actions has repeatedly failed before runner steps/logs appear. Do not treat this as a passing test run.


## 2026-12-10 — Staged ByRef alias publication synchronization

- Audited ownerless proxy cells: class member proxies are guarded by the class instance's `beginInvocation/endInvocation` and disposal admission; context-attached external proxies reject operations once `EvaluationContext.ensureOpen` sees teardown. This is distinct from Environment-owned cells and does not justify assigning a fake Environment owner to every proxy.
- Found a concrete cell-level race in staged Host ByRef alias publication: `publishStagedAliasSnapshot` wrote `v.value` without `accessMu`, while read/write paths use that lock.
- Publication now uses non-blocking `accessMu.TryLock` and returns `ErrVariableBusy` on contention.
- Staged write callbacks now skip the initiating cell (its `assignValue` already owns the lock) and propagate failures from publishing to sibling alias cells instead of silently discarding them.
- Added `TestStagedAliasPublicationDoesNotRaceVariableAccess`.
- Commits: `08d6ce64f43564912e76df575c3a5d844062b094` (cell lock), `c824f10ef1280b4524b2e9cce20c513e0234ff84` (callback propagation), `95cfc52232497d37c8a37cb61bdc6112877f2a8e` (regression test).
- Remaining audit: ownerless external proxies rely on context-level admission checks but do not yet have a universal active-operation lease spanning the gap between `ensureOpen` and a Host callback. Class-instance member proxies additionally hold instance invocation leases. Evaluate a context-wide non-blocking operation lease before changing callback semantics.
- CI runner startup remains unverified; no test pass is claimed.


## 2026-12-10 — EvaluationContext proxy operation leases

- Added a Context operation admission counter protected by `operationMu`. Proxy operations are counted, not serialized, so nested/reentrant Host callbacks remain allowed.
- Ownerless proxy cell reads, writes, dispatch snapshots, and staged alias publication now acquire/release a Context operation lease.
- `EvaluationContext.Close` atomically seals new operation admission. If a proxy callback is still active, Close returns `ErrEvaluationContextCloseReentrant` without setting the Context closing state; callers may retry after the operation returns. It never blocks waiting for a Host callback.
- Added tests for Close racing a blocked ownerless proxy read and for nested reentrant proxy reads.
- Commits: `40e6fef161e3c98ed782be5657c7d60c8c50a6d0` (operation counter), `52f3aa7d1976e1053b649ea0f6584922c1d25d7a` (Close admission seal), `440592c249100cd7d37b5e5bf11aae8f5eda134b` (cell integration), `c2479dc7b17de4b5b9090f826d4912bb5186298a` (tests).
- Important scope: this lease protects operations routed through `variable` proxy-cell entry points. Direct Host adapter calls elsewhere must still be audited for an equivalent lease or a stronger enclosing execution/instance admission.
- CI validation remains unavailable; the test commit has not been reported as passing.



## Follow-up — Host procedure operation admission
Public Host ByRef procedure invocation now holds an EvaluationContext operation lease across argument identity/capability negotiation, transactional staging, VBA execution, write-back, and lease cleanup. Context.Close seals admission before reading mutable invocation state; a rejected preflight restores admission only when teardown had not previously started. Commits: `994325b6f0e1ba07eee2b092295eecea218056b1`, `92fc276d9d2c9051b20b1bf35777647843f60416`, `0e3cd6f98876d17d2f7a3ec55c05056f6937bdf5`.


## 2026-12-10 — Close admission rollback regression coverage

- Added `context_close_admission_rollback_test.go` with two state-transition regressions: a rejected first Close must reopen operation admission, while a rejected retry Close must preserve the already-sealed state.
- The tests also complete teardown after the preflight condition clears, verifying that both state paths remain retryable.
- Test commit: `9742511d07329ea41c99762bcf30430a14d6c433`.
- GitHub Actions run #19690 failed before creating any job steps (both Go 1.23 Linux and Windows jobs report empty step lists); this is an infrastructure/startup failure signal, not evidence that the new tests passed or failed. Local Go execution is not available through this GitHub-only workflow.


## 2026-12-10 — HostObject adapter boundary hardening

- `HostObjectFromVariant` now rejects typed-nil HostObject implementations. A Go interface containing a nil concrete pointer is itself non-nil; previously it passed the interface nil check and could escape into dispatch, where method calls could panic on a nil receiver.
- Added `isNilHostAdapter` using the same nil-capable-kind handling already used for Host ByRef lease providers, and regression coverage using a typed-nil `*classInstance` wrapped in `runtime.ObjectValue`.
- Commits: `1cd486a3c351b1a62f6f8100d9e92675943e36b4` (fix), `640301ee006635450156db7cc54321121cb147e7` (tests).
- CI continues to fail before job steps are created; no test result is available from GitHub Actions yet.


## 2026-12-10 — Typed interface HostObject admission

- Audited `classInterfaceView`: unlike `classInstance`, its public HostObject methods entered contract lookup and procedure dispatch without first acquiring the concrete instance's invocation lease.
- Added a shared `beginHostInvocation` guard and applied it to all 12 public HostObject entry points: member read, named read, method invoke, named invoke, property assignment, default-member lookup/invoke/assignment, and Let/Set variants.
- The guard uses `classInstance.beginInvocation`, so calls are rejected once the owning EvaluationContext has sealed teardown admission, and active calls participate in the same instance-disposal barrier as direct class HostObject calls.
- Added table-driven regression coverage for every public entry point when Context closing admission is already sealed.
- Commits: `8313620f6733f5a77e50831692dd923822299cc8`, `9526d10a4cf5156c5766be194e5bbfda2c5cb394`, `3fefa21552a73a168dbe6b2316e8ed791ea54398`.
- GitHub Actions has not yet supplied an actionable test log; do not treat the regression suite as verified until a runner executes the jobs.


## 2026-12-10 — External Event callback admission

- `EvaluationContext.SubscribeEvent` previously registered an external callback that captured the Context but did not re-enter the Context operation-admission protocol when the event source invoked it. A retained callback could therefore execute user code after `Close` had completed.
- Subscription registration now holds an operation lease across the external `SubscribeEvent` call. Each callback independently acquires an operation lease before cloning arguments or invoking the handler. A callback arriving after teardown admission is sealed returns `ErrEvaluationContextClosed`; an in-flight callback makes concurrent `Close` return `ErrEvaluationContextCloseReentrant` instead of tearing down beneath it.
- Added regression tests for post-Close callback rejection and concurrent Close while a callback is blocked.
- Commits: `f8712167d47855adb2e9154e20dbf39b83f9cbc1` (implementation), `60a2f0826ff1d455025a30ad5a696ee11120542e` (tests).
- Enumerator audit: the current interpreter keeps the exact enumerator across Resume and transfers failed `EnumeratorCloser.Close` obligations to Context cleanup. Remaining audit target is the ownership boundary for normal/early loop termination and context cleanup retries.
- CI must be checked for an actionable runner log; source commits alone do not establish test success.


### Strict teardown admission refinement

- The general operation-admission helper intentionally permits internal cleanup re-entry while `teardownDepth` is nonzero. Reusing it for external notifications would accidentally allow a late event callback to enter during teardown.
- Added `beginExternalOperation`, which rejects whenever `closingState` or `closedState` is set regardless of teardown depth, and switched both event registration and callback entry to this stricter lease.
- Added a regression test proving an external event callback cannot inherit internal teardown re-entry privileges.
- Commits: `0374de181d26711b779777fbf463874f373ee004`, `a3df2d4a4856b3d00933ad85850a5cc97812b66d`, `6c0ceccc6d5565fa6a28858ac4be2c3e559a40ce`.


## 2026-12-10 — Context-owned external Event subscriptions

- `EvaluationContext.SubscribeEvent` now transfers every successful external subscription into a Context-owned registry. The returned unsubscribe closure remains idempotent; on success it removes the obligation from the registry.
- `EvaluationContext.Close` drains this registry after sealing external admission and validating that no procedure is executing, but before Host leases, Class_Terminate, or dependent object-graph teardown. This prevents event sources from retaining callbacks into a dismantled Context.
- Unsubscribe panics are converted to cleanup errors and the exact subscription remains registered for a later Close retry. If an EventSource reports a SubscribeEvent error while also returning a live unsubscribe callback, and immediate rollback fails, that callback is also transferred to Context ownership rather than leaked.
- Added regression coverage for automatic unsubscription, repeated Close idempotency, transient unsubscribe failure/retry, and partial registration rollback/retry.
- Commits: `928766ac582f5e3e789d1762ec549aaf38a16fe2`, `4eb028bf18a55b4ae32eaa2ede92c9b03b85c0ba`, `0d2a2464a4fa86f963056baf93cd17ac31168f99`, `9d49b25d237b350655a8c5dbf2eec8bc05684de6`, `bd4a508a6e8b408a05c24ffcce722004530bcc00`, `3027287552c7ff5954668696477b5295e0614a9f`, `c7e15d0df4637d8ae514fffce7a9afd9d565e4cf`, `1e90f76369dc03f09ee5eda72159ecc3d37c7293`, `02d3f2b6c37c2176b6e46b7c05f63404a15054e4`.
- CI status must be checked independently; source and regression-test commits are not evidence that the suite passed.


## 2026-12-10 — Event subscription concurrency follow-up

- Explicit unsubscribe now acquires a strict external-operation lease. This prevents Context.Close from dismantling dependent state while an adapter's unsubscribe callback is executing and potentially re-entering GoVBA.
- The Context registry is per EvaluationContext and stores the exact unsubscriber returned by the source. A shared EventSource can therefore have independent subscriptions owned by multiple Contexts; closing one Context removes only its own listener.
- Added tests for same-source/multiple-Context isolation, explicit repeated unsubscribe, and transfer/retry of a failed rollback after partial registration.
- Commit additions: `48c34d33cff3bbf6d81077d7e2be7f16084244d3`, `28ddfa2dda5b8d3252b5a36464463b7c61c9bb37`, `5011925129dafce552bbd0d3faf0290c2287e53e`, `cd67129aa9315c9ebca032e0c044c999e97714c2`.


## 2026-12-10 — Reentrant unsubscribe safety

- Found and fixed a reentrancy hazard in the subscription wrapper: it previously held the per-subscription mutex while calling the host-provided unsubscribe callback. A host adapter that synchronously re-entered the returned unsubscribe closure could deadlock.
- The wrapper now marks the subscription as closing under lock, releases the lock before invoking the adapter, and commits closed state only after successful completion. Recursive/concurrent attempts observe an in-progress error instead of blocking; a panic resets the in-progress state so Context.Close can retry.
- Added a timeout-bounded regression test that forces synchronous re-entry from the host unsubscribe callback.
- Commits: `4b2adecec1899244b7b0ac4edd08ce20fcb2cbef`, `6e7bd38f38cbce7444662b42b80b6a41c4dea142`.
