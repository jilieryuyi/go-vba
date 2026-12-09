# Session handoff — reentrant Host ByRef recovery enqueue

Date: 2026-12-09

## Current focus

Continue P10 Host Adapter transaction safety, specifically retained Class Host ByRef compensation ownership and retry behavior.

## Latest change

- Commit: `c05a4a3780f35f298e862e473b1d787963095f48`
- File: `internal/interpreter/class_byref_recovery_reentrant_enqueue_test.go`
- Regression: a Host Write callback synchronously appends a second compensation obligation while a batch retry is active. The test requires the current batch to finish only its original work snapshot, retain the appended task as Pending, and complete it exactly once on the next retry pass.

## Validation truth

- The workflow lookup for the latest documentation commit returned no run. Earlier run `48240884082` failed before reporting any job steps; its log download returned 404, so it provides no source-level diagnosis.
- No local Go test execution was performed.
- Latest earlier run `48238307439` failed both Linux and Windows jobs without steps or downloadable logs. Do not describe code as passing or failing on that evidence.

## Next steps

1. Inspect the workflow run for commit `c05a4a3780f35f298e862e473b1d787963095f48`.
2. Run focused ByRef recovery tests, full `go test ./...`, race detector, and `go vet ./...` on Go 1.23.
3. Panic-path regression and corrected error contract are committed (`5258fb80`, `a9019bc4`). `RetryHostByRefCompensation` converts Host Write panics to `HostByRefCompensationPanicError`, retains the current task as Failed/Panic and untouched reentrant tasks as Pending; test retries both to completion. Lease-release reentrancy is now covered (`28b01516`): release callback nested retry is rejected, reentrant task remains Pending outside the active snapshot, and the next batch drains it. Dispose/ByRef handoff gap is fixed (`bd13560f`): completion now checks the retained recovery queue, and the regression (`a510ba39`) verifies a task enqueued by `Class_Terminate` survives first ReleaseObject, can be retried, and does not replay termination. Context.Close registry handoff now has an integration regression (`c7e6b184`): first Close retains the class and dependent environments, context-level Retry restores Host state, and second Close finishes without replaying Class_Terminate. Context-level multi-instance retry now has a regression (`cb0d5d44`): all registered instances are attempted despite failures, errors remain joined, stats expose both retained obligations, and a later retry drains both. Cross-instance enqueue ordering is now covered (`8173ea54`, corrected one-shot callback fixture `b8bb3085`): a callback on an earlier registered instance can enqueue work for a later instance and that later work is processed in the same pass; enqueueing back to an already-visited instance remains pending for the next pass. This is the actual instance-snapshot + per-instance-live-queue behavior, not a global task snapshot. New-instance registration during a context retry is now covered (`2c32e9f2`): a Host recovery callback registers a class instance and publishes a task; registry stats expose it immediately, but the current pass does not visit it because the instance slice was snapshotted at entry. The next pass discovers and completes its task. Next inspect the actual class construction/registration path to determine whether callback-time object construction can publish the same kind of obligation, then add a Close/retry handoff integration case if supported. Keep Context's documented single-threaded contract.
4. Continue the broader Host Adapter transaction/resource ownership audit only after this queue contract is validated.

## Architecture constraints

GoVBA remains a Go interpreter for VBA language semantics. Do not recreate the Office document kernel. Office object models and document operations belong behind Host Adapter interfaces and will later connect to the user's existing Go Office kernel.


## 2026-12-09 continuation — real class-construction boundary audit

- Inspected `internal/interpreter/class_runtime.go`: `newClassInstanceDefinition` registers the instance in the Context registry before field initialization and `Class_Initialize`; failed construction therefore relies on retained Context ownership when cleanup itself cannot finish.
- The constructor rejects new instances once the EvaluationContext is closing/closed. This means a Host recovery callback during ordinary `ReleaseObject` may create a child while the Context is open, whereas a callback during `EvaluationContext.Close` must not create a new instance. These are distinct lifecycle cases and must not be conflated.
- Existing regression `TestContextByRefRecoveryDefersNewlyRegisteredInstanceUntilNextPass` manually registers a `classInstance`; it does not exercise the actual `newClassInstanceDefinition` construction path, initializer, or child-owned Environment cleanup.
- Next implementation batch: add an end-to-end callback test that constructs a real child class during recovery, verifies the child is registered but excluded from the current Context instance snapshot, and verifies its recovery task is retried on the next pass. Then cover the ReleaseObject versus Context.Close boundary and retain dependent Environment resources until child cleanup succeeds.
- Plan updated in commit 10a503f0c1a15f0e46035b56cac53803b50f8a70.

