# Development status addendum — ByRef destination writability preflight

Date: 2026-12-09

## Implemented

- Added optional runtime capability `DispatchReferenceWriteValidator`, which receives each staged Variant value.
- `AutomationDispatchReferenceSet.WriteBack` now validates every staged destination/value pair before publishing the first caller-storage write.
- The interpreter Environment adapter implements the capability and rejects writes to VBA Const cells before any ByRef result is published.
- Added `TestEnvironmentDispatchReferenceAutomationWriteBackPreflightsConstBeforeAnyMutation`: the first variable remains unchanged when a later ByRef destination is Const; the write-back set remains Bound and no compensation is necessary.

## Why this matters

A Const assignment is known to fail before mutating the cell. Previously, the generic write coordinator could only discover this during sequential publication, after earlier arguments might already have been written. Because generic adapters may partially mutate before returning an error, the coordinator conservatively compensates attempted writes. A read-only capability lets adapters reject known-invalid destinations in advance without weakening that conservative behavior for unknown adapters.

## Compatibility and limitations

- The capability is optional; existing DispatchReference implementations retain their prior behavior. Legacy adapters continue through the existing write/compensation path.
- It is a preflight, not a lock or atomic transaction. A concurrent state change can still occur after validation unless the adapter supplies a shared write lease.
- Environment remains non-concurrent; this implementation does not claim snapshot/version/lease support.
- CI run `48110981168` failed both jobs within approximately two seconds, reported no job steps and had runner ID 0. This is consistent with runner provisioning/infrastructure failure rather than a test assertion, but the logs and root cause are unavailable. Failed jobs were re-run; inspect the new run before attributing a code failure.

## Next

- Add validator panic/error containment tests and compatibility tests for references without the optional capability.
- Verify typed assignment errors and partial-write compensation with real Environment cells.
- Continue designing the common storage protocol only after all mutation and cleanup paths are inventoried.

## Additional runtime coverage

- Added runtime tests for validator rejection before any destination write and panic containment as `DispatchReferenceCallbackPanicError`.
- The tests also assert the write-back set remains Bound and compensation is not spuriously scheduled when preflight rejects a destination.

## CI observation

- Workflow run `48111892250` for runtime validator test commit `60df0cb6b78038c1bb31befe109b2bab98576628` also completed with both jobs failed and no step summaries. Earlier run `48110981168` and its retry showed the same no-step/runner-ID-0 pattern. Job logs are unavailable, so compilation and test results remain unverified; the repeated pattern points to a GitHub runner/workflow execution issue, but the exact cause is not confirmed.

## Typed assignment failure and compensation coverage

- Added `TestEnvironmentDispatchReferenceAutomationWriteBackPreflightsTypedAssignmentFailure`.
- Refactored `variable.assignValue` so deterministic type validation/coercion is performed by a reusable, side-effect-free `prepareAssignment` stage before storage mutation.
- The Environment adapter now validates each staged ByRef result against the actual destination's declared VBA type before the runtime begins publishing any destination. A nonnumeric BSTR returned through a Variant ByRef slot for a Long variable is rejected before either earlier or later caller variables are changed.
- The test asserts both original Long values remain intact and the write-back set remains Bound with no compensation pending. Runtime-level compensation remains covered by the existing generic adapter failure tests.

## Latest CI status

- Workflow run `48112254169` for the typed-assignment test commit `9056d1a8338197921d0fb99634b93ed227bbc0f1` again reports both Linux and Windows jobs failed with `steps: null`; no usable job logs are available. This repeats the no-step failure pattern across several consecutive pushes. The cause remains unconfirmed and none of the new test batches can be marked CI-verified.
- Formatting cleanup for the runtime binding declaration and preflight loop was committed separately as `990648327a3394ab1a03ff1ec781951125a2d0b5`. No workflow run was returned for that formatting-only commit at the time of this update.

## Value-aware validation design

- `DispatchReferenceWriteValidator` now receives the staged `Variant` value. This makes the optional capability useful for deterministic assignment checks, not only a static writable/Const flag.
- Runtime ordering is: validate lifecycle and captured revisions; read and convert every Automation cell into staged Variants; validate every staged destination/value pair; only then close the set and begin writes.
- The Environment adapter reuses `variable.prepareAssignment` so preflight and actual assignment share one coercion/type-check implementation. The preflight does not call proxy `writeValue` callbacks or replace owned values; those remain in the mutation phase.

## Repair-and-retry coverage

- Extended the Environment typed-assignment preflight test to repair the invalid staged Automation value and retry `WriteBack` on the same still-open binding set. The retry writes both intended Long values successfully and transitions the set from Bound to WrittenBack.
- Extended the runtime validator test to assert that the validator receives the exact staged Variant value, rather than merely being called.
- Latest code/test commits: `2e01502473f7e9e0b320b8a996c2197ff5891a7d`, `025899f97eb137ddcb1874e5c2cdcecc1d4dd08e`, `f1ab7a38efd9551612877f296c8a8ed585eb1b75`, `f585e1dea9aef43ca438105a110960197743c13d`, `fc4abaf9b88977b5979cc692ad80e2af181d3fd5`, `098eb640b0091c3ad6669c5d032e558f0893890d`, and `4e414812712ed303cf645280d984c54a61fa589f`.

## Proxy side-effect boundary

- Added `TestEnvironmentDispatchReferenceWritePreflightDoesNotInvokeProxyWriter`: value-aware preflight runs the shared assignment checks but does not invoke a variable's `writeValue` proxy callback. The callback is invoked exactly once when the actual reference write occurs.
- This preserves the separation between deterministic validation/coercion and potentially side-effecting proxy/host mutation callbacks.

- Workflow run `48113325805`, associated with the proxy side-effect test commit `9041bcf76a705c40369aa7b34af1d87e6500ef56`, again reports both Linux and Windows jobs failed with no step summaries. This continues the same runner-startup failure pattern; logs and actual test outcomes remain unavailable. The final test-message cleanup is commit `856f0a1fcf6212dcbb9e09da3785cbbd5196681d`; no run was returned for that commit when queried.

## Host class duplicate-ByRef integration

- Added `TestHostClassInvocationDuplicateByRefArgumentsShareEnvironmentStorage` in commit `fdd8ef9f2a7d1de588d5644cc807facb33587fb6`.
- The test calls a real class method through `InvokeMemberWithNamedArguments`, passes the same Environment-backed reference to two typed Long ByRef parameters, mutates through the first parameter, then mutates through the second. It asserts the second observes the first update, the caller Environment ends with the shared final value, and both returned argument snapshots agree.
- This specifically exercises the host-facing `stagedReferenceGroup` closure path, complementing the existing language-level duplicate-interface alias test.

## CI result for host alias regression

- Workflow run `48114391952` for commit `fdd8ef9f2a7d1de588d5644cc807facb33587fb6` completed with both `Windows native Automation (Go 1.23)` and `Test (Go 1.23)` failed. Both jobs again returned `steps: null`; no step logs are available through the run metadata. The new host alias test therefore remains unverified by CI, and the failure cannot be attributed to this test without logs.

## Host ByRef commit/compensation error visibility

- Updated `invokeNamedProcedure` so a failed Host ByRef publication returns an error chain containing the original commit error and every failed compensation error via `errors.Join`. This replaces the previous formatted-string-only rollback diagnostics; callers can now use `errors.Is` / `errors.As` to classify both causes.
- Added `TestHostClassByRefWritebackPreservesCommitAndCompensationErrors` in commit `ea2548dc4a86009245c4ac9c8eea5471e818c6f9`. It forces the second destination write to fail and then forces compensation attempts to fail, asserting both sentinel causes remain discoverable and the uncompensated first write is observable.
- Important limitation: this is diagnostic preservation, not durable compensation. Failed Host reference restores are not yet retained in an instance-level retry queue; callers/adapters must reconcile the affected storage after a compensation failure. A future change should introduce an explicit writeback outcome/recovery contract before claiming automatic retry safety.

- The failed run `48115104944` was manually re-queued with the failed-jobs rerun action. At the latest status check it was `queued`; no rerun result is available yet. This does not change the unverified test status.


## Retryable Host class ByRef compensation

- Added typed `HostByRefWritebackError` with multi-error unwrapping, failing argument index, and pending compensation count.
- Failed restores are retained as original-value/reference pairs on the class instance. `RetryHostByRefCompensation` retries them in reverse-publication order; successful restores are removed and failed restores remain pending.
- `PendingHostByRefCompensations` exposes queue size without invoking Host callbacks. Recovery callbacks execute outside the recovery mutex, and concurrent retry passes are rejected.
- Added an end-to-end regression proving a one-time restore failure is retained and later successfully retried.
- This remains in-memory, best-effort recovery. It is not durable across process termination and does not make multi-target Host publication atomic.
- CI validation is pending an allocated Go 1.23 runner with usable test logs.