## CI status — latest available workflow

- The workflow for commit `5e4de92e414f3f6a12c0e473e0966b2270682fa4` is run `48242250365`; both Windows Native Automation and Go 1.23 Test jobs concluded `failure`.
- GitHub returned `steps: null` for both jobs and no job log URL. The failure cause remains unknown; this is not evidence of a source-level test failure or a passing test run.
- Local Go execution remains unavailable in this session. Focused tests, full suite, race detector, and vet remain unverified.


## 2026-12-09 implementation — real class construction during recovery

- Added `internal/interpreter/context_byref_recovery_real_construction_test.go` in commit `8d194fb82d51447c0d1734467d108f049a46b595`.
- Unlike the earlier registry-only fixture, the Host ByRef Write callback now calls the real `ctx.newClassInstance("RecoveryConstructedChild")` path. The child has a real field and `Class_Initialize` procedure, is registered through the production constructor, and receives its own retained Host ByRef recovery task.
- Acceptance assertions: first Context pass restores only the publisher, the constructed child is present in Context stats with its task still Pending, and the second pass restores the child exactly once. This directly exercises registry snapshot exclusion across actual object construction.
- This is a regression test addition, not a production behavior change: the inspected constructor/registry snapshot behavior already supports the intended contract. The test has not yet been executed locally. GitHub did not return a workflow run for the test commit at lookup time, so CI status is pending/unavailable.
- Remaining: add the complementary construction failure/cleanup ownership and Close-versus-ReleaseObject boundary tests, then run focused tests, full suite, race detector, vet, and inspect actual CI job logs.
- Development plan updated in commit `d357478ed3127b902479e0d53eac668f930cabba`.


## 2026-12-09 continuation — Close boundary for real constructed child

- Updated `internal/interpreter/context_byref_recovery_real_construction_test.go` in commit `901ee473e44353c63bf81a9d28c4a7123f033d52`.
- Removed an unverified test-only error identifier from the prior integration test; initialization mismatch now records an explicit local test error.
- Added `TestContextCloseRetainsRealConstructedInstanceUntilByRefRecoveryCompletes`: construct a real class instance, attach a pending Host ByRef compensation, call Context.Close, assert the instance remains registered and the compensation remains queued, assert further class construction is rejected with `ErrEvaluationContextClosed`, retry the retained compensation while Context is closing, then Close successfully and assert the registry is empty.
- This covers the Context.Close handoff boundary, including the critical rule that dependent class/environment resources cannot be torn down while ByRef restoration remains unresolved.
- Development plan updated in commit `e20ef90cfa511e316648d9edc2d9efe5afd4f6a0`.
- Verification remains outstanding: local Go execution is unavailable; no workflow run was returned for commit `901ee473e44353c63bf81a9d28c4a7123f033d52` at lookup time. Do not treat either regression as executed until CI provides logs.
- Next: exercise the same ownership boundary through `ReleaseObject` and a Host callback that attempts child construction during `Class_Terminate`; then run focused Go 1.23 tests, full suite, race detector, and vet.


## 2026-12-09 continuation — explicit ReleaseObject ownership barrier

- Added `TestReleaseObjectRetainsRealConstructedInstanceUntilByRefRecoveryCompletes` to `internal/interpreter/context_byref_recovery_real_construction_test.go` in commit `3fa3c7cb9a679de4786455bd4e1f6ff95165721b`.
- The test creates a production class instance, gives it a pending Host ByRef compensation, and asserts `ReleaseObject` returns `ErrClassInstanceByRefRecoveryPending` without unregistering the instance or dropping its task. It then retries recovery through the owning Context, releases again, and verifies the instance is unregistered and rejects member access as disposed.
- Together with the preceding Close test, the two public disposal entry points now have explicit regression coverage for the same ownership invariant: a class instance cannot surrender its Environment while a Host restore is unresolved.
- Plan updated in commit `77e743a924d8202e19753621e2448a796875a852`.
- CI status: the prior workflow runs for the test commits report failed jobs but GitHub exposes neither steps nor logs (job log retrieval returns BlobNotFound). A rerun request was accepted for run `48247478891`; its result is not yet available. No local Go execution has been performed in this session.
- Next: add a lifecycle callback test proving a `Class_Terminate` Host callback cannot create a new class while Context.Close is in its closing phase; then get actionable Go 1.23 CI logs and address any actual failures before claiming validation.


## CI follow-up after ReleaseObject coverage

- Push workflow for test commit `3fa3c7cb9a679de4786455bd4e1f6ff95165721b`: run `48247599512`; Linux Test and Windows Native Automation both concluded `failure`.
- GitHub again returned `steps: null`, `logs_url: null`, and no downloadable diagnostic artifacts. A failed-jobs rerun request was accepted, but the rerun also concluded `failure` without job details. The docs-only follow-up run `48247638192` likewise reports both jobs failed with no logs.
- Because the workflow definition runs gofmt, Go 1.23 tests, race detector (Linux), and vet, the available status alone cannot identify which stage failed. No claim is made that the new tests compile or pass. Next operator must obtain actual runner logs or restore workflow diagnostics before source-level CI failures can be triaged.


## 2026-12-09 continuation — Class_Terminate cannot publish child during Close

- Added `TestContextCloseRejectsClassConstructionFromClassTerminate` to `internal/interpreter/class_lifecycle_test.go` in commit `ea76cdacaed8842d57038b50a4a48f796c553e4a`.
- The test registers a real parent class with a typed child field. Its `Class_Terminate` executes `Set child = New ClosingCallbackChild`. During Context.Close, the production constructor must reject this with `ErrEvaluationContextClosed`; the error remains discoverable through `ErrClassTerminateFailed`, the parent still completes resource disposal, no child enters the Context registry, and a second Close finishes the Context.
- Plan updated in commit `5691ad433747fc8e6651bd40e115fc4d4f4e3781`.
- Workflow lookup for the test commit: run 48247903505 (completed/failure).
- Validation remains pending until Go 1.23 test output and runner logs are available. Prior Actions runs exposed failed jobs with null steps/log URLs and no artifacts; do not infer the failure stage.
- Next: test same-object reentrant ReleaseObject from Class_Terminate and nested parent/child termination ordering; then obtain actionable CI logs before making production changes.


## CI diagnostics update — Class_Terminate construction guard

- Test commit `ea76cdacaed8842d57038b50a4a48f796c553e4a` produced workflow run `48247903505`; both Linux Test and Windows Native Automation jobs concluded failure.
- Both jobs again returned `steps: null` and `logs_url: null`; fetching job logs returned GitHub BlobNotFound (2026-12-09T06:57:56Z). The run has no downloadable artifacts.
- A rerun request was accepted. Its result has not yet been checked.
- The current blocker is observability, not an identified source failure. Obtain runner logs or a usable artifact before interpreting these statuses.


## 2026-12-09 continuation — reentrant disposal and nested ownership

- Added `TestClassInstanceDisposeRejectsReentrantReleaseAndRemainsRetryable` and `TestNestedClassInstancesTerminateParentBeforeOwnedChild` to `internal/interpreter/class_lifecycle_test.go` in commit `69c6de66a3b06cb1952c2d3c53218152ef59dddb`; corrected the Variant string assertion to use the actual `Text()` accessor in follow-up commit `928d6175c38eb4fb608a5c1ecf9839af65599bd2`.
- The first test exercises the same-instance disposal guard: a reentrant ReleaseObject receives `ErrClassInstanceDisposalInProgress`, does not mark the instance disposed or unregister it, and the outer release can subsequently complete. The test injects the in-progress state directly; it is a guard contract test, not yet a callback-driven end-to-end reentrancy test.
- The second test constructs a parent whose `Class_Initialize` creates an owned child. On parent release it records lifecycle order and asserts parent termination precedes child termination (`PC`), both objects are unregistered, and Context.Close succeeds.
- Development plan updated in commit `74dfc30076028d3f0c2df3db4c3e1744b4d25df7`.
- Workflow lookup for follow-up test commit `928d6175c38eb4fb608a5c1ecf9839af65599bd2`: run 48248211788 (completed/failure).
- No local Go execution was performed. These tests remain unverified until the runner returns usable steps/logs; previous GitHub job logs repeatedly returned BlobNotFound.
- Next: replace the injected reentrancy fixture with a real Host callback path where feasible, then cover nested child cleanup failure and retry without repeating parent Class_Terminate.