- Added multi-target retry regression: two retained restores survive a failed retry pass and are both completed by a later retry. Pending queue assertions cover 2 → 2 → 0.


## ByRef compensation retry error aggregation

- Fixed a diagnostic-loss edge case in retryHostByRefCompensation: if a retry pass observes one or more ordinary Host write errors and a later callback panics, the returned error now joins the earlier callback errors with HostByRefCompensationPanicError.
- Task lifecycle remains unchanged: completed tasks are removed, ordinary failed tasks remain classified as write errors, the panicking task remains classified as panic, and unattempted tasks return to Pending.
- Added TestHostByRefRetryPanicPreservesEarlierWriteErrors, asserting both error-chain discoverability and per-task status/attempt metadata.
- Implementation commit: 831cecdae1942ed22d8ed99fa3ffcea7502cc45b; regression commit: 6f586d0edfe9ac630f8426d36b0c3571e9823291.
- Validation is pending an allocated Go 1.23 runner with usable test logs; no test pass is claimed.


## P10-4 — ByRef recovery and Class disposal coordination

- Added a recovery-shutdown gate serialized by the ByRef recovery mutex. Class disposal now refuses to begin while retained Host ByRef compensation tasks exist or a retry pass is active.
- While disposal owns the gate, new retry passes return ErrClassInstanceByRefRecoveryInProgress; the gate is always released after the disposal attempt so recovery and disposal can be retried in order.
- Added public sentinel errors ErrClassInstanceByRefRecoveryPending and ErrClassInstanceByRefRecoveryInProgress.
- Added tests proving pending restores prevent Class_Terminate/field teardown and that active recovery blocks shutdown.
- Implementation: c4ac273a5f75b1a1736fe974c4e1fbd074cb8deb; tests: c97b91324884298e5b391267010fc024f1d56042; public API: 1aa13f4969e60c7a902d7d7181ddaeb5dbc4bcd2.
- Go 1.23 CI verification remains pending actual runner steps and test logs.


## CI observation for P10-4 disposal coordination

- Workflow run 48121889630 for test commit c97b91324884298e5b391267010fc024f1d56042 completed with both Test (Go 1.23) and Windows native Automation (Go 1.23) marked failed.
- Both job records returned steps=null and logs_url=null. No compile/test output is available, so this is not evidence of a source-level test failure and the regression remains unverified.


## P10-5 — reference lease and ByRef recovery retry interaction

- Added `TestClassInstanceReferenceLeaseRetriesAfterByRefRecovery` to cover a reference lease reaching zero references while Host ByRef compensation is pending.
- The test asserts that the first Close returns `ErrClassInstanceByRefRecoveryPending`, commits the reference decrement once, leaves the instance undisposed, allows the recovery task to complete, and then allows the same lease handle to retry disposal without a second decrement.
- No per-task reference lease was added: the existing class lease already retains its retry handle and its decrement-once contract composes with the ByRef shutdown gate. Duplicating ownership per recovery task is not justified by current evidence.
- Regression commit: `63af33979d9e4281f66cc2810713cb5e48b6711b`.
- Validation depends on a Go 1.23 Actions runner returning actual steps and test logs.


### CI observation — P10-5 reference lease regression

- Workflow run `48122446846` for test commit `63af33979d9e4281f66cc2810713cb5e48b6711b` completed with both Go 1.23 jobs marked failed.
- Both job records again returned `steps=null` and `logs_url=null`; there is no compiler or test output. Keep this regression unverified rather than attributing the result to source code.


## P10-6 — retained ByRef reference identity and lifetime contract

- Clarified that `ArgumentReferenceIdentity` is invocation-scoped alias metadata, not a durable locator for compensation retries.
- Clarified that a reference retained by a pending compensation task must remain bound to the same logical Host storage location until the task is resolved.
- Added `TestHostByRefRecoveryUsesRetainedReferenceNotInvocationIdentity`, which changes the invocation identity after enqueue and proves retry continues through the exact retained reference object.
- Regression: `784b1ba0e5c2fd7c455b58fe7c42fa2e5d1cfe31`; contract: `34bcd474fd297204a1dd233c02f5c0f3689069df`.
- CI validation is pending usable Go 1.23 runner steps and logs.


### CI observation — P10-6 retained reference identity regression

- Workflow run `48123128493` for test commit `784b1ba0e5c2fd7c455b58fe7c42fa2e5d1cfe31` completed with both Go 1.23 jobs marked failed.
- Both job records returned `steps=null` and `logs_url=null`. There is no compiler or test output, so this is an infrastructure/runner visibility limitation; the test remains unverified.