## 2026-12-09 continuation — nested child cleanup failure

- Added `TestNestedChildTerminationFailureRetriesParentCleanupWithoutRepeatingTerminate` in commit `dc2640733425f74635eecc70c8b5c8efcc5fe085`.
- The test constructs a parent with an owned child. The child's one-shot `Class_Terminate` deliberately fails; parent release must report the nested termination error, retain the parent as a pending cleanup owner, and not unregister it while its field Environment still owns the child lease. A second parent release retries the already-terminated child cleanup, finishes parent disposal, and proves the parent's own `Class_Terminate` trace remains exactly `P`.
- Development plan updated in commit `fd35cc63c5f619ac3303c2f86a76ccc36d9d44a9`.
- CI run `48248409550` (Go 1.23 Test and Windows native Automation) completed with failure for both jobs, but job metadata again contained `steps:null` and `logs_url:null`; log retrieval returned 404 `BlobNotFound` and the run had no artifacts. This does not identify a source/test failure. No local Go test execution was performed; the new test is unverified pending usable CI output.
- Earlier run `48248211788` also remained failed with no step/log metadata after the rerun request.
- Next: inspect Environment/field cleanup retry invariants for multi-child batches (one child failing while later siblings still release), then add a multi-level nested graph test. Avoid treating the current direct state-injection reentrancy test as end-to-end callback coverage.


## 2026-12-09 continuation — multi-child cleanup batch

- Extended `TestNestedChildTerminationFailureRetriesParentCleanupWithoutRepeatingTerminate` (initial test commit `dc2640733425f74635eecc70c8b5c8efcc5fe085`; sibling coverage `62e24d9b685933b01b620dc7a34b1df787c9a109`; expectation correction `0b6438d8ddeb70a8c109b6ac625692f2e736baeb`; registration-count correction `6e908555bbde162c58e368dfbf2467b833cb65a7`).
- The parent now owns both a failing child and a healthy sibling. The test asserts all three instances are registered before release, the parent's termination runs once, the healthy sibling still terminates despite the other child's failure (`PS` trace), only the parent remains registered after the failed cleanup pass, and a second release finishes cleanup without repeating either successful callback.
- This specifically exercises Environment.Close's batch behavior: it continues releasing later owned cells after one child reference cleanup returns an error, while retaining the failed obligation for retry.
- Latest workflow lookup for `6e908555...` returned no run yet. The immediately preceding run `48248409550` failed on both jobs with missing step metadata/log URLs; log retrieval returned `BlobNotFound`, and no artifacts were published. No local Go tests have been run, so the expanded test remains unverified.
- Next: add a three-level ownership graph and exercise Context.Close (not only explicit ReleaseObject), including deterministic cleanup order and retry when a descendant fails.


## 2026-12-09 continuation — three-level Context.Close graph

- Added `TestContextCloseDisposesThreeLevelClassGraphInReverseConstructionOrder` in commit `76cf7828e489fa5a2af44995c36a098744a2e998`. It constructs Parent → Child → Grandchild via real `Class_Initialize` VBA procedures and asserts Context.Close runs callbacks in reverse construction order (`GCP`), unregisters all three objects, and closes the Context.
- Added `TestContextCloseRetriesThreeLevelGraphAfterDescendantTerminationFailure` in commit `3088a6607e6a14a4e840a71bc4754cdf84b38d07`. Grandchild records its callback then deliberately fails; Context.Close must continue through Child and Parent, report `ErrClassTerminateFailed`, retain a retryable Context (not marked closed), and let a second Close finish without replaying the one-shot callbacks. Follow-up commits `9de58609d8384a0e8e8b6a1f151062a3e1dc15bf`, `1f89b8b5d847d3ca7d7a53cf05ed64b0545aabe5`, and `d6c459244a035e87cc84c06cb051828091c16069` retain the trace cell across Environment teardown, make the failing descendant append its trace before returning the error, and normalize the cell lookup key.
- The trace cell is retained directly from the Environment before Close because a successful teardown clears `ctx.Variables`; tests then inspect the stable scalar cell to verify callback order after teardown.
- Workflow run `48248866009` for the earlier three-level test commit `3088a660...` reports both Go 1.23 Test and Windows Native Automation as failed, but job metadata has `steps:null` and `logs_url:null`. Previous attempts to fetch logs returned `BlobNotFound`; no artifacts were published. Workflow lookup for latest follow-up `d6c45924...` returned no run yet. No local Go test execution was performed, so these tests remain unverified.
- Next: inspect whether Context.Close's reverse-construction disposal of an already explicitly released descendant can cause stale field leases or duplicate cleanup attempts; then add a mixed graph test combining a prior explicit ReleaseObject with remaining live ancestors. Continue treating CI as inconclusive until usable logs are available.


## 2026-12-09 continuation — explicit descendant release before parent teardown

- Added `TestExplicitlyReleasedChildRemainsSafeWhenParentAndContextClose` in commit `7b4e25b4bba3b2950b451964f546d5cb5b8f0740`, then retained the trace cell across Context teardown in `2f864d68ffee3592be1f76baca44b8dc1ef499cc`. The test constructs a real Parent → Child graph, explicitly releases the child while the parent remains alive, then releases the parent and closes Context. It asserts the callback trace is `C` then `P`, the child's callback is not repeated during parent field cleanup, and the registry reaches zero.
- Added `TestFailedExplicitChildReleaseDoesNotRepeatTerminateDuringParentClose` in commit `f70d5cb7d3767da62ae7964c2e433e5fc650e88c`. The child's `Class_Terminate` records `C` then deliberately fails. The test expects explicit child release to return `ErrClassTerminateFailed` while the child completes resource disposal; parent remains live. Releasing parent should execute `P`, clean its retained field reference without replaying the child's failed callback, and leave no registered instances. Context.Close then completes without changing the `CP` trace.
- No production code changed in this continuation; inspected `classInstance.dispose` and `finishDisposeUnderGuard`: termination is guarded by `terminationDone`; already-disposed instances still pass through idempotent field/static cleanup; an instance unregisters only when fields, static locals, temporary argument cells, ByRef recovery, and event unsubscriber obligations are all clear.
- Workflow for commit `f70d5cb...` is run `48249358807`. Both Go 1.23 Test and Windows Native Automation jobs failed, but both returned `steps:null` and `logs_url:null`; fetching logs returned 404 `BlobNotFound` (2026-12-09T07:07:59Z and 07:08:01Z). No local Go execution was performed. The mixed-release tests remain unverified; do not interpret the status as proof of source failure or success.
- Next: add a deeper three-level mixed path where Grandchild is explicitly released first, Child is then explicitly released, and Parent is finally released; include a failing Grandchild variant to check lease-chain cleanup and one-shot callbacks across two ancestor environments. Then focus on getting actionable Actions logs (or add a workflow diagnostic artifact) before claiming test validation.


## 2026-12-09 continuation — three-level leaf-to-root explicit release

- Added `TestThreeLevelGraphSupportsLeafToRootExplicitReleaseBeforeContextClose` in commit `b1160c2dd969896e79dc4e561a4fad51f484a250`. The test constructs Parent → Child → Grandchild through real VBA initialization procedures, explicitly releases Grandchild, then Child, then Parent, and finally closes Context. It checks the intermediate disposed states and verifies the callback trace advances exactly `G`, `GC`, `GCP` without any ancestor teardown replaying a descendant callback.
- The commit-specific workflow lookup returned no run at the time of lookup. Previous related workflow run `48249358807` for the mixed two-level test reported both Go 1.23 and Windows Automation jobs failed without steps/log URLs; log fetch returned `BlobNotFound`. No local test execution is available, so all newly added lifecycle tests remain unverified.
- Next: exercise the same leaf-to-root path with a Grandchild termination callback that fails after recording its one-shot execution; explicitly retry that child, then release Child and Parent, and ensure the error does not poison ancestor leases or trigger callback replay. Also investigate Actions diagnostics independently.


## 2026-12-09 continuation — failed leaf retry across a three-level graph