## P10-7 — retained Host ByRef recovery leases

- Added optional public `HostArgumentRecoveryLease` and internal `ArgumentReferenceRecoveryLease`, separate from the per-invocation lease.
- A retained compensation task acquires a recovery lease when supported. The lease remains held through retries and is released only after restoration succeeds.
- Release failures are retryable independently: the task records `restoreCompleted`, so the next retry attempts only lease release and never repeats the already successful restore write.
- Public adapter composition preserves this capability for scalar and array references, including transaction-backed array wrappers. Legacy references remain compatible and retain their prior lifetime obligations.
- Added coverage for actual failed-writeback lease acquisition/release and release-only retry without duplicate writes.
- Commits: runtime `2024308`; public API `f6a598c`; interpreter `65396a1`; tests `26b91b7`; adapter `5f13883`; panic containment `a75a6c9`.
- CI validation pending usable Go 1.23 runner steps and logs.


### CI observation — P10-7 retained recovery lease

- Workflow run `48124081238` for interpreter commit `a75a6c99411f0be3d2794d9aef616b5d38e42018` completed with both Go 1.23 jobs marked failed.
- Both job records returned `steps=null` and `logs_url=null`; no compiler or test output is available. The new recovery-lease behavior remains unverified by CI.


### CI observation — P10-7 recovery lease

- Workflow run `48124081238` reports both Go 1.23 jobs as failed, but the job records have `steps=null` and `logs_url=null`.
- No Go compiler/test output is available; the implementation and regression tests remain unverified by CI. Do not infer a source failure or a pass from this run.


## P10-8 — recovery lease acquisition retry

- Fixed a lifecycle hole from P10-7: when initial Recovery Lease acquisition fails, the task now retains the optional acquisition capability and retries acquisition before any subsequent restore write. It no longer writes through an unpinned reference while the adapter says the lease is unavailable.
- Added `acquire_error` failure classification and exported public constants for both acquisition and release failures.
- Retry panic classification now tracks the callback phase (acquire/write/release). A release panic keeps `restoreCompleted`, so retry will not repeat the successful restore.
- Tests: `TestHostByRefRecoveryLeaseAcquisitionFailureRetriesBeforeRestore`; updated `TestHostClassByRefFailedCompensationCanBeRetried` to exercise initial acquire failure, then successful reacquisition and restore.
- Commits: interpreter `6d202d2`; tests `b7115ff`; public API `9833214`.
- CI run `48125377388` pending job-log inspection; do not claim validation until logs are available.


### P10-8 follow-up — release panic regression

- Added `TestHostByRefRecoveryLeaseReleasePanicRetriesWithoutRewriting`: a panicking release callback leaves the task queued as `release_error` with `restoreCompleted=true`; the next retry releases successfully without repeating the restore write.
- Test commit: `38346a5`.
- Workflow lookup for `38346a54d0b1281537ac92d3e012509e2bc1d83c` returned no run at lookup time. The prior workflow run `48125377388` reported both Go 1.23 jobs failed but provided no steps or logs. The new panic regression remains unverified until a usable CI run/log is available.


### P10-8 final review

- Added `TestHostByRefRecoveryLeaseReleasePanicRetriesWithoutRewriting` to verify a panicking release callback remains queued as `release_error`, preserves `restoreCompleted`, and can be retried without another restore write (test commit `38346a5`).
- Corrected phase-aware panic bookkeeping so a panic from the restore `Write` callback remains classified as `panic`, while acquisition and release callback failures retain their dedicated `acquire_error` / `release_error` classifications (interpreter commit `c714426`).
- Workflow lookup for `c714426b9854e5d98651c4a032799fd33d23ed7b` returned no run at lookup time. The previous run `48125377388` had failed conclusions but no steps/logs. This round remains CI-unverified.


## P10-9 — Recovery Queue task observability

- Extended `HostByRefCompensationTask` snapshots with `RecoveryLeaseSupported`, `RecoveryLeaseHeld`, and `RestoreCompleted` so callers can distinguish missing capability, acquisition pending, held lease, and restore-complete/release-pending states.
- Retry mutations for snapshot-visible lease and restore state now occur under `byRefRecoveryMu`.
- Tests: acquisition failure snapshot assertions; new `TestHostByRefRecoveryTaskSnapshotExposesLeaseCleanupState` covers release failure and release-only retry.
- Commits: implementation `2536b18`; tests `d3f420a`.
- Workflow lookup for test commit returned no run; no local Go execution was performed. Verification remains pending.