- Added `TestThreeLevelGraphRetriesFailedGrandchildReleaseBeforeAncestorRelease` in commit `24ba123405a3e2a7fdd77321e5c7bb72aac296f4`. It constructs Parent → Child → Grandchild with real VBA initialization, makes Grandchild `Class_Terminate` append `G` and then fail, verifies only the leaf is disposed/unregistered, explicitly retries the same leaf release without replaying its callback, then releases Child and Parent and closes Context. The expected trace progresses `G` → `GC` → `GCP`; final registry size must be zero.
- Workflow lookup for `24ba1234...` returned no run yet. The previous run `48249504522` for the earlier leaf-to-root test had both jobs marked failure, but job payloads had `steps:null` and `logs_url:null`; the separate steps endpoint returned empty arrays. No local Go execution was performed. New regression remains unverified.
- The implementation question remains whether repeated `ReleaseObject` on an already disposed, unregistered leaf is a deliberate idempotent no-op or should surface a disposed-object error. The test currently asserts no error and no callback replay; confirm this contract against the public API docs and neighboring release tests before changing production behavior.
- Next: inspect API semantics for releasing stale object values, then cover descendant failure where the child has additional owned resources of its own; ensure its own cleanup continues and that retry/ancestor release do not double-close those resources.


## 2026-12-09 continuation — independent ByRef cleanup failure during leaf disposal

- Added `TestThreeLevelGraphRetainsGrandchildUntilIndependentRecoveryCleanupSucceeds` in commit `797392faedd1c16b1f8a1205da3df9d333e80a80`.
- The Grandchild terminator deliberately fails after recording `G`; independently, the Grandchild owns a Host ByRef compensation whose first write fails and whose next write succeeds. The test requires the first explicit release to expose both `ErrClassTerminateFailed` and `ErrClassInstanceByRefRecoveryPending`, retain all three registered instances, preserve the exact recovery task after the injected write failure, and dispose the Grandchild only after compensation succeeds. Subsequent Child/Parent release must yield exactly `GCP`, with no callback replay.
- The helper uses a fail-once Host `runtime.ArgumentReference`, and queues recovery on a real constructed Grandchild through the existing test helper. This covers a real instance graph and the production compensation retry queue, not just a synthetic disposed flag.
- Workflow `48249998585` for the new commit completed with failure in both Go test and Windows automation jobs, but GitHub returned `steps:null` and `logs_url:null`; no diagnostic logs were available. The preceding test commit's workflow also failed with the same missing job metadata. No local Go execution was performed. Therefore this regression is committed but not verified; do not interpret the CI conclusion as proof of a source failure without logs.
- Next: exercise the opposite ownership direction: release the Parent first while Grandchild's compensation is pending, ensure Parent/Child remain registered and their one-shot callbacks are not replayed, then retry compensation and release the Parent graph. This probes whether ancestor field-environment close retains and retries descendant cleanup obligations correctly.


## 2026-12-09 continuation — Parent-first retry of a blocked descendant graph

- Added `TestParentFirstReleaseRetainsAncestorGraphUntilGrandchildRecoveryCompletes` in commit `b63a4b8698bd489a01be742356d90b1e1f28ad7d`.
- The test starts with a real Parent → Child → Grandchild graph and queues a pending Host ByRef compensation on Grandchild. Releasing Parent first must run the one-shot callbacks in traversal order `PCG`, surface the descendant recovery-pending error, and retain all three instances. After Context-level compensation retry, releasing Parent again must dispose the entire graph, empty the registry, and preserve the callback trace `PCG`.
- The commit currently has no workflow run visible yet. The immediately preceding CI runs for commits `797392fa` and `24ba1234` were marked failed, but their jobs had no steps or logs URLs; there is still no evidence to diagnose source failure versus runner/infrastructure failure. No local Go test execution was performed. The new parent-first test is unverified.
- Current focused coverage now exercises both explicit leaf-first and ancestor-first disposal orders, plus a fail-once Host compensation write while a leaf is being released. Next work should inspect real CI diagnostics/workflow configuration and, once execution can be observed, fix any behavioral mismatch exposed by these assertions rather than weakening the ownership checks.


## 2026-12-09 continuation — Context.Close during active Class Host ByRef transaction

- Added `TestEvaluationContextCloseRetainsClassDuringHostByRefLease` in `internal/interpreter/class_runtime_test.go`, commit `5d9f6e8ab9710cf9d53fdcf1611e3113490b6412`.
- The test drives the real public Class Host invocation path with two aliases of one Host reference. The Host write-back blocks while its deduplicated `ArgumentLease` is held. A concurrent `EvaluationContext.Close` must leave the class registered and its field Environment live, report the active invocation/cleanup blockers, and remain retryable.
- Once the Host callback resumes, the test asserts one acquisition, one write, one release, zero held leases, and successful second Close.
- This is an additional regression test; no production code changed. No local Go execution was performed, and commit-specific Actions lookup returned no run. Do not report this test as passing until Go 1.23 CI produces usable job logs.
- Next: cover the complementary point where ByRef writes have committed but the Host lease-release callback is blocked. Assert Close cannot overtake release/cleanup handoff, and that retryable cleanup ownership is retained if release fails.


## CI update — active Class Host ByRef close regression

- Code commit: 5d9f6e8ab9710cf9d53fdcf1611e3113490b6412; push run 48318842285.
- Both Go 1.23 Linux and Windows native Automation jobs concluded failure. The jobs exposed steps=null; log downloads returned BlobNotFound, so there is no compiler/test diagnostic and no basis to attribute the failure to this test.
- A failed-job rerun was accepted; the same run is currently queued. Check it before the next source change.
- Docs commit run 48318960090 also failed without step metadata or logs.
- Plan progress after adding the regression: 2274 / 3619 checked tasks = 62.84%. This is the checkbox-based registered-task delivery ratio only.


### Rerun result

- The rerun of 48318842285 has completed and again failed both Windows native Automation and Go 1.23 Test. Latest job IDs 148356133913 and 148356134393 expose steps=null; both log downloads return BlobNotFound.
- There is still no actionable compiler or test output. The regression remains unverified; next work should prioritize restoring Actions diagnostics or running the source in a working Go 1.23 environment before changing production lifecycle behavior.


## 2026-12-09 continuation — failed Class construction cleanup ownership

- Added `TestFailedClassConstructionRetainsParentUntilAsNewChildCleanupRetry` to `internal/interpreter/class_lifecycle_test.go`; commits `2fde385245df752725b7cde8944660279574ec91` and `3574d8f9ede9ea34a9d09c8f538202fd987dc920`.
- Scenario: a real parent Class has a typed child field; parent `Class_Initialize` creates the child then raises. The child's `Class_Terminate` also raises. The regression expects constructor rollback to expose both lifecycle errors, retain the parent because its field Environment still owns cleanup work, and allow a later Context.Close to complete.
- No production code changed. Test not executed locally; require usable Go 1.23 CI logs before treating it as passing.
- Next: inspect and test constructor rollback when a child owns a pending Host ByRef compensation (rather than only a failing one-shot termination callback). Verify the parent retains the nested child recovery obligation through failed construction and Context-level retry, then Close completes without repeating Class_Initialize or Class_Terminate.


## CI update — failed constructor cleanup regression

- Push run 48319676977 for commit 3574d8f9 marked both Go 1.23 Test and Windows native Automation failed. Job IDs 148358456793 and 148358457475 returned steps=null; both log downloads returned BlobNotFound.
- A failed-job rerun request was accepted. Check run 48319676977 before making further production changes. No source-level diagnosis is available; the new regression remains unverified.


## 2026-12-09 continuation — hostile lifecycle panic payload formatting

- Added `TestClassLifecyclePanicBoundariesContainHostilePanicFormatting` and `panickingLifecyclePanicValue` to `internal/interpreter/class_lifecycle_test.go`; commits `5780b8d8c4e9c5857f0dd206d7866fb75e31fc27` and `1a81e91ce430c0b0739f8b8a5a5ecc732731b388`.
- Both Class_Initialize and Class_Terminate wrappers are invoked with a panic payload whose `String()` method panics. Expected stable errors end in `panic value formatting panicked`; no second panic should escape.
- No production change: existing safe panic formatting and lifecycle wrappers are now directly covered.
- Not run locally. Previous Go 1.23 Actions jobs remain uninformative (steps null; logs BlobNotFound). Verify this regression on an actionable runner before marking it passing.
- Next: add an end-to-end construction rollback case where a Host adapter callback panics while Class_Initialize is executing; assert the constructor returns `ErrClassInitializeFailed`, performs rollback, preserves the original panic diagnostic, and does not leak a registered instance or child field environment.


## CI update — lifecycle panic boundary regression

- Code commit 1a81e91c triggered push run 48320339396. Both Go 1.23 Linux and Windows jobs concluded failure; job payloads have steps=null/logs_url=null and downloads return BlobNotFound. Artifact listing is empty despite the workflow's always-upload diagnostics step.
- A failed-job rerun request was accepted. Do not treat this as a source test failure or passing validation; no executable diagnostic is available.