### CI observation — P10-9 Recovery Queue observability

- Workflow run `48126255725` for test commit `d3f420ace446340f3d199414eb631519b6b480d2` completed with both Go 1.23 jobs marked failed.
- Job records returned `steps=null` and `logs_url=null`; no compiler/test output is available. This is not enough to attribute the failure to the source changes, and it is not a passing verification.


## P10-10 — Recovery Queue statistics and snapshot synchronization

- Added public `HostByRefCompensationQueueStats` and exposed it on `HostByRefRecoveryManager`.
- Counters: total/pending/retrying/failed tasks; supported/held recovery leases; restore-completed tasks; latest acquire/write/release/panic failure classifications.
- Summary is collected under one recovery mutex and invokes no Host callbacks.
- Retry now reads and updates snapshot-visible lease/restore fields under the same mutex while keeping callbacks outside it.
- No cancellation API was added: silently removing a retained restore could abandon backing-store compensation or leak a held lease.
- Commits: `cb15229`, `bbb38c0`, `093b48c`, `a0f8789`, `848cf15`.
- Tests added: `TestHostByRefCompensationQueueStats`; verification pending CI logs.


### CI observation — P10-10

- Workflow run `48126916159` for test commit `848cf15df8990b41f908167b286361f8ed1f8d81` reports both Go 1.23 jobs failed.
- Both job records returned `steps=null` and `logs_url=null`; there is no compiler or test output to diagnose. This is not a passing verification and does not establish a source-level failure.


## P10-11 — Context-level recovery queue aggregation

- Added `HostByRefContextRecoveryStats` and `EvaluationContext.HostByRefRecoveryStats()` to aggregate queue counters across currently registered class instances.
- Reports registered instance count, instances with pending recovery, and summed per-instance counters. Does not execute callbacks or mutate ownership.
- Public `govba` package exports the aggregate stats type.
- Context registry keeps instances whose disposal fails; those queues remain discoverable for a later `Close` retry. Successfully disposed instances are unregistered and disappear from aggregate counts.
- Context lifecycle is not concurrency-safe; aggregate reads must be coordinated with execution and `Close`.
- Test: `TestEvaluationContextAggregatesHostByRefRecoveryQueues`.
- Commits: `b2b4aa9`, `4c8b040`, `68c8329`, `36de09b`.
- CI run `48127787016` was queued at initial inspection; final result pending.


### CI observation — P10-11

- Workflow run `48127787016` completed with both Go 1.23 jobs marked failed.
- Both job records expose `steps=null` and `logs_url=null`; no compiler or test output is available. This is not a successful verification and does not establish a source-level failure.


## P10-12 — Retain dependent context resources during class recovery

- Fixed `EvaluationContext.Close`: after attempting the reverse-order class-instance disposal pass, if any instance remains registered, teardown now returns immediately before closing project files, clone/Variant/frame/l-value obligations, module environments, Static environments, or project/current environments.
- This is required because a class instance may remain registered when `beginHostByRefRecoveryShutdown` rejects disposal due to pending/in-progress Host ByRef compensation. Closing its dependency graph in the same pass would make a later recovery retry unsafe.
- Added `TestEvaluationContextRetainsDependentEnvironmentsWhileClassRecoveryIsPending`, which verifies a pending instance blocks context closure and preserves project-owned references, then clears the simulated recovery obligation and verifies a later Close disposes the instance and context.
- Commits: implementation `d1a1b76`; test `bafb338`.
- CI run `48128412559`: both Go 1.23 jobs marked failed; job records have `steps=null` and `logs_url=null`. No test/compiler output is available, so verification remains inconclusive.


## P10-13 — Gate class teardown on pre-class Host cleanup

- `EvaluationContext.Close` now stops after draining Host ByRef lease, Host enumerator, and rejected transaction cleanup queues if any callback failed or any of these queues received newly registered work.
- These resources protect external storage/adapter state that Class_Terminate and environment teardown may depend on. Continuing into class disposal after a failed release could invalidate dependencies while the lease remains held.
- Added `TestEvaluationContextDefersClassTerminationUntilHostLeaseCleanupSucceeds`: first lease release fails and the registered class instance remains untouched; the second Close retries the lease before disposing the class and completing context shutdown.
- Commits: guard `debac725`; regression test `77f2ebc`; fixture correction `f4ff716`.
- CI run `48128916382`: both Go 1.23 jobs failed; job records expose `steps=null` and `logs_url=null`, so no source-level diagnosis or passing verification is available.