## 2026-12-09 continuation — Host factory panic during Class_Initialize

- Added `TestClassInitializeContainsHostObjectFactoryPanicAndRollsBackInstance` in `internal/interpreter/class_lifecycle_test.go`, commit `4e2e08220b8e5f818b9045fc4e5ea797561d5107`.
- Test path: `RegisterObjectFactory` installs an adapter factory; a real VBA class `Class_Initialize` executes `Set adapterObject = New HostFactoryPanicProbe`; the factory panics. Assertions cover `ErrClassInitializeFailed`, preserved `Class_Initialize panicked: adapter factory panic` diagnostic, exactly one factory invocation, zero registered instances after rollback, and successful Context.Close.
- No production changes. Not run locally; confirm New-expression resolution and rollback assertions in CI before claiming pass.
- Next: cover the harder partial-construction case: a child class is created and assigned before a subsequent adapter factory panics. Verify rollback releases the child exactly once, and if its Class_Terminate fails, retains the parent as the cleanup owner for a later Context.Close retry.


## CI update — Host factory panic constructor rollback

- Push run 48321064243 for commit 4e2e0822 reports both Go 1.23 jobs failed. The jobs have no step metadata or downloadable log URLs; artifact listing is empty. A failed-job rerun request was accepted.
- Do not infer that the test itself failed: no compiler or assertion diagnostics are available. The test remains unverified.


## 2026-12-09 continuation — nested Child retained after later Host factory panic

- Added `TestFailedClassConstructionRetainsChildAfterLaterHostFactoryPanic`, commit `e2dc97e1531a3bc6e7e601dc27bd4de6f21715b9`.
- Scenario: Parent Class_Initialize creates and assigns a typed Child, then invokes a registered Host object factory that panics. Child Class_Terminate increments a counter and raises. Constructor rollback must preserve both the original initialization/Host panic and nested termination error, retain Parent as the sole registered cleanup owner, and allow Context.Close to finish cleanup.
- The test asserts the Host factory and Child Class_Terminate each execute exactly once, the Parent remains registered after failed rollback, and Class_Terminate is not replayed during Context.Close retry.
- No production code changed. Not run locally; await actionable Go 1.23 CI logs.
- Next: add a deeper Parent → Child → Grandchild partial-construction chain with a Host ByRef compensation queued on Grandchild before the later adapter panic. Verify compensation retry and context teardown preserve the entire ownership chain and do not replay any lifecycle callback.


## CI update — nested Child cleanup after Host factory panic

- Push run 48321705377 for commit e2dc97e1 reports failure in both Go 1.23 jobs, but each job has steps=null/logs_url=null and the run has no artifacts. Rerun request accepted.
- No source-level diagnosis is available. The new nested cleanup regression remains unverified until an actionable run or local Go execution is available.


## 2026-12-09 continuation — three-level constructor rollback with Grandchild ByRef recovery

- Added `TestFailedThreeLevelConstructionRetainsGraphUntilGrandchildByRefRecovery` in `internal/interpreter/class_lifecycle_test.go`; commits `3f703d1b` and `ff9d1a48`.
- Parent Class_Initialize creates Child; Child Class_Initialize creates Grandchild. A registered Host object factory, called later in Parent initialization, locates the real Grandchild in the context registry, queues a Host ByRef compensation, then panics.
- Rollback must retain Parent/Child/Grandchild because the Grandchild's compensation is still pending. The reference rejects two recovery writes before accepting the third. The test asserts all three instances remain registered, the Child/Grandchild termination trace remains `CG`, recovery writes eventually restore the original value, Context.Close drains the graph, and no lifecycle callback is replayed.
- No production code changed. Not run locally; require actionable Go 1.23 CI logs.
- Next: inspect and repair the GitHub Actions diagnostics path so failed Go/Windows jobs expose actual step output and artifacts; then execute focused lifecycle/recovery tests before expanding further.


### CI follow-up — three-level constructor rollback

- Run 48322724638 initially concluded failure in both Go 1.23 jobs, with no step metadata, logs URLs, or artifacts. A failed-job rerun was accepted and the run is currently queued; inspect the rerun before further source changes.
- Current plan checklist: 2290/3640 (62.91%) (task completion ratio only).
