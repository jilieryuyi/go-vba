## Continuation — 2026-12-22 FreeBSD WAL quarantine collision budget

- Added `TestFreeBSDWALSnapshotTempCleanupFailsClosedAfterQuarantineNameCollisions` to the existing `host_argument_transaction_registry_wal_freebsd_test.go`.
- The test injects eight `EEXIST` results into the invocation-scoped exclusive-rename seam and asserts bounded retries plus preservation of the original inode and bytes. No new test file or production change.
- The test is committed with the accompanying plan/status update, but has not been executed. Latest push run #28725 (ID `50932087223`) remains queued for Linux, Windows, and macOS with no runner steps/logs; native FreeBSD execution is still required.
- Next: continue the platform no-replace/ACL audit for OpenBSD, NetBSD, DragonFly, AIX, and Solaris; do not substitute ordinary rename/unlink for exclusive quarantine.

## Continuation — 2026-12-22 WAL lease-marker restore collision

- New Linux regression commit: `ef264f57ba0d0e31afacdd237cdb8e67324451ed`.
- Added `TestWALLeaseMarkerRemovalPreservesQuarantineAfterRestoreCollision` to the existing `host_argument_platform_linux_test.go`: post-quarantine failure + replacement at the original marker path forces restore collision; test verifies both errors via `errors.Is`, replacement unchanged, and original marker preserved at quarantine name.
- No production fix needed; existing implementation preserves the quarantine object and joins restore failure.
- Plan/status updated; registered task count 5409/8143 (66.43%).
- Next: validate CI when runners start; continue reviewing platform lease removal only for concrete missing guarantees. Windows deletion is performed by handle through NT file disposition; Linux final unlink race is explicitly bounded to same-effective-UID/ACL trust boundary and owner-controlled directory.

---

## Continuation — 2026-12-22 repeated WAL restore-collision aggregation

- Main-branch test commit: `c2237263f2fa3b4419d1efb4cc7acde549b1b6e2`.
- Extended the existing Linux Snapshot-temp cleanup batch regression in `host_argument_platform_linux_test.go`: two unsafe symlink candidates each encounter an injected validation error plus a restore-name collision; both error causes remain discoverable, both replacements and quarantine entries are preserved, and a third regular candidate is still removed.
- Asserted exactly one pinned-directory sync for the whole multi-failure batch. No new test file and no production behavior change were needed.
- Plan/status were updated; registered plan count is 5405/8138 (66.42%).
- No local Go test execution is claimed. Latest code/test push run #28100 (ID `50866684952`) has Linux Test, Windows native Automation, and macOS Unix validation all queued with `steps: null` and no logs; no runner-backed validation is available. Do not count queued jobs as passes.
- Next: inspect latest push run/checks for the test and docs commits; execute focused Linux cleanup/checkpoint tests, full Linux tests, race/Vet, and Windows/macOS CI when runners allocate. Continue platform cleanup audit only where a concrete untested guarantee or code defect is identified.

---

## Continuation — 2026-12-22 WAL acquire verification injection

- Latest source/test commits: `aa61eefe` (verification seam), `f04e2f72` (end-to-end regression).
- Latest development plan records deterministic post-create verification failure coverage as complete.
- `TestWALWriterLeaseAcquireVerificationFailureCleansOnlyOwnedMarker` remains grouped in `host_argument_test.go`; no new test file.
- Test simulates parent-directory replacement after marker creation. It checks no lease is returned, the injected sentinel is preserved, cleanup refusal is surfaced, and the replacement marker is untouched.
- No CI workflow run was returned for the test commit at the time of this checkpoint; no Go test result is claimed.
- Remaining priority: review exact platform marker removal implementation and close or explicitly document the marker-entry unlink race; validate actual Linux/macOS/Windows jobs when runners execute.

---

## Continuation — 2026-12-22 00:42 +08:00

- Current main HEAD at handoff: `40ebb274823e81f731d731dd901b4f5303dc3e64` (plan documentation commit); latest source/test commit: `0da1a0bd511abe1d3d0935221c01a2714145ab0b`.
- Added a grouped WAL failed-acquire cleanup guard regression in the existing `host_argument_test.go`. It proves parent-directory replacement prevents cleanup and preserves the replacement marker. It does not yet drive the complete acquire path with injected verification failure.
- Plan updated in `docs/DEVELOPMENT_PLAN.md`; status checkpoint recorded in `docs/DEVELOPMENT_STATUS.md`.
- Actions run #27937 (ID `50849248376`) for the source/test commit remains queued; no runner-backed result is available. Run #27936 has three queued jobs (Windows native Automation, macOS Unix validation, Linux Go 1.23), all without steps/logs.
- Next: introduce deterministic verification-boundary failure injection, add complete acquire-path assertions (including original error preservation and marker cleanup), then continue platform-specific unlink semantics. Do not mark CI validation complete until actual jobs execute.
- Continue directly on `main`; keep same-module regressions in `host_argument_test.go`.

---

## Continuation — 2026-12-21 18:12 +08:00

- Latest code/test commit: `6c38166f39eadbd04ce7405fa3d7e1485143fe64`; plan update: `31b86caf0fedddac9852779fd4b9805a3bc2d61b`; status update: `3a34c6d51a0282eccfef1d531befc8befadfc10c`.
- Added explicit 32-level accepted and 33-level rejected recursive chains for VT_SAFEARRAY and CARRAY; retained pointer chains and self-cycle coverage in the same existing Windows native TypeLib test file.
- Actions Run #27404 (ID `50773686757`) is Queued; both Linux Go 1.23 and Windows native Automation jobs are queued without steps/logs. Combined commit status has no reported checks. Do not report CI success.
- Development plan count: 4,672 / 7,124 checked items (65.58%).
- Next: inspect Run #27404 as jobs become available; investigate actual failures, and continue native Automation descriptor validation without adding redundant test files.

---

## Continuation — 2026-12-21 18:02 +08:00

- Added 32-level accepted and 33-level rejected recursive descriptor trees for VT_SAFEARRAY and CARRAY, in the same existing native TypeLib test. Existing pointer depth tests and pointer/SAFEARRAY/CARRAY self-cycle cases remain grouped there.
- Test commit: `6c38166f39eadbd04ce7405fa3d7e1485143fe64`; plan/status updates follow this change.
- Run #27398 (ID `50773350821`) for the prior code remains queued at last check; inspect the run for this test commit and do not claim CI success without completed jobs/logs.
- Next: keep auditing native descriptor boundaries and follow up any real Windows/Linux CI errors.

---

## Continuation — 2026-12-21 17:46 +08:00

- Main-branch test commit: `91ac2c3399a4aa1129f8027a9cb5533021bf856d`; plan commit: `a243287b8a6d37927575a32c712e734cfff9c411`; status commit: `3980ce409b02656beeca2526207c3d8b20c6b449`.
- Extended the existing native TypeLib recursive-descriptor test with self-referential VT_SAFEARRAY and CARRAY/ARRAYDESC.Element cases, in addition to the existing pointer cycle and 32/33-depth boundary checks. No new test file.
- Source/test work is committed; Windows native Automation, Linux full/race/Vet, and Windows cross-compilation remain unverified until Actions supplies actual steps and logs.
- Previous HEAD run #27397 (ID `50773114860`) had Windows native Automation and Linux Go 1.23 jobs queued with no steps/logs. Code run #27398 (ID `50773350821`) is also queued with both jobs lacking steps/logs; no test pass is claimed.
- Next: validate the newly covered recursive paths, then continue the native TypeLib descriptor ownership/metadata audit.

---

## Partial Module Static cleanup retry coverage — 2026-12-11

- Expanded `TestEvaluationContextRetainsModuleAncestorsWhileStaticCleanupFails` with two sibling Module Static Environments: the first closes successfully and the second has an injected transient Release failure.
- The first Close now asserts successful sibling release occurs exactly once and its registry alias is removed, while the failed Environment remains registered and its module/project ancestors remain live.
- The retry asserts the failed release completes and the already-successful sibling is not released a second time.
- Code commit: `10d14ec68ede3e631898f958865d579bf96fba8a`.
- Actions run #23300 (`48754804367`): Linux and Windows jobs failed with `steps: null` and no logs. No Go test execution result is available.
- Next: add a shared-Environment alias case spanning multiple module Static registries to verify partial cleanup removes every alias only after one successful close and preserves all aliases after failure.

---

## Module Static diagnostic teardown coverage — 2026-12-11

- Extended `TestCleanupDiagnosticsOrdersModuleStaticSlotsByModuleAndProcedureName` to retain references to all four manually registered module Static Environments.
- The test now asserts `EvaluationContext.Close()` clears each module's Static registry and closes every distinct Environment, covering the Context.Close → ResetAllModuleStaticLocals ownership path rather than checking diagnostic ordering alone.
- Code commit: `5e3a46520c4a1b1e074ed4b2231863c925b88cb2`.
- Actions run #23297 (`48754389322`): Linux and Windows jobs both failed with `steps: null` and no logs. No Go test execution result is available; formatting and runtime behavior remain unverified.
- Next: inspect retry behavior when a manually registered module Static Environment fails its first Close, ensuring successful siblings are not repeated and failed aliases remain registered for the next Context.Close pass.

---

## Development continuation — 2026-12-11 17:23 +08:00

- Added explicit successful `EvaluationContext.Close()` assertions to cleanup diagnostic tests for tracked/shared Static aliases, completed Environment tokens, and lexical parent-chain aliases. Code commit: `3a2016a660288e8f6ef1a5b0a6af5f79f24208e0`.
- Rechecked Actions run #23280 (`48753481272`) for this HEAD: both Linux and Windows jobs completed as failures with `steps: null` and no logs. This remains a runner-allocation/platform execution blocker, not an observed Go compile/test failure.
- Do not claim formatting, unit, race, vet, native Automation, or cross-compile validation passed.
- Next batch: continue cleanup diagnostic ownership coverage for foreign/completed tokens and manually constructed module Static registries; then return to ByRef rollback and event lifecycle acceptance once CI can execute real steps.

---

## Development continuation — 2026-12-11 17:21 +08:00

- Code changes: `3a2016a660288e8f6ef1a5b0a6af5f79f24208e0` and `6b6ed832321eaa10b985bf3ccefed6b77e2f7f23` add explicit successful teardown assertions to four cleanup diagnostic tests. The foreign-registry test closes the foreign token owner and then the observing context after removing its test-only alias.
- Documentation: [cleanup diagnostic test ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_DIAGNOSTIC_TEST_OWNERSHIP.md); status/plan updates are committed.
- Latest workflow run #23286 (`48753651892`) for the latest code commit failed before runner assignment on both Linux and Windows (`steps: null`, no logs). No Go test result is available.
- Plan checkbox count: 2619 complete / 4165 total (62.88%). This is the repository's registered-task completion ratio, not VBA compatibility.
- Next: continue the Static alias/cleanup-token audit for partial progress and callback reentrancy; then return to the Host Adapter ByRef rollback and native event lifecycle acceptance path.
- Do not report tests as passing until the latest code commit has actual runner steps and logs.

---

## Development continuation — 2026-12-11 17:21 +08:00

- Code changes: `3a2016a660288e8f6ef1a5b0a6af5f79f24208e0` and `6b6ed832321eaa10b985bf3ccefed6b77e2f7f23` add explicit successful teardown assertions to four cleanup diagnostic tests. The foreign-registry test closes the foreign token owner and then the observing context after removing its test-only alias.
- Documentation: see [cleanup diagnostic test ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_DIAGNOSTIC_TEST_OWNERSHIP.md); status/plan updated in `87534cdbef6a633f06cc84ebf43416f2057b0946` and `a301877f1bccd0b17cabeea48e2cc8f0bfd0192d`.
- Latest known pre-change run #23280 (`48753481272`) failed before runner assignment on both jobs (`steps: null`); no Go test result is available. Validate the new HEAD independently.
- Next: continue the Static alias/cleanup-token audit for partial progress and callback reentrancy; then return to the Host Adapter ByRef rollback and native event lifecycle acceptance path.
- Do not report tests as passing until the latest code commit has actual runner steps and logs.

---

## Development continuation — 2026-12-11 17:21 +08:00

- Code change: `3a2016a660288e8f6ef1a5b0a6af5f79f24208e0` adds successful Context.Close assertions to three cleanup diagnostic tests that previously left tracked/shared Environment state without an explicit teardown assertion.
- Documentation: `cfc7287012db5768ce9e8501bcf09a609ae33b15`; see [cleanup diagnostic test ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_DIAGNOSTIC_TEST_OWNERSHIP.md).
- The latest observed pre-change run #23273 (`48753119677`) failed before runner assignment on both jobs (`steps: null`); no Go test result is available. Validate the new HEAD independently.
- Next: continue the Static alias/cleanup-token audit for partial progress and callback reentrancy; then return to the Host Adapter ByRef rollback and native event lifecycle acceptance path.
- Do not report tests as passing until the latest code commit has actual runner steps and logs.

---

## Development continuation — 2026-12-11 17:20 +08:00

- Snapshot: `84ee62fb6cabafc4511f2162a622934029454d77`; latest handoff addendum: [continuation record](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTINUATION_1720.md).
- Latest Actions run #23273 (`48753119677`) failed before runner assignment on both Linux and Windows (`runner_id=0`, `steps=[]`). No source-level test result is available.
- Static cleanup review confirms the current alias-retention/retry and stable procedure-Static ordering coverage; latest code/test commits include `876d0ef8`, `9876ce88`, `a92d889a`, `ee9c3b13`, and `c551edbd`.
- Next batch: continue module/Context Static alias and cleanup-token audit; then close uncovered partial-progress/reentrant-cleanup cases. In parallel, keep Host Adapter scalar/array ByRef rollback and native event lifecycle conformance as the integration acceptance path.
- Do not mark any recent change validated until Linux and Windows runners actually execute the isolated formatting/test/race/vet/native/cross-compile stages.

---

## Static registration metadata retry audit — 2026-12-11

- Audited Context-owned `staticLocals` and `staticLocalSequence` production paths: registration assigns sequence; successful alias removal and successful close remove it; failed cleanup retains it for retry; final Context teardown resets the registry.
- Extended `TestResetAllModuleStaticLocalsRemovesAllAliasesAfterPartialProgress` to verify successful alias/sequence removal, failed alias/sequence retention, and complete cleanup after retry.
- Commit: `25342fcbc9a190f3ef0522350a5d278e4e3ee34b`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STATIC_SEQUENCE_RETRY.md`.
- CI has not yet demonstrated a test run; runner allocation must be checked independently.
- Next: audit module Static and cleanup diagnostics for deterministic ties while preserving dependency order.

---

## Stable procedure Static registration order — 2026-12-11

- Closed the remaining tie in procedure Static cleanup ordering: separate generated AST declarations can have identical metadata and still be distinct map keys.
- Added a monotonic Context registration sequence assigned when a procedure Static Environment is first created. The shared comparator now uses this sequence as its final key; no pointer-address ordering is used.
- Sequence metadata is removed with the corresponding Context Static registry entry and reset after successful Context close. Alias-removal paths also remove the matching sequence.
- Added comparator tests and an integration test for actual sequence assignment and final cleanup.
- Commits: `6f5afeec`, `df776dba`, `d881ef82`, `af89a6b8`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STATIC_REGISTRATION_SEQUENCE.md`.
- CI remains unverified: observed Actions jobs had runner ID 0 and no steps; do not interpret that as test execution.
- Next: audit all alias-removal paths and diagnostics ordering for orphaned sequence metadata or additional map-order nondeterminism.

---

## Procedure Static cleanup ordering — 2026-12-11

- Found that Context-level procedure Static environments were sorted only by procedure name and kind; equal keys left cleanup and diagnostics ordering dependent on map iteration.
- Added shared `procedureStaticLess`, using valid source-span offsets as a tie-breaker and applying the same ordering in Context.Close and CleanupDiagnostics.
- Added tests for source-position ordering and valid-versus-unknown spans.
- Commits: `e000a2fcb047d3701c948fee204ee0552ccf24dc`, `229a3f09c8f313e1a11d62a11ab044339feca672`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_PROCEDURE_STATIC_ORDER.md`.
- Validation pending; do not infer test results from Actions jobs that have no assigned runner.
- Next: determine whether identical synthetic declarations can enter this registry; if so, introduce stable declaration identity at registration rather than pointer-based sorting.

---

## Deterministic Context event subscription teardown — 2026-12-11

- Audited `EvaluationContext.closeEventSubscriptions`: the snapshot was safe, but direct map iteration made host unsubscribe order and aggregated diagnostics nondeterministic.
- Changed teardown to process subscription IDs in ascending registration order; callbacks remain outside the registry mutex and failed obligations remain retryable.
- Added `TestCloseEventSubscriptionsUsesRegistrationOrder` to assert order and successful registry drainage.
- Commits: `720aabc754f5486819d9f4a91ed10c6118ccd73e`, `4989201674bfe86541dea2b12d1082d38de9372f`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_DETERMINISTIC_CONTEXT_EVENT_TEARDOWN.md`.
- Validation pending; Actions runner assignment remains unavailable (runner ID 0, no steps).
- Next: inspect remaining Context.Close cleanup registries for nondeterministic callback ordering and confirm dependency-registry ordering remains authoritative.

---

## Concurrent WithEvents rollback publication coverage — 2026-12-11

- Added `TestConcurrentRollbackPublicationsAreAllRetriedByActiveDetach` to cover 24 simultaneous rollback failures publishing unsubscribe obligations after the active detach pass has taken its snapshot.
- The test blocks the first detach callback, starts 24 concurrent rollback publishers (each cleanup fails once), then releases the active pass and verifies every obligation is retried exactly once and the registry is empty.
- Commits: `a08f7737acc4ee6f5f43b1ff5abcccd65efc56bd`, `fa9e8e22f654fe8fa151a05a2ae7b8c18e5ea81d`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONCURRENT_EVENT_ROLLBACK_PUBLICATION.md`.
- Validation pending: Actions jobs have not been assigned runners (runner ID 0, no steps).
- Next: check runner status; run the targeted regression pair under `-race`; continue auditing Context.Close/Class_Terminate ownership handoffs.

---

## Follow-up: active detach stress-test expectation — 2026-12-11

- Updated `TestClassInstanceDisposeSynchronizesPendingWithEventsRegistryRead` to accept the retryable `ErrClassInstanceCleanupPending` (and callback-in-progress) result when disposal overlaps an active detach. Unexpected errors still fail the test.
- Commit: `0140e638fb606936dca85ba630b276933ede0d6e`.
- Addendum updated: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ACTIVE_WITHEVENTS_DETACH.md`.

---

## Active WithEvents detach disposal ordering — 2026-12-11

- Found that concurrent `detachWithEvents` returns after setting a retry flag while the active pass still owns a local unsubscribe snapshot. During that window, `withEventsUnsubs` can be empty even though adapter cleanup callbacks are still executing.
- Updated `finishDisposeUnderGuard` to check `withEventsDetachActive` under `withEventsMu` and defer Static/field environment teardown with `ErrClassInstanceCleanupPending` until the active pass exits.
- Added `TestClassInstanceDisposeWaitsForConcurrentWithEventsDetach`, using a channel-blocked unsubscribe callback to verify that fields remain alive until detach completes and that a later disposal retry succeeds.
- Commits: `317bd161ebf3bcf5e2a8cc85ac2df3ea90dbd35a`, `dc05ae2b29c8aa85783e12f73e759b39e3e4acf1`, `5f268103f9a55f2026290f76bf614f2e1db8749f`, `7b06b9f6cc45c539f9ba3d4b38df09b7e49e1482`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ACTIVE_WITHEVENTS_DETACH.md`.
- CI remains unverified: recent jobs report `runner_id=0`, empty runner name, and no steps/logs.
- Next: inspect the latest Actions job metadata; run the focused regression with `-race` when a runner is available; audit snapshot-based cleanup paths elsewhere.

---

## WithEvents registry lock correction — 2026-12-11

- Found `finishDisposeUnderGuard` reading `withEventsUnsubs` under `eventMu`, while registry transfer/publication in `detachWithEvents` is protected by `withEventsMu`.
- Updated the disposal snapshot to use `withEventsMu` and then separately use `eventMu` for callback/listener state, preserving the existing lock order.
- Added `TestClassInstanceDisposeSynchronizesPendingWithEventsRegistryRead`, stressing concurrent detach requests and disposal snapshots; it should be run under `-race`.
- Commits: `01a974055d85c6ef1d93b010543ab56538543a48`, `8bb0cdfcccd040c568dfae3486a255a45356de05`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_WITHEVENTS_REGISTRY_LOCK.md`.
- Validation remains pending because prior Actions jobs had no runner step records.
- Next: inspect latest workflow jobs; run focused `-race` tests when runner is available; audit all WithEvents registry access and lock order.

---

## Gate Class teardown on Context event detachment — 2026-12-11

- Added `TestContextCloseDefersClassTerminationUntilEventDetachRetry` in `internal/interpreter/context_event_callback_admission_test.go`.
- First unsubscribe panics; Context.Close must return `ErrHostCleanupPending` without running `Class_Terminate`, disposing the instance, or releasing its field Environment. Successful retry must detach first and terminate exactly once.
- Commits: `bb1aa4b4b2a52215dfb102bdff6e6fceda0bf5e5`, `bfa1a93235066a09e7d8fb1e5d8ef0feeaf5b086`, `848f441fad8d60168660d833c9b1c9d0f9c0fa62`. Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_DETACH_CLASS_TEARDOWN_ORDER.md`.
- Validation remains unverified because Actions jobs complete without step records / runner execution.
- Next: verify the new workflow run, then expand multi-source and class-owned WithEvents teardown ordering tests and run focused suites under `-race`.

---

## Late external event rejection after failed Context.Close detach — 2026-12-11

- Added `TestContextCloseBlocksLateEventsAfterUnsubscribeFailure` in `internal/interpreter/context_event_callback_admission_test.go`.
- Simulates a host unsubscribe panic that leaves the source callback attached. Confirms Close returns retryable `ErrHostCleanupPending`, late events are rejected by sealed external-operation admission with `ErrEvaluationContextClosed`, and the VBA callback body is never invoked both before and after the successful retry.
- Test commit: `ead34cd1db6feb83a63798a83f331db79a6744b9`; addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_LATE_EVENT_AFTER_CLOSE_FAILURE.md`.
- Validation remains unverified: Actions jobs have no step records; do not claim test pass.
- Next: integration test that failed event detachment blocks dependent class/environment teardown until retry succeeds; then focused `-race` event lifecycle tests and repair actionable CI runner execution.

---

## Joined Context.Close event cleanup diagnostics — 2026-12-11

- Added `TestContextCloseJoinsEveryFailedEventUnsubscribeDiagnostic` in `internal/interpreter/context_event_callback_admission_test.go`.
- The regression verifies that two failing unsubscribe callbacks are both attempted, both subscription IDs survive the joined `ErrHostCleanupPending` diagnostic, and both obligations complete on the next Close.
- Test commit: `4c5c7e7103fb16458256b1be5e8d74e4f944cd36`; addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_CLOSE_JOINED_EVENT_ERRORS.md`.
- Validation is unverified: recent Actions runs fail before runner assignment and provide no steps/logs. Do not claim the new test or suite passes.
- Next: run focused event subscription lifecycle tests under `-race`, then full gofmt/test/race/vet and Windows native validation when a runner executes actual steps.

---

## Multiple event unsubscribe failure fan-out — 2026-12-11

- Added `TestContextCloseRetriesOnlyFailedEventSubscriptions` and `TestContextCloseAttemptsEveryEventUnsubscribeWhenSeveralFail` in `internal/interpreter/context_event_callback_admission_test.go`. These verify successful subscriptions are not repeated during retry and that one failed unsubscribe does not prevent attempting other registered cleanup callbacks in the same Close pass.
- Test commits: `5c85d6e2796b48ec56ab045e30e9922243bb3962`, `f2e6c1c709bfdec829814a1f3e19ac531124e869`.
- Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_CLOSE_MULTI_EVENT_RETRY.md`; status updated.
- No Go test result is claimed until a runner-backed Actions job executes actual steps.
- Next: inspect and test joined cleanup error diagnostics for multiple failed subscriptions; execute the focused event lifecycle suite under `-race` when CI runners are available.

---

## Context.Close multi-subscription event retry — 2026-12-11

- Added `TestContextCloseRetriesOnlyFailedEventSubscriptions` to `internal/interpreter/context_event_callback_admission_test.go`. Two subscriptions are registered; one unsubscribe panics once and the other succeeds. The test asserts only the failed subscription is retried, successful cleanup is not repeated, and callback attachment is cleared after eventual success.
- Test commit: `5c85d6e2796b48ec56ab045e30e9922243bb3962`.
- Addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_CLOSE_MULTI_EVENT_RETRY.md`; development status updated.
- Do not report test pass until Actions confirms an assigned runner and actual test steps. Earlier CI failures have had `runner_id=0`, empty runner name, and no steps.
- Next: inspect aggregate cleanup error behavior for multiple simultaneous unsubscribe failures; run focused event lifecycle tests with `-race` when a runner is available.

---

## Context.Close / explicit event unsubscribe ordering — 2026-12-11

- Added `TestContextCloseRejectsWhileExplicitEventUnsubscribeIsActive` in `internal/interpreter/context_event_subscription_state_test.go`. It holds the host unsubscribe adapter in flight, verifies `Context.Close` rejects teardown with `ErrEvaluationContextCloseReentrant`, then verifies close succeeds after unsubscribe drains and does not repeat the host call.
- Test commit: `7c0d7d5418d702703c2197b3be92b0ee1494170e`.
- Status addendum: `DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_CLOSE_DURING_EVENT_UNSUBSCRIBE.md`; `DEVELOPMENT_STATUS.md` updated.
- Test execution is not yet confirmed. Inspect Actions jobs for a nonzero runner ID and actual steps before reporting any test result.
- Next: run the event callback admission and subscription state suites under `go test -race`; add a failure/retry ordering case for explicit unsubscribe racing Context.Close; then review Context.Close retry semantics when multiple subscriptions fail independently.

---

## Context event subscription close-state regressions — 2026-12-11

- Added `internal/interpreter/context_event_subscription_state_test.go` with concurrent-close and panic-retry state-machine tests. Commit `5206706fa910e2b9966a661d040fe88eb6dd5d1b`.
- Detail: [Context event subscription close-state regressions](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_EVENT_SUBSCRIPTION_CLOSE_STATE.md).
- The test-only change was not executed locally. Check Actions run #23205 (`48746842659`) and newer runs for actual runner assignment and logs; queued/created does not mean passing.
- Next: execute the focused Context event tests with `-race`, then expand end-to-end external event callback/unsubscribe/Context.Close ordering coverage. Do not change package-level test hooks to parallel tests without first making their injection per-instance.

---

## Follow-up: correct apartment teardown hook declarations — 2026-12-11

- Source review found trailing commas in the grouped STA and MTA `var` declarations for the injected before-task hooks. Removed them in commits `2045233775bcb0de0354d85339c0b257e00dc467` and `2c9061d8f569a614690fc60d20ee4e09a47f8e84`.
- Detail: [Apartment hook declaration correction](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_APARTMENT_HOOK_DECLARATION_FIX.md).
- Actions run #23201 (`48746161444`) again failed with runner_id=0, empty runner_name, and steps=[]. It did not execute the compiler or tests; syntax fix remains unverified by Go tooling.
- Next: get a real Windows runner and run gofmt, focused STA/MTA native tests, Linux tests/race/vet, and supported Windows cross-compiles. Keep package-level hook tests non-parallel.

---

## STA/MTA COM uninitialization panic parity — 2026-12-11

- Detail: [STA/MTA COM teardown panic audit](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_APARTMENT_COM_UNINITIALIZE_PANIC.md).

- Fixed STA `Close` to re-read `terminalErr` after worker termination, because deferred `CoUninitialize` may panic after the shutdown task has already returned nil.
- Audited MTA: its `Close` already reads `terminalErr` after `done`; added a test seam and parity regression so this behavior remains covered.
- Tests: `TestNativeAutomationSTACloseReportsCOMUninitializePanic`, `TestNativeAutomationMTACloseReportsCOMUninitializePanic`.
- Commits: STA fix `58d5ce09fc638271f34f6b80e2d64354f5b9ba2b`; STA test `49419a694e1dd6c01e9c335d39a2a2b810fab4c8`; MTA seam `c9b5bace809551d617b1534341f53c6c0dc321ba`; MTA test `c96b0c86ee11133b49a11424bf83bdbb08c0dba3`.
- Not executed. Inspect the latest Actions run for runner assignment and logs; do not infer test success from workflow creation.
- Next: audit the apartment worker panic boundary for any remaining teardown paths that can strand an accepted task or obscure a terminal error, then run Windows native tests plus Linux tests/race/vet and Windows cross-compilation.

---

## STA COM teardown panic propagation — 2026-12-11

- Found and fixed a terminal-error visibility gap: `Close` could return nil when the shutdown task succeeded but deferred `CoUninitialize` panicked during worker exit.
- Added `nativeSTAUninitializeCOMCall` as a Windows test seam; `Close` now reads `terminalErr` after the worker's done signal.
- Regression: `TestNativeAutomationSTACloseReportsCOMUninitializePanic`.
- Commits: `58d5ce09fc638271f34f6b80e2d64354f5b9ba2b`, `49419a694e1dd6c01e9c335d39a2a2b810fab4c8`.
- Not executed. Check Actions run #23188 (`48745510619`) for actionable runner assignment and logs. Do not mark Windows validation complete without a real execution.
- Next: inspect the matching MTA worker's teardown/error propagation for the same post-shutdown-task failure window; then add parity coverage and run Windows amd64 native tests, Linux tests/race/vet, and Windows amd64/arm64 cross-compilation.

---

## Native event ByRef integration — 2026-12-11

- Extended `TestNativeAutomationEventSourceSubscribeInvokeAndUnsubscribeLifecycle` with a native `VT_I4 | VT_BYREF` event argument and `inout Long` metadata.
- The callback validates the named argument/direction and writes 99 through its borrowed reference; the test checks caller storage before IDispatch::Invoke returns.
- Commit: `7e646c55f5b42738a29ebb3dad61f7f3e58450c1`. Not executed; no Windows pass is claimed.
- Next: exercise reentrant unsubscribe through public Subscribe while Invoke is in flight, then obtain an actionable Windows runner result.

---

## Successful native Automation event lifecycle — 2026-12-11

- Added `TestNativeAutomationEventSourceSubscribeInvokeAndUnsubscribeLifecycle` in `internal/runtime/automation_event_sources_windows_test.go`.
- Public Subscribe establishes a fake COM connection point and Advise cookie; the test calls the native sink's IDispatch::Invoke, verifies exactly one handler callback, then calls Unsubscribe twice and checks one Unadvise plus one release each for connection point, container, sink owner, and source IDispatch.
- Commits: `fc0b3866fdd14781f8167d6d183cb0228bd196db`, `22df2f41812c0e8c4c98135742b6e177124d6aad`.
- Not executed: latest Actions Run #23137 (`48739766946`) exposes no steps/logs for either job. Do not claim Windows compilation or test success.
- Next: get actual Windows runner execution; extend success path with ByRef write-back and reentrant unsubscribe while Invoke is in flight. Keep separate failure-path retry tests.

---

## Execution environment check — 2026-12-11

- Go is installed in the available container: `go1.23.2 linux/amd64`.
- The repository is not present in the container, and `git clone https://github.com/jilieryuyi/go-vba.git` failed because the container could not resolve `github.com`. Therefore no local gofmt/build/test/race/vet command was run.
- Latest Actions Run #23132 (`48739303184`) exposes no steps or logs for either Go 1.23 job. No CI execution result is established.
- Do not claim tests pass or fail until source is available locally or Actions supplies actual runner evidence.

---

## Receipt publication gate-close ambiguity retry — 2026-12-11

- Added `TestFileRecoveryLeaseReceiptPublicationCloseErrorRetriesWithoutDuplicateReceipt` in `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go`.
- Injects a one-shot gate close error after the fenced publisher callback has persisted an Applying receipt. Reload confirms the durable receipt is visible; retrying the same receipt succeeds without creating a second journal version.
- Test commit: `35ef984f3e0ab808070f74899bb7b86669da1f20`. Execution is unverified.
- The full fake-COM public Subscribe integration is already present as `TestNativeAutomationEventSourceSubscribeAdviseFailureRetainsAndRetriesFullCleanup` in `internal/runtime/automation_event_sources_windows_test.go`; it covers a live failed-Advise cookie, failed first Unadvise, retained owners, and successful full cleanup retry. The remaining gap is actual Windows execution and broader success-path coverage.
- Next: inspect and test the successful Subscribe -> event Invoke -> Unsubscribe path end-to-end, then run focused tests and the full Linux/Windows quality matrix when runners expose real steps/logs.

---

## Recovery Lease gate-close error propagation — 2026-12-11

- `Acquire` now returns a gate-close error and rolls back its owner marker; `ValidateActiveRecoveryLease` and `PublishReceiptWithActiveRecoveryLease` propagate gate-close failures using `errors.Join`.
- Regression: `TestRecoveryLeaseGateCloseErrorsPropagateFromValidationAndReceiptPublication` covers validation close failure and a close failure after the publication callback has already run.
- Commits: implementation `185e8f0d10a841b82251da7a7710fc2ec2d33726`; test `fdef4c02b9857a8a825e07267fc5d13e86cec583`; status addendum `2528aef8c70106de05fffa5670a6d8c19950219`.
- Important follow-up: a post-callback close error may be returned after the receipt is already durable. Audit the epoch-guarded receipt wrapper and caller reconciliation to prove retries cannot replay non-idempotent Host mutations.
- Platform audit correction: Windows already has NT handle-relative gate, marker, epoch, and temp-cleanup implementations; do not duplicate that migration. The remaining open question is whether the store/lease lifecycle should retain a native root-directory handle, with explicit Close and retry semantics.
- Latest Actions Run #23121 (`48738013564`): both Go 1.23 jobs failed before exposing runner assignment, steps, or logs; log retrieval returns `BlobNotFound`. No test execution or pass is evidenced.
- Next: audit receipt retry semantics, then continue the public `NativeAutomationEventSource.SubscribeAutomationEvent` fake-COM setup/rollback regression already tracked in `DEVELOPMENT_PLAN.md`. Keep CI runner provisioning separate from source defects.

---



## Failed Advise cleanup failure/retry regression — 2026-12-11

- Latest test commit `c9c6336e4774f68050d6eb8a44589508fa941eb8` strengthens both STA and MTA failed-Advise paths.
- The first Unadvise returns injected E_FAIL. The test requires cookie 91 and the connection-point-held sink reference to remain, and ConnectionPoint.Close to reject release while the active subscription exists. The second apartment-bound retry must succeed, with exactly two Unadvise calls.
- This specifically covers retryability after cleanup itself fails, not just the initial Advise HRESULT failure.
- No test pass is claimed until Windows CI produces actual job steps/logs. Next: full end-to-end `SubscribeAutomationEvent` setup/rollback path, including concurrent STA shutdown and retained cleanup owners.


## Apartment-bound failed Advise cleanup retry — 2026-12-11

- STA/MTA now expose `RetryAdviseCleanup(*NativeAutomationAdviseError)`; both route the retained subscription through the originating apartment.
- Shared Windows/amd64 regression uses this API and verifies the failed-Advise cookie is removed through the apartment wrapper before sink teardown.
- Commits: implementation `1eaeda3fc78de87b4fe92d35ddfdf4cc64a4616a`, test `7a542258d73c8d22a86acafcc8f4f62d482249c6`, index `ecb71167cfc9e6bffacd6b562c08747096700557`.
- Latest push run #22977 (`48723849059`) has two failed jobs with `steps=null` and no logs. No test execution is evidenced; no validation pass is claimed.
- Next: add end-to-end `SubscribeAutomationEvent` failure/retry coverage, race it against STA shutdown, then run the full Go 1.23 quality matrix when the runner returns actionable logs.
- Detail: [Advise cleanup addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_MTA_ADVISE_FAILURE_CLEANUP.md).
## STA test fixture reference-count correction — 2026-12-11

- Review found the real-STA regression test used nativeEventAcquireState for a non-owning state lookup. That helper increments COM refs and requires a matching release; changed the fixture to nativeEventState to avoid a leaked sink reference. Production Invoke still uses AcquireState/Release correctly.
- Correction commit: 0048570863433329ffd30db59393e6ee67a6fe09. Test execution still unverified.
- Detail: [fixture reference-count correction](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_FIXTURE_REFCOUNT_CORRECTION.md).

## Real STA ByRef cleanup retry — 2026-12-11

- Strengthened TestNativeAutomationEventInvokePartialByRefSafeArrayFailureQueuesOwningSTACleanup: creates two actual NativeAutomationSTA instances; runs Invoke on the owning STA; asserts every Release call runs on that STA; unrelated STA retry leaves cleanup queued; owning STA retry drains it.
- Test commit: da99b2b6902fda5f74d4b6d7c55662db1c3d087e. Fake SAFEARRAY/IDispatch seams remain; no real Office server is involved. CI execution unverified.
- Next: full real-STA event-source lifecycle Advise/Invoke/Unadvise/connection-point/sink teardown, including cleanup still pending at teardown; restore actionable Windows CI logs.

## Native Invoke ByRef partial SAFEARRAY cleanup queue — 2026-12-11

- Added TestNativeAutomationEventInvokePartialByRefSafeArrayFailureQueuesOwningSTACleanup through nativeEventInvoke (not just the snapshot helper).
- Fake SAFEARRAY returns VT_DISPATCH then unsupported VARTYPE; first two Release attempts fail. Test asserts E_FAIL, no handler entry, puArgErr, owning-STA queue tagging, wrong-STA isolation, and successful owning-STA retry.
- Commit: cf26e555e0a362323abaeb641bf43f4cc0a8fb07.
- Actions run #22782 (48707814927): both Go 1.23 jobs failed with steps=null and no job logs. No local Windows Go execution. No validation pass is established.
- Next: real NativeAutomationSTA/message pump integration, cleanup before event teardown, and CI runner diagnosis.

## ByRef partial SAFEARRAY decode cleanup — 2026-12-11

- Added a regression through copyNativeAutomationEventByRefArgument for VT_ARRAY|VT_VARIANT|VT_BYREF.
- The fake SAFEARRAY returns VT_DISPATCH at element 0 (acquiring an owned wrapper), then an unsupported VARTYPE at element 1. The first Release panics; callback recovery returns an error, and the ByRef reference must preserve the cleanup scope.
- Test verifies retained COM reference count, successful retry from reference.close, and idempotent close.
- Commit: c6e19f59d0bd5b894882cc0bced9cdfebb35c770.
- Run #22777 (48707301667): both Go 1.23 jobs failed with steps=null and no job logs. No test execution is evidenced; no local Windows Go runtime available.
- Next: native IDispatch::Invoke end-to-end path, including E_FAIL, owning-STA retry queue, and source teardown ordering.

## ByRef snapshot conversion failure lease retention — 2026-12-11

- Fixed copyNativeAutomationEventByRefArgument to return the reference alongside a snapshot conversion error. This prevents partial SAFEARRAY/interface resource leases from being lost before nativeEventInvokeCore's deferred cleanup.
- Added TestNativeAutomationEventByRefSnapshotFailureReturnsLeaseForFinalCleanup for a NULL SAFEARRAY conversion failure.
- Commits: 52ae3dda08766d9da5ac10d9e98a4d0458674ed6 (implementation), 46674ef5efffd9e4a7ed8992c85823eb869c1f95 (test).
- Validation remains pending: no workflow run is visible for the regression commit and no local Windows Go execution is available.
- Next: partial SAFEARRAY fixture with acquired interface + failing element + injected Release failure; verify owning-STA retry before teardown.

## Event ByRef CI evidence follow-up — 2026-12-11

- Fixed the cleanup-error retry call to pass the owning STA explicitly: `5291053b9c9b65ed416359838273118e9d1a7f56`.
- Latest Actions run #22767 (`48706406923`) failed both Go 1.23 jobs with `steps: null` and no logs; no Go execution is evidenced.
- Event ByRef cleanup implementation and regression remain unverified until a runner executes the jobs.

## Event ByRef resource cleanup retry — 2026-12-11

- Native Invoke now retains ByRef snapshot resource scopes when cleanup fails; Invoke returns E_FAIL instead of losing the resource owners.
- Retained entries are bound to the source's owning STA. Wrong-STA retry leaves them queued. Normal event unsubscribe and cleanup-error retry drain pending scopes before point/sink teardown.
- Added regression for injected first Release failure, wrong-STA rejection, and successful retry on the owning STA.
- Commits: 96ff5f2d2b35ed6d7d157f4e83a28460e5933c3c, 143a89c8688bcc7a6d63581ab47f5c1b1a2eb703, 5f9a43176d617c6e86e31f3e3110edce92b12d4e, 8c18ea0fd397d23bc52ff92e562334ead0b73f15, fd3ca59ef2908f9343a35d675eaea044218804b5, 543e2c08788154643d1e905cbef7508a1f90a49f; tests 41cf95fedc0e516a08334b6199483feaa2153500, 32ba916ca0d76809aacbc07be029821735cf71c8, 8a89b68533cee5e82945c5f270b5bb3ef0305882.
- Validation remains unverified. Run #22757 (48705831667) failed before exposing any steps/logs; subsequent commits have no visible run. No local Go execution is available.
- Next: add end-to-end native Invoke coverage for ByRef interface/SAFEARRAY cleanup failure, then restore CI runner evidence and run the full quality matrix.

## ConnectionPoint Unadvise during in-flight Invoke — 2026-12-11

- Added a Windows/amd64 integration regression for Advise-retained sink ownership, blocked native Invoke, successful Unadvise, owner Close, and final temporary-reference release.
- The test proves that Unadvise and owner Close do not unregister/free sink state while an Invoke callback still owns its temporary reference.
- Commits: `ed39e7e075c8656822a7e18f99f1a3281e60b961` (test), `1efa56c1cff452d4a911143f0db24bb5edbdbe11` (cleanup hardening); detail: [ConnectionPoint Unadvise addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONNECTION_POINT_UNADVISE_INVOKE.md).
- Run #22746 (`48705270983`) failed both Go 1.23 jobs with `steps: null` and no logs; no source-level result or validation pass is evidenced. No local Go execution is available.
- Next: execute this Windows native regression and full format/test/race/vet/Windows matrix when Actions runner assignment recovers; then implement ByRef resource cleanup failure integration coverage.

## Event Sink handler-error lifetime — 2026-12-11

- Added a handler-error counterpart to the in-flight panic regression: close owner sink while Invoke is blocked, return an error, assert E_FAIL/EXCEPINFO and final temporary-reference release.
- Both blocked-handler tests use deferred `sync.Once` gate release to avoid leaking callback goroutines on failures/timeouts.
- Commits: `b81a83ea2b1e614f9711914bb0c8540aa4f93db7`, `a8dbbe76463ffec987a495a75d496063291c2df2`, `525b2e4d453b664c792461438f66d4e7f4d44e28`; details: [handler-error addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_HANDLER_ERROR.md).
- Run #22740 failed both jobs with empty steps and no downloadable logs (BlobNotFound). Do not claim test execution.
- Next: ConnectionPoint Unadvise vs in-flight Invoke integration; ByRef cleanup failure integration; diagnose Actions infrastructure; then resume language compatibility.

## Event Sink in-flight panic lifetime — 2026-12-11

- Added `TestNativeAutomationEventSinkInvokePanicReleasesTemporaryReferenceAfterClose`. It blocks a native Invoke handler, closes the owner sink, asserts one temporary Invoke ref remains, then panics and verifies E_FAIL/EXCEPINFO plus final registry removal.
- Test commit: `158b50e32fae9780fe17c41e5d4267b7d068b637`; detail: [lifecycle addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_INFLIGHT_PANIC.md).
- Not run locally; CI execution evidence is still unavailable. Do not report as passing.
- Next: full connection-point Unadvise/in-flight Invoke/owner Close integration test; then handler-error and ByRef cleanup-failure variants; restore CI logs; continue broader VBA language compatibility.

## COM event callback STA affinity — 2026-12-11

- NativeAutomationEventSource now routes sink callbacks through `dispatchNativeAutomationEventOnApartment`, which executes argument mapping and handler logic on the owning NativeAutomationSTA using synchronous/reentrant-safe `Do`.
- This preserves the native Invoke stack and ByRef resource lifetime until callback/write-back completion. Calls already on the STA execute inline; calls from other threads are synchronously marshalled; closed STA rejects the callback.
- Implementation commit: `993c34e6a0ee930553fd9448f5a2b61e55bbb5b6`; tests: `8502f1fb0714ee20a2567480dcd23a16022ab4d8`; detail: [STA affinity addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_COM_EVENT_STA_AFFINITY.md).
- Validation run `48703924792` (#22726) failed both jobs with empty step lists; no Go command execution is evidenced. Do not claim tests passed.
- Next: audit Unadvise vs in-flight Invoke and sink-state lifetime, add deterministic race/error/panic regressions, then restore actionable CI and run the full Go/Windows quality matrix.

## Event ownership edge-case coverage — 2026-12-11

- Added UDT-field nested object ownership coverage and a panic + failed-Release regression proving the failed callback-scoped Variant remains queued for Context.Close retry.
- Test commit: `3aabb468cd0a377dc260593cebc560f64a491396`.
- Latest workflow run `48703367255` (#22719) failed both jobs with empty step lists; no Go command execution is evidenced. Keep all validation unverified.
- Next: run focused tests and the full quality matrix as soon as a working runner/local Go environment is available; then audit AutomationEventSource DispatchReference borrows and apartment-bound lifetime.

## External Event object-argument ownership — 2026-12-11

- Implemented owner-aware cloning in `EvaluationContext.SubscribeEvent`: object-valued event arguments, including nested array/UDT leaves, are retained against `c.Variables`' Environment owner token rather than copied as borrowed `Variant.Clone()` values.
- Callback-scoped graphs are released in reverse order after the handler; failed releases are queued as tracked temporary Variant cleanup for Context.Close retry. Partial clone rollback is handed to the existing pending-clone queue.
- Implementation commit: `d5601103ddedf26591eb09c1bdb62a35cc221f31`; regression tests: `1ac901b06dcc710eed51aa32060379c0c3a4167c`; detail: [ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_OBJECT_ARGUMENT_OWNERSHIP.md).
- Tests cover direct object ownership, nested array ownership, and failed Release retry during Context.Close.
- Validation remains pending: run `48703038016` (#22713) had empty step lists and job-log downloads returned BlobNotFound. No local Go commands ran; no pass is claimed.
- Next: restore actionable CI execution evidence; then audit AutomationEventSource metadata-rich DispatchReference callback-scoped borrows, and add panic-path plus nested UDT object-argument/release-failure regressions.

## CI runner evidence update — 2026-12-11, run 22704

- Latest observed commit: `dba43edf6101c3f338843ed62097e51dfe8a430d`.
- Actions run `48702143752` (#22704) completed with both Go 1.23 jobs failed; the available Jobs API response returned `steps: null` and no job log URLs.
- This is insufficient to determine whether any Go command executed. Do not label it a source-code failure and do not claim tests passed.
- Evidence: [CI runner evidence addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_RUNNER_EVIDENCE_22704.md).
- Next: restore actionable runner/log output; then run focused lifecycle/event tests and the complete formatting/test/race/vet/Windows matrix. In parallel, continue the next Host event object-argument ownership audit, preserving the existing rule that unexecuted tests remain unverified.

## External event argument isolation

Date: 2026-12-11

- Added `TestContextSubscribeEventDefensivelyClonesNestedArrayArguments` to `internal/interpreter/context_event_callback_admission_test.go`.
- The host EventSource callback mutates a nested Variant array in its received argument list; the test verifies the original source-owned array remains unchanged. This exercises the public SubscribeEvent defensive-copy boundary and the existing deep Variant array Clone.
- Commits: `caa0d5b74e49ec66470042513e6a710c3b3f3f59` (test), `b538e8d8f9ff46897f56f5855d66321391626c6a` (addendum), `3c3bac5a1aa2691d23b34fd0ca4e2a7b7b00b829` (plan), `f68bd06d06383adc89901487898edf4342362437` (status).
- Boundary: object-valued event arguments are copied as Variant wrappers but may still refer to the same underlying object; independent host object lease/ownership semantics are not covered by this regression and remain an explicit audit item.
- Validation: no local Go execution; latest Actions jobs still fail before runner assignment. No gofmt, compile, test, race, vet, or Windows pass is claimed.
- Next: inspect object-valued Automation event argument ownership and dispatch-reference lease lifetimes; then continue Host adapter callback admission audit.

## CI runner assignment confirmation

Date: 2026-12-11

- Inspected raw Jobs API response for run `48701221731` (#22690), triggered by test commit `5bf5831d83774da9e210b5014077c2728c026029`.
- Both jobs completed failure roughly two seconds after start with `runner_id: 0`, empty `runner_name`, and empty `steps`:
  - `Test (Go 1.23)`, label `ubuntu-latest`.
  - `Windows native Automation (Go 1.23)`, label `windows-latest`.
- Both job log downloads return `BlobNotFound` (404). Neither job was assigned a runner, so the workflow did not reach checkout, setup-go, gofmt, tests, race, vet, cross-compilation, or artifact upload. The workflow YAML already contains those checks and an always-upload diagnostics step; changing Go source cannot fix this observed pre-runner failure.
- Latest event regression and documents: test `5bf5831d83774da9e210b5014077c2728c026029`; addendum correction `0238d6dbedf38eb0078e7f5f49471ed2c7e6d75a`; status correction `94893f4f7cdb523a551465feab078e940cc72af4`.
- Next: continue substantive runtime/semantic work while separately restoring runner allocation. Do not claim test results until a job is actually assigned a runner and reports step outcomes.

## External event callback Close contention

Date: 2026-12-11

- Added `TestContextCloseRejectsConcurrentContendersDuringExternalEventCallback` in `internal/interpreter/context_event_callback_admission_test.go`.
- The test blocks an admitted external event handler, starts 32 concurrent Context.Close calls, requires all to return `ErrEvaluationContextCloseReentrant`, verifies rejected calls do not alter lifecycle state, then releases the callback and confirms Close succeeds.
- Commits: `5bf5831d83774da9e210b5014077c2728c026029` (test), `c2910fb62eefd733e477702248dc5f2f10174e31` (addendum), `610ae9e9bc7898e791984eca7c33ca959c35583f` (status), `1986b0cda5195342ebda2661bf2d187e6fdc335a` (plan).
- Validation: run `48701221731` (#22690) failed both jobs with null steps; job logs return 404 BlobNotFound. No local Go test was run and no pass is claimed.
- Next: continue audit of direct Host adapter callback admission and event argument ownership; then obtain actionable runner logs and run focused/full/race/vet/Windows validation.

## CI runner diagnostics follow-up

Date: 2026-12-11

- Inspected raw workflow-run and job REST responses for runs `48613945303` and `48613954684`.
- Both Linux and Windows jobs completed as failures within roughly 2 seconds of start, with `runner_id: 0`, empty `steps`, and no assigned runner name. Check-run output contains no title, summary, or text. The GitHub wrapper cannot retrieve the annotations endpoint or job log blobs.
- This is consistent with a failure before any workflow step executes (for example, runner provisioning/dispatch), not evidence of a Go compile or test failure. Do not attribute these failures to the code without runner logs.
- Latest observed run `48613954684` also failed in this pre-step state; no successful test run is available.

## Windows handle-based Recovery Gate opener

Date: 2026-12-11

- Replaced the Windows portable pathname opener with `host_argument_transaction_mutation_batch_recovery_gate_open_windows.go`.
- The native opener uses `CreateFileW` with `FILE_FLAG_OPEN_REPARSE_POINT`, then inspects the opened handle with `GetFileInformationByHandle` and `GetFileType`. It rejects reparse points, directories, and non-disk handles.
- Crucially, its share mode permits read/write sharing but deliberately omits `FILE_SHARE_DELETE`. While a gate handle is open, Windows therefore refuses rename/delete replacement of that gate entry. This closes the pathname-unlink/recreate lock-splitting window for the opened gate file, subject to the trusted-parent-directory boundary.
- The portable opener build tag now excludes Windows.
- Added `TestWindowsRecoveryGateHandlePreventsRenameUntilClose`, in addition to the existing LockFileEx and reparse-point tests.
- Commits: `9f90aa277660b31dd1db8bf5d934e47610c84ffe`, `c4fbbf3ef35c1bfa76ce7160df047348f1bad1a1`, `49d16ea8ce25b4dd26b23dc3a8fcf4d2f88cf7d7`, `c7e0e1fa1453d22b793e24446238589bc77464b8`.
- Validation: latest workflow run `48613863453` is queued at handoff time. Previous immediate runs still report failure with no job steps, logs, or artifacts exposed by the GitHub API wrapper; no test pass is claimed.
- Remaining boundary: this protects the gate file entry from rename/delete while its handle is open. It does not make an attacker-controlled parent directory safe; the lease store root and its ancestors must remain protected from untrusted replacement.

## Windows Recovery Gate regression coverage

Date: 2026-12-11

- Added Windows-only `TestWindowsRecoveryGateLockFileExAcquisitionAndRelease`, which exercises the native `LockFileEx` path and confirms a second handle can acquire the gate after the first handle is closed. Cross-process contention remains covered by the existing subprocess test; the Windows-only test deliberately avoids assuming same-process overlapping-lock semantics.
- Added Windows-only `TestWindowsRecoveryGateOpenRejectsReparsePoint`, which creates a file symlink where permitted, verifies Acquire rejects it, and confirms the target bytes and reparse entry remain unchanged. It skips only when Windows symlink creation is unavailable.
- Windows test commits: `20be6adfb80eb753fe1a9496710d0d3fa3e3700e`, `0e9f2c11b4309b90dbb59e272a6e2bd279df205b`, `f14f9fbd5c9bfb14f99f92fa72eb74c08991d3e8`.
- CI validation pending. The previous run's job-log download endpoint returned 404 and no diagnostic artifacts were listed, so the root cause of the prior failures remains unknown.
- Note: Windows continues to use the portable `Lstat` / `OpenFile` / `SameFile` opener. The post-lock identity check narrows replacement races but does not eliminate a hostile path swap immediately after validation; the store directory must remain trusted.

## Recovery Gate opened-file identity validation

Date: 2026-12-11

- Added a post-lock identity check: the opened descriptor must still refer to a regular file and `os.Lstat(gatePath)` must identify the same file via `os.SameFile`.
- If the gate path was replaced between open and successful OS lock acquisition, acquisition now closes the descriptor, releases the in-process semaphore, and fails closed instead of entering the critical section on a detached file object.
- Added `TestRecoveryGateIdentityRejectsPathReplacement` and `TestRecoveryGateIdentityAcceptsUnchangedPath`.
- Production commit: 01150d1bc0e6692a16e248b89b720279e1ffe0cf.
- Test commit: 29582a9de78ff2f705a2b7de1c4ebff9b28548fe.
- Limitation: this is a post-acquisition pathname identity check, not a complete defense against a hostile writer replacing the path immediately after validation. The backing directory must be protected from untrusted writers; a future directory-handle-relative design is needed to close the remaining TOCTOU window.
- CI validation pending; no test success is claimed.

# Recovery Gate symlink rejection regression

Date: 2026-12-11

- Audited the Unix gate opener: it uses O_NOFOLLOW, O_CLOEXEC, O_NONBLOCK and Fstat, and accepts only regular files before flock. This prevents a gate pathname symlink from redirecting the process lock to an unrelated target.
- Added Unix-only TestRecoveryLeaseGateRejectsSymlinkWithoutTouchingTarget. It places a symlink at the per-operation gate path, verifies Acquire fails closed, and confirms the external target bytes and symlink entry remain unchanged.
- Regression test commit: e33b4198e225da8d608e4b8b84f9dd865cd8908f.
- This test covers a symlink present before open. It does not eliminate concurrent directory replacement or gate inode unlink/recreate races; those require stronger directory-handle-relative operations and a persistent gate identity protocol.
- CI validation pending; do not infer test success.
- Next: inspect the Windows gate opener's reparse-point behavior and add equivalent Windows coverage; then model gate-file deletion/recreation across two processes.

# Recovery Lease lifecycle root guard

Date: 2026-12-11

- Added validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot and applied it before Acquire, CurrentFencingEpoch, ValidateActiveRecoveryLease, verified stale-lease cleanup, and lease Release enter the per-operation gate or inspect ownership state.
- Missing/non-directory backing roots are now storage failures across the lease lifecycle, rather than being collapsed into stale-owner or absent-marker classifications. Release does not mark the lease object released when the backing root is unavailable.
- Added TestRecoveryLeaseLifecycleRejectsUnavailableBackingRoot with subtests for Acquire after removal, active-lease validation after removal, Release after root replacement, and verified stale cleanup after root replacement. Replacement sentinels must remain unchanged.
- Production commit: 2dc539aad474c6a7959df72724ff4ccaee518045; lifecycle test commit: c87f5e60ee3bbd7a711921d19e8a32f29662ff1f.
- Validation pending; CI status must be checked and no test pass inferred from commits.
- Next: investigate gate-file identity and cross-process locking under root replacement. A root check is a fail-fast guard, not a substitute for descriptor-relative filesystem operations against hostile concurrent path swaps.

# Manifest and Recovery Lease backing-directory validation

Date: 2026-12-11

- Mutation Batch Manifest Store now validates its configured root with os.Stat before deriving a manifest path. Load no longer maps a removed backing directory to ErrHostArgumentTransactionMutationBatchManifestNotFound; Save also refuses a removed or non-directory root without recreating it.
- Recovery Lease CurrentFencingEpoch now validates that the configured root exists and remains a directory before reading the epoch counter. A missing epoch file within a valid directory still means epoch zero; a missing or replaced root is an explicit storage failure.
- Added manifest regressions for backing-directory removal and replacement by a regular file; both Load and Save must fail explicitly and must not recreate/overwrite the replacement.
- Added Recovery Lease regressions proving CurrentFencingEpoch distinguishes a missing root from an absent epoch counter and rejects a regular-file replacement.
- Manifest production commit: d556ddb824dc9812798f19fd1c2dbc05823ace1e; Recovery Lease production commit: eb54b82da35e1c9b1a9d89c4c49cf06cd0a8a271.
- Manifest tests: 21f9fcae48ffac928bf878b148e72ac9163bfb77; Recovery Lease tests: 068043798ded9812bf846924919d82ad80fc7ceb.
- Validation remains pending; no compile or test pass is claimed.
- Next: audit lease marker operations and recovery cleanup for root replacement races, then unify root validation without weakening per-operation gate/fencing semantics.

# Commit Evidence missing-directory classification fix

Date: 2026-12-11

- Fixed FileHostArgumentTransactionCommitEvidenceStore.path to stat the configured backing path before deriving an evidence filename. A removed directory now returns a wrapped filesystem error; a non-directory path returns an explicit structural error.
- This prevents Load from translating an unavailable store directory's os.ErrNotExist into ErrHostArgumentTransactionCommitEvidenceNotFound.
- Added TestFileCommitEvidenceStoreReportsRemovedBackingDirectory. The existing replacement-by-file regression now exercises the same production guard.
- Production commit: f4d58252e23dc22e06cf06253b64fe6061350aff.
- Test commit: 8bc0983b8cb13fabeeab1cb7174c86801286907f.
- Validation remains pending; do not infer test success from source changes.
- Next: inspect Recovery Lease and Mutation Manifest store files and apply this distinction consistently without auto-recreating a store after open.

# Commit evidence backing path replacement after open

Date: 2026-12-11

- Added TestFileCommitEvidenceStoreRejectsBackingPathReplacedByFile.
- The test opens the immutable Commit Evidence store, removes its backing directory, replaces that path with a regular file, and checks that both Load and Save return explicit filesystem failures rather than a not-found result.
- It also verifies that the replacement file is not recreated or overwritten.
- Test commit: 3355cf52308398d667098074e17b22010ddeb279.
- Validation is pending; no compile or test pass is claimed.
- Next: apply the same test to the Recovery Lease store and locate the Manifest store's exact source/test paths before changing it.

# Receipt backing path replacement after open

Date: 2026-12-11

- Added TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile.
- The regression opens a receipt store, removes its directory, replaces the path with a regular file, and verifies Load and Save fail explicitly rather than treating the journal as absent or silently recreating storage.
- The test also verifies the replacement file remains in place after both operations.
- Test commit: 32c100bf4bed953355a2342f29e4d8a58d687a62.
- Validation is pending; the preceding Actions job logs endpoint returned BlobNotFound, so no test outcome is inferred from that run.
- Next: apply the same externally replaced backing-path test to the recovery lease, immutable manifest, and commit-evidence stores; inspect each store's scanner for empty-glob ambiguity.

# Receipt directory removal after open

Date: 2026-12-11

- Fixed FileHostArgumentTransactionMutationReceiptStore.versions so it validates that the configured root still exists and is a directory before globbing journal frames.
- Previously, filepath.Glob on a removed directory returned an empty result, causing Load to misreport a missing receipt instead of exposing the lost backing directory. Save also lacked an early, consistent directory-state error.
- Added TestFileMutationReceiptStoreReportsRemovedDirectory covering both Load and Save after external removal; both must preserve errors.Is(err, os.ErrNotExist).
- Commits: implementation c96a493f6090ceab3a6a567cd9d0950ca16239e7; regression bfae8e253303595c40051bb374ba6321111f4893.
- Validation remains pending; no formatting, compile, test, race, vet, or platform pass is claimed.
- Next: add platform-specific directory-sync capability assertions and decide whether the diagnostics snapshot should distinguish configured/open state from durability capability without introducing filesystem I/O.

# Immutable store durability capabilities

Date: 2026-12-11

- Added durability capability APIs for the immutable mutation Manifest and Host Commit Evidence stores.
- Added `InspectHostArgumentTransactionDurabilityWithStores`, extending diagnostics across Receipt Journal, Recovery Lease, optional WAL, Manifest, and Commit Evidence.
- Unified the directory-sync support predicate for receipt-backed immutable stores.
- Commits: methods `f561106e57598c92a78d3fbaa10a79ebaf588d91`, `4d611ea7f7611347e7434f3e0151ebab6f004046`; shared predicate `178a2b5c449cddaa84bdb7666415f2cec7aeb4cf`; diagnostics `1637f531e3b159e0087cb34abe73f068033af91b`; tests `ce59f4decf7e04da9986e72c2c8801fd02cb0749`.
- Devlog: `docs/DEVLOG_2026-12-11_IMMUTABLE_STORE_DURABILITY.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_IMMUTABLE_STORE_DURABILITY.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_IMMUTABLE_STORE_DURABILITY.md`.
- Validation remains pending; no compile/test/race/vet/platform success is claimed.
- Next: separate configured, open/closed, and capability state; review external directory removal and add platform-specific assertions.

# WAL durability diagnostics

Date: 2026-12-11

- Added `HostArgumentTransactionRegistryWALDurability` and `HostArgumentTransactionRegistryWAL.DurabilityCapabilities()`.
- Extended the combined durability snapshot with optional WAL registry reporting; existing two-argument calls remain compatible.
- WAL dimensions: append-only journal, file-content sync, checkpoint directory-entry sync. The last dimension applies to checkpoint namespace changes, not ordinary appends.
- Commits: API `a89aff0953572525ae792e6aa5c69cd8bebd5995`; snapshot `bf6ea5539d6537a452c82ba5da450b989915433e`; tests `e33ff9ad4e75a4936da79f0d4969a46fcc2f6f04`.
- Devlog: `docs/DEVLOG_2026-12-11_WAL_DURABILITY_DIAGNOSTICS.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_WAL_DURABILITY_DIAGNOSTICS.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_WAL_DURABILITY_DIAGNOSTICS.md`.
- Validation remains pending; no formatting, compilation, test, race, vet, or platform pass is claimed.
- Next: audit closed-handle semantics and add explicit Unix versus !unix capability tests.

# Combined transaction durability diagnostics

Date: 2026-12-11

- Added `HostArgumentTransactionDurabilityCapabilities` and `InspectHostArgumentTransactionDurability(receiptStore, leaseStore)`.
- The read-only snapshot reports receipt-journal and recovery-lease configuration independently and embeds each store's structured durability capabilities.
- It performs no filesystem I/O; nil/unopened stores are marked unconfigured.
- Commits: implementation `89d0ebf041701d85c3792a4daf2cd2e8a31f4b76`; tests `9ee1a32b650b3ca271d478571542016f3640e0f8`.
- Devlog: `docs/DEVLOG_2026-12-11_COMBINED_DURABILITY_DIAGNOSTICS.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_COMBINED_DURABILITY_DIAGNOSTICS.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_COMBINED_DURABILITY_DIAGNOSTICS.md`.
- Validation remains pending; no compile/test/race/vet/platform pass is claimed.
- Next: integrate this snapshot into an existing Host Adapter diagnostics path without adding I/O or changing transaction semantics.

# Recovery lease durability capabilities

Date: 2026-12-11

- Added `HostArgumentTransactionMutationBatchRecoveryLeaseDurability` and `FileHostArgumentTransactionMutationBatchRecoveryLeaseStore.DurabilityCapabilities()`.
- Reports atomic no-replace publication, file-content sync (lease marker and epoch data), and directory-entry sync independently.
- Nil/unopened stores report zero capabilities; directory-entry support follows the existing platform-aware lease directory-sync helper.
- Receipt Journal and Recovery Lease now expose matching durability dimensions.
- Commits: API `ccb5345c18394c2bf237886c753ada587936c712`; tests `abaecdeff2cd88036d811d82a405febde08cc176`.
- Devlog: `docs/DEVLOG_2026-12-11_RECOVERY_LEASE_DURABILITY_CAPABILITIES.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_RECOVERY_LEASE_DURABILITY_CAPABILITIES.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_RECOVERY_LEASE_DURABILITY_CAPABILITIES.md`.
- Validation remains pending. Capability flags describe implementation behavior, not end-to-end filesystem or hardware guarantees.
- Next: provide a shared adapter-facing diagnostic snapshot for receipt and lease stores, then continue Windows directory durability investigation.

# Structured receipt durability capabilities

Date: 2026-12-11

- Added `HostArgumentTransactionMutationReceiptDurability` and `FileHostArgumentTransactionMutationReceiptStore.DurabilityCapabilities()`.
- Reports separate implementation capabilities: atomic no-replace publication, staged file-content sync, and directory-entry sync. Nil/uninitialized stores report zero capabilities.
- Added tests for populated and nil stores.
- Commits: API `dbbf6f815dd3ac6337bd3885381103ca6a6774d1`; tests `9f3ad7b165a213bdb55f39ee400b958d4223d30d`.
- Devlog: `docs/DEVLOG_2026-12-11_RECEIPT_DURABILITY_CAPABILITIES.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_RECEIPT_DURABILITY_CAPABILITIES.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_RECEIPT_DURABILITY_CAPABILITIES.md`.
- Validation remains pending. These fields report implementation capabilities, not guarantees about storage hardware or power-loss behavior.
- Next: expose the capability snapshot at the adapter diagnostics boundary, align recovery-lease reporting, and investigate native Windows directory flush while keeping the current Windows capability false until verified.

# Receipt journal directory-sync capability

Date: 2026-12-11

- Added `FileHostArgumentTransactionMutationReceiptStore.DirectorySyncSupported()`.
- It reports whether the current build attempts directory fsync: false for nil/Windows, true for non-Windows. This is not a filesystem-level guarantee; runtime sync errors still propagate.
- Added platform-aware capability test.
- Commits: implementation `f891e6097c48f6507ac9d809ae0893a705ee5aa8`; test `b7c2dea5fabd93bbd520f6c4d39c88491a920883`.
- Devlog: `docs/DEVLOG_2026-12-11_RECEIPT_DIRECTORY_SYNC_CAPABILITY.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_RECEIPT_DIRECTORY_SYNC_CAPABILITY.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_RECEIPT_DIRECTORY_SYNC_CAPABILITY.md`.
- Validation is pending.
- Next: decide on native Windows directory durability or preserve the weaker guarantee, then expose a stable durability mode distinguishing atomic visibility, file-content sync, and directory-entry sync.

# Receipt sync failure, reopen, and idempotent retry

Date: 2026-12-11

- Added `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`.
- The test injects a directory-sync failure after the Applied receipt frame is published, opens a fresh receipt-store handle, verifies the terminal receipt, retries the same fenced Save through that handle under the still-active lease, and asserts exactly two journal versions (Applying and Applied).
- Code commit: `4b33112e84695a9fc057fd0b6f43365fd92567af`.
- Devlog: `docs/DEVLOG_2026-12-11_RECEIPT_SYNC_FAILURE_REOPEN_RETRY.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_RECEIPT_SYNC_FAILURE_REOPEN_RETRY.md`.
- Dedicated handoff: `docs/SESSION_HANDOFF_2026-12-11_RECEIPT_SYNC_FAILURE_REOPEN_RETRY.md`.
- Validation remains pending; no gofmt, compile, test, race, vet, or platform success is claimed.
- Next: expose receipt-journal directory-sync capability and clarify atomic visibility versus power-loss durability, especially on Windows where the current receipt directory sync helper is a no-op.

# Fenced receipt journal reopen integration

Date: 2026-12-11

- Added `TestFileRecoveryLeaseFencedReceiptJournalSurvivesReopen` to `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go`.
- The test combines the concrete file-backed recovery lease store, the epoch-guarded receipt adapter, and the append-only file receipt journal. It persists Applying → Applied, reopens a fresh journal handle, and verifies the terminal receipt and fencing epoch.
- Code commit: `b1289ccae2f965faa0479b8c3872475a1b1d9cc0`.
- Devlog: `docs/DEVLOG_2026-12-11_FENCED_RECEIPT_JOURNAL_REOPEN.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_FENCED_RECEIPT_JOURNAL_REOPEN.md`.
- Validation is pending. No compile, test, race, vet, or platform pass is claimed.
- Next: inject a receipt-journal directory-sync failure after successful no-replace publication; reopen and validate the frame; retry the same fenced Save; assert no duplicate version is appended and directory durability is retried.

# Mutation receipt epoch guard coverage

Date: 2026-12-10

- Added `host_argument_transaction_mutation_receipt_epoch_guard_test.go` covering stale high-water rejection, inactive lease rejection, and successful publication at the active epoch. Each rejection asserts the underlying receipt store is not called.
- Code commit: `d6af5e09954cf3fe1a1aeb76706fe24dd1fc74c5`.
- Detailed record: `docs/DEVLOG_2026-12-10_MUTATION_RECEIPT_EPOCH_GUARD_TESTS.md`.
- Validation is pending; do not claim the tests passed until a runner executes them.
- Next: add crash/reopen coverage around receipt journal publication and reconcile receipt epoch with WAL operation epoch. Host-side fencing must remain atomic with the actual Host mutation.

# Registry cross-process mutation fence

Date: 2026-12-10

- Added public API process-level regression `TestWALRegistryRejectsCompetingProcessBeforeItCanMutateLedger`; a competing process must be rejected at registry open with `ErrHostArgumentTransactionWALWriterOwned`, and the owning process verifies its Prepared ledger entry remains unchanged.
- Code commit: `a973947cb335e8480248dc01de501cbf307fe8b5`.
- Detailed record: `docs/DEVLOG_2026-12-10_REGISTRY_CROSS_PROCESS_FENCE.md`.
- CI run was queued at commit time; test execution is not yet verified.
- Next: validate and harden recovery across the WAL + staging-store boundary, especially the gap between durable Host publication receipts and registry state transitions. Preserve the distinction between GoVBA's durable coordination and the external Office Host's actual atomicity guarantees.

# WAL Snapshot v2 overlap replay adversarial coverage

Date: 2026-12-10

- Added replay-level tests rejecting a changed record at a matching sequence and a complete overlap frame with a corrupt checksum.
- Test file: `host_argument_transaction_registry_wal_snapshot_v2_overlap_test.go`.
- Commit: `2c09cf86e64a613877aa9e8abde81d0483c61c4a`.
- Detailed record: `docs/DEVLOG_2026-12-10_WAL_OVERLAP_REPLAY_ADVERSARIAL.md`.
- Tests are committed but not locally executed; CI must be checked before claiming success.
- Next: add crash-image coverage where a prior-baseline overlap ends in a partial frame, and verify recovery neither accepts divergent complete frames nor truncates evidence before validation.

# Public Session multidimensional ReDim Preserve

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefMultidimensionalReDimPreserveExtendsLastDimension` to `host_array_argument_value_test.go`.

The test invokes a public VBA procedure through `Session.InvokePublicProcedureWithHostArguments`. The Host supplies a versioned rank-two Long array with bounds `-1 To 0, 2 To 2`. VBA executes:

```vb
ReDim Preserve values(-1 To 0, 2 To 3)
values(-1, 3) = 56
values(0, 3) = 78
```

Assertions cover:
- one atomic value/metadata snapshot and one versioned commit;
- version advancement from `v1` to `v2`;
- preservation of the first dimension and extension of only the final dimension;
- identical rank and bounds in the committed array and Host metadata;
- preservation of both original cells and correct values in newly appended cells.

This closes a gap between the previously covered public rank-two ByRef mutation and internal multidimensional Preserve coverage.

## Commit

- `b85a9ef04b13bee7e14c35fb19e5106cd49bda96` — public Session multidimensional Preserve regression.

## Validation

The regression is committed but has not been run locally. CI runner allocation failures are checked separately; no passing test result is claimed.

# Public Session stale-version array write-back conflict

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefReDimPreserveVersionConflictDoesNotOverwriteConcurrentArray` to `host_array_argument_value_test.go`.

The test runs through `Session.InvokePublicProcedureWithHostArguments`. VBA takes a versioned array snapshot, performs `ReDim Preserve` and mutates elements. At commit time, the test Host adapter simulates a competing writer: it installs a different array value and metadata under a new version, then returns `ErrHostArrayVersionConflict` without applying the stale VBA candidate.

Assertions verify:
- the conflict error is preserved through the public Session API;
- exactly one atomic Host snapshot occurs;
- no unconditional Host `Write` fallback occurs;
- the concurrent Host version and bounds remain current;
- all concurrent values remain intact, including the original lower bound and shape.

This covers the no-lost-update boundary for versioned Host arrays. It does not claim automatic conflict retry: callers must decide whether to rerun VBA against a fresh snapshot, because replaying a procedure can repeat external side effects.

## Commit

- `de853a8b15cf4a040ebcb42a18395f09e4fb7e72` — stale-version Preserve write-back conflict regression.

## Validation

Committed as a regression test; no local Go execution is available in this workflow. CI runner allocation status must be checked independently; no passing result is claimed.

# Public Session versioned ReDim Preserve write-back

Date: 2026-12-10

## Regression added

Extended `host_array_argument_value_test.go` with a versioned public Host array reference and `TestExternalSessionByRefReDimPreserveWritesBackExpandedBoundsAndValues`.

The test enters through `Session.InvokePublicProcedureWithHostArguments`. The Host begins with a Long array bounded `-2 To 0`; VBA receives it ByRef, executes `ReDim Preserve values(-2 To 2)`, and writes a new value into the appended element.

The reference implements `VersionedHostArrayArgumentReference` plus the required stable array-storage identity. Its compare-and-write validates the new metadata against the new array value and atomically publishes both with a new version token.

Assertions cover:
- one atomic Host value/metadata snapshot and one compare-and-write;
- version advances from `v1` to `v2`;
- the new bounds are present in both the written value and Host metadata;
- original elements survive Preserve;
- newly introduced elements receive the declared Long default;
- the VBA-written appended element is published.

This specifically tests the versioned Host contract; a basic `HostArrayArgumentReference` exposes metadata for reading but does not itself define a metadata write operation.

## Commits

- `c0a9f36334a4b948f052a98c1d9ea70c98765423` — initial public Session Preserve regression.
- `c7e7f44b3e1d89d49f6796afef474f1e1484431f` — use versioned atomic array reference.
- `2706d212bfa5fe5d9cedf6782fe8674a22e2ff04` — assert versioned commit outcome.

## Validation

The regression is committed but has not been executed locally. CI runner allocation failures remain unresolved; no passing test result is claimed.

# Public Session multidimensional array ByRef

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefMultidimensionalArrayMutationPreservesShape` to `host_array_argument_value_test.go`.

The test invokes a public VBA procedure through `Session.InvokePublicProcedureWithHostArguments` with a rank-two Long array whose bounds are `-1 To 0` and `2 To 3`. VBA mutates all four elements through a `ByRef values() As Long` parameter.

Assertions cover:
- exactly one Host Read and one Host Write;
- rank remains two after write-back;
- both dimensions retain their original inclusive bounds, including the negative lower bound;
- each indexed element retains its independently computed value.

This extends the public Session integration coverage beyond one-dimensional arrays and dynamic-array ReDim allocation.

## Commit

- `f89359af77bcec3e7f09d097d2725e17922c4366` — cover public Session multidimensional array ByRef.

## Validation

The test is committed but has not been executed locally. CI runner allocation failures remain unresolved; no passing test result is claimed.

# Public Session ByRef ReDim write-back

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefUnallocatedArrayReDimWritesBackAllocation` to `host_array_argument_value_test.go`.

The test starts with an unallocated dynamic Host array whose declared element default is Long. A public VBA procedure receives it as `ByRef values() As Long`, allocates it with `ReDim values(2 To 3)`, and assigns both elements.

The exported Session invocation verifies:
- one Host Read and one Host Write;
- the array transitions from unallocated to allocated;
- the non-zero inclusive lower bound and upper bound are preserved;
- both element values survive write-back.

This adds a public integration case for dynamic-array allocation, complementing the prior allocated-array mutation case.

## Commit

- `69a426be59d0d63558ac71139fca85e4174aa101` — cover public Session ByRef ReDim write-back.

## Validation

The regression is committed but has not been executed locally. CI runner allocation failures remain unresolved; no passing test result is claimed.

# Public Session array ByRef integration

Date: 2026-12-10

## Change

Added `TestExternalSessionByRefArrayMutationWritesBackValueAndMetadataShape` to `host_array_argument_value_test.go`.

This exercises the exported `Session.InvokePublicProcedureWithHostArguments` path with a public `HostArrayArgumentReference`. The Host supplies an explicitly bounded array with a non-zero lower bound; VBA mutates each element through a typed array ByRef parameter; the test verifies one Host read, one Host write, preserved inclusive bounds, and all three updated values.

The case complements lower-level StageArray ownership tests by validating the public array-reference bridge and the actual VBA call/write-back path.

## Commit

- `7f5b0b5c884e36f7de575482981232a559d2f38e` — add public Session array ByRef write-back regression.

## Validation

The test is committed but has not been executed locally. CI results must be checked before claiming compilation or test success.

# StageArray metadata-default Release retry

Date: 2026-12-10

## Regression added

Added `TestStageArrayMetadataDefaultReleaseFailureRetriesBeforeHostClose` to `host_argument_stage_array_ownership_test.go`.

The test injects a single native Release failure into the first callback-snapshot release. StageArray releases the metadata-default snapshot before the array snapshot, so the injected failure belongs to the metadata default while the independent array snapshot is still released successfully.

Assertions verify:
- Host StageArray runs once;
- the failed metadata snapshot is retained in the adapter's pending Stage cleanup queue;
- the underlying Host transaction Close is not called while that callback lease remains pending;
- a later adapter Close retries and completes the metadata release before invoking Host Close;
- caller-owned source cleanup balances all native Retain/Release operations.

This closes a specific ordering/retry gap for StageArray's second independently acquired snapshot (metadata ElementDefault), rather than only exercising array-value cleanup.

## Commit

- `57719e28031eef4c8da8005e60480e02f1719576` — add metadata-default Release retry regression.

## Validation

The test is committed but has not been executed in a local Go toolchain or a functioning CI runner. Recent Go 1.23 Actions jobs have failed before runner allocation (`runner_id=0`, no steps), so no passing result is claimed.

## Next

Continue public Session-level coverage for StageArray/array ByRef object graphs, especially callback snapshot release failures combined with Host Rollback and repeated Close errors. Then restore actionable CI diagnostics and run focused tests, the full suite, race tests, and vet.

# Host scalar Stage failure and Rollback release retry

Date: 2026-12-10

## Regression added

Added `TestPublicHostTransactionScalarStageFailureRollbackReleaseRetriesAtClose` in `host_argument_stage_scalar_nested_ownership_test.go`.

The test models a Host transaction that independently retains an object-bearing scalar Variant during Stage, then returns a Stage error. GoVBA releases its callback-scoped snapshot while the Host copy remains owned by the transaction. The first Host Rollback attempts to release its copy and receives an injected native Release failure. The fixture deliberately keeps the Variant graph attached after that failure; adapter Close then retries the Host-owned release and closes the transaction only after the retry succeeds.

Assertions cover:
- two independent Retain operations (callback snapshot and Host staging copy);
- callback snapshot release after Stage returns an error;
- failed Rollback does not discard the Host-owned Variant graph;
- Close retries and completes the pending native release;
- final Retain/Release balance and exactly one Host Close.

## Validation

This is a new regression test committed as `4d72968`. GitHub Actions runner availability has been unreliable in the current session: recent jobs have failed before runner allocation with `runner_id=0` and empty step arrays. The new test has not been executed locally or in a usable CI runner; no pass is claimed.

## Next

Extend the same failure-injection pattern to StageArray metadata defaults and then cover Close itself failing after successful rollback, including a second Close retry. Preserve the separation between GoVBA callback-snapshot cleanup and Host-owned staged-value cleanup.

# Scalar Host Stage snapshot ownership

Date: 2026-12-10

## Contract clarification

The scalar `HostArgumentTransaction.Stage` callback receives a borrowed, callback-scoped snapshot. GoVBA creates an independent native-object reference tree before invoking the Host callback and releases that tree immediately after the callback returns, including error and panic paths.

A Host transaction that retains staged values after `Stage` returns must independently retain the native object references it needs. The borrowed callback value is not an ownership transfer. The transaction remains responsible for releasing its retained staging graph during Rollback or Close, with retryable cleanup if native Release fails.

The exported interface comment in `host_argument_transaction.go` now states this scalar contract explicitly, matching the existing `StageArray` contract.

## Regression coverage

Added `TestPublicHostTransactionScalarStageHostRetentionOutlivesCallbackSnapshot` to `host_argument_stage_scalar_nested_ownership_test.go`. The fixture independently clones the callback value as a Host transaction would, then verifies:

- two nested object edges are retained for the GoVBA callback snapshot and two more for the Host-owned staging copy;
- GoVBA releases only its callback-scoped two leases before `Stage` returns;
- Host-owned references remain alive until Rollback;
- Rollback releases the Host-owned references, and final source teardown balances every Retain/Release;
- adapter cleanup queues remain empty and transaction Close runs once.

Commits: `52e8a43` (regression), `974c795` (Variant empty-kind correction), `5315ba8` (public contract comment).

## Validation

Actions runs `48553367793` and `48553397496` failed before runner allocation: both Go 1.23 jobs reported `runner_id=0` and empty step arrays. Run `48553410067` was still queued for the Linux job at the time of this update; its Windows job failed with the same no-runner signature. These results provide no compiler or test output. No passing test claim is made.

## Next

Continue the native ownership audit at the external public Session boundary: model Host-retained scalar and array staging graphs across Stage error, Rollback error, Commit success/unknown outcome, and repeated Close failure. Preserve the rule that GoVBA-owned callback snapshots and adapter-owned retained staging references have separate release responsibilities.



- CI update: Actions run `48546819136` completed with both Go 1.23 jobs failing. GitHub again returned `steps: null` and `logs_url: null`; the failure reason remains unavailable. The new test is not verified as passing.
## 2026-12-10 — Public object Variant Rollback failure and Close retry

- Extended the external public Session transaction fixture with injected Rollback failures and a retryable sequence of Close outcomes.
- Added `TestExternalSessionObjectVariantRollbackFailureRetainsCloseRetry`: a nested object-bearing UDT is mutated by VBA, Stage fails, Rollback fails, and the first Close fails. The invocation error must preserve all three causes. The test checks that the staged object graph remains intact for adapter-owned cleanup and that Session.Close retries only the pending Close.
- The test asserts Commit remains uncalled and Rollback is not repeated during cleanup retry; the second Close succeeds.
- Commit: `7c70b9e`.
- Validation: pending CI; no local Go test execution was available for this turn.
- Next: verify that Session.Close failure itself remains retryable across repeated Session.Close calls, and audit object snapshot release responsibility when Rollback cannot discard private staging.



- CI update: Actions run `48546183666` completed with both Go 1.23 jobs failing. GitHub returned `steps: null` and `logs_url: null` for both jobs, so the failure cannot be attributed to compilation or tests. Execution remains unverified; do not report a pass.
## 2026-12-10 — Public object-bearing Variant Commit outcome coverage

- Extended the external public Session integration fixture with deterministic Commit failure injection. Definitive errors leave the backing store unchanged; unknown-outcome errors can simulate publication having occurred before the adapter loses confirmation.
- Added `TestExternalSessionObjectVariantDefinitiveCommitFailureDoesNotPublish`: the VBA-mutated object-bearing Variant is staged, Commit fails definitively, persisted data remains unchanged, and the adapter does not attempt Rollback after the Commit attempt.
- Added `TestExternalSessionObjectVariantUnknownCommitPreservesPublishedObjectGraph`: Commit returns `ErrHostArgumentCommitOutcomeUnknown` after simulated publication. The test checks the sentinel and underlying cause, no automatic Rollback, the possibly-published updated scalar, and preserved nested object identity.
- Commit: `c1cc97f`.
- Validation: pending CI. The prior Actions jobs have been failing without step logs; no test pass is claimed.
- Next: cover Rollback and Close failures after object-bearing Variant Stage errors, including retained cleanup obligations and safe retry semantics; then obtain actionable Go 1.23 execution.

## 2026-12-10 — Public Session object-bearing Variant ByRef and Stage rollback

- Added an external-package integration test, `TestExternalSessionByRefWritesBackNestedObjectBearingVariant`, which calls the public Session Host ByRef API with a Variant UDT containing a nested Host object. It verifies VBA changes the scalar UDT field, Host Write occurs once, and the nested object identity survives write-back.
- Extended the public transaction fixture to retain the last staged value and inject a Stage error.
- Added `TestExternalSessionObjectVariantStageFailureRollsBackWithoutPublishing`: VBA mutates the UDT, the adapter sees the changed snapshot, Stage fails, Rollback runs exactly once, Commit is not called, and the persisted UDT remains unchanged. The staged snapshot still contains the same nested object identity.
- Corrected the direct public reference test to traverse the outer UDT with the shared nested-object helpers and to close both owned snapshots after assertions. Commits: `06d61ae`, `499ace8`, `4c88db7`, `d14964a`.
- Validation: not executed. Actions run `48545644277` failed both Go 1.23 jobs with `steps: null` and `logs_url: null`; this gives no actionable compiler/test diagnostics. No passing test claim.
- Next: extend the public transactional test to Commit failure and outcome-unknown semantics; then test failed Rollback/Close cleanup retention with object-bearing Variant staging, and obtain an actionable Go 1.23 execution environment.



- Follow-up correction: the test inspects both nested object paths from the outer UDT value (the helper traverses the `Nested` field itself), avoiding an incorrect extra level of traversal. Commit: `d2ac63a`.
## 2026-12-10 — Public ByRef object-bearing Variant write snapshot

- Added `host_argument_reference_object_variant_test.go` with `TestPublicHostArgumentReferenceWritePreservesNestedObjectVariantGraph`.
- The public `HostArgumentReference.Write` bridge is exercised with an object-bearing UDT containing both a direct nested Object field and an Object inside a nested array.
- The test verifies that the Host callback receives the same object identity at both nested paths and that the UDT container payload is a cloned snapshot: mutating the Host-owned written snapshot does not mutate the caller's source UDT.
- This adds public API coverage complementary to the internal Stage snapshot ownership tests; it does not claim to validate transaction commit/compensation behavior.
- Commit: `7e5435e`.
- Validation: not executed. Recent Go 1.23 Actions runs fail without step details or downloadable logs; no test pass is claimed.
- Next: exercise full public Session ByRef write-back with object-bearing Variant values and injected transaction Stage/Commit failures, asserting rollback outcome and object-reference lifetime.

## 2026-12-10 — Scalar Stage nested UDT partial clone rollback

- Extended `host_argument_stage_scalar_nested_ownership_test.go` with `TestPublicHostTransactionAdapterStageScalarNestedUDTRetainsPartialCloneRollback`.
- The scalar snapshot clone acquires the first nested native object edge, fails Retain on the second, and also encounters a transient rollback Release failure.
- The test verifies the Host Stage callback is never entered for an incomplete snapshot, the pending clone rollback handle is retained by the adapter, Host Close is blocked until retry succeeds, and the original caller-owned nested UDT remains releasable afterward.
- Final Retain/Release counts must balance.
- Commit: `bac0bc8`.
- Validation: not executed. Latest available CI for the preceding test commit (`48543525234`) failed both Go 1.23 jobs with no step details or logs. This does not establish a source-level failure or a passing test.
- Next: run both scalar nested UDT tests and the array ownership regressions in a working Go 1.23 environment; then continue ByRef write-back/compensation coverage for object-bearing Variants.

## 2026-12-10 — Scalar Stage nested UDT object ownership

- Added `host_argument_stage_scalar_nested_ownership_test.go` with `TestPublicHostTransactionAdapterStageScalarNestedUDTUsesCallbackScopedNativeLeases`.
- The regression stages a nested UDT containing both a direct object field and an object-bearing nested array. It checks that the synchronous Host callback observes the original object identity at both depths and that the callback snapshot has independently retained both native object edges.
- Both callback-returned-error and callback-panic paths are covered. In either case the two callback-scoped leases must be released before Stage returns, no cleanup queue may retain phantom work, and the caller-owned source must remain independently releasable.
- Final Retain/Release totals must balance after adapter and source teardown.
- Commits: `76a1ed6` (initial test), `30391fc` (panic assertion aligned with callback error contract).
- Validation: not executed. Do not claim this test or the full suite passes until a Go 1.23 runner produces actionable job logs.
- Next: extend the same scalar path to partial nested clone failure and failed rollback handoff, then run the focused scalar/array ownership tests and full suite when runner capacity is available.

## 2026-12-10 — Reentrant clone-cleanup callback panic and FIFO restoration

- Added `TestEnvironmentCloneCleanupDetachedBatchReconcilesAfterReentrantPanic` in `internal/interpreter/environment_pending_clone_cleanup_test.go`.
- The first detached cleanup callback re-registers its own active handle, transfers a distinct third handle, and then panics. A second pre-existing handle also fails during the same detached batch.
- The regression verifies panic recovery is converted into a retryable error; the active handle is not duplicated; the detached failed handles are restored ahead of callback-enqueued work in FIFO order; queue and deduplication-set membership agree; and the Environment cannot complete while any obligation remains.
- A second Close must drain all three handles exactly once per successful release and leave both queue and set empty.
- Commit: `6a75604f9f3012ed1bc554e63fa6e08cf64d9476`.
- Validation: not executed. The latest Actions run for the previous main commit (run `48542677475`) failed before exposing job steps or logs (`steps: null`, `logs_url: null`). Do not claim this regression or the full suite passes until a runner executes it.
- Next: obtain an actionable Go 1.23 runner, then run the focused Environment cleanup tests, `go test ./...`, `go test -race ./...`, and `go vet ./...`. After validation, continue the remaining Host ByRef object-bearing staged Variant ownership audit.

## 2026-12-10 — Environment detached clone-batch reentrancy

- Added `TestEnvironmentCloneCleanupDetachedBatchPreservesReentrantSameAndNewHandles` to `internal/interpreter/environment_pending_clone_cleanup_test.go`.
- A failed clone rollback handle is queued in an Environment. During its retry callback, the callback re-registers the exact active handle and transfers a distinct pending cleanup handle created under a separate owner token.
- Assertions verify: same-handle re-registration is deduplicated while the handle is in the detached batch; the distinct handle remains in the live queue for a later Close; the completed first handle is removed from the deduplication set; the new handle is not retried in the same detached batch; Environment remains incomplete until the second Close drains the new work; final queue and set are empty.
- Test and documentation are committed but not executed. Check the latest CI run; do not claim success without a completed workflow.
- Next: inspect panic/reentrant edge cases in the detached clone batch and verify the deduplication set is reconciled when a cleanup callback panics after registering a new handle. Also check whether a failed batch entry followed by a new registration of a distinct handle preserves FIFO/older-before-new ordering after restoration.
 
## 2026-12-10 — Child Environment shared clone rollback handoff

- Added `TestChildEnvironmentSharedCloneRollbackHandleSurvivesContextRetryAndReentrantHandoff` to `internal/interpreter/environment_pending_clone_cleanup_test.go`.
- The regression creates a child Environment beneath the Context project Environment and places one exact `PendingObjectReferenceCleanup` handle in both the child Environment queue and Context clone-cleanup queue.
- First Context.Close reaches the Context clone cleanup phase before Environment teardown. The retry fails; its Host Release callback re-enters `retainPendingCloneCleanup` with the same handle. The existing deduplication marker must prevent a duplicate queue entry and preserve the original Context cleanup token.
- Second Context.Close succeeds on the handle; only then may child and parent Environment teardown complete. Assertions cover 3 Host Release attempts total (initial rollback, failed Context retry, successful retry), one stable Context token, dependency drain, child Owner Token registry pruning, and child/parent/context completion.
- Test and docs are committed but not executed. Latest CI must be checked; do not claim test success without a workflow result.
- Next: inspect reentrant registration during Environment's own detached `pendingCloneCleanup` batch, including a callback registering a distinct second handle and re-registering the same first handle. Verify prepend order, set membership, and no loss/duplicate retry. Then exercise Context callback transfer after its Clone phase has already drained, ensuring teardown stops and resumes without bypassing the child/parent dependency chain.

## 2026-12-10 — Shared Context/Environment clone rollback handle regression

- Added `TestEvaluationContextAndEnvironmentShareCloneRollbackHandleWithoutDoubleRelease` to `internal/interpreter/environment_pending_clone_cleanup_test.go`.
- The test creates one failed owner-aware clone rollback handle in the root Environment queue, explicitly transfers the exact pointer into the EvaluationContext clone rollback queue, and verifies the Owner Token registry initially reports one handle/one outstanding reference.
- Context.Close drains its clone rollback phase before the root Environment teardown. The Environment still retains the same completed handle in its local queue; its later Retry must be idempotent and must not invoke Host Release again. The test expects exactly two Release calls total (one initial rollback failure and one successful Context retry), both queues empty, Owner Token registry empty, Owner Token Done closed, and both Context/Environment complete.
- Test is committed but not executed. Check CI for the latest main commit; do not claim tests pass without a successful run.
- Next: expand this scenario to a child Environment with an explicit Context cleanup dependency, and exercise first-pass Release failure plus callback re-entry that attempts to hand the same handle to both queues. Verify parent Environment remains blocked until child completion, token identity is preserved, and Host Release attempts remain exactly-once per successful leaf.
## 2026-12-10 — Environment Close owner-token registry integration regression

- Extended `TestEnvironmentDeclareCompositePartialRetainRollsBackInReverseAndRetries` in `internal/interpreter/environment_pending_clone_cleanup_test.go`.
- The test now checks that a recursive owner-aware partial Retain rollback is represented once in the Environment's ordered retry queue and once in the Owner Token's diagnostic registry; it verifies the outstanding lease count before retry.
- After `Environment.Close` retries the Environment queue, it asserts that pruning removes the completed Owner Token handle, the active lease count is zero, and both acquisition-drain and full-drain channels are closed. This confirms that the token registry does not independently retry the same cleanup.
- Test changes are committed but not executed; CI status must be checked against the newest commit before making any validation claim.
- Next: inspect the Environment/context cleanup-token transfer path under repeated failed Close calls and callback re-entry, especially when a Host Release callback enqueues a second cleanup handle during a detached batch. Verify that the same pending handle cannot be retried by both Context and Environment queues in one Close pass. Then continue lifecycle coverage for object arrays and UDTs.
## 2026-12-10 — Owner-token clone transaction drain and Environment teardown boundary

- Added `ObjectReferenceOwnerToken.AcquisitionsDone()`, distinct from `Done()`: it closes after admission closes and the full owner-aware Variant clone transaction finishes, including rollback and registration of any pending cleanup handle. It does not wait for active leases.
- The first implementation counted only Retain callbacks. A race audit corrected this: after the final Retain returns, recursive clone traversal or rollback can still be running. The token now tracks whole clone transactions, and `RetryPendingCleanups` rejects until both in-flight Retain reservations and clone transactions have drained.
- `Environment.Close` now explicitly checks the acquisition/clone-transaction drain before invoking ordered cleanup queues. After those queues retry their handles, it prunes completed handles from the token registry without issuing duplicate Release callbacks in the same Close pass.
- Added runtime tests for: acquisition drain versus full lease drain; blocked Retain and early-retry rejection; clone transaction drain after Retain callbacks; owner-managed cleanup retry; pruning a cleanup completed by an external Environment queue.
- Commits: `3688043` (AcquisitionsDone), `929382d` (retry precondition), `2db6b6c` (clone transaction accounting), `735483c` (clone boundary), `97e2331` (transaction drain test), `ba61ff3` (Environment.Close integration), `b3a4fa2` (completed-handle pruning), `e1d689b` (pruning regression).
- No workflow run was returned for the latest commit. Local clone/test attempt was blocked because the execution environment could not resolve github.com. Do not claim gofmt, focused tests, full tests, race detector, or vet passed.
- Next: audit the interaction between Environment-owned pending clone handles and EvaluationContext's separate `pendingCloneCleanup` queue. Verify no handle can be registered in both ownership domains and retried twice in one teardown pass. Then add a regression that exercises Environment.Close with a pending recursive clone rollback handle, followed by Context.Close dependency ordering. Office document-engine work remains out of scope; GoVBA stays a VBA runtime with a future adapter to the user's existing Go Office kernel.

## 2026-12-10 — Roll back Host ByRef staged value on alias publication failure

- Extracted the per-location staged state into `hostProcedureStage`, with a mutex serializing reads and writes forwarded through aliases.
- Added `assignAndPublish`: it snapshots the previous staged Variant, tentatively assigns the next value, and invokes atomic alias snapshot publication. If any sibling cannot be admitted, it restores the previous staged value before returning the error. This prevents later non-transactional write-back or transaction staging from committing a value that was not published consistently to VBA aliases.
- `cell.readValue` now reads through `stage.snapshot`; write callbacks use `stage.assignAndPublish`. Post-invocation transactional staging, adapter write-back, and returned updated arguments also read snapshots under the stage mutex.
- Added `TestHostProcedureStageRestoresValueWhenAliasPublicationFails`, covering a busy sibling, unchanged stage/sibling values on failure, and successful retry after the lock is released.
- Commits: `82a5b46` (extract stage and route callbacks), `b3709dc` (rollback-safe synchronized stage), `c1cbd75` (regression test), `83c57c4` (clarify ownership comment), `39ef95f` (locked snapshots at write-back).
- Actions: runs 48440394972, 48440454179, 48440497714, and 48440660195 failed; their Go 1.23 jobs returned `steps: null` and no logs. No local Go tests, race detector, or vet run is available; do not claim success.
- Next: review Variant/object-reference ownership when replacing `hostProcedureStage.value` and restoring the prior Variant. The mutex protects data races, but staged Variant clones and discarded tentative values may require explicit ownership/cleanup handling for object-bearing Variants. Add Host ByRef tests using Class references, arrays of objects, and UDTs before treating this path as lifecycle-complete.
## 2026-12-10 — Atomic Host ByRef alias snapshot publication

- Further audit found that publishing sibling aliases one at a time could partially mutate a staged alias group: an early sibling might receive the new value before a later busy sibling returned `ErrVariableBusy`.
- `publishStagedAliasGroup` now first acquires lifecycle operation leases and non-blocking `accessMu` locks for every distinct sibling cell, skipping the writer cell already locked by `assignValue`. Only after all siblings are admitted does it publish values and advance each sibling revision exactly once. On admission failure it releases all acquired locks/leases without changing any sibling snapshot.
- Added `TestPublishStagedAliasGroupDoesNotPartiallyUpdateWhenSiblingIsBusy`: holds a later sibling lock, verifies the earlier sibling and revision remain unchanged on failure, then retries and verifies all siblings update exactly once.
- Commits: atomic publication fix `6e0a1e6`; regression test `9cf70cf`.
- Actions run 48440068321 for the fix failed with both Go 1.23 jobs returning `steps: null` and no logs. Run 48440104090 for the regression test was queued at inspection. No local Go test or race result is available; no pass is claimed.
- Next: inspect the caller's handling of a failed alias publication after `stage.value` has already changed. Decide whether the staged value itself must roll back or the whole invocation must be marked non-committable; add a regression test so no later Host write can commit an alias group whose VBA snapshots failed to synchronize.
## 2026-12-10 — Host ByRef alias writer lock fix and multi-hop borrower test

- Fixed `publishStagedAliasGroup`: skip the writer cell during sibling snapshot publication. `variable.assignValue` invokes its `writeValue` callback while holding the writer's `accessMu`, and the writer's `stage.value` is already updated; attempting to `TryLock` the writer again would self-conflict with `ErrVariableBusy`. Only sibling alias cells need snapshot publication/revision advancement.
- Added `TestPublishStagedAliasGroupSkipsWriterAlreadyLockedByAssignValue`, which holds the writer lock during publication and verifies the sibling receives the staged value and exactly one revision increment, while the writer's already-advanced revision is not incremented twice.
- Added `TestMultiHopByRefBorrowersKeepOriginalStorageOwnerAlive`: a second borrower binds through the first borrower's alias and registers directly against the original storage Environment. The intermediate borrower can close independently, while the original owner remains blocked until the second borrower closes.
- Commits: fix `3aadd8e`, regression `3655825`, multi-hop regression `b2503f1`.
- Actions runs 48439603829, 48439644177, and 48439687093 all failed with both Go 1.23 jobs reporting `steps: null` and no logs. No local tests or race detector have run; do not claim test success.
- Next: inspect real Host procedure invocation tests exercising single and duplicate aliases to ensure the lock fix is covered end-to-end; inspect assignment callback error propagation and alias publication partial failure when one sibling is busy.
## 2026-12-10 — Host ByRef alias writer lock fix and multi-hop borrower test

- Fixed `publishStagedAliasGroup`: the writer cell is now skipped during sibling snapshot publication. `variable.assignValue` invokes its `writeValue` callback while holding the writer's `accessMu`, and the writer's `stage.value` is already updated; attempting to `TryLock` the writer again would self-conflict with `ErrVariableBusy`. Only sibling alias cells need snapshot publication/revision advancement.
- Added `TestPublishStagedAliasGroupSkipsWriterAlreadyLockedByAssignValue`, which deliberately holds the writer lock while publishing and verifies the sibling receives the staged value and exactly one revision increment, while the writer's already-advanced revision is not incremented twice.
- Added `TestMultiHopByRefBorrowersKeepOriginalStorageOwnerAlive`: a second borrower binds through the first borrower's alias; it must register directly against the original storage Environment. The intermediate borrower can close independently, while the original owner remains blocked until the second borrower closes.
- Commits: fix `3aadd8e`, regression `3655825`, multi-hop regression `b2503f1`.
- Actions for fix run 48439603829 and regression run 48439644177 failed with both Go 1.23 jobs reporting `steps: null` and no logs. Run 48439687093 for the multi-hop test was queued at inspection. No local tests or race detector have run; do not claim test success.
- Next: inspect real Host procedure invocation tests exercising single and duplicate aliases to ensure the lock fix is covered end-to-end; inspect assignment callback error propagation and alias publication partial failure when one sibling is busy.
## 2026-12-10 — ByRef storage ownership and array lifecycle regression coverage

- Added `TestByRefBorrowerAssignmentUsesStorageOwnersContext`: a borrower Environment in Context B aliases a variable cell owned by Context A; assignment through the alias must retain the foreign Class object under A's storage-owner token, not B's borrower token. Closing borrower first and storage Environment second must clear the source Class foreign pin.
- Added `TestEnvironmentArrayReDimPreserveAndEraseKeepForeignOwnerPinsBalanced`: stores a Class object in an Environment-owned array, takes owned snapshots, performs ReDim Preserve and dynamic Erase, writes results back through Environment.Assign, and verifies the Environment-owned foreign pin remains exactly one through Preserve and drops to zero after Erase.
- Test commit: `c51c58c`. No Actions run was returned for this commit during inspection. The prior run for commit `c80f917` was in progress at the time of inspection; no local Go test or race test has been run. Do not claim validation success.
- Audit conclusion: BindReference aliases the target storage cell rather than cloning it; `assignValue` ultimately uses the target cell's `ownerEnvironment`, which is the intended owner for ByRef writes. ReDim/Erase construct independent temporary Variant trees; their persistent Environment writeback is owner-aware through `replaceOwnedValue`.
- Remaining work: inspect lvalue array-element proxy writes and Host ByRef staging paths for owner handoff; test multi-hop ByRef forwarding with an object-valued array element and failed Release retries.
## 2026-12-10 — assignment replacement and stored interface projection tests

- Added `TestEnvironmentAssignmentReplacementUpdatesForeignOwnerPins`: Assign from Nothing to a foreign Class object acquires one pin; replacing it with Nothing releases that pin before Environment.Close.
- Added `TestEnvironmentStorageOfInterfaceProjectionsUsesOwnerToken`: stores both classInterfaceView and externalInterfaceView through Environment.Declare, asserting generic Variant cloning dispatches to the token-aware forwarding methods and Environment.Close clears the underlying Class pin.
- Test commit: `0fea2a2`. No Actions run was returned for this commit at the time of inspection. The previous run 48438536123 remains failed with null job steps/no logs. These tests are committed but unverified.
- The owner-path audit now covers direct storage, Array/UDT nesting, interface projection forwarding, assignment replacement, Retain-vs-Close admission, and concurrent lease release. Remaining validation requires Go 1.23 execution plus `go test -race`; next inspect array element mutation and ByRef proxy write paths for owner propagation.
## 2026-12-10 — interface projection and nested Variant owner audit

- Audited `runtime.CloneOwnedObjectReferencesFor`: it recursively visits Array defaults/elements and UDT fields, passing the same receiving `ObjectReferenceOwnerToken` to every object leaf. Environment declaration and replacement both call this owner-aware clone path.
- Audited typed interface projections. `classInterfaceView.RetainObjectReferenceFor` forwards to the concrete `classInstance`; `externalInterfaceView.RetainObjectReferenceFor` forwards to a token-aware Host owner when available and otherwise preserves the legacy retain/clone contract. Added direct regression tests for both forwarding paths.
- Added `TestEnvironmentNestedVariantStorageUsesReceivingOwnerToken`: stores the Class object inside an Array and inside a UDT in a receiving Environment, verifies one foreign pin for each stored leaf, then closes each Environment and verifies the pin is removed.
- Test commits: `a7d69c8` and `0789df3`.
- Actions run `48438536123` again failed both Go 1.23 jobs with `steps: null` and no logs. Source tests remain unexecuted/unverified; do not treat this as a compile or test pass.
- Audit conclusion for the inspected paths: Environment Declare and variable replacement use `cloneEnvironmentOwnedObjectReferences`; runtime recursive clone propagates owner token through Array/UDT; class and external interface wrappers forward token ownership. Remaining work: test actual assignment replacement and interface projection stored in an Environment, then complete broad Clone/ByRef/array mutation audit and obtain a functioning test runner.
## 2026-12-10 — concurrent Class reference stress coverage

- Added `TestClassInstanceConcurrentForeignRetainAndRelease`: 64 goroutines independently retain the same Class instance under distinct owner tokens, then release all leases concurrently. It asserts exact owner/reference counts before and after release and closes the Context only after every pin is gone.
- Code/test commit: `dcd7738`; import-order cleanup: `fa3a011`.
- The new commit has not yet surfaced an Actions run. Prior runs remain runner failures with no step records; all new concurrency tests still require execution under Go 1.23 and `go test -race`.
## 2026-12-10 — Retain-vs-Close admission race

- Added `TestRetainObjectReferenceForRacingContextCloseIsAdmittedAtomically`. It holds the Class reference mutex after `RetainObjectReferenceFor` has entered the Context operation gate, races `EvaluationContext.Close`, and asserts Close refuses teardown while the retain is in flight. It then verifies the retain completes and is foreign-pinned, releases the lease, closes the Context, and confirms later Retain is rejected.
- The test deliberately synchronizes on `activeOperations` under `operationMu`, rather than relying on timing sleeps. Test commit: `ab37895`; import-order cleanup: `64c98d1`.
- Actions run `48437931172` failed both Go 1.23 jobs with null steps and no logs, matching the repeated runner/API failure pattern. No compilation or test result is available.
- Current O2 follow-up coverage now includes real cross-Context Environment storage, owner propagation for module/Class Static scopes, Release panic retry, concurrent Release serialization, and Retain-vs-Close admission. Outstanding: verify with a working Go runner, add stress/race coverage for many simultaneous Retain/Release operations, and continue the full Environment constructor audit.
## 2026-12-10 — concurrent foreign lease release regression

- Added `TestForeignClassOwnerLeaseSerializesConcurrentRelease`: one Release callback is held open while a second Close races; the second caller receives `ErrClassInstanceReleaseInProgress`, the underlying lease runs once, and the foreign pin clears only after the first release succeeds.
- Test commit: `9fe888c`.
- Actions run `48437616279` again failed both Go 1.23 jobs with null steps and no runner logs. This run did not execute gofmt or tests. Stop retrying this same runner failure; validation remains outstanding.
- Next implementation should be retain-vs-Close admission stress coverage and a review of any remaining Environment construction paths; then validate the entire repository when a real runner or local checkout is available.
## 2026-12-10 — O2.4 follow-up tests and CI retry

- Added an end-to-end regression that constructs a real Class in one EvaluationContext, stores it through Environment.Declare in an Environment bound to a second Context, verifies the declaring Context.Close is blocked and the Class remains alive, then closes the receiving Environment and retries declaring Close.
- Added owner-identity assertions for module variables, module procedure Static storage, and Class procedure Static storage. Owner identity binding now occurs when these Environments are created, before owner-token publication.
- Added regression coverage for non-comparable token identity values and panic-then-success Release retry; formatted the new test file and helper source.
- Additional commits: dedf98b (formatted and expanded tests), b069a2b (helper formatting).
- Reran failed Actions run 48437024330. It failed again with both Go 1.23 jobs returning null steps and empty step lists; run 48437464063 has the same result. No logs or source diagnostics were available. This is an infrastructure/runner failure signal, not evidence that the code compiles or tests pass.
- Still outstanding: run gofmt and Go 1.23 tests/race/vet in a functioning runner; confirm the new end-to-end test passes; add retain-vs-Close and simultaneous Release stress tests.
## 2026-12-10 — O2.4 owner propagation audit and cross-Context regression coverage

- Fixed an interface-comparison panic hazard: owner identity is now type-asserted to *EvaluationContext before pointer comparison. Arbitrary non-comparable values stored through the opaque identity API are safely classified as foreign.
- Added bindEnvironmentOwnerContext and applied it at module Environment creation, module procedure Static Environment creation, context procedure Static Environment creation, and Class procedure Static Environment creation. Root Variables, activation frames, and Class fields were already tagged.
- The class implementation has no separate classInterfaceView wrapper in class_runtime.go: Implements is represented by the same concrete *classInstance and identity checks; owner-aware retain therefore remains on the concrete instance. No additional projection wrapper was found in the inspected runtime source.
- Added tests for non-comparable owner identities, Release panic retry, module/static owner identity, Class Static owner identity, and a real cross-Context storage path using receiving Environment.Declare. The end-to-end test expects declaring Context.Close to return ErrForeignClassOwnerReferences, verifies the instance remains alive, closes the receiving Environment, then retries declaring Close.
- Code commits for this continuation: 6524781, 2adb0ce, b1b11ae, 62ef69c, 35f112b, 984d600, 13a87ab, c3832a0.
- Validation remains unconfirmed: no local checkout is available. Actions run 48437024330 completed as failure, but both jobs returned null steps; fetching job logs returned BlobNotFound. Commit c3832a0 has not yet surfaced a push workflow run. No Go tests, race tests, or vet result is claimed.
- Next: inspect and fix any compile/test failures once a runner produces actual logs; verify the new cross-Context regression end-to-end; add retain-vs-Close race and concurrent lease-release tests; audit any additional Environment constructors outside the inspected context/class runtime paths.
## 2026-12-10 — O2.3 foreign Class owner pin implementation

- Added runtime ObjectReferenceOwnerToken receiving-context identity accessors. Environment tokens now carry the owning EvaluationContext identity; root Variables, procedure activation Environments, and Class field Environments are tagged at creation.
- Added interpreter foreign Class owner accounting keyed by the exact receiving owner token. classInstance.RetainObjectReferenceFor now admits through the declaring Context operation gate, retains the instance, and registers a foreign pin unless the receiving token identifies the same Context.
- Added a retryable foreignClassOwnerLease. The foreign pin is released only after the underlying Class reference lease closes successfully; errors and panics preserve the pin and permit retry.
- EvaluationContext.Close now returns ForeignClassOwnerReferencesError before Class_Terminate/disposal when foreign owner pins remain. After receiving owners release their leases, Close can be retried.
- Added focused tests for token identity, foreign versus same-context classification, independent owner counts, failed Release retry, idempotence, and the Context.Close barrier.
- Code commits in this batch: 34a19d2, 4b20230, f2d214a, 5e907f6, 4b6d615, ed46768, d597d92, 96448f2, 7335a4b, f03655d, b1f4e12, f9c2717, 2594b94, 3dd541a, a8891d9, 7d19491, 735ecb8, bca2ecd, af8914c.
- Validation is not confirmed. Push run 48435965302 failed with both jobs exposing null steps and no logs; the preceding run showed empty steps. This is not a test pass or a source diagnostic. No local checkout was available, so Go tests/race/vet have not been run.
- Remaining O2.4/O2.6 work: audit any interface projection or adapter wrapper that may bypass the concrete classInstance owner-aware retain method; add end-to-end cross-project Class tests and concurrency/panic tests; verify every Context-managed Environment (including module/static scopes) is tagged before its first owner token is published; then validate with Go 1.23 and real CI runners.
## 2026-12-10 — Selected cross-project Class owner pin policy

- Added docs/CROSS_PROJECT_CLASS_OWNER_PIN_POLICY_2026-12-10.md and linked it from README.
- Selected a non-blocking, retryable policy: a foreign Environment-owned Class reference pins the declaring EvaluationContext; declaring Context.Close must return a typed blocker while foreign owner leases remain, then resume after those leases are released.
- This is a design decision and implementation contract, not a claim that cross-project objects already survive declaring Context.Close.
- The owner-aware Variant clone primitive and Environment receiving-token accounting exist, but the declaring Context still lacks a foreign-owner registry/barrier. classInstance.RetainObjectReferenceFor currently delegates to the generic retain path.
- Next implementation: O2.3 foreign-owner registry, with in-flight retain admission and retry-preserving release; then interface token forwarding and Context.Close barrier. Do not infer same-Context versus cross-Context from the generic reference count.
- Validation remains unavailable: recent Actions runs failed before runner assignment (runner_id: 0, no steps), and this tool runtime has no complete local checkout. No tests are claimed as run or passing.
## 2026-12-10 — Reproduced hosted-runner startup failure; local clone blocked

- Checked the workflow triggered by the preceding handoff commit: run `48434639063`. Both Linux and Windows jobs again failed within about two seconds, with `runner_id: 0`, empty runner names, and `steps: []`. This is a further reproduction on a fresh push, not a test failure.
- The local container has Go `1.23.2`, matching the module's `go 1.23` baseline, but has no repository checkout. Attempting `git clone https://github.com/jilieryuyi/go-vba.git` failed because this runtime cannot resolve `github.com`; no local test command was run.
- Public GitHub Status currently reports Actions operational and lists the Dec 7 Actions disruption as resolved. A Dec 9 GitHub Community report independently describes new workflow runs failing at startup with zero jobs/logs. This is contextual evidence only; it does not establish the root cause for this repository.
- No runtime code was changed. Avoid further blind reruns or documentation-only commits intended solely to provoke CI. Resume code work when a runner is assigned or a complete checkout becomes available; then run gofmt, `go test -count=1 ./...`, `go test -race -count=1 ./...`, and `go vet ./...`.

## 2026-12-10 — Latest main CI and local validation availability

- Checked the newest push workflow `48434490856` for main commit `d9a3624`. Both Linux Test and Windows native Automation jobs failed in 2–3 seconds with `runner_id: 0`, empty runner names, and `steps: []`. This repeats the pre-runner failure pattern across subsequent documentation-only commits.
- Inspected `.github/workflows/ci.yml`: the Linux job is configured to run gofmt, `go test -count=1 -coverprofile=coverage.out ./...`, `go test -race -count=1 ./...`, and `go vet ./...`; the Windows job runs gofmt, tests, and vet. Both upload diagnostics even on failure. Since no steps ran, this configuration did not execute and no diagnostic artifacts can be expected.
- The current tool runtime has no checkout of `go-vba`; therefore local Go 1.23 tests cannot honestly be reported. Do not add a code-only change or claim verification based on these failed runner-start attempts.
- Resume runtime development only after either (a) Actions allocates real runners and job steps execute, or (b) a complete repository checkout with Go 1.23 is available for local validation. Then inspect formatting/tests before extending composite Assign rollback coverage.

## 2026-12-10 — CI runner retry result

- Rerun attempt 2 for workflow `48434123284` also completed as failure. Both jobs again have `runner_id: 0`, no runner name, and `steps: []`; no repository workflow command was executed.
- This confirms the current CI blocker is upstream of checkout/build/test execution. Do not modify runtime code in response to these runner-allocation failures.
- The next useful validation requires a successful GitHub-hosted runner allocation or a local checkout with Go 1.23. Retry only after the runner service recovers; when it does, verify that steps are populated before treating the result as code feedback.

## 2026-12-10 — CI failure classified as runner provisioning failure

- Inspected the raw Actions jobs endpoint for both failed attempts: `48433820757` (rerun attempt 2) and `48434123284` (attempt 1).
- In both runs, Linux and Windows jobs started and failed within approximately 3–4 seconds, with `steps: []`, `runner_id: 0`, and an empty runner name. No workflow step ran. This is strong evidence of a GitHub Actions runner allocation/provisioning failure, not a Go compile/test failure.
- The missing job logs and zero artifacts are consistent with failure before runner execution. Do not interpret these runs as evidence that the new test is broken or that it passes.
- Reran failed jobs for `48434123284`; attempt 2 is currently queued. Check the new attempt for non-empty steps and an assigned runner before drawing conclusions.
- Once a runner executes, inspect diagnostics and then continue with the Environment Declare/Assign ownership transaction matrix. Local Go tests have still not been run in this session.

## 2026-12-10 — Fresh CI remains failing; diagnostics unavailable

- Fresh push run `48434123284` for `43ec193` also completed with failure on both Linux Test and Windows native Automation jobs.
- Both check runs report one annotation, but the annotations endpoint is not accessible through the current GitHub integration. Job logs and uploaded artifacts are also unavailable (`total_count=0`).
- The formatting-only follow-up did not restore CI. Therefore the root cause is still unknown; do not attribute the failures solely to formatting or the new test fixture.
- Stop expanding this test area until the failure diagnostic can be obtained. Next action: inspect the check-run annotation in GitHub Actions UI or run `gofmt -l .`, `go test -count=1 ./...`, and `go vet ./...` in a repository checkout. Fix the first concrete diagnostic, then rerun CI.

## 2026-12-10 — Composite rollback fixture formatting correction

- Follow-up commit `43ec193` aligns the newly added composite rollback fixture's struct fields and multiline literal to Go formatting conventions.
- The failed run `48433820757` was rerun, but GitHub still exposed no job logs or artifacts, so its original failure cause remains unconfirmed; do not infer that formatting was the only cause.
- A fresh push workflow for `43ec193` is queued as run `48434123284`. Its result must be checked before treating the test as passing.
- No local Go test execution has been performed in this session.

## 2026-12-10 — CI follow-up for composite rollback coverage

- GitHub Actions run `48433820757` for commit `6f43668` completed with failure. Both `Windows native Automation (Go 1.23)` and `Test (Go 1.23)` jobs report failure.
- The job-log download endpoint returned a missing-blob response, and the job-step endpoint exposed no step details. The exact failing assertion/build diagnostic is therefore not available from the current Actions artifacts.
- Do not treat commit `6f43668` as validated. The next development pass must reproduce the failure with a local test run or a fresh CI attempt and inspect the exact failing job before adding more ownership behavior.
- The composite rollback test uses the runtime's documented contract that a non-nil lease returned together with a Retain error is an acquired resource and must be rolled back. Confirm the fixture compiles and the Environment cleanup sequence matches the runtime behavior when reproducing.

## 2026-12-10 — Composite Environment retain rollback integration

- Added `TestEnvironmentDeclareCompositePartialRetainRollsBackInReverseAndRetries` in `internal/interpreter/environment_pending_clone_cleanup_test.go`, commit `6f43668`.
- The test stores two object references in an Array. The first Retain succeeds; the second returns a non-nil lease together with an error, and its rollback Release fails once.
- Assertions cover both acquired leases being rolled back in reverse order (`second`, then `first`), no variable publication after failed Declare, retention of exactly one pending rollback handle, and retry releasing only the failed second lease during Environment.Close.
- Final expected release sequence is `second, first, second`; the first lease is not released twice, and Environment cleanup completes with no pending clone handles.
- Existing runtime-level transaction tests already cover lower-level partial retain behavior; this adds the missing Environment ownership/cleanup integration boundary.
- Tests have not been executed locally; CI has not yet been confirmed. Treat this as added regression coverage, not a verified pass.
- Next: add the corresponding failed composite replacement case (old value remains readable and its lease remains active), then test successful replacement where releasing the old value fails after the new value has committed.

## 2026-12-10 — Environment clone-failure publication invariants

- Strengthened `environment_pending_clone_cleanup_test.go` in commit `7911da1`.
- `TestEnvironmentDeclareRetainsFailedPartialCloneCleanup` now asserts that a failed declaration does not publish a partially retained variable (`Get` remains `ErrUnknownVariable`).
- `TestEnvironmentAssignmentRetainsFailedPartialCloneCleanup` now asserts that a failed replacement retain leaves the pre-existing cell value (`Long(1)`) readable and unchanged, while preserving the failed partial-clone cleanup handle for retry.
- Production behavior was not changed: inspection confirms `replaceOwnedValue` clones the replacement before swapping `v.value`, and failed clone cleanup is retained separately for retry.
- Tests have not been executed locally; no CI run has been confirmed for this commit.
- Next: exercise composite values where an earlier object retain succeeds and a later retain fails, asserting reverse-order rollback, exact lease counts, old cell preservation, and retryable failed rollback. Then cover successful replacement whose previous-value Release fails (new value remains committed and old cleanup remains queued).

## 2026-12-10 — Interface object-return ownership handoff coverage

- Added `TestInterfaceObjectReturnsCanBeOwnedByAnotherEnvironment` in `internal/interpreter/class_interface_identity_projection_test.go`.
- The fixture exercises both an interface-typed Property Get and an interface-typed Function return. Each returned value is stored in a separate receiving Environment, the caller's temporary result lease is released, and the receiver's two owner-token leases are checked to remain active until receiver cleanup.
- The interface contract explicitly declares the matching Property Set used to initialize the holder; the implementation uses its private `_IInterfaceReturnHolder_*` members.
- Commits: implementation/test `3a72fa0`; fixture contract correction `3db5fc2`.
- No local test execution is claimed. CI status must be inspected and usable job logs are required before considering this regression validated.
- Next: add injected retain failure during Environment declaration/replacement to verify transactional rollback and preservation of the previous cell value; then cover returned objects nested inside Variant/Array/UDT values. Do not change Context.Close semantics or claim post-owner-Context-Close object survival.

## 2026-12-10 — Environment-owned Class interface view integration

- Added `TestEnvironmentStoredClassInterfaceViewOwnsConcreteInstance` to `internal/interpreter/class_interface_identity_projection_test.go`.
- The regression crosses the actual Environment storage boundary: construct a VBA Class, project it to a typed interface view, store that view in a fresh Environment, release the construction reference, and assert the concrete Class remains alive until Environment.Close releases its owner-scoped lease.
- The test also checks the Environment owner token transitions from one active lease to closed/drained after successful cleanup.
- Commit: `5cefcb8`.
- This is integration coverage for the existing owner-aware clone path; no production implementation changed in this batch. Tests have not been executed locally and CI has not yet been inspected for this commit.
- Next: cover interface-valued Property Get / method return handoff into a different Environment, then add failure-path assertions proving a failed Environment publication rolls back the acquired Class lease without replacing the previous value. Keep cross-project post-owner-Context-Close policy unchanged until its dedicated ownership anchor design is implemented.

## 2026-12-10 — Interface projection owner-token identity coverage

- Extended `environment_owner_token_test.go`: the external interface projection test now records and asserts the exact receiving `*runtime.ObjectReferenceOwnerToken` pointer forwarded to the wrapped Host object.
- Added `TestClassInterfaceProjectionForwardsExactOwnerToken` to `class_interface_identity_projection_test.go`. It constructs a class implementing an interface, projects it to `classInterfaceView`, clones the projected reference with a receiving token, closes admission, releases the projected lease, and checks the token drains to zero.
- Follow-up test-construction correction uses the interpreter's supported `Evaluate(New ...)` path rather than a nonexistent convenience constructor.
- Commits: `4cf1569`, `1149b1a`, `e670383`.
- Tests have not been executed locally. Do not claim compilation or test success until CI job steps/logs are inspected.
- Next: verify the new class projection regression under CI; then audit owner-token forwarding for interface-return values and nested class property returns, including failure/rollback paths. Keep Context.Close admission and Environment.Close retry semantics unchanged until those tests establish the required behavior.

## 2026-12-10 — Nested UDT owner-token propagation regression

- Added `TestCloneOwnedObjectReferencesForPropagatesOwnerAcrossNestedUDTFields` in `internal/runtime/object_reference_owner_test.go`.
- The fixture contains a direct object field, a nested UDT object field, and an object nested inside an array field. The test asserts every leaf receives the exact same receiving owner-token pointer, each acquisition is counted once, and closing the cloned UDT releases all three leases.
- This extends the prior nested-Array identity test to the UDT recursion branch; no production behavior was changed because the recursive implementation already threads the token through both branches.
- Commit: `e006d7d`.
- Tests have not been executed locally; CI must provide usable job steps/logs before validation is claimed.
- Next: continue the owner-aware propagation audit through class/interface projections and Environment-owned composite mutation paths; separately decide the post-owner-Context-Close policy before changing Context disposal semantics.

## 2026-12-10 — Receiving Owner Token identity regression

- Strengthened `internal/runtime/object_reference_owner_test.go`: the owner test double records the exact token passed to `RetainObjectReferenceFor`, and `TestCloneOwnedObjectReferencesForTracksOwnerLeases` asserts pointer identity with the receiving token supplied to `CloneOwnedObjectReferencesFor`.
- This supplements lease-count assertions with an identity assertion, preventing a future recursive clone change from silently forwarding a different owner token while still balancing counts.
- Commits: implementation/test `6d797e6`; status record `434397a`.
- No local test execution is claimed. CI must provide actionable job logs before this change is considered validated.
- Next: continue the owner-aware clone propagation audit across nested UDT values and interface projections, then resolve the separately documented cross-project Class owner-Close policy before changing Context disposal semantics.

## 2026-12-10 — Owner-token admission rollback test and CI observation

- Extended `TestCloneOwnedObjectReferencesForTracksOwnerLeases` so the owner callback deliberately returns a lease even after token admission closes. The runtime must reject token registration and roll back that newly acquired lease; the test asserts the rejected acquisition is released.
- Latest push workflow for commit `0044bfd` is Run `48414002884`; both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. The job API again returned `steps=null` and `logs_url=null`, so the cause is unknown. No tests are claimed passing.
- The owner token/clone API is implemented, but the Class/Interface and Environment integration remains outstanding. Continue from the implementation note and do not claim cross-project Class Close is now pinned.

## 2026-12-10 — O2.1/O2.2 runtime owner-token foundation

- Added `internal/runtime/object_reference_owner.go`: opaque owner token, close-admission state, active lease accounting, optional `ObjectReferenceOwnerWithToken` capability, and retryable owner-wrapped leases.
- Added `CloneOwnedObjectReferencesFor(value, token)` while preserving `CloneOwnedObjectReferences(value)` and the legacy `ObjectReferenceOwner` contract.
- Threaded the token through recursive Array and UDT cloning. Owner-aware object implementations receive the receiving token; legacy owners and non-owner objects preserve the existing behavior.
- Hardened the race where token admission closes after an object retain callback but before token registration: the acquired raw lease is journaled into the existing clone rollback transaction, so a failed rollback remains retryable.
- Added focused tests for nested owner lease accounting, admission closure, idempotent close admission, and failed release retry.
- Important boundary: `classInstance` and `classInterfaceView` are not yet migrated to the optional owner-aware capability, and Environment storage call sites have not yet been migrated. Therefore this is runtime infrastructure, not yet an end-to-end cross-project Class lifetime fix.
- GitHub Actions Run `48413681923` failed on both Windows native Automation and Go 1.23 jobs, but the GitHub job API returned `steps=null` and `logs_url=null`; no source-level diagnosis or passing test claim is possible.
- Next: add focused runtime concurrency/panic tests; then integrate owner identity into `classInstance` and interface projections with a typed Context.Close blocker, followed by one Environment storage path.

## 2026-12-10 — Owner-aware Variant clone boundary traced (O1 follow-up)

- Traced `internal/runtime/variant.go`: `ObjectReferenceOwner` currently accepts no owner identity; `CloneOwnedObjectReferences` invokes the unqualified `RetainObjectReference` for every owned object leaf; the resulting lease is stored on the Variant leaf and later released by `CloseOwnedObjectReferences`.
- Confirmed `Variant.Clone` intentionally clears owned-reference lease metadata, while `CloneOwnedObjectReferences` is the explicit owned clone path. The new owner identity must therefore enter the recursive owned-clone transaction, not ordinary shallow Variant.Clone.
- Added `docs/OWNER_AWARE_VARIANT_CLONE_DESIGN_2026-12-10.md`, defining a backward-compatible optional owner-aware capability, owner-aware clone entry point, migration families, owner token lifecycle, and regression gates.
- No runtime code was changed: the owner identity must be supplied by each actual storage/cleanup owner; guessing it at the Class instance would misattribute references.
- Next: implement the owner-token primitive and a focused owner-aware leaf-clone transaction test in `internal/runtime`, preserving the legacy path; then migrate one Environment storage path end-to-end before broad call-site migration.

## 2026-12-10 — Class ownership edge inventory (O1)

- Traced the current ownership edges across Context registry, generic Variant clone leases, interface projections, referenced Class construction, cross-project calls, and Context.Close disposal.
- Confirmed the generic `classInstance.references` count cannot identify external owners: it is acquired by the runtime's unqualified owned-object clone protocol and does not carry consuming Context identity.
- Confirmed referenced Class construction holds caller/target operation leases only during construction/projection; those operation leases end when the factory returns and are not a returned-object lifetime anchor.
- Confirmed Context.Close still owns the registered-instance disposal obligation and blocks dependent environment teardown while an instance remains registered.
- Added `docs/CLASS_OWNERSHIP_EDGE_INVENTORY_2026-12-10.md` with source evidence, policy alternatives, a safe owner-aware lease boundary, and a regression matrix.
- No runtime behavior was changed in this batch: adding a counter only to `classInstance` would miss references because generic Variant clones do not identify the consuming Context. No test result is claimed.
- Next: trace the generic runtime clone/Variant storage call graph and design the owner identity propagation API before implementing external-owner accounting.

## 2026-12-10 — Cross-project Class object ownership boundary

- Recorded the unresolved distinction between Context-internal Variant/Environment ownership and externally retained Class references.
- The existing interface/Host wrapper leases preserve ownership at projection boundaries, but do not make a Class instance independently executable after its declaring EvaluationContext closes.
- Added a staged handoff covering ownership-edge inventory, explicit external-owner contract, linearizable teardown/release transitions, retryable cleanup, and cross-project/race regression coverage.
- No speculative change was made to generic Class reference counting or Context.Close disposal policy.
- Latest observed push workflow for `9c75911` (`48411857828`) reports both Go 1.23 jobs failed with `steps=null` and `logs_url=null`; no source-level test failure can be diagnosed from that run. No local Go test result is claimed.
- Next implementation gate: inventory the concrete retain/release call sites and select/document the post-owner-Close policy before introducing a separate external ownership token.

## 2026-12-10 — External Automation clone concurrent-close coverage

- Added `TestExternalInterfaceCloneLeaseSerializesConcurrentClose`: the first Close blocks inside Host cleanup while a second goroutine attempts to close the same lease; the second call must not complete until the first finishes, and the Host clone's Close callback must execute exactly once.
- This exercises the mutex-protected `externalInterfaceCloneLease.Close` path added in the previous iteration, complementing retry-after-failure and idempotency coverage.
- Reconfirmed from `EvaluationContext.Close` and `classInstance.RetainObjectReference` that Context teardown currently explicitly disposes registered instances; generic `references` is not a safe external-reference count because the same field is used by ordinary owned Variant clones. No speculative ownership-anchor change was made.
- No local Go test result is claimed.

## 2026-12-10 — External Automation clone lease retry safety

- `externalInterfaceCloneLease.Close` is now serialized with a mutex. Concurrent callers cannot race the lease's closed state or issue duplicate Host `Close` calls.
- Failed Host clone cleanup leaves the lease open and retryable; a successful retry marks it closed, and later closes are idempotent.
- Added `TestExternalInterfaceCloneLeaseRetriesFailedClose` to verify failure → retry success → idempotent close.
- This is a targeted hardening of the legacy Automation clone fallback. It does not establish an independent owner anchor for VBA Class instances and does not change `EvaluationContext.Close` semantics. Cross-project class lifetime remains unresolved; do not infer that the current generic reference count distinguishes internal and external ownership.
- No local Go test result is claimed.

## 2026-12-10 — External interface ownership compatibility

- `externalInterfaceView.RetainObjectReference` now forwards the modern `runtime.ObjectReferenceOwner` lease contract when available.
- If the wrapped Host instead implements the legacy `CloneAutomationObjectReference` contract, the view creates a compatibility clone and returns a lease that closes that clone. This is necessary because the wrapper's new ObjectReferenceOwner method otherwise masks the runtime's legacy clone fallback.
- Hosts implementing neither contract retain borrowed-reference behavior through a no-op lease.
- Tests cover modern lease forwarding, legacy Automation clone/close, and borrowed Host compatibility.
- This does not solve owner-Context shutdown semantics for externally retained VBA Class instances. The context currently owns a registry of instances and unconditionally attempts disposal during Close; a correct solution still needs an explicit distinction between Context-internal references and cross-project ownership, without allowing internal environment references to block teardown.
- No local Go test result is claimed. CI job step/log metadata remains unavailable in the latest observed runs.

## 2026-12-10 — External Interface View ownership forwarding

- `externalInterfaceView` now implements `runtime.ObjectReferenceOwner`. When the wrapped Host object implements the ownership contract, the projected interface retains/releases the Host's original lease instead of becoming an untracked wrapper.
- For borrowed Host objects without an ownership contract, the view returns a no-op lease to preserve the existing borrowed-reference behavior; it does not claim to manufacture Host ownership.
- Added tests for retain/release forwarding and backward compatibility with borrowed Host objects.
- This is distinct from the remaining Context ownership policy: an object tied to a closed `EvaluationContext` is not made independently executable by this wrapper lease.
- No local Go test result is claimed. CI results must be checked for actual job steps/logs; previous runs frequently returned empty step metadata.

## 2026-12-10 — Class Interface View object-reference ownership

- `classInterfaceView` now implements `runtime.ObjectReferenceOwner` by delegating `RetainObjectReference` to its concrete `classInstance`. The interface wrapper is a static-type projection, not a separately owned VBA object.
- This closes an ownership gap in `runtime.CloneOwnedObjectReferences`: storing/cloning an interface view now acquires a real lease on the underlying Class instance, and `CloseOwnedObjectReferences` releases that lease through the existing retryable disposal path.
- Added `TestClassInterfaceViewRetainsConcreteInstanceForOwnedVariantClones` to assert that an owned clone increments the concrete instance reference count, interface dispatch remains valid while leased, and releasing the clone disposes the final reference exactly once.
- This change does not yet change the policy that `EvaluationContext.Close` tears down instances owned by that Context; independent survival beyond owner-Context closure remains a separate ownership-policy design question.
- CI runs for this branch have repeatedly reported failures with empty or missing job step/log payloads. No local Go test result is claimed.

## 2026-12-10 — Referenced Class and Interface construction lease

- `NewReferencedClassInstance` now acquires operation leases on both the caller and the declaring project before resolving and reading the target Class definition. The target lease spans instance registration, field initialization, and `Class_Initialize`.
- `NewReferencedClassInterface` now keeps both contexts leased across construction, declaring-project interface-contract lookup, implementation validation, and interface-view projection. Previously the class factory returned before the contract lookup, leaving a teardown race in that gap.
- Extracted `newReferencedClassInstanceInTarget` so the public Class factory and Interface factory share the same definition validation without dropping the target lease between construction and projection.
- Added `TestReferencedClassInterfaceConstructionRetainsCallerAndOwnerContexts`, which blocks `Class_Initialize` and verifies Close cannot tear down either Context until construction and projection finish.
- Latest Actions run `48393829137` still reports both jobs failed with empty step lists. The job log download returned an expired/missing artifact, so there is no actionable test output. No local Go test, race, or vet result is claimed.

## 2026-12-10 — Cross-project invocation admission

- `InvokePublicProcedure` now obtains an external operation lease before entering the public project-call bridge.
- `invokePublicProcedureWithParent` holds an internal operation lease for the complete target-side procedure lookup, argument binding, activation, execution, and result handoff. This closes the gap between a successful `ensureOpen` check and a concurrent `EvaluationContext.Close`.
- `InvokeReferencedPublicProcedurePath` now holds an external lease on the caller and the referenced target for the complete cross-project handoff.
- Added `TestReferencedPublicProcedureHoldsBothContextOperationLeases`: a blocked ByRef read proves neither caller nor target can tear down while the referenced call is in flight; both close successfully after the call exits.
- Validation remains unconfirmed: the latest Actions run (`48393212862`) reports failure for both jobs but provides no steps/logs. No local Go test execution is available in this session; do not treat the CI status as a code-level test result.

## 2026-12-10 — VariableReference acquisition lifecycle lease

- `ReferenceVariable` and `ReferenceModuleVariable` now acquire an external EvaluationContext operation lease before traversing context-owned variable/module storage. This prevents `Close` from sealing and tearing down the context while a public reference-acquisition call is in flight.
- The lease is released on every return path. A regression verifies both APIs reject acquisition after Context.Close; a companion test verifies completed acquisition does not leave a lease that blocks Close.
- Validation is pending. No local test execution or passing CI result is claimed.

## 2026-12-10 — Exact caller object identity after Class panic

- Extended `TestClassInvocationPanicRestoresFrameAndReleasesInvocationLease` with a second live Class instance as the caller's `currentObject` sentinel.
- After the nested member panic, the test now resolves the restored object and compares its identity with the exact original sentinel. This closes the previous gap where checking only `Variant.Kind()` could accept restoration of the wrong object.
- The sentinel reference is explicitly released after restoring the test's original `currentObject`.
- Test execution remains unverified; no successful local or CI result is claimed.

## 2026-12-10 — Nested Class panic restores a live caller frame

- Strengthened `TestClassInvocationPanicRestoresFrameAndReleasesInvocationLease`: it now seeds a live outer `ProjectExecutionCoordinator` frame, non-nil Static-local environment, procedure-static flag, non-zero call/Execute depths, and a caller error frame before invoking the Class member that panics.
- After recovery the test checks exact restoration and verifies the coordinator still contains only the outer caller frame. It then explicitly releases that test-owned frame before closing the context.
- This validates nested panic unwinding against a non-empty caller state; it does not claim concurrent execution safety for a shared EvaluationContext.
- Test execution remains unverified; no local runner is available in this workflow and recent GitHub Actions runs report failure without retrievable job logs.

## 2026-12-10 — Class invocation panic frame audit

- Strengthened `TestClassInvocationPanicRestoresFrameAndReleasesInvocationLease` to assert that panic unwinding restores `currentStaticLocals`, `currentProcedureStatic`, `activeProjectFrame`, `callDepth`, `executeDepth`, and every caller `callStack` frame in addition to the previously checked Variables/procedure/options/module/object state.
- This is a regression guard for the existing save/restore boundary; it does not claim that one EvaluationContext supports concurrent independent executions. The mutable interpreter frame remains context-scoped and needs explicit isolation before that guarantee can be made.
- No local test execution was available in this GitHub-only workflow. Latest GitHub Actions rerun remains failed; logs/artifacts were not retrievable, so test status is unverified.

## 2026-12-10 — Active ancestry validation

- Hardened `snapshotFor` to validate the selected leaf and every ancestor against the coordinator's active token set while holding the coordinator mutex. A stale token or partially unwound ancestry now yields no call stack instead of misleading diagnostics.
- Added `TestProjectExecutionCoordinatorRejectsStaleParentAndSnapshotTokens` for stale-parent admission and stale-lineage snapshots.
- The coordinator-wide `snapshot()` remains a diagnostic helper for cleanup assertions; runtime error construction uses only `snapshotFor`.

## 2026-12-10 — Project error-frame lineage isolation

- Replaced implicit coordinator-wide error snapshots at execution fault sites with `snapshotFor(activeFrame)`, which follows immutable parent tokens and returns only the current invocation's root-to-leaf ancestry.
- `EvaluationContext` now keeps its active project frame locally. Same-context nested calls inherit it, and source-level plus host-facing referenced-project calls pass it explicitly to the target project.
- Coordinator admission rejects a parent token that is no longer active. The global `snapshot()` remains available only for coordinator-wide diagnostics/cleanup assertions; it is no longer used to build a VBA error's call stack.
- Added regression coverage for interleaved unrelated roots, nested source-level calls, and host-facing referenced public procedure calls.
- Tests have not been executed locally. GitHub Actions currently reports failures, and job-log downloads return BlobNotFound; no test pass is claimed.

## 2026-12-10 — Exact project execution frame release

- Replaced coordinator frame values with per-invocation `projectExecutionFrame` tokens. `enter` returns the token and `leave` removes only that exact active entry; out-of-order concurrent completion no longer truncates another invocation's frame or decrements its depth.
- Updated `invokeProcedureDeclaration` to defer release of the returned token immediately after admission, preserving the earlier fix for Static Environment setup failures.
- Updated the shared call-depth test and added `TestProjectExecutionCoordinatorRemovesTheExactConcurrentFrame` to exercise first-entered/first-exited interleaving while another frame remains active.
- Commits: `2f4d32e5` (coordinator token), `bf0dac19` (call-site integration), `16d41c1f` (regression test), `c79a1439` (comment cleanup).
- Tests have not been executed locally. The latest observed GitHub Actions runs remain failed and their logs have not been made available; no test pass is claimed.

## 2026-12-10 — Coordinator reservation cleanup on activation setup failure

- Fixed `invokeProcedureDeclaration`: after `projectExecution.enter` succeeds, the matching `leave` is now deferred immediately. Previously, errors from `procedureStaticEnvironment` or `frame.attachToParent` returned before the inner execution defer was installed, leaking coordinator depth and potentially leaving the project-reference graph permanently appearing active.
- Added `TestProcedureStaticEnvironmentFailureReleasesCoordinatorReservation`, which closes the module Static parent to force setup failure and asserts coordinator depth, context call depth, and call stack are restored.
- Commits: `d39396e8` (fix), `e8dd84cb` (regression test).
- Tests have not been executed in this environment. Recent GitHub Actions runs are failing, while job log retrieval is unavailable (`BlobNotFound`); no pass is claimed.

## 2026-12-10 — Host invocation admission panic-unwind coverage

- Added TestHostProcedureInvocationAdmissionIsReleasedAfterHostPanic. A Host ByRef Read callback panics on the first invocation; the test verifies panic propagation, atomic admission release during defer unwinding, and successful reuse of the same EvaluationContext for a subsequent invocation.
- This complements TestHostProcedureInvocationAdmissionIsConcurrencySafe, which verifies a second goroutine is rejected while the first invocation is blocked in the Host callback.
- Commit: `d2702f35`.
- CI for recent commits has reported failed workflow runs, but the GitHub Actions log endpoint returned BlobNotFound and step summaries were empty. No test or race-detector pass is claimed; investigate the runner/workflow failure once logs become available.

## 2026-12-10 — Atomic Host procedure invocation admission

- Replaced EvaluationContext.hostArgumentInvocationActive's unsynchronized bool with atomic.Bool and use CompareAndSwap/Store at the Host procedure invocation boundary.
- This preserves the existing single-active-invocation contract (including reentrant rejection) while removing a data race when independent goroutines enter the public Host procedure API concurrently.
- Added TestHostProcedureInvocationAdmissionIsConcurrencySafe, which blocks the first call inside Host ByRef Read and verifies a concurrent second call is rejected before it can enter the same invocation pipeline.
- Commits: `3823a7a4` (atomic field), `29364443` (CAS admission), `5023314a` (concurrency regression), `f0406b5d` (test assertion correction).
- Tests and race detector have not been executed in this environment; verify CI before treating the change as validated.

## 2026-12-10 — External dispatch revision callback lifecycle

- Fixed variable.currentDispatchRevision to acquire the owning EvaluationContext operation lease before invoking externalDispatchRevision. The previous implementation only checked ensureOpen, leaving a race with Close for direct revision reads outside currentDispatchSnapshot.
- Added TestContextCloseRejectsActiveExternalDispatchRevisionCallback: a blocked Host revision callback keeps Close retryable, does not seal the Context, and allows teardown after the callback releases.
- Commits: `a365960f` (fix), `5ea52563` (regression test).
- CI for the preceding proxy-write test was observed as failed, but job step details and logs were unavailable from the Actions API; do not interpret this as a Go test failure. The new commit's CI must be checked separately.

## 2026-12-10 — Ownerless proxy write admission regression

- Added a deterministic blocked ownerless proxy-write regression alongside the existing blocked-read and nested reentrant-read cases.
- The test proves EvaluationContext.Close rejects teardown while a writeValue Host callback is active, leaves the Context admission state open, and succeeds after the callback releases its operation lease.
- This complements the existing currentValue coverage and directly exercises the assignValue lease boundary.
- Commits: `4c13541f` (test), `8aa20ef7` (import), `192204fe` (formatting).
- Validation is not claimed: the repository has not been built locally, and GitHub Actions runner startup/log availability remains unresolved.

## 2026-12-10 — EvaluationContext proxy operation leases

- Added a Context operation admission counter protected by `operationMu`. Proxy operations are counted, not serialized, so nested/reentrant Host callbacks remain allowed.
- Ownerless proxy cell reads, writes, dispatch snapshots, and staged alias publication now acquire/release a Context operation lease.
- `EvaluationContext.Close` atomically seals new operation admission. If a proxy callback is still active, Close returns `ErrEvaluationContextCloseReentrant` without setting the Context closing state; callers may retry after the operation returns. It never blocks waiting for a Host callback.
- Added tests for Close racing a blocked ownerless proxy read and for nested reentrant proxy reads.
- Commits: `40e6fef161e3c98ed782be5657c7d60c8c50a6d0` (operation counter), `52f3aa7d1976e1053b649ea0f6584922c1d25d7a` (Close admission seal), `440592c249100cd7d37b5e5bf11aae8f5eda134b` (cell integration), `c2479dc7b17de4b5b9090f826d4912bb5186298a` (tests).
- Important scope: this lease protects operations routed through `variable` proxy-cell entry points. Direct Host adapter calls elsewhere must still be audited for an equivalent lease or a stronger enclosing execution/instance admission.
- CI validation remains unavailable; the test commit has not been reported as passing.

## 2026-12-10 — Staged ByRef alias publication synchronization

- Audited ownerless proxy cells: class member proxies are guarded by the class instance's `beginInvocation/endInvocation` and disposal admission; context-attached external proxies reject operations once `EvaluationContext.ensureOpen` sees teardown. This is distinct from Environment-owned cells and does not justify assigning a fake Environment owner to every proxy.
- Found a concrete cell-level race in staged Host ByRef alias publication: `publishStagedAliasSnapshot` wrote `v.value` without `accessMu`, while read/write paths use that lock.
- Publication now uses non-blocking `accessMu.TryLock` and returns `ErrVariableBusy` on contention.
- Staged write callbacks now skip the initiating cell (its `assignValue` already owns the lock) and propagate failures from publishing to sibling alias cells instead of silently discarding them.
- Added `TestStagedAliasPublicationDoesNotRaceVariableAccess`.
- Commits: `08d6ce64f43564912e76df575c3a5d844062b094` (cell lock), `c824f10ef1280b4524b2e9cce20c513e0234ff84` (callback propagation), `95cfc52232497d37c8a37cb61bdc6112877f2a8e` (regression test).
- Remaining audit: ownerless external proxies rely on context-level admission checks but do not yet have a universal active-operation lease spanning the gap between `ensureOpen` and a Host callback. Class-instance member proxies additionally hold instance invocation leases. Evaluate a context-wide non-blocking operation lease before changing callback semantics.
- CI runner startup remains unverified; no test pass is claimed.

## 2026-12-10 — Direct cell access owner leases

- Closed the project-reference pre-bind read gap at the cell boundary: `variable.currentValue` and `variable.assignValue` now acquire a non-blocking read lease from `ownerEnvironment` when one exists, even when called through a retained internal cell pointer rather than `Environment.Get/Assign`.
- This protects the argument snapshot/refresh before a procedure frame has installed its ByRef alias. If owner teardown wins admission first, direct access returns `ErrEnvironmentClosing` or `ErrEnvironmentClosed`; if cell access wins, owner Close cannot pass its exclusive lifecycle transition until the operation finishes.
- Cells without an Environment owner (temporary Host/class/proxy cells) continue to rely on their existing EvaluationContext/class-instance lifecycle guards; those paths remain a separate audit item.
- Added `TestDirectVariableCellAccessRequiresOwnerLifecycleLease` for direct read/write attempts during owner transition and after Close.
- Code commit: `b89a320137f5907c5e55fa77cabad531f26ce647`. Test commit: `f72e3ca22b8e67512d10f614ad13ce4bccaecde2`.
- Validation is still pending; GitHub Actions has repeatedly failed before runner steps/logs appear. Do not treat this as a passing test run.

## 2026-12-10 — ByRef binding-path audit and retry coverage

- Audited the procedure activation path: `invokeProcedureDeclaration` installs retained ByRef argument cells through `frame.BindReference`, so ordinary VBA procedure ByRef parameters enter the owner/borrower registry rather than bypassing it.
- Project-level `VariableReference` arguments also flow through the same procedure activation binding for ByRef parameters. ParamArray references are read as values and do not remain aliases.
- Added a regression test with two aliases from one borrower to two cells in the same owner. It verifies the dependency is Environment-scoped (one registration), survives a failed borrower Close, and is removed only after a successful retry.
- Test commit: `c8db36d4d8268227a0fd22098c6bfa2419a59665`.
- Remaining edge to investigate: project `VariableReference` reads happen before the callee frame registers its ByRef alias. A caller-context teardown racing that pre-bind read needs an explicit acquisition lease or an atomic reference-admission helper. The cell owner dependency protects the retained callee alias after binding, not necessarily the argument-evaluation-to-bind interval.
- CI remains unverified; previous workflow jobs terminate without runner steps/logs.

## 2026-12-10 — Cross-Environment ByRef lifetime dependencies

- Added an owner-side borrower registry protected by the existing Environment relationship mutex.
- `BindReference` now registers the borrowing Environment while holding the owner's lifecycle read lease. Duplicate-name rejection occurs before registration, preventing leaked dependencies on failed binds.
- Owner `Close` refuses teardown with `ErrEnvironmentCleanupPending` while any registered borrower has not completed teardown.
- A borrower releases owner registrations only after its own Close has completed successfully. Failed/retryable cleanup therefore continues to keep borrowed cells alive.
- Added regression tests for owner-close rejection, successful borrower-then-owner teardown, and duplicate-bind registration rollback.
- Code commits: `48170b408398654df090966919b251fc656e9467`, `da9c69b7ecf4c33e19bd11688698e305f912ef5c`. Tests: `e9e51917dc4d5da476a63503853aa937c193b302`.
- Remaining audit: alias registrations currently model Environment-level borrowing (one dependency per borrower/owner pair), not individual alias counts. This is sufficient while bindings are immutable until Environment.Close; any future unbind/rebind API must update the registry transactionally. Direct internal cell pointer retention outside BindReference also needs auditing.
- CI validation pending; previous runs fail before producing runner steps/logs, so do not infer a code failure or a pass.

## 2026-12-10 — Variable-cell access serialization

- Added `variable.accessMu sync.RWMutex` to separate cell-value safety from Environment lifetime safety.
- `currentValue` uses `TryRLock`; `assignValue` uses `TryLock`. Concurrent access to the same cell is rejected with the new `ErrVariableBusy` instead of racing over the Variant, ownership flags, cleanup queues, or proxy callbacks.
- Try-lock behavior is intentional: Host/Proxy callbacks can re-enter the same cell. A blocking mutex could deadlock; a busy error makes the contention explicit.
- Added deterministic tests for a blocked read callback versus Assign and a blocked write callback versus Get.
- Code commit: `f19b3f7975c54bb982168cb5c41760013b281ead`. Test commit: `52682a976064ce3d890a60723fb3e44aa5e0d45a`.
- Important remaining ownership issue: a ByRef alias in a different Environment borrows a cell whose owner may close independently. The cell mutex serializes cell operations, but it does not yet register a lifetime dependency between alias Environment and owner Environment. This must be addressed before claiming cross-scope alias teardown is race-safe.
- Validation remains pending; no local Go runtime is available through the GitHub connector. CI runner dispatch/log issue persists.

## Follow-up correction — serialize declaration mutations

The declaration APIs mutate shared `values`/`order` maps or declaration metadata. A shared read lease would protect them from Close but would still permit two concurrent declarations to mutate the same map. The five mutating declaration APIs therefore use an exclusive non-blocking dispatch lease (`TryLock`), matching `BindReference`; `IsDeclaredVariant` remains a read lease. This serializes declaration mutations against each other and against Get/Assign/Close, while preserving the non-blocking reentrancy behavior.

- Correction commit: `f1406550741856d8f28ca6d04b872d97869df271`.
- The prior CI run `48372943650` failed on both jobs before any runner was assigned: both jobs report empty steps, runner_id=0, and complete within 2–3 seconds. Job logs return BlobNotFound and the run has no artifacts. The workflow itself is active. This is not evidence of a Go test failure; CI infrastructure/dispatch remains unresolved.

## 2026-12-10 — Declaration and metadata lifecycle leases

- Added non-blocking lifecycle read leases to `Declare`, `DeclareTyped`, `DeclareUserDefinedType`, `DeclareVariant`, `DeclareFixedLengthString`, and `IsDeclaredVariant`.
- UDT and Variant declaration metadata is now committed while the same lease protects the cell; this closes the prior gap between inserting a variable and setting its declaration metadata.
- Added `TestEnvironmentDeclarationAndMetadataAPIsRespectLifecycleLease`: each API is checked while the exclusive lifecycle lock is held and after Close.
- Code commit: `89936d21fb0c308718e94ec3e9de577bc4e72ec9`. Test commit: `5d369839a9f6a44456eaf20dc0ce341bd8f12389`.
- Validation remains pending; the preceding commits had no workflow run returned by the repository workflow query.

## 2026-12-10 — Environment read/assignment lifetime leases

- Added a non-blocking `dispatchMu.TryRLock` lease to `Get` and `Assign`. The lease spans proxy/Host callbacks, preventing scope teardown from releasing owned values while a read or write is in flight. Reentrant Close remains non-blocking and returns `ErrEnvironmentClosing`.
- Reworked `GetOwned` to retain the lease through the independent object-reference clone. Previously it called `Get`, released the read lease, and only then cloned; Close could release the source references in that gap.
- Added `TestEnvironmentGetAndAssignHoldLifecycleReadLease`, which blocks inside a proxy read, verifies Close is rejected while the read lease is active, then verifies normal teardown and expired-scope errors.
- Code commits: `a51f832cd84b866179b92a065e718188968263a9` (Get/Assign lease), `bb87f558ec67b66789b77f54b085efa420987b8d` (GetOwned snapshot lease). Test commit: `0d51f2498d939275b1cfdc94d0a01bb05f8c375d`.
- No workflow run has yet been returned for the newest commits. The previous CI run failed on both platforms and the available API returned no logs/artifacts; do not mark these changes verified.
- Next: apply the same lifetime discipline to public metadata/declaration APIs where they race with Close, then validate with the full Go 1.23 and race suites.

## CI follow-up — Environment API guard test commit

- GitHub Actions run `48371624608` for test commit `8d2d6a8745734d67dfeaa13d9d6d5fdcdc202d32` completed with failure in both Go 1.23 jobs.
- Retried failed jobs once; the retry also failed within seconds. GitHub returned no job steps, no downloadable logs, and no artifacts through the available endpoints, so the failure cause cannot be attributed to compilation, tests, formatting, or runner setup.
- Treat the new regression tests and implementation as **not CI-verified**. Before claiming validation, obtain the actual annotations/logs or run `gofmt`, focused `go test`, full `go test ./...`, `go test -race ./...`, and `go vet ./...` in a working checkout.
- Run: https://github.com/jilieryuyi/go-vba/actions/runs/48371624608

## 2026-12-10 — Rejected child public API admission guards

- Audited public/read paths on the legacy rejected-child Environment returned when parent admission fails.
- Fixed `BindReference`, `Get`, `Assign`, `localCell`, and `findVariable` to preserve `ErrEnvironmentParentClosed` rather than returning inconsistent errors or exposing ordinary lookup behavior.
- `DeclareFixedLengthString`, `IsDeclaredVariant`, and `GetOwned` inherit the same guard through existing helper paths; declaration entry points using `declare` already had the guard.
- Added `TestRejectedLegacyChildPreservesAdmissionErrorAcrossPublicAPIs` to verify binding, reads, writes, metadata lookup, and fixed-length declaration.
- Code commit: `99c6b148b8099272149d903989b4f6c9729493ba`; test commit: `a6761f5c1ac4a56d4eed947136266ed56d4a81ad`; test API/import correction: `8d2d6a8745734d67dfeaa13d9d6d5fdcdc202d32`.
- No GitHub Actions run was returned for the latest test commit. Tests remain unverified; run focused lifecycle tests, full Go 1.23 suite, and race tests.
- Next: inspect Environment operations that retain cells across callbacks and add lifetime guards without changing the non-blocking reentrancy contract.

## 2026-12-10 — Legacy child constructor admission after failed parent Close

- Added `TestLegacyChildConstructorReturnsInertScopeAfterFailedParentClose` to `internal/interpreter/environment_parent_failed_close_admission_test.go`.
- It injects a one-shot parent-owned Host Release failure, then exercises the legacy non-error-returning `NewChildEnvironment` constructor while the parent is closing but retryable.
- The rejected child must be inert: `Declare` and `Close` both preserve `ErrEnvironmentParentClosed`; it must not enter the parent's child registry or retry the parent's Host cleanup. The parent retains and completes its own retry.
- Test commit: `24b7d236940779e8279f2c504f7b1ccdf6827082`; documentation commit: `c8ae9b8722cadd4f7e1e79d5c00d92a9e519ddd6`.
- No push workflow run was returned for the test commit. No local Go test execution is claimed; this regression is unverified.
- Next: run the failed-close checked/legacy constructor tests with parent-child retry and creation-race tests under Go 1.23 and `go test -race`; then audit every public Environment constructor and binding API for consistent expired-scope behavior. Do not broaden concurrency guarantees beyond the current lifecycle locking contract.

## 2026-12-09 — Context Close with active Class invocation

- Added `internal/interpreter/context_close_active_class_invocation_test.go`, test `TestEvaluationContextCloseRetainsClassWhileInvocationLeaseIsActive`.
- It constructs a real class instance, holds an invocation lease, calls `ctx.Close()`, checks `ErrClassInstanceCleanupPending` plus `ErrClassInstanceInvocationsInProgress`, and confirms the context remains closing/not-closed, the instance remains registered/not-disposed, and `ensureOpen` rejects new work. Releasing the invocation lease allows a subsequent Close to complete.
- Commit: `3745f507`.
- CI run `48293040805`: both Go 1.23 jobs failed; job records expose no steps/log URLs and log download returns BlobNotFound. Root cause unknown; no local test run is claimed.
- Next: test the complete Host ByRef invocation lifecycle against context teardown, especially outer class invocation lease + Host argument leases + writeback/cleanup handoff. Keep the existing contract that EvaluationContext lifecycle APIs require serialized access; do not pretend arbitrary concurrent Context.Close and evaluation are race-safe.

## 2026-12-09 — Multiple Class Member Lease release failures

- Added `TestHostClassInvocationAggregatesMultipleLeaseReleaseFailures` in `internal/interpreter/class_runtime_test.go`.
- It exercises two distinct Host ByRef locations whose release callbacks both fail on the first attempt. It checks that both writes remain committed, `HostArgumentLeaseReleaseError.WritesCommitted` is true, both leases remain outstanding, and the single retained cleanup closure retries both successfully through `EvaluationContext.Close`.
- Commit: `8a659a21`. No workflow run is currently associated with this commit and local Go tests have not been run.
- Next focus: inspect EvaluationContext shutdown admission/active invocation accounting and add a deterministic race regression for Close versus an in-flight Class Member call. Avoid introducing synchronization changes until the current ownership and lock ordering are understood.

## 2026-12-09 — Lease release callback panic coverage

- Reviewed `internal/interpreter/host_argument_lease.go`: `callHostLeaseRelease` catches callback panics and returns `hostLeaseCallbackError`; when the panic payload is an error, it remains discoverable through `errors.Is`. The common release loop continues through all leases, retains failed callbacks, and retries only outstanding obligations.
- Added `TestHostClassInvocationRetainsPanicFromLeaseReleaseCallback` using a callback that panics on the first release attempt and succeeds on retry. It checks the panic payload in the returned error chain, `WritesCommitted=true`, committed ByRef value, pending cleanup, and successful `Context.Close`.
- Commit: `1f2908f2`. No workflow run is currently associated with this commit; the preceding run `48291832907` failed both Go 1.23 jobs with no steps/log URLs. Local tests remain unexecuted.
- Next: compare Host Procedure and Class Member cleanup defers and add any missing parity tests before extracting a shared cleanup coordinator.

## 2026-12-09 — Class Member panic/error cleanup parity

- Class Member's deferred Lease cleanup now calls `recover()` before release. If the VBA/adapter operation panicked and release also fails, it re-panics with `HostArgumentInvocationPanicError`, preserving the original panic payload in `Value` and exposing `HostArgumentLeaseReleaseError` as `CleanupError`. If release succeeds, the original panic is re-thrown unchanged.
- Added `TestHostClassInvocationPreservesPanicWhenLeaseReleaseAlsoFails`: a Host ByRef read panics after lease acquisition; one release attempt fails; the wrapper exposes both the original panic and cleanup error; `Context.Close` retries successfully.
- Added `TestHostClassInvocationJoinsVBAErrorWithLeaseReleaseFailure`: `Err.Raise` and a release failure are both discoverable, with `WritesCommitted=false`.
- Commits: `80acb03b` (runtime parity), `3851b979` (panic regression), `64c78f88` (event sink fix), `a9a56399` (VBA error regression).
- CI workflow `48291832907` failed in both Go 1.23 jobs, but job records expose no steps or log URLs. No local tests have been run; do not claim compilation or test success.
- Next: test and harden panic raised by the Lease release callback itself. Current deferred code assumes `releaseLeases()` returns an error; a panic from a release callback could interrupt cleanup retention and mask an already-active panic. Inspect the shared release loop and add panic-safe aggregation before further consolidation.

## CI follow-up — Class Member Lease release error propagation

- Test commit `fa9e4aec` triggered workflow `48291181099`; both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` concluded failure.
- Job records again expose `steps=null` and `logs_url=null`; querying job steps returns empty arrays. There is no actionable compiler/test output, so this does not identify whether the failure is source-related or runner/infrastructure-related.
- Local Go tests remain unexecuted. Treat the new Class Member release-error regression and named-return refactor as unverified until a usable runner or local Go environment is available.

## 2026-12-09 — Class Member Lease release error propagation

- `classInstance.invokeNamedProcedure` now has named return values; the deferred Lease release joins a `HostArgumentLeaseReleaseError` into the invocation result instead of silently retaining the retry closure.
- `hostWritesCommitted` becomes true only after the entire staged-write loop completes, matching Host Procedure semantics. A release failure after successful ByRef publication therefore reports `WritesCommitted=true`; an invocation error or failed write path does not falsely claim a completed commit.
- Added `TestHostClassInvocationSurfacesLeaseReleaseFailure` in `class_runtime_test.go`: confirms ByRef value 11 remains committed, the error supports `errors.As` and `errors.Is`, pending cleanup is retained, and `Context.Close` retries release successfully.
- Commits: `d33d82ee` (error propagation), `d1d958bc` (commit-state tracking), `fa9e4aec` (regression), `cf62f8e8` (named result assignment correction).
- CI for this latest batch has not yet appeared in the commit-run lookup; previous runs remain non-diagnostic (failed jobs with no steps/log URLs). No local Go tests were executed. Do not claim compilation/test success.
- Next: add coverage for Lease release failure combined with VBA error/panic and ensure `errors.Join` preserves both failure chains; then validate exact cleanup ownership when Context.Close races with an active invocation.

## 2026-12-09 — Shared Host lease acquisition ownership

- Added `acquireHostArgumentLeasesForContext` in `internal/interpreter/host_argument_lease.go`. It centralizes retention of retryable cleanup returned alongside acquisition errors and transfer of cleanup closures from `HostArgumentLeaseAcquirePanicError` into the owning EvaluationContext.
- Both `host_procedure.go` and `class_runtime.go` now call this helper. The refactor deliberately does not merge staging, Host array metadata, write-back/rollback, or release-result policy; those paths have materially different semantics and should only be unified after dedicated tests.
- Corrected `TestHostClassInvocationRetainsLeaseCleanupWhenLaterAcquirePanics`: expected events now include the initial failed release and the Context.Close retry in order; the test checks that the class procedure did not mutate Host storage after acquisition aborted.
- Commits: `8986a07c` (test assertion), `4b97d363` (helper), `d3263e9a` and `b4eaf477` (call-site migration), `a3cebf65` (formatting).
- CI run `48290630571` for `b4eaf477` failed in both Go 1.23 jobs, but job records contain `steps=null` and `logs_url=null`; no diagnostic logs are available. No local Go tests were executed. Do not claim compilation or test success.
- Next: obtain actionable runner output; add a regression for ordinary acquisition errors with partial cleanup failure; then review Class Member release errors, which currently retain failed cleanup for retry but do not surface the release error in the immediate invocation result in the same way as Host Procedure calls.

## CI follow-up — class lease acquire-panic regression

- Test commit `c74b066e` triggered workflow `48290074198`; both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` concluded failure.
- Job records expose `steps: null` and `logs_url: null`; direct log retrieval for both jobs returned `BlobNotFound`. No source-level diagnosis is possible from this run.
- Do not infer a test failure or claim success. Local Go tests have not been run. Obtain actionable runner output before changing implementation based on CI.
- Latest code change remains the class-specific retained-cleanup regression; next work is validation, then shared transaction orchestration refactoring.

## 2026-12-09 — Class-member acquire-panic cleanup regression

- Added `TestHostClassInvocationRetainsLeaseCleanupWhenLaterAcquirePanics` in `internal/interpreter/class_runtime_test.go`, commit `c74b066e`.
- The test uses the production Class Member invocation path, not only the shared lease helper: the first wrapper acquires a lease, the later wrapper panics during acquisition, and the first release fails transiently.
- Required behavior: the class invocation propagates `HostArgumentLeaseAcquirePanicError`; EvaluationContext retains the retry closure; `Context.Close` retries release exactly once and empties the pending cleanup queue. No VBA body or Host storage read/write should run after acquisition aborts.
- This is test coverage only; no production code changed in this batch. Local Go tests and CI have not been run, so the regression is unverified.
- Next implementation batch: run focused and full Go 1.23 tests with usable logs; then consolidate duplicated Host Procedure/Class Member lease transaction orchestration into a shared helper, preserving the distinct staging and array metadata paths.

## 2026-12-09 — Matching transaction-domain integration and acquire-panic cleanup

- Added `TestHostClassByRefArraySharesMatchingLeaseAndVersionedDomain`: two distinct wrappers share one ByRef storage identity and one declared transaction domain; the class invocation must acquire/release one lease, perform one versioned CAS, avoid legacy Read/Write, and publish resized bounds and element changes.
- Class-member lease acquisition now mirrors the Host Procedure panic boundary: if a later lease acquisition panics after earlier leases were acquired, the helper's retry cleanup closure is retained in EvaluationContext before the panic propagates.
- Follow-up fix commits: `949240d2`, `665db4c0`, `1bfa8383`.
- Local test execution remains blocked: Go 1.23.2 is installed, but GitHub cannot be resolved from the container, so the repository cannot be cloned. CI results are required before claiming the new regression tests pass.

## 2026-12-09 — Class-member Host ByRef lease/transaction-domain parity

- Class-member Host ByRef invocation now acquires the same per-location `ArgumentReferenceLease` capability used by ordinary Host Procedure calls, covering metadata snapshot, value snapshot, VBA execution, write-back/rollback, and cleanup.
- Lease and versioned-array providers are negotiated independently across wrappers sharing a ByRef identity. If both capabilities are present, the interpreter requires both wrappers to expose the same non-empty `HostArgumentTransactionIdentity` before invoking metadata/read/write callbacks.
- Lease release failures are transferred to the EvaluationContext pending-cleanup queue for retry.
- Added `TestHostClassByRefArrayRejectsMismatchedLeaseTransactionDomain`: a versioned array and lease wrapper with the same storage identity but different transaction domains are rejected before acquiring the lease or reading/writing either wrapper.
- Commits: `361fb840`, `cae8bd82`.
- Local Go 1.23.2 is available in the working container; repository test execution has not yet been performed.

## 2026-12-09 — Class array CAS conflict regression

- Added `TestHostClassByRefArrayCASConflictDoesNotBlindWrite`.
- The regression forces a versioned class-array compare-and-write conflict and asserts the interpreter does not fall back to legacy Read/Write, does not change the version, and leaves the Host array value and bounds unchanged.
- Commit: `ed3a814d`.
- Validation pending; no local Go tests executed.

## Versioned Host class ByRef array write-back (2026-12-09)

- Class-member Host ByRef array invocation now negotiates `VersionedArrayArgumentReference` across wrappers sharing the same ByRef storage identity.
- When available, the class call obtains value, bounds/declaration metadata, and version from one atomic read; it validates the returned metadata against preflight and commits resized values plus updated bounds through `CompareAndWriteArray`.
- A failed compare-and-write is treated as failure-atomic: the conflicting location is not blindly rewritten or compensated with a stale token. Previously committed locations are rolled back through their own versioned array CAS and original metadata snapshot.
- Generic scalar recovery tasks are deliberately not created for failed versioned-array rollback because they cannot preserve array metadata.
- Added `TestHostClassByRefArrayUsesVersionedAtomicWriteback`, asserting one CAS write, zero legacy Read/Write calls, updated bounds, and the updated element value.
- Commits: `9b73eaf6`, `fb6aff5d`, `10fee122`.
- Validation pending; no local Go test execution has been performed.

---

## Host class array callback snapshot and rank regression (2026-12-09)

- Completed the rank guard regression: a one-dimensional Host array parameter rejects a two-dimensional `ReDim Preserve` before Host write-back; the same wrapper then succeeds with a one-dimensional resize and value update.
- The test separately verifies per-invocation callback counts: one ByRef identity sample, one array-storage identity sample, one Host read, and one Host write.
- Identity sampling now uses the same panic-safe snapshot helper as standard Host procedure calls, and the sampled ByRef identity is reused by array metadata preflight rather than invoking the callback twice.
- Commits: `406a4e23`, `5a7c4dec`, `f9c30fa9`, `b30e8c7a`, `2221f78f`, `f2742b18`, `e2aa2606`.
- CI run `48286505996` failed in both Go 1.23 jobs; job step summaries were empty and downloadable logs were unavailable. No local Go test execution is claimed. The latest fixture-field correction is committed after that run and remains unverified.

---

## Host class ByRef array identity snapshot follow-up (2026-12-09)

- Class-member invocation now samples each Host ByRef identity through the guarded callback helper once and passes that invocation snapshot into array metadata preflight. This removes a second call to `ArgumentReferenceIdentity` during metadata collection and makes panic handling consistent with standard Host procedure invocation.
- The class-array integration fixture now counts both identity callbacks and asserts one ByRef identity sample and one array-storage identity sample.
- Commits: `b30e8c7a`, `2221f78f`.
- CI validation pending.

---

## Host class ByRef array ReDim follow-up (2026-12-09)

- Fixed a declaration-state gap found during the ReDim audit: the class-member array cell now receives the declared rank from the parameter dimensions during binding. Without this, `ReDim Preserve` could bypass the rank constraint because `arrayRank` remained zero.
- Extended `TestHostClassByRefArrayPreservesDeclarationMetadata` to execute `ReDim Preserve values(0 To 2)`, then mutate an element. The test also asserts that Host array metadata bounds are updated by the reference's Write callback.
- Commits: `406a4e23`, `5a7c4dec`.
- Validation pending.

---

## CI follow-up — Host class ByRef array metadata (2026-12-09)

- Workflow run `48285648751` ran for the class-array regression commit `18fc6518`; both Go 1.23 Linux and Windows Native Automation jobs completed with failure.
- GitHub returned no step summaries or downloadable job logs, so the failure cause remains unknown. Do not claim the new regression passed.
- Local Go execution remains outstanding. Investigate with a working Go 1.23 environment or a CI run that exposes job output before further behavioral changes.

---

## P10 Host class ByRef array metadata (2026-12-09)

- Added array metadata preflight to class-member Host ByRef invocation. Array parameters now require `runtime.ArrayArgumentReference`; declaration metadata is sampled and validated before reading the Host array value.
- The invocation snapshot is checked against metadata and the staged parameter cell retains array allocation/fixedness, element default, object element declaration identity, and fixed-width String element constraints. Array parameters no longer receive scalar UDT/object/fixed-string cell metadata.
- Added `TestHostClassByRefArrayPreservesDeclarationMetadata`, exercising a typed Long array passed to a class member, one Host read, one Host write, and element update.
- Commits: `4a74fd3d`, `8684d087`, `18fc6518`.
- Validation pending; no local Go run has been performed.

---

## CI follow-up — shared Host ByRef snapshot reuse (2026-12-09)

- Workflow run `48284942586` was created for regression commit `4abb6542`; both Go 1.23 Linux and Windows Native Automation jobs completed with failure.
- GitHub job-step summaries were empty and the downloadable logs returned 404, so the cause is unknown. Do not attribute the failure to the new test or claim it passed.
- Local Go execution is unavailable in this session. Keep validation pending and investigate through a fresh CI run or locally available Go 1.23 environment.

---

## P10 Shared Host ByRef snapshot reuse (2026-12-09)

- Fixed the staged alias-cell construction path to consume the already captured invocation snapshot instead of calling `ArgumentReference.Read` again.
- Added `hostMemberArgumentWithReferenceSnapshot`; ordinary callers retain the existing read-on-bind behavior, while transactional ByRef alias staging passes its immutable snapshot explicitly.
- Added `TestHostClassAliasedByRefReadsSharedSnapshotOnlyOnce`, asserting one Host read, one shared commit, and sequential visibility across two aliased ByRef parameters.
- Commits: `44ba5e72` (runtime fix), `4abb6542` (regression test).
- CI and local Go execution have not been confirmed. Keep validation marked pending.

---

## P10 Aliased ByRef recovery-lease release retry (2026-12-09)

- Added `TestHostClassAliasedByRefRetainsLaterWrapperLeaseAfterReleaseFailure`.
- The test uses separate wrappers for one explicit Host identity: the first owns Read/Write and the later wrapper contributes the recovery lease.
- It injects a one-shot lease-release error after the original Host value has been restored. The recovery task must remain queued; the next retry must release the retained lease without writing the original value a second time.
- Expected invariants: one recovery lease acquisition, two release attempts, three Host writes total (failed commit, failed immediate compensation, one successful restore), and an empty recovery queue after the second retry.
- Commit: `901cb93a`.
- No Actions run was returned for the commit and local Go tests are unavailable. Validation remains unverified; do not claim the regression passes.

---

## CI follow-up — alias recovery-lease negotiation (2026-12-09)

- Workflow for the final regression adapter commit `e8bbbaa528dcfb6844830866b28f49bb7d64875d` was subsequently found: run `48238132080` completed with failure for both Go 1.23 Linux and Windows Native Automation jobs.
- Job-step summaries are empty; no actionable failure cause can be determined. Local Go test execution remains unavailable.
- Follow-up formatting-only commit `519ee6b660bc71622b86cd30c27c0bc5a5f8fd61` aligns the staged alias group fields. This does not change runtime behavior.
- The earlier note saying no Actions run was returned was based on the initial lookup; this later lookup supersedes it. Validation remains unverified.

---

## P10 Recovery-lease capability negotiation across Host ByRef aliases (2026-12-09)

- Found a gap in Class `invokeNamedProcedure`: a staged alias group retained only the first `ArgumentReference` wrapper and attempted recovery-lease acquisition only from that wrapper. A later wrapper for the same `ArgumentReferenceIdentity` could expose `ArgumentReferenceRecoveryLease`, but that capability was ignored.
- The staged alias group now retains the first recovery-lease-capable wrapper found among all aliases, independently of the first Read/Write staging proxy. Compensation writes continue through the original proxy; recovery lease acquisition uses the negotiated provider.
- Added `TestHostClassAliasedByRefNegotiatesRecoveryLeaseAcrossWrappers`. The first wrapper owns Read/Write and fails commit plus immediate compensation; the later alias wrapper supplies identity and recovery-lease capability only. The test asserts lease acquisition, retention, release after retry, and restoration of the original Host value. Its Read/Write methods fail if called.
- Commits: `0e37a4c8` (runtime), `725d3cba` (test), `e8bbbaa5` (complete test adapter).
- No Actions run was returned for the final test commit and local Go tests are unavailable. Validation remains unverified.

---

## P10 Shared-identity ByRef compensation retry (2026-12-09)

- Added `TestHostClassInvocationAliasedCommitFailureCreatesOneRetryableCompensation` to `class_interface_duplicate_byref_alias_test.go`.
- Two ByRef parameters share one adapter identity. The single shared Host commit fails, the single compensation attempt also fails, and the instance must retain exactly one recovery task (attributed to the first argument).
- The retry must perform exactly one further restore write, restore the original value, and drain the queue.
- Added the missing `errors` import required by the file's error-chain assertions.
- Commits: `61b6c19c714dad94440178af9e38f8f77900eb66`, `cd746b37aefe3f9882492bfec1e9fc1973e5e0e9`.
- Workflow `48237443432` reports Linux and Windows jobs failed. Step summaries are empty and log download returns 404, so the failure cause is unknown. No local Go test run is available; validation remains unverified.

---

## P10 Explicit Host ByRef alias contract tests (2026-12-09)

- Added `countedHostByRefIdentityReference` and two invocation-level regressions in `class_interface_duplicate_byref_alias_test.go`.
- `TestHostClassInvocationExplicitIdentitySnapshotsAndCommitsOnce` uses two distinct `HostCallArgument` entries carrying the same `ArgumentReferenceIdentity`. It asserts a single Host snapshot, a single Host commit, shared staged mutation visibility (`5 -> 6 -> 16`), and identical final argument snapshots.
- `TestHostClassInvocationRejectsIncompatibleExplicitIdentityBeforeRead` aliases Long and String declarations to one Host identity and asserts rejection before any Host Read or Write callback.
- Commit: `dd3f678a3c332cbfc6ca0ee9d5bfdf0ffdb72549`.
- No workflow run was returned for this commit; no local Go test execution is available. The earlier typed-map correction `f18de915` therefore remains unverified by a successful build. Do not claim tests pass.

---

## P10 Typed identity key correction in ByRef alias staging (2026-12-09)

- Inspected `invokeNamedProcedure` while advancing shared Host ByRef storage consistency.
- Found the staged alias-group map declared as `map[string]*stagedReferenceGroup` while the lookup key is `hostArgumentStorageIdentity` (a struct containing the identity namespace, position, and adapter identity). This key/type mismatch prevents the package from compiling.
- Corrected the map to `map[hostArgumentStorageIdentity]*stagedReferenceGroup`, preserving the intended separation between adapter identities and positional fallbacks.
- Commit: `f18de9156f905fc00536c1f223bea1040a9f9e6c`.
- The workflow associated with the preceding batch-panic regression (`48236453242`) and the workflow triggered for this correction (`48236806656`) both report failure. GitHub job metadata exposes no steps/logs; local Go tests are unavailable here. Do not treat the fix as validated until focused and full tests pass.
- Next: add an invocation-level alias regression proving a shared adapter identity snapshots once, stages a single shared value, and commits exactly once; also test declaration mismatch rejection before any Host read.

---

## P10 Partial ByRef recovery batch panic (2026-12-09)

- Added `TestByRefRecoveryBatchPanicRetainsOnlyIncompleteTasksInOrder`.
- The first task restores successfully, the second task panics once during Host `Write`, and the third task must not be attempted in that pass.
- The regression asserts that the completed first task is removed, the panicking second task remains Failed with `HostByRefCompensationFailurePanic`, and the untouched third task remains Pending in FIFO order.
- A subsequent retry must process tasks 2 and 3 without replaying task 1, and drain the queue.
- Commits: `e3555ed4` (initial regression), `341f8d79` (one-shot panic so retry can succeed).
- CI/local test execution is not yet verified.

---

## P10 Concurrent ByRef recovery test formatting follow-up (2026-12-09)

- Normalized the new concurrency regression to standard gofmt-style layout in commit `34121383`.
- The prior workflow run `48236098823` failed in both Go 1.23 Linux tests and Windows native Automation; GitHub returned no job steps or downloadable logs, so the cause is not attributable to the new test from available evidence.
- No workflow run was returned for the formatting commit at the time of inspection. Local Go execution is unavailable in this repository session; test status remains unverified.

---

## P10 Concurrent ByRef recovery versus disposal (2026-12-09)

- Added `TestByRefRecoveryRejectsConcurrentRetryAndDisposal` using a blocking Host reference callback and goroutines.
- While the first recovery is blocked inside Host `Write`, a second targeted retry must return `errHostByRefRecoveryInProgress`; disposal must return `ErrClassInstanceByRefRecoveryInProgress` without tearing down the active callback's owner.
- After unblocking the callback, the original retry must finish once, restore the original Host value, and remove the pending task.
- The test uses bounded channel waits to avoid hanging CI on a regression.
- Commits: `9426f9fa` (test), `ae39a892` (formatting).
- Go test execution and CI are not yet verified.

---

## P10 ByRef partial recovery lease release panic retry (2026-12-09)

- Added `TestByRefRecoveryPartialLeaseReleasePanicRetainsCleanupOnlyObligation`.
- The adapter returns a cleanup callback together with an acquisition error, then panics once while that partial lease is being released.
- The regression requires the task to remain Failed with `HostByRefCompensationFailureReleaseError`, retain the cleanup callback, and keep `RestoreCompleted=false`; no Host write may occur while only a partial lease is held.
- A later retry must release the partial lease, acquire a fresh usable lease, restore the original Host value, release the usable lease, and remove the recovery task. Expected callback counts: acquire/write/release = 2/1/3.
- Extended the test adapter so partial-acquisition cleanup can independently panic. Runtime behavior already contains release panics through the shared safe release boundary; this change locks down the retry invariant.
- Commit: `15b9dd87`.
- Test execution and CI remain unverified; recent Go 1.23 jobs have failed before exposing runner steps/logs.

---

## P16 EvaluationContext.Close retry for reentrant Class Static cleanup (2026-12-09)

- Added `internal/interpreter/context_close_reentrant_static_enqueue_test.go`.
- The test registers a Class instance in the context registry. During its Static Environment Release callback, a Host object adds a second Static Environment to the same instance after the disposal pass has snapshotted the original Static keys.
- First `EvaluationContext.Close()` must return an error matching `ErrClassInstanceCleanupPending`, leave the context in retryable closing state, and retain the instance in the registry. The late Static Environment must remain owned and untouched.
- Second `Close()` must take a fresh instance snapshot, retry the retained instance, release the late Static object exactly once, unregister the disposed instance, and finish context teardown.
- Code inspection confirms `Close()` already gates dependent environment teardown on `classInstanceCount() > 0`; failed instances remain registered because `finishDisposeUnderGuard()` unregisters only after all owned cleanup has completed. This change adds a context-level regression for that existing contract; no context lifecycle runtime change was needed.
- Commit: `40befb79`.
- GitHub Actions lookup immediately after commit returned no workflow run. Local tests have not been run; no passing test claim is made.

---

## P15 Reference Lease retry after reentrant Static enqueue (2026-12-09)

- Extended the reentrant Static cleanup regression through the public `runtime.ObjectReferenceLease` path instead of calling `instance.dispose()` directly.
- First `lease.Close()` must return `ErrClassInstanceCleanupPending` (or an error chain containing it), keep the lease open and retryable, and leave its reference decrement committed exactly once.
- Second `lease.Close()` must retry disposal without decrementing again, release the newly enqueued Static scope, and finally close the lease.
- Existing `class_instance_reference_lease_retry_concurrency_test.go` already verifies retry after an ordinary field Release error; this regression now covers the new pending-cleanup sentinel specifically.
- Commit: `871de832`.
- CI and local test execution remain unverified. The latest known workflow for `7d9cfd17` failed in both jobs without exposed step logs; this newer test commit has not yet been validated.
- Next: inspect context-owned instance registry and context teardown retry to ensure registered instances with reentrant work are retried in the same Close call when safe, or retained for a subsequent Close call without being unregistered.

---

## P14 Reentrant Static cleanup registration (2026-12-09)

- Added `TestClassInstanceDisposeRetainsStaticEnvironmentEnqueuedDuringStaticCleanup` to cover a Host Release callback that registers a new Static Environment after `finishDisposeUnderGuard` snapshots the current Static keys.
- The regression exposed a real lifecycle reporting gap: the new Static scope remained in `staticLocals`, so the instance was not marked disposed, but `dispose()` could still return nil because the current cleanup pass itself had no error.
- Added `ErrClassInstanceCleanupPending` and made `finishDisposeUnderGuard` join it whenever owned cleanup obligations remain after the pass. This ensures callers retain the instance and retry rather than treating incomplete disposal as success.
- Commits: `e312e458` (regression), `7d9cfd17` (runtime fix).
- CI and local test execution have not been verified in this session.
- Next: inspect lease-release callers and context-owned instance registry retry behavior for the new pending sentinel; verify no caller accidentally closes a retry lease on this sentinel.

---

## P13 Cleanup panic boundary audit (2026-12-09)

- Audited `runtime.CloseOwnedObjectReferences` and existing runtime regression tests (`array_object_cleanup_panic_retry_test.go`, `udt_object_cleanup_panic_retry_test.go`, `mixed_nested_object_cleanup_panic_retry_test.go`).
- The runtime-level API intentionally propagates a Release panic and preserves the composite value for a full retry; existing tests explicitly require siblings not to be released after the panic. Do not silently change this public contract to per-leaf panic swallowing.
- Interpreter-owned teardown has a separate safe callback boundary and continues aggregating independent variable/Static cleanup failures. The new GoVBA constructor regression exercises that boundary with three returned errors plus one panic.
- No runtime behavior change made in this audit; this avoids breaking the established runtime contract. The mixed-failure test remains the regression gate for interpreter-level aggregation.
- CI for the latest documentation commit was not available at audit time; tests remain unexecuted in this session.

---

## P12 Mixed cleanup errors, typed causes, and Release panic (2026-12-09)

- Extended `TestFailedClassInitializeAggregatesMultipleOwnedReferenceCleanupFailures` to combine ordinary errors from three Host references with a one-shot panic from the fourth (Static B).
- Added a typed cleanup error for field A and an `errors.As` assertion, while retaining independent `errors.Is` assertions for ordinary cleanup causes and `ErrClassInitializeFailed`.
- The test continues to require all four resources to be visited during rollback and retried exactly once during context teardown.
- Commits: `aa7330a6` (typed errors), `dfc3a03f` (mixed error/panic), `e6177a73` (nil guard).
- CI workflow lookup for `e6177a73` had not returned a run at documentation time. Test execution remains unverified.
- Next: validate whether panic conversion preserves typed and sentinel errors while cleanup continues; if not, fix the runtime's per-reference panic containment and aggregation.

---

## P11 Distinct cleanup error-chain assertions (2026-12-09)

- Strengthened `TestFailedClassInitializeAggregatesMultipleOwnedReferenceCleanupFailures` with four distinct sentinel errors, one per Host reference (two instance fields and two method Static environments).
- The constructor error must satisfy `errors.Is` for `ErrClassInitializeFailed` and independently for every cleanup cause. This verifies aggregation does not collapse distinct Release failures into a single indistinguishable sentinel.
- Retry semantics and deterministic reverse cleanup order remain asserted.
- Commit: `12903338`.
- CI run lookup had not surfaced a workflow run at documentation time; execution remains unverified until a run and logs are available.
- Next: add typed cleanup errors and assert `errors.As`, then investigate the runtime aggregation path if any cause is lost.

---

## P10 Multiple constructor rollback cleanup failures (2026-12-09)

- Added `internal/interpreter/class_initialize_multi_cleanup_failure_test.go` with `TestFailedClassInitializeAggregatesMultipleOwnedReferenceCleanupFailures`.
- The constructor acquires four independent Host references across two instance fields and two method-level Static environments, then fails initialization.
- Each of the four independent `Close` callbacks fails once. The test checks rollback continues through every environment, aggregates the cleanup error with `ErrClassInitializeFailed`, and preserves the partially cleaned instance for retry.
- `EvaluationContext.Close` must retry only the four failed references, then release the four caller-owned source references; each named resource must see exactly two attempts.
- Expected deterministic order is Static B/A followed by field B/A on both rollback and retry.
- Test commit: `adb11297`.
- Actions run `48226975343` completed with failure for both jobs, but the GitHub API exposed neither steps nor logs. No Go test result is verified.
- Next: run the focused test locally or obtain usable CI logs; then inspect panic/error aggregation in the multi-resource path and add `errors.Is`/`errors.As` checks for distinct cleanup causes.

---

## P10 Constructor rollback panic aggregation (2026-12-09)

- Added `internal/interpreter/class_initialize_cleanup_panic_aggregate_test.go` with `TestClassInitializePanicAndRollbackReleasePanicAreBothPreserved`.
- The test makes `Class_Initialize` panic after retaining a Host object, then makes the first rollback `Close` panic as well.
- It requires the returned error to preserve both panic payloads and constructor-cleanup context, the partially constructed instance to remain registered/retryable, and `Class_Terminate` not to run for an instance whose initialization never completed.
- `EvaluationContext.Close` must retry the retained release, close the caller's independent reference, and empty the class-instance registry.
- Test commit: `f042fc3e`.
- GitHub Actions result is pending; no local Go execution was available in this workflow.
- Next: validate retry ordering when more than one owned field/Static reference fails during constructor rollback, and ensure the first error plus all cleanup errors remain discoverable with `errors.Is`/`errors.As`.

---

## P10 Repeated lazy As New initialization failures (2026-12-09)

- Extended `internal/interpreter/class_as_new_lazy_retry_test.go` with `TestClassAsNewLazyInitializationCanRecoverAfterMultipleFailures`.
- The first two `Class_Initialize` attempts return distinct sentinel errors. Each failed read must preserve its original error, leave only the parent registered, and avoid `Class_Terminate`.
- The third read must succeed, retain exactly one child, and parent teardown must terminate that child exactly once.
- Test commit: `007b6639`.
- Source was committed to `main`; execution remains unverified until Actions exposes usable job logs or a local Go 1.23 run is available.
- Next: exercise constructor panic recovery and cleanup failure aggregation without masking the original initialization failure.

---

## P10 Lazy As New initialization failure and retry (2026-12-09)

- Added `TestClassAsNewLazyInitializationFailureCanBeRetried` in `internal/interpreter/class_as_new_lazy_retry_test.go`.
- First lazy field access injects a `Class_Initialize` error. The test requires the failed child to be absent from the class-instance registry, no `Class_Terminate` callback, and no poisoned lazy field state.
- Second access must construct a distinct live child; releasing the parent must dispose it and invoke `Class_Terminate` exactly once.
- Commit: `d85c44c3`.
- Read-back verification succeeded. Actions run `48226148102` has two failed jobs with no step records or logs; no test pass or source failure is inferred.
- Next: inspect whether the lazy field's failure path preserves the original constructor error while all partially acquired expression/object references are unwound, then add a regression for repeated failure followed by success if the ownership path supports it.

---

## P10 Environment and Variable clone ownership integration (2026-12-09)

- Added Context-level retry integration coverage for both Environment-owned pending clone handles (failed `Declare`) and variable-owned pending clone handles (failed assignment clone).
- Each scenario injects two consecutive Release failures: initial rollback and first Context.Close. The module Environment remains attached, its lexical parent remains alive, and the Context's Environment dependency token remains pending. A subsequent Context.Close retries the same owner-held handle and only then releases the parent and closes the Context.
- The retry handle is not copied into Context's own clone queue. Context owns the Environment lifetime; the Environment or its variable owns the exact clone rollback handle.
- Commits: `91cca2d6` (Environment integration test), `98a09ea1` (Variable integration test).
- CI verification pending.

---

## P10 Environment-owned clone cleanup across Context retries (2026-12-09)

- Added `TestEvaluationContextRetainsEnvironmentOwnedCloneCleanupAcrossRetries` to exercise the full ownership chain: a failed partial clone is retained by a module Environment, Context teardown retries it, and the Context retains the Environment dependency and parent scope while the second Release attempt still fails.
- The next Context.Close retries the same Environment-owned handle and only then detaches the module Environment and releases the parent scope.
- This confirms the intended ownership model: the clone retry handle stays with the Environment/variable that accepted it; EvaluationContext tracks the Environment lifetime through a separate dependency token rather than copying the same handle into its own clone queue.
- Commit: `91cca2d6`.
- CI verification pending.

---

## P10 Nil-token clone cleanup marker fix (2026-12-09)

- Fixed `EvaluationContext.Close`: after a pending clone cleanup handle retries successfully, its deduplication-map entry is now deleted regardless of whether a dependency token exists. A nil token is a valid deduplication marker when dependency registration could not be recorded; it must not survive successful cleanup.
- Added `TestEvaluationContextClearsCloneCleanupDedupMarkerWithoutToken`, which injects the nil-token state and verifies retry, queue drain, and marker removal.
- Commits: `1ccb8e61` (fix), `20fa0b60` (test).
- CI verification pending.

---

## P10 Environment and variable clone cleanup deduplication (2026-12-09)

- Extended pointer-identity deduplication from EvaluationContext to `Environment` and individual `variable` owners.
- Each owner now tracks pending `*runtime.PendingObjectReferenceCleanup` handles in a set alongside its retry queue. Repeated handoff of the same handle to the same owner is suppressed; distinct handles remain separate even when their callbacks behave identically.
- A successfully retried handle is removed from the owner set. Failed handles remain registered. Reentrant attempts to enqueue an active handle are suppressed while the original retry is in progress.
- Added tests for Environment and variable owners, including exactly-once retry after repeated handoff.
- Commits: `02d28794` (implementation), `20826c04` (tests).
- CI verification pending.

---

## P10 Clone rollback handle deduplication (2026-12-09)

- Fixed `retainPendingCloneCleanup` so repeated ownership handoffs of the same `PendingObjectReferenceCleanup` handle do not append duplicate queue entries.
- The map now records a nil-valued deduplication marker if dependency-token registration fails; the cleanup handle remains queued and duplicate handoffs remain suppressed. This preserves cleanup ownership without pretending dependency registration succeeded.
- Added a regression test that hands the same failed rollback handle to one EvaluationContext twice, verifies exactly one queue entry and dependency token, then verifies one successful retry drains it.
- Commits: `7faec383` (deduplicate queue handoffs), `a0b5579f` (regression test).
- CI verification pending.

---

## P10 Host resource cleanup diagnostic parity (2026-12-09)

- Extended failed-cleanup history to Host ByRef leases and Host enumerators, matching the existing rejected-Transaction diagnostic contract.
- New defensive snapshot APIs: `HostLeaseCleanupErrors()` and `HostEnumeratorCleanupErrors()`.
- Each API records one aggregate error per failed cleanup drain pass. A later successful retry clears the live obligation but does not erase history.
- Regression coverage exercises simultaneous Lease and Enumerator failures, verifies both error chains and `ErrHostCleanupPending`, then verifies successful retry while retaining both histories.
- Commits: `21f64187` (history storage), `e2e029a0` (accessors and recording), `95d4caa1` (regression test).
- CI verification pending; no test pass is claimed.
- Next: inspect all cleanup owner queues for consistent diagnostic coverage and assess whether a single typed diagnostics snapshot is preferable to multiple resource-specific methods. Preserve source compatibility and avoid exposing mutable internal slices.

---

## P10 transaction cleanup diagnostics — repeated failed attempts (2026-12-09)

- Extended regression coverage for one rejected-Begin cleanup callback that fails on two consecutive Close attempts and succeeds on the third.
- The test verifies each failed Close pass appends a separate diagnostic entry in chronological order, while the successful third pass clears the live obligation without erasing history.
- The diagnostics API remains error-only and batch-oriented: one entry represents the aggregate error from one failed transaction-cleanup drain pass, not one entry per individual callback.
- Commit: `d88bec5c`.
- Latest commit has no reported workflow runs or status checks; local execution is not available through the GitHub connector. No test pass is claimed.
- Next: expose or document this distinction clearly for embedding hosts; then review whether the same diagnostic contract should cover Host leases and enumerators, rather than adding unbounded generic history prematurely.

---

## P10 transaction cleanup diagnostic history — batch aggregation (2026-12-09)

- Added `EvaluationContext.HostTransactionCleanupErrors()`, returning a defensive snapshot of failed rejected-transaction cleanup batches.
- Each failed batch is recorded independently of the live retry queue. Successful retries remove obligations but do not erase prior diagnostics; history remains available after context closure.
- Added tests for history surviving successful retry, defensive slice isolation, and two independent failures being aggregated into one batch while both callbacks remain retryable.
- Commits: `7f4f1732`, `b20ee3ba`, `0b73f446`, `aff000a6`.
- The earlier Actions run for `0b73f446` failed with unavailable job logs (artifact BlobNotFound); the latest test commit currently has no reported status checks. No pass is claimed.
- Next: decide whether diagnostics should include structured attempt metadata (phase, attempt ordinal, timestamp) or remain a lightweight error-only API. Keep lifecycle access serialized as documented.

---

## P10 transaction cleanup diagnostic history (2026-12-09)

- Added `EvaluationContext.HostTransactionCleanupErrors()`, which returns a defensive snapshot of every failed rejected-transaction cleanup batch observed during Close.
- The history is intentionally diagnostic-only: it does not keep the cleanup queue pending, does not change retry ordering, and remains inspectable after a later retry succeeds and the context closes.
- `Close` records the aggregated error from each failed transaction cleanup batch. Successful callbacks are not repeated, and old failures are retained in the diagnostic history.
- Commits: `7f4f1732` (context storage), `b20ee3ba` (history API and recording), `0b73f446` (retry/history regression test).
- CI verification is pending; no test pass is claimed.
- Next: cover multiple independent failures in one batch and repeated failures from the same callback, then document the public API and error-retention semantics.

---

## P10 partial-Begin Close retry after panic and subsequent error (2026-12-09)

- Extended `TestHostProcedureRetainsPartiallyInitializedTransactionWhenClosePanics` to cover the full retained-handle sequence: the initial Close panics, the first context teardown retry returns a normal Close error, and the second retry succeeds.
- The test asserts the original Begin error and first Close panic remain in the invocation error chain; failed teardown keeps exactly one cleanup obligation and leaves the context open; successful retry drains the queue and closes the context.
- Begin and Rollback are not repeated during cleanup retries. The same partially initialized transaction handle is retained throughout.
- Test commit: `c90e8297`.
- CI/test execution has not yet been inspected. Do not claim this regression or the full suite passes until a usable runner reports actionable logs.
- Next: audit whether transaction cleanup diagnostics preserve every intermediate retry failure or only the current teardown error, without mutating the immutable invocation outcome.

---

## P10 transaction Close panic retry preserves original outcome (2026-12-09)

- Strengthened `TestHostProcedureRetainsPanickingTransactionCloseForContextRetry` in `internal/interpreter/host_procedure_transaction_test.go`.
- The coordinator's first Close now panics with a sentinel error. The invocation error must preserve that cause through `errors.Is`, and expose a structured `HostArgumentTransactionError`.
- The captured outcome must remain `committed`, retain the original `CloseError`, and keep `CloseSucceeded=false`.
- The test then clears the injected panic and calls `EvaluationContext.Close()`. The same retained transaction handle is closed successfully; no Commit or Rollback is repeated, the cleanup queue drains, and the context becomes closed.
- The test asserts the successful later teardown does not mutate the original invocation outcome.
- Commits: `73d89fba` (structured panic-cause and immutable-outcome assertions), `bfbe0cc8` (clear the injected panic before retry; previous fixture toggled the unrelated boolean panic switch).
- CI run `48202405994` (#18063) and `48202468272` (#18064): Linux Go 1.23 and Windows native Automation jobs both failed in each run. All four job-log retrievals returned `BlobNotFound`; causes remain unknown. No test pass is claimed.
- Next: test the partial-Begin wrapper `panicOnceCloseHostTransaction` through multiple failed cleanup retries and verify the original Begin error remains primary while Close panic/retry errors are retained as cleanup diagnostics.

---

## P10 repeated transaction Close retry preserves committed outcome (2026-12-09)

- Extended `TestHostProcedurePreservesCommittedHostValuesWhenCloseFails` in `internal/interpreter/host_procedure_transaction_test.go`.
- The normal Host procedure invocation commits its staged value, then the transaction's first Close fails. The interpreter retains the same transaction handle as a context-owned cleanup obligation.
- The first subsequent `EvaluationContext.Close()` retries that handle but receives a second injected failure. The test verifies the context remains open and retains exactly one cleanup obligation.
- A second `EvaluationContext.Close()` succeeds. Assertions require the Host value to remain committed, Commit and Rollback counts to remain 1 and 0, Close count to be 3 (initial attempt plus two retries), and the context cleanup queue to drain.
- The original invocation's structured `HostArgumentTransactionOutcome` must remain unchanged: state stays `committed`, its original Close error remains discoverable, and `CloseSucceeded` remains false. Later teardown success does not rewrite the historical invocation result.
- Commits: `84ad3309` (initial retry coverage), `4e4e3f5c` (second failed retry and immutable outcome assertions), `e1e852b9` (clarify repeated-retry test comments).
- CI run `48201996025` (#18059): Linux Go 1.23 and Windows native Automation jobs both failed. Job-log retrieval returned `BlobNotFound` for both; cause unknown. Do not attribute the failure to this test or claim it passed.
- Audit result: the current production path already transfers failed transaction Close to `EvaluationContext` and retries the same handle; this regression locks down retry ordering, ownership retention, and separation between immutable invocation outcome and later cleanup progress.
- Next: add equivalent coverage for a Close callback that panics on its first attempt and succeeds on a later context teardown, then verify the panic wrapper remains in the original outcome while the retry path reports only the retry failure.

---

## P10 definite Coordinator Commit failure lifecycle (2026-12-09)
- CI run `48201404895` (#18055) completed with Linux and Windows jobs failing. Both job-log retrievals returned `BlobNotFound`; the failure cause remains unknown and must not be attributed to this test.

- Added `TestHostArgumentTransactionDefinitiveCommitFailureClosesWithoutRollback` to `internal/interpreter/host_procedure_transaction_commit_state_test.go`.
- The regression exercises the complete `commit -> finish` path when the Coordinator returns a definite Commit error (not `ErrHostArgumentCommitOutcomeUnknown`).
- It asserts the terminal state is `commit-failed`, the original Commit cause remains discoverable, Rollback is never attempted after Commit dispatch, and Close is still attempted and succeeds exactly once.
- Adapter call counts must be Commit/Rollback/Close = 1/0/1.
- Commit: `f45f89a7`.
- CI status: pending lookup; no test pass is claimed.
- Contract review: `internal/runtime/host_argument_transaction.go` explicitly makes Commit terminal once invoked. A definite Commit error means the adapter contract guarantees no publication; an unknown-outcome error or panic means publication may have occurred. Neither case permits automatic Rollback. Close releases resources but must not alter the established outcome; failed Close retains the same handle for teardown retry.
- Next: review the EvaluationContext teardown handoff for failed Close callbacks and ensure retry is idempotent, retained, and ordered without masking the original transaction outcome.

---

## P10 legacy Host Write error after mutation (2026-12-09)
- CI run `48200943653` (#18052) completed with both Linux and Windows jobs failing. Job records expose no log URL, so the cause is unknown. Do not attribute the failure to this regression or claim the tests passed.

- Added `TestHostProcedureLegacyWriteErrorAfterMutationCompensatesCurrentAliasLocation` to `internal/interpreter/host_procedure_transaction_test.go`.
- Extended the shared legacy scalar fixture to return an injected error after updating its backing Variant. This models adapters whose non-transactional `Write` can partially or fully mutate before reporting failure.
- The regression uses two distinct wrappers for one canonical ByRef alias group plus a second independent cell. It verifies that the failing second location itself is compensated, then the first committed alias group is restored in reverse order; both backing values return to their originals.
- It also asserts one I/O path per canonical location, no duplicate alias-wrapper I/O, preservation of the primary error at input 3, and no rollback error when compensation succeeds.
- Commit: `d39234e2`.
- CI status: pending lookup; no test pass is claimed.
- Audit finding: the current legacy `Write` path intentionally includes the failing location in best-effort compensation. The versioned compare-and-write path differs: a normal compare failure is guaranteed not to mutate, while panic/invalid post-write token leaves an unknown outcome and is conservatively reported as potentially inconsistent.
- Next: add a corresponding versioned-adapter panic-after-mutation regression, then inspect transaction coordinator commit/rollback contracts separately; do not treat coordinator atomicity as equivalent to the legacy compensation loop.

---

## P10 panic during canonical ByRef alias compensation (2026-12-09)
- CI run `48200717554` (#18049) completed with Linux and Windows jobs failing. Both job-log retrievals are unavailable (`BlobNotFound` in the preceding runs; current job records expose no log URL). The cause is unknown; do not attribute it to this test.

- Added `TestHostProcedureAliasGroupCompensationPanicIsReportedOnceAtCanonicalInput` to `internal/interpreter/host_procedure_transaction_test.go`.
- Extended the local legacy alias fixture with per-write panic injection. The test makes a later distinct location fail, lets its compensation succeed, then makes the canonical alias-group compensation mutate and panic.
- Assertions require one rollback error at canonical input 1, preservation of the original panic through `errors.Is` / `errors.As`, operation label `Write rollback`, exactly one write through the canonical wrapper and none through the duplicate alias wrapper, and `StorageMayBeInconsistent()==true` despite the fixture's mutate-before-panic behavior.
- Commit: `3ddae091`.
- CI status: pending lookup; no test pass is claimed.
- Next: consider a focused audit of Host adapter panic conversion boundaries and distinguish panic-after-mutation from panic-before-mutation only where the adapter contract can provide a reliable signal. Without such a signal, retain the conservative inconsistent-storage result.

---

## P10 canonical ByRef alias compensation failure coverage (2026-12-09)

- Added `TestHostProcedureAliasGroupCompensationFailureIsReportedOnceAtCanonicalInput` to `internal/interpreter/host_procedure_transaction_test.go`.
- Scenario: two distinct wrappers alias one scalar Host cell; a third argument targets a separate cell. The canonical alias write commits, the later cell write fails, compensation of the later cell succeeds, and compensation of the canonical alias group fails.
- Assertions require exactly one rollback error at canonical input index 1 (not duplicate alias input 2), one canonical rollback attempt, zero I/O through the alias wrapper, reverse-order event trace, and `StorageMayBeInconsistent()==true`. The test also records the intentionally unresolved shared value and the restored second cell.
- Commit: `a3ec77ff`.
- CI status: pending lookup; no test pass is claimed until a runner result is available. Prior Actions job logs have been unavailable (`BlobNotFound`).
- Next: inspect legacy `Write` panic/partial-mutation semantics and add a regression for panic during canonical compensation; avoid changing adapter contracts without proving the current panic wrapper and error aggregation behavior.

---

## P10 scalar alias-group compensation regression (2026-12-09)
- CI run `48200248123` (#18044) completed with both Linux and Windows jobs failing. Both job-log retrievals returned `BlobNotFound`; the failure cause is unknown. No test pass is claimed.

- Added `TestHostProcedureWriteFailureCompensatesDistinctAliasGroupsOnce` in `internal/interpreter/host_procedure_transaction_test.go`.
- The call has three ByRef inputs: two distinct wrappers share one stable identity/backing scalar cell; the third targets a separate location. VBA mutates the alias group and the second location. The second location's first Write fails.
- Assertions cover reverse compensation order (`first commit -> second failed write -> second compensation -> first compensation`), one Read/Write path per canonical storage location, zero I/O through the duplicate alias wrapper, restoration of both original values, and no reported rollback errors after successful compensation.
- Commit: `e6c647ee`.
- CI status: pending lookup; previous workflow logs have repeatedly been unavailable (BlobNotFound), so no pass is claimed.
- Next: add the companion case where canonical alias-group compensation itself fails, asserting one rollback attempt and a single rollback error attributed to the canonical input index. Then inspect whether legacy Write failure semantics can be strengthened without breaking adapters that may partially mutate before returning an error.

---

## P10 legacy ByRef alias publication coverage (2026-12-09)
- Corrected commit `046fb00e` did trigger run `48199972528` (#18041); Linux and Windows both failed, and both log fetches again returned `BlobNotFound`. The failure remains undiagnosed; no test pass is claimed.
- Source review caught and corrected a malformed import separator in the new test fixture; correction commit: `046fb00e`. The earlier failed run `48199851729` included the malformed-import revision, so it is not a valid signal about the test behavior. CI for the corrected commit has not yet returned a run.

- Added `TestHostProcedureLegacyAliasesAcrossDistinctWrappersReadAndWriteOnce` to cover the non-transactional Host ByRef path, complementing existing coordinator-transaction alias coverage.
- Two distinct adapter wrappers share one backing storage cell and expose the same stable Host identity. The test asserts one canonical Read, zero alias-wrapper Reads, one canonical Write, zero alias-wrapper Writes, shared final value 12, and identical returned VBA argument snapshots.
- Commits: initial test `b9b5a57d`; corrected shared-cell fixture `ca9b799c`; final pointer-backed fixture `fca3515f`.
- CI lookup for `fca3515f` returned no push workflow runs at observation time. No Go runner is available in this workflow, so compilation and test execution remain unverified.
- Next: add failure-path coverage proving a failed write to a later distinct location compensates each earlier canonical alias group exactly once, and that rollback errors are attributed to canonical storage locations rather than duplicate wrappers.

---

## P10 complete-signature Host argument preflight (2026-12-09)

- Added `TestHostProcedurePreflightsAllArgumentsBeforeSamplingAnyByRefIdentity` in `internal/interpreter/host_procedure_byval_preflight_test.go`.
- The signature deliberately places a valid ByRef argument before an invalid ByVal argument carrying a Host reference. The regression asserts the entire call is rejected with `ErrUnsupportedArgument` and that the earlier valid ByRef identity/lease/read callbacks are never invoked.
- Commit: `e8adbd05`.
- No push workflow run was returned for this commit at lookup time. Previous run `48199173045` failed both Linux and Windows jobs, but its log blobs were unavailable (BlobNotFound); the cause remains unknown. Do not claim tests pass.
- Next: verify this test compiles/runs on a functioning runner, then expand the same preflight barrier to transaction identity and array metadata capabilities; after that resume ByRef alias write-back atomicity and compensation semantics.

---

## P10 Host ByVal / ParamArray preflight expansion (2026-12-09)

- Added explicit ByVal and ParamArray negative tests: a callback-instrumented Host reference must be rejected before identity, lease, or Read callbacks run.
- Added typed-nil ByRef rejection coverage and verified the ByVal preflight returns the unchanged caller value snapshot.
- Test commits: `78872227`, `83998c97`; status/handoff commits: `4fca5c4d`, `7ad2d694`.
- CI run `48199173045` for the first test commit failed both Linux and Windows jobs. Job log retrieval returned BlobNotFound, so the cause is unknown; do not attribute it to a source/test failure or claim success. A later docs-only run also failed/in-progress at observation time; no actionable logs were available.
- Latest ParamArray test commit `83998c97` had no workflow run returned at the time of this update.
- Next: check the new commit's CI run and obtain its uploaded diagnostics artifact. Then add a mixed-signature test proving full argument preflight completes before any earlier valid ByRef identity callback is sampled.

---

## P10 Host argument preflight regressions (2026-12-09)

- Added `internal/interpreter/host_procedure_byval_preflight_test.go`.
- ByVal reference rejection is asserted to occur before adapter identity, lease, or Read callbacks; returned ByVal value snapshot is checked unchanged.
- Typed-nil ByRef reference rejection is covered before optional capability negotiation.
- Commits: test `78872227`; status addendum `4fca5c4d`.
- Tests are committed but not executed in a Go runner; do not claim they pass.
- Next: add ParamArray reference rejection coverage once the exact AST ParamArray representation is confirmed from the parser/semantic declarations; then exercise multi-argument preflight with a ByVal reference following a valid ByRef argument to ensure no earlier ByRef identity callback fires before the full signature is rejected.

---

## P10 Host ByVal argument boundary — value-only staging (2026-12-09)

- Latest code commits: `3aa18ce8` passes Host ByVal arguments as values; `cccfe647` removes the fallback that read `ArgumentReference` during ByVal/ParamArray staging; `bc1e76d` aligns regression fixtures with the value-only contract; `bfbe3846` records the handoff.
- Contract: Host references represent caller-owned storage only for ByRef parameters. ByVal and ParamArray receive cloned `Value` inputs; they must not invoke Host `Read` or retain a caller storage slot. The invocation preflight rejects reference-bearing ByVal/ParamArray inputs before identity sampling, transaction negotiation, lease acquisition, or Host reads.
- Existing positive coverage verifies ByVal array isolation, Object slot-copy semantics, object identity preservation, activation-scoped object leases, and nested object references in Variant arrays.
- Latest CI lookup for `bfbe3846` returned workflow run `48198721446`, conclusion `failure`; combined commit status returned no entries. This is not evidence of a test assertion failure, and no test pass is claimed.
- Next: add explicit negative regressions proving ByVal and ParamArray references are rejected before any adapter callback (including identity/transaction/lease/read callbacks), cover typed-nil references, and verify returned argument snapshots remain unchanged. Then run focused, full, race, vet, and Windows Automation suites on functioning runners.
- Preserve the core rule: ByVal copies the value/array storage as defined by VBA, while an Object value preserves object identity but not the caller's variable slot. Office-specific object models remain outside the language runtime.

---

## P10-3 follow-up — cross-module Static aliases and partial progress (2026-12-09)

- Expanded the mixed Context.Close test so a successful Static Environment in module A is aliased from module B, and a failed Environment is aliased from both modules and Context-level procedure Static storage.
- Stable cleanup order closes A successfully, removes all aliases to A's Environment, then encounters B's injected failure. The failed Environment keeps every alias; both module parents remain alive.
- Retry closes only the failed Environment, removes every remaining alias, and closes the module parents.
- Commits: `47167e0f`, `fb7576b4`, `ac7a2e19`, `a1844c59`.
- Latest commit CI lookup returned no workflow/status. Previous run #17889 failed both jobs, but logs were unavailable; its failed jobs have been re-run to seek fresh diagnostics.
- Next: inspect the rerun outcome and then add/verify targeted lifecycle tests based on available evidence.

---

## P10-3 follow-up — multi-module Static partial progress (2026-12-09)

- Strengthened mixed-outcome Context.Close coverage: stable ordering now closes module A successfully before module B's injected Static failure.
- The test asserts A's aliases are removed and its close is not repeated on retry, while B's aliases and both module parent environments remain retained until retry.
- Commit: `47167e0f`.
- CI lookup and local Go execution remain pending.
- Next: add several aliases across multiple module registries and context-level Static storage, then verify every successful alias is removed globally while every failed alias remains.

---

## P10-3 follow-up — parent lifetime assertions (2026-12-09)

- Added explicit assertions that module parent Environments remain open while a Static cleanup failure is retained and close after the retry succeeds.
- Latest test commit: `78df5de3`.
- The preceding test commit's GitHub Actions run #17879 failed both jobs; job logs were unavailable. The latest assertion commit has no workflow/status result yet.
- Parent lifetime acceptance criterion is now covered; next focus is multi-module partial progress with later failure and accessible test diagnostics.

---

## P10-3 follow-up — Context.Close Static failure boundaries (2026-12-09)

- Context.Close now returns immediately when ResetAllModuleStaticLocals reports an error. This avoids a second same-pass close through context-level Static aliases and retains parent scopes until retry.
- Added tests for shared Module/Context Static failure followed by retry, and mixed success/failure across multiple Static environments.
- Commits: `5e6423d2`, `dc5af079`, `ccd9beaf`.
- CI/local Go verification remains outstanding.
- Next: verify parent environment retention and multi-module partial progress after a later Static failure.

---

## P10-3 follow-up — cross-registry Static Environment aliases (2026-12-09)

- Fixed successful Static Environment cleanup to remove aliases from both Module Static registries and the context-level Procedure Static registry.
- Failure behavior is intentionally different: aliases remain in every registry until the Environment actually closes, preserving retry ownership.
- Added coverage for unvisited context Static aliases during handoff, failed shared scope retry, and ResetAll callback handoff.
- Commits: `9962e629`, `85fbdc3c`, `3beb7aca`.
- CI lookup and local test execution are unavailable so far; compilation and tests remain unverified.
- Next: inspect Context.Close ordering for cross-registry shared environments and mixed success/failure aliases.

---

## P10-3 follow-up — Static alias handoff and Class_Terminate reset boundary (2026-12-09)

- Fixed ResetAllModuleStaticLocals so successful cleanup of a shared Static Environment removes every alias across module registries before returning, including when Release callbacks enqueue new cleanup work.
- Added regression for two modules sharing one Static Environment whose Release callback transfers a Host cleanup obligation. Reset returns ErrHostCleanupPending but leaves neither stale alias behind.
- Added Class_Terminate regression: nested Static reset is rejected during execution, and context teardown performs the ordered reset afterward.
- Commits: `cc322095`, `d69cc24e`, `2dbef657`.
- Latest commit has no CI status entries or push workflow run. Local Go execution remains unavailable; validation is unverified.
- Next: audit aliases shared between module Static registries and context-level procedure Static storage.

---

## P10-3 follow-up — Module/Static and clone rollback reentrancy (2026-12-09)

- Added a context-level clone rollback regression: a Release callback registers a second pending rollback handle during Environment.Close; root scope ownership remains attached until the next Close drains both.
- Added Module-variable and Procedure-Static variable regressions. They verify that cleanup entries registered by Release callbacks defer the appropriate parent teardown and preserve Module/Static registries.
- Existing Environment-level clone queue test already covers FIFO order; this batch extends it through EvaluationContext lifecycle boundaries.
- Commits: `8838a662`, `6a9475ec`, `f8513fb6`, `332db9be`.
- No workflow run or combined status was returned for the latest commits. Local Go test execution remains unavailable; validation is unverified.
- Next: audit shared Environment aliases and class termination callback interactions with Module/Static reset.

---

## P10-3 follow-up — callback-enqueued variable cleanup (2026-12-09)

- Added variable-level pending cleanup accounting. Environment.Close now detects cleanup entries registered by Release callbacks during detached variable cleanup retries and reports `ErrEnvironmentCleanupPending`.
- Added `TestEvaluationContextRetainsEnvironmentForCallbackEnqueuedVariableCleanup`, proving the owner and root Environments remain attached until a second context Close drains the new entry.
- Commits: `0f2048c1`, `fbffe26f`.
- No workflow run is available yet for the latest test commit; local test execution is unavailable, so validation remains unverified.
- Next: audit clone rollback callback paths and add Module/Static scope callback coverage.

---

## P10-3 follow-up — callback-enqueued Environment l-value cleanup (2026-12-09)

- Added a cleanup-only Environment registration path for l-value snapshots transferred by Release callbacks during Close; ordinary execution remains blocked from registering into a closing scope.
- Environment.Close now reports `ErrEnvironmentCleanupPending` when callback-enqueued l-value/clone work remains. This error propagates through `closeTrackedEnvironment`, keeping the context's Environment pointer and parent dependencies attached.
- Added Environment-level and EvaluationContext-level regressions for callback-enqueued snapshots and retry behavior.
- Commits: `e50df625`, `0d0809a0`, `4391e50b`, `44283a04`, `0036dc58`.
- CI run #17843 failed in both jobs, but GitHub returned no job steps and log downloads returned BlobNotFound. Failure cause is unknown; no local test pass is claimed.
- Next: audit clone rollback and variable cleanup callback transfer paths, add module/Static callback coverage, and obtain usable test logs.

---

## P10-3 follow-up — Module and Static Environment l-value dependency coverage (2026-12-09)

- Added `TestEvaluationContextRetainsModuleAndStaticEnvironmentsWhileLValueDependencyIsPending`.
- The test builds a root -> module variables -> module Static chain plus a separate context-owned Static child. While an Environment l-value cleanup token is pending, failed Close must retain all four scopes and their ownership registry links; after token completion, Close must release all four.
- Commit: `dd6347d7d35c5930693e13cc45c2d695007a6e2e`.
- Combined status returned no entries and no push workflow run was returned. Compile/test/race validation remains unverified.
- Next: exercise Release callback reentrancy that registers a fresh Environment l-value cleanup obligation during Close.

---

## P10-3 follow-up — nested Environment l-value dependency coverage (2026-12-09)

- Added `TestEvaluationContextRetainsNestedEnvironmentChainWhileLValueDependencyIsPending`.
- The regression installs a child Environment over the context root and holds an outstanding Environment l-value cleanup token. A failed context Close must leave both child and root open and attached; after token completion, a later Close must finish.
- Commit: `831a835a8e5b349c9017ec1e0ab84f9be7da4346`.
- CI/test validation is pending; no pass is claimed.
- Next: cover module and procedure Static Environments, then callback-enqueued l-value cleanup during Close.

---

## P10-3 / P10 teardown continuation — Environment l-value dependency gate (2026-12-09)

- Identified a phase-ordering gap: the final `EvaluationContext.Close` guard already noticed outstanding `cleanupOwnerEnvironmentLValue` tokens, but `hasPendingCleanupObligations` did not. The context could therefore close root/dependent Environments before the final guard returned a retryable error.
- Updated `hasPendingCleanupObligations` to treat Environment-owned l-value tokens as live dependencies, so parent Environment graphs remain attached until the token is completed.
- Added `TestEvaluationContextRetainsEnvironmentWhileLValueDependencyIsPending`, which asserts the root Environment remains open and attached during the failed Close, then verifies a later Close succeeds after token completion.
- Commits: implementation `c4d1ad91`; regression `cfec393c`.
- No push workflow run was returned for the test commit. Compile/test/race validation remains pending; no pass is claimed.
- Next: cover module, Static, and nested parent Environment graphs plus callback-enqueued l-value cleanup; then run focused/full tests, vet, and race validation.

---

## Inherited member lookup follow-up (2026-12-09)

- Added direct runtime-resolution coverage for a member declared on a cross-library base interface and requested through a derived interface's canonical identity.
- Added a same-named unrelated interface binding to ensure the identity traversal does not leak across Type Library identities.
- Added a fail-closed regression: when the host supplies an explicit but unknown canonical identity, the lookup must not fall back to the legacy VBA type-name index.
- New test file: `internal/interpreter/external_inherited_member_identity_test.go`; commit `e2468fb7`.
- No CI run was returned for the test commit at lookup time; test results are unverified.
- Next: exercise member resolution through a CoClass's default and additional interfaces, verify precedence and ambiguity rules, and add coverage for inherited default members and property accessor triplets.

---

## P10-3 follow-up — qualified interface inheritance (2026-12-09)

- Found a model-validation inconsistency: registration already resolved Interface/Dispatch base references through a qualified TypeReference, but `Library.Validate` rejected `BaseTypeLibrary` for every kind except Alias.
- Fixed validation to permit qualified external bases for Alias, Interface, and Dispatch only, while requiring the referenced library to appear in the declaring library's `References` list. CoClass and other kinds remain rejected.
- Reused the existing canonical identity inheritance graph validation; cross-library interface cycles are detected before registry publication.
- Added positive coverage for cross-library base identity resolution, negative atomicity coverage for a two-library inheritance cycle, and same-library cycle coverage.
- Commits: `a150269a`, `f8f13d22`, `3e09f143`.
- No actionable CI run was returned for the latest commit; do not claim tests passed.
- Next: verify Dispatch-to-Interface and Interface-to-Dispatch base compatibility against typelib semantics; inspect inherited member lookup and default-member traversal across qualified bases; add tests proving base members remain reachable by canonical identity without name collisions.

---

## P10-3 follow-up — Alias compatibility coverage (2026-12-09)

- Added same-library Alias-cycle regression and intrinsic Automation alias regression in `internal/interpreter/external_alias_registration_intrinsic_test.go`.
- The tests ensure a local cycle is rejected before registry publication while an alias such as `TFileOffset = Long` remains legal.
- Commit: `26fbee99`.
- No workflow run was available for this commit when checked. Do not claim tests passed until a run with usable logs is available.
- Next: examine reference-resolution behavior for aliases to previously registered libraries and for aliases with missing local targets; make the distinction between unresolved intrinsic type names and invalid declared type references explicit without breaking provider compatibility. Then continue with canonical interface inheritance graph checks.

---

## P10-3 continuation — registration-time Alias graph validation (2026-12-09)

- Implemented transaction-local Alias graph construction in `registerExternalTypeLibraries` across the libraries participating in one registration transaction.
- Unqualified Alias targets resolve in the declaring library; explicit `BaseTypeLibrary` targets resolve in the named library. Ambiguous targets are rejected. Cross-library cycles are rejected before the registry commit phase.
- Added `internal/interpreter/external_alias_registration_cycle_test.go`: `TestRegisterExternalTypeLibrariesRejectsCrossLibraryAliasCycleAtomically` checks cycle rejection, absence of leaked reference/name-index entries, and successful retry with the first identity.
- Commits: `f46c3c54`, `942cec7d`.
- CI run #17629 failed in both jobs, but GitHub returned no job steps and log download returned BlobNotFound. Treat validation as unknown, not a confirmed source failure or pass.
- Next: review graph validation for compatibility with aliases to intrinsic Automation types and duplicate names, add targeted tests for same-library cycles and unresolved intrinsic aliases, then improve CI observability / run focused and full tests.

---

## P10-3 continuation — indexed Type Library Alias resolution (2026-12-09)

- Added `EvaluationContext.externalTypeNamesByLibrary`: library identity -> normalized type name -> canonical TypeIdentity keys.
- Registration creates/populates this index only in the final commit phase, next to the reference index, so failed registration preflight cannot leak partial index entries.
- Setter object-type Alias resolution now uses the index at each library hop, deduplicates by canonical key, preserves ambiguity/cycle errors, and falls back to map scanning only for manually assembled legacy contexts with no index for that library.
- Added registration-path coverage in `TestExternalPropertyInterfaceIdentityUsesRegisteredTypeNameIndex`.
- Commits: `e1211826`, `7d477d53`, `2e39829e`, `2430035c`.
- CI lookup returned no push runs; no compile/test pass is claimed.
- Next: inspect registration's reference dependency and inheritance resolution to ensure Alias chains cannot jump to an undeclared library; add a test for a missing intermediate-library dependency and then run the full suite with accessible logs.

---

## P10-3 continuation — cross-library setter Alias resolution (2026-12-09)

- Added `internal/interpreter/external_property_alias_resolution_test.go`.
- Regression coverage: multi-hop Alias resolution across three Type Library identities; cross-library cycle rejection; ambiguous same-name interface rejection within one library.
- Commit: `8545adb7cf2b56b3506ec355eb3771541ad6b18b`.
- Validation pending; no push workflow was returned by the initial lookup. Do not claim the new tests compile or pass until a runner provides results.
- Next: implement a canonical per-library type-name index/resolver to avoid scanning all registered type declarations for every Alias hop, while preserving identity scoping, cycle detection, and ambiguity errors. Then run focused/full Linux and Windows suites.

---

## P10-3 continuation — alias to previously registered Type Library (2026-12-09)

- Added `TestRegisterExternalTypeLibraryAcceptsQualifiedAliasToPreviouslyRegisteredLibrary` in `internal/interpreter/external_alias_registration_prior_library_test.go`.
- The target library is registered in one transaction; a later source-library registration must resolve its qualified alias against the already registered identity index and its declared References dependency.
- Commit: `808b14a5638f99643a917aec079147d6a7905575`.
- Validation pending; no usable runner result is available yet.

---

## P10-3 continuation — multi-library alias registration atomicity (2026-12-09)

- Added `TestRegisterExternalTypeLibrariesQualifiedAliasFailureIsAtomicAcrossLibraries` in `internal/interpreter/external_alias_registration_multi_library_atomicity_test.go`.
- The test submits a valid target library followed by a source library with a missing qualified alias dependency. The overall transaction must fail; registering the earlier target library afterward must succeed, proving it was not partially published.
- Commit: `106ef0fb5ddf96ac4698bf5a6f4a009997cf424f`.
- Validation pending; initial push workflow lookup returned no run. Do not claim test success without runner output.
- Next: add coverage for alias dependencies satisfied by libraries registered in earlier transactions, then validate Linux/Windows suites.

---

## P10-3 continuation — qualified alias registration atomicity (2026-12-09)

- Added a regression that first stages a valid interface and then encounters a missing qualified alias target in the same Type Library registration.
- The test retries registration with the same library and interface identities; successful retry proves the failed attempt did not partially publish the earlier declaration.
- Test file: `internal/interpreter/external_alias_registration_atomicity_test.go`.
- Commit: `0d196fd3567958ff5a06125b3d2c4121e0b7190a`.
- Validation pending: no push workflow was returned by the initial query. Do not claim the test compiles or passes until a runner executes it.
- Next: focused/full Linux and Windows validation; extend atomicity tests to multi-library registration and aliases targeting previously registered libraries.

---

## P10-3 continuation — accessor-specific setter argument mapping (2026-12-09)

- Audited indexed external Property Get/Put/PutRef dispatch. The proxy previously evaluated and bound indices against the Get signature, then forwarded the source argument names unchanged to the selected setter. Type Library accessor parameter names are not guaranteed to match across Get, Put, and PutRef, so named index arguments could fail binding or target the wrong setter slot.
- Added `externalPropertySetterIndexArguments`: bind the retained indices against the Get descriptor, remove hidden LCID/retval slots, pair visible index slots with the setter's visible parameters excluding its final assigned-value slot, validate arity/ParamArray shape/omitted-Optional compatibility, then dispatch indices positionally in setter declaration order. The assigned value is appended as the final positional argument. This avoids relying on cross-accessor parameter-name equality.
- Both named and default indexed property proxy writers now use the mapping. Getter snapshots and ByRef index retention remain unchanged.
- Regression fixtures deliberately use different accessor parameter names: Get `index`, Put `key`, and PutRef `slot`. Existing named/default indexed property write tests exercise the mismatch.
- Commits: implementation `818ebb1`, cleanup `ca75cfa`, regression fixtures `40a7668`.
- Validation pending; no local Go compile/test pass is claimed.

---

## P10-3 continuation — default indexed property proxy identity (2026-12-09)

- Found a gap in the default-member path: `registeredExternalDefaultPropertyCell` created a read/write proxy but did not populate `variable.referenceIdentity`. Named indexed external properties already did so. As a result, repeated `object(index)` references could bypass ByRef alias grouping.
- The default-member proxy now derives its identity from the resolved Property Get descriptor, falling back to Put/PutRef descriptor when no getter exists. The getter path canonicalizes the evaluated index arguments using the same bound Type Library parameter mapping used for named properties. Write-only default properties still fail reads as before; their setter-only identity does not imply read capability.
- Extended `TestExternalDefaultMemberCallAndIndexedAssignment` to resolve two equivalent `items(2)` proxies and assert their ByRef identities are non-nil and shared.
- Commits: implementation `4be8d94`; regression `40ca3bd`.
- Validation pending; no local Go compile/test pass is claimed.

---

## P10-3 continuation — Type Library-qualified property identity (2026-12-09)

- Further audit found that external property proxy identity included only the lower-cased interface type name plus member name/DISPID. Two unrelated Type Libraries can export same-named interfaces with colliding DISPIDs; if surfaced through one Host receiver, those proxy identities could be merged incorrectly.
- Added the canonical `typelib.TypeIdentity.Key()` to the proxy identity key. This scopes indexed property aliases by declaring library identity and interface GUID/name/kind. Legacy/manually constructed bound descriptors without a populated TypeIdentity use LibraryIdentity plus normalized TypeName as a conservative fallback.
- Added a regression proving case-insensitive equivalent library GUIDs share identity while distinct libraries with the same interface name and member DISPID do not.
- Commits: implementation `2a3708c`; tests `15b5bb1`.
- Validation pending; CI history continues to report failures without downloadable job logs. No local compile/test pass is claimed.

---

## P10-3 continuation — canonical bound property arguments (2026-12-09)

- Found that external property proxy identity previously encoded source argument names and source order. A COM indexed property called positionally and the same property called with named arguments could therefore receive different proxy identities despite mapping to identical Type Library parameter slots.
- When a bound Type Library member is available, identity now runs the same `BoundExternalMember.BindArguments` mapping used by dispatch, then serializes visible parameter slots in declaration order. Parameter names are canonicalized from the signature; omitted Optional slots remain explicit Missing slots; ParamArray values are serialized in order. LCID and retval slots are excluded.
- Unbound Host member identity retains the prior source-argument behavior because no parameter signature exists to canonicalize against.
- Added regressions for positional vs named calls, reordered named arguments, and omitted Optional slots.
- Commits: implementation `a38bd56`; tests `4628485`.
- Validation pending; no local compile/test pass is claimed.

---

## CI follow-up — composite property index identity (2026-12-09)

- Run #17551 / ID `48156947462` for commit `c32d2cc5` completed with failure in both Go 1.23 jobs.
- Both jobs expose `steps: null`; log retrieval returns `BlobNotFound`. This is insufficient to determine whether the failure is in code, runner setup, or log artifact publication.
- Validation remains unconfirmed. Do not report tests as passing or diagnose the failure without logs.

---

## P10-3 continuation — composite indexed-property identity (2026-12-09)

- Found that indexed Host/registered-property proxy identity formatted cloned `runtime.Variant` values with `%#v`. Cloning Array and UDT Variants creates fresh cleanup bookkeeping, so equal logical index values could produce different identity strings and fail to group aliases.
- Added canonical recursive identity formatting for Array and UDT index values that excludes ownership/cleanup state and includes array bounds, element values, default element value, UDT name/identity, and normalized field names.
- Object-valued index arguments conservatively produce no shared proxy identity until a host-specific identity policy can be applied; the implementation does not infer identity from arbitrary Go object formatting.
- Added equal/different array index and nested-array index regressions.
- Commits: implementation `3789528`; tests `04fcc34`.
- Validation pending; no local test or CI pass is claimed.

---

## CI follow-up — receiver identity correction (2026-12-09)

- Workflow run #17545 / ID `48156282857` for status commit `aeed0834` initially completed with failure in both Go 1.23 jobs, but GitHub returned no job steps and log retrieval failed with `BlobNotFound`.
- Failed jobs were re-queued successfully. The latest observed state is `queued`.
- Treat validation as pending; do not infer a code failure or a passing test result from this run.

---

## P10-3 continuation — correct Host receiver identity semantics (2026-12-09)

- Tightened `externalPropertyReferenceIdentity`: Go comparability is no longer treated as object identity. A non-nil pointer to a non-zero-sized value uses a type-qualified pointer key; value-backed, non-comparable, nil-pointer, and zero-sized receivers must supply `HostObjectIdentity()`.
- Expanded the `runtime.HostObjectIdentity` contract documentation to cover value-backed and zero-sized adapters.
- Added regressions proving equal comparable struct values do not alias without explicit identity, while equal explicit identities do alias and distinct explicit identities remain separate.
- Commits: implementation `c7594b9`, contract `9b703a8`, tests `81b215c`.
- Validation pending; no compile/test/race pass is claimed.

---

## P10-3 continuation — Host storage identity callback panic containment (2026-12-09)

- Added `safeHostObjectIdentity` in `internal/interpreter/external_registry.go` so a panic from a non-comparable Host receiver's `HostObjectIdentity()` callback cannot unwind interpreter l-value identity resolution.
- A missing, empty, or panicking identity provider returns no shared identity. This deliberately avoids inventing an alias key; such receivers retain the existing fallback behavior and are not claimed to have cross-wrapper aliasing.
- Added `TestExternalPropertyReferenceIdentityContainsHostIdentityPanic` in `internal/interpreter/host_member_storage_identity_test.go`.
- Commits: implementation `d57c245`; regression test `035b416`.
- Validation pending. No test or race-detector pass is claimed.

---

## P10-3 follow-up — cross-set test signal ordering correction (2026-12-09)

- Corrected the strengthened cross-set regression to consume the first provider-attempt signal as well as the first successful-acquisition signal before launching set two. This ensures the subsequent attempt signal unambiguously belongs to set two.
- Commit: `d77411b`.
- The test now checks the second acquisition cannot occur until set one's shared-domain lease is released. CI rerun is pending; no test pass claimed.

---

## P10-3 continuation — deterministic cross-set storage-domain exclusion (2026-12-09)

- Strengthened `TestAutomationDispatchReferenceDifferentSetsShareAdapterBatchDomainLock` in `internal/runtime/automation_dispatch_reference_test.go`.
- The fake adapter now exposes separate acquisition-attempt and successful-acquisition signals. The test holds set one's shared-domain lease, waits until set two reaches the provider, and asserts set two neither acquires the domain nor completes during a bounded interval. Only after releasing set one may set two acquire the same domain.
- Commits: `d9eb39c` (test change), `3f63f85` (time import).
- This closes a determinism gap in the previous test: starting the second goroutine and immediately releasing the first lease did not prove the second goroutine had actually contended for the shared lock.
- Validation pending; no test or race-detector result is claimed.

---

## P10-3 continuation — WriteBack versus RetryCompensation serialization (2026-12-09)

- Added `TestAutomationDispatchReferenceSetSerializesRetryAgainstWriteBackCompensation` in `internal/runtime/automation_dispatch_reference_test.go`.
- The test blocks WriteBack inside a failing compensation callback, starts RetryCompensation concurrently, then releases the callback. It verifies retry runs after WriteBack records pending compensation, restores the original caller value, and drains the pending queue.
- Test commit: `79eba3e`; plan update and status addendum follow this entry.
- Validation remains pending: the prior Actions run failed without runner steps/logs; direct job-log retrieval returned a missing-blob response. Do not claim tests or race checks passed.
- Next: continue adapter storage-domain conformance and run focused runtime/interpreter tests plus race detector when a functioning runner is available.

---

## P10-3 continuation — Environment single/batch/Close lease convergence (2026-12-09)

- Confirmed the Environment-backed single-reference lease and batch lease both acquire the declaring Environment's dispatchMu; Environment.Close uses TryLock on that same mutex and rejects teardown while either lease is active.
- Added TestEnvironmentCloseRejectsActiveSingleAndBatchDispatchLeases. It checks both lease types block Close with ErrEnvironmentClosing, release permits Close, and closed scopes reject new lease acquisition.
- Existing TestEnvironmentSingleAndBatchDispatchLeasesShareLifecycleLock covers mutual exclusion in both directions between single and batch leases, including a cross-domain batch containing the same Environment.
- Commits: test bffb269; plan e96eaba; status addendum b22ee5b.
- Validation is pending. The preceding Actions run failed both Go 1.23 jobs without step output or logs; no test or race pass is claimed.
- Next: audit proxy-backed l-values and native Automation caller-storage adapters for single/batch lock identity and cross-set exclusion. Keep Environment's concurrency guarantee narrowly scoped to dispatch-reference lifecycle operations.

---

## P10-3 continuation — indexed Property accessor signature validation (2026-12-08)

- `classIndexedPropertyCell` now validates the Property Get/Let/Set accessor family before exposing a writable reference.
- Setter declarations must contain exactly the Get index parameters plus one trailing value parameter. Index parameter name, type, passing mode, Optional/ParamArray/array flags, dimension count, and default-presence are compared; setter value type must match Get return type.
- Added direct regression tests for matching declarations and mismatches in names, types, passing mode, Optional flag, setter arity, and value type.
- Devlog: `docs/DEVLOG_2026-12-08_CLASS_INDEXED_PROPERTY_BYREF.md`; implementation/test commits: `16a52df`, `145256c`, `a986071`, `cebe937`; devlog commit: `01613d5`.
- Note: default expression values are not yet structurally compared; current check verifies whether defaults are present. Runtime argument binding still handles actual Optional values and named/ParamArray invocation.
- CI execution must be checked after this handoff update.

## P10-3 continuation — read-only indexed Property Get value semantics (2026-12-08)

- Added `TestHostDefaultMemberInvocationKeepsReadOnlyClassPropertyAsValue`: a class indexed Property Get with no Let/Set is evaluated normally and reaches the Host Default Member as a value, without an `ArgumentReference`.
- This guards the distinction between writable indexed Property Get/Let/Set storage and read-only getter expressions, alongside the existing ordinary Function-call value regression.
- Commit: `2768c0010e0d8b47bc4d636be5deba1f00c3063c`; devlog update: `85e713a5ae2b90b87ed4d9d536d7e46afe7afba7`.
- Validation remains pending actual CI runner execution.

## P10-3 follow-up — class method calls remain values (2026-12-08)

- Tightened the Class Indexed Property ByRef preflight in `evaluateDefaultMemberArguments`: only a simple visible object variable whose class declares Property Get plus Property Let/Set is resolved as writable caller storage.
- Ordinary class Function calls remain value expressions and are not exposed as `ArgumentReference`; read-only Property Get expressions also remain on the value path. This avoids rejecting legitimate method-value arguments and avoids speculative evaluation of complex receiver expressions twice.
- Added `TestHostDefaultMemberInvocationKeepsClassMethodCallAsValue` alongside the indexed Property Get/Let ByRef regression.
- Follow-up commits: `fe2eb650bcc76c18e0c0081c08495f71983302de`, `517e1f4273f3096d1ae58424a60ef034844ee4c8`, `ac82b11751054ce8fd1483b5808a06ea61baaf42`, `bcf479e07be87d431614913027fcfc4e7775c840`; devlog update `1f2d46e8b032c9bbce569a04a613e85339c8508f`.
- CI is pending. Do not mark tests passed until a runner actually executes the Go test commands.

## P10-3 continuation — class indexed Property Get ByRef LValues (2026-12-08)

- Added `classIndexedPropertyCell` to resolve class member calls as writable LValues only when the class declares a Property Get and a matching Let or Set accessor. Ordinary class methods are not treated as indexed properties.
- Index expressions are evaluated once and captured for the property cell. Reads use `ReadMemberWithNamedArguments`; writes use `AssignPropertyWithNamedArguments`, preserving the class procedure binder and Let/Set semantics.
- Non-property class calls are rejected as ByRef targets at this point rather than falling through to a second evaluation of index expressions.
- Added `TestHostDefaultMemberInvocationForwardsClassIndexedPropertyByRefReference`, validating Host mutation through `source.Item(2)` and Property Let writeback.
- Commits: implementation `5af215972e6d2d2e1c9a3a65fcf367ac9e25027c`; evaluation guard `108822a9e0f50b8abc054428543053a174013673`; test `c694fa10dbc0ac5ef55d4b25e73388cb3e6bb5a6`; devlog `4527479ff8c9319778fcb43d0ffab92abf15b6bd`.
- Validation pending a successful runner allocation and executed Go test output.

## P10-3 continuation — aliased array-element arguments to Default Member (2026-12-08)

- Added `TestHostDefaultMemberInvocationForwardsAliasedArrayElementReferences` for `obj(items(0), items(0))`.
- The regression checks both Host argument references expose the same non-empty `ArgumentReferenceIdentity`, and sequential writes through the two aliases update the one original array element from 12 to 14.
- Test commit: `2fde64f72632c746ef154605540ef65b2c4aa394`; devlog commit: `30ca93f37bd4a9313929f9b8feefe79168e17746`.
- Validation pending until CI allocates a runner and executes tests.

## P10-3 continuation — default-member array-element ByRef

- Extended `evaluateDefaultMemberArguments` to recognize parser-produced array-element calls such as `items(0)` as l-values only when the callee is a visible array variable. Ordinary function calls remain value expressions and are not evaluated speculatively as references.
- Added `TestHostDefaultMemberInvocationForwardsArrayElementByRefReference`; the Host default member mutates the forwarded reference and the test checks the original array element is updated.
- This slice now forwards ByRef references for simple variables, member properties, explicit index expressions, and ordinary VBA array-element call syntax.
- Implementation commit: `4ed7234651563bc483ebfa630e7e136be2c413a4`; test commit: `8bf5b98820822277b847876d74c7a0cc67fc034b`; devlog commit: `e2b9c64f502ad8069a292fd46a3b4b3381a1e602`.
- Validation remains pending; previous Actions jobs failed before runner allocation. Do not report tests as passing without an executed Go test log.

## P10-3 continuation — default-member member/index l-value ByRef forwarding

- Extended `evaluateDefaultMemberArguments` to resolve explicit `MemberExpression` and `IndexExpression` arguments as l-values, read them once, and forward a live argument reference unless the target is constant.
- Added `TestHostDefaultMemberInvocationForwardsMemberPropertyByRefReference`: a Host default member writes through a ByRef argument supplied as `source.Value`; the test verifies the source property is updated through its assignment path.
- Arbitrary `CallExpression` values intentionally remain value-only because speculative l-value resolution could execute a function twice. A future signature-aware resolver can safely distinguish indexed properties from ordinary function calls.
- Implementation commits: `3b1b175677989cd3725acdfce77ac30ec89732e8`, `72b6c2235f95b2124d02356f3994d254051c9614`; test commit: `835022bc7ad6ccde8c9d07c36b4810c0d4ef2b68`; devlog commit: `7ef681ac927680421417fe6782ddf1dfbe285c0e`.
- Validation pending until Go 1.23 CI jobs execute on allocated runners.

## CI status — latest multi-index ByRef regression

- Workflow run #16467 (ID `48054170365`) for handoff commit `e0f26c59eda703cf33216e391ea39ee6b302d74b` completed with both Go 1.23 jobs failing before execution.
- Both jobs report `runner_id=0`, empty `runner_name`, and empty `steps`; this is runner-allocation failure, not a compile/test result.
- The new regression uses the existing `runtime.DispatchArgument` type and the established DispatchReference contract. A successful allocated runner is still required for validation.

## P10-3 continuation — reordered named multi-index Host ByRef alias

- Added an end-to-end external Automation regression in `internal/interpreter/host_member_test.go`.
- The test passes the same logical two-index Host property to two ByRef parameters with reversed named-argument order. It checks shared `DispatchReferenceIdentity`, cross-alias visibility of writes, Property Put persistence, and preservation of both index slots.
- Test commit: `d0639c37b8b60e2b8c7a0af3554b2e90550241ef`; devlog commit: `5be15391542e98d451e435e00dabf927ad637f39`.
- Validation is pending; no successful Go 1.23 Actions run has been observed. Do not mark this test as passing until a runner executes it.

## P10-3 continuation — multi-argument named Host identity

- Extended `internal/interpreter/host_member_storage_identity_test.go` to cover indexed Host properties with two named index arguments.
- Assertions cover case-insensitive member names, stable identity for the same receiver/member/named values, distinct identity when either index value changes, and distinct identity when an argument name changes.
- Devlog: `docs/DEVLOG_2026-12-08_NAMED_INDEXED_HOST_IDENTITY.md`.
- Test commit: `ab4dcf745cfb2666d16cacb574580a9d3dc01a98`; devlog commit: `fb250f9834ba815e4cb88349e97962d2650ed7e9`.
- Validation pending. Previous CI failure was runner allocation failure (runner ID 0, empty steps); no compile/test conclusion can be drawn.

## P10-3 continuation — indexed explicit Host identity regression

- Extended `internal/interpreter/host_member_explicit_identity_transaction_test.go` with a non-comparable slice-backed indexed Host adapter.
- The AST-level tests cover duplicate `ReDim obj.Item(0)` and `Erase obj.Item(0)` targets. They assert that the stable receiver identity plus evaluated index is recognized before any Host write, and that original array bounds/content remain intact.
- Test commit: `9ccf3d3fc8bea54410baf4204f365ea4c25b95e1`; devlog refinement: `d0fc0673864c305b7541449cc9fde98d7c62558e`.
- CI run #16457 (ID `48053541552`) failed both Go 1.23 jobs before runner allocation: `runner_id=0`, no runner name, and empty step arrays. This is infrastructure failure, not evidence of a compile/test failure or pass. Validation remains pending.

## Latest continuation — explicit identity for non-comparable Host transaction targets

- Added `internal/interpreter/host_member_explicit_identity_transaction_test.go`.
- The regression uses a slice-backed, therefore non-comparable, Host receiver implementing `HostObjectIdentity() string`. It executes duplicate-target `ReDim` and `Erase` statements and asserts rejection occurs before Host writes, with original array bounds and contents preserved.
- Devlog: `docs/DEVLOG_2026-12-08_EXPLICIT_HOST_IDENTITY_TRANSACTION.md`.
- Commits: test `0ecc26416b059e6f66271a9039441896aa3e0a37`; devlog `121b96500b68971d956a01c4d299ae642fcff69e`.
- Validation is pending. No local Go toolchain execution is available in this workflow, and commit creation is not test evidence. Obtain an allocated Go 1.23 runner before marking this regression validated.
- Next P10-3 slice: extend the same explicit identity guarantee to indexed Host members (including named index argument normalization), then cover aliasing where a default-member index reference is also passed through a setter-side ByRef callback. Keep one-time evaluation and cleanup-on-error assertions in the same end-to-end tests.

---

## P10-3 scope clarification

- Returned-value writeback currently supports scalar Variant subtypes that implement `Variant.Equal`. Composite/object values are intentionally not guessed or deep-compared; Hosts must write them directly through the supplied reference. Full composite and typed ByRef validation remains open.
- Latest code commit: `16846d70aed4e04102fa6a054c2829a1c74546fb`.

---

## Latest continuation — Default-member ByRef index references (P10-3 first slice)

- Runtime: optional `DefaultMemberInvokerWithArgumentReferences` capability; legacy interfaces preserved.
- Interpreter: simple identifier index expressions capture the live caller cell once and carry its reference with positional or named arguments. This is used for ordinary default-member invocation and default-member getter LValues. Constants/compound expressions are not exposed as references.
- Public adapter: forwards references to HostObject; if the Host returns changed scalar argument values, the adapter writes them back. It first detects unchanged returned snapshots so direct writes through the reference are not reverted. Composite/object return-value writeback is deferred; Host must write those directly through Reference.
- Tests: positional and named interpreter forwarding; public bridge direct-reference write and returned-value writeback.
- Latest code commit: `d912b3966f6817c7a6128696885904b412a3832a`; documentation to follow.
- Remaining P10-3: member/array/nested LValues, one-time evaluation and proxy alias identity; Let/Set setter-side ByRef; duplicate alias tests; typed validation and cleanup/failure behavior.
- CI run #16447 failed both jobs; step arrays were empty and the logs artifact returned BlobNotFound. No tests are claimed to pass. Local Go execution and gofmt were not available.

---

## P10-2 verification note

- Latest docs commit: `4cae6a9d33e668251b97008b1fa59996d8568378`; latest code commit in this batch: `770807d54614fb12796ae1e254afe54234816fbb`.
- Actions run #16432 failed both jobs before returning steps/logs. No compile/test result is confirmed. Local clone/test was unavailable due network DNS resolution failure.
- P10-3 next: design and implement ByRef index argument capture/write-back for named and positional default-member l-values, preserving caller storage identity, one-time expression evaluation, alias semantics, and cleanup on failure.

---

## Latest continuation — Named default-member arguments (P10-2)

- Runtime contracts added: `NamedDefaultMemberInvoker`, `NamedDefaultMemberLetWriter`, `NamedDefaultMemberSetWriter`, plus optional outcome-aware Set writer.
- Interpreter: named default-member LValues preserve argument names and source order for Get/Let/Set; ordinary expression invocation now handles named default-member arguments too.
- Public bridge: `govba.go` forwards named default Get/Let/Set to the public HostObject's named default invocation/assignment methods.
- Regression tests cover named default Let/Set LValues, normal named default invocation, and the public adapter bridge.
- Main commits: `c8d8076`, `46fe003`, `f39da9c`, `4f24fa6`, `f36b06b`, `7df183a`, `2ba1f47`, `dac5f8e`, `770807d`.
- CI run #16429 failed both Go 1.23 Linux and Windows jobs before producing visible steps/logs. Do not claim tests passed.
- Next: P10-3 ByRef index-argument capture/write-back, including one-time evaluation, original storage identity, aliases, and cleanup on failure. Also obtain real runner logs before claiming validation.

---

## Latest continuation — Outcome-aware default-member Property Let

- Added `runtime.DefaultMemberLetWriterWithOutcome` as an optional capability; the legacy `DefaultMemberLetWriter` remains source-compatible.
- `defaultMemberCell` now prefers the outcome-aware Let writer. It marks `committed=true, err!=nil` as a published assignment and rejects `committed=false, err=nil`.
- Added parsed regressions in `internal/interpreter/host_member_test.go` for both outcomes. The test adapter keeps legacy success behavior unless the explicit no-commit test flag is set.
- Commits: `fd135d1` (contract), `18f1f14` (interpreter), `f020dd3` (tests), `03dc1d1` (contract docs), `9b575f9` / `f38a560` / `15f67bd` (test cleanup).
- Actions run #16415 failed before job steps/logs were available for both Linux and Windows; no test execution is confirmed.
- Next: add ReDim/Erase multi-target compensation coverage for default-member Let only if that l-value form is supported by the current grammar; then continue named default-member argument contracts. Obtain actual Go 1.23 runner logs before claiming validation.

---

## Latest continuation — Default-member assignment audit

- Current main includes parsed Host default-member Let/Set l-values for positional arguments, with outcome-aware Set handling and regression coverage for post-publication errors and `committed=false, err=nil`.
- The plan item for named-indexed/default-member Set outcome integration is complete.
- Next implementation batch: add an outcome-aware default-member Property Let contract and route it through the same committed-write marker used by array transaction compensation; then add parsed ReDim/Erase regressions where a default-member Let publishes and fails.
- Follow with named default-member argument contracts/adapter bridging and ByRef index capture only after the Let outcome path is covered.
- Validation remains a hard gate: recent Actions jobs failed before runner steps/logs were available. Do not claim gofmt, focused tests, full tests, race, or vet passed until a functioning Go 1.23 Linux/Windows runner reports results.

---

## Latest continuation — Host Property Get read-count regression

- Added `TestByRefHostPropertyGetterIsNotRepeatedDuringArgumentBinding` to `internal/interpreter/host_member_test.go`.
- It verifies a Host Property Get used as a ByRef l-value is not re-invoked by the callee's parameter preflight after a later argument expression changes the property.
- Expected getter count: 1 during argument capture. Expected setter count: 1 from the later argument expression.
- Commit: `bd1671f76ed16bf0c1e0b60c120fcd146e7a7460`.
- Test remains unverified pending a functioning runner.
- Next: inspect ByRef write-through after callee execution and host setter failure/handler interaction, without assuming Property Get/Let semantics beyond the adapter contract.

---

## Latest continuation — ByRef dynamic-array rank refresh

- Added `TestByRefDynamicArrayRefreshesAfterLaterArgumentChangesRank` in `internal/interpreter/byref_argument_refresh_test.go`.
- Scenario: first argument captures a rank-1 array; second argument expression Erases and ReDims the same storage to rank 2; receiving procedure requires a rank-2 ByRef array.
- Expected result: 91 (84 + 7). This complements the existing erase-to-unallocated refresh test by exercising a live rank change before callee-frame binding.
- Commit: `bef718bb06612624364d9d17959b3722b4c38882`.
- Actions #16135 has no job steps/logs for either Windows or Linux; do not claim test pass.
- Next: inspect adjacent proxy refresh behavior and ensure host-backed getters are not re-invoked during ByRef binding; then obtain a functioning Go 1.23 validation run.

---

## Latest continuation — Property Get/Set accessor-owned handlers

- Added `TestPropertyGetAndSetOptionalByRefAccessorOwnHandler` in `internal/interpreter/property_get_set_optional_byref_accessor_handler_test.go`.
- Covers Property Get and Property Set local handlers, nested Optional Variant ByRef mutation then error 723, Resume Next, default-local versus explicit-caller storage, and frame/handler-state restoration.
- Commit: `87e05a1db015d96c8c67a43bedfdaa25f5fd15ee`.
- No successful Go test execution is claimed. CI has repeatedly failed before runner allocation (runner_id=0, no steps/logs).
- Next: inspect actual parameter binding and resume-state implementation for concrete defects; avoid adding only more near-duplicate tests. Restore a functioning validation runner before relying on regression results.

---

## Latest continuation — Property Let accessor-owned error handler

- Added `TestPropertyLetOptionalByRefAccessorOwnHandlerPreservesStorage` in `internal/interpreter/property_let_optional_byref_accessor_handler_test.go`.
- The Property Let handler catches nested error 723 after Optional Variant ByRef mutation and uses Resume Next; test asserts omitted default stays local, explicit caller storage writes through, and handler/frame state is restored.
- Commit: `1a249d028863ede2d64cdcfe36b47e974f7fa654`.
- CI run #16124: Linux and Windows jobs failed before exposing steps/logs (steps=null, logs_url=null). Test remains unexecuted.
- Next: extend accessor-owned handler coverage to Property Get and Property Set only after this test can be run on a functioning runner; prioritize getting a real Go 1.23 execution result.

---

## Latest continuation — accessor-local Optional ByRef handlers

- Added Property Get/Let/Set coverage where each accessor owns an `On Error GoTo` handler, catches a nested mutation/error 723, and executes `Resume Next`.
- Tests both omitted Optional default storage and explicit caller ByRef aliasing; checks Err.Number and handler-state isolation.
- Test: `internal/interpreter/procedure_optional_byref_accessor_nested_error_test.go`; commit `a0091c6a83013262c188a89ce38a499cc1f4174f`.
- CI run #16119: both Ubuntu and Windows jobs failed before runner allocation (`runner_id: 0`, no steps, no runner name); no source validation is available.
- Next: obtain a runner-backed Go 1.23 test run, then fix any real compile/test failures before extending the language surface.

---

## Latest continuation — Optional ByRef accessors and intermediate error handler

- Added Property Get/Let/Set nested Optional Variant ByRef error-path coverage: omitted defaults remain accessor-local, while explicitly supplied variables retain caller aliasing across a nested mutation followed by error 721.
- Added an intermediate procedure with its own `On Error GoTo` handler; the nested mutation/error 722 is handled at the intermediate frame, Resume Next continues after the failed call, and both omitted/supplied storage cases are asserted.
- Test file: `internal/interpreter/procedure_optional_byref_accessor_nested_error_test.go`.
- Test commits: `9cba6bbc3ea0629aa851dee19cc4e595423d16ca`, `857af90b0e31ca187dcf1c775a7d584dba4897f5`, `5ce8ec1828c9042bf4f148439efc2a44f1af9866`, `0d763871e4d9b41cb6f56c4277140c2691c57542`.
- Not compiled or executed. Actions run #16107 (run ID `48017270358`) failed both jobs immediately. The API reports `runner_id: 0`, empty `steps`, and no runner name for both Ubuntu and Windows jobs; the retry (attempt 2) has the same state. Job-log retrieval returns `BlobNotFound`. This points to a runner-allocation/service-level failure before any workflow step executes, not a test assertion or compilation failure. Obtain a functioning runner or repair workflow observability before claiming validation; confirm reference behavior against Microsoft VBA.

---

## Latest continuation — Optional ByRef accessor error unwinding

- Added `internal/interpreter/procedure_optional_byref_accessor_nested_error_test.go` for Property Get/Let/Set nested ByRef mutation followed by error 721.
- Each accessor tests omitted default storage separately from explicit caller-variable aliasing, and checks Resume Next, Err metadata, and frame restoration.
- Test commit: `9cba6bbc3ea0629aa851dee19cc4e595423d16ca`; devlog: `docs/DEVLOG_2026-12-08_OPTIONAL_BYREF_ACCESSOR_NESTED_ERROR.md`.
- Not compiled or executed. Latest Actions run #16097 has two failed Go 1.23 jobs with no steps/logs.
- Next: add an intermediate procedure with an active handler while a nested forwarded ByRef mutation fails; then obtain actual runner-backed validation and VBA reference evidence.

---

## Latest continuation — Optional ByRef nested error unwind

- Added `internal/interpreter/procedure_optional_byref_nested_error_test.go` (commit `82817b3a7bc2c7258b3e83276e40d1b4527b6dfb`).
- A leaf procedure mutates a forwarded Optional Variant ByRef value then raises. Omitted default storage remains local; an explicitly supplied caller variable receives the mutation (30 → 31). Caller Resume Next, Err metadata, and frame restoration are checked.
- Devlog: `docs/DEVLOG_2026-12-08_OPTIONAL_BYREF_NESTED_ERROR.md`.
- Not compiled/run; Actions jobs have no steps/logs.
- Next: extend the error-unwind/storage-boundary matrix to Property Get/Let/Set, then test nested errors with an active intermediate handler.

---

## Latest continuation — partial side effects before later default failure

- Added `internal/interpreter/procedure_optional_default_partial_failure_test.go` (commit `a748256c13987b25bea191801dc6b34bcf3e9990`).
- A side-effecting explicit argument and first default complete before a later default raises. The test expects sequence=2 to remain, the callee body not to run, the explicit ByRef target to remain unchanged, and caller Resume Next/frame cleanup to work.
- Devlog: `docs/DEVLOG_2026-12-08_OPTIONAL_DEFAULT_PARTIAL_FAILURE.md`.
- Not compiled/run; Actions jobs have no steps/logs.
- Next: test nested ByRef mutation followed by an error in the nested callee; determine whether mutation is visible at caller storage.

---

## Latest continuation — default evaluation order

- Added `internal/interpreter/procedure_optional_default_evaluation_order_test.go` (commit `f187e05ba265379a1403d9e950c09daf6c302a5f`).
- It asserts explicit side-effecting arguments execute before omitted defaults; defaults then execute once each in parameter declaration order. Expected sequence: 1 (explicit), 2 (first default), 3 (second default), result 231.
- Devlog: `docs/DEVLOG_2026-12-08_OPTIONAL_DEFAULT_EVALUATION_ORDER.md`.
- Treat this as a test of current interpreter behavior pending VBA compatibility confirmation.
- Tests remain uncompiled/unexecuted; Actions has no job steps/logs.
- Next: validate order against VBA and add nested error-path coverage for failures during later defaults and nested ByRef calls.

---

## Latest continuation — all accessor kinds covered for nested Optional ByRef forwarding

- Added Get test: `internal/interpreter/property_get_optional_byref_nested_forwarding_test.go` (commit `ab94d7a8ca9484e01f3a59f198875d33b6b0f114`).
- Added Set test: `internal/interpreter/property_set_optional_byref_nested_forwarding_test.go` (commit `55f0f2934a73f6f81a5791811fa5c629004ce1f3`).
- Together with the Let test, these cover omitted default local storage and supplied caller-variable aliasing through nested ByRef forwarding for Get/Let/Set, including frame cleanup assertions.
- Devlog: `docs/DEVLOG_2026-12-08_GET_SET_NESTED_BYREF_FORWARDING.md`.
- Tests are not compiled/run; Actions currently exposes no job steps/logs.
- Next: inspect and test default-expression declaration scope and side-effect evaluation order; then nested error-path cleanup.

---

## Latest continuation — nested ByRef forwarding

- Added `internal/interpreter/property_let_optional_byref_nested_forwarding_test.go`.
- It verifies nested ByRef forwarding preserves the boundary between an omitted default (local storage) and an explicitly supplied caller variable (true alias).
- It also checks that execution/call frames are restored after success.
- Commit: `4e575b2b0d8e4e69a07b523dde5cdc8c8f155e5c`; devlog: `docs/DEVLOG_2026-12-08_OPTIONAL_BYREF_NESTED_FORWARDING.md`.
- Not compiled or run. Next add equivalent Get/Set forwarding tests and inspect default-expression side effects and error cleanup.

---

## Latest continuation — Optional Variant ByRef defaults across Get/Let/Set

- Added `property_set_optional_byref_variant_default_test.go` and `property_get_optional_byref_variant_default_test.go`; Property Let coverage was added in the immediately preceding batch.
- All three accessors now have a test for omitted Optional Variant ByRef defaults being local and explicit supplied variables retaining ByRef aliasing/write-back.
- Commits: Set `9b7fc8f2194a19f205422664060ebcc2f9f73118`; Get `4c6cfad9c7aaa0a1298a1ab7ba905d7c653e011f`.
- Devlog: `docs/DEVLOG_2026-12-08_PROPERTY_ACCESSOR_OPTIONAL_VARIANT_DEFAULTS.md`.
- Tests remain unexecuted; prior CI jobs had no runner steps. Next inspect shared binder/property dispatch for nested forwarding and error-path consistency before changing runtime code.

---

## Latest continuation — Property Let Optional Variant ByRef default

- Added `internal/interpreter/property_let_optional_byref_variant_default_test.go`.
- The test asserts an omitted Optional Variant ByRef default is local to the accessor (mutations do not affect caller storage), while an explicitly supplied variable aliases caller storage and is updated.
- Commit: `141c9578e85b672bd81d8ef21f4e9ab283c7c9dc`; devlog: `docs/DEVLOG_2026-12-08_PROPERTY_LET_OPTIONAL_VARIANT_DEFAULT.md`.
- No compile/test result is available yet. Continue by adding the equivalent Property Set case, then Get, and seek real CI execution.

---

## Latest continuation — Property Set Optional ByRef Variant Missing state

- Added `internal/interpreter/property_set_optional_byref_variant_missing_test.go`; the Property Set accessor now has explicit test cases for omitted, named-omitted, Empty, and Nothing index values.
- Commit: `9a82e92a78059d56c515a68ac290f36369e92534`; devlog: `docs/DEVLOG_2026-12-08_PROPERTY_SET_OPTIONAL_BYREF_VARIANT.md`.
- Property Get/Let/Set now all have direct regression-test coverage for Missing versus explicit Empty/Nothing. None of the new tests has been compiled or executed due to runner allocation/log retrieval failures.
- Next: obtain executable CI evidence, then test Optional Variant defaults and nested ByRef forwarding.

---

### CI observation after Property Let Optional Variant test

- Push run `48008729365` for test commit `010e9c4b75ba83d49ff23a6581ba41b25a237bdf` failed on both Go 1.23 jobs.
- Both jobs returned zero execution steps; both log downloads returned BlobNotFound. This is still no compiler or test diagnostic and does not establish a source failure or a pass.
- The new Property Let test remains unverified until an actual runner executes it.

## Latest continuation — Property Let Optional ByRef Variant Missing state

- Added `internal/interpreter/property_let_optional_byref_variant_missing_test.go` to verify omitted and named-omitted Optional Variant ByRef arguments remain Missing through Property Let dispatch, while explicit Empty and Nothing do not.
- Commit: `010e9c4b75ba83d49ff23a6581ba41b25a237bdf`; devlog: `docs/DEVLOG_2026-12-08_PROPERTY_LET_OPTIONAL_BYREF_VARIANT.md`.
- No runtime change was made. The test is not yet compiled or executed; CI retry still fails before runner allocation with no steps/logs.
- Next: obtain runner-backed validation, then add Property Set parity coverage and resume broader compatibility work.

---

## Latest continuation — Optional ByRef test import correction

- Static review found and removed a duplicate `internal/runtime` import in `internal/interpreter/property_optional_byref_test.go`.
- Commit: `e61ed2c3244783a5b14ed2b10dccaaa5e5c6c439`; devlog: `docs/DEVLOG_2026-12-08_OPTIONAL_BYREF_IMPORT_FIX.md`.
- No Go toolchain execution was available. Formatting, compile, focused/full tests, race, vet, and Windows Automation remain unverified.
- Previous push run `48008006676` had no allocated runner steps or logs; trigger/inspect a fresh run and require actionable evidence.

---

## Follow-up correction — Optional ByRef Variant test arguments

- Corrected the explicit Empty/Nothing cases to pass named Variant variables (`emptyValue`, `nothingValue`) rather than literals. This ensures those explicit values satisfy the ByRef caller-storage requirement and the test isolates Missing-state semantics.
- Latest test-file commit: `533880d7d6db0e43881279309c3f3fa25195fae6`; devlog update: `6a10499915d8e651481a2db021a4f48beb57f165`.
- No test execution has been performed; keep validation status unverified until a runner executes the suite.

---

## Latest continuation — Optional ByRef Variant Missing state in Property Get

- Added `TestPropertyGetOptionalByRefVariantPreservesMissingState` in `internal/interpreter/property_optional_byref_test.go`.
- Covers an Optional Variant ByRef Property Get argument across omitted call, named omitted placeholder, explicit Empty, and explicit Nothing. Omitted forms must satisfy IsMissing; explicit values must not. This confirms the Property Get path's no-caller-cell semantics for an omitted Optional ByRef argument.
- Commit: `cbc7488d4110717399ca96cad20a8f8270b163f4`; devlog: `bf62f94801c003de54179bea3e1fc56c47aee7c5`.
- Validation remains unverified: no local Go execution; recent Actions jobs fail before runner allocation (runner_id 0, zero steps).
- Next: obtain runner-backed execution for this case and the broader Optional/ByRef Property Let/Set suite before further expanding coverage.

---

## Latest continuation — named Property Let parenthesized/true ByRef slots

- Added `TestPropertyLetNestedNamedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext`.
- Property Let receives a parenthesized actual (temporary) and a true caller ByRef actual in reverse named order, then forwards both through another procedure frame with another named reordering. The callee mutates both and raises error 787; caller Resume Next continues.
- Expected final caller value 106 distinguishes temporary isolation from true ByRef write-through, followed by caller continuation +100. Err metadata, frame restoration, and handler cleanup are asserted.
- Commit: `e28b1c7c1df2448fb431c347628dc28c2fe28d39`; devlog: `29549fdd188e5b69a5f6b1ad8efe9e4db04c158a`.
- Validation remains unverified: no local Go execution; recent Actions jobs have runner_id 0 and zero steps.
- Next: obtain a runner-backed execution path and run focused Property Let/Set ByRef integration tests before growing this matrix.

---

## Latest continuation — named/reordered nested Property Set ByRef aliases

- Added `TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext`: the same caller variable is bound to two indexed ByRef parameters in reverse named order; the accessor forwards them in reverse named order again. The inner procedure mutates both and raises error 786; caller Resume Next continues. Expected final value: 116.
- Commit: `6f8a373f2a75b4d8110ddffda83d7ad8fba0ad76`; devlog updated in `3085b665a1894c2868f3a5f064aa8429157e87ed`.
- Reviewed argument binding plan, preflight, slot allocation, and execution files. No concrete implementation defect was established, so no speculative runtime edit was made.
- Current Actions run #15982 has runner_id 0 / zero steps for both jobs. Rerun attempt returned API 404 through the connected integration. No Go tests or formatting have been run.
- Next: secure actual local/CI Go execution and use failures to drive implementation work; avoid adding many unexecuted near-duplicate tests.

---

## Latest continuation — named/reordered duplicate ByRef aliases in Property Set

- Added `TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext`.
- Caller binds the same variable to both ByRef indexed parameters in reverse named order; the Property Set body forwards both in reverse named order again. The inner procedure mutates both aliases and raises error 786; caller Resume Next continues.
- Expected final value 116 proves shared storage survives repeated name-based argument reordering. Err metadata, frame restoration, and handler cleanup are asserted.
- Commit: `6f8a373f2a75b4d8110ddffda83d7ad8fba0ad76`; devlog: `41af4846a94a4eec725bc15b0d077671e7390504`.
- Validation unverified: no local Go execution; recent Actions jobs have runner_id 0 and zero steps.
- Next: inspect argument-binding plan, preflight, and slot implementation for actual semantic gaps; prioritize executable CI over more overlapping regression cases.

---

## Latest continuation — parenthesized temporary boundary in nested Property Set

- Added `TestPropertySetNestedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext`.
- First indexed actual is parenthesized and must become a temporary; second actual is a true caller ByRef alias. Both pass through a second procedure frame, mutate, and raise error 785.
- Expected caller value 115 distinguishes the slots: temporary write is isolated; genuine ByRef write persists; caller Resume Next then adds 100. Err metadata, frame restoration, and handler cleanup are checked.
- Commit: `ba555a57255f2ba0343648a2ea339fc8bc47c8aa`; devlog: `41bb19a29410505e670619785608f48d51e16b20`.
- Validation remains unverified: no local Go execution and Actions jobs have failed before runner assignment (runner_id 0, zero steps).
- Next: avoid duplicative test growth; seek actual Go runner execution. Add a Property Let counterpart only if it exercises a distinct binding path.

---

## Latest continuation — nested duplicate ByRef alias through Property Set

- Added `TestPropertySetNestedDuplicateByRefIndicesResumeNextKeepsAssignedObjectIsolated`.
- The same caller Long variable is supplied twice to ByRef index formals of an indexed Property Set and forwarded through another procedure frame. The inner procedure mutates both aliases and raises error 784; caller Resume Next captures the error and continues.
- Expected final index value 116 proves shared-cell aliasing. The explicit ByVal implicit assigned-object parameter is checked for unchanged caller object identity. Err metadata, frame restoration, and handler cleanup are asserted.
- Commit: `cbf202405f18ca0fe9cc758df684f8529ea23ea1`; devlog: `a32e2594dfa61756b64ae7eeeec484d4d533a62d`.
- Validation remains unverified: no local Go execution; recent Actions jobs fail before runner assignment with zero steps.
- Next: audit the broader binding matrix (duplicate actuals, parentheses-forced temporaries, named/reordered arguments, and implicit Property Set value) and obtain actual runner-backed test results before treating this area as complete.

---

## Latest continuation — nested duplicate ByRef alias through Property Let

- Added `TestPropertyLetNestedForwardingPreservesDuplicateByRefAliasOnResumeNext`: the same caller variable is supplied to two ByRef Property Let index parameters, forwarded through an additional procedure frame, mutated sequentially through both aliases, and followed by error 783.
- Caller `On Error Resume Next` captures Err.Number and continues. Expected final value 116 proves both forwarded formals observe the same caller cell, rather than independent copies. Assertions cover Err metadata, frame restoration, and handler cleanup.
- Explicitly declared the captured error variable for `Option Explicit`.
- Commits: `b68735c0` (initial test), `72431ab87facb3a20604635dade4870099043164` (declaration fix), `35456c4ed6a653f850b5eb62cf3b6670d7ced636` (devlog).
- Validation unverified: no local Go run; Actions still fail before runner assignment, and job-log downloads return 404.
- Next: inspect Property Set's implicit value parameter and add equivalent duplicate-alias/object-slot coverage without assuming Let/Set binding is identical.

---

## Latest continuation — nested Property Let/Set ByRef Resume Next forwarding

- Extended `TestPropertyLetAndSetByRefErrorsFlowThroughCallerResumeNext` so Property Let and Property Set each forward both ByRef arguments through an intermediate standard-module procedure before mutation and error.
- Let forwarding mutates index and Variant value, then raises 781; Set forwarding mutates index and replaces the caller object slot with Nothing, then raises 782.
- Caller `On Error Resume Next` assertions still verify Err.Number, continuation, visible ByRef writes, final Err metadata, and restored frames.
- Test commit: `113132675f06372c72e1f6a0e198e7886806f1b7`; devlog commit: `4eb17830787319122e59b591acea5baa995651e4`.
- Validation remains unverified: no local Go run; Actions jobs have `runner_id: 0` and no steps.
- Next: add duplicate-alias nested forwarding failure coverage if supported by existing argument binding, and diagnose runner allocation failure.

---

## Latest continuation — Resume Next cleanup assertion placement correction

- Review found the prior cleanup-isolation assertion had matched the first identical `Context.Close` block and landed in the panic test, where the returned-error sentinel assertion was vacuous.
- Moved it to `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError`; the panic test now contains no unrelated sentinel check.
- Code correction: `b9f45a857b136270a4fa7339ce853e9b918088ba`.
- Devlog: `df67f9a5bcd83afb6a1b8b3d3ee321c2ab409799`.
- Validation remains unavailable: GitHub Actions jobs have failed before runner assignment (`runner_id: 0`, no steps). No test pass is claimed.
- Next: add nested indexed Property Let/Set ByRef cleanup coverage only after mapping the existing setter forwarding ownership path; restore actionable CI first.

---

## Latest continuation — independent Resume Next and context teardown errors

- Extended `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError` to assert that the later `Context.Close` cleanup failure does not wrap or re-expose the already handled procedure error.
- This records the boundary between VBA's caller-side `On Error Resume Next` handling and the separate Go-side resource teardown phase; the retained indexed-l-value snapshot still has its own retryable Release obligation.
- Commit: `8181d0938ae3`.
- Validation: not executed locally. The latest GitHub Actions jobs are failing before runner assignment (`runner_id: 0`, empty `steps`); this is infrastructure evidence, not a source-level test result. Do not claim formatting, focused tests, full suite, race, vet, or Windows Automation passed.
- Next: obtain actionable CI execution, then continue indexed Property Get/Let/Set ByRef forwarding coverage for cleanup failures across nested activation frames.

---

## CI result — caller Resume Next indexed Property ByRef error coverage

- Workflow #15949 for code commit `bb05c1ab` completed with failures in both Windows native Automation and Go 1.23 jobs.
- Both jobs returned `steps: null` and `logs_url: null`; the failure cause remains unknown. The workflow cannot validate or disprove the new test.
- Subsequent commits `fe8c9d2c` and `50474c9f` corrected the multiline statement separators and Go source formatting in the test fixture; these corrections have not been validated by a runner with actionable logs or local Go execution.

---
## Latest continuation — caller Resume Next after forwarded indexed Property ByRef error

- Refined `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError` in `internal/interpreter/indexed_property_byref_frame_cleanup_test.go`.
- The caller's `Run` procedure now wraps the nested `ForwardTarget box.Item(indexObject)` call in `On Error Resume Next`, records `Err.Number`, and sets `continued = 1` afterward. The test asserts the error is nonzero and execution continues, while retaining the checks for environment/call-stack restoration and retryable snapshot Release accounting.
- Commits: `bb05c1ab` (Resume Next scenario), `fe8c9d2c` (statement separator correction), `50474c9f` (source formatting correction), `de3d08df` (devlog).
- Validation: no local Go toolchain execution is confirmed. Do not claim gofmt, focused tests, full suite, race, vet, or Windows Automation passed.
- Next: inspect latest CI and, when actionable runner logs are available, resolve any syntax/semantic issue. Also verify whether `Context.Close` aggregates the original handled runtime error with the independent cleanup error; these are separate phases, so do not assume they should be joined into one error.

---

## CI result — returned-error indexed Property ByRef regression

- Workflow #15944 for initial test commit `d22b8ed5` failed; workflow #15945 for fixture correction `b0d13bc6` also failed in both Go 1.23 and Windows native Automation jobs.
- Both jobs in #15945 returned `steps: null` and `logs_url: null`; the failure cause is unknown and cannot be attributed to the source change.
- The correction commit fixes the fixture to instantiate `IndexedByRefErrorService`, call `MutateThenFail`, and compare against a stable sentinel error. The test remains unverified because no local Go run or actionable CI logs are available.

---
## Latest continuation — returned-error unwind for forwarded indexed Property ByRef

- Added `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError` to `internal/interpreter/indexed_property_byref_frame_cleanup_test.go`.
- It mirrors the existing panic-unwind fixture but the deepest callee mutates the forwarded indexed Property Get ByRef target and returns a normal error from `FailNow`.
- Assertions check `errors.Is` on the original error, restoration of root environment/call frames, preservation of the transient snapshot Release obligation after unwind, `Context.Close` retry behavior, and balanced final object-reference counts.
- Commits: `d22b8ed5` (initial test), `b0d13bc6` (fixture correction), `ae6c9845` (devlog).
- Validation: not executed locally; do not claim gofmt, focused tests, full suite, race, vet, or Windows Automation passed.
- Next: inspect whether the test's injected `failCloneID` reliably selects the retained l-value snapshot under the returned-error path; run focused tests on an actual Go runner when actionable CI logs are available. If sound, extend to an error handled by `On Error Resume Next` in the caller while still verifying no frame or lease is leaked.

---

## CI result — indexed Property ByRef lease forwarding

- Workflow #15940 for test commit `7e989516` completed with failures in both Go 1.23 and Windows native Automation jobs.
- The job API again returned `steps: null` and `logs_url: null` for both jobs. The failure cause is unknown; this is not evidence that the test itself failed.
- No local Go toolchain execution is confirmed. The forwarding cleanup regression remains unverified.

---
## Latest continuation — indexed Property ByRef lease across forwarding unwind

- Extended `TestIndexedPropertyByRefSnapshotReleasedWhenCallerFrameUnwinds` in `internal/interpreter/indexed_property_byref_frame_cleanup_test.go`.
- The indexed Property Get expression `box.Item(indexObject)` is now passed ByRef through `ForwardTarget` before reaching `worker.MutateThenPanic`. The deepest procedure mutates the indexed property and panics.
- Existing assertions continue to check restoration of root environment/call frames, preservation of the original panic payload, one transient Release failure, retry on `Context.Close`, and eventual balance of all acquired object references. This now exercises the lease across an additional ByRef activation.
- Commits: `7e989516` (test), `5493b5d8` (devlog).
- Validation: no local Go execution is confirmed; do not claim gofmt, focused tests, full suite, race, vet, or Windows Automation passed.
- Next: review the full ByRef property write-back test's error-handling frame semantics, then extend cleanup coverage to a normal returned error (not panic) after a property proxy has been forwarded, ensuring the primary error and retryable cleanup error remain independently observable.

---

## CI result — caller declaration type correction

- Workflow #15937 for fix commit `b3ce6786` completed with failures in both Go 1.23 and Windows native Automation.
- No job steps or per-job log URLs were returned. The failure cause remains unknown. The corrected source is not validated by CI or local execution.

---
## Follow-up correction — caller declaration type

- Corrected the new caller module in `class_interface_property_byref_writeback_test.go` to use `[]ast.Declaration`, matching `ast.Module.Declarations`; the first test commit used the wrong slice element type.
- Fix commit: `b3ce6786`. The test remains unexecuted locally.

## CI result — nested property ByRef error unwind

- Workflow #15934 for test commit `dd9d76ba` completed with failures in Go 1.23 and Windows native Automation.
- Both jobs again returned empty step summaries and no per-job log URLs. Root cause remains unknown; do not attribute the failure to source changes without logs.
- The declaration-type correction was pushed separately; inspect its workflow before considering validation status.

---
## Latest continuation — nested interface Property Get ByRef error unwind

- Extended `TestInterfaceValuedPropertyGetPassedByRefWritesBackThroughSetter` in `internal/interpreter/class_interface_property_byref_writeback_test.go` beyond the success path.
- `ForwardReplaceInterfaceChild` forwards the Property Get-backed ByRef reference to `ReplaceThenFailInterfaceChild`. The inner procedure first replaces the interface reference, then raises an unresolved-call error. The caller handles it with `On Error Resume Next`, captures `Err.Number`, and continues.
- Assertions verify the replacement remains visible through `holder.Child`, the error is observable, execution continues, and procedure frames are restored. This follows the established contract that completed ByRef writes are not rolled back by a later runtime error.
- Commits: `dd9d76ba` (test), `df17b950` (devlog).
- Validation: no local Go toolchain execution is confirmed. No gofmt, focused tests, full suite, race, vet, or Windows Automation pass is claimed.
- Next: obtain actionable CI diagnostics; then audit property-reference cleanup on nested unwind, especially whether temporary proxy ownership is released exactly once without releasing the caller-owned property target.

---
## CI result — nested interface Property Get ByRef write-back

- Workflow #15930 for test commit `e8b0bab7` completed with failures in both Go 1.23 and Windows native Automation jobs.
- GitHub returned no step summaries and no per-job log URLs. The failure cause remains unknown and cannot be attributed to this test.
- No local Go toolchain execution is confirmed; keep this change unverified.

---
## Latest continuation — nested interface Property Get ByRef write-back

- Extended `TestInterfaceValuedPropertyGetPassedByRefWritesBackThroughSetter` in `internal/interpreter/class_interface_property_byref_writeback_test.go`.
- The caller now passes `holder.Child` to `ForwardReplaceInterfaceChild`; that procedure forwards the same ByRef property reference to `ReplaceInterfaceChild`, which assigns a different implementation of the declared interface. The caller verifies the final Property Get returns `SecondByRefPropertyChild`.
- This tests that the assignable Property Get location and its Property Set write-back survive an additional procedure frame, complementing the direct Property Get-to-ByRef test.
- Commits: `e8b0bab7` (test), `04d3069b` (devlog).
- Validation: no local Go execution is confirmed. No formatting, focused test, full suite, race, vet, or Windows Automation pass is claimed.
- Next: extend nested property-reference coverage to error/unwind paths, carefully preserving the existing contract that completed ByRef mutations are not automatically rolled back by a later accessor error. Inspect ownership/cleanup paths before changing implementation.

---
## CI result — nested rejected Preserve regression

- Workflow #15926 for test commit `4fac8637` completed with failures in both Go 1.23 and Windows native Automation jobs.
- GitHub exposed no job step summaries and no job log URLs. The failure cause remains unknown; this result does not establish that the new regression failed.
- No local Go toolchain execution is confirmed. Keep the new test marked unverified until a runner provides actionable logs or a local run is performed.

---
## Latest continuation — rejected Preserve through nested ByRef forwarding

- Added `TestForwardedDuplicateByRefArrayAliasesKeepOriginalAfterRejectedPreserve` in `internal/interpreter/byref_duplicate_argument_alias_test.go`.
- The same two-dimensional dynamic array is passed as two ByRef arguments, forwarded through an outer procedure, and subjected to an invalid `ReDim Preserve` in the inner procedure. After `On Error Resume Next`, the second alias mutates the original element; the caller checks the retained element and original upper bound. Expected result: 141.
- This extends the successful nested Preserve test with the rejected-operation path and verifies descriptor integrity across both ByRef frames.
- Commits: `4fac8637` (test), `a9d8a686` (devlog).
- Validation: no local Go toolchain execution is confirmed. No gofmt, focused tests, full suite, race, vet, or Windows Automation pass is claimed.
- Next: inspect and test nested ByRef forwarding when the forwarded argument is itself a property/field reference, only where the repository's reference model and VBA semantics define the behavior; then obtain actionable CI diagnostics.

---
## CI retry result — forwarded ByRef Preserve regression

- Retry of workflow #15921 completed; both Go 1.23 jobs again failed before exposing any steps or log URLs.
- This repeated no-diagnostics failure does not establish a code-level regression. Local Go validation remains unavailable in this pass.
- Continue to treat the new integration test as unverified until a runner with actionable diagnostics executes it.

---

## CI retry — forwarded ByRef Preserve regression

- Initial workflow #15921 for test commit `805a1c45` failed both Go 1.23 jobs without job logs or step summaries (empty steps, null logs URLs).
- The failed jobs were re-run using GitHub Actions. The retry is currently queued for both Go 1.23 and Windows native Automation jobs; no result is available yet.
- Workflow #15922 for the devlog-only commit also failed with no diagnostic details.
- Do not infer a source failure or claim validation until the retry produces runner steps/logs or a local Go toolchain can execute the tests.

---

## Validation update — duplicate ByRef array destinations

- Push workflow #15918 for devlog commit `937121e9` completed with failure in both Go 1.23 and Windows native Automation jobs.
- GitHub returned no step summaries or log URLs, so the failure cause is unknown. It cannot be attributed to the new test without logs.
- No local Go execution is confirmed; the regression remains unverified.
- The handoff-only commit did not trigger a separate push workflow.

---

## Latest continuation — forwarded duplicate ByRef aliases across ReDim Preserve

- Replaced the speculative duplicate-destination rejection test with `TestForwardedDuplicateByRefArrayAliasesSharePreserveResize`.
- The same two-dimensional dynamic array is passed as two ByRef parameters, both aliases are forwarded through an outer procedure, and the inner procedure performs `ReDim Preserve` through one alias. The test verifies that the other alias sees the retained element and expanded bound; expected result is 42.
- Review correction: do not assume multi-target `ReDim`/`Erase` with repeated aliases must be rejected. Existing Host-array transaction coverage establishes identity-based deduplication for aliased references, but does not prove duplicate descriptor-target language semantics. Any such test needs a verified VBA behavior contract first.
- Commits: `805a1c45` (test replacement), `29c70d70` (devlog correction).
- Validation: no local Go toolchain run is confirmed. No gofmt, focused test, full suite, race, vet, or Windows Automation pass is claimed.
- Next: run focused interpreter tests when a working runner is available; extend nested ByRef forwarding coverage to rejected Preserve and rollback, then inspect field/property reference identity only against explicit semantics.

---

## Validation update — rejected Preserve regression

- Push workflow #15914 for commit `25890bef` completed with failure in both Go 1.23 and Windows native Automation jobs.
- The jobs expose no step summaries or log URLs. The failure source is therefore unknown; this is not evidence that the new test itself failed.
- No local Go test run is confirmed. The regression is committed but remains unverified.
- A follow-up run for the handoff-only commit was not created by Actions.

---

## Latest continuation — rejected ReDim Preserve with duplicate ByRef aliases

- Added `TestSameDynamicArrayPassedTwiceByRefKeepsOriginalAfterRejectedPreserve` in `internal/interpreter/byref_duplicate_argument_alias_test.go`.
- The test passes the same dynamic array to two ByRef parameters, attempts an invalid `ReDim Preserve` that changes the first dimension, handles the runtime error with `On Error Resume Next`, and checks through the surviving alias that the original element and upper bound remain intact.
- Expected combined result: `141` (retained element value 41 plus original upper bound 1 multiplied by 100).
- Commits: `0d344707` (test), `25890bef` (devlog).
- Validation: no local Go execution is available in this repository-editing pass. No formatting, focused test, full suite, race, vet, or Windows Automation pass is claimed.
- Next: validate this regression on actual runners; then add a multi-target failed commit case where one target is an aliased array and a later target rejects the transaction, verifying reverse-order compensation and alias visibility.

---

## Validation update — duplicate ByRef Preserve coverage

- Push workflow #15911 for handoff commit `7bc9372c` completed with failure in both Go 1.23 and Windows native Automation jobs.
- GitHub returned no job steps or log URLs; direct log retrieval returned BlobNotFound. The failure cause is unknown and must not be attributed to the new regression without executable logs.
- No local Go toolchain execution is confirmed. The new test remains source-added but unverified.
- Earlier pushes for the test and devlog commits also failed with the same unavailable job details.

---

## Latest continuation — duplicate ByRef array aliases and ReDim Preserve

- Added `TestSameDynamicArrayPassedTwiceByRefSharesPreserveResize` in `internal/interpreter/byref_duplicate_argument_alias_test.go`.
- The regression passes one two-dimensional dynamic array to two ByRef array parameters, expands the final dimension through the first alias with `ReDim Preserve`, then reads a retained element and writes through the second alias. Expected result: 42.
- This complements the existing Erase plus rank-changing ReDim alias test by covering descriptor replacement with element preservation and updated bounds.
- Commits: `efed9185` (test), `4a968b82` (devlog).
- Validation: this repository-editing workflow did not execute Go. No gofmt, focused test, full test, race, vet, or Windows Automation pass is claimed.
- Next: run focused interpreter tests and the full Go suite on an executable runner; then extend duplicate-alias coverage to a failed ReDim Preserve path and verify that the original shared array remains unchanged.

---

## Latest CI — registry status lookup

- Code test commit `d427ba0` is associated with run `47981086340` (#15523).
- Go 1.23 and Windows Native Automation jobs both failed, but GitHub returned no steps or log URLs. Root cause remains unknown.
- No local Go validation has been performed or confirmed.

---

## Registry-backed status lookup continuation

- Added `HostArgumentTransactionRegistryStatusLookup` to adapt `HostArgumentTransactionOperationRegistry.Get` to the strictly read-only public status capability.
- Validates the request and returned resolution; respects cancellation; converts registry panics; does not call Reserve or CompareAndTransition.
- Tests prove CommitDecided status remains unchanged by lookup and cover not-found, fingerprint mismatch, and cancellation.
- The memory registry is process-local; production crash recovery still requires a durable registry.
- Commits: `4b9f1dd`, `d427ba0`, `fe9857c`.
- No local Go validation is confirmed. A new CI run is needed.
- Next: end-to-end Begin/Lookup/Resolve tests against one durable registry implementation.

---

## Latest CI — recovery lookup bridge

- Latest code commit inspected: `49e30c7`.
- Run `47980588302` (#15512) reports both Go 1.23 and Windows Native Automation jobs failed. The API returns no steps/log URLs and log download is unavailable, so the cause is unknown.
- No local Go validation is confirmed. Do not claim test success or diagnose a source failure without logs.

---

## CI diagnostic note — read-only lookup

- Run `47980566557` (#15511), associated with code commit `84c30f0`, reports Go 1.23 and Windows Native Automation failures.
- Both jobs expose empty step summaries; downloading their logs returns BlobNotFound. Failure cause is unknown.
- No local Go validation has been run. Do not claim source tests passed or infer a code defect from these uninspectable CI results.

---

## Read-only recovery lookup safety refinement

- Critical distinction: public `HostArgumentTransactionRecovery.ResolveHostArgumentTransaction` may advance CommitDecided and publish the durable staged result. It must never be used for status-only reads.
- Added `HostArgumentTransactionStatusLookup.LookupHostArgumentTransaction`, explicitly read-only, and `HostArgumentTransactionOperationRequest.Lookup` with request/result validation, cancellation, and panic safety.
- Runtime's lookup bridge now requires this separate capability and never invokes Resolve. Runtime preserves CommitDecided separately from Prepared.
- Added tests for non-mutating lookup, panic/cancellation, and all state mappings.
- Commits: `00c76dd`, `1d523c1`, `cc36125`, `c68ba2d`, `30410fb`, `84c30f0`, `49e30c7`, `b2454a9`.
- No local gofmt/test/race/vet/Windows Automation validation is confirmed. New CI run pending inspection.
- Next: test Lookup and Resolve against the same durable registry, ensuring observation and reconciliation remain separate.

---

## Runtime recovery bridge continuation

- Added `LookupOperation` to the public-to-Runtime coordinator adapter, delegating to the public `HostArgumentTransactionRecovery` capability.
- Validates query identity and returned durable resolution; respects context cancellation and converts callback panics using the existing safe helper.
- Runtime status mapping preserves Prepared, CommitDecided, Committed, Aborted, and Unknown distinctly. CommitDecided is now an explicit Runtime status because a durable commit decision cannot transition to Aborted.
- Tests cover all states plus not-found, fingerprint mismatch, and cancellation.
- Commits: `741f875`, `44bf63f`, `80c5a6f`, `61f0adf`, `a289687`, `a6ab287`.
- No local gofmt/test/race/vet/Windows Automation validation is confirmed.
- Next: CI validation and an end-to-end Session-level recovery test. Do not implement transparent result replay until complete return-value/ByRef-output persistence is specified.

---

## Typed operation recovery lookup follow-up

- Recovery query now takes `runtime.HostArgumentOperationLookup` (Domain, OperationID, Fingerprint), not positional strings.
- Stable sentinels: `ErrHostArgumentOperationNotFound` and `ErrHostArgumentOperationFingerprintMismatch`.
- The reference fixture and tests were updated; documentation now explicitly distinguishes Completed status from result replay.
- Commits: `8e0dc9f`, `5820a9b`, `673b1e4`, `399ac40`, `6f23b72`.
- No local gofmt/test/race/vet/Windows Automation validation is confirmed.
- Next: expose a public read-only recovery method and define a versioned complete result envelope before replay.

---

## Latest continuation — read-only OperationID status lookup

- Added `HostArgumentOperationStatus`, `HostArgumentOperationRecord`, and optional `HostArgumentOperationRecoveryCoordinator.LookupOperation` to Runtime. Lookup is read-only and scoped by domain, OperationID, and exact Fingerprint.
- Added reference tests for reserved/completed/aborted/unknown states, wrong fingerprint, wrong domain, and context cancellation.
- Status lookup intentionally does not replay a completed invocation result: the full result must include the VBA return value and all observable ByRef outputs.
- Commits: `8e85d95860b52a11be590eabb28fac2533da9366`, `61f28bc4e604db0e42632daec991a10235b800d1`, `c8e0cb761dc222f596b412c713286106bcd345e7`, `8fbd79ca46e4777aef74a371a175b2b90a6efe4f`.
- No local gofmt/test/race/vet/Windows Automation validation is confirmed.
- Next: design a caller-facing read-only recovery API and a versioned complete result envelope before implementing transparent replay.

---

## Latest continuation — OperationID reservation state machine

- Added reference runtime tests for duplicate execution prevention, fingerprint mismatch, concurrent single-owner reservation, completed-operation rejection, and unknown-outcome rejection.
- Refined the reference ledger: successful Rollback marks the reservation aborted and allows a retry with the same OperationID/fingerprint; failed Rollback and unknown Commit outcome must remain unresolved.
- Key commits: `acab677043a8c8e57a562f9b07135970382d2200`, `0d461e7bd7cf8c0efd9c130374ac9c5f6040121c`; conformance docs: `7a2a5423e24316db84420c7c46f183ad0e682d7e`, `52b3a1f534a605899efe00d019fdbed8d5f8c3ac`.
- CI run #15473 has both jobs failed with no exposed steps/logs; cause unknown. No pass is claimed.
- API gap remains: BeginOperation cannot replay stored completed results or query/reconcile unknown outcomes. Next: design a durable status/result capability and decide how Office Host reconciliation proves publication.
  
---

## Latest continuation — recoverable operation reservation contracts

- Added reference operation-ledger tests in `internal/runtime/host_argument_transaction_contract_test.go`: active duplicate rejected, same OperationID with changed fingerprint rejected, concurrent reservation has one owner, completed operations cannot be re-executed, and unknown outcomes remain non-retryable.
- Updated `docs/HOST_TRANSACTION_CONFORMANCE.md` to define the durable ledger states and record the API gap: BeginOperation can reject unsafe duplicate execution but cannot replay a prior result or query/reconcile an unknown outcome.
- Commits: `acab677043a8c8e57a562f9b07135970382d2200`, `7a2a5423e24316db84420c7c46f183ad0e682d7e`, `98eb01a751d1de8b43d64d0cc03ac8f0d700d932`.
- No local Go test execution is confirmed; no pass is claimed.
- Next: design a durable operation status/result capability, including how an adapter returns the original result and reconciles unknown Commit outcomes without duplicate execution.

---

## Latest continuation — recoverable BeginOperation cleanup ownership

- Added `TestRecoverableBeginOperationRetainsPartialHandleWhenClosePanics`: recoverable BeginOperation returns a transaction handle plus an error; first Close panics; EvaluationContext retains cleanup and retries Close during teardown. No Rollback occurs; both causes and unchanged Host state are asserted.
- Added `TestRecoverableBeginOperationPanicLeavesUnreturnedResourcesAdapterOwned`: BeginOperation panics before returning a handle; GoVBA reports the panic but does not invent a Close callback for an unreturned handle. Adapter remains responsible for resources allocated before the panic.
- Commits: `281c14084706ac270569d6a3b162fa84d432c07b`, `466045049bef035a6207f585a43e7e71005c30fb`.
- Workflow lookup returned no push run. No gofmt/test/race/vet/Windows pass is claimed.
- Devlog: `docs/DEVLOG_2026-12-08_RECOVERABLE_BEGIN_OPERATION_CLEANUP.md`.
- Next: same OperationID/same fingerprint must not create a second execution owner; changed fingerprint must be rejected; ambiguous reservation response must not permit unsafe duplicate invocation.

---

## Latest continuation — partial Begin handle Close panic

- Added `TestHostProcedureRetainsPartiallyInitializedTransactionWhenClosePanics` in `internal/interpreter/host_procedure_transaction_test.go`.
- Covers Begin returning a partial transaction handle plus error, first Close panicking, cleanup ownership being retained by EvaluationContext, and successful Close retry during context teardown. Confirms no Rollback, preserves Begin and Close panic causes, and leaves Host values unchanged.
- Commit: `5872575680ea386ee96a3184eedea7efd52e5f73`; devlog: `docs/DEVLOG_2026-12-08_PARTIAL_BEGIN_CLOSE_PANIC.md`.
- Workflow lookup returned no push run. No test pass is claimed.
- Next: cover equivalent partial-handle cleanup on recoverable BeginOperation.

---

## Latest continuation — array atomicity and concurrency contract tests

- Expanded `internal/runtime/host_argument_transaction_contract_test.go` with a mutex-protected reference adapter, immutable Begin snapshots, array value+metadata atomicity, pre-stage metadata validation, Rollback clearing all staging, and concurrent Commit single-winner coverage.
- Tests added: atomic array replacement, array conflict preserving concurrent metadata/value, invalid metadata rejection, snapshot Read isolation, and concurrent Commit.
- Updated `docs/HOST_TRANSACTION_CONFORMANCE.md`; added `docs/DEVLOG_2026-12-08_ARRAY_CONCURRENCY_CONTRACTS.md`.
- Commits: `5a7149461f8b816a9ef7bce10d01dd4f0684763c`, `a2f4759176ba188b2238dffbf9c06366408cfe90`, `11de6ffc35decd6ea5f9493d471887921439c1da`.
- CI run #15439 initially failed without exposed job steps/logs/artifacts; failed jobs were re-queued. Latest observed state is queued. Validation is pending; no local test execution or passing CI result is claimed.
- Latest added regression: mixed scalar+array conflict publishes neither staged scalar nor array metadata; commit `04a18b48c81fb55352280912f4dc538b7739abf8`. Workflow lookup returned no run for that commit. Next: Begin partial transaction handle cleanup/panic cases.

---

## Latest continuation — Host transaction contract baseline

- Added reference contract tests in `internal/runtime/host_argument_transaction_contract_test.go` for atomic multi-location Commit, optimistic conflict with no partial publication, and Rollback discard.
- Added `docs/HOST_TRANSACTION_CONFORMANCE.md` and devlog `docs/DEVLOG_2026-12-08_HOST_TRANSACTION_CONFORMANCE.md`.
- Commits: `256805ec7a62a2c0b04b7f40f751ff10505d4a75` (tests), `cfff774dbc54948d11733da1abe1205febfdd339` (contract doc).
- No test execution is claimed; the push-workflow lookup returned no runs.
- Next: add array value+metadata atomicity tests, partial Begin allocation cleanup tests, and independent transaction concurrency tests. Keep runtime tests independent from interpreter fixtures; test real adapters against this contract when adapter packages exist.

---

## Latest continuation — Close panic retry preserves successful Commit outcome

- Added `TestClosePanicRetryPreservesSuccessfulCommitOutcome` in `internal/interpreter/host_procedure_transaction_outcome_test.go`.
- Scenario: Commit succeeds and publishes the transaction; the first Close panics; a later explicit Close retry succeeds; repeating the completed retry callback is idempotent.
- Assertions: transaction state remains `committed`; Commit remains attempted and successful; CommitOutcomeUnknown stays false; Rollback is never attempted; the original Close panic remains discoverable in the initial structured error; lifecycle counts are Commit/Rollback/Close = 1/0/2.
- This completes the three terminal Commit outcome variants for Close retry isolation: successful Commit, unknown Commit outcome, and failed Rollback.
- Implementation/test commit: `70885ab748c2823fe522315b25d2a8efc37bfbfd`.
- Validation: not executed in this workflow. No gofmt, focused test, full suite, race, vet, or Windows native result is claimed.
- Next: extract a reusable Host transaction adapter conformance suite at the public runtime boundary, covering successful Commit, Rollback, failed/unknown Commit, Stage failure, and Close retry without importing interpreter fixtures into the public runtime package.

---

## Latest continuation — Close panic retry preserves unknown Commit outcome

- Added `TestClosePanicRetryPreservesUnknownCommitOutcome` in `internal/interpreter/host_procedure_transaction_outcome_test.go`.
- Scenario: Commit returns `ErrHostArgumentCommitOutcomeUnknown`; the first Close panics; a later explicit Close retry succeeds; invoking the completed retry callback again is idempotent.
- Assertions: transaction state remains `commit-outcome-unknown`; Commit remains attempted but not reported successful; original Commit transport cause and Close panic cause remain discoverable; Rollback is never attempted; lifecycle counts are Commit/Rollback/Close = 1/0/2.
- This complements the previous Rollback-failure/Close-retry test: cleanup retry cannot rewrite either a failed Rollback or an unknown Commit outcome.
- Commit: `5b84c3251551dbe02f35b7026b92ddd26cdd0e12`.
- Validation: no local Go test execution confirmed. CI must be checked before claiming a pass.
- Next: test the same cleanup isolation after a successful Commit and Close panic, then start extracting a reusable Host transaction adapter contract suite.

---

## Latest continuation — Close retry is isolated from failed Rollback

- Added `TestCloseRetryDoesNotChangeFailedRollbackOutcomeOrRepeatTerminalOperation`. It simulates Rollback failing while private staging remains unresolved, followed by a failed initial Close and a successful Close retry.
- The test verifies the original outcome remains `rollback-failed`, the Rollback error is retained, the retry callback is idempotent, no Commit occurs, Rollback is invoked exactly once, and Close is invoked only for the initial attempt plus the explicit retry.
- The test also verifies Close retry does not silently clear or publish unresolved staged values. Cleanup and transaction outcome are separate responsibilities.
- Clarified `HostArgumentTransaction` contract: Close remains callable after Rollback error/panic and must release resources without publishing staged values or attempting another terminal operation.
- Commits: `9cd3ee4873e9b0738866d4689b7913d3a585457f`, `c44df0bca8404d5094c9477fa9f6285bac665e40`.
- Validation: no local Go execution available in this workflow; inspect CI before making any pass claim.
- Next: broaden conformance coverage around Close after CommitOutcomeUnknown and Close panics, then examine whether a reusable adapter conformance test helper can be introduced without coupling the public runtime package to interpreter fixtures.

---

## Latest continuation — explicit uncertainty after failed Rollback; array panic and Close retry coverage

- Extended the atomic transaction fixture so array Stage can mutate its private staged value and metadata before panicking; added a StageArray call counter for precise assertions.
- Added `TestHostProcedureArrayStagePanicAfterPartialMutationRollsBackValueAndMetadataBuffers`: StageArray mutates both private maps and panics; successful Rollback must clear both, preserve published array value/metadata, retain the panic cause, and never Commit.
- Extended the fixture to model a Rollback error that leaves private staging intact. Added `TestHostArgumentTransactionRollbackFailureRetainsUnknownPrivateStagingState`: the returned structured outcome is explicitly `rollback-failed`, Rollback is not retried implicitly, Commit is not attempted, and the test confirms private staging remains unresolved rather than falsely claiming cleanup.
- Clarified the runtime Host transaction contract: successful Rollback must discard all scalar/array/metadata staging; an error or panic means adapter-private staging/resource state is unknown, Commit must never be attempted, and GoVBA does not retry Rollback implicitly. Recovery remains adapter-owned.
- Existing public-boundary Close retry tests already cover first Close failure, subsequent teardown retry, panic retry, and idempotent completed context Close; this increment did not duplicate them.
- Commits: `57f0951de1c32659a2ee3c520d5d007410310f96`, `c581d23ad7cc9c7abce7b48c5ea1089c7421c7f3`, `6703f8754ea8a7f88fecfec5dd347c2c5af7d182`, `71457a78ba9ab9c35256f62ee3dd2aebf0be9380`, `d60ea105aa8bca60627f631aeaff777a720acb53`, `6e638a22a47cb2e2b75b727fb90656abad466f3e`.
- Validation is not confirmed until CI produces inspectable runner steps/logs; no passing test claim.
- Next: test that a Close retry failure preserves the original transaction outcome without allowing a second terminal operation, and add conformance assertions for adapter ownership of resources after Rollback failure.

---

## Latest continuation — Rollback clears partial scalar and array Stage mutations

- Extended the atomic Host transaction test adapter to simulate a Stage implementation that mutates its private staging buffer before returning an error, and to target a panic on a later Stage call.
- Added `TestHostTransactionRollbackClearsPrivateStageMutationBeforeError`: argument 1 stages, argument 2 mutates the private staging map and then fails; successful Rollback must empty the transaction staging map, leave Host values unchanged, and never Commit.
- Added `TestHostTransactionLaterStagePanicRollsBackPrivateStageMutations`: a panic occurs on the second Stage after private staging mutation; the panic cause remains discoverable and Rollback clears the staged data.
- Strengthened `TestHostProcedureRollsBackWhenTransactionalArrayStageFails`: the adapter now mutates both private array value and metadata staging maps before returning an error; the test verifies Rollback clears both maps and Host array value/metadata remain unchanged.
- Commits: `bc3288204c8cfe6dfffced6af79c6ca77202961e`, `ba7201c424c46b76b0c8d26efc3989f74433a25e`, `961848e07b513bdec6233627ffd46b2415818797`, `3d20734d6977b05c507b600d2e36bde6e3d3c44e`.
- Validation is not confirmed: no local Go test run or inspectable CI runner result is available. Do not report tests as passing until executed by a Go runner.
- Next: inspect whether Rollback errors that leave private staging intact are sufficiently represented as a non-recoverable/unknown transaction state, then test array Stage panic parity and cleanup retry behavior.

---

## Latest continuation — Stage failures retain parameter identity and cleanup outcomes

- Added an end-to-end transactional Stage failure test where the adapter rejects a ByRef value and both Rollback and Close return errors. The structured `HostArgumentTransactionOutcome` retains the Stage failure as `PrimaryError`, identifies argument 1, and exposes both cleanup failures.
- Extended the atomic transaction test coordinator with deterministic `stageErrAt` / `stageCalls` controls so regressions can target a later Stage call rather than failing the first one.
- Added a two-ByRef regression: argument 1 stages successfully, argument 2 is rejected, and the transaction must not publish either value. The structured outcome identifies argument 2 and retains Rollback/Close failures; Commit is never called.
- Added nil guards in the structured-error assertions so a missing PrimaryError produces a useful test failure instead of a secondary test panic.
- Commits: `3c43087133ae1c9757bd7db0dbe78b920b8fc390`, `cb14d258775ab9a8ecd750a1a0f4885147f53ec9`, `ab5b5a5f8d97c528a8583fa545c4b1186b7293a2`, `0f8070ed70eed035398901c6ec94d6cdd2e789c7`.
- Validation is not yet confirmed. No actual Go runner steps/logs are available for this batch; no test pass is claimed.
- Next: test Stage that mutates its private transaction buffer before returning an error, then verify Rollback discards it; separately cover Stage panic on a later argument and array Stage parity.

---

## Latest continuation — Stage failures retain parameter identity and cleanup outcomes

- Added an end-to-end transactional Stage failure test where the adapter rejects a ByRef value and both Rollback and Close return errors. The structured `HostArgumentTransactionOutcome` retains the Stage failure as `PrimaryError`, identifies argument 1, and exposes both cleanup failures.
- Extended the atomic transaction test coordinator with deterministic `stageErrAt` / `stageCalls` controls so regressions can target a later Stage call rather than failing the first one.
- Added a two-ByRef regression: argument 1 stages successfully, argument 2 is rejected, and the transaction must not publish either value. The returned structured outcome identifies argument 2 and retains Rollback/Close failures; Commit is never called.
- Commits: `3c43087133ae1c9757bd7db0dbe78b920b8fc390` (single-argument Stage + cleanup diagnostics), `cb14d258775ab9a8ecd750a1a0f4885147f53ec9` (targeted Stage failure fixture), `ab5b5a5f8d97c528a8583fa545c4b1186b7293a2` (second-argument partial-stage regression).
- Validation is not yet confirmed. GitHub Actions has previously reported failed jobs with no steps/logs; no test pass is claimed until an actual Go runner result is available.
- Next: test a Stage adapter that mutates its private transaction buffer before returning an error, then verify Rollback discards it; separately cover Stage panic on a later argument and inspect array Stage parity.

---

## Latest continuation — non-comparable error wrapper safety and nested cleanup coverage

- Fixed a panic risk in `MapError`: comparing `error` interface values is unsafe when the outer adapter error has a non-comparable dynamic type (for example, a slice-backed error).
- Replaced interface equality with a direct type switch. Direct `*RuntimeError` and `*HostError` values are mapped as-is; wrapped/joined values use ordered unwrap traversal.
- Added `TestMapErrorKeepsPrimaryRuntimeErrorAcrossMultipleNestedCleanupErrors`, covering a non-comparable outer error, wrapped primary VBA RuntimeError, nested Rollback/Close HostErrors, metadata precedence, and provider-cause discoverability.
- Existing `TestMapErrorPreservesNonComparableWrapperAroundRuntimeError` exercises the formerly unsafe path.
- Commits: `8f578186356ce31d882dae6b0d45571eaf0f2ddd` (fix), `7c9153db2cd821fb8a40d84cf674f86c6696170b` (test), `97174506c381129868120d82df03f6ef121eae27` (assertions).
- Validation remains unconfirmed; do not claim this batch passes. Check Actions for actual runner execution.
- Next: inspect transaction Stage/Commit failure reporting and add a public-boundary regression for writeback failure combined with Rollback/Close failures.

---

## Latest continuation — transaction error mapping preserves primary VBA error over cleanup HostError

- Fixed an error-precedence bug in `internal/runtime.MapError`: a joined transaction error could contain a primary VBA `RuntimeError` followed by a cleanup `HostError`; a global `errors.As(*HostError)` could incorrectly select the later cleanup branch.
- Mapping now traverses ordered unwrap branches to find the first explicitly typed `RuntimeError` or `HostError`, maps that as primary, and keeps the complete wrapper tree reachable as the mapped cause.
- Added runtime regression `TestMapErrorPrefersPrimaryRuntimeErrorOverJoinedCleanupHostError` and interpreter-level regression `TestMapExecutionErrorKeepsTransactionPrimaryVBAErrorAheadOfCleanupHostError`.
- Commits: `2e86904a14bc894ae93d480b4f1db8c6ae903fb5` (fix), `8ee9de406586ad5ba7c88c81549a170288cc76ef` (runtime test), `fdf4d667db9c5f391bebdf8233100ce3403fad51` (interpreter test), `1f7b71865238063b36d10817fd97a0cc2af0b978` (import formatting).
- Validation is still blocked: the execution environment could not resolve github.com for a local clone; no local tests or CI checks have run for this batch. Do not claim test success.
- Next: execute focused `go test ./internal/runtime ./internal/interpreter` and the full suite when a runner is available; then extend coverage to multiple cleanup HostErrors and nested transaction wrappers.

---

## Latest continuation — preserve primary VBA metadata across joined cleanup Host errors

- Found an error-precedence edge case in `internal/runtime.MapError`: when a transaction error joins a primary `RuntimeError` with later cleanup `HostError` values, a global `errors.As(*HostError)` can select the cleanup HostError first and replace the primary VBA Number/Description/Source.
- Updated mapping to locate the first explicitly typed `RuntimeError` or `HostError` in ordered unwrap traversal, map that branch as the primary, and retain the complete original wrapper tree as the mapped cause.
- Added `TestMapErrorPrefersPrimaryRuntimeErrorOverJoinedCleanupHostError`: an outer adapter wrapper surrounds a primary VBA RuntimeError and a cleanup HostError. The test checks primary Number/Description/CallStack and that both primary and cleanup causes plus the cleanup HostError remain discoverable.
- Commits: `2e86904a14bc894ae93d480b4f1db8c6ae903fb5` (runtime fix), `8ee9de406586ad5ba7c88c81549a170288cc76ef` (regression test).
- Validation has not yet run locally or in CI for these commits; no test pass is claimed.
- Next: add an interpreter-level regression using `HostArgumentTransactionError` itself, then run the focused runtime/interpreter tests and full Go suite when an executable test environment is available.

---

## Latest continuation — Err metadata survives both panic and returned cleanup failures

- Added end-to-end Host transaction regressions for a VBA procedure that mutates ByRef and then raises a custom VBA error while both Rollback and Close fail.
- Panic path: Rollback and Close panic; `MapExecutionError` and `Outcome.PrimaryError` retain Number 728, Source `vba.primary.source`, Description `primary VBA failure`; both panic causes remain discoverable; Commit is not attempted.
- Returned-error path: Rollback and Close return ordinary errors; the same invariants are checked with Number 729, Source `vba.returned.cleanup`, Description `primary returned-cleanup failure`.
- Host values remain unchanged and transaction lifecycle is Begin/Rollback/Close exactly once in both cases.
- Test commits: `449d3d9e5e4d7b72d792262316cb2adefd6dea63`, `e258b894ea73c929dc8dbd2d20f49a9af157b1f2`, `7d053269102659bd1f1d09e85bae6c6659c15377`, `d771a93f459514b6f577c0fbe0dada6230ad53dc`, `2d1fd72733a506e6451b752cd53ea19a38f0e4fb`.
- CI remains unverified: workflow `47973632360` for the earlier test commit failed both Go 1.23 jobs with empty step summaries and unavailable logs; latest commit currently has no status checks. No tests are claimed to have passed.
- Next: inspect how joined cleanup errors are ordered and ensure outer adapter wrappers cannot replace the primary VBA error metadata; then extend the same contract to Host argument writeback failure plus rollback/close failure.

---

## Latest continuation — preserve VBA Err metadata when transaction cleanup also fails

- Added `TestHostTransactionCleanupFailuresPreserveOriginalVBARuntimeMetadata`.
- The public Host invocation mutates a transactional ByRef value, then raises VBA error 728 with Source `vba.primary.source` and Description `primary VBA failure`.
- The adapter's Rollback and Close both panic. The regression checks that `MapExecutionError` still exposes the original VBA Number/Source/Description, the structured transaction outcome retains both cleanup panic causes, no Commit is attempted, and the Host value remains unchanged.
- Test commits: `449d3d9e5e4d7b72d792262316cb2adefd6dea63`, `e258b894ea73c929dc8dbd2d20f49a9af157b1f2`, `7d053269102659bd1f1d09e85bae6c6659c15377`.
- GitHub Actions for the preceding test commit `e258b894ea73c929dc8dbd2d20f49a9af157b1f2` completed with both Go 1.23 jobs failing, but both job summaries had empty step lists and both log downloads returned BlobNotFound. The latest commit has no status checks yet. Validation is unconfirmed; do not claim tests pass.
- Next: add the same metadata-preservation coverage for ordinary returned Rollback/Close errors (not only panics), then verify whether `MapExecutionError` preserves all joined causes and error identity through the transaction outcome wrapper.

---

## Latest continuation — unhandled three-level Err metadata at Host boundary

- Extended `TestHostTransactionThreeLevelUnhandledLeafErrorRollsBack` to pass the propagated error through the public `MapExecutionError` boundary and assert Number=727, Source=`rollback.leaf`, Description=`unhandled leaf failure`.
- Existing assertions still verify Host ByRef rollback restores the original value, transaction lifecycle is Begin/Rollback/Close exactly once, statements after the failure do not execute, and no handler state leaks.
- Test commit: `80c2eb815d2b8ec2373e88975c2ad9ddf86ffb3c`.
- GitHub Actions run `47973351627` completed with failure in both Go 1.23 and Windows native Automation jobs. The job summaries expose no steps; fetching both job logs returned BlobNotFound. This does not establish a source-level failure, but validation remains blocked and no pass is claimed.
- Next: inspect this run's job steps/logs. If successful, expand to HostError wrapping and cleanup-error aggregation while retaining the original VBA error metadata; if it fails, fix the concrete compile/runtime issue first.

---

## Latest continuation — preserve Err.Source and Err.Description across three-level Host calls

- Extended `TestHostTransactionThreeLevelErrorRecoveryRespectsHandlerOwnership` to capture and assert `Err.Source` and `Err.Description` at both Middle and Root handler boundaries.
- The Middle-handled path verifies the original Leaf metadata (`leaf.origin` / `leaf failure`) reaches Middle, while a later independent Root error retains its own metadata (`root.after.middle` / `root handler remains enabled`).
- The Root-handled path verifies the propagated Leaf metadata remains intact after unwinding through Middle and is visible at Root.
- Test commits: `8e159f0c65fba27c240d526c6f87750f73b05eaf`, `41545ecb53ebee04d1ee8d80ae51492ee9b0b88e` (Variant text accessor correction), `f8ffd73033a7a9cbd47dc765a3f4abf82ce3fc24` (assertions placed in the three-level regression).
- Workflow run `47972997254` completed as failure for both Go 1.23 and Windows native Automation jobs; the jobs endpoint returned empty step lists and no downloadable job logs. This is not actionable evidence of a source-level failure, and no test execution is claimed.
- Next: add the complementary host-boundary assertion for an unhandled three-level Leaf error, then run focused/full/race/vet and Windows Automation suites on a runner that actually executes jobs. Preserve the existing rule: do not interpret zero-step CI failures as source-level failures or successful validation.

---

## Latest continuation — three-level unhandled error rollback

- Added `TestHostTransactionThreeLevelUnhandledLeafErrorRollsBack`.
- Root → Middle → Leaf all lack an enabled handler; Middle tentatively mutates Host ByRef before Leaf raises error 727.
- Verify rollback restores Host value 10; lifecycle Begin/Commit/Rollback/Close is 1/0/1/1; post-error statements do not execute; handler state is cleaned up.
- Test commit: `5c80456965d61ab4cb6bb4ed9c7e91c18eca8ee7`; cleanup: `865475b34ad0726db9a2bc0abb6f6dcaac10e1cd`.
- Tests have not been executed; no CI pass is claimed.
- Next: validate propagation metadata (Err.Number/Source/Description) and ensure the final propagated error remains inspectable by the host API without weakening rollback.

---

## Latest continuation — three-level Root/Middle/Leaf recovery

- Added `TestHostTransactionThreeLevelErrorRecoveryRespectsHandlerOwnership` in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Subtest `MiddleHandlesLeaf`: Middle catches Leaf error 725; Root later catches independent error 726.
- Subtest `RootHandlesPropagatedLeafError`: Middle passes Leaf error 725 to Root, which resumes next past the failed Middle call.
- Both assert Host ByRef value 11 (one mutation), exactly one Commit/no Rollback, correct per-frame Err.Number and continuation flags, and no leaked active handler state.
- Commit: `8ce6a2f9407f0a3d43bd59197c1f9cf75d6e241d`.
- Tests have not been executed; no CI pass is claimed.
- Next: add a three-level unhandled-error counterpart to prove Host rollback and verify Err.Source/Description survive each unwind boundary.

---

## Latest continuation — nested Resume Next and Resume label isolation

- Added `TestHostTransactionNestedCalleeResumeNextAndLabelKeepCallerHandler` in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Two subtests cover Callee `Resume Next` (skip only the failing statement) and `Resume Recovery` (transfer to a named label).
- Caller then continues and independently handles Err.Raise 724, proving its error handler remains enabled after Callee recovery.
- Checks Host ByRef remains 11, Callee recovery assignment and Caller continuation are correct, exactly one Commit/no Rollback, and no handler-active state leaks.
- Commit: `7b42117f3cf5714378d17f4b75b8c3710b4cbab2`.
- Tests have not been executed; no CI pass is claimed.
- Next: cover a three-level Root/Middle/Leaf call chain with errors handled at different stack levels, including a propagated error that the Root recovers and commits.

---

## Latest continuation — nested Callee Resume isolation

- Added `TestHostTransactionNestedCalleeResumeKeepsCallerHandlerAndContinuation` in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Callee performs its own GoTo/Resume retry after a division-by-zero error; Caller continues after return and independently handles a later Err.Raise.
- Checks Host ByRef remains 11 (not replayed), quotient=5, Caller continuation=1, Caller Err.Number=723, exactly one Commit, no Rollback, and no leaked handler-active state.
- Commit: `9ed0708668ac034917a701aededbf1b38125232f`.
- Tests have not been executed; GitHub status has not yet been confirmed.
- Next: test Callee Resume Next and Resume label in nested calls, including caller-side handler isolation and unhandled-error rollback.

---

## Latest continuation — Resume Next and Resume label transaction coverage

- Added two Host-backed ByRef regression tests in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Resume Next case: division-by-zero statement is skipped; following assignment executes; earlier Host ByRef increment remains exactly once; transaction commits.
- Resume label case: handler transfers to a named recovery label; following recovery assignment executes; earlier Host ByRef increment remains exactly once; transaction commits.
- Commit: `40ccdaaaf284e548f3091ff16ac31a723ddb7f37`.
- Tests have not been executed; GitHub status checks are not available for this commit.
- Next: strengthen nested-procedure recovery tests for Resume/Resume Next scope boundaries and ensure transaction commit/rollback follows the caller's final error outcome.

---

## Latest continuation — Resume retries only the failing statement within Host transaction

- Added `TestHostTransactionCommitsAfterResumeRetriesOnlyFailingStatement` in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Scenario: Host ByRef value starts at 10; VBA increments it, then a division by zero occurs. The error handler changes divisor to 2 and uses bare `Resume`.
- Assertions: retry computes quotient 5; the preceding ByRef increment is not replayed (Host value remains 11, not 12); transaction commits once with no rollback; handler is inactive after recovery.
- Commit: `1de39cb43b5cafaa6185bf080494ee72660272e6`.
- Tests have not been executed; no CI result is available.
- Next: add the complementary Resume Next case, checking that it skips the failing statement, preserves earlier mutation exactly once, and commits; then cover Resume label transfer under the same Host transaction.

---

## Latest continuation — unhandled nested handler failure rolls back Host transaction

- Added `TestHostTransactionRollsBackWhenNestedCalleeHandlerErrorIsUnhandled` in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Scenario: callee's `On Error GoTo` catches an initial runtime error, but a second error occurs inside that active handler. The caller has no handler.
- Assertions: second error propagates as `ErrUnknownIdentifier`; caller does not continue; Host value remains 10; transaction is Begin/Rollback/Close once, with no Commit.
- Test commit: `89d2629e790948f8acc12b633d71e539ad40173a`.
- Not executed yet. No CI run was associated with the previous push.
- Next: validate both nested-handler tests. If they expose an interpreter defect, fix handler activation/propagation and preserve the primary/secondary error semantics; then add explicit `Resume` versus `Resume Next` retry-position coverage.

---

## Latest continuation — error raised inside nested callee handler

- Added `TestHostTransactionCallerHandlerReceivesErrorRaisedInsideCalleeHandler` in `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Scenario: nested callee enables `On Error GoTo`, mutates a Host-backed ByRef argument, raises an initial error, then raises a second unknown-identifier error inside its active handler. The caller's independent handler should receive the second error, capture Err.Number/Description, and resume after the failed call.
- Assertions cover caller continuation, Host value 11, successful transaction Commit, and exactly one Begin/Commit/Close with no Rollback.
- Test commit: `3f5a8b9446cdf6ccfd405c8afa16fcf57dd321d0`.
- The push has no associated GitHub Actions workflow run; test execution and Windows/amd64 behavior remain unverified.
- Next: verify this regression on a working runner. If it exposes an interpreter defect, fix the procedure error-handler activation/propagation path; then add the complementary unhandled-second-error case to ensure the Host transaction rolls back when the caller has no recovery handler.

---

## Latest continuation — nested callee error recovered by caller across Host transaction

- Added `TestHostTransactionCallerHandlerCommitsAfterNestedCalleeError` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Public Host-backed ByRef invocation enters a VBA caller procedure; caller invokes a nested callee that increments the ByRef value then raises an unknown-identifier error. The caller's `On Error GoTo` handler captures Err.Number/Description and executes `Resume Next`.
- The regression asserts caller continuation, successful Host Commit, final Host value 11, Begin/Commit/Close exactly once, and no Rollback. It intentionally checks a non-zero error number rather than hard-coding an implementation-specific catalog value.
- Test commit: `bed3b9e49b0dd07a92fe66a13f509cdd5d3d5dcd`.
- Verification is pending; no gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: add the inverse nested-call case where the callee's own active handler raises a second error and the caller handler receives that second error; verify Host transaction rollback/commit boundary according to whether caller recovers.

---

## Latest continuation — complete Err metadata reset assertions

- Extended the automatic On Error reset regression to include Err.HelpFile and Err.HelpContext, ensuring all six exposed metadata properties are checked across GoTo label, Resume Next, and GoTo 0.
- Test commit: `b380c482fbd055b3081f21675cd63e99b5ff1c3e`.
- Verification remains pending; no gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: run the focused test and full validation on a runner with readable job logs; if green, move to the next P10 Host Adapter / VBA error propagation acceptance gap rather than adding more cleanup-only permutations.

---


## Latest continuation — COM argument metadata identity guard

- FormatAutomationArgumentError now verifies that resolved ArgumentDetail.RawIndex matches the authoritative raw puArgErr index before displaying a parameter name or other slot metadata.
- Mismatched or stale metadata falls back to raw rgvarg index N; it cannot misidentify a different argument.
- Implementation commit: fe96dbb03791ef7376e40dc778ad6ca84d7a61a8.
- Regression commit: 1c8c16a6c400cd2873123b031cc942cce98dead4.
- Devlog commit: c6ffff63ed1c0cfc89cafc04ee18e10ed789af02.
- Validation remains pending: no gofmt, focused/full Go tests, race, vet, or Windows native Automation pass is claimed.
- Next: continue auditing the COM dispatch argument metadata lifecycle from DISPPARAMS construction through Invoke error conversion; add end-to-end tests proving named-argument reordering and property-put value slots retain the exact raw index through wrapped errors.

## CI follow-up — COM argument metadata identity guard

- Workflow run 47958469542 initially failed both Linux and Windows jobs without step summaries/logs; failed-job rerun was requested and latest observed state is queued.
- Do not claim validation until the rerun exposes executable steps and results.
- Next engineering work after validation: trace puArgErr/raw DISPPARAMS slot identity end-to-end through named-argument reordering and property-put value argument construction.

## Latest continuation — end-to-end COM argument index mapping

- Added `internal/runtime/automation_argument_mapping_integration_test.go` covering the path from source DispatchRequest through DISPPARAMS reordering, raw puArgErr enrichment, and wrapped diagnostic formatting.
- Named-argument case asserts rgvarg order is named-first then reverse positional order and that every raw index resolves to the exact slot.
- Property Put case asserts the property value is rgvarg[0], paired with DISPID_PROPERTYPUT (-3), and that puArgErr=0 resolves to a property-value diagnostic.
- Test commit: `9ab08d53f1b502ea59ed46c1272388e0df436b17`; devlog commit: `7e5c4a702c30b41d7883a9411a965c155bca8930`.
- Tests are not executed; no local or CI pass is claimed.
- Next: check CI execution and then add native Windows fixture coverage that passes the actual prepared DISPPARAMS argument order into EXCEPINFO/puArgErr conversion, including error cleanup paths.

## CI follow-up — COM argument mapping integration

- Workflow run `47958711481` completed as failure for both Windows native Automation and Go 1.23 jobs; the jobs endpoint exposed no step summaries/logs.
- Do not infer a code failure or a successful test from this runner-level result. Validation remains blocked pending actionable logs.
- Next: obtain readable runner diagnostics; then run gofmt/focused/full/race/vet and Windows native Automation tests. Continue with native EXCEPINFO/puArgErr fixture coverage only after resolving any test feedback.

## Latest continuation — native IDispatch puArgErr ABI mapping

- Added Windows/amd64 test `TestInvokeNativeAutomationDispatchResolvesPUArgErrAgainstPreparedDISPPARAMS` in `internal/runtime/automation_invoke_windows_test.go`.
- The test verifies the actual native DISPPARAMS payload (counts, named DISPID, VARTYPEs, and rgvarg values), injects `DISP_E_TYPEMISMATCH` with `puArgErr=1`, and checks that the returned wrapped error maps to the correct reordered positional argument.
- Test commit: `68ef21807f12e47a9cc7b992c949cba040cc7bf7`; devlog commit: `63277087044059e14fc629b57666bd0a141088d3`.
- No tests were executed; CI status must be checked before claiming validation.
- Next: inspect native property-put DISPPARAMS construction at the syscall boundary and verify `DISPID_PROPERTYPUT`, value-slot placement, and puArgErr=0 metadata. Then inspect EXCEPINFO deferred-fill/cleanup behavior in the same failure path.

## Latest continuation — native Property Put puArgErr mapping

- Added Windows/amd64 integration test `TestInvokeNativeAutomationDispatchResolvesPropertyPutValuePUArgErr`.
- It inspects actual native DISPPARAMS at the syscall seam, including the `DISPID_PROPERTYPUT` named slot and the assigned BSTR at `rgvarg[0]`, then verifies `puArgErr=0` is mapped to the property value.
- Test commit: `e4d9215a0d3397a70a4c97616305d4a59dc67489`; devlog commit: `bf3bf4516ab9f18ed73a9a3cf3f03e57a186135f`.
- The preceding native positional/named test's workflow run `47959097997` failed on both jobs; GitHub did not retain downloadable job logs (BlobNotFound), so this remains an infrastructure/diagnostic gap rather than evidence of a source-level failure.
- No tests have been executed or claimed passing.
- Next: inspect and test native EXCEPINFO deferred-fill behavior and cleanup on DISP_E_EXCEPTION, including partial BSTR population, callback failure, and preserving the primary Invoke HRESULT/metadata while releasing every allocated BSTR.

## Latest continuation — deferred EXCEPINFO through native Invoke

- Added `TestInvokeNativeAutomationDispatchCompletesDeferredEXCEPINFOOnDISPException` to the Windows/amd64 native Invoke test suite.
- The test returns `DISP_E_EXCEPTION`, invokes the deferred-fill callback exactly once, verifies all populated EXCEPINFO fields survive into `AutomationExceptionError`, and checks cleanup scope closure.
- Test commit: `3633b8bce3e38cca5dcbc620dc108bb9a4de512d`; devlog commit: `e92486e08eff12b5e9d02357e8367bf8e5fd8142`.
- No tests have been executed or claimed passing. Latest observed CI for the prior native mapping fixture failed both jobs with logs unavailable; inspect current run status before drawing conclusions.
- Next: add native failure-path coverage for deferred-fill callback failure after partial BSTR allocation and ensure the original Invoke HRESULT remains primary while cleanup errors remain discoverable.

## CI follow-up — deferred EXCEPINFO native fixture

- Workflow run `47959444894` completed with both Windows native Automation and Go 1.23 jobs marked failed; the jobs endpoint provided no step summaries/log URLs.
- No test pass is claimed and no source-level diagnosis can be made from the current CI response.
- Next: restore readable CI logs or run locally on a working Go 1.23 runner; then address actual compiler/test failures before expanding the COM lifecycle suite.

## Latest continuation — Invoke exception survives deferred-fill failure

- Added `TestInvokeNativeAutomationDispatchPreservesDISPExceptionWhenDeferredFillFails` in the Windows/amd64 native Invoke tests.
- It injects `DISP_E_EXCEPTION`; the deferred callback fills partial Source/Description/WCode/SCODE metadata and then fails. The test asserts the original Invoke HRESULT and partial EXCEPINFO remain inspectable, the callback failure remains discoverable, and the resource scope closes.
- Test commit: `9746e7f84d5e60a77f4b2f8712c1fcf5373bd5f8`; devlog commit: `c0dca96219aa00f0a0b881bf4dfca694793486e2`.
- Existing lower-level `TestCompleteNativeEXCEPINFOFailedDeferredFillRemainsCleanupOwned` already covers partial BSTR cleanup ownership; this new test crosses the full Invoke boundary rather than duplicating that unit test.
- No tests were executed or claimed passing. Prior CI failures have no downloadable logs; verify the latest workflow before claiming validation.
- Next: audit `clearNativeEXCEPINFO` and BSTR free error semantics, then exercise cleanup retry when SysFreeString cannot be resolved or the EXCEPINFO cleanup callback fails. Preserve the original Invoke failure while making cleanup debt retryable.

## CI follow-up — deferred-fill failure integration

- Workflow run `47959814281` completed with both Go 1.23 and Windows native Automation jobs marked failed; job summaries and downloadable logs were unavailable.
- No validation pass is claimed. Treat this as an unresolved runner/diagnostic issue until actionable output is available.
- Current next priority: recover CI diagnostics and run gofmt plus focused Windows and Linux tests before further COM lifecycle implementation.

## Latest continuation — retryable native BSTR cleanup

- Added an injectable `nativeSysFreeStringCall` seam and changed `NativeAutomationBSTR.Close` to retain its pointer and ownership when release fails; a later Close retries the same allocation.
- Changed `clearNativeEXCEPINFO` to attempt HelpFile/Description/Source independently, zero only successfully released pointers, and leave failed pointers available for the resource scope's retry.
- Added Windows tests for standalone BSTR retry and scope-managed EXCEPINFO partial cleanup/retry.
- Implementation commits: `91942181387789f4c13491849706b2455c8b8599`, `95cc8880ea55e952a75685153cd216c4ee51f98b`; tests: `ae4025490a730d8bd70b0086476111488310586b`, `27cfc27bc36176904f10fffc64fb01b064d717ca`; devlog: `129e2b8f0267e418556523352016ed8a1f2de14b`.
- No tests have been executed or claimed passing.
- Next: inspect VARIANT clear and COM Release ownership paths for the same premature-done pattern; centralize native release seams and add retry tests for interface references and VARIANT buffers. Then inspect latest CI for actionable output.

## CI follow-up — retryable BSTR cleanup

- Workflow run `47960310004` failed in both Go 1.23 and Windows native Automation jobs; the jobs endpoint returned `logs_url: null` and `steps: null` for both.
- No validation pass is claimed. This continues the unresolved CI observability issue.
- Next: run gofmt and Windows/amd64 focused tests in an environment with a real Go toolchain; current remote editing environment cannot execute Go tests.

## Latest continuation — shared object lifetime under Set Nothing

- Added end-to-end class lifecycle regression `TestSetNothingTerminatesSharedObjectOnlyAfterLastReference`.
- It checks two typed VBA variables alias one class instance; `Set first = Nothing` leaves `second` usable and does not run `Class_Terminate`; clearing `second` runs termination once; repeated clears/context close do not repeat it.
- Test commit: `3a1ac80f848408ee5dcc9c1bbe59191daa48c8a5`; devlog commit: `065b0381a0083847049a298fecdc5e53bbceea8f`.
- CI run `47960969548` failed both Go 1.23 and Windows native Automation jobs with no steps or downloadable logs. No tests are claimed passing.
- Next: inspect actual object return ownership at function boundaries and typed interface projections. Add end-to-end cases where a function returns an object alias, caller rebinds/clears it, and the source's reference remains valid until its own last owner is released. Then continue with `WithEvents` subscription lifetime and event-source disposal boundaries.

## Latest continuation — interface projection lifetime

- Added `TestInterfaceProjectionKeepsObjectAliveAfterConcreteAliasSetNothing`.
- It verifies concrete and interface-typed variables share the underlying class instance lifetime: clearing the concrete variable leaves the interface projection alive and callable; clearing the final interface reference disposes the instance.
- Test commit: `9d70c30e9c105e79308a8db5b8751fa44005441f`; devlog commit: `f7a1d9462d5ddeffc81e0d6a2aa3442f35577ab4`.
- Workflow `47961437380` failed both Go 1.23 and Windows native Automation jobs with no steps/logs available. No test pass is claimed.
- Next: inspect and extend `WithEvents` lifecycle integration at the language level: source reassignment, `Set source = Nothing`, event callback admission after detachment, subscriber teardown, and retry after unsubscribe failure. Existing unit-level callback lease/detach tests are extensive; prioritize a source-level scenario proving event subscriptions do not retain or call disposed VBA instances.

## Latest continuation — WithEvents source replacement

- Added a language-level integration regression that replaces a live `WithEvents` source through public VBA `Attach`, verifies old subscription removal and new subscription activation, and proves only the replacement source can reach the sink.
- Then detaches with `Set source = Nothing`, verifies no further callbacks, and confirms caller-owned source instances remain independently usable.
- Test commit: `3b3f1fa03f3d289fa4e87c7c67e310ac2e6883b7`; devlog: `38aa02b6bc5e5832d26705129af2523b5bee0af6`.
- Workflow `47961883229` failed both jobs with no readable step/log details. No tests have been run locally or claimed passing.
- Next: inspect object destruction and WithEvents subscription ownership when the source itself reaches its final reference while still bound; add a regression for source destruction invalidating its event generation and ensuring the sink no longer retains a callback path. Then examine re-entrant event delivery during replacement/detach for a reproducible edge case.


## Latest continuation — re-entrant WithEvents detachment

- Added a source-level regression where the event handler detaches its own `WithEvents` field using `Set source = Nothing` while its callback lease is active.
- It asserts current callback completion, listener removal, no subsequent delivery from the old source, and independent continued use of the source object by the caller.
- Test commit: `3b3b50d9a94c282bb00a01ae0e41f7ad3aa5dc31`; devlog: `c95a6bdd190301bf9a30b6b09ba1b9836bd5c4ac`.
- No workflow run was visible when checked, and tests have not been run locally. Do not claim passing validation.
- Next: test source final-reference release while a sink is still bound, including destruction-triggered event invalidation. Inspect the object reference-count path and determine whether the event subscription itself accidentally creates an ownership cycle; add a regression that distinguishes subscription registration from an actual VBA object reference.


## Latest continuation — concurrent class termination lifecycle reads

- Added `TestClassInstanceRetainAndAliveChecksSynchronizeTerminationTransitions` in `internal/interpreter/class_runtime_lifecycle_concurrency_test.go`.
- One goroutine alternates the lifecycle-protected `terminating` flag while four workers concurrently call `ensureAlive`, retain object-reference leases, and close successful leases.
- The test checks expected rejection during termination, balanced successful leases, and absence of unexpected lifecycle errors; it is intended for the interpreter race suite.
- Test commits: `3e95672efdb4e926f8d7c5ce2affa6b73b688513`, import correction: `a429e6779d34f6367977b40a1f727ccca770d8a7`; devlog: `c1a3b6e5cd2b40a0acbff9707c6fa8b20e926670`.
- Validation is pending. Latest Actions jobs have runner_id=0 and no steps, so neither compilation nor tests are confirmed.
- Next: inspect the final-reference release path for a WithEvents source while a sink remains bound; verify that subscription registration does not create an owning reference cycle and that source disposal invalidates delivery safely.


## Latest continuation — WithEvents detachment before source termination

- Added `TestWithEventsDetachmentInvalidatesOldSourceBeforeClassTerminateRaisesEvent` in `internal/interpreter/with_events_detach_termination_event_test.go`.
- Reproduced a lifecycle ordering hazard: replacing/detaching a WithEvents field could release the old source's final owned reference before the sink advanced its event generation and unsubscribed. The old source's `Class_Terminate` could therefore raise an event into a sink that had already detached it.
- Updated `bindWithEvents` to temporarily retain the previous source, commit the new field/generation, invalidate and unsubscribe the old generation, and only then release the temporary hold. Failed/panicking hold cleanup is preserved on the field variable for retry.
- Commits: regression `cde1fcea63e6ecf23b1666d2729ec12dccb33c28`; implementation `1c9dc694cf4d1fd8311096dd4ca0a02bba8ca393`; panic-safe cleanup `95f6ee88cdfe6b74f6655aac8723139551858ebb`.
- Validation remains unverified: Actions jobs continue to terminate with runner_id=0 and no execution steps/logs. No passing test claim is made.
- Next: add coverage for failed temporary-hold release/retry and concurrent host event delivery during source replacement; then diagnose CI runner availability separately from code correctness.


## Latest continuation — retryable WithEvents temporary source hold

- Added `TestWithEventsTemporarySourceHoldReleaseFailureRemainsRetryable` in `internal/interpreter/with_events_temporary_hold_retry_test.go`.
- The source raises an event from `Class_Terminate` and then fails termination. Detaching the sink must report the release failure, must not deliver the termination event to the detached sink, and must preserve the temporary source lease on the field variable for `Environment.Close` to retry.
- The fixture also verifies the one-shot termination callback is not re-run during cleanup retry.
- Commits: initial test `dfe7bff4e738a6373ef4b68083775a3ee1bfeab4`; fixture type correction `47d381bd6ae22fec74296ef03dc01463cf44992d`.
- Validation is pending; remote GitHub editing does not execute Go tests. Check Actions for actual runner execution before reporting results.
- Next: inspect current Actions runner failures and obtain job logs; then validate this focused test and the interpreter suite before adding further lifecycle cases.


## Latest continuation — strengthen WithEvents cleanup retry regression

- Tightened `internal/interpreter/with_events_temporary_hold_retry_test.go`: simplified the sink module fixture and made the Detach invocation explicit as `sinkObject.Detach()`.
- The test covers a failed final temporary source lease release after `Class_Terminate` raises a stale event and then errors; it checks the event is not delivered and that context cleanup can retry the retained release obligation.
- Test fixture repair commits: `e2638b5eef9111465b55a2fb76f63e6a1be274c6`, `fba830e81bb59e3be62c9a81b952935e1bbd64bf`, `d2e5147e74537b6278cad74bfd8ed614fe60feb2`.
- Validation is still unverified. GitHub Actions jobs continue to fail before runner assignment (`runner_id=0`, no steps); rerunning the failed jobs did not resolve it. Do not report tests as passing until an actual runner executes them.
- Next: diagnose repository Actions runner/service configuration and review the regression fixture against existing lifecycle test conventions before adding more concurrency work.


## Latest continuation — Automation event ByRef staging contract

- Added table-driven regression coverage in `internal/interpreter/automation_event_identity_test.go`: `TestAutomationEventStagingOnlyCreatesWritableReferencesForPresentByRefArguments`.
- The test verifies staged argument references are created only for present VBA ByRef parameters with host-side ByReference=true and direction `out` or `inout`; it rejects ByVal, Missing Optional, input-only, and host non-reference cases.
- Inspection confirmed `automationEventStagedReferences` already applies these eligibility checks, matching `writeBackAutomationEventArguments`. This change adds explicit regression protection; it does not claim a runtime bug fix.
- Commits: `0447157b829a3db00b52204eea6c96c87534fae1` (test), `7f689b1b17259caa6a8580afb5a59422d5638b84` (AST type correction).
- CI run `47967186420` still fails before runner assignment: both jobs have `runner_id=0` and empty steps. No Go formatting, compile, test, race, or vet command has run in CI; no local Go execution is available in this workflow.
- Next: keep expanding Automation event contract coverage around ByRef alias groups, direction semantics, and stale dispatch references; separately resolve Actions runner provisioning rather than modifying test commands to mask infrastructure failure.


## Latest continuation — preflight validation for Automation ByRef references

- Changed `automationEventStagedReferences` to return an error and validate each eligible host `DispatchReferenceLifecycle` before invoking the VBA event handler.
- Rationale: previously an already-expired host ByRef reference was detected only during write-back, after the VBA handler had already run and potentially produced unrelated side effects. The callback now rejects it before handler execution; write-back validation remains in place to catch expiry during handler execution.
- Added `TestAutomationEventStagingRejectsExpiredReferenceBeforeHandlerInvocation`; updated existing staging tests for the new error-returning helper.
- Commits: `56c721bc6f94185235628bdfb5d0d2b15e8a45e4` (implementation), `0d487d120bfc7a8d695032b7f57d578b9fd07438` (regression test), `d074ec6c83248c3e3d2fd2efc51a5ea2e1ee6791` (test formatting).
- Latest Actions run `47967636224` failed before runner assignment; Linux and Windows jobs both have `runner_id=0` and no steps. No compile/test/race/vet result is available. No local Go execution was performed.
- Review note: validation is intentionally repeated at write-back because the host reference may expire while the VBA handler is running.


## Latest continuation — Automation event write-back result integrity

- Hardened `writeBackAutomationEventArguments`: before snapshotting or touching any host reference, it now requires the returned argument slice length to equal the number of supplied event arguments that correspond to declared handler parameters (`min(len(source), len(parameters))`). This preserves the existing behavior of ignoring trailing host Optional arguments that were intentionally excluded from a shorter VBA handler while rejecting truncated internal results.
- Added `TestAutomationEventWriteBackRejectsIncompleteResultsBeforeAccessingReferences`; verifies a result-count mismatch returns a diagnostic without reading or writing the host reference.
- Commits: `7be163a03f98071ef65b68d398d3dde3457c2699` (implementation), `b43ca1a3b3ed3bc8c042362d6a71ed0fcddd7a32` (regression test).
- Latest Actions run `47967951310` failed before runner allocation: Windows and Linux jobs both report `runner_id=0` and empty steps. No Go compile/test/race/vet commands ran; local execution is unavailable here.
- Next: validate the exact argument-count contract against named/Optional/ParamArray host binding paths, then continue COM event parameter direction and alias write-back coverage.


## Latest continuation — two-phase Automation event reference staging

- Refactored `automationEventStagedReferences` into two phases: first validate every eligible present ByRef/out-or-inout Automation reference; only after all lifecycle preflights succeed, allocate the alias-preserving staged references.
- Extracted `isWritableAutomationEventReference` so both phases share exactly the same eligibility predicate (declared VBA ByRef, present host argument, host ByReference, out/inout direction, non-nil dispatch reference).
- Added `TestAutomationEventStagingPreflightsAllReferencesBeforeCreatingStagedSet`: first reference is valid, second is already expired; verifies both preflights happen, no staged set is returned, and neither reference is read or written.
- Commits: `6b1b0012fd965bc8541ccdc2f46cf24131a7d711` (implementation), `9d2aeb46b75bead5d3ae0b5bc7ba81408028c355` (test).
- Validation: source-level inspection only; no local Go toolchain execution. The prior Actions runner-allocation failure remains the latest known CI state; re-check on the next pass.


## Latest continuation — two-phase Automation event write-back preflight

- Changed `writeBackAutomationEventArguments` to validate the complete eligible ByRef/out-or-inout reference set before reading any caller-owned snapshot. Snapshot collection and transactional writes now begin only after all lifecycle checks succeed.
- This closes the read-side-effect gap where an early valid reference could be read before a later expired reference rejected the same write-back operation.
- Added `TestAutomationEventWriteBackPreflightsAllReferencesBeforeSnapshots`: first reference valid, second expired; asserts both lifecycle checks run and neither reference is read or written.
- Commits: `badd23c0c0c3dc2c638fb119867c2fc386305971` (implementation), `d472f54416944686dd2fe0668db1ced4e05a211e` (test).
- Validation remains source-level only until a runner-backed CI execution is available; no local Go tests were run.


## Latest continuation — aliased Automation wrapper lifecycle preflight

- Clarified `DispatchReferenceLifecycle` contract in `internal/runtime/automation_dispatch_reference.go`: `ValidateDispatchReference` is a read-only, repeatable check and must not consume, extend, renew, or mutate the reported scope. Callers may validate the same reference during staging, write-back, and compensation.
- Added `TestAutomationEventWriteBackPreflightsEveryAliasedWrapperBeforeSnapshot`. Two distinct wrappers advertise the same physical identity; the second wrapper is expired. The test asserts both wrappers are independently validated and shared storage is neither read nor written before complete preflight.
- Existing alias tests continue to cover one staged cell for aliases, one Host write for a shared location, final-parameter fallback value selection, and exactly one rollback for a partially failed aliased write.
- Commits: runtime contract `8d188203aae2da934bb168f34b36c073f6b59d1a`; regression test `04a105bdb35323be1c052b4116ab7c35fc2aa726`.
- Validation: source-level review only; no local Go test execution. CI runner allocation status must be checked separately.


## Latest continuation — checksummed mutation batch manifest and progress lookup

- Added a version-1 SHA-256 envelope for immutable Host mutation batch manifests. Strict decoding rejects unknown fields, trailing JSON, unsupported versions, checksum mismatches, and invalid manifest bodies.
- Added `LookupHostArgumentTransactionMutationBatchProgress`, a read-only projection over the immutable sequence manifest and durable per-mutation receipts. It distinguishes Incomplete, Applied, and Conflict and reports Applied/Applying/Conflict/Missing counts.
- Added regressions for checksum tampering, empty and partial progress, all-Applied completion, and terminal Conflict classification.
- Commits: `4d0da8130431a2d33a04b77b8bb4beb475a46911` (implementation), `53ced33af001fb2fda4abe6bc88226618dd518d4` (tests), `48b190eeec5669f24200e8f4e6c343e552febdbc` and `28ea1b61651fd1c9e463cac112fb2012d819e9fe` (test refinements), `2727dd02d6a9c06b2d4ec23774e3129d486ce631` (plan), `ad516bf9ce987c7206f037640c01dbf170901105` (devlog).
- Validation is unverified. These GitHub API writes did not run gofmt, compile, tests, race, vet, or Windows Automation. Do not report a passing test result.
- Next: add child-process crash/restart and concurrent manifest publication/resume tests; verify filesystem durability on Linux/Windows; then connect the batch progress/status API to real interpreter Host mutations without replaying VBA.

## Latest continuation — concurrent manifest publication tests

- Added independent-store concurrency regressions for immutable batch manifests.
- Identical concurrent publication must be idempotent for all writers; competing different manifests must yield exactly one winner and one `ErrHostArgumentTransactionMutationBatchManifestConflict`, with persisted bytes matching one submitted candidate.
- Commit: `38d0c37400829a079c978be569a7da6feb34a2b7`.
- No Go test execution was available; treat the new tests as unverified until Go 1.23 CI runs gofmt, focused/full tests, race, and vet.
- Next: child-process crash/restart tests at mutation state boundaries, then connect progress/recovery to interpreter Host mutation invocation.

## Latest continuation — staged payload and immutable manifest binding

- Added `StageHostArgumentTransactionPayloadWithManifest` to validate a typed payload, persist replayable bytes first, then persist the immutable mutation manifest. The order ensures recovery never sees a published manifest whose replay payload was never staged.
- Added `LoadHostArgumentTransactionPayloadWithManifest` to load/strictly decode both artifacts and verify the exact ordered mutation set before handing it to an adapter.
- Crash after payload publication but before manifest publication is retryable: the same staging call is idempotent and completes the missing manifest; a different payload remains rejected by the staging store.
- Regression tests cover reopen, idempotent restaging, payload-only crash-gap repair, and manifest/payload mismatch rejection.
- Commits: `7209ec6f1825626d16bed23f965cb998c5db6506`, `574aaae9c2ef7726cc9b5a3b5e8ad147350cf0d4`.
- Validation is unverified; no Go runner was used. Next: crash injection at each publication boundary, subprocess recovery tests, then use the verified payload loader in a concrete Office adapter implementation.

- Additional integrity check: typed payload `AdapterIdentity` must exactly equal the immutable request `CoordinatorIdentity`; a regression rejects mismatches. Commits: `c87d0d263fe7b35c8278f878fd2feb5bd9889c94`, `671980efa2e4bc1b5754eab7616e0d0a20ef9693`.

- CI follow-up: push run `47987952311` for `fba57eca` ended `failure` for Linux and Windows jobs before runner allocation (`runner_id: 0`, no steps); job logs are unavailable (BlobNotFound). This gives no Go formatting/compiler/test evidence. Do not interpret as source failure or success; resolve Actions runner availability and rerun.


## Latest continuation — public Host parameterized Property Get

- Added optional `HostMemberReaderWithNamedArguments` without expanding the required `HostObject` interface, preserving existing adapter source compatibility.
- The public adapter bridges `runtime.NamedArgument` to public `CallArgument`, forwards updated argument values, and preserves caller `Reference` slots by position. Legacy no-argument reads continue through `ReadMember`; non-empty getter arguments require the optional capability and otherwise return `ErrHostMemberNamedArgumentsUnsupported`.
- Tests cover named indexed getter dispatch, legacy fallback, and rejection when the optional capability is absent.
- Commits: `1d289691`, `5caa1f25`, `43f455b4`, `c192901c`, `f32aa23b`.
- Validation has not been observed; run formatting, focused/full tests, race, vet, and Windows Automation on a functioning runner.


## Latest continuation — ByRef reference bridge on public Host calls

- Public `CallArgument` now carries optional `HostArgumentReference` storage. The field is additive; existing `Name`/`Value` call sites continue to compile without changes.
- Public Host member calls receive wrappers over interpreter `runtime.ArgumentReference` slots. Returned arguments map back to the original caller storage so ByRef updates are not lost at the public API boundary.
- Parameterized Property Get uses the same reference bridge and returns the original reference slot after the Host getter.
- Tests cover conversion round-trips and Property Get reference preservation.
- Commits: `aac43238`, `16a80045`, `c4395b51`, `dddc5ea6`.
- Important limitation: optional identity/lease/versioned transaction capabilities are not yet preserved by this generic bridge. Do not treat it as complete transactional ByRef support until those capabilities are bridged and end-to-end tests run.
- Validation remains pending: gofmt, focused/full Go tests, race, vet, and Windows Automation.


### Follow-up — scalar ByRef capabilities

The public CallArgument reference wrapper now forwards identity, invocation lease, and versioned compare-and-write when the internal reference implements the complete set. Regression tests cover those delegates. The implementation intentionally does not advertise a partial subset, because naive nested wrappers hide previously implemented optional interfaces. Partial-set composition and the transaction descriptor/coordinator bridge remain open work. Commits: `23079ad5`, `f7f2dcd6`, `ccc37001`.


Correction: the interpreter runtime exposes transaction descriptors through `runtime.HostArgumentTransactionReference`, not a standalone `runtime.HostArgumentTransactionIdentity` interface. The public bridge in this slice therefore forwards only the actual runtime scalar capability contracts: `ArgumentReferenceIdentity`, `ArgumentReferenceLease`, and `VersionedArgumentReference`. Transaction descriptor/coordinator conversion remains a separate pending task. The wrapper exposes these three optional capabilities together only when all are implemented, to avoid masking capabilities through nested interface embedding.


### CI observation (2026-12-08)

GitHub Actions run `47989569154` for the latest documentation head failed before runner allocation: both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` report `runner_id: 0` and have no execution steps. This is infrastructure/runner evidence only; it neither confirms nor disproves compilation or test correctness. No local Go test execution was available in this work session.


## Latest handoff — arbitrary ByRef capability subsets

The public wrapper now uses seven dedicated adapter shapes to preserve any non-empty subset of runtime `ArgumentReferenceIdentity`, `ArgumentReferenceLease`, and `VersionedArgumentReference`. The tests exercise all seven subsets. Commits: `d403a97d`, `1efd6d6b`, `ddc1bc7a`.

Do not mark transaction integration complete: reverse conversion of `runtime.HostArgumentTransactionReference` to the public `HostArgumentTransactionReference` is still missing, including coordinator/transaction and recoverable operation contracts. Next work should implement and test that reverse adapter rather than adding more scalar wrappers.


## Latest handoff — runtime transaction descriptor bridge

The runtime-to-public adapter now exposes `HostArgumentTransactionReference`, maps its coordinator/domain/location into public types, preserves the opaque handle, and forwards coordinator Begin plus transaction lifecycle methods. Array transactions are forwarded conditionally with metadata validation. The regression test `TestPublicArgumentReferenceBridgesRuntimeTransactionDescriptorAndLifecycle` covers descriptor and lifecycle forwarding.

Next: implement optional recoverable operation Begin/Resolve and read-only lookup in the runtime-to-public direction, then add end-to-end callback tests. Do not claim Go tests pass; they were not run in this workflow.


### Follow-up correction — transactional reference capability composition

The transaction descriptor wrapper is now composed with the same seven scalar-capability shapes rather than being placed around a generic `HostArgumentReference`. This preserves Identity, Lease, and Versioned capabilities on transactional references and uses the transaction location identity as the public alias identity. Regression coverage asserts all three capabilities remain visible. Commit: `4bf6bf63`; test: `a25ea6bc`.


- Additional hardening: typed-nil runtime coordinators are rejected with `isNilInterface`, not only a plain nil interface check. Commit: `a4748a35`.


---

## Latest continuation — operation coordinator process-crash boundary

- Code commit: `651b3f7e537d46fa032b7512b70ca0586788c321`.
- Added a subprocess regression that terminates after the durable `CommitDecided` transition and before the Host publisher returns.
- Parent process reopens the WAL registry and verifies `CommitDecided` is durable; duplicate Execute returns the same resolution and does not invoke Stage.
- Devlog: `docs/DEVLOG_2026-12-08_COORDINATOR_PROCESS_CRASH.md`.
- Push workflow lookup returned no runs. No local Go validation is confirmed; do not claim this test passes until it runs on a functioning Go 1.23 runner.
- This is a persistence/duplicate-execution regression, not a complete Host publication recovery test.
- Next: add crash after Prepared/before CommitDecided, then implement fresh-process staged-payload reconciliation keyed by domain, OperationID, fingerprint, and mutation sequence without re-executing VBA.

---

## Latest continuation — staged-payload process-crash recovery

- Code commit: `487a2b8258f0a39473a8f6d3d245ecdaa5775a3a`.
- Added a subprocess regression using ExecuteWithStagingStore: payload persistence and CommitDecided happen in the child; it exits before Host publication returns.
- Parent reopens WAL and staging stores, verifies exact payload bytes and CommitDecided, and invokes RecoverStoredCommitDecision without re-running VBA. A second recovery pass must not republish.
- Devlog: `docs/DEVLOG_2026-12-08_STAGED_PAYLOAD_PROCESS_CRASH.md`.
- CI/local Go validation is not confirmed. Do not claim tests pass until a functioning Go 1.23 runner executes them.
- Important limitation: the WAL registry documents process-local coordination and does not provide cross-process writer locking or atomic coupling to external Host writes. This regression covers sequential crash/restart, not simultaneous multi-process mutation or exactly-once external effects.
- Next: crash after Prepared but before staged payload/commit decision; define a safe stale-Prepared policy that does not blindly re-execute VBA.


### CI finding — must investigate before claiming validation

- Workflow `47991676693` for code commit `487a2b8` failed in both Go 1.23 Linux and Windows native Automation jobs.
- Workflow `47991792062` also failed after a documentation-only push.
- GitHub returned no job steps and the job-log endpoint returned BlobNotFound, so the underlying failure diagnostics are unavailable. Do not guess the cause.
- First task next session: retrieve/re-run actionable CI diagnostics or reproduce locally, then fix the actual failing command before adding more transaction features.


---

## Latest continuation — Prepared reservation crash boundary

- Code commit: `9655f1c2f5078cc6d36d2acd3259d637dcc72aab`.
- Added a subprocess crash test after durable Prepared reservation but before any VBA stage callback or staged payload.
- Fresh-process recovery must preserve Prepared, reject commit-decision recovery, and prevent duplicate Execute from invoking Stage.
- This is deliberately fail-closed: Prepared cannot be safely retried without authoritative evidence that no side effect occurred.
- Next: add an explicit reconciliation/abandonment path for stale Prepared, then address cross-process WAL writer ownership. CI diagnostics remain unresolved; prior jobs ended before runner allocation (runner_id=0, no steps), so their failure is not evidence of a source test failure.


---

## Latest continuation — WAL writer ownership

- ADR commit: `41be21eb83e3d40574358791993fa3faf14f0b66`.
- Read `docs/ADR_HOST_ARGUMENT_TRANSACTION_WAL_WRITER_OWNERSHIP.md` before implementing multi-process locking.
- Current WAL locks are process-local. Cross-process writing remains unsupported. Implement a reference-counted in-process lease manager backed by exclusive-create sibling lock marker; fail closed on stale marker and require verified manual cleanup.
- Do not claim exactly-once Host side effects from WAL locking; adapter idempotency and authoritative Host reconciliation remain mandatory.
- CI run `47992070995` was retried (attempt 2) and again failed instantly with no runner allocation or steps. This is infrastructure-level evidence only, not a source-level test result.


---

## Latest continuation — WAL writer lease implementation

- Read `docs/ADR_HOST_ARGUMENT_TRANSACTION_WAL_WRITER_OWNERSHIP.md` and `host_argument_transaction_registry_wal_writer_lease.go`.
- Writer lease is now implemented: exclusive sibling marker created before WAL open/replay, same-process reference counting, exact-marker release, explicit verified stale-marker cleanup, and directory sync via platform abstraction.
- Independent-process contention and crash/stale-marker tests are in `host_argument_transaction_registry_wal_writer_lease_test.go`.
- Existing crash recovery tests explicitly remove stale markers only after the child exits. This is intentional operator-equivalent verification.
- Do not auto-delete stale markers or infer liveness from PID. Do not claim exactly-once Host side effects.
- Run gofmt, `go test -race ./...`, Go 1.23 Linux and Windows CI. Previous Actions jobs were failing before runner allocation; inspect new run metadata and artifacts.


---

## Latest continuation — Staging Store cross-process writer ownership

- File-backed staging Save now acquires an exclusive per-directory marker before mutating payload files. The marker is created with exclusive-create semantics, synced, and released only if its bytes still match.
- Same-process Save calls serialize through the existing canonical operation-path mutex; independent processes are rejected while a Save lease is active.
- Crash-left marker recovery is explicit via `RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease`. Never auto-remove based on PID or age.
- `Load` remains lock-free because published envelopes are immutable and Save uses atomic no-replace publication.
- Run gofmt, `go test -race ./...`, and native Go 1.23 Linux/Windows tests when CI runner allocation works.
- Next: add deterministic crash injection around payload temp write, fsync, hard-link publication, and directory sync; then exercise joint WAL + staging recovery at each boundary.


- New cross-store boundary test: `host_argument_transaction_staging_cross_store_crash_test.go` kills a child after payload Save completes but before CommitDecided. Expected invariant: durable payload may exist while WAL is Prepared, but recovery must not publish it. This closes the important "payload saved, decision not recorded" window.

- Staging writer lease manager now reference-counts concurrent same-process Save calls for the same canonical root. Cleanup checks this manager and refuses to remove a live in-process marker.


---

## Latest continuation — Staging persistence crash matrix

- `FileHostArgumentTransactionStagingStore` now has a private test-only crash hook at six durability boundaries: temp create, envelope write, file Sync, file Close, atomic Link, and directory Sync.
- `host_argument_transaction_staging_crash_boundaries_test.go` runs a fresh child process for each boundary, terminates it with `os.Exit`, clears stale writer markers only after observing exit, then reopens WAL + Staging Store.
- The test asserts Prepared/no CommitDecided at every boundary, payload absence before Link and presence after Link, and zero recovery Publisher calls.
- This models abrupt process termination; it does not simulate storage-device power loss. Windows skips directory Sync in the current implementation, so native Windows validation and durability contract review remain necessary.
- Follow-up: decide how to safely garbage-collect temp files left by a crash before Link. Do not delete them during ordinary Save while another Save may be writing under the shared directory lease.

- Validation blocker persists: latest Actions run `47994535187` failed before runner allocation (`runner_id=0`, zero steps); local `git clone` was blocked by DNS resolution for github.com. Do not claim compilation or tests passed. Re-run CI once runner allocation/network is restored.

---

## Latest continuation — earlier-phase cleanup obligations enqueued during teardown (2026-12-08)

- Regression commit: `339337b234c02762f7f6cb3ac5b20e32cb4a60f8`.
- Added table-driven coverage for Host ByRef lease, Host enumerator, and rejected Host transaction cleanup obligations registered by a root-environment cleanup callback after their normal teardown phases have already drained.
- The test requires the first `Close` to retain each obligation without invoking it inline, keep the context retryable, and the second `Close` to invoke it exactly once.
- Focused handoff: `docs/SESSION_HANDOFF_2026-12-08_EARLIER_PHASE_CLEANUP_ENQUEUE.md`.
- Validation is pending. The preceding Actions run had `runner_id=0` and empty job steps; check the run for the code commit and do not infer a test result.
- Next: audit late enqueue into clone, Variant, activation-frame, and persistent-lvalue cleanup queues; validate on Go 1.23 Linux and Windows when runners are allocated.

---

## Latest continuation — late Clone, Variant, and Persistent LValue cleanup enqueue (2026-12-08)

- Test commit: `ff5552ad6dba815f686e3397212396bdce4a0fa3`.
- Extended `internal/interpreter/context_cleanup_late_phase_enqueue_test.go` with root-cleanup callbacks that enqueue Variant and Persistent LValue obligations after their phases have drained.
- Added a Clone cleanup case using a partial Automation clone whose first rollback Release fails; the pending cleanup is retained by the context and retried by the next Close.
- Existing Host lease, enumerator, and rejected-transaction late-enqueue cases remain covered.
- Focused handoff: `docs/SESSION_HANDOFF_2026-12-08_LATE_CLONE_VARIANT_LVALUE_CLEANUP.md`.
- Validation remains pending: no local Go execution or gofmt verification was performed. Inspect Actions for the exact test commit and require actual runner steps/logs.
- Next: audit Class_Terminate reentrancy and cleanup queue dependency ordering; run Go 1.23 Linux/Windows, race, and vet when runners are available.

---

## Latest continuation — recursive Class_Terminate teardown generations (2026-12-08)

- Regression commit: `3842e49733a7ee7d3ee41b5f66a26b13f8ad9283`.
- Added `TestEvaluationContextCloseDrainsRecursiveClassTerminateGenerations` to verify a terminator-created instance can itself create another instance during the next Close retry.
- The test requires three successive Close attempts to terminate three generations exactly once, retaining one live instance after each non-final attempt and closing only after the final generation is drained.
- Focused handoff: `docs/SESSION_HANDOFF_2026-12-08_RECURSIVE_CLASS_TERMINATE_GENERATIONS.md`.
- Validation pending: no local Go execution or gofmt verification. Require real runner allocation and executed steps for the exact code commit.
- Next: exercise spawn-plus-error/panic paths, verify disposal retry does not repeat successful termination side effects, and audit Static-local mutation during Class_Terminate.

## Latest continuation — Class_Terminate spawn followed by error (2026-12-08)

- Regression commit: `9f26440a796e95a618abc9a12d5d35418cf0357d`.
- Added `TestEvaluationContextCloseRetainsInstanceCreatedBeforeClassTerminateError`: a Class_Terminate callback creates a child and then returns an injected error.
- The test requires both the original failed instance and spawned child to remain registered, preserves the original error, and verifies a later Close completes without repeating the spawn callback or child termination.
- Focused handoff: `docs/SESSION_HANDOFF_2026-12-08_CLASS_TERMINATE_SPAWN_ERROR.md`.
- Validation pending; no local Go tests or gofmt were run.

## Latest continuation — Class_Terminate panic after child construction (2026-12-08)

- Code commit: `e53cbd8e9321c215ade4ffb121af697ebf835471`.
- Added `TestEvaluationContextCloseRetainsInstanceCreatedBeforeClassTerminatePanic`: Class_Terminate creates an owned child and then panics; the test requires the original panic payload to remain discoverable via errors.Is, both instances to remain registered, and a later Close to finish without repeating the spawn callback.
- Fixed the missing `errors` import required by the earlier returned-error regression in the same test file.
- Focused handoff: `docs/SESSION_HANDOFF_2026-12-08_CLASS_TERMINATE_PANIC_AFTER_SPAWN.md`.
- Validation pending: no local Go test or gofmt execution.

## Latest continuation — Static storage created by Class_Terminate (2026-12-08)

- Code commit: `cdfe04a6febe5ede003fc77925d04e80f0f045e7`.
- Added `TestClassTerminateCreatesStaticLocalAndCleanupRetriesWithoutReentry` in `internal/interpreter/class_instance_cleanup_test.go`.
- Starts with no method Static environment; Class_Terminate creates one and stores an owned object reference. An injected Release failure must retain the environment, keep the instance undisposed, and allow a later retry without re-entering Class_Terminate.
- Asserts the termination counter remains one and the Static-owned reference is released exactly once, independently of the caller's reference.
- Focused handoff: `docs/SESSION_HANDOFF_2026-12-08_STATIC_CREATED_IN_TERMINATE.md`.
- Validation pending; no local Go tests or gofmt were run.

## Latest continuation — deterministic, alias-safe module Static reset (2026-12-08)

- Runtime commit: `be44e4b052fbde13abff3c5f5e548340916ac531`; regression tests: `348767c44cf4bc57c4787d471de0f6fe75172c8a`.
- Module Static reset now visits modules and procedure keys in sorted order and closes aliased Environment pointers only once per reset pass.
- Failed shared environments retain all registry aliases for retry; successful cleanup removes every alias.
- Added `TestResetModuleStaticLocalsClosesSharedEnvironmentOnce` and `TestResetAllModuleStaticLocalsRetainsEveryAliasAfterSharedFailure`.
- Handoff: `docs/SESSION_HANDOFF_2026-12-08_MODULE_STATIC_ALIAS_RESET.md`.
- No local Go tests or gofmt were run; CI must be checked on the exact test commit.

## Latest continuation — cross-module Static alias reset (2026-12-08)

- Runtime commit: `f12c4776a3633451fa34cce3983caf15b7b6c2a3`; regression tests: `c7ea0f0978746d244a7617b94063901016eacf2b`.
- Fixed per-module reset leaving stale aliases in other module registries when they referenced the same Environment. Successful close now removes every module Static alias to that Environment; failure preserves every alias for retry.
- Added tests for successful cross-module alias removal and failure/retry through the other module's alias.
- Handoff: `docs/SESSION_HANDOFF_2026-12-08_CROSS_MODULE_STATIC_ALIAS_RESET.md`.
- No local Go tests or gofmt were run; CI validation pending.

## Latest continuation — Static reset reentrancy guard (2026-12-08)

- Runtime commit: `30bb8650c9ced8987a9ecf9776f18b68b8f91122`; regression test: `b73f9b0939625c535b5b3abb7c27f8d5b795ff78`.
- Both module Static reset APIs now share a reentrancy guard. Host Release callbacks attempting nested resets receive `ErrModuleStaticResetInProgress`; the outer reset continues and clears the guard with deferred cleanup.
- Added a regression test exercising ResetAll from an object Close callback during ResetModule.
- Handoff: `docs/SESSION_HANDOFF_2026-12-08_STATIC_RESET_REENTRANCY.md`.
- No local Go tests or gofmt were run; CI validation pending.



## Next batch — indexed Property default-expression compatibility (2026-12-08)

- Current code head for this slice: cebe9377694248762d5a5d0c450d84c045a9c444; docs refresh follows separately.
- Start in internal/interpreter/lvalue.go, function validateIndexedPropertyAccessorSignatures, and tests in internal/interpreter/host_member_test.go.
- Current check compares only whether both corresponding Optional parameters have a Default expression. It does not compare the default expression trees. Implement a side-effect-free structural policy; never evaluate the default expression as part of validation.
- Add source-level coverage that a mismatched accessor family is rejected before evaluating index expressions and before any Host invocation. Preserve ordinary Function-call values and read-only Property Get values as non-LValues.
- Latest CI run #16499 failed both Go 1.23 jobs with no steps/logs exposed (steps=null, logs_url=null). Treat as runner/CI visibility failure, not a source pass/fail. Local clone failed because GitHub DNS could not resolve.
- Checklist at handoff: 1909/3050 (62.59%) before adding the new open tasks; the percentage is not a language-compatibility estimate.


## Latest code continuation — indexed Property Optional default expression parity (2026-12-08)

- Added `defaultExpressionEquivalent` in `internal/interpreter/lvalue.go`; it compares AST structure without comparing source spans/Erl line metadata and never evaluates defaults. Unknown AST expression kinds are conservatively considered unequal.
- `validateIndexedPropertyAccessorSignatures` now uses this comparator for corresponding Optional defaults.
- Tests in `internal/interpreter/host_member_test.go` cover matching and differing identifier defaults; the matching pair intentionally has different ErlLine values.
- Commits: `fde649d8eb5ffc9893753e6eb50b8ac85bcb2ae4`, `4beb4c239347e94266808fe112f1bd443e02cae1`, `63099e307b072e926c07e532c8d3f58a286680e8`, `377f636aef659b88fcd99fbd11378bca78b6253f`.
- CI run #16508 for `4beb4c2` failed both Go 1.23 jobs without exposing steps/logs; the final test commit has no push run returned yet. Do not claim validation. Local Go toolchain execution was unavailable.
- Next: add parsed VBA coverage that rejects an incompatible accessor family before index-expression side effects or Host callbacks; then obtain actual Linux/Windows Go 1.23, race, vet, and gofmt results.
- Current plan checklist: 1914/3057 (62.61%), task completion only.


## Latest continuation — indexed Property declaration preflight before argument evaluation (2026-12-08)

- `validateClassIndexedPropertyTarget` checks the indexed Property Get/Let/Set family and index arity without evaluating caller arguments. Both explicit member receivers and implicit With receivers call it before evaluating named or positional index arguments.
- `classIndexedPropertyCell` still validates defensively after argument capture.
- Parsed regression: `TestIndexedPropertyAccessorMismatchPreflightDoesNotEvaluateIndex` uses a mismatched Get/Let index parameter name and a division-by-zero index expression; expected result is `ErrUnsupportedArgument`, not division-by-zero.
- Commits: `e2624a3fa01b103903b4c9f79689c17af80f7fe2`, `98ee12a7ee4f872d7a78de5f4d33d4b8a6f0d4d1`.
- CI run #16514 failed both Go 1.23 jobs without exposing logs or steps. Treat as inconclusive runner failure; no successful test execution is established.
- Next: add With-block implicit receiver and named-argument regressions; extend the preflight to other l-value consumers only if they share the same early-evaluation hazard. Then pursue readable Linux/Windows test logs, race, vet, and gofmt.
- Current task checklist: 1915/3058 (62.62%), not VBA compatibility.


## Latest continuation — With and named indexed Property preflight (2026-12-08)

- Regression coverage now exercises four cases: explicit positional, explicit named, With positional, and With named indexed Property assignments.
- Each case has a Get/Let index-name mismatch and a division-by-zero index expression; it must fail with `ErrUnsupportedArgument` before evaluating the index.
- Test commit: `63a88b3653162f6a60ba630ede3ea522953a2b07`.
- CI run #16520 failed both Go 1.23 jobs without exposing steps/logs; validation remains inconclusive.
- Next: positive-path evaluation-order tests for valid indexed Property calls, then broaden ByRef alias identity across reconstructed member/array/nested proxy cells. Obtain readable CI logs before claiming tests pass.
- Current checklist: 1916/3059 (62.63%), task completion only.


## Latest continuation — valid indexed Property execution paths (2026-12-08)

- Added `TestIndexedPropertyValidGetLetAcceptsPositionalAndNamedArguments`: four cases cover explicit positional/named and With positional/named assignments and reads. The getter returns the supplied index, allowing the test to assert the expected value after a successful Let/Get sequence.
- Test commit: `814718159645169b348f2a86db739b4637daf2b1`.
- Exact-once and left-to-right expression evaluation are not yet asserted. Next add side-effecting index counters, then continue ByRef alias identity across independently reconstructed proxy cells.
- No CI run was returned for this commit at update time; validation is pending.
- Current task checklist: 1917/3060 (62.65%), task completion only, not compatibility.


## Latest continuation — indexed Property argument evaluation order (2026-12-08)

- Added `TestIndexedPropertyArgumentExpressionsEvaluateOnceInSourceOrder`: a registered external dispatch object's `NextIndex` method records marker values. Indexed Property Put and Get each receive two effectful index expressions; the expected call trace is `[1,2,3,4]`, proving left-to-right single evaluation for this positional path if the test passes.
- Test commit: `1fcec104fb574966bd469e0f6cd4bd4f1bb05027`.
- Next: add named-argument, With-receiver, and Optional/defaulted-index variants. Then investigate any failures through readable CI logs and continue nested-proxy ByRef writeback.
- Current task checklist: 0/0 (NaN%), task completion only, not VBA compatibility.

- CI follow-up for evaluation-order test commit `1fcec104`: run #16528 failed both Go 1.23 jobs without readable steps/logs. Treat validation as inconclusive, not as confirmed source failure or success.
- Latest checklist refresh: 1918/3061 (62.66%), task completion only.


## Latest continuation — named and With indexed Property evaluation order (2026-12-08)

- Expanded `TestIndexedPropertyArgumentExpressionsEvaluateOnceInSourceOrder` with explicit/With receiver variants and named arguments whose source order is intentionally `column` then `row`, while the declared parameter order is `row` then `column`. This checks source expression evaluation order independently from final argument binding order.
- Test commit: `56980e4c92c638171039948265904475b13f2220`.
- No workflow run was returned for this commit at update time; do not claim validation passed. Next cover Optional/defaulted indexes and inspect any test failures with readable logs.
- Latest checklist refresh: 1919/3062 (62.67%), task completion only.

- CI follow-up for commit `56980e4c`: run #16534 failed both Go 1.23 jobs without readable steps/logs. Treat as inconclusive; do not infer a source failure or successful test execution.


## Latest continuation — external indexed ByRef Resume Next failure paths (2026-12-08)

- Extended `TestHostDefaultMemberForwardsExternalIndexedPropertyByRefWithoutReevaluation` with a second error-handler scenario for an external indexed Property Get failure. The test verifies that `On Error Resume Next` captures a non-zero `Err.Number`, continues to the following statement, and does not invoke Property Put after the failed Get.
- Test commit: `bc713ede092cb6c3f488c1e92365331a9e1e14d8`.
- Actions run #16562 is queued at handoff; no test result is available yet. The immediately preceding test commit's run #16561 failed both Linux and Windows jobs before exposing any steps/logs. Do not claim a pass or infer a source failure.
- Next: inspect run #16562 once complete; then cover Optional/defaulted external indexed-property arguments and multi-level chained receiver semantics. Chained receiver probing must not evaluate a receiver twice or silently convert an assignable property into a value-only argument.
- No local Go toolchain execution was available in this session.


## Latest continuation — Optional/defaulted indexed Property arguments (2026-12-08)

- Extended `TestIndexedPropertyArgumentExpressionsEvaluateOnceInSourceOrder` so the matching Property Get and Property Let signatures each include an Optional `layer` index with default value 5.
- Existing explicit positional, named reversed-source-order, With positional, and With named cases now omit that optional index. The dispatch fixture asserts the default value is supplied to both Get and Put while the supplied index expressions retain their exact-once, left-to-right source order.
- Test commit: `ca237ab534148fbfc41d7384897ffca4721c56bb`.
- No test pass is claimed. Previous run #16562 failed both Linux and Windows jobs immediately with empty step arrays; retry was requested, but no readable test logs were exposed. The new commit's Actions result is pending at handoff.
- Next: add omitted-middle-optional plus later named argument coverage, then continue nested receiver ByRef identity without duplicate evaluation.


## Latest continuation — omitted middle Optional slot with later named argument (2026-12-08)

- Added `TestRegisteredExternalOptionalMiddleArgumentMapsLaterNamedArgument` in `internal/interpreter/host_member_test.go`.
- The regression invokes a registered external method as `obj.Probe(11, last:=33)` where the type-library signature is `first, middle Optional (default 17), last`. It asserts Automation receives signature-ordered slots, preserves the omitted middle slot as Missing with its declared default, and maps the later named argument to the third slot.
- Test commit: `bfc853a09e912c2d38cd9ad53f20ed4f8dbc5fd1`.
- CI has not yet produced readable validation evidence for this commit. Do not claim the focused test or full suite passes until runner logs are available.
- Next: use this argument-slot behavior in indexed Property Get/Let/Set cases and verify named argument source-order side effects are not reordered during evaluation.


## CI runner investigation update (2026-12-08)

- Actions runs #16571–#16574 all terminate both Linux and Windows jobs within roughly 1–2 seconds and expose empty `steps` arrays. The workflow definition itself has ordinary checkout, setup-go, gofmt, test, race/vet and diagnostic artifact steps; no source-level failure can be inferred from these runs.
- Latest observed run #16574: `48064963226`, conclusion `failure`, no job steps. The new optional-middle regression is committed at `bfc853a09e912c2d38cd9ad53f20ed4f8dbc5fd1`.
- Treat CI as an infrastructure/runner-startup blocker until GitHub exposes job logs. Do not claim code passed or failed on its merits. Next session should retry workflow_dispatch or inspect repository Actions availability/runner status before making further speculative source changes.


## Latest continuation — indexed Property with omitted middle Optional index (2026-12-08)

- Added `TestIndexedPropertyOptionalMiddleArgumentMapsLaterNamedIndex` in `internal/interpreter/host_member_test.go`.
- The registered Automation property signature is `row, layer Optional (default 17), column` (and Property Put adds `rhs`). Property Get and Put calls supply `column:=...` before `row:=...`, omitting `layer`.
- The regression asserts named index expressions execute exactly once in source order, while dispatch slots are emitted in type-library signature order; the omitted middle slot remains Missing and retains default 17; the Put RHS and Get result are preserved.
- Commit: `36fc77de0b5050d8a94c425022da7a744b99be26`.
- Validation is pending: Actions runner startup failures have not yet yielded test logs. No local Go test execution is claimed.
- Next: cover indexed Property Set/PutRef with Optional index slots, then exercise nested receiver chains and ByRef alias identity.


## Latest continuation — indexed PropertyPutRef slot preservation (2026-12-08)

- Added `TestBuildExternalDispatchRequestPreservesIndexedPropertyPutRefOptionalMiddleSlot` in `internal/interpreter/external_dispatch_test.go`.
- The test builds an external indexed PropertyPutRef signature `row, layer Optional (default 17), column, value` and verifies the middle omitted slot remains Missing with Optional/default metadata, the final object assignment is marked `IsPropertyValue`, the dispatch kind is PropertyPutRef, and object identity is preserved.
- Commit: `705faa317e4d438daff4cd0021728acb9d24e9d9`.
- This is a request-builder regression test; it does not claim a live Windows COM server invocation. CI remains inconclusive until the Actions runner exposes test logs.
- Next: test the full interpreter-to-adapter Property Set path and nested receiver evaluation exactly once.


## Latest continuation — imported indexed PropertyPutRef fixture (2026-12-08)

- Added `TestOfficeDispatchFixtureImportsIndexedPropertyPutRefWithOptionalMiddleIndex` to `internal/interpreter/office_dispatch_fixture_test.go`.
- Unlike the direct request-builder test, this test imports a Type Library descriptor first, then builds the runtime request from the imported member. It verifies declaring library/type/member/DISPID identity, PropertyPutRef kind, declaration-order slots, omitted middle Optional default 17, final property-value marker, and assigned object identity.
- Commit: `5926c85ad4ef41089e99503b0c86a3690fea19f7`.
- It remains a host-neutral import-to-request integration test, not a live COM invocation. Actions runner failures with zero steps still prevent a verified Go test result.


## Latest continuation — interpreter-level indexed PropertyPutRef (2026-12-08)

- Added `TestRegisteredExternalIndexedPropertySetPreservesOptionalMiddleAndNamedIndices` in `internal/interpreter/host_member_test.go`.
- This executes VBA source `Set obj.Item(column:=40, row:=10) = child` against a registered external Type Library member, rather than directly constructing bound slots.
- Assertions cover exactly one Dispatch request, PropertyPutRef invoke kind, declaration-order row/layer/column/value slots, Missing/default metadata for the omitted middle Optional parameter, COM property-value marker, and object identity.
- Commit: `08278855ea7d3873e1c79744d1cabb6ca2ccc652`.
- Test execution remains unverified because GitHub Actions jobs are failing before any steps are created; no local Go test result is available in this session.


## Latest continuation — nested receiver exactly-once regression (2026-12-08)

- Added `TestRegisteredExternalPropertySetEvaluatesNestedReceiverGettersExactlyOnce` to `internal/interpreter/host_member_test.go`.
- Executes `Set root.Child.Child.Item = child` through the interpreter and verifies each nested Host getter is called exactly once, exactly one external PropertyPutRef dispatch occurs, the final slot is marked as the property value, and object identity is retained.
- Commit: `931341cd7999ca3ae1c1a4b7d3df4c4c3899cec9`.
- Test execution is not yet verified; the current Actions jobs still fail before creating any steps.


## Latest continuation — lease-fenced commit decision recovery (2026-12-08)

- Added `RecoverCommitDecisionWithLease` in `host_argument_transaction_recovery_coordinator_lease.go` while preserving the existing recovery API.
- Recovery now returns immediately for already-Committed operations without consuming a new lease epoch. Otherwise it acquires the operation-scoped cross-process lease, requires a positive epoch and a fenced registry, publishes the epoch before Host publication, and routes every state transition through exact-epoch `CompareAndTransitionWithFencingEpoch`.
- The lease is held through durable state resolution and released on success, stale-epoch rejection, and publisher failure. The Host publisher still must be idempotent by stable OperationID; adapters exposed to non-cooperating writers must enforce fencing at the Host boundary too.
- Added `host_argument_transaction_recovery_coordinator_lease_test.go` covering successful epoch publication before publisher invocation, terminal retry without epoch increment, stale lease rejection before publication, publisher failure retaining Unknown/CommitDecisionRecorded, and lease cleanup.
- Commits: implementation `a57be71f44db1de7395d5a98ae7251e093492d71`; tests `f512abb7fed6019e9efd8ed65805f83a9de3a325`; devlog `d37bd2b0a1cb752efad7d8dcbb06db8113ee2d84`; status/plan/README updates `76fefce6960d4889f5d425921dff1b47b00b4b6a`, `9660bdcd31fb557d919da17578da4084e16a694e`, `1bd943f6869fff63b59bb74b2b82be4f2b129725`.
- Actions run for the latest docs commit: `48082966842`; both Go 1.23 Linux and Windows jobs failed before runner allocation (`runner_id=0`, empty `steps`). No Go formatting or test pass is claimed.
- Next: extend lease-fenced recovery tests to two independently opened WAL registry handles and exercise owner handoff (epoch 1 vs epoch 2) under a blocked publisher; then review stale-owner Host-boundary enforcement and the WAL recovery audit contract.


## Latest continuation — cross-handle recovery owner handoff and stale-worker fencing (2026-12-08)

- Added `host_argument_transaction_recovery_coordinator_lease_wal_test.go`, test `TestRecoveryCoordinatorLeaseFencesDelayedOwnerAcrossWALHandles`.
- The test opens two independent WAL registry handles and two lease-store handles over shared paths. Owner 1 acquires epoch 1 and blocks inside Host publication; the test simulates external stale-marker reclamation; owner 2 acquires epoch 2, publishes and commits through the second WAL handle; owner 1 is resumed and its epoch-1 state transition must be rejected.
- Assertions require the final WAL state/result and lease high-water counter to remain at epoch 2. This deliberately models premature supervisor reclamation as an adversarial fencing test, not a recommendation to reclaim a lease while its owner may still be alive. External Host writers outside this protocol still require Host-boundary fencing.
- Test commit: `7af53d561601a22e2d89f638559d5e281f7a744b`; devlog `1eb921ca190f88562a121d12f3ee5736daec47c6`; status/plan/README updates `01038737c576c27351bace5f2af5dbbfffdf7896`, `fd4d3c79ac185973936e352d64e97bcfd351f1ea`, `8c50bd69950a88e21acc112a086e0885e005b435`.
- Go formatting and test execution remain unverified; do not claim test success until Actions allocates a runner and executes the jobs.
- Next: audit Host adapter fencing-token enforcement and the interaction between recovery lease epochs, mutation receipts, and registry epochs; add an integration test that proves a stale token is rejected at the Host boundary, not only at the registry.


## Latest safety correction — Host-boundary fencing for commit recovery (2026-12-08)

- Review found that registry fencing alone cannot prevent a stale publisher from performing an external Host write before its later registry transition is rejected. The lease-aware API was tightened rather than leaving this as a prose-only caveat.
- Added `HostArgumentTransactionFencedRecoveryPublishFunc` to pass the ownership token and fencing epoch into the Host callback. `RecoverCommitDecisionWithLease` now requires active lease validation and durable high-water lookup, checks both before Host publication, publishes the epoch to the fenced registry, and keeps exact-epoch state transitions.
- The Host callback must atomically enforce token/epoch at the actual Host mutation boundary and remain idempotent by OperationID. Preflight validation is not sufficient because ownership may change before the Host write.
- Updated `host_argument_transaction_recovery_coordinator_lease_test.go` for the fenced callback contract. Updated the cross-handle handoff test so the delayed epoch-1 Host write checks its now-invalid token and is rejected after epoch 2 is active.
- Commits: implementation `d931ac201b7372a1dee0ce765f41c5d450d823ce`; API test updates `44289d29462ede762ec54bf56ffe19e0705123b9`; Host-boundary handoff test `1d53233da1c2bf7aef315a3e174123e220bb7455`; updated original devlog `12f001c32892dd8096d2beb1db6805fb873a9034`; new safety devlog `37bfc9aea8649fe48bca416a645e1ab9bb1d178b`; status/plan/README `86cbdb9c245b814d2e7e6d3f1ad160ee0d7c87d1`, `3c4f2a0dc0eb35bf879afc51a4a53c4411656b54`, `85a172b60c5dfbc5a50fd7970611155293905d43`.
- The previous owner-handoff CI run failed before runner allocation (runner_id 0, empty steps). Re-run the focused tests once Actions can allocate a runner; no test pass is claimed.
- Next: review the actual Host adapter implementations and introduce a reusable fenced recovery adapter contract/test fixture so individual Host integrations cannot accidentally ignore the token/epoch arguments.


### Follow-up implementation and test hardening

- The fenced recovery callback was changed from a plain publisher function to the explicit HostArgumentTransactionFencedRecoveryPublishFunc contract; it receives (context, request, ownershipToken, fencingEpoch).
- RecoverCommitDecisionWithLease now requires both HostArgumentTransactionMutationRecoveryLeaseValidator and HostArgumentTransactionMutationFencingEpochHighWaterMark, validates the active token and exact lease-store epoch before publication, and still uses the exact-epoch registry adapter for the durable transition.
- Success test now validates the active lease at the Host callback boundary. The WAL owner-handoff test has the delayed epoch-1 callback attempt active-lease validation after epoch 2 is active and asserts the Host write is rejected. The callback reports through a channel rather than calling t.Fatalf from the worker goroutine.
- Follow-up commits: fenced API d931ac201b7372a1dee0ce765f41c5d450d823ce; callback tests 44289d29462ede762ec54bf56ffe19e0705123b9; handoff Host-boundary test 1d53233da1c2bf7aef315a3e174123e220bb7455; active-lease assertion c151f90a9a13aa5cb15398c5d0009cabfe406eaf; goroutine-safe stale-write assertion 7f0d465acb4e5f438f7121e70772d69dc78ef01e.
- Latest Actions run 48084350998 again failed both Linux and Windows jobs before runner allocation (runner_id=0, empty steps); no source-level test result is available.

- Final handoff assertion correction: because owner 2 releases its marker before owner 1 resumes, the old lease Release is idempotent on a missing marker; the test now expects owner 1 to converge successfully on owner 2's durable Committed result while separately asserting its Host write was rejected. Test commit: 4eeae8701aecafb45d7258d071ba6b85d91a12d1.

- Stronger race-test revision: owner 1 is now resumed while owner 2 is still blocked in its Host callback and holds the active epoch-2 marker. The test verifies epoch-1 token rejection while epoch 2 is live, confirms owner 1 cannot remove/replace the successor marker, then allows owner 2 to commit. Commits: race revision 0b8d44f024345dfbdc5156f9c9e3f8fbdb4a19de; import fix ce6bb348123b4dcdb36f49987e255a8088de2013; devlog 3a5f9d74bb212966b19a5f58c8ad54ed86987347.


## Latest continuation — narrow the fenced Host mutation interface (2026-12-08)

- Review of the batch mutation path found that HostArgumentTransactionFencedMutationAdapter embedded the legacy HostArgumentTransactionMutationAdapter, forcing lease-backed Host integrations to expose both a fenced ApplyMutationWithFencingEpoch entry point and an unfenced ApplyMutation entry point.
- Narrowed the fenced interface to authoritative ObserveMutation plus ApplyMutationWithFencingEpoch. The lease-bound wrapper continues to satisfy the legacy reconciliation interface internally but always delegates writes through the captured epoch.
- Added host_argument_transaction_fenced_mutation_adapter_test.go: stale epoch must be rejected before the mutation implementation is reached; same-epoch retry must converge without a second effective Host application. Includes a compile-time interface assertion.
- Commits: interface refactor 7f8accffd90b0889d9a9d84be211f77afa7e5367; test 3910c5e7fb1216eb6b5108b41234c5b182523ae; structural comparison fix 23b454c2fa983724b9fc13f9f4437eb04734e399; devlog ec8effda0876a78a7cea2ccedbcb687542be871c; status/plan/README aa7974f43914d4b44755df5e6a5e841db7fcd093, f915cb6f69ae5cf2658ccf62fc3170947aa01c99, d5e32448053c5d9f0d5a62e502771555b9c8e4bf.
- Important: the fixture verifies contract behavior but is not a concrete Office/Host implementation. Actual adapters must atomically compare/update their accepted epoch and apply the mutation within the same Host transaction.
- Next: add a lease-backed coordinator race test where an epoch-1 mutation request is delayed until epoch 2 is accepted by the Host adapter, then prove it is rejected without changing Host state or publishing a receipt. Also audit receipt-store epoch guards under this race.
- Go formatting and tests remain unverified; Actions runner allocation failures continue to block execution.

- Latest Actions run 48085720883 (head 123d0a0ea1c2bdfa9acb353cff7875580d679dab) failed both Go 1.23 Linux and Windows jobs before runner allocation: runner_id=0 and steps=[]. This is infrastructure-level failure, not a source test result; no tests are claimed passing.


## Latest continuation — mutation and receipt handoff fencing (2026-12-08)

- Added two regressions to host_argument_transaction_fenced_mutation_adapter_test.go: TestLeaseBoundAdapterRejectsDelayedEpochAfterSuccessorAccepted (epoch-1 adapter rejected after Host accepts epoch 2, no state/effect change) and TestEpochGuardedReceiptStoreRejectsDelayedOwnerAfterHandoff (epoch-1 receipt save started after epoch-2 acquisition is rejected, no journal receipt appears, successor lease remains valid).
- Retained the stale-epoch-before-apply and same-epoch idempotency tests. Corrected the import block after reviewing the committed source.
- Commits: tests 566e90f1b867ff87815c468a873d46a50e94f17c; import correction e7f4217466709353315aa9994cfa073de78d51f4; devlog 5dc762e808fd35a9e8a2062ede8e6f22fd95f56b; status/plan/README updates d1f251ce92a2adaf45eb17e57062a2be73e6a328, a6a13c37be07cdfe8a0dd4a966b5bfcae7cda9ff, d48d2117fb05404574efabbf2072675af67676e5.
- Critical limitation: receipt guard performs lease/high-water preflight before receipt journal Save. The new regression tests stale Save after epoch-2 acquisition; they do not close the TOCTOU race if lease ownership changes between preflight and receipt publication. Receipt publication is not yet linearizable with lease acquisition. Host mutation itself must still be fenced atomically by the Host adapter.
- Next: investigate an operation-scoped serialization primitive shared by lease ownership changes and receipt publication, or formally keep receipts as non-authoritative progress metadata and ensure every recovery path can safely reconcile stale receipts against authoritative Host state. Add crash/reopen tests around that decision.
- Go formatting/tests remain unverified; no CI pass is claimed.

- Actions run 48086435804 for the README update failed both Windows native Automation and Go 1.23 test jobs before runner allocation (runner_id=0, steps=[]). This is not evidence of a source compilation or test failure; source validation remains pending.


## Latest continuation — receipt handoff race convergence (2026-12-08)

- Added TestReceiptHandoffRaceConvergesWhenNewOwnerUpgradesStaleApplyingReceipt in host_argument_transaction_fenced_mutation_adapter_test.go.
- The test injects owner transfer after Worker 1 lease validation but during the high-water read. It demonstrates the non-atomic gap: the old owner may still publish an Epoch-1 Applying receipt. Worker 2 then upgrades it to Epoch 2, freshly observes Host state, performs the mutation through its Epoch-2 fenced adapter, and persists Applied at Epoch 2.
- Verified in test assertions: successor epoch 2, Host ExpectedAfter, durable Applied receipt at epoch 2. This is a convergence property, not a claim of cross-store linearizability.
- Test commit: 8d570316d30d790a14ab637ca286510f962f874b; full recovery extension: 821111e66f69e7c3921d3fd38496a5d25314d5de; devlog: 5ebae72737992a8ea76b40c6602ac8674bb0462c; status/plan/README: a389bf54afff3825dbdc1eb11f436bb7f2ab1d3d, 12b5b7ac7ae3f2e3530dad470086cfe5f2b28b74, 8adf1b0ba94456614de8c28420ef0aaaf690a590.
- Important: receipt metadata can briefly carry an old epoch across handoff; the successor upgrades Applying and re-observes Host before deciding whether to apply. Host mutation atomic fencing remains mandatory.
- Next: inspect all paths that treat Applied/Conflict receipts as terminal, ensuring stale metadata cannot bypass authoritative Host state or operation fencing; add crash/reopen tests for WAL + manifest + receipt reconstruction.
- Formatting and Go tests are still unverified; do not claim test pass until a runner executes.

- Latest Actions run 48087231931 for the handoff update failed both Windows native Automation and Go 1.23 test jobs before runner allocation (runner_id=0, steps=[]). This is infrastructure failure evidence only; source tests have not been executed.


## Latest continuation — Host-effect recovery after receipt journal reopen (2026-12-08)

- Added TestReceiptAndHostRecoveryConvergeAcrossStoreReopenAfterHostEffect in host_argument_transaction_fenced_mutation_adapter_test.go.
- Simulates Worker 1 persisting Epoch-1 Applying, applying the fenced Host effect, and losing the process before Applied receipt publication. The file-backed receipt journal is reopened; Worker 2 acquires a higher epoch, upgrades the receipt, observes Host ExpectedAfter, and completes Applied without replay.
- Assertions: successor epoch greater than epoch 1; final durable receipt Applied at successor epoch; Host state ExpectedAfter; exactly one effective Host mutation and one apply attempt.
- Test commit: 4b2f20075ba69c1c91c0b8600dd01fb97fbb76c4; devlog: fa971eef6c059b90f786603b4d542ac79a85f069; status/plan/README: 109a2cd5cedd372c642ae72758187e5d8915dae1, 2549458e75cfc8eaa02d1a4734d264b37e578201, d980a703cc329f1bf134c6ca6dc23e328aef259b.
- This specifically covers the crash window after Host effect and before terminal receipt. Earlier crash windows and combined WAL+manifest+receipt reconstruction remain open.
- Go formatting and tests remain unverified; wait for runner execution.

- Actions run 48087873102 for the latest test change was queued but then both Go 1.23 and Windows native Automation jobs failed before runner allocation (runner_id=0, steps=[]). No source-level test execution occurred.


## Latest continuation — pre-effect recovery and terminal Conflict (2026-12-08)

- Added `TestApplyingReceiptRecoversAfterReopenWhenHostEffectNeverStarted`: Worker 1 persists Applying and stops before Host adapter invocation; after receipt journal reopen, successor obtains higher epoch, observes ExpectedBefore, applies exactly once, and persists Applied.
- Added `TestTerminalConflictReceiptIsNotSilentlyReopenedBySuccessor`: a successor epoch cannot clear or rewrite terminal Conflict and performs no Host mutation.
- Clarified `ReconcileHostArgumentTransactionMutation`: Applied is successful terminal evidence; Conflict is fail-closed terminal evidence requiring explicit operator/domain repair. A new lease is not permission to erase it.
- Test commits: `6f1c44d4f0737f7412020622cc2e3f93f98b0460`, `10cf0f558d46d180da2defae7013f04bff653aa6`; executor semantics commit `caa790e48453d620af833bdcf8a3b1250c5c9ed7`.
- Devlog `docs/DEVLOG_2026-12-08_PRE_EFFECT_RECOVERY_AND_TERMINAL_CONFLICT.md`; status/plan/README commits `f45b56a550b2d99cdf3c731f76df1275ae23f510`, `0754d33aa2439dff7fe1f5bd905b3afab483fd90`, `31bb0a5c32b7b280587f9237b60315f0a997eaf9`.
- Combined WAL + manifest + receipt reconstruction after reopen remains the next major test target. Existing unknown-outcome test is retained; no claim of cross-store atomicity.

- Latest Actions run `48088519740` failed both jobs before runner allocation (`runner_id=0`, `steps=[]`); no source test execution was performed.


## P10-3 continuation — indexed Property Optional default-expression regressions (2026-12-08)

- Added `internal/interpreter/indexed_property_default_expression_test.go` to exercise the existing structural comparison used by indexed Property Get/Let/Set accessor validation.
- Coverage includes case-insensitive identifiers, equal/different literals, binary operators and operands, precedence/tree shape, named-call argument names/order/values, and rejection of a setter whose Optional index default differs structurally from the getter.
- The production helper `defaultExpressionEquivalent` was already implemented in `internal/interpreter/lvalue.go`; this batch adds focused regression coverage rather than duplicating its implementation.
- Devlog: `docs/DEVLOG_2026-12-08_INDEXED_PROPERTY_DEFAULT_EXPRESSION_TESTS.md`.
- Commits: test `8f3d22a65ad5e2f0be4c846806137e589021a151`; devlog `59d81d96a9affef1fb8bee4d9499b3350dd49002`.
- Validation remains pending an allocated Go runner with readable job steps/logs. Do not claim gofmt, focused/full tests, race, or vet passed until they execute.


## P10-3 continuation — class indexed Property Set ByRef write-through (2026-12-08)

- Added `TestHostDefaultMemberInvocationForwardsClassIndexedPropertySetByRefReference` in `internal/interpreter/host_member_test.go`.
- The regression passes an indexed class Property Get/Set target to a Host default member ByRef parameter. The Host writes a replacement object reference through the captured argument reference; the test verifies the class Property Set accessor updates the original indexed property and preserves object identity.
- Commit: `36e8ecaaacb5a953c6f841163dd46f88609fe4f6`.
- No workflow run was returned for this commit at handoff time. Validation is pending; do not claim the test passed until it executes on a functioning Go runner.


## CI refresh — P10-3 default-expression and Property Set ByRef regressions (2026-12-08)

- Actions run #16834 (ID `48089225568`) for the default-expression test commit and run #16837 (ID `48089345400`) for the Property Set ByRef test commit both failed on Go 1.23 Linux/Windows jobs before exposing any steps or logs.
- Actions run #16838 (ID `48089376061`) for the handoff update also completed with both jobs failed and empty step arrays. The Linux job returned `steps=[]`; the Windows job exposed no steps. No source-level failure can be diagnosed from these results.
- No Go compilation, focused/full test, gofmt, race, vet, or native Windows Automation pass is established. The next action is to obtain an allocated runner with readable logs and execute the focused tests before expanding this path further.


## P10-3 continuation — aliased indexed class-property ByRef identity (2026-12-08)

- Added `TestHostDefaultMemberInvocationPreservesAliasedClassIndexedPropertyReferences` in `internal/interpreter/host_member_test.go`.
- Passes the same indexed class Property Get/Let target twice to a Host default member. Asserts both references expose the same non-empty `ArgumentReferenceIdentity`, and sequential Host writes observe each other's updates rather than stale copied values.
- Devlog: `docs/DEVLOG_2026-12-08_ALIASED_INDEXED_PROPERTY_BYREF.md`.
- Test commit: `7d43070e311aa852aff6e37353074c05c2b69d05`; devlog commit: `87bd482ff05dde78a3fb71db2f766259754f7e2e`.
- Validation is pending; do not claim test success until a Go runner executes the focused and broader suites.


## CI refresh — aliased indexed Property ByRef regression (2026-12-08)

- Actions run #16841 (ID `48089662962`) for test commit `7d43070e311aa852aff6e37353074c05c2b69d05` completed with both Go 1.23 and Windows native Automation jobs failed.
- GitHub returned no step summaries (`steps=null`) and downloading both job logs returned BlobNotFound/404. This is insufficient to diagnose a source failure or establish that tests ran.
- No gofmt, compilation, focused/full tests, race, vet, or Windows Automation pass is established. The next batch should prioritize obtaining an executable local/remote validation path rather than layering more unexecuted regressions.


- Follow-up formatting-only correction to the new fixture: commit `85c1c4924557d11da492d93136a770637193faea`. This does not replace a full gofmt run.


## CI refresh — fixture formatting follow-up (2026-12-08)

- Actions run #16845 (ID `48089859846`) for formatting-only commit `85c1c4924557d11da492d93136a770637193faea` also failed both Go 1.23 and Windows native Automation jobs with no step summaries. This continues the runner/log availability problem; it provides no source-level diagnosis.


## P10-3 continuation — indexed Property ByRef identity boundaries (2026-12-08)

- Extended `TestHostDefaultMemberInvocationPreservesAliasedClassIndexedPropertyReferences` to pass two aliases of `source.Item(2)` and one distinct `source.Item(3)` to a Host default member.
- Asserts same-slot references share a non-empty identity, while a different index on the same receiver/property has a distinct non-empty identity. Sequential writes continue through Property Let.
- Devlog: `docs/DEVLOG_2026-12-08_INDEXED_PROPERTY_IDENTITY_BOUNDARIES.md`.
- Test commit: `6b4a82b570cb5d86cd7ddff76d00a146ef89960b`; devlog commit: `0baae1f248e6d4f62d14aa50453a2a9b1b3767da`.
- Validation pending; do not claim compilation or test success until a runner executes the focused test.


## CI refresh — indexed Property ByRef identity boundaries (2026-12-08)

- Actions run #16849 (ID `48090278045`) for test commit `6b4a82b570cb5d86cd7ddff76d00a146ef89960b` completed with both Go 1.23 and Windows native Automation jobs failed.
- Both jobs again returned `steps=null` and no downloadable job log URL. This does not establish that the Go test command ran or that the new assertions failed.
- Local clone/test execution was also unavailable in this environment because outbound DNS resolution for github.com failed. Validation remains explicitly pending.


## P10-3 continuation — complete indexed Property accessor type-shape validation (2026-12-08)

- Production change in `internal/interpreter/lvalue.go`: indexed Property Get/Let/Set signature validation now compares complete TypeReference structure (qualified project/module identity, Object/Variant flags, fixed-length expressions) instead of only short type names.
- Corresponding array index parameters now compare each lower/upper dimension expression, not only dimension counts. Get return type and Let/Set trailing value parameter use the same full type comparison.
- Regression tests in `internal/interpreter/indexed_property_default_expression_test.go` cover qualified type mismatches, fixed-length/object distinctions, and array-bound mismatches.
- Runtime commit: `a06803d55834f72a3f5e2fdb9b8fd3c668120ce1`; test commits: `fb1901b0de5e9947fcfdfc33fa0ccf5182fe2a74`, `37d78281ce70445f263fcdf4f57ef0da26c1f9f3`; devlog commit: `c5a1076826828c5beeff7ba2d7ac3b4aff5b6c9b`.
- Validation is pending. No compilation, gofmt, focused/full test, race, or vet pass is established.


## CI refresh — complete indexed Property type-shape validation (2026-12-08)

- Actions run #16853 (ID `48090725674`) for runtime commit `a06803d55834f72a3f5e2fdb9b8fd3c668120ce1` failed both Go 1.23 and Windows native Automation jobs.
- Both jobs again returned `steps=null` and `logs_url=null`. No test execution or source-level failure can be established from this run.


## P10-3 continuation — qualified type identity consistency (2026-12-08)

- Found a second type comparator in `class_runtime.go`: `sameTypeReference` was weaker than the newly strengthened indexed-property comparator and ignored module qualification and project alias paths.
- Updated it to compare `ModuleName` and ordered `ProjectAliases` case-insensitively in addition to name, Object/Variant markers, and fixed-length expression. This makes class/interface signature checks respect the same qualified type identity boundary.
- Added `TestRuntimeTypeReferenceComparisonIncludesQualifiedIdentity` for case-insensitive equality and mismatched alias/module/path rejection.
- Runtime commit: `daf78c459268bcb4f64037ea55bd34ce0dc12958`; test commit: `c1971bc53b4146721cbc1d7b94c8c573f8762c12`; devlog commit: `e9df3d5d2f57801fe93ede2f2fdc05bc498aff36`.
- Validation remains pending; no test or build success is claimed.


## CI refresh — qualified type identity consistency (2026-12-08)

- Actions run #16859 (ID `48091216005`) for runtime commit `daf78c459268bcb4f64037ea55bd34ce0dc12958` failed both Go 1.23 and Windows native Automation jobs.
- Both jobs again returned `steps=null` and `logs_url=null`; there is no evidence that the test command started. Validation remains pending.


## P10-4 continuation — analysis-aware qualified type resolution (2026-12-08)

- Added `ProjectAnalysis.ResolveTypeReference`. Qualified references (`ProjectAliases` and/or `ModuleName`) route through the loaded project-reference graph; unqualified references retain existing `ProjectScopes` resolution behavior.
- This prevents a qualified reference from being silently collapsed to a short name and rebound to a same-named local declaration.
- Added a regression test with consumer-private `Point` and referenced public `LibAlias.Point`, asserting distinct project identities and correct qualified resolution.
- Runtime/semantic code commit: `107d35d72e9ddb7ad955cdb260068680cf9c555a`; test commit: `b88f2971cb1fb951d5350db34b7cf8c5d0a5edb0`; devlog commit: `3f87e56d95168b1bb48ebfd1c2ffb2a2df99b65c`.
- Validation not yet run; do not infer build or test success.


## CI refresh — qualified semantic type resolution (2026-12-08)

- Actions run #16864 (ID `48091736599`) for implementation commit `107d35d72e9ddb7ad955cdb260068680cf9c555a` failed both Windows native Automation and Go 1.23 jobs.
- Both jobs again expose `steps=null` and `logs_url=null`; no diagnostic output is available and it is not possible to determine whether tests started. Validation remains pending.


## P10-5 continuation — qualified declaration metadata binding (2026-12-08)

- Followed the new analysis-aware resolver into declaration binding and found a remaining identity-loss path: `ProjectScopes.bindDeclaredTypes` resolved qualified references by short name before project references were available.
- Added `bindDeclaredTypesWithReferences`. Scope-only binding now leaves explicitly project-qualified references unbound; integrated analysis rebinds them through `ProjectReferenceResolver.ResolveQualifiedTypeReference`.
- Binding clears stale metadata before resolution, preventing an incorrect short-name result from surviving a failed qualified lookup.
- Extended the same-name collision regression test to include `RemotePoint As LibAlias.Point` and assert the bound symbol's `DeclaredType` points to the referenced project's `API.Point`.
- Commits: scope behavior `042f0e09c233c249277aea6c3f4bccaa1efa6028`; analysis integration `64c7753fbf040f870dc1bb4d02addca512441a62`; regression `33ccc2033e6e15914d0c416c50966e3b03448f75`; devlog `b32de959539a51ddaa2f85c1acfe5e409d535354`.
- Validation not yet run; no test/build success is claimed.


## CI refresh — qualified declaration binding (2026-12-08)

- Actions run #16869 (ID `48092184146`) for scope-binding commit `042f0e09c233c249277aea6c3f4bccaa1efa6028` failed both Go 1.23 and Windows native Automation jobs.
- Both jobs expose `steps=null` and `logs_url=null`; there is no diagnostic output and no evidence that test execution began. Validation remains pending.


## P10-6 continuation — qualified project array element validation (2026-12-08)

- Found that `diagnoseArrayDeclarator` still handed qualified element references to the consumer-local `ProjectScopes.ResolveArrayTypeDescriptor`, causing valid imported array element types to fail structural validation.
- Qualified array element types are now resolved via `ProjectReferenceResolver`; array rank/bounds are independently validated with a shallow declaration copy whose element type is omitted. This avoids short-name fallback and keeps invalid-reference reporting in the existing type diagnostic path.
- Extended the same-name collision test with a dynamic array `RemotePoints() As LibAlias.Point`.
- Commits: production `10c3479dd0c4acd8b609fc745af919a94734412e`; regression `b96775b2147c9c53e5715743c2688f1ebe08f439`; devlog `7df277bf298c5fcc33ae676179527f6381bb46c4`.
- Validation has not been executed locally; no test/build success is claimed.


## CI refresh — qualified project array validation (2026-12-08)

- Actions run #16875 (ID `48092648643`) for production commit `10c3479dd0c4acd8b609fc745af919a94734412e` failed both Go 1.23 and Windows native Automation jobs.
- Both jobs returned `steps=null` and `logs_url=null`; there is no diagnostic output to establish whether tests started or why the jobs failed.
- Validation remains unconfirmed; do not treat this as a source-code test failure or a passing test run.


## P10-7 continuation — qualified UDT field identity (2026-12-08)

- Fixed the next identity-loss boundary in UDT registration: field descriptors previously resolved all fields through local scopes, even when the AST carried explicit project aliases.
- UDT descriptor building now chooses the resolver belonging to the project that owns the declaration. This matters for imported UDTs whose own aliases differ from the consumer's aliases.
- Qualified scalar and array fields resolve their actual element type through the project reference graph. Array rank/bounds are validated separately, then the qualified element identity is attached to the descriptor.
- Reference graph finalization now calls `bindDeclaredTypesWithReferences(resolver)` for each owning project.
- UDT dependency graph edges now resolve explicit qualified field references through the owning project's resolver; array storage classification does not use the qualified short name.
- Added regression coverage for consumer scalar/array fields, correct dependency edges, and an imported UDT whose field refers to a second project through its own alias namespace.
- Commits: `73ceed8`, `a68452d`, `6dc348c`, `06033e3`, `3551f60`; devlog `d666e7a393334d833fefdb171dd0f44e1c9f425f`.
- Validation not run locally; no build/test success is claimed.


## CI refresh — qualified UDT field identity (2026-12-08)

- Actions run #16880 (ID `48093094704`) for production commit `73ceed8aef620be9a8fef979004629bb81f6e2fe` failed both Go 1.23 and Windows native Automation jobs.
- Both jobs again returned `steps=null` and `logs_url=null`; there is no diagnostic output and no confirmation that compilation or tests started.
- Do not infer a source-level failure or claim validation passed. Local validation remains unavailable.


## P10-8 continuation — Enum identity and unresolved UDT array safety (2026-12-08)

- Added a regression proving explicit `LibAlias.API.Mode` resolves to the referenced Public Enum even when the consumer declares a same-named Private Enum; unqualified `Mode` continues to resolve locally.
- The test verifies the imported Enum's canonical project/module/name identity and the TypeRegistry symbol's owner identity.
- Found and fixed a separate UDT-array metadata bug: after a qualified element lookup failed, successful rank/bounds validation incorrectly set `TypeResolved=true` and effectively replaced the unresolved type with Variant. Shape validation and type resolution are now independent; unresolved element metadata remains unresolved while the array shape/storage kind is retained.
- Added a negative test for an unknown project alias on a dynamic UDT array.
- Commits: `6a0d7d2`, `8957870`, `a831cb0`; devlog `9f93e3cb8922000c4f1531b4873e35e1e4e5c9a2`.
- No local Go toolchain validation was performed; do not claim formatting, compilation, or tests passed.


## CI refresh — unresolved UDT array element fix (2026-12-08)

- Actions run #16889 (ID `48093761426`) for production commit `8957870dc3f824245dc087c22a9de9b413094979` completed with failure in both Go 1.23 and Windows native Automation jobs.
- Both job records expose `steps=null` and `logs_url=null`; no diagnostic output is available and it is not possible to establish whether compilation/tests began.
- This is not evidence of a source-level regression. Local validation is unavailable; validation remains unresolved.


## P10-8 follow-up — qualified UDT array identity assertion (2026-12-08)

- Strengthened the positive imported UDT array regression to verify both the field type and `Array.Element` retain the exact canonical `Library.API.Point` identity, and that the field is consistently classified as a dynamic array.
- Commit: `b74a29f6c20a9e0696b766dc990b99f58df93190`; devlog: `docs/DEVLOG_2026-12-08_QUALIFIED_UDT_ARRAY_IDENTITY.md`.
- Validation remains unconfirmed. The latest Actions metadata has no usable steps/logs, and no local Go toolchain run was performed.
- Next: obtain a functioning runner before expanding this semantic path; then resume P10-3 reference-aware default-member ByRef capture and P10 recovery combined WAL/manifest/receipt reconstruction.


## P10-3 continuation — nested receiver default-member ByRef capture (2026-12-08)

- Runtime now captures nested indexed member arguments (for example `root.Child.Item(2)`) as ByRef l-values using the existing resolver exactly once.
- Regression expands the aliased class indexed-property default-member test to a counting nested Host receiver; checks same-slot alias identity, different-index separation, Property Let writes, and one nested getter evaluation per explicit occurrence.
- Commits: runtime `3eb0826246f14e79b38f8f200fa875934d8de228`; test `80f7ff6113f36f2dc43c6b1bf6bc4db238e0f0ae`; devlog `docs/DEVLOG_2026-12-08_NESTED_DEFAULT_MEMBER_BYREF.md`.
- Actions run #16899 failed; validation is not established. Obtain readable runner logs before treating as a source failure or claiming success.
- Next: failure-path/cleanup coverage for captured nested references; then UDT array element references and combined WAL/manifest/receipt recovery.


## P10-3 follow-up — nested default-member ByRef getter failure (2026-12-08)

- Added failure-path regression for `obj(root.Child.Missing.Item(2))`: the nested getter error propagates, receiver-prefix getters are each evaluated once, and the Host default member is not invoked.
- Commit: `8fea0792d6fa2c32e70fb8edd0077c6335e9d3fa`; devlog `docs/DEVLOG_2026-12-08_NESTED_DEFAULT_MEMBER_BYREF_FAILURE.md`.
- No workflow run was visible immediately after the commit lookup; no local toolchain validation. Do not claim formatting/build/test/race/vet/Windows suite passed.
- Next: verify Actions and add reference/snapshot cleanup coverage on dispatch failure; then UDT field and array-element ByRef capture; then combined WAL/manifest/receipt recovery.


## P10-3 follow-up — default-member ByRef UDT storage (2026-12-08)

- Added regression for forwarding `record.Count` and repeated `record.Items(0)` through a Host default-member call. It checks live references, duplicate array-element identity, scalar UDT writeback, and aliased UDT array-field element writeback.
- Commit: `c6ed90a52143029503cad10a904013d46b145e2f`; devlog `docs/DEVLOG_2026-12-08_DEFAULT_MEMBER_BYREF_UDT_STORAGE.md`.
- No workflow run was visible immediately after commit lookup; no local Go toolchain validation. Do not claim formatting/build/tests passed.
- Next: cover multi-level nested UDT parent writeback (e.g. `invoice.Item.Values(0)`), Host invocation failure cleanup after captured references, then combined WAL/manifest/receipt recovery.


## P10-3 follow-up — multi-level nested UDT array ByRef (2026-12-08)

- Added regression forwarding duplicate `invoice.Item.Values(0)` references through Host default-member invocation. It checks stable alias identity and writeback through Invoice -> LineItem -> array element.
- Commit: `7c8277f4f21ac1be18dd2a60d83dc3a850a257ec`; devlog `docs/DEVLOG_2026-12-08_MULTILEVEL_UDT_DEFAULT_MEMBER_BYREF.md`.
- Previous commit `c6ed90a` Actions run #16907 failed with `steps=null` / `logs_url=null`; no local toolchain validation. Check new commit workflow metadata before next step.
- Next: Host invocation failure after captured UDT references (error propagation/cleanup), then combined WAL/manifest/receipt recovery.


## P10-3 follow-up — Host dispatch failure unwind for UDT ByRef (2026-12-08)

- Added `TestHostDefaultMemberUDTByRefDispatchFailureAllowsContextReuse`: Host receives references to `record.Count` and `record.Items(0)`, returns a sentinel error without writes, and the same EvaluationContext is then reused successfully. Assertions cover original error propagation, unchanged assignment target after failure, and successful retry/writeback.
- Commits: test `8a3d2f30007bffb01f61eb073f59792760ba0276`; comment cleanup `19b27a3195106514407ae07f6759c8fbefb02671`; devlog `docs/DEVLOG_2026-12-08_DEFAULT_MEMBER_BYREF_DISPATCH_FAILURE.md`.
- Actions run #16916 failed both Go 1.23 jobs with no steps/logs exposed. Local clone/test was blocked by DNS/network unavailability. Do not claim formatting/build/tests passed.
- Scope: verifies unwind/context reuse; does not yet establish post-close revocation semantics for references deliberately retained by a Host adapter.
- Next: clarify and test retained-reference lifetime contract; restore an executable validation runner; then combined WAL/manifest/receipt recovery.


## P10-3 follow-up — procedure-to-Host UDT ByRef forwarding (2026-12-08)

- Added `TestHostDefaultMemberUDTByRefReferencesSurviveProcedureForwarding`: caller passes `record.Count` and `record.Items(0)` ByRef into a VBA procedure; the procedure forwards both aliases to a Host default-member call; Host writes must reach the original UDT storage.
- Commits: test `4bf34496d54ace42398316c55f7692a3562936aa`; comment cleanup `a8d3f68fef183737f37c0093a7d988a4a273695c`; devlog `docs/DEVLOG_2026-12-08_PROCEDURE_TO_HOST_UDT_BYREF.md`.
- No run visible for the comment-only commit. Previous run #16916 failed before exposing steps/logs; local clone/test was blocked by DNS/network. Do not claim any tests passed.
- Next: executable CI, then nested UDT parent replacement/activation-unwind alias lifetime, then combined WAL/manifest/receipt recovery.


## P10-3 follow-up — nested UDT ByRef parent replacement (2026-12-08)

- Added `TestHostDefaultMemberNestedUDTByRefTracksParentFieldReplacement`: Host captures `root.Child.Count`, replaces `root.Child` while the invocation is active, and writes through the captured reference. Expected: reference tracks the caller storage path and updates the replacement child's field.
- Commit: `da8c61183bbffc3f318a76334ae72aed78695135`; devlog: `docs/DEVLOG_2026-12-08_NESTED_UDT_BYREF_PARENT_REPLACEMENT.md`.
- Run #16925 was queued at handoff. No test output yet. Check its jobs/logs; if no runner steps, do not infer a source failure or claim validation.
- Next: nested UDT array-element parent replacement, activation unwind lifetime, then combined WAL/manifest/receipt recovery once executable CI is restored.


## P10-3 follow-up — nested UDT ByRef parent replacement (2026-12-08)

- Added two regressions: `root.Child.Count` and `root.Child.Values(0)` are captured as Host ByRef arguments; Host replaces `root.Child` while invocation is active and writes through the captured reference. Expected result: the replacement child is updated via the caller storage path.
- Commits: `da8c61183bbffc3f318a76334ae72aed78695135`; `0c3a9b90777f59234d420bbfbff3ad52fb54276b`; devlog: `docs/DEVLOG_2026-12-08_NESTED_UDT_BYREF_PARENT_REPLACEMENT.md`.
- Run #16925 for the scalar test failed both Go 1.23 jobs with no steps/logs; no run visible yet for array-element follow-up. Do not claim test success.
- Next: procedure-activation forwarding with parent replacement and cleanup, then combined WAL/manifest/receipt recovery once CI can execute jobs.


## P10-3 follow-up — parent replacement through procedure activation (2026-12-08)

- Added `TestHostDefaultMemberNestedUDTByRefTracksParentReplacementThroughProcedure`: caller passes `root.Child.Count` ByRef into a VBA procedure; procedure forwards it to Host; Host replaces `root.Child` during dispatch and writes through the reference. Expected: the replacement child's field is updated, while the Host result is assigned normally.
- Commit: `417e97a56304651f7ea18410b6c4e69008eaa29a`; devlog appended to `docs/DEVLOG_2026-12-08_NESTED_UDT_BYREF_PARENT_REPLACEMENT.md`.
- Workflow lookup returned no run. Local clone/test unavailable due DNS/network. Do not claim any tests passed.
- Next: cover array-element replacement through procedure activation; inspect reference revocation/lifetime contract; then WAL/manifest/receipt recovery.


## P10-3 follow-up — nested array-element replacement through procedure activation (2026-12-08)

- Added `TestHostDefaultMemberNestedUDTArrayElementTracksParentReplacementThroughProcedure`: `root.Child.Values(0)` is passed ByRef to a procedure and forwarded to Host; Host replaces the parent Child UDT and writes through the reference. Expected: replacement array element is updated and Host return assigned.
- Commit: `ce779be4bd2dabd1d56f23289892f823fa0cc16c`.
- Validation remains unavailable; no run/local execution evidence. Do not claim tests passed.
- Next: inspect reference lease/revocation implementation and cover ByRef alias behavior after procedure activation exits; then WAL/manifest/receipt recovery.


## P10-3 continuation — nested Host ByRef failure reaches outer GoTo handler (2026-12-09)

- Added `internal/interpreter/host_member_nested_byref_error_test.go`.
- The parsed VBA scenario forwards two caller variables ByRef through an intermediate VBA procedure into a Host default-member callback. The Host publishes the first reference write and then returns a mapped Automation error.
- The outer caller's `On Error GoTo` handler captures Err.Number, Description, Source, HelpFile, and HelpContext, then executes `Resume Next`. Assertions cover partial-write visibility, the untouched second argument before continuation, caller continuation, handler-state cleanup, and Host/context cleanup.
- Test commit: `54c84245433014c2cd3306228999c087b37e0322`; devlog: `2cc0177eac44e255ef529369e6b4d0ffbd1ef765`; status addendum: `5dc741aabc5aed18dbd9dfcf71393d820b963b91`.
- Actions run #16970 (ID `48104721649`) failed both Go 1.23 jobs before runner allocation: both jobs returned `steps=null` and no log URL. No compile/test pass is confirmed; this is not evidence of a source failure either.
- Next: extend nested Host failure coverage to Property Let/Set setter-side callbacks and compare intermediate-handler versus outer-handler ownership. Keep CI verification explicitly pending.


## P10-3 continuation — nested Host Property Let/Set ByRef failures (2026-12-09)

- Added `internal/interpreter/host_member_nested_setter_byref_error_test.go` with two parsed VBA regressions.
- Property Let case: an intermediate procedure forwards an indexed property argument ByRef; external PropertyPut callback mutates the index reference then returns mapped Host error. Outer `On Error GoTo` captures all five Err fields and resumes.
- Property Set case: an intermediate procedure forwards an Object ByRef; external PropertyPutRef callback changes the object reference to Nothing then returns mapped Host error. Outer handler captures mapped metadata and resumes.
- Assertions cover persisted completed ByRef mutations, caller continuation, correct PropertyPut/PropertyPutRef invocation kinds, and handler cleanup.
- Test commit: `341db08c48ba897bb9c64db36a9507e67348d610`; devlog: `18e4c4861deb7d2ae3ea67e222f6a192ec4d6958`; status addendum: `45a2e6888ef190f0fa8537d02b5d40c649caa03d`.
- Actions run #16974 (ID `48105087161`) again failed both Go 1.23 jobs before runner allocation; both returned `steps=null`, with no logs. No compile or test outcome is known.
- Next: add intermediate-procedure handler ownership cases for Property Let/Set, then test reference lifetime/revocation when Host retains a ByRef handle beyond the procedure activation.


## P10-3 continuation — intermediate Host Property Let handler ownership (2026-12-09)

- Added `internal/interpreter/host_member_intermediate_setter_handler_test.go`.
- An intermediate VBA procedure forwards a Long argument ByRef into an external indexed Property Let. The Host callback mutates the forwarded reference and then returns a mapped Automation error.
- Unlike the outer-handler tests, the intermediate procedure installs its own `On Error GoTo`, captures Err metadata, executes `Resume Next`, continues its own body, returns, and lets the original caller continue.
- Assertions cover ByRef mutation visibility at the original caller, Resume Next continuation point, one PropertyPut dispatch, and no handler-state leakage.
- Test commit: `a400e551f35e15ba5249947f05f7fd1e17f2c44e`; devlog: `6b00321bccf5b61b74ed61dd02897d8a1ccd30f4`; status addendum: `d522942d328e6236345cfc1a06d1281acbfa0555`.
- Actions run #16978 (ID `48105390704`) again failed both Go 1.23 jobs with `steps=null` and no logs. No actual compilation or test result is available.
- Next: add the Property Set counterpart for intermediate-handler ownership, then inspect the concrete ByRef reference implementation to test post-activation stale-reference access. Do not assume a reference expires until the implementation contract confirms it.


## P10-3 continuation — intermediate Host Property Set handler and reference lifetime contract (2026-12-09)

- Added `internal/interpreter/host_member_intermediate_property_set_handler_test.go` as the Property Set counterpart to the earlier intermediate Property Let test.
- The intermediate VBA procedure receives an Object ByRef, invokes external PropertyPutRef, handles the Host callback's mapped error locally, captures Err metadata, resumes after the failed setter, and returns to the caller. The Host callback writes Nothing through the live ByRef reference before returning the error.
- Test commit: `ca3eb259e0374ed6fa36460a8f582bb63e5a847c`; devlog: `1c1da3c211a404f49d0783987811bc267e2febc8`; status addendum: `e421a94dd5258ee875ae0a791dbf66aa481c9206`.
- Reference lifetime investigation: interpreter `variable` cells may use `readValue` / `writeValue` closures as proxy aliases over caller storage. A forwarded ByRef parameter is not necessarily owned by the callee's Environment. The dispatch-reference contract is bounded to `InvokeDispatch`; adapters retaining a reference must establish their own clone/ownership contract. A Host transaction descriptor's opaque Handle must remain valid through transaction `Close`, which is a distinct lifetime. Do not apply one blanket invalidation rule to these different objects.
- CI run #16982 (ID `48105723372`) failed both ubuntu-latest and windows-latest jobs with `steps=null` and no logs. The workflow config explicitly uses GitHub-hosted `ubuntu-latest` and `windows-latest`; no evidence indicates a source compilation or test failure. A rerun of failed jobs was requested; inspect its new attempt before claiming validation.
- Next: inspect the rerun outcome; add an explicit lifetime test around the actual Host DispatchReference wrapper to prove it is only valid during `InvokeDispatch` and cannot be retained accidentally, or document why the existing interface intentionally exposes no revocation mechanism. Also add a focused Environment proxy-cell test to prove a forwarded ByRef remains valid for the caller after callee teardown.

- Follow-up rerun for Run #16982 reached attempt 2 but still did not allocate runners: GitHub jobs API reports `runner_id=0`, empty `runner_name`, and `steps=[]` for both `ubuntu-latest` and `windows-latest`; this confirms no source steps ran. Rerun did not provide a code-level result.
- Handoff update commit: `f0fb9a61004643b29cf6aaa8e65d00af3826578c`.


## P10-3 continuation — DispatchReference expiry before WriteBack (2026-12-09)

- Inspected the runtime's `DispatchReferenceLifecycle` contract and `AutomationDispatchReferenceSet.WriteBack`: lifecycle validation occurs at Bind, at the all-reference preflight before publication, and again immediately before each individual write. Compensation retry also validates before invoking a destination.
- Added `internal/runtime/automation_dispatch_reference_lifecycle_test.go`: bind a live invocation-scoped reference, stage a new value, expire the adapter scope before WriteBack, then assert rejection before any caller-storage write, unchanged caller value, zero Write callbacks, and a still-Bound set with no compensation obligation.
- Test commit: `fc25fa620e175279a6a2b04b11a5853ee28eb5b6`; devlog: `ed4a0aea9636ed026e38456462d1b3eb618fb3da`; status addendum: `0085cb24402deac5216ef107d289b1523847c75a`.
- CI Run #16987 (ID `48106166035`) failed both Go 1.23 jobs with no steps/logs; the failed jobs were rerun. Inspect attempt 2 before drawing conclusions. No Go test result is currently available.
- Next: test lifecycle expiry between the set-wide preflight and an individual destination write, and during compensation retry. Keep the distinction clear: adapter owns invocation-scope validity; runtime only validates the adapter's capability at safe boundaries.

- Run #16987 attempt 2 also failed before runner allocation: both jobs report `runner_id=0`, empty `runner_name`, and zero steps. This is infrastructure-level non-execution, not a code-level test outcome.


## P10-3 continuation — DispatchReference expiry between preflight, Write, and compensation (2026-12-09)

- Added `internal/runtime/automation_dispatch_reference_expiry_race_test.go` with two deterministic tests.
- Test 1 expires the reference at the per-destination lifecycle guard, after Bind and WriteBack's set-wide preflight. It asserts Write is never invoked, caller storage remains unchanged, and no compensation obligation is fabricated.
- Test 2 expires a previously written destination exactly when rollback validates it after a later destination fails. It asserts the rollback obligation remains pending, RetryCompensation does not call an expired reference, and restoration succeeds once the adapter reports the scope valid again.
- Tests explicitly do not claim to eliminate a true concurrent check-then-write race. Since ValidateDispatchReference is read-only and separate from Write, adapters that can invalidate concurrently must serialize scope validity with the Write operation.
- Test commit: `bf3d8216abc7f15223fdb39172a60d70ced453a6`; devlog: `431af49797026753ea03a57d3b7c415d14f70ce6`; status addendum: `0ce348258a5cce16d6f63900e629aaa95d33b1ff`.
- CI Run #16992 (ID `48106507298`) failed both Go 1.23 jobs with `runner_id=0`, no runner name, and zero steps. A rerun of failed jobs was requested; inspect the new attempt. No source/test result is available yet.
- Next: inspect CI retry, then examine whether the DispatchReference lifecycle interface should offer an atomic scoped operation/lease callback rather than a check-then-write pair. Any API change must preserve compatibility with existing adapters and should be justified by a concrete concurrent invalidation test.

- Run #16992 attempt 2 also completed without allocating runners: both jobs still report `runner_id=0`, empty `runner_name`, and `steps=[]`. This CI result provides no evidence about compilation or test correctness.


## P10-3 continuation — atomic DispatchReference write lease (2026-12-09)

- Added optional `DispatchReferenceWriteLeaseProvider` / `DispatchReferenceWriteLease` capability in `internal/runtime/automation_dispatch_reference.go`. The provider atomically acquires a write scope or rejects; the returned lease keeps the destination writable until `Close`.
- `AutomationDispatchReferenceSet` uses the scoped helper for forward write-back, immediate compensation, and compensation retries. Legacy adapters retain lifecycle validation followed by `DispatchReference.Write`.
- The helper distinguishes lease acquisition failure from an attempted write, so an acquisition failure does not create a false compensation obligation. Acquire/write/close panics are converted to callback errors.
- Tests cover successful begin/write/close order and expiry at lease acquisition after set-wide preflight. This is per-destination atomicity, not multi-argument transaction atomicity; host adapters must implement the lock/lease correctly.
- Commits: implementation `dcd14016bd9f2c9b489c045f7446cf5b4653d3eb`; final lease tests `bb85358fc40e8592abb5004188330fcac27c16d4`; devlog `c9a193a3ca2294886f7fe42e05040a1b21ad43e8`; status `2be59b89b29806f2aa78109d3fade6d11854ffde`.
- CI validation pending. Next: test lease close failures/panics and compensation behavior, then evaluate a real adapter implementation path.


## P10-3 continuation — DispatchReference lease failure-path hardening (2026-12-09)

- Runtime now attempts to Close a non-nil lease returned together with a BeginDispatchReferenceWrite error; acquisition remains unattempted for compensation purposes.
- Added lease tests for close error (forward publication is compensated), lease Write panic (Close still runs and compensation restores the original), lease Close panic (panic contained and compensation attempted), and partial acquisition cleanup (Close called, no Write, no false compensation).
- Commits: runtime cleanup `684cba59726df038d1033a3fccc65c0cc2efc5f4`; tests `3e222b163589c9e6e1a394cb16af1f71aea2e7f7`, `b420857bac8164c0eea49b5981015e0de046cff3`; devlog `2204d8c6241e9f8584acdcc2f36159beaafd7feb`; status `b4ea380567cfdd6ad4cf383334e50dbaf57bad2f`.
- CI Run #17006 (ID `48107458412`) again failed both Go 1.23 jobs before runner allocation (`runner_id=0`, no runner name, zero steps). Failed-job rerun requested; no code-level test result is available yet.
- Native resource cleanup after a lease callback panic remains adapter-owned; runtime contains the panic and attempts Close, but cannot guarantee OS/COM cleanup if the adapter's own Close implementation panics before releasing resources.
- Next: inspect rerun, then evaluate actual native Automation adapter integration points and add a contract test using the adapter's real reference wrapper rather than only stubs.

- Run #17006 attempt 2 also failed before runner allocation: both Linux and Windows jobs report `runner_id=0`, empty runner name, and zero steps. No Go compilation or tests were executed by this workflow attempt.
- Inspected the existing Windows native IDispatch wrapper. It owns/pins an IDispatch pointer and manages COM AddRef/Release/apartment constraints; it is not itself the caller-storage `DispatchReference` used by the new lease API. The current Windows DISPPARAMS ByRef writeback is callback-based. Do not force the new lease onto the IDispatch lifetime wrapper; next integration work must target the actual caller-storage adapter boundary and preserve COM apartment affinity.


## P10-3 continuation — native DISPPARAMS ByRef write-back uses scoped lease (2026-12-09)

- Replaced the Windows native ByRef write-back callback's direct `writeDispatchReference` call with `writeDispatchReferenceScoped`. Implementations of `DispatchReferenceWriteLeaseProvider` now acquire/release a lease around the actual caller-storage write; legacy references retain fallback behavior.
- Added Windows/amd64 test `TestBuildNativeDISPPARAMSByRefWritebackUsesScopedLease`, checking native cell synchronization, caller-value publication, and exact Begin/Write/Close counts.
- Commits: runtime integration `d32e8d0eb8c37535738f2b38b6bfd311079d8c89`; test `16403d39d018c409144b2e5f9e768a033d4d300e`; devlog `4b57325a6db8b1d42340cce68ec9330426431da6`; status `7ce2942c9ff5b8ec006270fdde3d7e8a9ff76262`.
- CI Run #17012 (ID `48107881300`) failed both Go 1.23 jobs before runner allocation (`runner_id=0`, empty runner name, zero steps). No compilation or test result is available.
- Boundary: this is per-reference serialization, not a multi-argument atomic commit. COM pointer ownership and apartment affinity remain separate. Next: inspect concrete Windows caller-storage reference implementations and determine which can truthfully implement the lease contract.


## P10-3 continuation — concrete DispatchReference adapter contract (2026-12-09)

- Added `docs/DISPATCH_REFERENCE_WRITE_LEASE_ADAPTER_CONTRACT.md` to define when a production caller-storage reference may implement the optional scoped write lease.
- Confirmed the Windows native IDispatch wrapper is a COM pointer owner, not itself the caller-storage ByRef reference. Lease scope belongs around the DISPPARAMS caller-storage write callback; COM apartment affinity and pointer ownership remain separate requirements.
- The existing Windows lease integration test uses a purpose-built callback fixture. It proves the native callback routes through the scoped helper, but does not establish that a production caller-storage adapter can safely implement a lock/pin lease.
- No production reference type is claimed to implement the lease in this batch. Legacy references retain lifecycle-check plus Write behavior.
- Next: inventory concrete `DispatchReference` implementations and trace their storage ownership/rebinding rules. Add the provider only to types that can guarantee same-target atomic acquisition/write/Close and apartment-safe execution; otherwise retain the legacy contract.


## P10-3 continuation — close optimistic revision check-to-lease race (2026-12-09)

- Runtime WriteBack now passes the binding's captured revision into the scoped write helper.
- For references implementing both `DispatchReferenceVersion` and `DispatchReferenceWriteLeaseProvider`, the acquired lease must also implement `DispatchReferenceWriteLeaseVersion`. The runtime re-reads the revision while the lease is held and rejects a mismatch before entering Write.
- A missing locked-revision capability is a hard pre-publication error for versioned lease adapters; the lease is still closed. This avoids silently relying on the unlocked preflight.
- Added a regression test that simulates a concurrent caller mutation between preflight and lease acquisition; it verifies the concurrent value survives, no stale write occurs, and the lease is closed exactly once.
- Changes: runtime `d8d9fdafffb180d2ac4c9e9606b48856c80b6343`; regression test `bda35a89db45377c244f3167d62895f7bdd3241e`; fixture refinement `94a403aecf339ddfbbe111d2e496ccdc69c5f328`.
- GitHub Actions returned no push workflow run for the latest commit. Compilation and test results remain unverified in CI.
- Next: add a negative conformance test for a versioned lease adapter that omits the locked-revision capability, then inventory concrete production references. Keep legacy non-lease references on the documented optimistic fallback.


- Follow-up regression: a versioned reference whose lease omits `DispatchReferenceWriteLeaseVersion` is rejected before Write, and the lease is closed exactly once (`c17ad58fb412c13605e0176e900d7a5334cdc034`).
- Status/plan addenda: `1796e42a94de82364c9e6f8c42303542e73d3b67`, `6eb02ed9b60b6c4dba54f730be2e1882be09ed70`.


## P10-3 continuation — snapshot-only revision capability (2026-12-09)

- Corrected revision preflight to support `DispatchReferenceSnapshot` without requiring a duplicate `DispatchReferenceVersion` implementation.
- Locked revision verification is now required whenever Bind captured a revision, regardless of whether it came from the snapshot or standalone version capability.
- Added `TestAutomationDispatchReferenceSetSupportsSnapshotOnlyRevisionLease`, proving a snapshot-only reference can complete a lease-verified write-back.
- Commits: runtime correction `ae0c89962be48d235793ca16867b473dc8aa03cb`, compile cleanup `3027b180068cef399b8af2af5f4885455e177da1`, test `afd73f4ba796eeca5743a0eee2fd272b0a6f7088`.
- Latest commit has no associated push workflow run; compile/test status remains unverified.
- This remains generic reference-adapter behavior; no production COM caller-storage adapter has been identified or claimed.


- Added the snapshot-only stale-revision race test: the fixture mutates caller storage after Bind and during lease acquisition; WriteBack rejects the stale revision, preserves the concurrent value, performs no stale Write, and closes the lease (`f5f03f5475f6fbb05614d5334394506ac1e25067`, fixture completion `e243a9f6034a5e5d4fad3d702c95a26a9ff94737`).


## P10-4 — interpreter variable storage bridge (2026-12-09)

- Added `internal/interpreter/dispatch_reference.go`: `Environment.DispatchReference(name)` returns a runtime DispatchReference backed by the actual variable cell.
- Reads use `currentValue`; writes use `assignValue` with Let/Set selected from the incoming Variant kind. Existing type conversion, constants, object checks, UDT identity, and proxy l-value write-through are retained.
- Identity is delegated to `variable.storageIdentity()`, so alias wrappers remain grouped.
- Lifecycle validation follows the declaring Environment rather than the lookup frame; parent-owned variables remain valid after child Environment closure.
- Tests: `internal/interpreter/dispatch_reference_test.go` covers read/write, alias identity, and parent scope lifetime.
- Commits: implementation `57ef121ce51c9c859ecfa143a2d0eab61dbad9ef`; tests `78b62af4e2cb0da0a27e441a9d04e57da961aab4`.
- Explicit limitation: Environment is not concurrency-safe; this adapter intentionally does not advertise snapshot/version/lease capabilities. Do not add a superficial mutex only around this adapter because normal interpreter accesses and cleanup would bypass it.
- No push workflow run was returned for the test commit; test status remains unverified.

- Added a further regression proving the dispatch bridge cannot bypass Const protection (`3f9e966702dde65fd43eb81336d80741741bde81`). Latest commit has no Actions run or commit status; no test pass is claimed.


## P10-4 continuation — Environment-backed external dispatch request integration (2026-12-09)

- Added `TestBuildExternalDispatchRequestCarriesEnvironmentVariableReference` in `internal/interpreter/external_dispatch_test.go`.
- The test obtains a typed variable reference from `Environment.DispatchReference`, routes it through `BuildExternalDispatchRequest`, asserts the request retains the exact ByRef reference, writes through the request argument, and verifies the original Environment variable changes.
- Commit: `67ee9b071e833afaa51403cd75cf612313612b89`.
- No push workflow run or commit status was returned; test execution is unverified.
- Scope remains request-construction integration; native COM invocation and caller-storage write-back are not yet proven.


## P10-5 continuation — Environment-backed Automation ByRef write-back (2026-12-09)

- Added `TestEnvironmentDispatchReferenceCompletesAutomationByRefWriteBack`: a real Environment variable reference passes through external request construction, runtime Automation reference binding, staged temporary-cell mutation, and WriteBack into the original typed variable.
- Added `TestEnvironmentDispatchReferenceRejectsAutomationWriteBackAfterScopeClose`: closing the declaring Environment after bind but before write-back is rejected by lifecycle preflight; no stale-scope write is attempted.
- Commit: `44b3270e8e86dcff19ddf85628027cd2ba9f222c`.
- No GitHub Actions workflow run was returned for this commit; tests remain unverified.
- This simulates the server's temporary ByRef mutation; it does not itself invoke a native Windows IDispatch server.


- Follow-up commit `b9ed8e3e442fc3655e056e5204e57893ffe652aa` adds `TestEnvironmentDispatchReferencePreservesDuplicateByRefAliasesThroughWriteBack`: two case-insensitive references to the same Environment cell occupy separate ByRef slots, are deduplicated to one Automation binding, and write back to the original variable.


- CI follow-up for `b9ed8e3e442fc3655e056e5204e57893ffe652aa`: run `48110981168` failed in both Windows native Automation and general Go test jobs. Job-log downloads returned `BlobNotFound`; failure cause is unknown and must not be attributed to the new tests without logs.


## P10-6 continuation — ByRef destination writability preflight (2026-12-09)

- Added optional `runtime.DispatchReferenceWriteValidator` and runtime preflight across every unique Automation ByRef binding before the first caller-storage write.
- `environmentDispatchReference` implements the capability and rejects VBA Const cells without attempting mutation.
- Added `TestEnvironmentDispatchReferenceAutomationWriteBackPreflightsConstBeforeAnyMutation`, verifying a preceding mutable cell remains unchanged and no compensation is needed when a later destination is Const.
- Runtime commit: `b7fd166e83edc97fb79b3d20235822d7f13f6bb6`.
- Interpreter adapter commit: `28a5c35c580bbbca152047410ea974f353dd45cc`.
- Integration test commit: `b83c425cb3fda66460f6e893e8db20dde7eafdef`.
- CI run `48110981168` showed both jobs fail in ~2 seconds with no steps and runner ID 0; logs were unavailable. Failed jobs were re-run. Do not treat the initial failure as a code regression without the retry result.

- Follow-up runtime test commit `60df0cb6b78038c1bb31befe109b2bab98576628` covers optional validator rejection before any writes and panic containment. The optional capability preserves legacy adapters.

- Added `TestEnvironmentDispatchReferenceAutomationWriteBackCompensatesTypedAssignmentFailure` in commit `9056d1a8338197921d0fb99634b93ed227bbc0f1`: two real Long cells receive Variant ByRef outputs; a later nonnumeric BSTR fails the normal typed assignment path, and reverse compensation restores both original values.

- CI run `48112254169` for the typed-assignment test commit also failed both jobs with no step summaries; no logs were retrievable. The runtime file formatting cleanup is commit `990648327a3394ab1a03ff1ec781951125a2d0b5`; no workflow run was returned for that commit when checked.


## P10-6 follow-up — value-aware ByRef assignment preflight

- Changed `DispatchReferenceWriteValidator` to accept the staged `Variant` value. Runtime now stages/decodes all Automation results first, validates every destination/value pair, and only then starts caller-storage writes.
- Refactored `variable.assignValue` into deterministic `prepareAssignment` plus the mutation/ownership phase. Environment ByRef validation reuses `prepareAssignment`, avoiding duplicated VBA type conversion rules while not invoking proxy write callbacks or object cleanup.
- Updated the typed ByRef integration test: a nonnumeric BSTR returned for a Long destination is rejected before any caller variable changes; the set remains Bound and no compensation is needed. Generic partial-write compensation remains covered by runtime tests.
- Commits: runtime `2e01502473f7e9e0b320b8a996c2197ff5891a7d`, interpreter refactor `025899f97eb137ddcb1874e5c2cdcecc1d4dd08e`, Environment adapter `f1ab7a38efd9551612877f296c8a8ed585eb1b75`, runtime tests `f585e1dea9aef43ca438105a110960197743c13d`, integration tests `fc4abaf9b88977b5979cc692ad80e2af181d3fd5`.

- Added repair-and-retry coverage: after a nonnumeric BSTR is rejected for typed Long destinations, the test repairs the staged Automation cell and successfully retries the same open binding set. Runtime validator tests now assert the exact staged Variant is supplied to the callback. Commits `098eb640b0091c3ad6669c5d032e558f0893890d` and `4e414812712ed303cf645280d984c54a61fa589f`.

- Added `TestEnvironmentDispatchReferenceWritePreflightDoesNotInvokeProxyWriter` in commit `9041bcf76a705c40369aa7b34af1d87e6500ef56`: deterministic preflight does not invoke `variable.writeValue`; the actual reference write invokes it exactly once.

- CI run `48113325805` for proxy side-effect test commit `9041bcf76a705c40369aa7b34af1d87e6500ef56` again failed both jobs without step summaries or retrievable logs. Test-message cleanup commit `856f0a1fcf6212dcbb9e09da3785cbbd5196681d` had no workflow run returned when checked.

- Added `docs/BYREF_STORAGE_MUTATION_INVENTORY.md` (commit `a37a9ec05344ff74c2a5e8153ac980dea9487f78`) to record verified Environment, proxy-lvalue, array transaction, class-host ByRef, and cleanup mutation surfaces. It explicitly blocks introducing isolated mutexes until shared assignment/teardown/alias/cleanup synchronization and callback lock ordering are designed. README index commit: `fa173bdf38c6776b8fc17b292c0c70d321685a3b`.

- Added host-facing duplicate ByRef alias regression test `TestHostClassInvocationDuplicateByRefArgumentsShareEnvironmentStorage` (commit `fdd8ef9f2a7d1de588d5644cc807facb33587fb6`). It exercises `classInstance.InvokeMemberWithNamedArguments` and the closure-backed `stagedReferenceGroup` with two Long parameters sharing one Environment DispatchReference.
- Refined `docs/BYREF_STORAGE_MUTATION_INVENTORY.md` to record host ByRef parameter-type compatibility checks and direct staged alias-cell mirrors; no synchronization claims are made.

- CI run `48114391952` for host duplicate-ByRef alias regression commit `fdd8ef9f2a7d1de588d5644cc807facb33587fb6` again failed both Windows native Automation and Go test jobs with `steps: null`; logs are unavailable, so test execution remains unverified.

- Changed class Host ByRef writeback failures to preserve the original publication error plus each reverse-compensation error in an `errors.Join` chain. Added `TestHostClassByRefWritebackPreservesCommitAndCompensationErrors` (commit `ea2548dc4a86009245c4ac9c8eea5471e818c6f9`). This improves `errors.Is/As` diagnostics but does not provide a durable retry queue; failed compensation still requires adapter/caller reconciliation.


## P10-3 continuation — multi-target Host ByRef compensation regression (2026-12-09)

- Added `TestHostClassByRefWritebackCompensatesFailingDestinationAndEarlierWrites` for a three-parameter Host class call. It verifies that a failed second publication triggers restoration attempts for the failing destination and the earlier committed destination, while the later destination remains untouched.
- Devlog: `docs/DEVLOG_2026-12-09_HOST_BYREF_MULTI_TARGET_COMPENSATION.md`.
- Commits: test/fix `8c2c6daa5c5cb3e2999ad8e104a5694f251cd873`, `b81990242e5925dca3068ba3cf7df61de39d3ab5`; devlog `c83139a7de5854e0972694c09c5dd9a790445338`.
- Validation is pending. No Go test command was executed in this workflow; do not mark the regression as passing until a usable Go 1.23 runner executes formatting, tests, and vet.
- Next: introduce an explicit Host ByRef writeback outcome/recovery contract so failed compensation can be retained and retried instead of merely reported. Keep legacy adapters compatible and do not claim atomic multi-location publication.


## P10-3 continuation — retryable Host ByRef compensation (2026-12-09)

- Host class ByRef publication now retains failed restores in an instance recovery queue. Added exported `HostByRefWritebackError`, `PendingHostByRefCompensations`, and `RetryHostByRefCompensation`.
- Retry attempts restore the captured original values in reverse-publication order; successful entries are removed and failed entries remain queued. Host callbacks run outside the recovery mutex, and concurrent retry passes are rejected.
- Recovery can be invoked after class-instance disposal because it only uses retained Host references and snapshots.
- Added `TestHostClassByRefFailedCompensationCanBeRetried`, covering typed error inspection, preserved commit/restore causes, retained pending count, successful retry, and final restored values.
- Devlog: `docs/DEVLOG_2026-12-09_RETRYABLE_HOST_BYREF_COMPENSATION.md`.
- Commits: implementation `948d113c610e5c9bd66bfd45d2acd0eeff94e433`, guard fix `44fbda1a19b9883fe00e132e6c4390909320752f`, retry-after-disposal fix `61565a7d7e70a378255e331fed1e89215bc1d9bd`, test `c2a4baa895272c4ec3138ba8bed43d93fcbf60b8`, devlog `5087c5f68bdb5ae30d2d8f6958a41ccb60de7c9f`.
- Validation remains pending actual Go 1.23 runner execution. Do not mark the implementation or regression as passing without test logs.
- Contract limitation: the recovery queue is in-memory and best-effort. It is not durable across process termination and does not make multi-location publication atomic.
- Next: add failure/retry tests for multiple retained destinations and repeated retry failure; then define a host-facing recovery notification/inspection contract without exposing interpreter internals.


## P10-3 continuation — multiple retained compensation retries (2026-12-09)

- Added `TestHostClassByRefMultipleCompensationsRemainRetryableAcrossFailures`: two earlier destinations both fail restoration after a later destination rejects publication; the first retry fails again for both, and a second retry drains the retained queue.
- Assertions verify original commit/restore causes, pending count transitions 2 → 2 → 0, and restoration of every caller location.
- Devlog: `docs/DEVLOG_2026-12-09_MULTIPLE_BYREF_RECOVERY_RETRIES.md`.
- Test commit: `26e4dabeb487adf7a0481271e47780bd78f9bd89`; devlog commit: `7803537402f22239dac916c4ae449ee2494023a0`.
- Validation remains pending a successful Go 1.23 runner execution.


## P10-3 continuation — retry callback panic containment (2026-12-09)

- `RetryHostByRefCompensation` now converts Host `Write` callback panics into `HostByRefCompensationPanicError`, preserving the argument index and panic value. The pending queue remains unchanged on panic and the retry guard is released.
- Added `TestHostClassByRefCompensationRetryContainsCallbackPanic`: callback panic is surfaced as a typed error, pending count remains one, and a subsequent retry succeeds.
- Devlog: `docs/DEVLOG_2026-12-09_BYREF_RETRY_PANIC_CONTAINMENT.md`.
- Implementation commit: `44ac1cbfb7c14a5d1f1ab1246317abbd4cb1a650`; test commit: `9537ba40339cea5eab223fe3134c36c86f449b09`; devlog commit: `f967c983c0cb0484a347fc93f6f72ca4c2d36c0b`.
- Important adapter contract: a panic may occur after a Host has applied a write. The retained restore must be idempotent or reconciled before retry; panic containment does not prove the callback had no side effects.
- Validation remains pending successful Go 1.23 CI execution.


## P10-3 continuation — concurrent recovery queue ordering (2026-12-09)

- Fixed a queue merge ordering bug: when a retry pass runs Host callbacks without the mutex, newer failed-compensation entries can be appended concurrently. If older snapshot entries fail again, they now remain ahead of those newer entries.
- Added `TestHostByRefRetryKeepsOlderFailuresAheadOfConcurrentEntries`, using a blocked callback to deterministically exercise the interleaving.
- Devlog: `docs/DEVLOG_2026-12-09_BYREF_RECOVERY_QUEUE_ORDER.md`.
- Implementation commit: `194d81fbe87b7d0dcd8259e2dff7a16cc8de0c60`; test commit: `13aadcb3f9930cc4928e7d5564b9642e30a9c8af`; devlog commit: `d2c380a6039a969c108eecbeb0118e3974bcc9c9`.
- Validation remains pending a functioning Go 1.23 Actions runner.


## P10-3 continuation — public Host ByRef recovery API (2026-12-09)

- Added optional public capability `govba.HostByRefRecoveryManager` with pending-count and retry methods. GoVBA class objects returned from `Session.NewObject` expose it through their public wrapper.
- Added public aliases for `HostByRefWritebackError` and `HostByRefCompensationPanicError`, plus `ErrHostByRefRecoveryUnsupported` for objects without an interpreter-owned recovery queue.
- Kept the base `HostObject` interface unchanged for compatibility.
- Added `TestPublicClassObjectExposesHostByRefRecoveryManager` and `TestPublicHostObjectReportsUnsupportedByRefRecovery`.
- Devlog: `docs/DEVLOG_2026-12-09_PUBLIC_BYREF_RECOVERY_API.md`.
- API commit: `8cf9051f1d60df39e2d39a2cbf4ba6fe3de05f7c`; tests commit: `077298d5d049e3d7ebd50b2e5b442111c72152e2`; devlog commit: `f40e1d1d23089a881a4d5de97518960563f6a04e`.
- Queue-order fix/test/devlog commits: `194d81fbe87b7d0dcd8259e2dff7a16cc8de0c60`, `13aadcb3f9930cc4928e7d5564b9642e30a9c8af`, `d2c380a6039a969c108eecbeb0118e3974bcc9c9`.
- Validation remains pending actual Go 1.23 execution.


## P10-3 continuation — recovery task IDs and lifecycle snapshots (2026-12-09)

- Each retained Host ByRef restore now receives a monotonically increasing non-zero `uint64` task ID scoped to its class instance lifetime.
- Added lifecycle states `pending`, `retrying`, and `failed`. Status reads and state transitions are synchronized; Host callbacks remain outside the recovery mutex.
- Added internal `HostByRefCompensationTasks()` snapshots and exposed them through the public `HostByRefRecoveryManager` capability. Public package re-exports the task/status types and status constants.
- Regression coverage checks generated non-zero IDs, distinct IDs, live retrying visibility, failed-vs-pending states under concurrent queue append, and public empty snapshots.
- Devlog: `docs/DEVLOG_2026-12-09_BYREF_TASK_ID_AND_STATE.md`.
- Interpreter implementation commit: `acb7ad4eedba70d6c71f3a2e30a638aa3b6aa3fd`; status synchronization fix: `db3f617aae8bf20d7c8922a389583b92cb31d126`; public API commit: `ae4a3ca1c510192707005f3ff9ee2ddbc72ed847`; internal tests: `f9aeafee89a65229c06238586725995a66e0155c`; public tests: `72b4d534e91d7b8125637460e4bb4c5842e46c0c`; devlog: `c21b3e20943ec5debbbc1476eefbea7dbbd9ecf5`.
- IDs are not durable across process restarts. Opaque Host references are not serializable; persistence requires a separate stable Host resource/restore protocol.
- Validation remains pending functioning Go 1.23 CI execution.


## P10-3 continuation — partial retry-pass panic correctness (2026-12-09)

- Fixed retry-pass panic handling for multi-task batches. Successfully completed callbacks are now removed rather than replayed; the callback active at panic remains queued as `failed` due to uncertain side effects; entries not yet invoked remain `pending`.
- Concurrently appended tasks remain after older retained entries. Host callbacks continue to run outside the recovery mutex.
- Added `TestHostByRefRetryPanicPreservesCompletedAndUnattemptedTaskStates`, covering success → panic → not-yet-attempted ordering and callback counts.
- Implementation commit: `5188455cd497690ddeedb086737e29148af57d4f`; regression test: `6b6bb220189296a3cd352e2c7959ab750911fe02`; devlog: `4b7f473c98e4b659200e6705210960bd70393147`.
- Clarified architecture boundary: this ephemeral class-instance queue is distinct from the already implemented durable Host argument transaction operation registry / staged-commit recovery. Never serialize opaque `runtime.ArgumentReference` values or claim these local task IDs survive process restart.
- Validation remains pending a functioning Go 1.23 CI runner.


## P10-3 continuation — ByRef recovery task diagnostics (2026-12-09)

- Extended public `HostByRefCompensationTask` snapshots with `LastError`. Initial compensation failures populate the diagnostic when enqueued; retry failures replace it; callback panics record a diagnostic while preserving the structured panic error returned to the caller.
- Empty LastError means no failed compensation attempt has been observed. It is diagnostic-only, not a durable audit/event code; Host adapters should not return secrets in callback errors.
- Updated real compensation and partial-batch panic tests to assert diagnostics are present for failed tasks.
- Implementation commit: `633efbb4574fc431c21d828132ef4778cf1c92d0`; test commit: `b597fe7a14cc69c3ae13c65b49b2dfdc71ed531e`; devlog: `8b0c04449800377c89bc9fb9e4191e0bfd8413fe`.
- This remains in-memory diagnostic metadata. Durable operation recovery continues to use the separate operation registry/WAL and staged-payload protocol; no opaque runtime reference is serialized.
- Validation pending a functioning Go 1.23 CI runner.


## P10-3 continuation — targeted ByRef compensation retry (2026-12-09)

- Added `RetryHostByRefCompensationTask(id uint64) error` to the optional public `HostByRefRecoveryManager` capability, plus public sentinel `ErrHostByRefCompensationTaskNotFound`.
- Existing batch retry and targeted retry share the same guarded implementation. A targeted pass transitions and invokes only the selected task; other tasks remain untouched and preserve their relative order. Successful selected tasks are removed; failures remain with updated LastError; panic leaves the active task failed while untouched tasks remain unchanged.
- Queue reconciliation now filters the live queue, preserving non-selected entries and concurrent appends instead of rebuilding from the selected snapshot.
- Tests cover targeted isolation, retry of remaining task, completed/unknown ID behavior, no pass activation for unknown IDs, and public unsupported/empty queue behavior.
- Implementation commits: `f123e03e477e3c3aa227bd2f9ffda6b8d39f58f6`, `d9afb49461785dd5c02d1898bcee7961c2d4bf6b`; public API: `296f4f9c3a3f208f95dc6267f4024063df9f4670`; internal tests: `5f3deaae827fc5fd9c20f828ac946cfd086be2ab`, `0458f0a370711020e6dd0301edecc681864e1b82`; public tests: `b030b94e8179a550b4cae96c62dd343be7c88d0e`; devlog: `02c20f16b7018e0bdc539312f774074f8c4e087a`.
- Validation remains pending a functioning Go 1.23 CI runner.


## P10-3 continuation — compensation attempt metadata (2026-12-09)

- Added `Attempts uint64` to `HostByRefCompensationTask` snapshots and the internal retained task.
- Initial compensation failure is counted as attempt 1. Each explicit batch or targeted retry increments the count under the recovery mutex immediately before invoking the Host callback; panic counts as an attempt.
- Targeted retry leaves non-selected task attempt counts unchanged. Task snapshots now expose ID, argument index, status, LastError, and Attempts together.
- This is live task metadata, not a durable audit log: successful tasks leave the queue, and counts are not persisted across process restarts.
- Implementation: `d7ccd72c1f31ad17cbe4b93e0f3655f028ba48ee`; tests: `f2312f104d3e8130647ba8cf672c6094a988cf5c`, `b4be82ae5ac30ac23d81712438a9155703cb069f`; devlog: `eeeb3bdcc1fecc1551c9c05a8f8d702e02ab19df`.
- Validation remains pending a functioning Go 1.23 CI runner.


## P10-3 continuation — ByRef failure classification (2026-12-09)

- Added `HostByRefCompensationFailureKind` to task snapshots, with zero-value `none`, `write_error`, and `panic` classifications.
- Initial rollback callback errors and explicit retry callback errors are classified as `write_error`; a panic during explicit retry is classified as `panic`, indicating an uncertain external outcome that may require reconciliation before retry.
- The public package re-exports the type and constants. Consumers should branch on the typed classification, not parse `LastError`.
- Existing failure classification remains visible while a task is pending/retrying; the latest unsuccessful attempt replaces it. Successful tasks leave the live queue. This is not a durable audit log and does not replace the existing WAL/Operation Registry.
- Implementation: `35ee9cc7e0f92660711bfaec7548c249375c0346`; public API: `d43603962efd7dbf8bad1652ff6b99922c8cdc07`; tests: `b3987e14c0c0849691f1ac6d18072a47f326a38c`; devlog: `5bcf8deba46f4ed8d7c31ee8757811e91be1edf2`.
- Validation remains pending a functioning Go 1.23 CI runner.


## P10-3 continuation — preserve earlier ByRef retry failures when a later callback panics (2026-12-09)

- Fixed retry error aggregation so an ordinary compensation write error observed earlier in a retry pass is not hidden when a later Host callback panics.
- The returned error now preserves both the ordinary error chain and the typed panic error. Task snapshots still distinguish earlier write failure, uncertain panic outcome, and unattempted pending work.
- Regression: TestHostByRefRetryPanicPreservesEarlierWriteErrors.
- Commits: implementation 831cecdae1942ed22d8ed99fa3ffcea7502cc45b; test 6f586d0edfe9ac630f8426d36b0c3571e9823291.
- Go 1.23 CI execution remains unverified until an allocated runner returns actual steps and test logs.


## P10-4 continuation — coordinate Host ByRef recovery with Class disposal (2026-12-09)

- Disposal now checks the Host ByRef recovery queue before running Class_Terminate or releasing fields/static locals. Pending compensation yields ErrClassInstanceByRefRecoveryPending; an active retry or shutdown gate yields ErrClassInstanceByRefRecoveryInProgress.
- A mutex-protected shutdown gate prevents a new retry pass from starting after disposal has claimed the lifecycle transition. The gate is released on every disposal return path, allowing compensation recovery followed by another ReleaseObject attempt.
- Added regressions for pending-task disposal deferral and active-retry rejection.
- Commits: implementation c4ac273a5f75b1a1736fe974c4e1fbd074cb8deb; tests c97b91324884298e5b391267010fc024f1d56042; public API 1aa13f4969e60c7a902d7d7181ddaeb5dbc4bcd2.
- CI remains unverified until Go 1.23 runners return usable step/test logs.


### CI observation — P10-4

- Workflow run 48121889630 for c97b91324884298e5b391267010fc024f1d56042: Linux Test (Go 1.23) and Windows native Automation (Go 1.23) both concluded failure, but both job records had steps=null and logs_url=null. No test result can be inferred; keep validation marked unverified.


## P10-5 continuation — reference lease retry after pending ByRef recovery (2026-12-09)

- Added a regression for the exact lease lifecycle: lease Close decrements to zero, disposal is deferred by pending Host ByRef compensation, the same lease remains retryable, compensation succeeds, and a second Close completes disposal without decrementing again.
- Deliberately did not introduce a task-owned lease. Existing lease state already carries the retry handle; a second lease per task would duplicate ownership without demonstrated benefit.
- Test commit: `63af33979d9e4281f66cc2810713cb5e48b6711b`.
- Awaiting Go 1.23 Actions logs; do not mark verified without actual test output.


### CI observation — P10-5 reference lease regression

- Workflow run `48122446846` for test commit `63af33979d9e4281f66cc2810713cb5e48b6711b` completed with both Go 1.23 jobs marked failed.
- Both job records again returned `steps=null` and `logs_url=null`; there is no compiler or test output. Keep this regression unverified rather than attributing the result to source code.


## P10-6 continuation — ByRef identity and retained reference lifetime (2026-12-09)

- `ArgumentReferenceIdentity` is valid only for alias detection during one invocation; never use it as a long-lived lookup key for a recovery task.
- Recovery retains the exact `ArgumentReference` object that failed rollback. The adapter contract now requires that object to remain usable and bound to the same logical storage until compensation resolves. Immutable-target wrappers are recommended; current interfaces do not provide an automatic long-lived storage pin.
- Added regression `TestHostByRefRecoveryUsesRetainedReferenceNotInvocationIdentity`.
- Commits: test `784b1ba0e5c2fd7c455b58fe7c42fa2e5d1cfe31`; contract `34bcd474fd297204a1dd233c02f5c0f3689069df`.
- Check CI run after the test commit; do not claim validation without logs.


### CI observation — P10-6 retained reference identity regression

- Workflow run `48123128493` for test commit `784b1ba0e5c2fd7c455b58fe7c42fa2e5d1cfe31` completed with both Go 1.23 jobs marked failed.
- Both job records returned `steps=null` and `logs_url=null`. There is no compiler or test output, so this is an infrastructure/runner visibility limitation; the test remains unverified.


## P10-7 continuation — Host ByRef recovery lease (2026-12-09)

- Implemented optional `HostArgumentRecoveryLease` for adapters that need to pin backing storage beyond the invocation. It is distinct from the ordinary invocation-scoped `HostArgumentLease`.
- Recovery lease is acquired only when rollback fails and a retained compensation task is created. Release occurs only after restore succeeds.
- If release fails/panics, the task remains queued with `restoreCompleted=true`; subsequent retry only retries release and does not rewrite the Host value.
- Public adapter wrappers preserve the optional method across scalar/array and transaction adapter compositions. Old adapters need not implement it, but retain the previous obligation to keep pending reference storage valid.
- Regression tests: failed writeback acquires/releases exactly once; release retry does not repeat restore.
- Commits: `2024308`, `f6a598c`, `65396a1`, `26b91b7`, `5f13883`, `a75a6c9`.
- CI must be checked for real Go 1.23 logs; do not mark tests passing based on a completed/failure status without steps.


### CI observation — P10-7 retained recovery lease

- Workflow run `48124081238` for interpreter commit `a75a6c99411f0be3d2794d9aef616b5d38e42018` completed with both Go 1.23 jobs marked failed.
- Both job records returned `steps=null` and `logs_url=null`; no compiler or test output is available. The new recovery-lease behavior remains unverified by CI.


### CI observation — P10-7 recovery lease

- Workflow run `48124081238` reports both Go 1.23 jobs as failed, but the job records have `steps=null` and `logs_url=null`.
- No Go compiler/test output is available; the implementation and regression tests remain unverified by CI. Do not infer a source failure or a pass from this run.


## P10-8 continuation — recovery lease acquisition failure (2026-12-09)

- Important follow-up to P10-7: if initial recovery lease acquisition fails, the retained task now stores the capability itself and must reacquire successfully before a later restore write. No Host restore write is attempted while that optional lease is unavailable.
- Added `acquire_error` failure kind; exported both acquisition/release failure-kind constants publicly.
- Retry panic handling preserves phase-specific state: acquire panic => acquire_error; write panic => panic; release panic => release_error. A release panic leaves `restoreCompleted=true` and therefore cannot cause duplicate restore writes on retry.
- Added acquisition-failure/no-write/reacquisition regression coverage and extended the end-to-end ByRef writeback test.
- Commits: `6d202d2`, `b7115ff`, `9833214`.
- Inspect workflow run `48125377388`; if job steps/logs are absent, record as unverified, not pass/fail diagnosis.


### P10-8 follow-up — release panic regression

- Added `TestHostByRefRecoveryLeaseReleasePanicRetriesWithoutRewriting`: a panicking release callback leaves the task queued as `release_error` with `restoreCompleted=true`; the next retry releases successfully without repeating the restore write.
- Test commit: `38346a5`.
- Workflow lookup for `38346a54d0b1281537ac92d3e012509e2bc1d83c` returned no run at lookup time. The prior workflow run `48125377388` reported both Go 1.23 jobs failed but provided no steps or logs. The new panic regression remains unverified until a usable CI run/log is available.


### P10-8 final review

- Added `TestHostByRefRecoveryLeaseReleasePanicRetriesWithoutRewriting` to verify a panicking release callback remains queued as `release_error`, preserves `restoreCompleted`, and can be retried without another restore write (test commit `38346a5`).
- Corrected phase-aware panic bookkeeping so a panic from the restore `Write` callback remains classified as `panic`, while acquisition and release callback failures retain their dedicated `acquire_error` / `release_error` classifications (interpreter commit `c714426`).
- Workflow lookup for `c714426b9854e5d98651c4a032799fd33d23ed7b` returned no run at lookup time. The previous run `48125377388` had failed conclusions but no steps/logs. This round remains CI-unverified.


## P10-9 continuation — Recovery Queue task observability (2026-12-09)

- Read-only `HostByRefCompensationTask` now exposes `RecoveryLeaseSupported`, `RecoveryLeaseHeld`, and `RestoreCompleted`.
- These fields let a host inspect whether an adapter supports durable recovery pinning, whether a lease is currently held, and whether only lease cleanup remains after a successful restore.
- Retry path synchronizes snapshot-visible field updates under `byRefRecoveryMu`.
- Regression test `TestHostByRefRecoveryTaskSnapshotExposesLeaseCleanupState`; acquisition-failure test also asserts the unsupported-held/completed state precisely.
- Commits `2536b18`, `d3f420a`.
- Workflow lookup returned no run; no local Go test execution available in this session. Verify with CI before treating as green.


### CI observation — P10-9 Recovery Queue observability

- Workflow run `48126255725` for test commit `d3f420ace446340f3d199414eb631519b6b480d2` completed with both Go 1.23 jobs marked failed.
- Job records returned `steps=null` and `logs_url=null`; no compiler/test output is available. This is not enough to attribute the failure to the source changes, and it is not a passing verification.


## P10-10 continuation — Recovery Queue stats and synchronization (2026-12-09)

- New public `HostByRefCompensationQueueStats` reports Total, Pending, Retrying, Failed, RecoveryLeaseSupported, RecoveryLeaseHeld, RestoreCompleted, AcquireErrors, WriteErrors, ReleaseErrors, and Panics.
- `HostByRefRecoveryManager` includes the stats method; public type alias is exported from `govba.go`.
- Stats are an atomic point-in-time view under `byRefRecoveryMu`; no Host callback or retained reference escapes.
- Retry reads `restoreCompleted`, recovery lease, and release callback under the same mutex used by snapshot methods; writes of release callback and restore-completed state are also synchronized. Callbacks remain outside the lock.
- No cancel/drop API: pending restore cancellation can abandon compensation; lease release without restore is unsafe.
- Tests: `TestHostByRefCompensationQueueStats`, plus existing lease retry/snapshot tests.
- Commits: `cb15229`, `bbb38c0`, `093b48c`, `a0f8789`, `848cf15`.
- CI must be checked for test commit `848cf15`; prior CI jobs have repeatedly been reported failed without logs, so do not infer source correctness from status alone.


### CI observation — P10-10

- Workflow run `48126916159` for test commit `848cf15df8990b41f908167b286361f8ed1f8d81` reports both Go 1.23 jobs failed.
- Both job records returned `steps=null` and `logs_url=null`; there is no compiler or test output to diagnose. This is not a passing verification and does not establish a source-level failure.


## P10-11 continuation — Context recovery aggregation (2026-12-09)

- Added `HostByRefContextRecoveryStats` aggregate: registered class instances, instances with pending recovery, and summed queue stats.
- Added `EvaluationContext.HostByRefRecoveryStats()`; read-only, does not retry callbacks or alter ownership. Exported the aggregate type from `govba`.
- Instance registry semantics matter: disposal failures leave the instance registered for subsequent `Close` retry; successful disposal unregisters it. Aggregate reflects this registry.
- EvaluationContext is not safe for concurrent lifecycle operations; callers coordinate stats reads with execution and Close.
- Test `TestEvaluationContextAggregatesHostByRefRecoveryQueues` covers two instances, aggregate counters, and unregister behavior.
- Commits `b2b4aa9`, `4c8b040`, `68c8329`, `36de09b`.
- CI run `48127787016` queued at first lookup; check its final status and logs before treating code as verified.


### CI observation — P10-11

- Workflow run `48127787016` completed with both Go 1.23 jobs marked failed.
- Both job records expose `steps=null` and `logs_url=null`; no compiler or test output is available. This is not a successful verification and does not establish a source-level failure.


## P10-12 — Retain dependent context resources during class recovery

- Fixed `EvaluationContext.Close`: after attempting the reverse-order class-instance disposal pass, if any instance remains registered, teardown now returns immediately before closing project files, clone/Variant/frame/l-value obligations, module environments, Static environments, or project/current environments.
- This is required because a class instance may remain registered when `beginHostByRefRecoveryShutdown` rejects disposal due to pending/in-progress Host ByRef compensation. Closing its dependency graph in the same pass would make a later recovery retry unsafe.
- Added `TestEvaluationContextRetainsDependentEnvironmentsWhileClassRecoveryIsPending`, which verifies a pending instance blocks context closure and preserves project-owned references, then clears the simulated recovery obligation and verifies a later Close disposes the instance and context.
- Commits: implementation `d1a1b76`; test `bafb338`.
- CI run `48128412559`: both Go 1.23 jobs marked failed; job records have `steps=null` and `logs_url=null`. No test/compiler output is available, so verification remains inconclusive.

### Next

P10-13 should examine cleanup callback reentrancy while `EvaluationContext.Close` is sealed: callbacks may enqueue new context obligations or alter the class registry. Add targeted tests to prove that each detached cleanup batch is retried exactly once and newly registered work is neither overwritten nor released out of dependency order. Continue to distinguish lifecycle failures from CI infrastructure failures; do not claim tests passed without logs or local execution.


## P10-13 — Gate class teardown on pre-class Host cleanup

- `EvaluationContext.Close` now stops after draining Host ByRef lease, Host enumerator, and rejected transaction cleanup queues if any callback failed or any of these queues received newly registered work.
- These resources protect external storage/adapter state that Class_Terminate and environment teardown may depend on. Continuing into class disposal after a failed release could invalidate dependencies while the lease remains held.
- Added `TestEvaluationContextDefersClassTerminationUntilHostLeaseCleanupSucceeds`: first lease release fails and the registered class instance remains untouched; the second Close retries the lease before disposing the class and completing context shutdown.
- Commits: guard `debac725`; regression test `77f2ebc`; fixture correction `f4ff716`.
- CI run `48128916382`: both Go 1.23 jobs failed; job records expose `steps=null` and `logs_url=null`, so no source-level diagnosis or passing verification is available.

### Next P10-14

Review the remaining teardown phases for dependency gates. In particular, failed `CloseAllFiles`, failed clone/Variant/frame/l-value cleanup, and failed Static cleanup should not allow dependent parent environments to be released prematurely. Add a dependency matrix and targeted retry tests rather than one blanket early-return rule; preserve independent cleanup where safe.

## CoClass interface member precedence (2026-12-09)

- Added identity-scoped regression coverage for a CoClass exposing a default interface plus an additional implemented interface with a colliding member name. Resolution must select the default interface first, preserving the declared interface order.
- Added an accessor-triplet regression for one canonical interface identity: Property Get, Property Put, and Property PutRef are resolved independently by invocation kind.
- Test file: `internal/interpreter/external_inherited_member_identity_test.go`; commit `083deb2f`.
- Validation remains unverified. The repository's recent Actions runs have not provided usable Go job logs; do not claim compilation or test success.
- Next: test inherited default-member selection through a CoClass default interface and its base interfaces, including ambiguity when two non-default interfaces expose the same default member. Then connect the result to actual default-member dispatch rather than lookup-only assertions.

## P10-14 continuation — Static child cleanup dependency regression (2026-12-09)

- Added `TestEvaluationContextRetainsModuleAncestorsWhileStaticCleanupFails`.
- Injects a one-shot Release failure in a module procedure Static environment and verifies the failed Static environment remains registered, its module/project ancestors remain usable, and parent references are not released during the failed pass.
- A subsequent `Close` retries the exact Static environment, then closes the module and project environments; the test asserts each owned reference is released once.
- Test commits: `215c9891` and fixture cleanup `5dcbacda`.
- Workflow run `48166875493` for `215c9891` reports both Go 1.23 jobs failed but exposes no steps/logs (`steps=null`, `logs_url=null`). This does not establish a source-level failure or a pass. The final fixture cleanup commit has not yet been validated by a usable run.
- Next: extend the dependency matrix to context-level Static scopes and callback reentrancy that registers fresh cleanup work during Static reset; then cover each detached cleanup queue's retry ordering with focused tests.


### P10-14 follow-up — context-level Static dependency

- Added `TestEvaluationContextRetainsProjectParentWhileContextStaticCleanupFails` for standalone procedure Static storage held in `EvaluationContext.staticLocals`.
- Injects a one-shot Release failure and verifies the project environment remains usable and its owned reference is retained until a later `Close` retries the Static child successfully.
- Test commit: `35f0696c3ce582cbfc6c981bb4cb94779fabc095`.
- CI validation is pending; retain the existing rule that a failure conclusion without job steps/logs is inconclusive.


## P10-14 continuation — Static cleanup callback handoff (2026-12-09)

- Added `TestEvaluationContextStaticReleaseDefersNewHostCleanupBeforeNextStaticScope` with a test `ObjectReferenceOwner` whose lease-release callback registers a fresh Host lease cleanup obligation during module Static teardown.
- The regression asserts that the first Static scope is released once, the newly registered Host cleanup is not run in the same detached phase, the later Static scope remains registered and unreleased, and module/project parents remain usable. A second `Close` must drain the newly registered Host obligation before releasing the later Static scope.
- Test commit: `40547cb38844abc5ef7bcaeb056875a458b5b6c7`.
- Workflow run `48167497085` completed with both Go 1.23 jobs marked failed but `steps=null` and `logs_url=null`; no actionable compiler/test output is available. Verification remains inconclusive.
- Next: add equivalent callback-handoff coverage for context-level Static storage and verify deterministic teardown order across multiple module registries. Then audit each cleanup queue for callbacks that enqueue work into an earlier phase after that phase has already drained.


## P10-15 continuation — Cross-phase cleanup handoff (2026-12-09)

- Added `TestEvaluationContextVariantCleanupRequeuesEarlierHostPhase`: a Variant-owned object Release callback registers a Host lease cleanup after the initial Host phase has already drained. The test asserts the context/project environment remain open, the new Host obligation remains queued, and the next Close retries Host cleanup before final environment teardown.
- Added `TestEvaluationContextContextStaticReleaseDefersNewHostCleanup`: a context-level procedure Static release callback registers a new Host obligation. The test verifies the Static child is removed only after successful release, the project environment remains open while Host cleanup is pending, and the next Close drains Host work before closing the root.
- Commits: Variant cross-phase test `e4948fc552b29884ff267c4bd2276112bc0ce4c9`; context Static handoff test `b00b62d5d2e34740a262925283a574db0a184d3d`.
- Workflow run `48167884738` for the first test commit reports both Go 1.23 jobs failed with `steps=null` and `logs_url=null`; no actionable test output is available. The second commit has no workflow run returned yet. Verification remains inconclusive.
- Next: extend cross-phase registration tests to Enumerator/Transaction/Clone/Frame/LValue queues and check whether each phase stops at the earliest dependency boundary, rather than only checking whether any queue is non-empty at the final phase gate.


## P10-15 continuation — Enumerator/Transaction reentrancy (2026-12-09)

- Added table-driven `TestEvaluationContextEnumeratorAndTransactionCleanupRequeueHostPhase` for both the Host For Each enumerator cleanup queue and rejected Host argument transaction cleanup queue.
- Each callback registers a new Host Lease cleanup after the initial Host phase has already drained. The regression verifies the callback runs exactly once, the new Host obligation remains queued, the project environment/context stay open, and a subsequent Close drains Host cleanup before final environment teardown.
- Test commit: `0a003b46145b90fa051d6624cd5a9dd09005357d`.
- No workflow run was returned for this commit at the time of recording; verification remains pending.
- Next: cover Clone cleanup reentrancy (including callbacks registering Host/Enumerator/Transaction work), then Frame and persistent LValue queues. After the matrix is complete, consolidate phase gates only if the tests establish a stable dependency rule.

 
## P10-15 continuation — Class_Terminate cross-phase handoff (2026-12-09)

- Identified a missing phase boundary: `Class_Terminate` is user code and can enqueue Host/Enumerator/Transaction cleanup after those initial queues have drained. Without an immediate gate, `Close` could continue into file, Clone, and Variant teardown before noticing the new earlier-phase obligation.
- Added an early-cleanup queue gate immediately after the class-disposal pass and after confirming no class instances remain. If Terminate registered Host Lease, Enumerator, or Transaction work, `Close` now returns `ErrHostCleanupPending` before closing files or later cleanup phases.
- Added `TestEvaluationContextClassTerminateDefersLaterCleanupAfterRequeuingHostWork`: a Class_Terminate builtin registers Host cleanup while a Variant cleanup is pending. The first Close must dispose the class but leave Variant cleanup untouched; the second Close drains Host work before Variant release.
- Implementation commit: `cd19855ab7acd10396d3aacf660bd60090a05101`; regression commit: `0c93efd13fd65600116f4486d17b34732109f805`.
- No workflow run was returned for the regression commit; execution remains unverified.
- Next: cover Clone cleanup callbacks that register Host/Enumerator/Transaction work, then Frame and persistent LValue callbacks. Continue to distinguish proven phase dependencies from merely non-empty queues.

 
## P10-15 continuation — Clone rollback callback handoff (2026-12-09)

- Added `TestEvaluationContextCloneRollbackDefersNewHostCleanup` using the real runtime failure path rather than injecting a private queue item: the first object AddRef succeeds, a later AddRef fails, and rollback Release of the acquired lease fails once.
- The failed `CloneOwnedObjectReferences` rollback returns `*runtime.PendingObjectReferenceCleanup`, which is transferred to `EvaluationContext.pendingCloneCleanup`. Its retry callback registers a new Host Lease cleanup obligation.
- The first context Close must retain both the pending Clone rollback and newly registered Host work, leaving the project environment open. The next Close must run Host cleanup before retrying the Clone release; the test asserts the Release callback runs exactly twice (initial failure + one successful retry).
- Test commit: `048b8c68abb2157ae459e6943ccb772dddf406ed`.
- No GitHub Actions workflow run was returned for this commit; test execution remains unverified.
- Next: extend Clone handoff coverage to Enumerator/Transaction registrations, then cover Frame and persistent LValue callbacks that enqueue earlier-phase work. Revisit the repeated phase gates only after the matrix is complete.


## P10-15 continuation — Clone, Frame, and persistent LValue handoff (2026-12-09)

- Added `TestEvaluationContextCloneCleanupRequeuesEnumeratorAndTransaction`: exercise the real partial-clone rollback handle, then have its Release callback enqueue either Enumerator or Transaction cleanup. The first Close must stop after Clone and preserve the context; the next Close drains the newly registered earlier-phase work.
- Added `TestEvaluationContextFrameAndLValueCleanupRequeueHostPhase`: both a retained procedure-frame Environment and a persistent LValue Variant own a Host object whose Release callback registers a Host Lease cleanup. The first Close must retain the Project parent; the next Close retries Host before completing teardown.
- Test commits: Frame/LValue `6443a9352f62cea027e2d6fa06a7785215cad474`; Clone→Enumerator/Transaction `7db4a699507ca340c4092c6585a4ec059b297a31`.
- No GitHub Actions workflow run was returned for the latest test commit. Tests remain unverified until CI or a local Go 1.23 run provides actionable results.
- P10-15 callback-handoff matrix now has direct coverage for Host, Enumerator, Transaction, Class_Terminate, Clone, Variant, Frame, persistent LValue, and Static callbacks. Next: audit retry ordering and error classification across all phase gates; determine whether one helper for earlier-phase obligations improves correctness without obscuring phase dependencies.


## P10-15 teardown phase dependency audit (2026-12-09)

- Centralized cleanup dependency predicates in EvaluationContext: external Host/Enumerator/Transaction work; then Clone; then Variant; then Frame; then persistent LValue.
- Replaced repeated queue-length expressions at the Clone/Variant/Frame/LValue phase boundaries with named predicates. The predicates describe earlier obligations, not whether the current phase's own queue is populated.
- Made the predicates nil-safe and added TestEvaluationContextCleanupPhasePredicatesFollowDependencyOrder to verify the full phase truth table, including nil contexts.
- Commits: refactor 5a5b89fa, nil-safety 1d8e5682, predicate regression 8a21685b.
- No workflow run was returned for the predicate test commit; Go test execution remains unverified.
- Follow-up audit: inspect whether file closure and Environment.Close can register context cleanup work, and whether errors returned by Class_Terminate / CloseAllFiles should gate subsequent phases even when their registries are empty.

## P10-3 follow-up — targeted Module Static reset across registry aliases (2026-12-09)

- Added `TestResetModuleStaticLocalsRetainsAndRemovesCrossModuleAliasesAcrossRetry`.
- The test aliases one Static Environment from the target module, a second module, and context-level procedure Static storage. The first targeted reset injects a release failure and asserts every alias remains available for retry; the second reset succeeds and asserts all aliases are removed globally.
- Test commit: `c85fa25c`.
- CI status for this test commit is pending. The preceding workflow retry for run #17901 again failed without downloadable job logs; do not infer a code failure or claim test success.
- Next: continue the shared-storage protocol work only after the direct-mutation and cleanup ownership inventory is complete; prioritize alias identity, assignment/cleanup coordination, and reentrant callback lock ordering.

## P10-4 continuation — staged Host ByRef alias revision publication (2026-12-09)

- Centralized closure-backed Host ByRef alias snapshot publication in `variable.publishStagedAliasSnapshot`.
- Initial staging does not advance revisions. During a write, `assignValue` already advances the initiating cell, while sibling alias cells now advance when their snapshots are mirrored.
- Added `TestVariablePublishStagedAliasSnapshotAdvancesOnlyChangedAliasRevision`.
- Commits: helper `d0ae8110`; Host ByRef integration `6ff1d098` and `b9b96c5c`; regression `0d4e1e10`; inventory `a8812aff`.
- CI verification is pending. This does not claim concurrency safety or atomic multi-location publication.
- Next: add an end-to-end duplicate-ByRef class Host regression that observes revision changes through the real invocation path, then finish classifying remaining direct `variable.value` writes before introducing shared synchronization.

- CI follow-up for the staged-alias revision regression: run #17909 initially failed in both jobs with no step summaries; both log downloads returned `BlobNotFound`. Individual job retries were requested; latest observed state was queued. Do not claim validation until actionable successful output is available.

## P10-4 continuation — shared storage coordination audit (2026-12-09)

- Audited `Environment.dispatchMu`, `variable.sharedDispatchRevision`, and class Host `stagedReferenceGroup`; documented their distinct guarantees and non-equivalences in `BYREF_STORAGE_MUTATION_INVENTORY.md`.
- Important: do not turn `dispatchMu` into a global assignment lock. Arbitrary proxy/Host/COM cleanup callbacks can re-enter the interpreter; holding a broad lock across them risks deadlock.
- Added status note `DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_SHARED_STORAGE_BOUNDARIES.md`.
- This pass is an architecture/documentation checkpoint, not a concurrency implementation. Next: define a typed storage identity descriptor and validate comparable adapter identities before changing alias grouping; then design callback-free reservation tokens.

## P10-4.1 — typed Host ByRef storage identity (2026-12-09)

- Replaced the `identity:<text>` / `argument:<index>` string-key convention in class Host invocation with comparable `hostArgumentStorageIdentity` descriptors.
- One identity descriptor is captured per caller-owned ByRef parameter and reused by alias declaration preflight, reference snapshot deduplication, and staged group lookup.
- Added focused tests for adapter-vs-position namespace separation, equal adapter identity grouping, distinct identity separation, and independent legacy references.
- This is an invocation-local identity improvement only. It does not introduce shared cross-invocation locks or concurrent mutation guarantees.
- Next: inspect and type the runtime-wide identity surfaces for Environment-owned cells, Host proxy paths, and UDT/array nested paths without breaking existing public adapter contracts.

## P10-4.2 — nested proxy identity validation (2026-12-09)

- Fixed a subtle panic risk in `attachProxyRevision`: the outer `variableStoragePath` struct can be type-comparable while its `parent any` dynamically contains a slice/map, making it unsafe as a `map[any]` key.
- Added recursive comparability validation for interface values nested in structs/arrays; unsafe identities retain a private revision counter.
- Added tests for slice-backed parent, deeply nested map-backed parent, and valid pointer-backed nested identity.
- Added `DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_NESTED_STORAGE_IDENTITY.md` and updated the mutation inventory.
- Next: audit identity constructors and their equivalence contracts across UDT fields, array elements, default-member cells, and external Host members.

## P10-4.2 follow-up — registry boundary guard (2026-12-09)

- Added the recursive identity comparability check directly inside `sharedProxyRevision`, not only at `attachProxyRevision`. This protects direct callers such as Host member cell construction from inserting an unsafe interface-containing path into `map[any]`.
- Added direct-call regression tests for slice-backed and deeply map-backed identities, including assertions that the registry remains empty.
- Updated the ByRef storage mutation inventory. Next: continue auditing direct shared-revision callers and identity construction/equivalence across arrays, UDT fields, and Host members.

## P10-4.3 — Host receiver identity lifetime (2026-12-09)

- Replaced the numeric-pointer-only payload in `externalPointerObjectIdentityKey` with the actual `runtime.Object` pointer. The context-scoped revision map now keeps pointer-backed Host receivers alive for as long as their identity key is retained, preventing address-reuse/ABA collisions with a later unrelated object.
- Added `TestExternalPropertyReferenceIdentityRetainsHostPointer`: verifies the key retains the receiver, reconstructed member locations on the same receiver compare equal, and distinct receivers remain distinct.
- Value-backed/non-comparable receivers still require `HostObjectIdentity`; this change does not weaken that explicit adapter contract.
- Next: inspect the identity representation of array indices and UDT-valued external property arguments, especially clone-independent equality and unsupported object-valued index fallback.

## P10-4.4 — External property index value identity coverage (2026-12-09)

- Added tests for clone-stable array and UDT argument identities used by indexed external property references.
- Verified array lower bounds remain part of identity and same-named UDT declarations from different project identities remain distinct.
- Verified object values nested directly or recursively in UDT/array values cause identity inference to fail closed. Do not infer object identity from formatting or wrapper addresses; consider a dedicated argument-value identity contract only if a concrete aliasing use case requires it.
- The test commit is `fb41d8957c47db669cd36ccc219b8447ac16506f`. CI must be checked before treating this batch as validated.

## P10-4.5 — Interface-view receiver canonicalization (2026-12-09)

- Fixed external property reference identity to unwrap nested `externalInterfaceView` projections before deriving receiver identity. Distinct interface views and the concrete Host reference now share the same receiver key for the same member/index argument tuple.
- Added `TestExternalPropertyReferenceIdentityCanonicalizesInterfaceViews` covering concrete, IAlpha, IBeta, and nested interface views.
- Cyclic/disposed wrapper chains fail closed rather than creating guessed shared identity.
- Implementation: `42948630f5628aad4deb712ea05a8dd79fadfc97`; test: `3243809823571e13bdcc561d344d464408cfedd2`.

## P10-4.6 — Host adapter identity type scoping (2026-12-09)

- Strengthened `externalObjectIdentityKey`: adapter-supplied identity strings are now scoped by concrete Go receiver type. This avoids accidental aliasing when independent adapters reuse a short/local key such as `default` or `1`.
- Added `TestExternalPropertyReferenceIdentityScopesAdapterKeyByConcreteType`: same concrete type + same key groups; different concrete types + same key remain independent.
- Implementation: `2d2276950dbff32dc7c38375aec999a2bb686e34`; regression test: `cc388fb5ac83192be02b61731934376ff1629a43`.


## P10 — Procedure-frame cleanup token identity across retries (2026-12-09)

- Added `internal/interpreter/procedure_frame_cleanup_token_identity_test.go`.
- The regression captures the Environment cleanup token at the point a failed procedure activation is handed to `EvaluationContext`.
- First `Close()` injects a transient object Release failure. The test requires the same token pointer and monotonic ID to survive the handoff from `context:procedure-frame` to `context:environment-retry`, and verifies the detached diagnostic snapshot reports that same ID under the retry owner.
- The second `Close()` must finish the original frame cleanup, clear the Environment's token reference, drain the registry, and close the context.
- Commit: `d588164eb4d49b81203ea909f2fde9dcac1fa563`.
- This is regression coverage only; no runtime behavior changed. Local Go execution is unavailable in this session. CI has recently returned failed jobs without usable step summaries, so this test remains unverified until a runner provides actionable output.
- Next: extend the queue-to-token audit to remaining cleanup owners and verify that each retry queue preserves the same token identity across detached-batch reentrancy, not only Environment-backed frame cleanup.


## P10 — Temporary Variant and persistent LValue token identity (2026-12-09)

- Added `internal/interpreter/tracked_variant_cleanup_token_identity_test.go`.
- Covers both `cleanupOwnerVariant` and `cleanupOwnerLValue` using a Host object whose first Release fails and second succeeds.
- Requires the queue entry to retain the same token pointer, ID, and owner after the failed Close; the next Close must complete the release, drain the matching owner count, and close the context.
- Commit: `7204343c93179f47d88d4c3f1ee36747f61e33b1`.
- Regression tests only; no runtime behavior changed. CI and local Go execution remain to be verified.
- Next: inspect detached-batch retry paths for these two queues and add reentrant handoff cases that prove the old token remains attached to the failed entry while newly registered work gets a distinct token and deterministic retry order.


## P10 — Reentrant Clone Rollback handoff (2026-12-09)

- Added `internal/interpreter/context_clone_rollback_reentrant_token_test.go`.
- Exercises the real runtime `CloneOwnedObjectReferences` partial-AddRef rollback path and hands its `PendingObjectReferenceCleanup` into EvaluationContext.
- During the detached clone-cleanup drain, the lease callback re-transfers the exact same retry handle and returns a transient failure. The test requires deduplication to keep one queue entry and preserve the original Token pointer, ID, and owner.
- A later Close must retry the same handle, complete the token exactly once, empty the queue, and close the context.
- Commit: `4c64862e6593592249e6743bd6ced84f81c4b7ac`.
- This is integration regression coverage; no runtime behavior changed. CI result is pending verification.
- Next: cover cross-queue ordering where Clone Rollback remains pending while Variant and Procedure Frame cleanup are registered, proving dependent phases cannot run ahead of rollback recovery.


## P10 — Cross-queue Clone Rollback dependency barrier (2026-12-09)

- Added `internal/interpreter/context_cleanup_cross_queue_dependency_test.go`.
- Stages three simultaneous obligations: a real Runtime partial-AddRef Clone Rollback retry handle, a tracked temporary Variant, and a retained Procedure Frame.
- Injects a transient failure into Clone Rollback on the first context Close. The regression requires Variant and Procedure Frame cleanup callbacks not to run at all in that pass, while all three queues and their dependency tokens remain retained.
- The next Close must recover Clone Rollback first, then drain Variant and Procedure Frame in the established phase order, complete all tokens, and close the context.
- Test commit: `ab62287b4e484e6ae039e8c2fbce9383f12bd03f`; fixture correction: `50f30bc4746908661bcad1bb566edad569dacf10`.
- No runtime behavior changed; this locks in the existing cleanup-phase barrier as an integration regression.
- CI/local execution still needs verification. Prior Actions runs have reported failed jobs without step details, so do not infer a passing test from commit creation.
- Next: add mixed reentrant registration during successful Clone Rollback recovery, ensuring fresh Variant/Frame work is not lost when the current pass drains detached batches.


## P10 — Fresh cleanup registration during Clone Rollback recovery (2026-12-09)

- Added `internal/interpreter/context_cleanup_reentrant_registration_test.go`.
- The initial Runtime partial-AddRef rollback intentionally fails once, leaving a real `PendingObjectReferenceCleanup` for context teardown.
- On the retry performed by `EvaluationContext.Close`, the rollback lease callback registers a fresh tracked Variant cleanup and a fresh Procedure Frame cleanup.
- The test requires both registrations to survive the active detached Clone batch and be drained in their later dependency phases during the same Close pass, with the frame token cleared and the registry empty at completion.
- Test commit: `085e34d0f0504a2028327609bfa25f2811e436c5`; retry-timing correction: `3b25297baea475f53dd870116317c53d40042ead`.
- No runtime behavior changed; this is coverage for the existing detached-batch and phase-order guarantees. CI result must be checked; local Go execution is not available in this session.
- Next: reverse the direction of reentrant registration (Variant callback adds a new Procedure Frame; frame callback adds a persistent LValue) and verify phase-local snapshots neither skip nor double-drain newly registered work.


## P11 — Cross-phase reentrant cleanup registration (2026-12-09)

- Extended `internal/interpreter/context_cleanup_reentrant_registration_test.go` with `TestVariantAndFrameCallbacksRegisterLaterCleanupPhases`.
- The Variant cleanup callback registers a fresh Procedure Frame; the frame's owned-object Close callback registers a persistent LValue cleanup.
- The regression asserts the existing phase snapshots drain the chain in order (Variant → Procedure Frame → Persistent LValue), exactly once each, and finish with no pending dependency tokens.
- Test commit: `9f73568df350464a4b1bb817a072efef00ef6745`.
- No runtime behavior changed. Local Go tests remain unavailable in this session; check CI before treating the regression as passing.
- Next: cover same-phase reentrant registration (a Variant callback registers another Variant after the Variant batch has detached). The expected behavior should be explicit: the newly registered same-phase item must remain queued and force a retryable Close result rather than being silently dropped or incorrectly marked closed.


- Follow-up in `context_cleanup_reentrant_registration_test.go`: `TestVariantCallbackSamePhaseRegistrationIsRetainedForNextClose` verifies that a Variant callback registering another Variant after the current Variant batch has detached does not cause same-pass reentrancy. The outer obligation completes; the nested obligation remains queued with its token, the first Close remains retryable, and the second Close drains it exactly once.
- Follow-up test commit: `aafa3eb762d5852cc410d28274a307a984f7f83e`.


## P12 — Failed Variant cleanup plus reentrant registration (2026-12-09)

- Added `TestVariantCallbackFailureRetainsOldAndNewCleanupObligations` to `internal/interpreter/context_cleanup_reentrant_registration_test.go`.
- The outer Variant callback registers a second Variant and then returns an injected transient error. The test requires both the original failed entry and the newly registered entry to remain queued with two distinct pending dependency tokens.
- A subsequent Close retries the original obligation and drains the new one exactly once; the context may not become closed while either obligation remains.
- Test commit: `3160edd04f0183e2bb4da39b42071de1f73c1085`.
- No runtime code changed. Local Go execution remains unavailable; CI output must be inspected before claiming this regression passes.
- Next: test panic recovery on the same callback path, then audit whether token registration failures are surfaced or silently downgraded to queue-only ownership for each cleanup owner.


## P13 — Panic after reentrant cleanup registration (2026-12-09)

- Added `TestVariantCallbackPanicRetainsFailedAndReentrantCleanupObligations` to `internal/interpreter/context_cleanup_reentrant_registration_test.go`.
- The outer Variant callback first registers a nested Variant cleanup and then panics. The test requires the panic to be converted into a cleanup error while preserving both queue entries and both dependency tokens.
- A subsequent Close must retry the original Variant, drain the nested Variant, and only then mark the context closed.
- Test commit: `86ce02a75eea947d51bca8ee0ea6a06ecbe0e9c8`.
- No runtime code changed. Local Go execution is unavailable in this session; CI verification is required.
- Token registration audit: tracking helpers currently retain queue ownership if registry registration fails, but several helper APIs do not expose that registration error to callers. This is a queue-ownership fallback, not proof that diagnostic dependency tracking remains complete. Next: add an explicit registry-exhaustion regression at the helper boundary and decide how to expose degraded-tracking diagnostics without making resource ownership dependent on diagnostic token allocation.


- Follow-up token-allocation boundary test: `TestVariantQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted` forces the registry into sticky ID exhaustion, confirms `trackVariantCleanup` retains a queue-owned entry without a token, verifies that the untracked queue entry still blocks the dependent Procedure Frame phase, and confirms Close releases it safely. Test commit: `e9ebef4ed5d79b9789748b7bd68d59659d8e84ea`.
- This confirms the queue fallback for the Variant owner specifically; it does not yet establish equivalent behavior for every cleanup owner or provide a public degraded-tracking diagnostic.


## P14 — Token exhaustion across cleanup queues (2026-12-09)

- Added `TestCleanupQueuesRetainOwnershipWhenDependencyTokenRegistrationIsExhausted` to `internal/interpreter/context_cleanup_reentrant_registration_test.go`.
- Exercises Host Lease, Enumerator, rejected Host Transaction, persistent LValue, and Procedure Frame cleanup with a registry whose monotonic token ID space is already exhausted.
- Verifies queue-owned obligations remain visible to lifecycle pending checks and can be drained by Close without allocating dependency tokens. Procedure Frame registration reports the token exhaustion error while retaining the frame queue entry.
- Test commit: `35beac72a3f5153ec493c8d8435c29c30c2a950f`.
- CI run `48266581796` failed in both Go 1.23 and Windows native Automation jobs. GitHub's jobs endpoint returned no step metadata/log URLs, and downloading the job log returned BlobNotFound, so the failure cause is not available. Do not interpret this as a passing test or a confirmed code defect.
- Remaining gap: Clone Rollback's queue-only fallback is already exercised in other lifecycle tests, but needs a dedicated token-exhaustion assertion that verifies the pending rollback handle itself is drained.


- Closed the remaining Clone Rollback gap with `TestCloneRollbackQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted` in `internal/interpreter/context_cleanup_cross_queue_dependency_test.go`. It creates a real partial clone rollback handle under an exhausted registry, confirms the queue-only entry blocks Variant teardown, injects one rollback retry failure, and confirms a later Close drains the same handle. Commit: `ea2ecbe0615a8dfaab483915e4a90ca273822fe5`.


- Validation follow-up: fixed the missing `fmt` import required by the multi-queue exhaustion test. Import-fix commit: `ebeaf23635fa2941181a753faf9a069c9fac0c54`.
- The dedicated Clone Rollback exhaustion test was added in `ea2ecbe0615a8dfaab483915e4a90ca273822fe5`; it exercises a real pending rollback handle and retry failure while token registration is unavailable.


## P15 — Complete pending-token visibility (2026-12-09)

- Runtime fix in `internal/interpreter/context_lifecycle.go`: `hasPendingCleanupObligations` previously checked only Variant and Clone Rollback token owners, while other owner classes were represented only by queue lengths. It now checks the registry's complete detached `PendingOwners()` snapshot after the queue fast-path. Any outstanding token is therefore treated as a live cleanup obligation, including Environment, retry, frame, lease, enumerator, transaction, and LValue owners.
- Added `TestEvaluationContextPendingCleanupDetectsEveryRegistryOwner` in `internal/interpreter/cleanup_dependency_test.go`. It creates token-only obligations for every current owner constant, verifies they block the pending predicate without a queue entry, then completes each token and verifies the predicate clears.
- Runtime commit: `1a55a7cf0fcb4dca6ba1929fc64b091c67f04f6d`.
- Test commit: `51d3a159c9f9bf0edc4b268231a335ba79c6bace`.
- This is a correctness change rather than test-only expansion: the pending predicate now follows the registry ledger and automatically covers newly introduced owner classes.
- Local Go execution is unavailable. CI run status for the test commit is recorded separately after the workflow reports.


- Phase-diagnostic follow-up: `cleanupPhaseBlockers(cleanupPhaseEnvironment)` now explicitly reports a pending `cleanupOwnerEnvironment` token as well as Environment LValue and retry tokens. This covers the exceptional case where a failed Environment close could not transfer its token to the retry owner. Added `TestEnvironmentCleanupPhaseReportsUntransferredEnvironmentToken`. Runtime commit: `740dc896a0f7b6f83b708bcc03e400640427494c`; test commit: `b0637c3049f9e0fbd5cbe70103a05e33364ae173`.
- CI diagnosis: run `48267137580` reports both jobs as failed with `runner_id=0`, empty `steps`, no runner name, and completion within approximately two seconds. Job-log downloads return `BlobNotFound`. This indicates the jobs did not reach an executable runner/step stage; there is no Go compiler or test output to attribute to the changes. Workflow definition `.github/workflows/ci.yml` is structurally present with Ubuntu and Windows jobs. Treat CI as infrastructure/pre-run failure until GitHub supplies runner/step diagnostics; do not claim code tests passed.


## P16 — Cleanup phase blocker matrix and diagnostic snapshots (2026-12-09)

- Added `TestCleanupPhaseBlockersCoverEveryPrerequisiteOwner` to exercise the prerequisite owner mapping across all six teardown phases: Host Lease, Enumerator, Transaction, Clone Rollback, Variant, Procedure Frame, persistent LValue, Environment, Environment retry, and Environment LValue.
- Added `TestCleanupPhaseBlockersSeparateTrackedTokensFromLegacyQueueRemainder` to verify that tracked token counts and queue-only legacy obligations are reported separately without double-counting.
- Added `TestCleanupPhaseStatusesReturnDetachedOrderedSnapshots` to lock down phase ordering and ensure callers cannot mutate later diagnostic snapshots through returned blocker slices.
- Test commit: `87677b72824bd316e2571e49dc3be912f31b2b7a`.
- Runtime behavior is unchanged; this batch expands regression coverage around the centralized teardown dependency model. Local Go execution is unavailable and the latest Actions jobs still fail before runner initialization, so compilation and test results remain unverified.
- Next: audit every cleanup registration helper for consistent visibility of token-allocation degradation. Queue fallback must remain authoritative for resource ownership; diagnostic reporting must distinguish a missing token from a missing cleanup obligation.


## P17 — Explicit cleanup-token registration degradation (2026-12-09)

- Added `EvaluationContext.CleanupRegistrationErrors()` as a detached, append-only diagnostic snapshot. Failures to allocate diagnostic tokens are now visible instead of being silently discarded.
- Instrumented Environment, procedure-frame, Host lease, Enumerator, Transaction, Variant, LValue, and Clone Rollback registration paths.
- Preserved the core ownership invariant: failed token registration does not discard queue-backed cleanup work. Token metadata is diagnostic; the retained cleanup entry remains the authoritative fallback owner.
- Added regression coverage for exhausted registries across queue-backed owners and Environment token attachment. The tests assert `ErrCleanupDependencyIDExhausted` remains discoverable with `errors.Is`, while queue entries survive without tokens.
- Implementation commits: `4d1f0ca2c14bd39c404701b82b8275dec7cb7c7e`, `ef41a999a3d9e9cde97984274bae5bd98aee645d`.
- Test commits: `200275763f914cb92e1961e3050882c06a9c5e84`, `bbc011f20023190dc1fed9ec3d2e09de46ac66ae`.
- Validation remains pending: GitHub Actions has repeatedly failed before runner initialization (no steps/logs), so no compile or test pass is claimed.
- Next: make teardown diagnostics include registration-degradation history without treating diagnostic-token loss as proof that the underlying cleanup queue is empty; then add retry/close tests that exercise this distinction end to end.


## P18 — End-to-end Close retries with tokenless cleanup ownership (2026-12-09)

- Added an end-to-end `EvaluationContext.Close` test with an exhausted CleanupDependencyRegistry. Host Lease, Enumerator, Transaction, Variant, and persistent LValue obligations are deliberately queued without tokens; the test checks that queue ownership remains authoritative.
- The Host Lease release fails once and succeeds on the next Close. The first pass must remain retryable, preserve the failed callback, and expose a `queue:host-lease` phase blocker; the second pass must finish teardown and release the remaining Variant/LValue work.
- Added a reentrant handoff test: a cleanup callback queues a fresh tokenless obligation while Close is draining a detached batch. The current pass must stop and leave the new entry for the next Close rather than losing or prematurely executing it.
- Test commit: `1b269a483e3cf1aa938113b445967d62af9df8c6`.
- No runtime behavior change in this batch; it strengthens regression coverage for the token-loss fallback and detached-batch ownership invariants.
- Validation: tests have not been executed locally. Awaiting GitHub Actions; do not infer a pass from successful file commits.
- Next: exercise repeated failures across several Close attempts and verify that each callback is attempted until success exactly once per pass, with dependency phases remaining blocked until the final prerequisite is discharged.


## P19 — Multi-round tokenless cleanup convergence (2026-12-09)

- Added `TestEvaluationContextCloseConvergesAcrossMultipleTokenlessFailureRounds`.
- With Token registration deliberately exhausted, Host Lease fails on the first two Close passes, Enumerator fails on the first pass, and the rejected Transaction cleanup succeeds immediately. The test verifies both failing callbacks are retried on later passes, successful work is not repeated, phase blockers remain visible, and the context closes only after all external cleanup succeeds.
- Test commit: `16148549645beb6fad0d67654a475ba35db14172`; assertion correction: `47f1d974315ec1d487c32589b3f6ce4aa1ac3174`.
- Runtime behavior unchanged; this adds a deterministic multi-round recovery regression around queue-backed ownership when diagnostic tokens cannot be created.
- Validation has not run; no test pass is claimed.


## P20 — Mixed tracked/tokenless cleanup queue ownership (2026-12-09)

- Added `TestEvaluationContextClosePreservesMixedTrackedAndTokenlessQueueOwnership`: a single Host Lease queue contains one token-backed obligation and one tokenless fallback obligation after registry exhaustion. The token-backed callback fails once; the tokenless callback succeeds. The test verifies the successful fallback is not repeated, the failed token remains registered and visible as the sole phase blocker, and the next Close completes the token exactly once.
- Added `TestEvaluationContextCloseDoesNotRepeatSuccessfulMixedQueueEntries`: a tracked callback succeeds while a tokenless sibling fails across multiple Close passes. The successful callback must run once; only the failed tokenless callback is retried.
- Test commit: `bb27d408f28105df76d6d83423ffd2db549c2809`.
- Runtime behavior unchanged. The batch covers mixed queue ownership, registry exhaustion after initial token allocation, blocker accounting, and no-repeat semantics for successful callbacks.
- Validation has not run locally; no CI result has yet been returned for these commits.

- Extended the external-resource matrix with `TestEvaluationContextCloseRetriesTrackedExternalQueuesAsOneDependencyMatrix`: Host Lease, Enumerator, and rejected Transaction cleanup each have a live token, each fail once, and each must remain independently pending through the first Close. The second Close must discharge all three exactly once and leave the registry empty.
- Matrix test commit: `c8358e856d7c947964a278bd83918af861aff9cf`.
- Next: audit whether teardown diagnostics can report registration degradation alongside active queue blockers without misrepresenting ownership counts; then add race-oriented registry transfer/complete stress coverage.


## P21 — Unified cleanup diagnostics and ownership snapshots (2026-12-09)

- Audited the Registry transfer/complete implementation and existing tests. The current suite already includes concurrent completion, concurrent transfer/complete, owner-checked transfer races, concurrent registration/unique IDs, and stable token identity across transfers; P21 therefore avoids duplicating those tests.
- Added exported `CleanupDiagnostics` and `EvaluationContext.CleanupDiagnostics()`. The detached snapshot separates historical token-registration failures from currently pending dependency tokens and queue entry counts.
- Queue counts and dependency-token counts intentionally overlap for token-backed entries. The API comment explicitly warns callers not to sum the two views; tokenless queue entries remain visible even when token allocation has been exhausted.
- Added `TestEvaluationContextCleanupDiagnosticsSeparatesHistoryFromLiveOwnership` to verify mixed tracked/tokenless reporting, historical degradation, and detached map/slice snapshots.
- Runtime behavior and Close ordering are unchanged; this adds an observability API and regression coverage.
- Commits: API `a3f3cc2ec3be7fbd1af81ebb4fd0b6ff9beb71f5`; test `6585271877a15afb67f18ab7e27d981473cd44cb`.
- Validation status: pending GitHub Actions; no local test execution is claimed.


## P22 — Phase-level cleanup diagnostics (2026-12-09)

- Extended `CleanupDiagnostics` with ordered `Phases`, each containing a stable phase name, blocked state, and detached blocker entries (`Owner`, `Pending`). The six teardown boundaries are reported in execution order: class termination, clone rollback, variant, procedure frame, persistent LValue, and environment.
- Phase blockers are sourced from the same `cleanupPhaseBlockers` logic used by Close, so diagnostics reflect transitive prerequisites and distinguish tracked owners from legacy queue labels.
- Added `TestEvaluationContextCleanupDiagnosticsReportsBlockedTeardownPhases`: a failed Host Lease cleanup must block all downstream phases, identify the Host Lease owner and count, and return a detached snapshot.
- Commits: API `a5a58e559cac2aef030eb3dad2e6cf99c327604f`; test `17206a1ccb1f6e9e461e200c1e033df64a4ae8fa`.
- No Close ordering or Reset behavior changes in this batch. Validation pending Actions; no local test run is claimed.
- Next: inspect ResetModuleStaticLocals / ResetAllModuleStaticLocals against Close-active, execution-active, and pending-cleanup states; add regression coverage for rejected reset attempts and ensure diagnostics remain readable after a failed Close.


## P23 — Close / Static Reset mutual exclusion (2026-12-09)

- Audited `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals` against Close lifecycle state. Found asymmetric guards: reset did not reject an active/closing context, and Close did not reject an active module-static reset.
- `beginModuleStaticReset` now returns `ErrEvaluationContextCloseReentrant` while Close is active/closing. `Close` now returns `ErrModuleStaticResetInProgress` while module Static reset is active. Both checks happen before mutating lifecycle state.
- Added `TestEvaluationContextRejectsStaticResetWhileCloseIsActive` and `TestEvaluationContextRejectsCloseWhileModuleStaticResetIsActive` to verify the mutual exclusion and that rejected operations do not mark the context closed or leave reset active.
- Commits: phase diagnostics API `a5a58e559cac2aef030eb3dad2e6cf99c327604f`; phase diagnostics test `17206a1ccb1f6e9e461e200c1e033df64a4ae8fa`; reset guard `426e16f17207cb90acccdc02a0b78a0af5ca7e9c`; Close guard `3ef51d9a04fe93b9b236ae8cf5e2ef1a83d1f9b0`; mutual-exclusion tests `a28bb513cf0b94efd19a6573672a5ad745d5a06a`.
- Validation: no local test run; GitHub Actions run lookup for the latest docs commit is pending.
- Next: add callback-driven reentrancy tests (a cleanup callback attempts Static reset; a Static environment release callback attempts Close), then inspect the semantics of nested failures and ensure outer operations retain the original cleanup obligation.


## P24 — Callback-driven lifecycle reentrancy (2026-12-09)

- Added `TestCloseCallbackCannotReenterStaticReset`: a Host Lease cleanup callback attempts `ResetAllModuleStaticLocals` while the outer Close is active. The nested reset must return `ErrEvaluationContextCloseReentrant`; the outer cleanup still completes and all dependency tokens drain.
- Added `TestStaticEnvironmentReleaseCannotReenterClose`: a Static-owned object's Release callback attempts `Close` while `ResetModuleStaticLocals` is active. The nested Close must return `ErrModuleStaticResetInProgress`; the outer Static reset still closes the object and removes the Static environment registration.
- Reinstated the Close-side `moduleStaticResetActive` guard in the live `context_lifecycle.go` (the latest branch version had the reset-side guard but was missing this symmetric check).
- Commits: callback tests `31aed2407a6206a9f2de5723e469a0301570a230`; Close guard `84d5861218aa6cf568c2341304028daeb1be9b70`; AST test import `602018a5082b4800fd0b0b0615916936e67b3480`.
- Validation: source and test changes are committed; no local test execution is claimed. Check Actions for a runner result before treating tests as passed.
- Next: inspect `ResetAllModuleStaticLocals` when a Release callback registers a new Static environment or queues a cleanup dependency; verify the new entry remains registered and that a retry converges without repeating already successful releases.


## P25 — Static Reset callback handoff and convergence (2026-12-09)

- Follow-up edge case: strengthened the retry test so the callback replaces the currently visited `staticLocals` key with a different Environment (rather than adding a different key). `removeStaticEnvironmentAliases` must remove only aliases still pointing to the successfully closed old Environment and preserve the replacement under the same key. Test commit `058b882835ac443813795df5d0bae0be14a8b7f4`.

- Added `TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks`, exercising both `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals`. A Release callback registers a new Static Environment after the pass snapshots its keys; the first pass reports `ErrModuleStaticCleanupPending`, retains the new environment, and the retry closes it without releasing the already completed object again.
- Added `TestStaticResetHandsOffWhenReleaseRegistersContextCleanup`. A Static-owned object's Release callback registers a Host Lease cleanup obligation. Reset stops before releasing later Static environments and returns both `ErrHostCleanupPending` and `ErrModuleStaticCleanupPending`; subsequent Context Close drains the handed-off lease and remaining Static environment.
- These tests cover the two distinct callback effects: new work in the same Static registry is retryable by another reset pass; new context-level cleanup ownership must be handed to Close before dependent Static teardown continues.
- Commits: retry/convergence test `4b2119a598024a5802b9fc9d7b4d5d29e963d401`; context-cleanup handoff test `6f766e4a11770ee06f347cb58a1e5d7d5b1d482e`.
- Validation: no local test run; Actions lookup pending. Source behavior unchanged in this batch; it adds regression coverage for existing snapshot and handoff semantics.
- Next: run the targeted tests and race suite through CI where available; audit whether module Static aliases in `EvaluationContext.staticLocals` are consistently removed when callbacks register replacement environments, and whether `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals` share identical error semantics.


## P26 — Module-scoped Static ownership boundaries (2026-12-09)

- Added `TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules`: an injected first Release failure must preserve both module aliases; retrying through the other module alias closes the shared Environment on the second attempt and removes both aliases. A later global reset must not repeat the successful release. Test commit `a6e08840e6637cae5de3d05e0cc64eef2e2e002c`.

- Added `TestResetModuleStaticLocalsDoesNotReleaseOtherModules`: resetting ModuleA must release only ModuleA's independently owned Static Environment; ModuleB remains registered and live until `ResetAllModuleStaticLocals`. The all-modules reset then releases ModuleB, without repeating ModuleA's successful release.
- Added `TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases`: when two modules point at the same Environment, a module-scoped reset closes that ownership unit exactly once and removes all aliases across modules. A subsequent global reset must not repeat the release.
- Audit finding: `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals` intentionally have different residual-work scopes. The former checks the selected module's registry; the latter checks all module registries via `hasRegisteredModuleStaticLocals`. Both share the same pending-cleanup handoff sentinels and preserve failed Environment entries.
- Test commit: `cac690dfd838ad45222f67af4a6e9b45bbde7698`.
- Validation: source and tests were reread from `main`; no local test run and no Actions run result are available, so test success is not claimed.
- Next: inspect cleanup-failure behavior when one Environment is aliased by multiple modules, especially whether a failed close retains every alias and whether a retry through either reset entry point converges without duplicate Release.


## P27 — Module re-registration and Static ownership (2026-12-09)

- Audited `RegisterModule`: module keys are normalized, duplicate names are rejected before staged declarations or module publication, and there is no public module unregister/replace API. Therefore a replacement cannot currently orphan a registered module's Static registry through the supported API.
- Added `TestDuplicateModuleRegistrationPreservesExistingStaticOwnership`: after registering a module and attaching a live Static Environment, a case-insensitive duplicate registration must return `ErrDuplicateProcedure`, preserve the original module runtime and procedure declaration, reject the replacement declaration, and leave the Static Environment untouched. The original module's Static reset must still release its object exactly once.
- Test commit: `0538b64f02ec6bad94c1cfc8414135533e6c8a4d`.
- Validation: latest source and test files were fetched from `main`; test execution remains unverified because no local checkout/test runner is available in this workflow and Actions lookup has returned no runs for prior pushes. Do not treat source inspection as a passing test.
- Design note: do not add a module replacement/unregister operation as a side effect of `RegisterModule`. A future explicit unregister API must define procedure ambiguity updates, public UDT identity removal, module-variable teardown, Static cleanup retry semantics, and failure atomicity before implementation.
- Next: audit failed `RegisterModule` staging for allocated module Environment cleanup and add transactional rollback coverage; separately define the contract for any future explicit module removal API.


## P28 — Cleanup error formatter panic containment (2026-12-09)

- Source audit found a concrete panic-boundary defect in `cleanupDependencyErrorMessage`: the deferred fallback updated the named return value but never recovered the panic. The formatter therefore still propagated panics from Host-supplied error values.
- Fixed the helper to call `recover()` and return `cleanup error formatter panicked` when formatting panics. The existing regression `TestCleanupDependencyRecordFailureContainsPanickingErrorFormatter` covers token retention, fallback event text, registry validation, and later completion.
- Source commit: `2899ede336617bea300c6e587f3e31f9d53ec35b`.
- CI: push workflow lookup returned no run for this commit. No local Go execution was performed; all test and race results remain unverified.
- Next: obtain actionable Linux/Windows runner output, then search the cleanup subsystem for similar deferred panic guards that do not invoke `recover()`.


## P29 — Host lease diagnostic panic containment (2026-12-09)

- The cleanup/lease audit found diagnostic formatting was itself capable of panicking: a Host release callback could return an error with a panicking `Error()`, or panic with a value whose `String()` panics. The old `callHostLeaseRelease` recovery branch formatted these values directly.
- Added `hostLeaseCallbackError`, `safeHostErrorMessage`, and `safeHostPanicMessage`. Release errors are snapshotted into a stable message and retain their original cause via `Unwrap`; panic values are rendered behind a recovery boundary.
- Hardened both Host lease acquisition error types' `Error()` methods and added two regression tests for hostile formatters and `errors.Is` preservation.
- Source commit: `c4d37b0fd05d6481f9563fc79fde390c6a5a0812`; test commit: `c7de563da1af3d8a780ef1ecd350532fe870e416`.
- No local Go test execution was available. Treat tests as committed but unverified until CI provides actionable steps/logs.
- Next: inspect all other Host callback error formatting boundaries (including transaction Begin/Close and recovery callbacks), then obtain actionable Linux/Windows and race-detector results.


## P30 — Host transaction descriptor panic diagnostic hardening (2026-12-09)

- `publicHostArgumentTransactionReferenceAdapter.snapshotDescriptor` already recovered descriptor callback panics, but formatted the recovered value using `%v`; a hostile Stringer could panic again inside the recovery handler.
- Added `safePublicHostPanicMessage` and routed the recovered value through it before constructing `ErrInvalidHostArgumentTransaction`.
- Added `host_argument_panic_format_test.go` with ordinary-value and panicking-Stringer coverage.
- Source commit: `02afb89e4ca523ac8281ac83e592000cd8785fbd`; test commit: `f7222df0fd25a95a31f225ac678435c3ed07bd49`.
- Tests have not been run locally; CI must provide actionable runner output before this change is marked validated.
- Next: continue auditing Host transaction callback boundaries and ensure panic/error diagnostics never re-enter hostile Host formatting.

## P31 — Host descriptor callback error formatting (2026-12-09)

- Descriptor callback errors were previously cached raw. A hostile Host error with a panicking `Error()` could therefore panic later when the interpreter or caller formatted the returned error.
- Added `publicHostCallbackError` and `safePublicHostErrorMessage`; the wrapper exposes a stable message and unwraps to the original cause. The descriptor adapter now caches this safe wrapper.
- Added tests in `host_argument_panic_format_test.go` for a panicking error formatter and `errors.Is` cause preservation.
- Source commit: `01de431cb45ee24278adb94f4caacd6fb4511503`; test commit: `c258bae8151aafeec237a9957a8f2d263c6f4f97`.
- CI run `48280665433`: Go 1.23 Test and Windows native Automation both failed; detailed steps/logs could not be retrieved, so the cause remains undetermined and validation is pending.
- Next: extend this safe-error snapshot pattern to other public Host callback boundaries, then return to transaction partial-Begin cleanup and terminal Commit/Rollback/Close invariants.

## P32 — transaction terminal callback safety (2026-12-09)

- Added a shared public Host transaction terminal callback wrapper used by adapter `Commit`, `Rollback`, and `Close`.
- Host-returned errors are represented by a stable message wrapper with original cause unwrapping; panics are recovered using the panic-safe formatter.
- A panic during Commit is additionally joined with `ErrHostArgumentCommitOutcomeUnknown`; automatic retry or treating it as a definitive non-publication would be unsafe.
- Added `host_argument_transaction_lifecycle_test.go` with returned hostile-error and panicking-Stringer cases for all three terminal methods.
- Source commits: `f4ff2b31e70560f921f9a7007651138317295cc9`, `64b7e6b590fb57299f7ea7c7a83c63bc3066bcc6`; test commits: `bc9dc3c5296c75361ff55aa682fdb290fb2cda40`, `ce5b401f104c189b998c66819b45e41ad4f93911`.
- No local test execution is claimed. Next: inspect transaction Begin and data-path callbacks for the same hostile error/panic behavior, while preserving transaction state semantics.

## P33 — transaction Begin and data-path callback isolation (2026-12-09)

- Shared the generic safe callback boundary across coordinator Begin/BeginOperation and transaction Read/Stage/ReadArray/StageArray.
- The wrapper converts Host callback panics to safe errors and snapshots Host error text without discarding the original error cause.
- Partial Begin remains special: a non-nil transaction returned with an error is preserved as an adapted handle, allowing the interpreter to perform its documented one-time Close cleanup; Rollback is not introduced.
- Added `host_argument_transaction_data_path_test.go` for Begin panic and hostile returned error, partial-handle retention, and scalar/array callback error and panic paths.
- Source commit: `834d4106b289c6a30639f4bc0d1719a212f88f8d`; test commit: `fee00d27b7b381991a489e492c5463e23878aecd`.
- CI runs `48281800177` and `48281961808` failed before exposing steps/logs; the cause remains unknown. No local test execution is claimed.
- Next: audit transaction status lookup, descriptor Identity/Handle callbacks, and non-transaction versioned Host reference callbacks for the same error/panic boundary; then inspect state-machine cleanup and recovery handoff.

## P34 — recovery and status lookup callback hardening (2026-12-09)

- Audited the recovery path after P33 and found a second-order panic: the Lookup/Resolve panic recovery handlers formatted recovered values with `%v`, allowing a hostile Stringer to panic while handling the original panic.
- Lookup and Resolve now wrap returned errors using the safe Host error formatter, preserve the original error chain, and clear partial resolution values on failure. Panic paths use the safe panic formatter and retain `ErrInvalidHostArgumentTransaction`.
- The registry-backed read-only status adapter now applies the same protection to `Registry.Get`; neither callback panics nor hostile error formatters can escape as a second panic.
- Regression coverage added for Lookup, Resolve, and registry Get with hostile panic values and hostile returned errors.
- Source commits: `d65894b82ad50aecbff80ad37313d4fded4e4eac`, `48301df9b9c3fe4573fabd2f0ac229073ed3d6ab`; test commits: `043e269acad8aff3ae3f4d602349aca3be25ffa0`, `bd299baa813bd5a33ae19e0ef68813e1aff52cc8`.
- Workflow configuration uses standard Go 1.23 setup, gofmt, tests, race, vet, and diagnostic artifact upload. Recent runs `48282648415`, `48282684776`, `48282757431` report both jobs failed but expose `steps=null`, `logs_url=null`; artifact queries return no artifacts. This is insufficient to diagnose source versus runner failure. No local Go execution was performed and no test pass is claimed.
- Next: audit direct public Host reference callbacks (Read/Write, scalar and array versioned operations, identity and lease capabilities) and ensure safe error handling does not weaken failure-atomic write contracts; then inspect recovery state transitions and cleanup ownership.

## P35 — public Host reference callback error snapshots (2026-12-09)

- Added a shared stable-error wrapper for public Host reference callbacks. Applied to scalar Read/Write, scalar versioned ReadWithVersion/CompareAndWrite, array metadata, and versioned array read/compare-and-write.
- Host error text is snapshotted safely so a hostile Error() implementation cannot cause a secondary panic during later error reporting. Original errors remain available through Unwrap, including concurrency/version conflict sentinels.
- Deliberately left panic propagation unchanged for potentially mutating Write/CompareAndWrite callbacks. The interpreter has an established adapter-panic compensation path; changing a panic into an ordinary returned error at this boundary could erase the distinction between a definite failure and a mutation whose outcome is uncertain.
- Added `host_argument_reference_callback_error_test.go` for hostile error formatter coverage across six public callback families.
- Source commits: `e7c6f24dafa970c76d234ecb2aa82f42a72cfe69`, `580d05bf92fa21e8c16727d6653c56cb74bf5487`; test commit: `ea9d5a6986c0b25deaf689ba9f1601367457d016`.
- Actions runs `48283645600`, `48283694160`, and `48283824266` failed in both Go 1.23 Test and Windows native Automation, but GitHub returned `steps=null` and `logs_url=null`. A local `git clone`/test attempt could not resolve github.com. No local formatting, compile, or test execution is claimed.
- Next: audit Host lease acquire/release callbacks and array metadata panic diagnostics; then inspect the ordinary non-transactional write/compensation state machine for outcome classification and ensure no callback wrapper weakens retry ownership.


## 2026-12-09 — WithEvents re-entrant disposal / CI retry

- Latest `main` commit: `fd43d9fb996018a29782bbe7f554393c276a8ed2`. The newest test integration is `TestWithEventsUnsubscribeReentrantDisposeIsDeferredUntilCommitCompletes` in `internal/interpreter/with_events_test.go`; it performs an actual VBA WithEvents field replacement and re-enters `ReleaseObject` from the old source's unsubscribe callback.
- Verified the intended behavior asserted by the test: re-entrant disposal sees `ErrClassInstanceDisposalInProgress` during the commit, and explicit disposal retry succeeds after the commit window closes.
- Actions run `48303863260` failed both Go 1.23 jobs. The job API returned no steps and no log URLs; cause remains unknown. Retried failed jobs; run was queued when checked. No local Go test execution is claimed.
- Next implementation: join Class Host ByRef invocation lease lifetime, Host argument lease ownership, writeback/cleanup handoff, and `EvaluationContext.Close` retry in one deterministic integration test. Keep lifecycle API serialization constraints explicit.


## 2026-12-09 — Class Host invocation Close / Host lease cleanup retry integration

- New test: `internal/interpreter/class_host_close_integration_test.go`, `TestClassHostInvocationCloseRejectionAndLeaseCleanupRetry`.
- Scenario: Host ByRef Read callback calls `ctx.Close()` during a live class invocation. Close returns both `ErrClassInstanceCleanupPending` and `ErrClassInstanceInvocationsInProgress`; the context remains `closing=true, closed=false` and the instance stays alive. VBA then commits the ByRef writeback. Host lease release fails once and its exact callback is retained in `pendingHostLeaseCleanup`. A later Close retries the release, drains the queue, disposes the class, and finishes context teardown.
- Commits: `b60e92f`, `b6bfdfc`, `fef1030`. Latest tested commit `fef10304c1f914ee075fe8d7a750374708f8456f`.
- Actions run `48304812725` failed both jobs with `steps=null`, `logs_url=null`; no actionable diagnostic is available. No local Go test, race, vet, or gofmt result is claimed.
- Next: solve CI runner observability / execute with a real Go 1.23 toolchain. Then extend coverage to partial Host lease acquisition failure and acquisition rollback with the class invocation lease still active. Keep all lifecycle APIs serialized as documented.


## 2026-12-09 — Class Host partial Lease acquisition rollback integration

- New test: `internal/interpreter/class_host_partial_acquire_test.go`, `TestClassHostPartialLeaseAcquisitionRollbackTransfersToContextClose`.
- Scenario: first ByRef Lease acquired; second adapter requests re-entrant `ctx.Close()` while Class Host invocation is active, then returns a partial release callback plus acquisition error. LIFO rollback successfully releases the partial second Lease but first Lease release fails once.
- The test checks both causes via errors.Is/errors.As, verifies only the failed cleanup closure remains in `pendingHostLeaseCleanup`, and retries Close. The retry must release the first Lease exactly once, avoid repeating successful partial release, dispose the class, and close the context.
- Commits: `38dce32`, `03f7018`, `b4b8006`.
- No local Go toolchain execution is available; validation must remain pending until focused/full tests, race, vet, formatting, and Windows Automation have actionable CI output.
- Next: execute the new test and previous Close/writeback retry test on a functioning Go 1.23 runner; then extend multi-alias Host Lease negotiation and cleanup ownership if these regressions pass.


## 2026-12-09 — Class Host alias Lease negotiation

- New regression: `internal/interpreter/class_host_alias_lease_negotiation_test.go`, test `TestClassHostAliasedByRefNegotiatesOneLeaseFromLaterWrapper`.
- Two distinct ByRef wrappers share the same stable Host identity; only the second wrapper implements `runtime.ArgumentReferenceLease`. The test checks the interpreter does not lose the optional capability when the first staging wrapper lacks it, and acquires/releases one Lease for the aliased storage location.
- It also checks one Host read, one Host write, and identical final values in both updated arguments.
- Commits: `f8cd73c`, `4ae293b`, `85dc1c4`.
- Validation is pending. Prior Actions run `48305405483` failed without readable steps/logs; direct log retrieval returned BlobNotFound. Do not infer a Go compile failure from this infrastructure result.
- Next: execute the new alias negotiation test together with partial acquisition rollback and close-retry regressions on Go 1.23; then cover multiple alias providers with deterministic capability selection and versioned-array lease identity alignment.


## 2026-12-09 — Class Host split Lease / Versioned Array alias capabilities

- New regression: `internal/interpreter/class_host_array_cross_capability_alias_test.go`, `TestClassHostArrayLeaseAndVersionedCASCanComeFromSeparateAliases`.
- First wrapper is the canonical staging/array-metadata wrapper and Lease provider; second alias wrapper is the versioned-array snapshot/CAS provider. Both declare the same ByRef identity, ArrayStorageIdentity, and non-empty Host transaction identity.
- Class method performs ReDim Preserve and writes through both aliases. Assertions: one Lease acquire/release, one versioned snapshot, one CAS, no legacy writes, expected bounds and element 42 visible in both updated argument snapshots.
- Commits: `d51fc0c`, `42ee39f`.
- CI run `48306610716` completed in ~3 seconds with both jobs failed, no job steps, no logs, and no artifacts. Treat CI as infrastructure/runner unavailable until actionable diagnostics appear; do not infer source test failure.
- Next: add the negative cross-capability test for mismatched Host transaction identities and assert rejection happens before lease acquisition or versioned reads. Then exercise the same split-capability contract in ordinary Host Procedure path and add conflict/compensation interaction coverage.


## 2026-12-09 — Split Class Host capability mismatch negative test

- Added `TestClassHostArraySplitCapabilitiesRejectDifferentTransactionDomainsBeforeAccess` in `internal/interpreter/class_host_array_cross_capability_alias_test.go`.
- Same ByRef and array-storage identity is deliberately insufficient: Lease and Versioned Array providers with different Host transaction identities must be rejected before any Host access or lease acquisition.
- Commit: `a1f556f`.
- Next: check latest CI diagnostics (recent runs complete in ~3 seconds with empty steps/no artifacts); run local Go formatting and focused tests if a Go toolchain becomes available, then port the positive and negative cross-capability tests to ordinary Host Procedure entry path.


## Validation environment update (2026-12-09)

- Go is installed in the current container (`go1.23.2 linux/amd64`), but `git clone https://github.com/jilieryuyi/go-vba.git` failed with DNS resolution error for github.com. Thus the working tree could not be populated and no local Go tests or gofmt were run.
- GitHub Actions runs (including `48307131547`) complete/fail within seconds with empty steps and no artifacts; diagnostics are not actionable. Do not infer a compile failure or a test failure from these runs.
- Current source work: split Class Host Lease/Versioned Array capability positive and negative integration tests in `internal/interpreter/class_host_array_cross_capability_alias_test.go`; latest test commit `a1f556f`.


## 2026-12-10 — Context.Close concurrent admission stress

- Expanded `internal/interpreter/context_close_concurrent_admission_test.go`:
  `TestConcurrentContextCloseHasSingleTeardownOwner` now holds the teardown
  owner inside a Host transaction-cleanup callback while 32 independent
  goroutines attempt `Close`.
- Assertions cover one teardown owner, rejection of every contender with
  `ErrEvaluationContextCloseReentrant`, closing/not-closed publication during
  cleanup, exactly-once callback execution, completed-state publication, and
  idempotent Close after completion.
- Commits: `3bde66f165a9a25c25d9fc97eb2c43af6c1f8e32` (test),
  `9c28679d49fb9ab6f705cc17d1810f002d7890a3` (devlog),
  `121b1aafd13e919b926353703d1ac7ea69c0dcba` (README index).
- No local Go test execution is claimed. The preceding push run for
  `0d346a25` failed both Linux and Windows jobs with `steps=null` and
  `logs_url=null`; no actionable source-level diagnostic was available.
  The new test commit had no workflow run visible at handoff time.
- Next: run the focused regression with `-race -count=50`, then inspect the
  Close admission boundary for cleanup producers that could pass a
  `closeActive` check before a queue is detached. Preserve the documented
  serialized-lifecycle contract; add a deterministic handoff test before
  changing synchronization or lock ordering.


## 2026-12-10 — Reject late cleanup ownership transfer after failed Close

- Audit found that `RetainHostArgumentTransactionCleanup` rejected a completed
  context and an actively running Close pass, but did not reject the interval
  after a failed Close returned. In that interval `closeActive=false` while
  `closingState=true`; the context is sealed for retry, yet the API could
  accept a new transaction cleanup obligation.
- Fixed the admission check to return `ErrEvaluationContextClosed` when
  `closingState` is already true, while preserving
  `ErrEvaluationContextCloseReentrant` for callbacks attempting transfer
  during an active Close.
- Added
  `internal/interpreter/context_close_retention_admission_test.go`,
  `TestContextRejectsCleanupRetentionBetweenFailedCloseAttempts`: the
  original callback fails once, a late transfer is rejected, and the next
  Close retries only the original obligation.
- Commits: `3fc7a5498cc8b5c03564a3cb22de13f851fd58e7` (fix),
  `fdf8e18260bb9a039e5540daa71a5d4d894c2a7a` (regression),
  `2d94a89de2b63bd495608af363ac13d9f89f4acb` (devlog),
  `8477d28b29ce8ec8d8aecc00519e324f1360bf4e` (README index).
- No local Go tests are claimed. The preceding 32-contender admission stress
  workflow failed both Linux and Windows jobs with null step/log metadata;
  this provides no source-level diagnosis. Check the new fix/test commits for
  usable Actions output.
- Next: audit the other public cleanup ownership-transfer APIs for the same
  `closeActive` versus persistent `closingState` distinction, then run both
  Close admission regressions under `go test -race` and repeated execution.
  Keep lifecycle APIs' documented serialized-access contract.


## 2026-12-10 — Reject Host ByRef compensation retry after teardown admission

- Follow-up audit found `RetryHostByRefCompensations` checked
  `closedState` and `closeActive` but not persistent `closingState`.
  Between failed Close attempts it could still run against a context sealed
  for teardown retry.
- Added a `closingState` guard after the active-Close check. Active teardown
  reentrancy still returns `ErrEvaluationContextCloseReentrant`; the
  post-failure retry interval returns `ErrEvaluationContextClosed`.
- Added
  `internal/interpreter/context_close_compensation_admission_test.go`,
  `TestContextRejectsHostByRefCompensationRetryBetweenCloseAttempts`.
- Commits: `7ce1857d85c26e6543a2d2040308d679b36f4ffa` (fix),
  `b7934b98973479e6f71aeac20c6a7c4a4c6f5e29` (test),
  `197a24401fab6e93b765a87a42d9626bc12c5122` (devlog),
  `f448ad5c0872b33dfe3740173b4c0f28e71e0396` (README index).
- Audit of `context_lifecycle.go` found the transaction-cleanup retention
  and compensation-retry entry points are the two methods explicitly gating
  on `closeActive`; both now also honor persistent `closingState`. Internal
  retain helpers remain available to teardown callbacks and must not be
  blanket-disabled during teardown.
- No local Go tests are claimed. The earlier CI runs have failed with
  `steps=null` and `logs_url=null`, which is not actionable source evidence.
- Next: inspect exported interpreter APIs outside `context_lifecycle.go` for
  equivalent post-failure teardown admission gaps, then run all admission
  regressions with `go test -race` and repeated execution.


## 2026-12-10 — Environment parent-child teardown regression

- Added `internal/interpreter/environment_parent_lifecycle_regression_test.go`.
- `TestEnvironmentParentWaitsForLiveChildAndReleasesOwnership` checks that a parent close is blocked while a child is live, then succeeds after the child closes and releases its parent registration.
- `TestEnvironmentRejectsChildCreationAfterParentClose` checks the checked constructor returns `ErrEnvironmentParentClosed` and no child after parent teardown.
- Commits: `b19e7707197db31a41459ead32260cf4af194aea` (tests), `5e1f5ecf2c00dd158a2a5e7d1e90630c1edb0d74` (devlog), `90a2e0c5689def74ffea37fd598cb5ea95c0b9e1` (README index).
- No local Go test execution is claimed. Prior CI runs have returned failed Linux/Windows jobs with null step/log metadata, which is not actionable source evidence.
- Next: add a child cleanup failure/retry case proving parent remains blocked until the child's actual successful completion; inspect Environment l-value/clone token handoff and preserve exact cleanup batch identity. Then run Environment and Context.Close lifecycle tests under `go test -race` on a usable runner.


## 2026-12-10 — Environment child cleanup retry and nested scope coverage

- Extended `internal/interpreter/environment_parent_lifecycle_regression_test.go`.
- `TestEnvironmentParentRemainsBlockedUntilChildCleanupRetrySucceeds` injects a one-shot Release failure into a child-owned object, verifies parent Close remains blocked, then retries child cleanup and closes the parent.
- `TestEnvironmentGrandparentWaitsForNestedChildTeardown` verifies a three-level hierarchy cannot close ancestors ahead of a live descendant and then closes leaf-to-root.
- Commit: `d986879125429f5f56a5a52c7f560a34f88b3c61` (tests); follow-up devlog commit recorded separately.
- No local Go test execution is claimed. Check Actions output for the test commit; prior workflows did not expose step/log details.
- Next: audit cleanup token ownership for child Environment l-value and clone rollback queues; add exact token identity assertions across a failed child Close retry. Then run the focused Environment tests with `go test -race -count=50 ./internal/interpreter -run 'Environment(Parent|Grandparent|RejectsChild)'` when a usable runner is available.


## 2026-12-10 — Child Environment l-value token identity

- Added `TestEnvironmentChildLValueCleanupKeepsTokenIdentityAcrossRetry` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.
- The test captures the original child l-value cleanup token, injects a one-shot Release failure, and verifies pointer/ID/owner stability, registry invariants, parent blocking, and completion of the same token after retry.
- Test commit: `a13be183c2c13c7a2450ae2a8bd03a1aaa991336`; devlog commit recorded separately.
- This is test-only; no production behavior changed. No local test execution is claimed.
- Next: add equivalent token identity coverage for Environment pending clone rollback handoffs, then inspect any callback path that can transfer or re-register a clone cleanup obligation during child Close.



## 2026-12-10 — Child clone rollback token retry identity

- Added `TestChildEnvironmentCloneRollbackKeepsContextTokenAcrossRetry` in `internal/interpreter/environment_pending_clone_cleanup_test.go`.
- Exercises a context-owned parent/child Environment chain with partial clone rollback failures; asserts stable child context-token identity, retry-owner transfer, registry invariants, parent blocking, and completion/detachment only after successful retry.
- Test commit: `f5d8d682e70266cceb118166c2a48aa55fe3726a`; lifecycle devlog update committed separately.
- Test-only change; no production implementation changed. No local test execution is claimed.
- Next: audit variable-owned clone rollback cleanup handoff into Environment ownership, especially callback-triggered retries where the same pending handle may be observed by both owners.


## 2026-12-10 — Reentrant Variable Clone Cleanup through Context Close

- Added `TestEvaluationContextRetainsVariableCloneCleanupEnqueuedDuringRetry` in `internal/interpreter/environment_reentrant_clone_cleanup_test.go`.
- Covers reentrant enqueue of a second clone rollback while a Variable-owned rollback is being retried during EvaluationContext.Close; asserts both handles survive, retry ordering, dedup marker retention/removal, child Environment token ownership, context retention, and final empty/valid registry.
- Test commit: `f3fec1cad87dd08ba567ad177898cf749750b4ee`; lifecycle devlog update committed separately.
- Test-only change; no production implementation changed. Local Go tests were not run.
- Next: inspect runtime PendingObjectReferenceCleanup retry semantics and add a runtime-level regression for retry-after-success/idempotence and callback reentrancy, then use that evidence to decide whether an implementation change is required.


## 2026-12-10 — Runtime PendingObjectReferenceCleanup concurrent Retry

- Added `internal/runtime/pending_object_reference_cleanup_concurrency_test.go` with `TestPendingObjectReferenceCleanupRejectsConcurrentRetryAndCompletesOnce`.
- Uses a channel-blocked Release callback to deterministically assert that a concurrent Retry is rejected with `ErrObjectReferenceReleaseInProgress`, no second Release runs concurrently, and retry after successful completion is idempotent.
- Test commit: `a73c1643654261d94b1eee500a324b52831b4715`; lifecycle devlog update committed separately.
- Test-only; no Runtime implementation changed. Local Go tests were not run.
- Next: inspect retry-handle observability and panic restoration ordering, then connect Runtime pending handles to interpreter ownership tests without duplicating existing coverage.


## 2026-12-10 — Pending object-reference cleanup status

- Runtime change `8c703c8f47180438f6eaf06d4adb8d923234b662` adds `PendingObjectReferenceCleanup.Status()` and tracks the detached in-flight batch so callers can distinguish pending, retrying, and complete states.
- `Error()` now reports retry-in-progress rather than a misleading empty queue while Release callbacks are active.
- Regression commits `30ff6eb757e36bbe1db1fafa8efb8ee83f7d9fa4` and `62eb2b852cfa2decbb7a1dc338415616435ea563` verify in-flight count, panic restoration, completion, and idempotent retry.
- Test-only concurrency coverage remains in `a73c1643654261d94b1eee500a324b52831b4715`.
- No local Go test execution evidence is available. Next: use Status at Interpreter cleanup boundaries where pending handles are retained, and inspect panic-safe cleanup handoff there.


## 2026-12-10 — Interpreter clone-cleanup status diagnostics

- `eb9d7775252431db36892885b7b148721cd0cb31` adds aggregate Runtime pending-handle status to `EvaluationContext.CleanupDiagnostics`: retained handle count, pending reference count, retrying handles, and completed handles.
- The diagnostic snapshot iterates the deduplication/retention set rather than the queue, so an active batch remains observable while detached for Host callbacks.
- `3e260483b4cbdbb9daa0686e86866189fbb60a62` adds a reentrant callback regression proving in-flight work remains visible and successful teardown clears the retained handle.
- The API is diagnostic only; it does not change cleanup ownership or Retry scheduling.
- Local Go tests were not run. Next: extend the same observability to Environment- and Variable-owned retry queues, then inspect whether their deduplication sets preserve all active handles through reentrant Close.



## 2026-12-10 — Environment-owned clone cleanup diagnostics

- Added `Environment.cloneCleanupStatus()`, which aggregates Runtime pending clone rollback handles retained by the Environment and its owned Variable cells.
- The snapshot reads the retained-handle sets rather than retry queues, so detached in-flight batches remain visible during reentrant Host Release callbacks.
- Handles are deduplicated across Environment and Variable owners; owned variable cells are deduplicated before counting, including cells present in the Environment value map but absent from declaration order.
- `CleanupEnvironmentDiagnostic` now reports handle count, pending reference count, retrying/completed handle counts, and pending object-cleanup Variant count for each discovered Environment slot.
- Commits: `51c0978b89b94bdbf817baa796fd871d3f5e1aab`, `ed9eec48cb7a907f293f74eeb30bf737d5d16ea0`, `c2063bd5f7c624c8af07aaff8920ab60d6fd00bd`.
- This change is diagnostic only; it does not alter cleanup ownership, retry order, or Close semantics.
- Go tests, race tests, and gofmt have not been run in this environment. The latest push commit did not yet expose a workflow run.
- Next: add deterministic Environment/Variable reentrant retry coverage that asserts the diagnostic remains stable while a detached batch is in a Host callback, then run focused lifecycle tests and the full suite on a functioning Go 1.23 Linux/Windows runner.


### Follow-up: Host procedure entry now participates in Context operation admission
- `invokePublicProcedureWithHostArgumentsContext` acquires the Context operation lease before touching Host argument identity/capability callbacks, staging, or write-back. This closes the pre-bind gap for the public Host ByRef procedure API.
- `Close` seals external operation admission before inspecting mutable execution/call state, so an in-flight Host procedure is rejected by the lease count before Close reads its invocation flag. If Close preflight rejects because execution/reset is active, newly introduced admission sealing is rolled back; a Context already in retryable closing state remains sealed.
- Commits: `994325b6f0e1ba07eee2b092295eecea218056b1`, `92fc276d9d2c9051b20b1bf35777647843f60416`, `0e3cd6f98876d17d2f7a3ec55c05056f6937bdf5`.
- Direct class-member calls remain protected by class-instance invocation leases; ordinary interpreter execution remains subject to the documented single-threaded Context contract.


## 2026-12-10 — External clone Close panic with concurrent waiter

- Added `internal/interpreter/external_interface_clone_panic_concurrency_test.go` with `TestExternalInterfaceCloneLeaseWaiterCanRetryAfterClosePanic`.
- Deterministic sequence: the first Close blocks inside Host cleanup; a second Close waits on the same lease mutex; the first Host callback then panics; the first caller receives the original panic payload; the waiting caller acquires the mutex, retries the same clone, and succeeds.
- The test also verifies exactly two Host Close attempts and idempotency after successful retry.
- Test commit: `fc02b854361c7d98bfbe3616b4091ad6c1f8ce0b`; development-log restoration/update: `fa53dce6143b476b87c60ba361552825fd0018e4`.
- No local Go test, race, gofmt, or full-suite result is claimed. Run the focused regression repeatedly and under `-race` on a functioning Go 1.23 runner.
- Next: inspect the cleanup-owner boundary that retains the lease after panic, and prove Context/Environment retry preserves the exact same pending handle without duplicate release.


## 2026-12-10 — Environment clone cleanup diagnostic reentrancy

- Added `TestEnvironmentCloneCleanupDiagnosticsIncludeDetachedReentrantRetry`: during a Host Release callback invoked by Environment retry, diagnostics still report the same retained cleanup handle as pending/retrying even though the retry queue has been detached; after success all counters return to zero.
- Added `TestEnvironmentCloneCleanupDiagnosticsIncludeOwnedCellOutsideOrder`: Environment diagnostics include an owned Variable cell present in the values map but absent from declaration order, without invoking cleanup as a side effect.
- Test commit: `7917fce82e82d1f804509d0403eca59fd0087684`.
- Development record: `docs/DEVLOG_2026-12-10_ENVIRONMENT_CLONE_CLEANUP_DIAGNOSTICS.md`, commit `f9a05bc84e1f2c05d858ccce38936638adfc3ef9`.
- No local Go tests or race tests were executed. No Actions run was returned for the test commit at inspection time.
- Next: verify Environment.Close actually drains pending clone cleanup retained by owned Variable cells discoverable through the values map, and deduplicates the same handle if also retained at Environment level. Keep ownership boundaries intact: diagnostics must not acquire cleanup ownership.



### Follow-up — Environment.Close shared Variable/Environment clone handle

- Added `TestEnvironmentCloseDeduplicatesCloneCleanupSharedWithOwnedVariable` to prove the same pending cleanup pointer can be present in both the owning Variable cell and Environment queue without duplicate Host release. Variable cleanup completes it first; the Environment pass removes its marker after observing completion.
- Also covered Environment diagnostics during detached reentrant retry and owned cells present in `values` but absent from declaration order.
- Final test-file commit: `afe1a0a4f4cbd3f959f26fd388d8063eb770917a`.
- Devlog update: `262634a79ef547aa98388825eaa8c41ad7efb196`.
- No local tests or CI pass is claimed. The workflow lookup for the initial diagnostic-test commit returned no run.
- Next: inspect whether the shared-handle scenario is valid under all production handoff paths (not merely manually seeded test state); if valid, retain the regression, otherwise test the actual owner-transfer path and avoid introducing dual ownership.


### Follow-up — Variable clone cleanup survives Host Release panic

- Added `TestEnvironmentCloseRetainsVariableCloneCleanupAfterReleasePanic` to verify Environment.Close converts a Host cleanup panic into a retryable error, retains the exact same PendingObjectReferenceCleanup handle and deduplication marker on its owning Variable, does not mark Environment close-complete, and succeeds on a later Close retry.
- Host callback count is asserted as three: initial rollback failure, panic on first teardown retry, successful second teardown retry.
- Test commit: `9cf869ab43a9e74616ebebf6d402f455ea7886c6`.
- Devlog commit: `39efeefd262a53e678c5fc9080d0311eb292b5d6`.
- No local test or CI pass is claimed; the push workflow lookup had not yet returned a run.
- Next: validate exact handle retention and dependency-token accounting when a cleanup panic occurs after one item in a multi-reference handle has already been released. The retry must skip completed references and must not double-release them.


### Follow-up — Runtime multi-reference cleanup retry interrupted by panic

- Added `TestPendingObjectReferenceCleanupRetryPanicPreservesMultiReferenceProgress` in `internal/runtime/pending_object_reference_cleanup_panic_test.go`.
- Scenario: one rollback handle owns four independently leased references; initial rollback fails for all; retry releases the newest reference, panics on the next, and leaves two earlier references untouched. The next retry must finish the handle and must not invoke Host Close again for the already released leaf.
- Assertions cover pending/retrying/completed status and exact per-lease Close callback counts across initial rollback, interrupted retry, successful retry, and idempotent completed retry.
- Test commit: `9341dfda35e6d83ce6c8d80c2b4c4287fb7009fe`; formatting follow-up: `ef1bbd5fd891add4acc740da555b60649884fabf`; devlog: `542d871c7c00a5b39ec3816ce58a0814495a61c7`.
- No local Go tests or passing CI result is claimed; the latest workflow lookup had not returned a run.
- Note: current handle restores the entire detached batch after panic, so Status includes a leaf whose Close already succeeded. Per-leaf close state prevents a second Host callback. Consider a later change to prune completed leaves only if it can prove nested Variant trees and acquisition ordering remain correct.
- Next: add nested-array/UDT multi-leaf coverage and verify panic recovery when one Variant itself contains multiple owned leaves, not only separate array elements.


### Follow-up — nested Variant Array panic recovery

- Added `TestPendingObjectReferenceCleanupRetryPanicPreservesNestedArrayProgress` to `internal/runtime/pending_object_reference_cleanup_panic_test.go`.
- The test builds a two-level Array tree with four independently leased object references, triggers a partial retain failure, then injects a Release panic during retry. It checks eventual completion and exact per-lease callback counts to catch duplicate release or lost work across nested traversal.
- Commit: `25dea4db7b409da0e1467d1d5f26ee046f5c26e4`; devlog: `42aeb13f642f4b57361529cba5281219296aaff5`.
- No local test result is claimed. Next, cover UDT fields and mixed UDT/Array graphs, then inspect the latest CI logs before changing cleanup-state accounting.


### Follow-up — UDT fields with nested Array cleanup panic

- Added `TestPendingObjectReferenceCleanupRetryPanicPreservesUDTFieldProgress` to `internal/runtime/pending_object_reference_cleanup_panic_test.go`.
- The fixture is a typed UDT with four deterministic fields, one of which contains a two-element Array. Five independently leased references are acquired; the last field returns a partial lease plus an error. A retry releases multiple references in reverse acquisition order and then panics on a nested Array leaf. The next retry must complete without duplicate Host callbacks.
- This exercises the combined UDT/Array graph and the ascending-name acquisition / descending-name teardown ordering contract.
- Commit: `5f710a06a855bf6dfbc30ecb5a09cc43d287e4f8`; devlog: `ed7a6b31b3036a5e3b74bb104a7e9e82347ea5e4`.
- No local test result is claimed. Next: validate clone-time panic (not only Release panic) at nested UDT fields and confirm rollback retains all partially acquired leases when a Host retain callback panics.


### Follow-up — Retain callback panic and rollback handoff

- Added `TestCloneOwnedObjectReferencesRetainPanicPreservesRollbackCleanup` in `internal/runtime/pending_object_reference_cleanup_panic_test.go`.
- The test acquires one lease, panics from the next `RetainObjectReference`, injects a failure in rollback Release, and verifies the propagated panic error still exposes `PendingObjectReferenceCleanup` via `errors.As`. A later Retry must finish cleanup without losing the earlier lease.
- Commit: `323b413a9a52e1b3bb1c8701242d9b7a03062794`; devlog: `d57b86890ee1bdf655243f7de7c78d37696e1099`.
- No local test result is claimed. Next: add the same panic/rollback scenario through nested UDT and Array values, then inspect panic safety of clone callbacks returning owned Automation clones.


### Follow-up — nested Retain panic and Automation clone callback panic

- Added `TestCloneOwnedObjectReferencesNestedUDTRetainPanicPreservesRollback`: Retain panics inside an Array nested in a typed UDT after references in outer and nested records were acquired. Failed rollback releases remain discoverable as `PendingObjectReferenceCleanup` and succeed on Retry.
- Added `TestCloneOwnedObjectReferencesAutomationClonePanicRollsBackEarlierLeases`: `CloneAutomationObjectReference` panics after an earlier explicit lease was acquired; the earlier lease must remain retryable.
- Commit: `7dade8223a7d1291190e695ae0a6e598c21d2de8`; devlog: `bc0d1893588b31fb844f447bcc8abcc1a7db3098`.
- No local test result is claimed. Next: inspect Automation clone callback returning both a non-nil clone and an error, including cleanup failure/panic during rollback, and validate CI diagnostics when available.


### Follow-up — partial Automation clone result cleanup

- Added `TestCloneOwnedObjectReferencesPartialAutomationCloneErrorRetainsFailedClose`: a legacy Automation clone callback returns both a non-nil clone and an error; its first Close fails and must remain retryable.
- Added `TestCloneOwnedObjectReferencesPartialAutomationCloneClosePanicRemainsRetryable`: the partial clone's rollback Close panics; rollback must retain the clone in `PendingObjectReferenceCleanup`, and a later Retry succeeds.
- Commit: `3082283e1cf2d3a539d5121404a14358ed940783`; devlog: `37b26b205458c1f68b7e140dfdb04fe673fe5623`.
- No local test result is claimed. Next: examine mixed lease/legacy Automation clone transactions, especially several partial acquisitions with a mix of ordinary errors and panics, and inspect CI logs/results.


## 2026-12-10 — dependency-aware Class registration batch rollback

- Added `TestRegisterClassModulesRollsBackPublishedDependencyAfterLaterFailure` in `internal/interpreter/class_registration_batch_rollback_test.go`.
- The batch supplies an implementation before its interface; dependency ordering publishes the interface first, then the implementation fails contract validation. The regression asserts rollback removes the dependency from both `classes` and `classesByIdentity`, and that the same interface can be registered successfully afterward.
- Test commit: `5ebd5facd85352515f8eccc9606c08d69ef966a8`; devlog commit: `1a06a6acc29446950f24533adcf361ab1e929efe`.
- No local Go test or formatting result is claimed. Failed-job rerun for Actions run `48422316329` was accepted; its result is pending. Previous run had failed jobs with no step metadata or downloadable logs.
- Next: execute this focused regression and the complete Go 1.23 validation matrix (Linux tests, race, vet, Windows native Automation) when Actions exposes an actual runner; then continue the staging/rollback audit for class and module registry publication.


## 2026-12-10 — reentrant external interface clone release

- Fixed `externalInterfaceCloneLease.Close`: it no longer holds the lease mutex while invoking Host `Close`. Reentrant/concurrent calls now return `runtime.ErrObjectReferenceReleaseInProgress`; callback errors and panics restore retryability.
- Added/updated `external_interface_clone_panic_concurrency_test.go` for concurrent retry after panic and reentrant same-lease Close without deadlock.
- Implementation commits: `499deb1a`, `178cfb52`, `6e92b7b9`; regression test: `0add85c3`; devlog: `dd585c1e`.
- No local Go test or race result is claimed. Previous Actions runs completed with both jobs failing before any step was reported (steps=0); inspect the newest run for actionable runner output before attributing failure to code.
- Next: audit other compatibility cleanup leases for callbacks under held mutexes, then continue explicit external-owner lifecycle design. Keep generic Variant clone counts distinct from externally retained references.


## 2026-12-10 — external clone panic(nil) and error retry

- Continued the external interface cleanup audit. `externalInterfaceCloneLease.Close` now uses a completion flag rather than `recover()!=nil` to restore `closing=false` after any panic, including `panic(nil)` under `GODEBUG=panicnil=1`.
- Added regression coverage for Host Close returning an error and succeeding on retry, plus `panic(nil)` followed by successful retry. The panic test uses an independent completion flag and remains valid in legacy panicnil mode.
- Commits: `94b39ee7` (implementation), `429bcf08` (error retry), `0dcff47f` (nil panic), `5b719c4d` (panicnil-compatible assertion), `0694b898` (devlog).
- No local tests or formatting checks have been executed in this environment. Recent Actions jobs still fail before runner initialization (zero steps, runner_id=0), so CI has not validated the source.
- Next: audit token-aware Host ownership forwarding and Environment/Context teardown interactions; preserve independent owner tokens and retryable cleanup without holding locks across callbacks.


## 2026-12-10 — owner-token lease panic(nil) recovery

- The ownership audit found that `ownerTokenLease.Close` had the same `recover()!=nil` flaw previously fixed in the legacy external clone lease. It now uses an independent callback-completion flag, restores `closing=false` for every panic payload (including `panic(nil)` under `GODEBUG=panicnil=1`), and re-propagates the panic.
- Added `TestOwnerTokenLeaseRestoresRetryabilityAfterNilPanic`; it checks that the owner token retains its active count after panic, permits retry, and drains exactly once after successful release.
- Commits: `09ecf83f` (runtime fix), `2750a4bf` (regression test), `0ee05afd` (devlog).
- Inspected Environment.Close and EvaluationContext.Close lifecycle sections: owner admission is closed before cleanup, pending obligations are retained, and teardown rejects/reports in-flight work. No additional lock-held external callback defect was confirmed in those inspected sections.
- No local Go test/race/vet/gofmt result is claimed; CI validation remains pending a functioning runner.
- Next: trace token-aware ownership forwarding through external interface projections, distinguish native Host leases from legacy clone/no-op fallback, and test owner identity preservation across nested projections.


## 2026-12-10 — projected interface owner-token forwarding tests

- Added interpreter regressions for both ownership paths through `externalInterfaceView`: token-aware Hosts receive the exact owner token, while legacy Hosts retain through `RetainObjectReference` and are still accounted by the generic runtime owner-token wrapper.
- The tests assert owner-token active counts before and after release and ensure the projected interface closes the Host lease exactly once.
- Test commit: `66963143`; devlog update: `f70e54a9`.
- Contract clarified: the optional Host token-aware method receives the owner identity as context; the generic clone path remains responsible for registering the returned lease with that token. Legacy Host implementations remain supported without implementing the token-aware extension.
- Next: inspect nested interface projection/unwrapping and partial-retain error behavior; add tests where Host acquisition returns both a non-nil lease and an error, ensuring rollback remains attached to the receiving owner.


## 2026-12-10 — partial owner acquisition and panic-safe clone rollback

- Fixed the token-aware clone branch so a non-nil lease returned alongside a retain error is registered with the receiving Owner Token before rollback. If token admission has closed and registration is rejected, the raw lease remains in the transaction for rollback and both retain/track errors are preserved.
- Hardened clone transaction panic cleanup with an independent completion flag. `panic(nil)` can no longer bypass rollback in legacy panicnil mode.
- Hardened `closeOwnedObjectReferencesForRollback` similarly: a Host Release panic(nil) is now a failed cleanup retained in `PendingObjectReferenceCleanup`, not a false success.
- Added tests for token-counted partial retain rollback/retry, nested interface projection preserving the exact owner token, retain panic(nil) rollback, and rollback Release panic(nil) retry.
- Commits: `1c3aa122`, `48c7ca85`, `56c47967`, `994b3b62`, `8fee8b44`, `3bb7736f`, `04d5c4a9`, `2d4d2afc`, `d429d008`; devlog: `8f02c12d`.
- No local Go test/race/vet/gofmt result is claimed. Changes await a successful CI runner.
- Next: audit the race where Environment closes Owner Token admission while a Host retain callback is in flight, and trace pending cleanup handoff into Environment/Context teardown.


## 2026-12-10 — owner-token in-flight retain reservations

- Closed the race where `CloseAdmission` could observe zero active leases and close `Done` while a Host retain callback was still in flight. Runtime now reserves an in-flight acquisition before invoking token-aware or legacy Host retain code.
- `CloseAdmission` includes active leases plus in-flight reservations in its outstanding count; `Done` waits for both. If Host returns a lease after admission closes, Runtime converts the reservation to a tracked lease and returns `ErrObjectReferenceOwnerClosed`; the clone transaction rolls it back through the tracked lease. Thus failed rollback remains visible to the token.
- Empty/error and panic callback paths cancel the reservation. This keeps the existing policy that acquisitions completing after admission closes are rejected rather than published into a closing Environment.
- Added/updated tests: `TestCloneOwnedObjectReferencesForRollsBackLeaseWhenAdmissionClosesDuringRetain` and `TestOwnerTokenWaitsForInFlightRetainAcrossAdmissionClose`.
- Commits: `df1ee561`, `a251da2e`, `494c2be3`, `68c7d738`, `500c9db0`, `d6522be4`, `e56b9724`, `bb4fb1be`, `f8ac1503`, `0c92fb15`; devlog: `33668a65`.
- No local Go test/race/vet/gofmt result is claimed.
- Next: confirm all clone entry points share the reservation helper, inspect whether Environment.Close needs explicit token drain waiting beyond existing dispatch/operation exclusion, and add callback error/panic race coverage.


## 2026-12-10 — owner-token admission race refinement

- In-flight reservations now preserve the existing close policy: a Host retain callback begun before `CloseAdmission` keeps `Done` open, but a lease returned after admission closes is converted to a tracked lease and returned with `ErrObjectReferenceOwnerClosed`. The clone transaction rolls it back; if rollback fails, the owner token continues to count the outstanding lease.
- The same helper wraps both token-aware and legacy `ObjectReferenceOwner` callbacks. Nil-lease and panic paths cancel their reservation.
- Added `TestOwnerTokenWaitsForInFlightRetainAcrossAdmissionClose`; updated the existing admission-race regression to expect the in-flight reservation count.
- Commits: `68c7d738`, `500c9db0`, `d6522be4`, `e56b9724`, `bb4fb1be`, `0c92fb15`, `f8ac1503`; devlog: `07d21e67`.
- No local test/race/vet/gofmt result is claimed.
- Next: verify all Environment clone call sites are protected by the intended dispatch/operation admission boundary; determine whether Environment.Close must explicitly wait on owner-token Done or can rely on existing lifecycle exclusion.


### Environment dispatch-boundary verification

- Traced every current `cloneEnvironmentOwnedObjectReferences` call path in `internal/interpreter/environment.go`: public declaration APIs acquire the Environment dispatch write lock before cloning; variable replacement acquires the owning Environment read lease before cloning.
- `Environment.Close` uses `dispatchMu.TryLock`, so it rejects teardown while those retain callbacks are in flight. Under these current call paths, no additional blocking wait on owner-token `Done` is required and would risk changing the established reentrant-close behavior.
- The token reservation remains necessary as a defensive runtime-level contract for direct `CloneOwnedObjectReferencesFor` callers and for correct accounting of callback races outside the Environment wrapper.


### Follow-up — Environment.Close observes in-flight owner-token work

- Found that `ObjectReferenceOwnerToken.Status` reported only fully active leases, while `CloseAdmission` and `Done` also counted in-flight retain reservations. Because `Environment.Close` uses Status for its final cleanup-pending decision, a token-aware integration invoking a direct clone outside the Environment dispatch wrapper could otherwise let Environment report completion too early.
- Changed Status to return total outstanding work (active leases + in-flight retain callbacks).
- Added `TestEnvironmentCloseWaitsForOwnerTokenRetainInFlight`: direct clone blocks in Host Retain, Environment.Close must remain pending, late acquisition is rolled back after admission closes, and a subsequent Close completes after the token drains.
- Commits: `d49772fc`, `f258aeed`, `9b04c9cc`, `0df5704c`, `78e4fc5f`; devlog: `7112f26f`.
- No local test/race/vet/gofmt result is claimed; CI validation remains outstanding.


## 2026-12-10 — Host Argument Lease panic(nil) recovery

- Audited Host ByRef argument lease acquisition/release and found remaining `recover() != nil` checks that could misclassify panic(nil) in legacy panicnil mode.
- `acquireHostArgumentLeases` now uses a completion flag and converts acquisition panic(nil) into `HostArgumentLeaseAcquirePanicError`, preserving cleanup of previously acquired leases.
- `callHostLeaseRelease`, `safeHostErrorMessage`, and `safeHostPanicMessage` now use completion flags so release/diagnostic callback panic(nil) cannot be mistaken for success.
- Added `TestHostArgumentLeaseReleasePanicNilRemainsRetryable` and `TestHostArgumentLeaseAcquirePanicNilTransfersRollbackToContext`. The latter verifies a failed unwind remains in Context cleanup and succeeds after a later Close retry.
- Commits: `448a59bc`, `39b5b151`, `d6229e39`; devlog: `006ba8bb`.
- No local Go test/race/vet/gofmt result is claimed.
- Next: audit Class Instance lease release, explicit Dispose, Class_Terminate, and Context teardown for the same panic/error/retry ownership contract.


## 2026-12-10 — Class ByRef recovery panic(nil) safety

- Continued the panic(nil) audit into Class Instance ByRef compensation. `retryHostByRefCompensation` now uses a completion flag so a Host restore callback panic(nil) is recorded as a failed task instead of escaping the recovery boundary and leaving the recovery-active flag stuck.
- `acquireHostByRefRecoveryLease` and `releaseHostByRefRecoveryLease` now convert panic(nil) into typed callback errors, retaining retry state.
- Fixed `safeLifecyclePanicMessage` to call recover when its formatter callback panics.
- Added nil-panic acquisition/release tests and `TestHostByRefRecoveryPanicNilPreservesRetryableTask`.
- Commits: `aa86e493`, `5e418bcb`, `c4132933`; devlog: `9a53f07c`.
- No local Go test/race/vet/gofmt result is claimed.
- Next: audit Class_Terminate, field/environment cleanup, explicit Dispose re-entry, and reference lease state after partial teardown errors.


## 2026-12-10 — Class_Terminate panic(nil) and lifecycle formatter boundary

- Fixed `safeLifecyclePanicMessage`: the completion-flag fallback now actually calls `recover()` before returning its fallback diagnostic. Previously a hostile panic payload's `String()` panic could escape this formatter boundary.
- Added `TestSafeLifecyclePanicMessageContainsStringPanicNil`.
- Added `TestClassTerminatePanicNilIsReportedOnceAndDoesNotSkipCleanup`: verifies the Class_Terminate panic is reported, instance cleanup and unregister still complete, and repeated ReleaseObject does not rerun Class_Terminate.
- Commits: `62983069`, `2da16522`, `b0617cfe`; devlog: `e0af28cd`.
- No local Go test/race/vet/gofmt result is claimed. Latest CI for `b0617cfe` was queued when checked; earlier jobs had failed without step details sufficient to diagnose.
- Follow-up: retrieve actionable CI logs and continue WithEvents/reference-lease/Context.Close disposal audit. Review Host invocation panic recovery separately, preserving all existing early returns.


## 2026-12-10 — WithEvents callback panic(nil) containment

- Found two remaining event callback boundaries in `events.go` using `recover() != nil`: external Host event callbacks and internal VBA event handlers. Both now use completion flags and convert panic(nil) to ordinary callback errors.
- The temporary previous-source hold release during WithEvents replacement now uses a completion flag; panic(nil) is retained as pending object cleanup on the field variable instead of being treated as successful release.
- Added `with_events_panic_nil_test.go`: external callback and VBA event handler panic(nil) containment, plus preservation of ordinary returned errors.
- Commits: `4df3b323`, `d58e5c07`, `e5b4edea`; devlog: `f4f1b039`.
- No local Go test/race/vet/gofmt result is claimed.
- Follow-up: add an integration regression for a previous WithEvents source hold whose owned-reference close panics(nil); continue Context.Close dependency audit and search remaining interpreter callback recover boundaries.


## 2026-12-10 — Host member argument panic(nil) cleanup

- Continued scanning beyond events.go and found Host member argument preparation still used `recover() != nil` around temporary owned Variants.
- Replaced the guard with `argumentEvaluationCompleted`. Every ordinary early-return path marks completion before its existing explicit cleanup; a real panic, including panic(nil), closes all already-evaluated argument Variants and re-panics. Ownership transfer to `invokeHostMemberCall` remains unchanged.
- Commit: `d098ddb5`; devlog: `3b456a50`.
- Follow-up: add an integration regression with a later argument expression panicking after an earlier argument acquired an owned object reference.
- No local Go test/race/vet/gofmt result is claimed. Latest Actions run `48428174396` was queued when checked; preceding jobs failed and their log downloads returned 404 (missing log blob), so no source-level diagnosis is available.


## 2026-12-10 — Class Host ByRef invocation panic(nil) preservation

- Audited the Host class ByRef transaction and found its lease-release defer used `recover()` without a completion marker. Under `GODEBUG=panicnil=1`, this could swallow a nil panic.
- Extracted the invocation body behind `invokeHostMemberBodySafely`, which reports panic occurrence independently of the panic payload. The outer transaction still owns lease release and preserves the existing `HostArgumentInvocationPanicError` + retryable cleanup-error behavior.
- Added `TestHostClassInvocationPreservesPanicNilWhenLeaseReleaseAlsoFails`; it verifies the panic remains visible, the cleanup failure is attached, and Context.Close retries the lease.
- Commits: `65c70cff`, `7cbc5c99`, `c63620c1`; devlog: `67ccb282`.
- No local Go test/race/vet/gofmt result is claimed. Actions run `48428375939` failed with empty job-step arrays; log retrieval returned 404, so the cause is not established.
- Follow-up: add a panic(nil) case without lease-release failure and continue auditing callback recovery sites; investigate the Actions runner/job initialization failures.

## 2026-12-10 — next Runtime ownership propagation regression

- Added nested-tree coverage in `internal/runtime/object_reference_owner_test.go`: two independently owned objects at different depths of one Variant Array must both receive the exact same receiving `ObjectReferenceOwnerToken`.
- The test also checks aggregate active-lease accounting and exactly-once release of both nested references.
- Commit: `762f9249fdceb9054f777acd03e182834f8610fd`.
- No local test/race/vet/gofmt result is claimed. Check Actions for this commit and require readable diagnostics before treating the regression as passing.
- Next: move from generic runtime token propagation to interpreter integration coverage for typed class instances crossing Environment boundaries; distinguish Environment-owned leases from the class instance's own reference count and preserve retryable disposal.

## 2026-12-10 — nested Variant owner-admission rollback

- Added `TestNestedCloneRollsBackEarlierLeasesWhenOwnerAdmissionCloses` in `internal/runtime/object_reference_owner_test.go`.
- The test pauses the second nested owner retain after the first lease is acquired, closes the receiving token's admission, and resumes the in-flight retain.
- It asserts that the rejected in-flight lease and the earlier acquired lease are both released, the clone returns `ErrObjectReferenceOwnerClosed`, and the token drains to closed with zero active leases.
- Commit: `bf55bec18fdaae32cb4c877b8b3ae99230be6633`.
- No local test/race/vet/gofmt result is claimed. The latest Actions diagnostics must be inspected before this regression is considered verified.
- Next: add interpreter-level coverage for a real typed Class instance assigned into a second Environment, then close the receiving Environment before the source Context. Verify exact instance identity, independent reference accounting, and retryable final disposal; do not change production lifecycle code until this contract is demonstrated by a failing test.

## 2026-12-10 — interpreter Class ownership across Environment boundary

- Added `TestClassInstanceReferenceSurvivesIndependentEnvironmentClose` in `internal/interpreter/class_lifecycle_test.go`.
- This is the first real interpreter-level cross-Environment ownership test: a source EvaluationContext creates a Class instance; a separate Environment declares a variable containing that object; the test checks identical object identity, one additional class reference, independent receiver teardown, and exactly-once `Class_Terminate` only after the source reference is released.
- Code commits: `eea21160`, `ccfaf8c2`; development status commit: `32308db7`.
- No local test/race/vet/gofmt result is claimed. Inspect CI jobs and logs before treating this test as passing.
- Next: expand the matrix to assignment replacement and receiver-close failure/retry, then test two independent receiving Environments and teardown order permutations. Preserve the separation between Environment owner-token lease accounting and classInstance.references.
### Fixture correction — actual source Environment lease

- Corrected the cross-Environment integration fixture so the source Context owns the original instance through a declared VBA variable (Set source = New ...). The receiving Environment clones the borrowed object value into its own independently leased cell; receiver teardown must leave the source lease alive.
- The final source lease is released through Set source = Nothing, not EvaluationContext.ReleaseObject (which is an explicit disposal API rather than a normal variable-reference decrement).
- Correction commit: 31abf861; status note: f654ae8f.
- CI run 48430287201 again failed before reporting any job steps; logs are unavailable (null logs URL). A rerun was requested. No source-level test failure or passing result can be inferred.

## 2026-12-10 — two independent receivers and close-order permutations

- Added `TestClassInstanceReferenceSurvivesTwoReceivingEnvironmentsInEitherCloseOrder` in `internal/interpreter/class_lifecycle_test.go`.
- A source Context owns a VBA Class instance while two independent Environments each retain it. Subtests close left-first and right-first, asserting the reference count drops one at a time, the instance remains alive while any owner remains, and final source release runs `Class_Terminate` exactly once.
- Code commit: `aadd3418`; status commit: `24596622`.
- No local Go test/race/vet/gofmt result is claimed. Check CI diagnostics before considering the test verified.
- Next: exercise object-variable replacement (old instance release and new instance retention), then inject retryable `Class_Terminate` cleanup failure while two receiver leases remain. Avoid asserting unsynchronized internal state in parallel tests; use deterministic lifecycle barriers where concurrency is involved.

## 2026-12-10 — object variable replacement ownership

- Added `TestEnvironmentObjectAssignmentReleasesPreviousClassAndRetainsReplacement` in `internal/interpreter/class_lifecycle_test.go`.
- It checks `Environment.Assign("held", secondValue, ast.SetAssignment)` replaces the receiver's first Class object with a second one: the old receiver lease is released, the new one is retained, identity is preserved, and closing the receiver releases only its current lease.
- The source Context retains both objects until explicit `Set first = Nothing: Set second = Nothing`; both then dispose and `Class_Terminate` runs once per instance.
- Code commit: `f7383b47`; status commit: `a0f0109e`.
- Next: add a deterministic failure-injection test for previous-value Release failure after replacement commits. Verify the replacement remains visible, the old cleanup obligation remains attached, and Environment.Close retries it without replaying assignment or decrementing twice. Inspect existing flaky object-reference test doubles before introducing another helper.

## 2026-12-10 — committed replacement with retryable old-value cleanup

- Added `TestEnvironmentReplacementRetainsCommittedValueWhenPreviousTerminateFails` in `internal/interpreter/class_lifecycle_test.go`.
- Fixture: source Context creates two instances; receiver retains the first; source drops its first reference so receiver owns the old instance's final lease. The class's first `Class_Terminate` increments a counter and raises an error once.
- `receiver.Assign("held", secondValue, ast.SetAssignment)` must return an error marked `errAssignmentCommitted` and wrapping `ErrClassTerminateFailed`, while `held` already resolves to the second object.
- `receiver.Close()` retries disposal of the old value, must not replay its one-shot `Class_Terminate`, and releases only the receiver's lease on the replacement. The source's final release then disposes the replacement.
- Code commits: `f6e8c493`, assertion correction `c4b2e0dd`; status commit `7a0782c6`.
- Next: inspect this regression's CI and add a focused assertion for cleanup diagnostics / pending obligation counts if the public diagnostic API supports it. If the test exposes a mismatch, fix production cleanup accounting rather than weakening the contract.

## 2026-12-10 — pending cleanup counters and idempotent Close

- Extended `TestEnvironmentReplacementRetainsCommittedValueWhenPreviousTerminateFails` with direct same-package diagnostics checks.
- Before receiver teardown, the variable cell must hold one queued old-value cleanup and zero in-flight cleanup batches; its owner token must remain open with one outstanding replacement lease.
- After `receiver.Close()`, the old cleanup queue and in-flight count must be zero, `hasPendingCleanupObligations()` false, and the owner token closed with zero outstanding leases. A repeated Close must remain idempotent and must not recreate cleanup obligations.
- Test commit: `f5c2653c`; status commit: `25c12617`.
- Next: inspect CI. If these diagnostic assertions hold, test reentrant Release callbacks that append fresh cleanup while an older batch is detached, including FIFO retry order and no loss of newly appended work.

- Diagnostic accounting correction: before Close the owner token must report **two** outstanding leases (the retained failed old-value lease plus the currently stored replacement lease), not one. The regression now asserts 2 before teardown and 0 afterward. Corrected test commit: `f2bb9558`; status correction: `415c838e`.

## 2026-12-10 — reentrant variable cleanup registration

- Added a focused regression with a synthetic Host object-reference lease whose Release callback appends a fresh owned Variant to the same variable's pending cleanup queue.
- The first detached batch must finish without consuming or overwriting that new obligation. Diagnostics must show one queued item and zero in-flight items; the owner token must show one outstanding lease.
- A second retry must release the fresh obligation exactly once and return the queue/in-flight/outstanding counts to zero.
- Test commit: `543e9bda`; status commit: `50313784`.
- Next: extend this to mixed batches where an older obligation fails while a callback registers newer work; assert failed older entries remain ahead of new entries in retry storage and that reverse-release order remains deterministic.

## 2026-12-10 — O2.3 code commit CI observation

- Code/test commit `af8914c` triggered Actions run `48436291598`. Both Linux and Windows jobs completed as failure, but the jobs endpoint returned null steps and the steps endpoint returned empty arrays; no test command ran and no source-level diagnostic is available.
- Do not mark the foreign-owner implementation as verified. Next work should first complete the module/static Environment owner-identity audit and add end-to-end project-reference tests, then validate once a runner or local checkout is available.
## 2026-12-10 — Host ByRef stages own nested object references

- Audited `runtime.Variant.Clone()`: it deliberately clears `objectLease`, `objectOwned`, and `objectClose`. It is a borrowed value clone, not an independent object-reference owner.
- `hostProcedureStage` now creates a dedicated `ObjectReferenceOwnerToken` with no declaring-Context identity and acquires two independent owner-aware Variant trees for the original Host snapshot and current staged value. This keeps Class/Host object references alive during the VBA call and while rollback remains possible.
- Every successful ByRef write acquires a new owned tree before publication. The previous staged tree is retained in `retired` until invocation cleanup; failed alias publication releases the candidate immediately, retaining it for cleanup retry if Release fails.
- Invocation teardown closes owner admission and releases current, original, and retired Variant trees. Failed/panicking release is transferred to the EvaluationContext Host-lease cleanup queue for retry. Failed clone rollback handles are transferred to the existing clone-cleanup queue.
- Write-back and transaction staging continue to consume borrowed snapshots while the stage owner keeps the underlying objects alive.
- Tests added:
  - `TestHostProcedureStageOwnsNestedObjectReferencesUntilCleanup` covers an object nested inside an Array inside a UDT, including replacement and balanced owner lease counts.
  - `TestHostProcedureStageRetainsFailedObjectReleaseForContextRetry` injects a failed Release and verifies the context retry drains the owner token.
  - `TestHostProcedureStageReleasesCandidateWhenAliasPublicationFails` verifies a rejected candidate is released without changing the prior staged value or leaking a lease.
- Commits: `2437679`, `e8c0065`, `c2257ba`, `58c6cc9`, `59b4fcc`, `c74fe3c`, `7f234ba`, `a4e75ee`.
- Actions run `48442209512` failed with Go 1.23 and Windows jobs exposing `steps: null` and no logs. The latest test commit had no run returned at inspection. No local Go test/race/vet execution is available; no pass is claimed.
- Remaining audit: validate actual `classInstance` foreign-owner pin behavior through end-to-end Host ByRef invocation (not only a token-aware fake), ensure transaction/legacy adapters retain values they commit, and test panic during release plus repeated invocation teardown. Keep the Office kernel boundary unchanged.

### CI recheck — Host ByRef object ownership

- Latest code/test commit `a4e75ee` triggered run `48442307868`; latest documentation commit `946c517` triggered run `48442452188`.
- Run `48442452188` reports both Go 1.23 and Windows native Automation jobs failed, but both return `steps: null` and `logs_url: null`. This does not identify a compile/test failure or a successful test execution.
- Do not mark the new ownership tests as passing. Next step remains a real `classInstance` Host ByRef integration test plus adapter write ownership audit.

## 2026-12-10 — real Class instance in Host ByRef stage

- Added `TestHostProcedureStagePinsRealClassInstanceUntilCleanup` in `internal/interpreter/host_procedure_class_ownership_test.go`.
- Unlike the existing synthetic object-owner tests, this fixture constructs an actual VBA `classInstance`, initializes a Host ByRef stage in a separate receiving Context, and checks that the stage's original/current snapshots create two foreign-owner leases.
- The test releases the caller's original object reference while both stage leases remain, verifies the source Context refuses teardown with `ForeignClassOwnerReferencesError`, then drains the stage and retries source teardown.
- Code/test commit: `fc8c06c35200165891da9850c78582c356f97fbf`.
- No CI run was returned for this commit at inspection. No local Go test, race, vet, or formatting result is claimed.
- Next: inspect and strengthen the real-Class integration around replacement/rollback and full `InvokePublicProcedureWithHostArguments` rather than stopping at direct stage construction. Then audit whether legacy `ArgumentReference.Write` and transaction `Commit` retain committed object-bearing Variants independently of the invocation stage.

## 2026-12-10 — real Class replacement and rejected-publication rollback

- Expanded `TestHostProcedureStagePinsRealClassInstanceUntilCleanup` to construct two actual `classInstance` values and replace the staged value through `assignAndPublish`.
- Added a busy alias-sibling failure before the successful replacement. The rejected candidate must release its temporary owner lease and leave the original stage unchanged.
- Assertions cover: rejected candidate returns `ErrVariableBusy`; candidate's reference count returns to caller-only; successful replacement keeps both old snapshots alive in `retired`/original and gives the replacement its current-stage lease; caller releases do not dispose either instance; source Context.Close remains blocked until all three foreign leases drain; a later Close disposes both instances.
- Commits: `5ad1338` (real Class replacement), `8459ca5` (rejected publication rollback), `1c35e62` (fixture avoids an unrelated borrowed object).
- Go workflow run `48443607517` was queued at inspection. No test result is claimed until the job completes and its logs are inspected.
- Next: add a full `InvokePublicProcedureWithHostArguments` path using a real Class value, then test adapter transaction commit/rollback ownership. Do not infer successful Host persistence from stage ownership alone.
- CI result recheck: Go workflow run `48443607517` completed with both Go 1.23 and Windows native Automation jobs marked failed, but each job returned `steps: null` and `logs_url: null`. This provides no actionable compiler or test failure detail; do not claim tests passed or attribute the failure to this test.

## 2026-12-10 — end-to-end Host ByRef Class commit

- Added `TestInvokePublicProcedureWithHostArgumentsRetainsCommittedClassValue` to exercise the public Host invocation entry point with a real VBA `classInstance`, rather than directly constructing a stage.
- The fixture's Host adapter owns object-bearing storage through a long-lived `ObjectReferenceOwnerToken`. Its `Write` clones the incoming Variant into adapter ownership before releasing the prior stored value, modeling the ownership obligation of a persistent Host destination.
- A public Standard Module procedure replaces a Variant ByRef argument with `New HostClassAfter`. The test verifies the prior Class is released, the committed replacement remains alive after invocation-stage cleanup, Context.Close is blocked while Host storage owns it, and final Host release allows Context.Close to dispose it.
- Code commits: `0217ef4`, `889f1ac`, `e4c4506`, `98ccb2f`, `7ffb77d`.
- No workflow run was returned for the latest test commit at inspection. No local Go test, race, vet, or formatting result is claimed.
- Next: add a real Class-valued Host transaction coordinator fixture to cover Begin/Read/Stage/Commit/Close and Rollback, including retention of committed values beyond invocation cleanup and release of uncommitted staged values. The legacy adapter fixture is a model of the Host ownership contract, not proof that every external adapter follows it.

## 2026-12-10 — real Class ownership through Host transaction Commit and Rollback

- Added a transactional Host adapter fixture in `internal/interpreter/host_procedure_class_ownership_test.go`. Transaction-local staged Variants are cloned into a transaction owner; Commit clones the staged object into persistent Host storage before transaction Close releases its temporary ownership.
- Added `TestInvokePublicProcedureWithHostTransactionCommitsClassOwnership`: a real Class instance assigned through Variant ByRef survives Commit, transaction Close, and invocation-stage cleanup because persistent Host storage retains its own lease. Context.Close remains blocked until Host storage releases the committed object.
- Added `TestInvokePublicProcedureWithHostTransactionRollsBackClassReplacement`: a procedure stages a replacement and then fails; Rollback leaves the original Host Class unchanged and the transaction lifecycle is checked as Begin/Commit/Rollback/Close = 1/0/1/1.
- Code commits: `a35c6f1` (transaction Commit ownership), `aeb3be7` (transaction Rollback ownership).
- Workflow `48444070830` completed with both Go 1.23 and Windows native Automation jobs marked failed, but both returned `steps: null` and `logs_url: null`; no actionable test output is available. A local checkout/test attempt was also blocked because the execution environment could not resolve `github.com`. No tests, race detector, vet, or gofmt run is claimed.
- Next: inspect and strengthen transaction failure paths (Stage failure, Commit failure, Rollback failure, Close retry) with real Class values; in particular verify that failed transaction cleanup retains staged object leases until retry rather than dropping ownership.

## 2026-12-10 — real Class transaction failure retention and commit outcomes

- Extended the real-Class Host transaction fixture to model Stage, Commit, Rollback, and Close failures without discarding retained staged values prematurely.
- Added `TestHostTransactionRetainsRealClassUntilFailedCleanupRetry`: Stage retains a real replacement Class and then returns an error; Rollback fails while preserving staged ownership; the first Close fails; the transaction cleanup callback remains registered; after the persistent Host storage releases the original Class, `EvaluationContext.Close` retries transaction Close and releases the staged Class.
- Added `TestHostTransactionDefinitiveCommitFailureReleasesStagedClass`: a definitive Commit rejection does not publish the candidate, does not issue Rollback after the terminal Commit attempt, and releases the staged candidate through Close while persistent Host storage continues to own the original Class.
- Added `TestHostTransactionUnknownCommitOutcomeRetainsPublishedClass`: the adapter publishes into persistent Host storage and then returns `ErrHostArgumentCommitOutcomeUnknown`; no Rollback is issued, transaction Close releases only the transaction-local staging lease, and the persistent Host owner keeps the published Class alive until explicitly closed.
- Code commits: `a2d31fd` (failure-capable adapter fixture), `5c47d48` (rollback/Close retry with real Class), `0d93dfb` (disposal assertion correction), `317a766` (definitive Commit failure), `4d7e0ed` (formatting), `379e0ab` (unknown Commit outcome).
- Workflow `48444806720` failed both Go 1.23 jobs, but the GitHub job API returned empty steps and the log download endpoint returned 404. No compiler/test diagnostics are available. No local Go test, race, vet, or gofmt result is claimed.
- Next: test Host adapter panic paths after retaining staged real Class values; verify the context cleanup registry preserves the exact transaction handle across multiple consecutive failed Close retries; then obtain a working repository checkout and run go test, race, vet, and gofmt.
- Added `TestHostTransactionPartialBeginRetainsRealClassUntilCloseRetry`: Begin acquires a real Class lease and returns both a transaction handle and an error; the interpreter skips Rollback for the partially opened transaction, attempts Close once, retains the exact handle after Close failure, and releases the Class only when Context.Close retries successfully.
- Additional code commit: `8acd88b` (partial Begin cleanup with real Class).
- Workflow `48444924382` for the unknown-Commit test and `48445097355` for the partial-Begin test both completed as Failed; their job payloads again contain empty steps and no downloadable logs. No test result is inferred from those runs.

## 2026-12-10 — Host transaction panic and repeated cleanup retry

- Added `TestHostTransactionStagePanicReleasesRetainedRealClass`: the adapter retains a real replacement Class and then panics in Stage; the interpreter converts the panic to an error, performs Rollback/Close, releases the staged Class, and leaves persistent Host storage on the original Class.
- Extended `TestHostTransactionRetainsRealClassUntilFailedCleanupRetry` to force two consecutive Close failures after the initial invocation failure. The first `EvaluationContext.Close` retry must retain the exact cleanup callback and Class lease; the second retry succeeds and only then disposes the staged Class and completes context teardown.
- Code commits: `d92a668` (Stage panic regression), `cd51f2b` (multi-retry fixture), `e03156d` (retry-cause assertion correction).
- Workflow `48445500513` failed both Go 1.23 jobs; job payloads again returned empty steps and no downloadable logs. These results do not establish whether compilation or tests failed. No local Go test, race, vet, or gofmt run is claimed.
- Next: add panic-after-retain cases for Rollback and Close; verify panic recovery preserves structured `HostArgumentTransactionOutcome` flags and error causes; then validate with a working Go toolchain/checkout.

## 2026-12-10 — Rollback/Close panic recovery with real Class leases

- Added `TestHostTransactionRollbackAndClosePanicsRetainRealClassForRetry`: VBA stages a real replacement Class and then fails; adapter Rollback panics before releasing the staged lease; adapter Close also panics on its first attempt. The test verifies both panic causes survive `errors.Is`, the structured `HostArgumentTransactionOutcome` reports RollbackFailed and unsuccessful Close, persistent Host storage remains unchanged, and Context.Close retries the same transaction handle to release the staged Class.
- The Host transaction ownership suite now contains ten real-Class integration tests covering normal publication, rollback, Stage errors/panics, Begin partial failure, definitive/unknown Commit outcomes, and repeated/panicking cleanup.
- Code commit: `f2cb923`.
- Workflow `48445650416` completed Failed; both Go 1.23 jobs again exposed no steps or downloadable logs. This does not provide compiler/test diagnostics. Local Go validation remains unavailable in this environment.
- Next: test Commit panic after Host publication and validate the exact structured outcome; audit the adapter contract for idempotent Close and partial Stage behavior; then run the package and repository suites on a functioning Go checkout.
- Added `TestHostTransactionCommitPanicAfterPublicationRetainsRealClass`: Commit publishes the replacement into persistent Host storage and then panics. The test verifies `ErrHostArgumentCommitOutcomeUnknown`, the panic cause, structured outcome flags, no Rollback, successful transaction Close, and persistent ownership of the published Class until Host storage is released.
- Code commit: `f3f3e21`. Workflow status was not yet available at the time this handoff entry was written.

## 2026-12-10 — retained transaction cleanup callback idempotence

- Added `TestHostTransactionCloseRetryCallbackIsIdempotent`: a real Class is held by a transaction owner; the initial adapter Close fails; the retained cleanup callback succeeds once; invoking that same callback again is a no-op. The test checks exactly two adapter Close calls (one failed initial attempt and one successful retry) and verifies the Class is released only after the successful retry.
- The real-Class Host transaction ownership test file now contains twelve tests. This addition validates the cleanup callback's own idempotence, in addition to the existing repeated `EvaluationContext.Close` retry coverage.
- Code commit: `64d590a`. Workflow `48446008344` completed Failed with empty job steps/logs, so it provides no actionable compiler or test diagnostics. No local Go test/race/vet/gofmt result is claimed.
- Next: test concurrent invocations of a retained cleanup callback if the cleanup registry permits concurrent execution; audit the registry's synchronization before adding concurrency assumptions. Continue mixed Variant/Array/UDT ownership coverage after checking the actual runtime value APIs.

## 2026-12-10 — Commit panic before publication remains outcome-unknown

- Added a pre-publication panic mode to the real-Class Host transaction fixture and `TestHostTransactionCommitPanicBeforePublicationIsStillUnknown`.
- The regression deliberately makes the adapter panic before writing the staged value. GoVBA still reports `ErrHostArgumentCommitOutcomeUnknown`, preserves the panic cause and structured outcome, does not call Rollback, and closes the transaction exactly once. The test adapter's original Host value remains published and the unpublished replacement is released by successful Close.
- This is intentionally conservative: the interpreter cannot infer the adapter's publication point from a panic. The adapter must provide an explicit definite error only when it can guarantee no publication; otherwise the outcome is unknown.
- Runtime contract audit confirmed the interface comments already require Commit to be terminal, forbid implicit Rollback after Commit invocation, require unknown-outcome errors when publication may have happened, and require a failed Close handle to remain valid for retry. No contract change was necessary in this batch.
- Code commit: `0d85055`. CI and local Go validation have not yet produced actionable results; no test pass is claimed.
- Next: extend real-Class ownership coverage to nested Array/UDT values through the Host transaction adapter, then validate the full package and race suite when a functioning runner is available.

## 2026-12-10 — Host transaction ownership for nested Array/UDT Class graphs

- Added `TestHostTransactionRollbackReleasesNestedArrayUDTClassOwnership`: two real interpreter Class instances are placed in a UDT, with one leaf nested through multiple Array levels. Host transaction Stage retains the complete graph; after caller references are released, both instances remain alive until Rollback and Close release the staged graph.
- Added `TestHostTransactionCommitRetainsNestedArrayUDTClassOwnership`: the same nested shape is staged and committed to persistent Host storage. Transaction Close must not dispose either Class while Host storage owns the committed graph; releasing Host storage then disposes both.
- These are adapter-boundary integration regressions, complementing existing runtime-only nested Array/UDT clone rollback tests. The interpreter Host ownership suite now contains fifteen tests.
- Code commit: `0fc6a2a`. Workflow `48446890794` completed Failed; job logs/steps still need inspection and no local test pass is claimed.
- Next: add failure-injection coverage for partial recursive retention and cleanup retry through the Host transaction fixture, then verify array metadata/array transaction paths preserve the same ownership invariants.

## 2026-12-10 — Nested Host object graph Close retry

- Added `TestHostTransactionNestedArrayUDTCommitSurvivesCloseRetry`.
- The test commits two real Class instances nested in UDT/Array values to persistent Host storage, injects a first transaction Close failure, and verifies both Class instances remain alive while the failed Close obligation is retried.
- The retained cleanup callback succeeds on retry and is idempotent on repeated invocation. Transaction Close is called exactly twice (initial failure plus successful retry); the committed Host value continues owning both Class instances until Host storage itself closes.
- The interpreter Host Class ownership suite now contains sixteen test functions. This is source-level coverage only; no local Go test result is available.
- Code commit: `9d2b313`. Workflow result will be checked separately; previous runs exposed no job steps/logs, so do not infer a code failure from a bare Failed conclusion.
- Next: exercise nested Array/UDT ownership with Host array transactions, including atomic value-plus-declaration-metadata staging and rollback.

## 2026-12-10 — Recursive Host object retention rollback atomicity

- Added `TestCloneOwnedObjectReferencesForRollsBackPartialArrayRetention` in `internal/interpreter/host_recursive_object_retention_atomicity_test.go`.
- The regression builds an ordered nested Array containing two real interpreter Class instances. The first leaf can be retained; the second leaf is deliberately disposed before cloning, forcing recursive retention to fail after an earlier acquisition.
- The test requires failed recursive retention to release every earlier lease: the owner must drain to zero outstanding references, and the first Class must return to its caller-only reference count rather than remain pinned.
- Code commit: `51e62bf`. This is source-level regression coverage only; no local Go test result is available.
- Latest Actions run observed before this entry: `48447166167` (Go 1.23) and Windows native Automation job both completed Failed with empty step arrays. This is not enough evidence to attribute the failure to compilation or test assertions; obtain actionable runner diagnostics before claiming CI validation.
- Next: extend the same ownership invariant through Host array property transactions, including value-plus-declaration-metadata atomicity and compensation failure; then run targeted package tests, race tests, and vet when execution diagnostics are available.

## 2026-12-10 — Nested UDT/Array partial-retention rollback

- Strengthened `TestCloneOwnedObjectReferencesForRollsBackPartialArrayRetention` to use a mixed object graph: outer Array → UDT field `A` → live Class, followed by UDT field `Nested` → nested Array default → already-disposed Class.
- UDT fields are traversed in stable ascending-name order, so the test deterministically acquires the first Class lease before the nested Array default rejects retention. It now covers the Array/UDT boundary rather than only nested Arrays.
- The regression verifies rollback drains the receiving owner to zero and restores the first Class to its caller-only reference count.
- Code commit: `56f4058`. Source-level test added; no passing test result is claimed because GitHub Actions jobs continue to terminate before exposing any steps or logs.
- Next: inspect and harden Host array metadata/value transaction boundaries, especially failure after Host publication and retryable compensation, then validate with a functioning Go 1.23 runner.

## 2026-12-10 — Host transaction scalar/array storage-shape exclusivity

- Strengthened the Runtime Host transaction contract: one canonical Host location may be staged in exactly one shape per transaction. Scalar `Stage` and array `StageArray` must reject cross-shape double staging in either order.
- Updated the contract test adapter to enforce the rule and added `TestHostTransactionContractRejectsScalarArrayDoubleStage`, covering scalar→array and array→scalar attempts and verifying rejected staging does not publish either representation.
- This closes a gap between the interpreter's Host ByRef alias-shape preflight and the public adapter transaction contract: adapters can no longer silently resolve an ambiguous storage identity by whichever staged map happens to publish last.
- Commits: `53c1a9e` (contract regression) and `61700ff` (runtime contract documentation).
- No Go test result is claimed; CI has not exposed actionable job steps/logs in recent runs.
- Next: inspect real transaction adapters and ensure they enforce this invariant at the public boundary, then add commit/rollback cleanup coverage for rejected mixed-shape staging.

## 2026-12-10 — Enforce staging-shape exclusivity at the public Host adapter

- Implemented the invariant in `publicHostArgumentTransactionAdapter`, not only in the Runtime contract test fixture. The adapter now tracks the first staging shape by canonical Host location identity and rejects a later scalar/array cross-shape write before calling the underlying Host adapter.
- Same-shape repeated staging remains supported for read-your-writes/update semantics. Once a shape is claimed, a failed staging callback does not permit switching shape; the transaction must be terminated through its normal rollback/close path.
- Added `TestPublicHostTransactionAdapterRejectsMixedStageShapes` for both scalar→array and array→scalar, asserting the rejected second write never reaches the underlying adapter.
- Public `HostArgumentTransaction` documentation now states the invariant. Commits: `02623fb` (adapter enforcement), `efdf031` (public contract), `3b2cea5` and `2234cb7` (adapter regression test and assertion correction).
- No test pass is claimed until Go 1.23 validation produces actionable runner output.
- Next: run the public bridge tests and full Go suite; then examine staging failures and adapter cleanup ownership, especially array values/metadata and nested object references.

## 2026-12-10 — Validate transactional Host array value/metadata pairs

- Closed a public adapter boundary gap: `ReadArray` previously validated metadata syntax but did not verify that the returned Variant was an array with matching allocation bounds and element declaration. It now calls `ArrayArgumentMetadata.ValidateValue` before returning the snapshot.
- `StageArray` now validates both metadata and the supplied array value before claiming the location's staging shape or invoking the underlying Host callback. Invalid caller input therefore neither reaches the adapter nor reserves the location's scalar/array staging shape.
- Added `TestPublicHostTransactionAdapterRejectsArraySnapshotMetadataMismatch` and `TestPublicHostTransactionAdapterRejectsArrayStageMetadataMismatch`. The latter also verifies a rejected invalid array does not prevent a subsequent valid scalar stage.
- Public contract documentation now describes validation at both boundaries. Commits: `1c2d8f0` (implementation), `86b0e1a` (tests), `b27d4eb` (contract docs).
- Tests have not yet been observed passing; CI runs continue to terminate without runner step output.
- Next: extend pair validation to nested Object/UDT element declarations and verify validation itself does not leak or retain object references; then add adapter tests for malformed array payloads and cleanup after failed staging.

## 2026-12-10 — Preserve transactional array shape after callback failure

- Added a regression for the public Host transaction adapter's failure semantics: once a valid `StageArray` callback is attempted, a callback error does not permit the same canonical location to switch to scalar `Stage`.
- The test also verifies that a retry using the original array shape remains allowed, and that the rejected cross-shape call never reaches the Host callback.
- This distinguishes invalid preflight input (which does not claim a shape) from a Host callback failure (which leaves transaction staging state uncertain and therefore keeps the original shape reservation).
- Commit: `7d80af7`.
- Latest CI run `48448412063` completed with both jobs failed, but GitHub returned no job steps and the log-download endpoint returned BlobNotFound. This is infrastructure/diagnostic evidence only; it does not establish whether compilation or tests failed.
- Next: obtain a usable Go 1.23 validation environment; continue auditing object-reference ownership on Host array snapshots and failed transaction staging.

## 2026-12-10 — Normalize invalid Host array metadata errors

- Public transactional array boundaries now consistently wrap malformed metadata and value/metadata mismatches with `ErrInvalidHostArgumentTransaction`. Previously, syntactically invalid metadata could escape as a raw runtime validation error, while value mismatches were classified as invalid Host transactions.
- Added `TestPublicHostTransactionAdapterClassifiesInvalidArrayMetadata` for both `ReadArray` and `StageArray`. It verifies malformed metadata is rejected before the underlying StageArray callback and does not reserve the location's scalar/array stage shape.
- Commits: `9339f2a` (classification) and `4c57b63` (regression test).
- Tests have not been run locally in this environment. CI diagnostics remain unreliable; do not claim a passing build until a run reports completed successful jobs.
- Next: inspect ownership/clone contracts for values returned from Host transaction snapshots, then add tests for nested Object/UDT arrays and mutation isolation across the public adapter boundary.

## 2026-12-10 — Verify Host array transaction snapshot isolation

- Added `TestPublicHostTransactionAdapterStageArrayPassesIsolatedSnapshot`: the Host callback deliberately mutates its received array and metadata; the caller's source array and declaration bounds remain unchanged.
- Added `TestPublicHostTransactionAdapterReadArrayReturnsIsolatedSnapshot`: the fake Host transaction returns shared backing data; mutating the adapter's returned array and metadata does not mutate the Host's source snapshot.
- These tests lock down the public adapter's copy boundary for nested array storage and metadata slices. Object references remain identity-preserving VBA references; the tests intentionally assert container isolation, not deep-cloning object identity.
- Commits: `cbb9f9d` (StageArray isolation) and `cfa82bb` (ReadArray isolation).
- No local test execution was available. CI must be checked before reporting validation.
- Next: add ownership-aware tests for ObjectKind elements and UDT/array nested object graphs, distinguishing identity-preserving object references from owned native-reference leases; do not indiscriminately duplicate ordinary Host object identity.

## 2026-12-10 — Lock ordinary Host object identity during owned cloning

- Added `internal/runtime/object_reference_transaction_host_identity_test.go`.
- The regression fixture places the same ordinary Host object in a direct UDT field, an array element, and a nested UDT field inside that array.
- `CloneOwnedObjectReferences` must preserve the exact Host object identity at every occurrence. Closing the resulting clone must not close, replace, or otherwise take ownership of an ordinary Host object that does not implement the native object-reference retention capability.
- This complements the existing tests that independently retain and release native/COM object-reference leases. It guards against treating every VBA Object Variant as a cloneable native reference.
- Commit: `104d450`.
- No local Go test execution is available in this session. Check CI before treating the regression as validated.
- Next: add a paired ownership test for an actual `ObjectReferenceOwner` nested beside ordinary Host objects, proving that only native retained references are released while ordinary Host identity remains intact through partial rollback and retry.

## 2026-12-10 — Mixed ordinary Host and native object rollback

- Added `internal/runtime/object_reference_transaction_mixed_host_native_test.go`.
- The UDT contains one ordinary Host object (which deliberately also exposes a `Close` method but does not implement `ObjectReferenceOwner`) and two occurrences of one native reference owner. Stable field ordering retains the first native occurrence, then the second returns a partial lease plus an error.
- The regression asserts rollback releases only the acquired native leases in reverse order, never calls `Close` on the ordinary Host object, preserves the partial failed-release obligation, and successfully retries only that outstanding native lease.
- Commits: `28e7558` (mixed graph test) and `2078936` (align retry assertion with the injected second-lease failure).
- No local Go test execution is available in this session. CI must be checked before reporting validation.
- Next: exercise the same mixed ownership boundary through an actual Host array transaction ReadArray/StageArray path, including cleanup after callback failure; avoid introducing implicit ownership of ordinary Host values.


## 2026-12-10 — Mixed Host/native Variant array ownership

- Latest code change: `772e96bb1e03304021917702c1fa6b0846655637` adds `TestCloneOwnedObjectReferencesMixedHostAndNativeArrayRollback`.
- It verifies array traversal preserves ordinary Host object identity and does not treat a Host object's `Close` method as ownership; only values implementing `ObjectReferenceOwner` acquire leases. Partial retain failure rolls back in reverse order and keeps only failed native release retryable.
- Documentation commits: `7c291b29b5ccf6232079fd0917a5efdc275b3fa3` (plan), `fbefedda02bfaed9cb6489f0bc434563be9f41ce` (status).
- Validation is pending: push workflow lookup returned no runs and no local Go execution was performed.
- Next complete slice: run focused/full/race/vet checks with actionable Go 1.23 logs; then add equivalent public Host array bridge tests for ReadArray/StageArray, including callback failure and cleanup retry. Preserve ordinary Host identity and release only explicit native leases.


## 2026-12-10 — Public Host array staging object identity

- Latest code commit: `274a9444ee3594ba47d71771732a3a5839fbcbc4`; added `TestPublicHostTransactionAdapterStageArrayPreservesOrdinaryHostObjectIdentity` in `host_argument_transaction_adapter_test.go`.
- This checks an ordinary closeable Host object nested in a Host-owned array: public StageArray callback receives the same object identity, callback mutation is isolated to the staged array snapshot, and no Host `Close` is called.
- Plan/status commits: `61bdba42953d56974e2f167d0559b5350829d763`, `0fababce2087052ba91e8b2080d6a5ca8a9021a0`.
- CI run `48450552305` failed in both Go 1.23 and Windows native Automation jobs. Job log download returned BlobNotFound; step summaries were empty. Root cause is unknown. Do not infer a compile failure or mark validation passed.
- Immediate next action: diagnose run `48450552305` using available Actions metadata/log access, fix the actual failure, then add the matching ReadArray object-identity/ownership test. Do not stack many more changes on an unverified failing base.


## 2026-12-10 — Public Host array ReadArray identity regression

- Latest code commit: `6dee02b315a15583b67b8cecbd9c6ce242bdadde`; added `TestPublicHostTransactionAdapterReadArrayPreservesOrdinaryHostObjectIdentity` in `host_argument_transaction_adapter_test.go`.
- Test contract: ReadArray returns a cloned array container but preserves the exact identity of an ordinary closeable Host object stored in an element; snapshot mutation does not mutate the Host source; no implicit Close is called.
- Plan/status commits: `c3ea800242a6fcfc9068f00288572ef063af4ecd`, `6db268b53a795484f63571a1a0cc84b02053fed3`.
- No CI run appeared for the new commit. To investigate prior failed workflow `48450552305`, re-ran failed jobs. Current queued job IDs: `148826934239` (Go 1.23), `148826934747` (Windows native Automation). Inspect their completion and logs before making more code changes.
- No local Go tests were run. Treat the new test as unverified until CI provides results.
- Next: classify and fix confirmed CI failure; then extend the public array bridge tests to native retained references, callback failure, and retryable cleanup.


## 2026-12-10 — CI failure classified as runner assignment failure

- Re-run attempt 2 for workflow `48450552305` failed both jobs in ~2 seconds, with no steps and `runner_id: 0`, empty `runner_name`: Go job `148826934239`, Windows job `148826934747`.
- This establishes that no GitHub Actions runner was assigned and no test/build step ran. The BlobNotFound log response is consistent with absent job logs. Do not treat this as a code regression or a passing test; code validation remains pending.
- Status update commit: `6ba658abb096f4e3c52f8116d79ead101ceb6d3d`.
- Next: resolve/await Actions runner availability and rerun on a job that actually starts; then inspect Go compile/test output. Continue public array bridge native-reference ownership tests only after validation infrastructure is actionable.


## 2026-12-10 — ReadArray now returns an owned native-reference snapshot

- `host_argument.go`: `publicHostArgumentTransactionAdapter.ReadArray` now calls `runtime.CloneOwnedObjectReferences(value.inner)` instead of `value.inner.Clone()`. The latter is a semantic copy that clears native object leases; it was insufficient for an independently lived transaction snapshot.
- Added `TestPublicHostTransactionAdapterReadArrayRetainsNativeObjectReferences` in `host_argument_transaction_adapter_test.go`. It asserts two independent leases exist after source construction + ReadArray, then snapshot close and source close each release exactly one.
- Implementation commit `f2ca068f27ecae35b73f04e96ddf76b26e0648d6`; test commit `367c66046ea9bcccd33d354e002df064e67acdf7`; plan commit `c7d40c1fad07a86751ed9f3eb3ebbc61e4315017`; status commit `5ce1810408285d5df8d3145056f9663ac1276459`.
- CI runs `48451964253` and `48452011798` both have `runner_id: 0`, empty runner names, zero steps, and ~2-second failure. No test ran; validation remains pending.
- Local Go execution is unavailable. Next: review StageArray callback ownership contract before changing it; test native owner behavior on callback success/failure and partial-release retry when the intended lifetime is established.


## 2026-12-10 — Scalar Stage ownership follow-up and CI dispatch recheck

- Re-read the default-branch implementation after the prior handoff. Confirmed `publicHostArgumentTransactionAdapter.Stage` now uses `runtime.CloneOwnedObjectReferences`, invokes the Host callback with the independently leased snapshot, closes the callback snapshot, and queues failed Release cleanup for retry before the underlying transaction Close. The implementation is present in `host_argument.go` (commit `efff113c`); the adjacent regression covers two failed Release attempts followed by successful retry before Host Close (test commit `cfa7c441`).
- Checked push workflow run `48456573650` for `efff113c`: both Go 1.23 and Windows Automation jobs failed immediately with `steps: null` and `logs_url: null`. No runner steps executed and no source-level diagnostic is available. Do not claim formatting, compilation, tests, race, or vet passed.
- Recomputed the current DEVELOPMENT_PLAN checkbox ratio from the default-branch file: 2377 completed / 3775 registered tasks = 62.97%. This is task-list delivery ratio only, not VBA compatibility.
- Ownership review boundary: the callback snapshot is owned by the adapter only for the synchronous Stage callback. A Host transaction that retains the staged Variant beyond callback return must acquire and own its own object-reference lease; the adapter closes its independent callback lease immediately after the callback. Next implementation audit: verify replacement/rollback of object-bearing values in the internal Host procedure Stage cell, including failed alias publication and retry, so discarded tentative Variants cannot leak or prematurely release native references. Add Class-reference, object-array, and UDT-nested object regressions before claiming lifecycle completeness.


## 2026-12-10 — Rejected Host Stage candidate Release retry regression

- Added `TestHostProcedureStageRetainsRejectedCandidateUntilReleaseRetry` to `internal/interpreter/host_procedure_transaction_alias_test.go`.
- Scenario: the stage owns original/current snapshots; a new object-bearing candidate is cloned for publication; alias publication is rejected because a sibling variable is busy; the candidate Release fails twice (once during rejection and once during stage teardown). The test asserts the prior staged object remains canonical, original snapshot leases are released, only the candidate lease remains outstanding, and EvaluationContext retry releases that lease exactly once.
- Test commits: `02337965f337bb5b77284697df91f781fe92a4a5`, followed by import correction `a2fbc59ee79e591f5ac2bd675c95e5c3b16b5d93`. Status/plan commits: `c7e574b3057f35fbd67c782979285f9ea9b20ea4`, `df1ae4c953e45fc84b256c8ddd88a9100c7cff42`.
- Workflow run `48457412175`: both Go 1.23 and Windows Automation jobs failed before any step (`steps: null`, no logs). Validation remains pending; no test/compile/race/vet pass is claimed.
- Current DEVELOPMENT_PLAN checklist ratio: 2381/3780 (62.99%); this is task registration progress, not VBA compatibility.
- Next: validate on an assigned runner. Then test object-bearing successful replacement cleanup failures and object-bearing arrays/UDT through full Host ByRef execution, preserving the same ownership distinction for ordinary Host objects.


## 2026-12-10 — Successful Host Stage replacement cleanup retry regression

- Added `TestHostProcedureStageRetriesFailedRetiredValueCleanupAfterSuccessfulReplacements` to `internal/interpreter/host_procedure_transaction_alias_test.go`.
- The test initializes an object-valued stage, successfully replaces it twice, then injects one Release failure for the retired first replacement. It verifies the latest replacement remains canonical; before teardown there are four owned leases (two initial snapshots plus two replacement generations); teardown releases the original and current snapshots while retaining only the failed retired lease; EvaluationContext retry then releases that lease exactly once. Re-closing already released values is safe because their lease close state is idempotent.
- Test commits: `28af3382ecb37c4f962b7fa4f50572e35bdc6a95`, `6b53642e316b23a02495082cf39ba6ac468f759a`, `64e7faa8be6145f4a261b384a63c6404b7a1683a`.
- No workflow run was visible immediately after the final commit. Go tests, race, vet, and Windows Automation remain unverified; do not claim success.
- Next: validate when a runner executes, then test mixed native and ordinary Host objects through public Host ByRef arrays/UDTs and StageArray callback success/failure cleanup.



## 2026-12-10 — Host transaction Read snapshot ownership fix

- Root cause: `publicHostArgumentTransactionAdapter.Read` and `ReadArray` return independently retained snapshots. The interpreter scope previously called `Variant.Clone()`, which deliberately strips native leases. The owned source was neither closed nor tracked, creating a native-reference leak.
- `hostArgumentTransactionScope.read/readArray` now preserve the transferred ownership values. `hostProcedureStage.initializeOwned` acquires its original/current copies, then tracks the transferred source and (for transactional arrays) the metadata element default in a source-snapshot list. Teardown releases stage generations first and the transferred source last.
- Initialization failure paths release the transferred source/default and queue failed cleanup. The invocation-level `transactionReadSnapshots` guard records values immediately after successful transaction reads, covering validation failures before the stage is registered. The guard runs after stage cleanup and relies on shared close states for idempotence; failed cleanup is retained for EvaluationContext retry.
- Regression: `TestHostProcedureStageClosesTransferredOwnedReadSnapshot` in `internal/interpreter/host_procedure_transaction_alias_test.go`. It checks 3 acquired leases (source + original/current stage copies) all close exactly once.
- Commits: implementation `81dbfa897ba267e9be6e5a6f88e0d0eb13525034`, `e135d877a8a3e470c5414f0512e9b3f572fd4f75`, `d6375188021b1412ce2ec4fd824db3d09a88d1c3`, `3e36d58c563d43bb4f44e2ca5414de59d0c8305a`, `4ada3650cd2d5e836b018a754e68e1a918b1da42`, `9a2b392c668cf0419778823b379b2fd21e6bd1d8`; test `b4a718101f553e435ff3250742663244bd9f71fa`.
- Workflow `48458934036` again has no executed steps or logs for Go 1.23/Windows jobs. Do not claim compile, test, race, or vet success.
- Next: test real Host transaction ReadArray values with native object elements and metadata defaults, especially validation failures and Release retry; then validate on an assigned runner.


- Contract clarification commit: `dbd46a5b9309fe7a9d0c4044ab3abb608d1d84fc` documents that Host transaction `Read` transfers the returned Variant's owned leases, while `ReadArray` transfers both the value leases and `ArrayArgumentMetadata.ElementDefault` leases. This makes the interpreter cleanup behavior explicit for third-party adapters.



## 2026-12-10 — Transactional ReadArray object-lease tests

- Added `ownedSnapshotArrayCoordinator` / `ownedSnapshotArrayTransaction` fixtures. Their `ReadArray` returns independently retained owned leases for both an object-bearing Variant array and its object-bearing metadata `ElementDefault`.
- `TestHostProcedureTransactionalReadArrayReleasesOwnedElementAndDefaultSnapshots` exercises the public Host ByRef array invocation and verifies four leases are released: source element, source metadata default, original stage element, and current stage element.
- `TestHostProcedureTransactionalReadArrayReleasesSnapshotsWhenMetadataValidationFails` deliberately returns bounds inconsistent with the preflight declaration. It verifies no Commit occurs and the two transferred source leases are still released despite rejection before Stage initialization.
- Commits: `1843442f17ad62e587c71cf44cfa416e98e16028`, `fde16ff4152ce5aa8d12e26a6fa940f73bcb6155`, `c4bccc0bbf6e0f76e6941a00428e2b569c7a9d70`.
- Workflow `48459609458` again reports both Go 1.23 and Windows Automation failures with no executed steps/logs. Do not claim compilation or test success.
- Next: add failure injection to the ReadArray element and metadata-default Release paths, verify retry, then test StageArray failure/partial staging and nested UDT/object-array ownership.


- Additional retry regression: `TestHostProcedureTransactionalReadArrayRetriesFailedObjectLeaseReleaseOnContextClose` injects three consecutive Release failures during teardown, leaving two stage-owned leases pending after the invocation-level snapshot safety net closes the transferred source snapshots. `EvaluationContext.Close` retries the retained obligation and reaches zero outstanding leases. Commit: `7c026107e4ecd7c8e81b9787ac47ca32b8feb066`.

CI follow-up for latest main commit `361708c712b8ff5c6ea88a6489ae7097f5d2fbf5`: Go workflow run `48463723800` completed with failure for both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)`. Both jobs again expose `steps: null` and `logs_url: null`; fetching job logs returns `BlobNotFound`. This is not actionable evidence of a source-code test failure or a passing test. Local clone/test remains blocked by DNS resolution failure for github.com.


## 2026-12-10 — Variant UTF-16 empty-payload clone preservation

- Fixed `Variant.Clone` to use the shared `cloneUTF16Units` helper instead of `append([]uint16(nil), ...)`. This preserves allocated-empty versus nil UTF-16 payload shape while still detaching storage.
- Added `TestVariantClonePreservesAllocatedEmptyUTF16String`.
- Commits: `5a5a20b` (runtime fix), `e118941` (regression test).
- GitHub Actions run `48539483927` failed with both Go 1.23 jobs returning `steps: null`, no logs URL, and no downloadable logs. No test, formatting, race, vet, or Windows Automation pass is claimed.
- Next: audit direct UTF-16 payload copies and add nested Variant array/UDT clone shape regressions; then resume the cross-project Class ownership workstream after the clone ownership invariants are covered.


## 2026-12-10 — UTF-16 constructor/accessor shape preservation

- Follow-up audit found two more append-copy paths that collapsed allocated-empty UTF-16 slices: `StringFromUTF16` and `Variant.TextUTF16`. Both now use `cloneUTF16Units`.
- Added tests for allocated-empty input preservation and independent accessor snapshots.
- Commits: `93130d6` (runtime fix), `a574ebb` (tests).
- Detailed record: `docs/DEVLOG_2026-12-10_UTF16_EMPTY_BOUNDARIES.md`.
- CI run `48539601913` is still non-diagnostic: both Go 1.23 jobs failed with `steps: null` and no downloadable logs. No test pass is claimed.
- Next: cover nil/allocated-empty semantics across BSTR and nested SAFEARRAY round trips, then resume cross-project Class ownership and Host Ledger persistence.


## 2026-12-10 — UTF-16 BSTR and nested SAFEARRAY boundary coverage

- Added `TestAutomationBSTRAndSafeArrayPreserveAllocatedEmptyUTF16Payload` covering allocated-empty UTF-16 through Variant→Automation BSTR conversion, owned Automation clone, Automation→Variant decode, and nested SAFEARRAY BSTR round trip.
- Commits: `4d92da5` (BSTR/SAFEARRAY regression tests), `95c41f3` (boundary audit record), `9c54a65` (handoff update).
- Earlier runtime fixes in this continuation: `93130d6` updates `StringFromUTF16` and `TextUTF16` to use `cloneUTF16Units`; `a574ebb` adds constructor/accessor regressions.
- GitHub Actions has not yet returned a run for the latest test commit. Prior runs remain failed/non-diagnostic with `steps: null`; do not claim tests pass.
- Next: audit UDT field cloning and any remaining UTF-16 copy sites, then resume the P10 cross-project Class ownership/Host Ledger work.


## 2026-12-10 — multiple receiving Context Class ownership

- Added a two-consumer regression proving each receiving EvaluationContext holds an independent foreign Class owner pin. The declaring Context remains blocked after the first receiver closes and succeeds only after the second releases.
- Test: `TestMultipleReceivingContextsReleaseForeignClassOwnershipIndependently` in `internal/interpreter/foreign_class_owner_test.go`.
- Commits: `53afbad` (initial regression), `f6ae253` (gofmt-clean rewrite), plus `DEVLOG_2026-12-10_MULTI_CONTEXT_CLASS_OWNERSHIP.md`.
- No workflow run was returned for the test commit at inspection time. Existing CI failure diagnostics remain incomplete; no test pass is claimed.
- Next: add a deterministic retain-vs-owner-Close race test at the Context boundary, then inspect Host Ledger transaction recovery and cross-process idempotency.

- Added `TestForeignClassRetainRacingDeclaringContextCloseHasLinearizedOutcome` (32 synchronized iterations): only admitted-retain/Close-blocked or Close-wins/retain-rejected outcomes are accepted. Commit: `15e7b8f`.


## 2026-12-10 — Host transaction Unknown evidence consistency

- Found a durable-record invariant gap: Unknown could carry both `CommitDecisionRecorded=true` and abort evidence, contradicting the irreversible commit-decision rule.
- Fixed both durable registry-record validation and adapter recovery-resolution validation. Unknown permits complete abort evidence only before a commit decision; partial evidence and commit+abort combinations are rejected.
- Added validation/marshal/unmarshal regression coverage. Commits: `2ac87a2` (durable validator), `04360ef` (test), `a0c7a63` (recovery validator), `07184b2` (fixture operation ID correction).
- Detailed record: `docs/DEVLOG_2026-12-10_HOST_TRANSACTION_UNKNOWN_EVIDENCE.md`.
- CI remains non-diagnostic; do not claim tests passed.
- Next: audit fenced registry transition semantics and stale recovery worker races, especially the atomic relationship between epoch advancement and state transitions.


## 2026-12-10 — Registry fencing owner handoff regression

- Added `TestMemoryHostArgumentTransactionRegistryFencingEpochHandoffRejectsOldOwner`.
- The test advances a Prepared operation to CommitDecided under epoch 1, publishes epoch 2, then proves epoch 1 cannot publish Committed metadata or resolve Unknown as Aborted with evidence. It verifies the record remains CommitDecided at epoch 2 and that the successor can complete the commit.
- Commit: `5228221`. Detailed record: `docs/DEVLOG_2026-12-10_REGISTRY_FENCING_HANDOFF.md`.
- This covers Registry fencing only; Host mutation/publication still requires atomic token+epoch validation at the Host boundary.
- CI has not been verified green; inspect diagnostics before claiming success.
- Next: exercise real concurrent epoch-1 and epoch-2 transition attempts, then inspect WAL/file-backed registry implementations for exact parity with the in-memory fenced state machine.


## 2026-12-10 — WAL compact/reopen fencing high-water

- Added `TestWALRegistryCompactCheckpointPreservesFencingEpochHighWater` in `host_argument_transaction_registry_wal_adapter_test.go`.
- The test records CommitDecided at epoch 7, advances the owner high-water mark to epoch 9, compacts to Snapshot v2, closes/reopens, rejects the epoch-7 commit, and permits epoch 9 to publish the result.
- Commit: `84d28ff`. Detailed record: `docs/DEVLOG_2026-12-10_WAL_COMPACT_FENCING.md`.
- This verifies Registry snapshot durability; it does not substitute for atomic token+epoch enforcement at the Host side-effect boundary.
- Next: add crash-window coverage for compact snapshot publication/truncation while a fenced transition exists, then verify standard checkpoint and snapshot-v2 baseline extension preserve the epoch high-water marker.


## 2026-12-10 — WAL partial-truncation fencing recovery

- Added `TestWALRegistryCompactPartialTruncateFailurePreservesFencingEpoch` in `host_argument_transaction_registry_wal_adapter_test.go`.
- The test persists CommitDecided at epoch 7, advances to epoch 9, publishes a compact snapshot, then injects a truncate failure leaving a one-byte WAL residue. After close/reopen, epoch 9 remains authoritative, epoch 7 is rejected, and epoch 9 completes the commit.
- Test commit: `e2a825c`. Detailed record: `docs/DEVLOG_2026-12-10_WAL_PARTIAL_TRUNCATE_FENCING.md`.
- This is Registry crash-replay coverage, not proof of atomic Host-side token+epoch validation.
- Next: add a concurrent fenced transition race against a WAL-backed Registry using independent handles, then verify standard Checkpoint's fencing persistence semantics and run diagnostics when CI exposes logs.


## 2026-12-10 — concurrent WAL Registry handle fencing

- Added `TestWALRegistryConcurrentHandlesFenceStaleRecoveryOwner`: two independently opened handles share one WAL; after epoch 2 is published while the first handle retains stale cached epoch 1, both owners race to perform Prepared -> CommitDecided. Epoch 1 must be rejected, epoch 2 succeeds, and the old handle refreshes to epoch 2.
- Test commit: `d592072`. Detailed record: `docs/DEVLOG_2026-12-10_WAL_CONCURRENT_FENCING.md`.
- This is in-process multi-handle concurrency coverage, not cross-process or Host-side-effect atomicity proof.
- Next: inspect standard full-history Checkpoint and Snapshot v2 baseline-extension behavior with fenced records, then expand to subprocess-level writer-lease takeover tests if the lease lifecycle permits deterministic coverage.


## 2026-12-10 — repeated Snapshot v2 compaction fencing

- Added `TestWALRegistryRepeatedCompactPreservesFencingEpochHighWater`: operation reaches CommitDecided at epoch 7, is compacted, receives epoch 9 in the post-baseline WAL tail, is compacted a second time through baseline extension, then is reopened. Epoch 9 and commit-decision evidence must survive; epoch 7 is rejected and epoch 9 can commit.
- Test commit: `dd93510`. Detailed record: `docs/DEVLOG_2026-12-10_WAL_REPEATED_COMPACT_FENCING.md`.
- This adds the missing integration case where a fencing high-water change happens between two Snapshot v2 compactions. It does not prove cross-process fencing or Host side-effect atomicity.
- Next: exercise the same repeated-compaction scenario with partial truncation during the second compact and validate recovery from both old-tail overlap and a partially truncated tail.


## 2026-12-10 — repeated Compact partial-truncation recovery

- Added `TestWALRegistryRepeatedCompactPartialTruncateRecoversSnapshotAndOverlappingTail`: after a first compact baseline at sequence 3, epoch 9 and a second operation form a two-event tail. A second compact publishes baseline sequence 5; the test then restores only the first complete old-tail frame to model interrupted truncation. Reopen must accept the overlap, trust the new snapshot (including the second operation), preserve epoch 9, reject epoch 7, and allow epoch 9 to commit.
- Test commits: `5e31b80` (test body), `ae1abd2` (missing os import).
- Detailed record: `docs/DEVLOG_2026-12-10_WAL_REPEATED_COMPACT_PARTIAL_RECOVERY.md`.
- This is a deterministic on-disk image simulation, not a subprocess power-loss test or Host side-effect atomicity proof.
- Next: verify the WAL snapshot recovery branch explicitly distinguishes valid prior-baseline overlap from corrupt divergent overlap; add adversarial mutation cases for a matching sequence with changed record and a truncated/corrupt overlap frame.


# Host-side atomic mutation fencing entry points

Date: 2026-12-10

- Added `host_argument_transaction_mutation_fencing.go` with explicit fenced single-mutation and batch reconciliation entry points.
- The wrapper reuses the existing `HostArgumentTransactionLeaseFencedMutationAdapter` interface from `host_argument_transaction_mutation_executor.go`; it passes the lease token and epoch to `ApplyMutationWithLease` and exposes `FencingEpoch()` to the receipt reconciler.
- Added `host_argument_transaction_mutation_fencing_test.go` with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. It pauses epoch 1 after observing ExpectedBefore, advances ownership to epoch 2, changes Host state to an external third value, allows epoch 2 to persist Conflict, and resumes epoch 1. The test Host serializes fence validation and compare/apply under one mutex.
- Commits: `c486486`, `7010583`, `707fafd`, `a259c5a`, `641d40b`, `507c57c`, `5d066d4`, `674a638`.
- Validation is pending. Actions run `48562434114` failed with both jobs reporting no steps/logs; no run was returned for final commit `674a638bffea42ff382f0e874dac244a73224cfb` at inspection time. No test pass is claimed.
- Important boundary: the test adapter is an in-memory contract model, not evidence that a production Office Host persists fencing atomically. Legacy adapters remain callable through the legacy API and must not be treated as lease-fenced.
- Next: wire the production Host adapter to the strict lease-fenced interface; persist accepted epoch/token and mutation result atomically with the Host side effect; test crash after Host commit but before receipt publication; then run subprocess and Windows Automation tests.

- Added `TestFencedMutationAppliesOnceForCurrentHostOwner` to cover successful epoch-current compare/apply and same-owner retry without a duplicate write.

- Added `NewHostArgumentTransactionMutationFence` to derive the token/epoch pair from one acquired lease and fail closed when either provider is absent; both fencing tests now use this constructor.

- Latest checked test commit: `81be616755cb0a02f3ceb4ee0ce3bd944d63cc42`. Actions Run `48563260350` completed Failure on both jobs, but each job had `steps=null` and no log URL; log retrieval returned BlobNotFound. Treat validation as blocked by runner/log infrastructure, not as a confirmed code test failure.

- Checklist snapshot from the current `docs/DEVELOPMENT_PLAN.md`: 2,401 / 3,813 = 62.97% task completion. This is checklist delivery progress only, not a VBA/Office compatibility percentage.
- Latest docs commit Actions Run `48563415423` also completed Failure before any steps on both Go and Windows jobs; job logs are unavailable (BlobNotFound).


# Recovery coordinator fencing consolidation

Date: 2026-12-10

- `host_argument_transaction_mutation_batch_coordinator.go` now derives lease proof with `NewHostArgumentTransactionMutationFence` and reuses `hostArgumentTransactionFencedMutationAdapter` from `host_argument_transaction_mutation_fencing.go`. The duplicate coordinator-only adapter was removed.
- The lease integration regression now asserts a non-empty token reaches the Host adapter and is retained with epoch 1. A separate test rejects a different token at the same accepted epoch.
- Commits: `6c2e1d3`, `5054b2f`, `e82c0d6`, `8cadcac`, `4df31cc`.
- No Actions run was returned for the inspected final code commit; do not claim test or compile success.
- Next: validate the focused test set and full suite when Actions runner is available; then implement a real Host-owned durable transaction for accepted token/epoch + compare-and-apply + idempotency receipt. The in-memory test adapter is contract coverage only, not production proof.

- Updated checklist snapshot after coordinator fencing work: 2,405 completed / 3,820 total = 62.96%. This is task-checklist completion only, not VBA or Office compatibility.


# Reusable atomic Host mutation adapter

Date: 2026-12-10

- Added `HostArgumentTransactionAtomicMutationStore` and `HostArgumentTransactionAtomicMutationAdapter` in `host_argument_transaction_mutation_fencing.go`. The adapter derives the stable idempotency key, validates fence/request/mutation inputs, and delegates to a Host-owned atomic transaction.
- Store contract requires token ownership validation, durable epoch high-water, idempotency lookup/recording, expected-state comparison, and side effect/conflict to commit atomically. The GoVBA adapter itself does not claim to implement that storage transaction.
- Added `host_argument_transaction_mutation_atomic_adapter_test.go` covering stable key and exactly-once replay across a successor lease, stale-owner rejection, invalid input rejection, and coordinator integration.
- Commits: `a42d66a`, `76e729e`, `de92382`, `60151d2`.
- Validation is not yet run; do not claim compilation, tests, race, vet, or Windows Automation passed.
- Next: implement the store contract in the concrete Office Host integration with durable atomic commit, then exercise crash-after-Host-commit-before-receipt-save and separate-process takeover.

- Updated task checklist after atomic Host adapter work: 2,409 completed / 3,828 total = 62.93%. This measures Markdown checklist items only, not VBA or Office compatibility.


- Follow-up hardening: atomic adapter rejects nil/canceled context before store invocation; coordinator integration test validates the forwarded token with the active lease store. Invalid/canceled calls are checked not to enter the Host transaction model.
- CI remains blocked: runs `48564981840`, `48565236562`, `48565843957`, `48565886553` show both Go and Windows jobs failed with no steps; log fetch returns BlobNotFound. Run `48565236562` retry reproduced the issue; retry of `48565886553` was requested. No compilation/test pass is claimed.

- Updated checklist snapshot after atomic adapter hardening: 2,411 completed / 3,831 total = 62.93%. This is checklist completion only, not VBA/Office compatibility. Retry of run `48565886553` completed as attempt 2 and reproduced the same no-steps/no-logs failure.

- Latest test-fixture correction: commit `2a150f3` scopes the active-lease validator to the coordinator integration test (not the standalone invalid-input test). No Actions run was returned for this final correction at inspection time.


# Concurrent atomic Host mutation deduplication

Date: 2026-12-10

- Added `TestAtomicMutationAdapterConcurrentDuplicateRequestsApplyOnce`: 16 goroutines submit the same operation/mutation/fence concurrently. Every retry must return successfully while the Host-side effect is applied exactly once and the stable idempotency key/fence remain unchanged.
- Test commit: `38305c5`; detailed record: `docs/DEVLOG_2026-12-10_ATOMIC_MUTATION_CONCURRENCY.md`.
- This is in-process contract-model concurrency coverage only. It does not prove process restart durability or a production Office Host transaction.
- Validation remains pending; do not claim test, race, vet, or Windows Automation success without runner evidence.
- Next: add concurrent stale-owner versus successor-owner races, then inject the Host-commit/receipt-publication crash window and verify recovery against a persistent Host idempotency outcome.


# Concurrent successor/stale-owner Host mutation race

Date: 2026-12-10

- Added `TestAtomicMutationAdapterConcurrentSuccessorFencesStaleOwner`: epoch-1 and epoch-2 owners race at the same serialized Host transaction boundary using the same idempotency key.
- Allowed schedules: old owner applies first and successor adopts the idempotent outcome, or successor applies first and stale owner is rejected before deduplication. Both require final ownership at epoch 2 and exactly one Host side effect.
- Test commit: `39ce3f1`; detailed record: `docs/DEVLOG_2026-12-10_ATOMIC_MUTATION_OWNER_HANDOFF_RACE.md`.
- This is an in-process transaction-contract race test, not production Host durability or cross-process proof. CI/race validation remains pending.
- Next: exercise lease expiry/revocation between Observe and Apply, then simulate Host commit success with receipt publication failure and recovery from the durable Host idempotency outcome.


# Host mutation failure-window regressions

Date: 2026-12-10

- Added `TestAtomicMutationAdapterRejectsLeaseRevokedAfterObserveBeforeApply`: the lease is released after Host observation; the Host-owned transaction validator rejects the old token and no side effect is applied. The receipt remains Applying.
- Added `TestMutationExecutorRecoversHostCommitAfterReceiptPublicationFailureAndReopen`: Host state reaches ExpectedAfter, terminal receipt publication is fault-injected, the receipt journal is reopened, and recovery records Applied without a second Host Apply.
- Commits: `ab71e82` (lease revocation race), `c6da31a` (receipt failure/reopen), `0a780cf` (development log).
- These are deterministic contract-model and file-journal tests, not a real process crash or production Office Host durability proof. Do not claim tests/race detector passed until an actual runner executes them.
- Next: test Host-owned idempotency ledger persistence across a fresh adapter/process instance; explicitly re-sync a terminal receipt that is visible after an earlier directory-sync failure.


# Host idempotency ledger reopen regression

Date: 2026-12-10

- Added `TestAtomicMutationAdapterRestoresIdempotencyLedgerAcrossStoreReopen` in `host_argument_transaction_mutation_atomic_adapter_persistence_test.go`.
- The test commits a mutation through one atomic adapter/store instance, reconstructs a fresh store and adapter from a file-backed Host-owned snapshot, and retries under a successor epoch. It checks that the persisted outcome is reused, the side effect remains exactly once, and the successor epoch is retained.
- Commits: `c98d098` (test), `eea73b3` (Windows-compatible directory-sync handling), `a898889` (persist epoch advancement on duplicate outcome), `842fd63` (devlog).
- Scope: sequential reopen contract fixture only. Its mutex is process-local; it does not prove multi-process transaction isolation or production Office Host durability.
- No Go test/race/CI pass is claimed without runner evidence.
- Next: add crash-point tests for persistence before/after rename and directory sync; define a production Host store implementation boundary and multi-process acceptance suite.


# Receipt directory-sync failure recovery

Date: 2026-12-10

- Added `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure`.
- The test injects failure after the immutable receipt link is published, reopens a fresh receipt-store instance, confirms the receipt is visible, then verifies an identical Save retries `syncRoot` without creating a new journal version.
- Commits: `3ddb639` (test), `2338378` (devlog).
- This covers deterministic journal-level publication/sync ambiguity, not power-loss or filesystem crash durability.
- No test/race/CI success is claimed without runner evidence.
- Next: strengthen the Host test fixture's transaction rollback behavior on persistence errors and add crash-point recovery around temp write, file sync, rename, and directory sync.


- CI follow-up for receipt directory-sync regression: push run `48569126666` initially failed both Go 1.23 and Windows native Automation jobs. Job log download returned `BlobNotFound`, so root cause is unknown. Failed-job rerun was requested successfully and the run was queued at the last check. No pass is claimed. Devlog: `docs/DEVLOG_2026-12-10_RECEIPT_DIRECTORY_SYNC_REOPEN.md`.


# Host commit rollback regression

Date: 2026-12-10

- Added `TestAtomicMutationTestStoreRollsBackMemoryWhenDurableCommitFails`.
- The restartable test fixture now snapshots and restores its in-memory state, fencing owner, epoch, applied count, and idempotency outcomes when persistence fails.
- The test verifies a failed commit leaves no partial in-memory/durable state, then a retry commits exactly one side effect and survives a fresh-store reopen.
- Commits: `99b226a` (test), `bf55d41` (devlog).
- This is a test-fixture transaction contract regression, not a production Host store or cross-process lock.
- Prior workflow `48569351382` failed both jobs; log downloads returned `BlobNotFound`. Continue to inspect CI on the new commit; do not claim tests passed.
- Next: diagnose runner/job configuration or retrieve actionable CI output, then extend fault injection to temp-write/file-sync/rename/directory-sync boundaries with explicit old/new snapshot expectations.

- CI result for Host rollback test commit `99b226a`: workflow `48569650346` completed with both Go 1.23 (`149233853706`) and Windows native Automation (`149233853911`) failed. Step summaries were empty and log downloads unavailable. Cause remains unknown; repository CI is red/unexplained. See `docs/DEVLOG_2026-12-10_HOST_COMMIT_ROLLBACK.md`.


# Host rename failure-window regressions

Date: 2026-12-10

- Added `TestAtomicMutationTestStoreRollsBackBeforeRenameFailure` and `TestAtomicMutationTestStoreReconcilesAmbiguousPostRenameCommit`.
- Pre-rename failure restores the prior in-memory state and permits a clean retry.
- Post-rename failure returns durability uncertainty but reloads the visible complete snapshot, preventing an idempotent retry from applying the side effect twice.
- Commits: `7706b46` (tests), `8e3153d` (Windows staging-file close fix), with devlog below.
- These are deterministic fixture tests, not process-kill/power-loss durability proofs. File Sync and Directory Sync still need separate failure seams.
- Latest CI for these commits must be inspected before claiming validation.

- Review correction: rollback snapshot is captured before mutation while holding the fixture transaction mutex, then passed into the commit helper. This avoids accidentally snapshotting already-mutated state. Commit `7af4b3f`.

- Added pre-publication failure coverage after temp write, after temp-file Sync, and before rename, plus non-Windows directory-sync error reconciliation. Commit `ea9b9d7`; details in `docs/DEVLOG_2026-12-10_HOST_COMMIT_ROLLBACK.md`.
- Directory-sync error injection occurs after the real Sync call; this validates error-path reconciliation, not actual kernel/filesystem failure or crash durability. Close syscall failure remains un-injected.

- Added injected post-Close/pre-rename failure and hardened ambiguous recovery to accept a disk snapshot only if the entire persisted image matches the intended transaction. Added regression proving a previous valid snapshot is not mistaken for the current commit. Commit `388f33d`.

- CI for `388f33d`: run `48570806557`, both Go 1.23 and Windows native Automation jobs failed; step summaries empty and logs return `BlobNotFound`. Root cause unknown; no pass claimed.

# Recovery fencing epoch zero-counter guard

Date: 2026-12-11

- Rejected an existing eight-byte zero recovery epoch counter in both `CurrentFencingEpoch` and the epoch allocator. A missing counter remains the only representation of the initial zero high-water; a present zero counter is treated as corruption to prevent silently reusing epoch 1 after a reset.
- Added `TestRecoveryEpochRejectsPersistedZeroHighWater` for read and Acquire paths, including assertions that the invalid counter remains unchanged and no lease marker is published.
- Commits: `a7c38f8` (implementation), `98a1554` (test), `DEVLOG_2026-12-11_RECOVERY_EPOCH_ZERO_GUARD.md` (detail).
- Validation is pending. No Go test, race, vet, or Windows Automation pass is claimed.
- Next: test rollback/replacement of an existing nonzero counter across store reopen and ensure receipt/registry recovery rejects stale epochs consistently. This does not solve malicious restoration of an older nonzero snapshot.

# Recovery fencing epoch store-reopen regression

Date: 2026-12-11

- Added `host_argument_transaction_mutation_batch_recovery_epoch_restart_test.go`.
- The regression acquires/releases an operation lease, reconstructs the file-backed store from the same directory, verifies the persisted high-water, acquires again and requires exactly the next epoch, then proves the previous token/epoch and the released current token/epoch are rejected.
- Commit: `a1313d6`.
- Validation remains pending; no test or race pass is claimed.
- Next: exercise persistence-image rollback/replacement and reconcile the limits of file-local monotonic counters with the WAL/receipt durability model. A restored old nonzero snapshot cannot be detected by this counter alone; any stronger guarantee needs an independent monotonic authority or authenticated external checkpoint.

# Recovery epoch ambiguous directory-sync failure

Date: 2026-12-11

- Added `host_argument_transaction_mutation_batch_recovery_epoch_sync_failure_test.go` (commit `9843aac`).
- Injects failure on the directory sync immediately after epoch counter Rename. Acquire must fail without publishing a lease marker; the retry must allocate epoch 2 rather than reuse the possibly-visible epoch 1.
- Detailed record: `docs/DEVLOG_2026-12-11_RECOVERY_EPOCH_SYNC_FAILURE.md`.
- Validation remains pending; no Go test/race/vet/Windows pass is claimed.
- This covers ambiguous local durability errors, not restoration of an older nonzero snapshot. Strong rollback detection still needs an independent monotonic authority or authenticated external checkpoint.

# File-backed recovery lease receipt publication fencing

Date: 2026-12-11

- Added `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go` (code commit `25cdf64`).
- Exercises the concrete file-backed lease store: after owner 2 acquires a newer epoch, owner 1's retained token/epoch must be rejected with `ErrHostArgumentTransactionMutationReceiptStaleEpoch`, and its publication callback must not run.
- Confirms the current owner can publish and that publisher errors propagate exactly once.
- Detailed record: `docs/DEVLOG_2026-12-11_FILE_LEASE_RECEIPT_PUBLICATION.md`.
- Validation remains pending; no Go test/race/vet/platform pass is claimed.
- Host-side mutations still require enforcement at the Host adapter boundary; the file lease store only fences the guarded receipt callback.

# Concurrent competing terminal receipt transitions

Date: 2026-12-11

- Added `TestFileMutationReceiptStoreConcurrentCompetingTerminalTransitions` in `host_argument_transaction_mutation_receipt_store_test.go` (commit `64711ac`).
- Two independent file-store handles race to advance one Applying receipt to mutually exclusive Applied and Conflict outcomes. Exactly one must publish; the loser must receive `ErrHostArgumentTransactionMutationReceiptConflict`.
- Reopen verifies one durable terminal state and a contiguous two-version journal.
- Detailed record: `docs/DEVLOG_2026-12-11_COMPETING_RECEIPT_TERMINAL_TRANSITIONS.md`.
- Validation pending; no Go test/race/vet/platform pass is claimed.
- Remaining architecture gap: Receipt journal and registry WAL are separate durable stores; this regression verifies receipt-store arbitration only, not cross-store atomicity or Host mutation atomicity.

# WAL reopen audit for incomplete commit decisions

Date: 2026-12-11

- Added `TestAuditWALRegistryCommitDecisionWithIncompleteReceiptsAfterReopen` in `host_argument_transaction_mutation_batch_audit_test.go` (commit `11c3fed`).
- The test uses the real WAL-backed operation registry, persists Prepared -> CommitDecided, closes/reopens it, then audits against a durable manifest and an empty file receipt store.
- The audit must fail closed with `ErrHostArgumentTransactionMutationBatchInconsistent`, retain the irreversible CommitDecided record, and leave the WAL unchanged.
- Detailed record: `docs/DEVLOG_2026-12-11_WAL_REOPEN_INCOMPLETE_COMMIT_AUDIT.md`.
- Validation pending; no Go test/race/vet/platform pass is claimed.
- Remaining design work: define a Host-authoritative commit/publication evidence protocol for operation-level recovery after CommitDecided. Do not fabricate receipts or blindly replay Host mutations.

# Conflict receipt after irreversible commit decision

Date: 2026-12-11

- Fixed batch audit classification so a Conflict receipt paired with `CommitDecided` or `Unknown + CommitDecisionRecorded` is `Inconsistent`, not merely `Conflict`.
- Added `TestAuditFlagsConflictReceiptAfterCommitDecision` using the file-backed receipt journal (Applying -> Conflict) and a Prepared -> CommitDecided registry transition.
- Commits: `a6c4660` (fix), `c6c9798` (regression test).
- Detailed record: `docs/DEVLOG_2026-12-11_COMMIT_DECISION_CONFLICT_AUDIT_FIX.md`.
- Validation pending; no Go test/race/vet/platform pass is claimed.

# Host commit evidence envelope

Date: 2026-12-11

- Added `HostArgumentTransactionCommitEvidence` with committed/not_committed/indeterminate outcomes, bound to operation identity, manifest digest, and positive fencing epoch.
- Added structural validation plus the Host-specific read-only `HostArgumentTransactionCommitEvidenceVerifier` contract. Strings identifying authority/reference are not treated as cryptographic proof.
- Added tests for manifest/epoch binding, invalid outcomes, and Host verifier rejection.
- Clarified that registry durability is not atomic with external Host publication.
- Commits: `bab2f93`, `0448429`, `e270103`.
- Important limitation: WAL persistence and verified Unknown -> Committed transition are not implemented yet; no automatic retry is authorized by Indeterminate.
- Detailed record: `docs/DEVLOG_2026-12-11_HOST_COMMIT_EVIDENCE_ENVELOPE.md`.
- Validation pending; no Go test/race/vet/platform pass is claimed.

# Durable Host commit evidence store

Date: 2026-12-11

- Added immutable file-backed Host commit evidence storage keyed by operation and recovery epoch. Evidence envelopes are versioned, checksummed, atomically no-replace published, and directory-synced.
- Identical evidence publication is idempotent; competing evidence for the same operation/epoch is rejected.
- Added strict load validation and `LoadAndVerifyHostArgumentTransactionCommitEvidence` so persistence integrity is not confused with Host authority authenticity.
- Tests cover reopen, idempotence, immutable conflicts, wrong epoch, corruption, and authority rejection.
- Commits: `85d7347`, `a0d3bc0`, `ed651fe`, `811edcc`.
- Still outstanding: atomically couple verified evidence to Registry WAL and implement a constrained Unknown -> Committed transition. Indeterminate remains non-replayable.
- Detailed record: `docs/DEVLOG_2026-12-11_DURABLE_HOST_COMMIT_EVIDENCE_STORE.md`.
- Validation pending; no Go test/race/vet/platform pass is claimed.

# Verified Unknown-to-Committed recovery

Date: 2026-12-11

- Registry resolution now persists Host commit evidence binding fields (authority, reference, manifest digest, evidence epoch) in the same durable record as Committed state.
- Added optional `HostArgumentTransactionCommitEvidenceRegistry` and WAL method `ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence`.
- The Host verifier runs outside Registry locks; after verification, the WAL adapter rechecks Unknown state and the exact persisted fencing epoch, then appends Committed, irreversible commit marker, result token, and evidence metadata together.
- Only Host outcome `committed` is accepted. Stale epochs, non-committed outcomes, and verifier errors do not mutate Registry state.
- Added WAL close/reopen and guard tests.
- Detailed log: `docs/DEVLOG_2026-12-11_VERIFIED_UNKNOWN_TO_COMMITTED.md`.
- Validation remains pending. The previous Actions run failed on both jobs almost immediately, with no readable job logs or uploaded diagnostics; cause not established. Do not claim tests passed until a new run completes.

# Verified commit recovery follow-up

- Added round-trip and epoch-binding tests for commit evidence fields in Registry records.
- Added `omitempty` to the new evidence fields so legacy records without evidence retain their prior serialized shape.
- Added a context cancellation check immediately before the WAL append.
- Follow-up log: `docs/DEVLOG_2026-12-11_VERIFIED_UNKNOWN_TO_COMMITTED_FOLLOWUP.md`.
- Latest CI run `48597257348` failed on both jobs within about three seconds; no job steps, logs, or artifacts are exposed by the available GitHub results. Root cause is not established; no test pass is claimed.

## Recovery Lease backing-directory identity pinning

Date: 2026-12-11

- Captured the canonical directory identity (os.FileInfo) when opening FileHostArgumentTransactionMutationBatchRecoveryLeaseStore.
- All store operations that touch ownership state now reject a missing, non-directory, or replaced root by comparing os.SameFile against the captured identity. Issued lease objects carry the same identity so Release cannot target a replacement directory.
- Added TestRecoveryLeaseStoreRejectsBackingDirectoryReplacedByDirectory; it checks Acquire, CurrentFencingEpoch, ValidateActiveRecoveryLease, verified stale cleanup, and Release, and confirms a sentinel in the replacement directory remains untouched.
- Commits: 2fd0f1b25a244dc633b9a156271b0eeb539bfcf4, c1ff2183adf535c766fbe7458c799a88cbdbb01d.
- CI run 48617476725 failed before actionable steps: Linux and Windows jobs have steps: null, log retrieval returns BlobNotFound, and there are no artifacts. Do not claim the source passed or failed tests; the result is non-diagnostic.
- Remaining limitation: this narrows persistent root replacement but cannot eliminate a hostile concurrent swap between pathname validation and the following filesystem operation. Keep the parent directory trusted.
- Next: extend the same directory-identity invariant to the Receipt Journal, immutable Manifest, and Commit Evidence stores; add replacement-by-new-directory regressions, then obtain actionable Linux/Windows Go 1.23 CI output.


## Receipt Journal, Manifest, and Commit Evidence directory identity

Date: 2026-12-11

- Extended the Recovery Lease identity-pinning pattern to Receipt Journal, Mutation Batch Manifest, and Commit Evidence.
- Each store captures os.FileInfo at open and uses os.SameFile to reject a replacement directory at the configured path. Receipt Journal checks during path derivation/version scan/root sync; Manifest and Commit Evidence check during path resolution and root sync.
- Added replacement-by-directory Load/Save tests for all three stores; replacement sentinel and directory entry set must remain unchanged.
- Production commits: 8d744a933702c8dbd185024f280e028c91cacddc, dd5616dfa631daed39070cee9133c929592d501d, 0bbb8607b49abeba86d3ce15d625dad58d50d2ed.
- Test commits: efae0e4dab51de986e8c01e5907e9a7bb771d37f, 1a3121e0dfda8f7f1e40998f7973bc1018497e83, c2b6c1e9cc240ab1b2d886b41d74202675617a57.
- Detail: docs/DEVLOG_2026-12-11_TRANSACTION_STORAGE_DIRECTORY_IDENTITY.md.
- CI run 48618146563 failed before actionable steps: both jobs expose steps:null, log downloads unavailable, and no artifacts. No code test pass is claimed.
- Limitation: os.SameFile checks persistent replacement but does not close a hostile concurrent pathname swap between validation and use. Keep parent directories trusted. Next strengthen the stores with retained directory handles and directory-relative operations, then obtain actionable Linux/Windows validation.


## Directory-relative reads — 2026-12-11

- Added shared verified directory-handle helpers. Linux uses O_DIRECTORY|O_NOFOLLOW and openat with O_NOFOLLOW|O_NONBLOCK, then rejects non-regular child entries.
- Receipt Journal, Commit Evidence, and Manifest reads now use this helper; Receipt Journal version enumeration uses ReadDir on the opened directory handle.
- Constructors canonicalize roots with EvalSymlinks before recording directory identity.
- Linux tests cover ordinary reads, symlink rejection, FIFO rejection without blocking, replaced root rejection, and directory enumeration.
- Detail: docs/DEVLOG_2026-12-11_DIRECTORY_RELATIVE_TRANSACTION_READS.md.
- Important limitation: non-Linux final file reads remain pathname-based; all three stores still use pathname-based Save temp creation, hard-link publication, cleanup, and directory sync. This is a read-side improvement, not complete TOCTOU closure.
- Latest CI run 48619429148 / #22023 failed with steps:null for both jobs and no actionable logs. No test pass is claimed.
- Next: implement Linux directory-relative temp creation/linkat/unlinkat and handle-based fsync, then develop and test Windows handle-relative equivalents. Obtain actionable CI logs before marking platform validation complete.


## Linux directory-relative publication — 2026-12-11

- Linux Receipt Journal, Manifest, and Commit Evidence now stage files with openat(O_CREAT|O_EXCL|O_NOFOLLOW), fsync file contents, publish with linkat no-replace, clean staging entries with unlinkat, and sync the verified directory handle.
- Reads use openat(O_NOFOLLOW|O_NONBLOCK) and reject non-regular files. Receipt Journal enumeration uses ReadDir on the opened directory descriptor.
- Existing publishLink/syncDirectory injection seams remain supported.
- Added TestTransactionStorePublicationIsDirectoryRelativeAndNoReplace.
- Detailed record: docs/DEVLOG_2026-12-11_DIRECTORY_RELATIVE_TRANSACTION_PUBLICATION.md.
- Non-Linux fallback still performs final file operations by pathname; Windows-native handle-relative implementation is not complete. Keep parent directory hierarchy trusted.
- CI remains non-diagnostic: latest runs expose steps:null for both Linux and Windows jobs and no actionable logs. Do not claim tests passed.
- Next: Windows handle-relative implementation; fault injection for write/fsync/linkat/unlinkat/dirsync; crash/reopen tests; actionable CI; gofmt/full/race/vet validation.


## Windows directory-relative reads — 2026-12-11

- Added Windows-specific directory handle opener with CreateFile(BACKUP_SEMANTICS|OPEN_REPARSE_POINT), identity validation, and root reparse-point rejection.
- Added child open via NtCreateFile / OBJECT_ATTRIBUTES.RootDirectory using the verified directory handle; final reparse points and non-regular entries are rejected.
- Directory enumeration now uses ReadDir on the opened handle.
- Added Windows-only tests for normal reads, directory entry rejection, traversal, root replacement, and enumeration.
- No external dependency added; Go 1.23 remains the module baseline.
- Detail: docs/DEVLOG_2026-12-11_WINDOWS_DIRECTORY_RELATIVE_TRANSACTION_READS.md.
- Important limits: Windows publication remains path-based; directory-entry sync remains explicitly unsupported. Linux is stronger; other non-Linux/non-Windows platforms retain pathname fallback.
- Latest CI run 48621599257 / #22053 reports steps:null for both jobs and no logs. Do not claim Windows compilation/tests passed.
- Next: Windows relative temp creation and no-replace handle-relative publication/cleanup; preserve unsupported directory-sync capability until a verified native flush exists; obtain actionable CI logs.


## Windows handle-relative publication — 2026-12-11

- Windows transaction staging now uses NtCreateFile / FILE_CREATE with OBJECT_ATTRIBUTES.RootDirectory set to the verified store directory handle.
- Final publication uses NtSetInformationFile / FileLinkInformation, ReplaceIfExists=false, and the same RootDirectory handle. STATUS_OBJECT_NAME_COLLISION maps to os.ErrExist.
- Staging cleanup uses FileDispositionInformation on the opened staging file handle; production publication no longer uses path-based CreateTemp/os.Link/os.Remove.
- Directory handle requests FILE_ADD_FILE; staging file requests DELETE.
- Added TestWindowsTransactionStorePublicationIsRelativeAndNoReplace.
- Windows directory-entry sync remains explicitly unsupported; only staging file contents are flushed.
- Detail: docs/DEVLOG_2026-12-11_WINDOWS_HANDLE_RELATIVE_PUBLICATION.md.
- Latest Actions run 48622506141 (#22061) reports steps:null/logs_url:null for both jobs; no compile/test pass is established.
- Next: validate native NT calls on actionable Windows amd64 runner; add fault injection and crash/reopen tests; assess Windows directory-entry durability; run Linux full/race/vet and Windows tests.


## Windows concurrent immutable publication regression — 2026-12-11

- Added `TestWindowsTransactionStoreConcurrentPublicationIsNoReplace` with 32 simultaneous publishers targeting one immutable transaction-record name.
- The test requires exactly one successful publisher; all competitors must receive `os.ErrExist`; the committed payload must match the winner; and no temporary staging entries may remain.
- A subsequent publication must still be rejected without changing the winning record. Assertions use the verified directory-handle read path.
- Commits: initial test `248f6bc4d7ca67f1bae773d6dd9f0bc6356c85a1`; handle-relative assertion refinement `f3474d9bc4db4c2de2623ef3bf3fa1b2b1d04b8d`.
- Validation has not been run. The test is Windows-only; do not claim native NT publication behavior is verified until an actionable Windows runner executes it.
- Next: add deterministic failure-injection coverage around staging write/sync, no-replace link, and staging unlink; ensure cleanup failures remain observable/retryable rather than silently discarded. Then add process-crash/reopen coverage and obtain actionable Windows/Linux CI results.


## Windows staging cleanup error propagation — 2026-12-11

- Changed Windows transaction publication to use a named return error and aggregate deferred staging cleanup failures with `errors.Join`; cleanup unlink and handle-close failures are no longer silently discarded.
- Centralized the cleanup operation in `cleanupHostArgumentTransactionStoreEntry`, which always attempts handle close even when unlink fails and preserves both errors.
- Added Windows-only injected-error tests proving unlink failure is surfaced while the handle is still closed, and that unlink/close failures are both retained.
- Commits: production `13c80c446d470f6c0711a42368a292824062924d`, cleanup helper `b10b6dbe28ad0419d3c52c8d0aa6d944ade4ebab`, tests `c29fd5e15a0a1966aa876ad25a75bfc2c4045f7f`, dual-error assertion `29517ab7b34d0e50be0b806ddca031a821af12a2`.
- Semantics: if publication already created the destination but staging unlink reports an error, the call still returns an error even if deferred retry succeeds. This deliberately preserves the ambiguous outcome; callers must inspect/reconcile the immutable destination rather than blindly retrying a Host mutation.
- Validation has not been run. The tests are Windows-only; native behavior and compilation remain unverified until actionable Windows CI executes.
- Next: add fault-injection seams for write, file Sync, hard-link publication, and unlink; add subprocess crash/reopen coverage around the publication boundary; inspect whether current NT access masks and FileLinkInformation buffer layout are correct on both Windows amd64 and arm64.


## Windows transaction publication fault-injection boundary — 2026-12-11

- Extracted the staging protocol into `publishHostArgumentTransactionStoreEntry` with a narrow per-call operations struct for Write, file Sync, handle-relative no-replace Link, and Unlink. Production passes native operations; tests pass isolated callbacks, avoiding global mutable hooks and cross-test races.
- The helper owns staging cleanup and handle close. Write/Sync/Link failures trigger cleanup; an initial Unlink failure after successful link is returned as an ambiguous publication error while deferred cleanup retries unlink and closes the handle.
- Added Windows-only `TestWindowsTransactionStorePublicationStageFailuresAreObservable` for injected Write, Sync, Link, and post-Link Unlink failures, including stage-order assertions and staging cleanup verification.
- Commits: refactor `730a81683f12ab8a9ffd4099f0fd9bce4ec51bd9`; tests `d576b72b2d913a8f6151cd145330d69b7c89c4f3`.
- Validation remains pending; no Windows compilation, native NT behavior, or test pass is claimed.
- Next: review the Windows FILE_LINK_INFORMATION buffer layout and access rights against the SDK/NT definitions, add a platform-independent crash/reopen test around the immutable publication contract, and obtain actionable Windows/Linux CI logs. Preserve the rule that a returned post-link error must be reconciled before any Host mutation retry.

- CI for test commit `d576b72`: run `48624549890` completed as failure for both Linux Go 1.23 and Windows native Automation jobs, but both jobs expose `steps: null` and `logs_url: null`; log retrieval returns `BlobNotFound`. This is non-diagnostic and establishes neither a source failure nor a test pass.


## Linux transaction staging cleanup parity — 2026-12-11

- Audited the Linux directory-relative publication path after adding Windows cleanup reporting. Linux previously ignored both staging unlink and file-close failures in deferred cleanup, so the two platform implementations had materially different error visibility.
- Changed Linux publication to use a named return error, preserve directory-handle close failures, and aggregate staging file close/unlink errors with `errors.Join`. Cleanup runs relative to the pinned directory descriptor; a post-link unlink error remains visible even if the deferred retry removes the staging name.
- Added `cleanupHostArgumentTransactionStoreEntryAt` and a Linux injected-unlink test proving the handle is closed and the cleanup failure is returned while the orphan remains available for recovery inspection.
- Strengthened the Windows post-Link fault test: its fake Link now creates an actual hard link, and the test verifies the immutable target still contains the published payload even though the call returns the injected staging-unlink error.
- Commits: Linux production `801b03100d77790f60fbc0b71f90c86e8e7c14b3`, Linux cleanup helper `11f236c13820babbbddec1ac4d7d314c33abdf66`, Linux test `521c9ff0ab1c8b78c22f3d1dd5abf3274bf68fb5`, Windows ambiguous-outcome test `3ae0efc48ecbb59c9654de155c691832d481489c`.
- Crash/reopen coverage is already present for the higher-level staging store and WAL (`host_argument_transaction_staging_crash_boundaries_test.go`, `host_argument_transaction_staging_recovery_reopen_test.go`). Do not duplicate those tests blindly; the remaining gap is a crash boundary specifically around the lower-level directory-relative immutable publication primitive.
- No actionable CI run was returned for the Linux cleanup test commit. No test pass is claimed.
- Next: add low-level subprocess crash/reopen coverage for directory publication itself (staging-created, file-synced, target-linked, staging-unlinked), then audit/verify Windows native layouts and access masks with real Windows amd64 and arm64 builds. Keep recovery semantics explicit when a target exists but the API returned a cleanup error.


## Linux directory-relative publication crash/reopen boundaries — 2026-12-11

- Added a per-call internal crash hook to the Linux directory-relative publication primitive; the public production wrapper always supplies nil. Boundaries are after temp creation, write, file Sync, file close, target hard-link, and staging unlink. No global mutable test hook is introduced.
- Added subprocess tests that terminate the child with `os.Exit` at each boundary, reopen the directory in the parent, verify whether the immutable target and staging name should exist, validate exact target bytes after the link boundary, and remove only the generated orphan staging entry.
- These are process-crash/reopen tests, not power-loss durability proofs. Directory-entry durability still depends on the subsequent directory Sync and filesystem guarantees.
- Commits: Linux hook `8711e8824a07900274766ef74d572e01cd610edd`; subprocess tests `319425d95913bf9cd8d46b3d44ee49b395f6d4d1`.
- CI run `48625414961` completed as failure for Linux Go 1.23 and Windows native Automation, but both jobs have `steps: null`, `logs_url: null`, and the run exposes no artifacts. This remains non-diagnostic; no source/test result is inferred.
- Next: obtain an actionable CI execution path (or run builds/tests in a controlled environment), add Windows process-crash coverage using a Windows-specific per-call hook, and verify native NT operations on amd64/arm64 before describing the directory-relative Windows implementation as validated.


## Windows directory-relative publication crash/reopen coverage — 2026-12-11

- Added a per-call crash hook to Windows immutable publication. The production entry point supplies nil; subprocess tests can terminate at temp creation, after write, after file Sync, after native target link, and after staging unlink. No package-global mutable hooks were added.
- Added Windows-only subprocess crash/reopen tests. The parent verifies target/staging-name presence at each boundary, checks the exact immutable target payload, and removes only the unique generated staging artifact after the child exits.
- Made Windows cleanup close-error testing deterministic by extracting an injected close operation. The test now independently proves that both unlink and close failures are preserved, without relying on the platform-specific error from calling Close twice on the same handle.
- Commits: Windows hook `c85fc9843b364ee18339143eb8d00b180fb81c7c`; subprocess tests `7ddf9e789cf6c667bdb3404b2ed5dae773b3bb96`; deterministic cleanup seam `39bb0972dd6925b0d161229cffc4617fc9752af5`; cleanup test `18ae267935f00c7f92ba8f1b52a2008fec03d995`.
- No actionable CI run was returned for the latest test commit. Windows native NT calls and the new subprocess tests remain unverified on a real Windows runner; do not claim they pass.
- Next: verify the Windows native information-class layouts and access rights against the SDK definitions, add compile-time layout assertions for supported Windows architectures, and get a CI run with readable logs. Then compare crash-boundary state machines across Linux and Windows and document filesystem-specific durability limits.


## Windows native link buffer layout audit and architecture compile coverage — 2026-12-11

- Added Windows per-call crash hooks and subprocess restart tests for temp creation, write, file Sync, native target link, and staging unlink. The tests assert target/staging presence and exact target bytes after child termination. They are not yet executed on a real Windows runner.
- Removed a brittle repeated-`os.File.Close` error assumption from the Windows cleanup test. Cleanup now has a narrow injected close callback so the test deterministically checks preservation of both unlink and close errors.
- Audited the `FILE_LINK_INFORMATION` input buffer against Microsoft documentation. The previous dynamic buffer length was `nameOffset + FileNameLength`; for a short filename this can be smaller than `sizeof(FILE_LINK_INFORMATION)` (notably 22 bytes versus 24 bytes on 64-bit layout). Added a native Go layout type, derive offsets/minimum size using `unsafe.Offsetof`/`unsafe.Sizeof`, and allocate at least the native structure size. Added a Windows layout test for pointer-size-dependent offsets and tail padding.
- Microsoft references: [FILE_LINK_INFORMATION](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/ntifs/ns-ntifs-_file_link_information) documents field semantics, minimum buffer size and LONG alignment; [NtSetInformationFile](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/content/ntifs/nf-ntifs-ntsetinformationfile) documents the file information operation and DELETE access requirement for disposition information.
- Added Linux CI cross-compilation of the complete Windows test package set for amd64 and arm64 using `go test -exec=/bin/true`. This is compile coverage only; Windows-native execution remains the responsibility of the Windows runner.
- Commits: Windows crash hooks `c85fc9843b364ee18339143eb8d00b180fb81c7c`; crash tests `7ddf9e789cf6c667bdb3404b2ed5dae773b3bb96`; deterministic cleanup `39bb0972dd6925b0d161229cffc4617fc9752af5` / `18ae267935f00c7f92ba8f1b52a2008fec03d995`; native buffer fix `d466c48df6e488a9581941cffd24bcefc162fce3`; layout test `84acac3f2719fcffd64e80f8cdf004f2ab6fb421`; CI cross-compile `5d5af268101a01c53533105147a9139a8ab54e0c`.
- No actionable CI run was returned for the latest commits. The new Windows layout and native publication tests are not claimed to pass.
- Next: review NTSTATUS-to-Go error mapping, verify Windows directory and staging handle access masks with real Windows tests, and validate the hard-link behavior on supported filesystems (NTFS/ReFS vs unsupported filesystems). Keep directory-entry durability limitations explicit.


- CI check for the cross-compilation workflow commit `5d5af268`: run `48626010173` completed as failure, but both jobs again expose `steps: null` and `logs_url: null`. No artifacts or diagnostic logs were available. Therefore neither the existing suite nor the newly added cross-compilation steps have an observed result.


## Windows NTSTATUS mapping and native access/layout audit — 2026-12-11

- Added `windowsTransactionStoreNTStatusError` and routed all four native NtCreateFile/NtSetInformationFile failure paths through it. Known statuses map to Go sentinels: name collision -> `os.ErrExist`; missing object/path -> `os.ErrNotExist`; access denied -> `os.ErrPermission`; unsupported operation -> `errors.ErrUnsupported`. The returned error also retains the exact NTSTATUS for diagnosis. Unknown statuses are deliberately not guessed into a Go sentinel.
- Added Windows-only tests for each mapping and for unknown-status non-misclassification.
- Replaced magic directory/staging access masks with named constants. The directory handle requests list-directory and add-file rights alongside read-attributes/synchronize; staging requests delete (required by FileDispositionInformation), write-data, read/write attributes, and synchronize. Microsoft documents DELETE as required for FileDispositionInformation and defines FILE_ADD_FILE / FILE_LIST_DIRECTORY semantics. Whether FILE_WRITE_ATTRIBUTES is strictly needed for this exact FileLinkInformation implementation remains subject to real Windows validation; do not claim the mask is proven minimal.
- Extended Windows layout tests to check `UNICODE_STRING`, `OBJECT_ATTRIBUTES`, `IO_STATUS_BLOCK`, and `FILE_LINK_INFORMATION` offsets/sizes under both 32-bit and 64-bit pointer models. CI's Windows amd64/arm64 cross-compile step can compile these tests, but no run result is available yet.
- Windows publication now also reports directory-handle Close errors instead of silently discarding them. A close error after successful publication is an ambiguous outcome; callers must reconcile the target before retrying.
- Microsoft references: [NTSTATUS values](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-erref/596a1078-e883-4972-9bbc-49e60bebca55), [NtCreateFile](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/ntifs/nf-ntifs-ntcreatefile), [NtSetInformationFile](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/content/ntifs/nf-ntifs-ntsetinformationfile), [file access rights](https://learn.microsoft.com/en-us/windows/win32/fileio/file-access-rights-constants).
- Commits: NTSTATUS mapping `9d1c589c5c3852fa81393cb06a0aeccf7dce0655`; Windows publication directory-close reporting `bbaa35d7920c674f004dc372406a41ac5ac4b961`; named access rights `e36975e95ff7c17be7e1d9becf299d5512923095`; native structure layout tests `4f35dd8617ae7c0a6d922ba6a3f99eda24077646`.
- No workflow run was returned for the latest commit. No tests are claimed to pass.
- Next: use the newly actionable diagnostics/artifact workflow to establish a real test result; verify the Windows `NtCreateFile` IO_STATUS_BLOCK completion status handling and exact access mask on NTFS; test unsupported hard-link filesystems and preserve `errors.ErrUnsupported` mapping where the filesystem reports STATUS_NOT_SUPPORTED.

- CI check for native-layout test commit `4f35dd86`: run `48626300075` completed as failure; both Linux and Windows jobs again expose `steps: null` and `logs_url: null`. No diagnostic artifacts were retrievable. This is not evidence of a source-level failure or a passing test.


## Windows native completion-status and pointer-liveness audit — 2026-12-11

- Corrected the native-call result handling. Microsoft documents that `NtCreateFile` returns an NTSTATUS and fills `IO_STATUS_BLOCK` with final completion status; in particular, `STATUS_FILE_LOCK_CONFLICT` may appear in either location. The implementation now checks both the syscall return status and `IO_STATUS_BLOCK.Status`, preserving both errors when both report failure.
- NTSTATUS success semantics are not equivalent to `status == 0`: informational values with a non-negative signed 32-bit status are accepted. Negative statuses are mapped through the existing sentinel mapper. `STATUS_PENDING` is explicitly rejected because these calls use synchronous file handles and the code does not implement an asynchronous completion wait.
- Added `runtime.KeepAlive` calls after native calls for UTF-16 strings, `UNICODE_STRING`, `OBJECT_ATTRIBUTES`, output handles, `IO_STATUS_BLOCK`, link buffers, and the `os.File` handles used as native arguments. This keeps all memory and handles live across uintptr-based syscall argument conversion.
- Added tests for informational return/completion statuses, a completion-only access-denied status, simultaneous return/completion failures, and unexpected pending status.
- Commits: native status/keepalive implementation `7e954fbe2a56388ad98c999c93a5669ca170ded0`; pending-status guard and handle liveness `56138d048beba7036058958f616bc5c637ec199e`; completion-status tests `b6492ff2a2148308326de09c97d357f691decf54`; informational/pending tests `300344cd860cbb86d9f75e5cf4c7a0ee4921cee8` and `39acde05d01ccc8a69895fdb9160831ef2f9ad15`.
- Microsoft references: [NtCreateFile return and IO_STATUS_BLOCK behavior](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/ntifs/nf-ntifs-ntcreatefile); [NtSetInformationFile final completion status](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/content/ntifs/nf-ntifs-ntsetinformationfile).
- CI run `48626604735` for the first native-completion patch was marked failed, but the job API returned empty step lists and the job-log download returned 404. No source-level failure detail or successful test result is available. Local execution is unavailable in this environment; no tests are claimed to pass.
- Next: obtain a real Windows execution result with readable job logs, then exercise NTFS hard-link publication and at least one filesystem that rejects hard links. Also run gofmt and the complete Linux/race/vet matrix before merging further native changes.

- CI check for the completion-status test commit `39acde05`: run `48626725868` completed as failure; both jobs again returned `steps: null`, the explicit step lookup returned empty arrays, job-log download returned 404, and no artifacts were listed. Combined commit status also returned no status entries. This remains non-diagnostic; do not infer a code failure or success.


## Windows filesystem capability and cleanup error follow-up — 2026-12-11

- Expanded the NTSTATUS unsupported-operation mapping: `STATUS_NOT_SUPPORTED`, `STATUS_INVALID_DEVICE_REQUEST`, and `STATUS_NOT_IMPLEMENTED` now all satisfy `errors.Is(err, errors.ErrUnsupported)`. These are distinct native failure codes that a filesystem/driver may return when a requested link operation is unavailable; unknown statuses remain unclassified.
- Added unit cases for `STATUS_INVALID_DEVICE_REQUEST` and `STATUS_NOT_IMPLEMENTED`. The mapping is unit-tested only; actual unsupported-volume behavior has not yet been exercised on FAT/exFAT/ReFS or a network filesystem.
- Audited the Windows directory-sync fallback against `host_argument_transaction_registry_wal_dirsync_other.go`: the repository explicitly documents that Windows does not guarantee directory-entry durability via portable Go APIs. The transaction-store helper therefore retains the same best-effort contract and now propagates failure to close its verified directory handle rather than discarding it.
- Commits: unsupported status mapping and directory-close propagation `28017b927a5535748c97bf35e6e81af1faec4c24`; unsupported-status tests `9dced429f0a0e8a4555707b5422196146dcb0d7d`. A subsequent identical sync-helper write was a no-content commit (`6fab1162343abc54a3028ec712796a365c82d6a9`) and did not alter the source blob.
- Validation limitation: the current environment cannot resolve `github.com`, so local `gofmt`, Linux tests, race, vet, Windows cross-compilation, and native Windows execution were not run. The Windows source contains formatting inconsistencies from earlier direct edits; the existing CI `gofmt -l .` step should be treated as likely failing until the file is formatted and checked. Do not claim tests pass.
- Next: restore deterministic formatting first, then run the full Linux and Windows CI matrix with retrievable artifacts. Only after that add a real volume-capability integration matrix for NTFS and unsupported hard-link filesystems. Keep the process-crash tests distinct from power-loss durability claims.


## Windows transaction-store read/list close-error propagation — 2026-12-11

- Changed `readHostArgumentTransactionStoreFile` and `listHostArgumentTransactionStoreDirectory` to named returns and joined deferred close failures into the returned error. Previously, `os.File.Close` errors for the opened entry and pinned directory were silently discarded after a successful read/list or a primary operation failure.
- Read cleanup reports entry close and directory close independently; `errors.Join` preserves the original read/metadata error and both cleanup failures. Listing reports directory close failures while preserving any `ReadDir` error.
- Commit: `7e74af84924e2461f5be372b4eda60bd8cd868c8`.
- Validation: no local test/format/build execution yet. The CI run for this commit was queued at the time of this handoff update; prior recent runs reported failed with `steps: null` and no downloadable logs/artifacts, so they remain non-diagnostic. The Windows source formatting issue is still unresolved.
- Next: obtain actionable CI output and restore gofmt before adding more native changes. Add deterministic close-error injection coverage if the read/list operations are refactored behind narrow file-operation seams; do not introduce broad abstractions solely for testability.


## Windows directory-open cleanup error preservation — 2026-12-11

- Added `closeWindowsTransactionStoreFileOnError` and used it in `openHostArgumentTransactionStoreDirectoryPlatform`. Directory `Stat`, identity validation, handle metadata lookup, and reparse-point rejection now preserve both the primary validation/metadata error and any failure to close the already-open directory handle. Previously these branches discarded `Close` errors.
- Added a Windows unit test that closes a temporary file first, then exercises the helper with an injected already-closed handle condition; it asserts the primary sentinel and close-context error are both retained. This validates aggregation behavior, not a real OS close failure during directory validation.
- Commits: implementation `e56e0f9af54f2fca894a1ac3527a371bbd5cda38`; regression test `3ecfc015c2a74701436a1bef98a8387db44ef6eb`.
- Validation: no local Windows test execution. CI diagnostic issue remains unresolved; recent jobs have no step list or logs. The Windows source still contains legacy non-gofmt sections, so formatting is not claimed clean. Local Go 1.23.2 and gofmt are installed, but the environment cannot resolve github.com to clone the repository; the fetched GitHub file content is not mounted into the local checkout.
- Next: establish a path to run gofmt against the actual checked-out repository and capture actionable CI logs. Avoid broad refactoring; continue auditing early-return cleanup and native handle ownership with focused tests.


## Deterministic Windows directory-open close-error injection — 2026-12-11

- Added closeWindowsTransactionStoreFileOnErrorWith as a narrow test seam. The production closeWindowsTransactionStoreFileOnError wrapper still calls os.File.Close; no platform behavior or ownership policy changed.
- Added a regression test with distinct primary and injected close sentinels. It verifies the close callback is invoked with the same handle and that both causes remain discoverable through errors.Is.
- This is stronger and more deterministic than using an already-closed file to provoke an OS-specific second-close error. It does not simulate a real kernel close failure in the directory-open path.
- Validation: not run locally. The latest Actions run 48627949837 reports both Windows native Automation and Go 1.23 jobs failed, but the job API returns steps: null and logs_url: null; the result is non-diagnostic. Existing gofmt inconsistency remains unresolved.
- Next: restore formatting on the actual Windows source, obtain actionable CI logs, then add narrow close-error seams to read/list paths only if needed to test their deferred cleanup aggregation. Do not broaden abstractions.


## Windows close-error helper edge-case coverage — 2026-12-11

- Added subtests for nil file, nil close callback, and successful close callback. These pin down callback invocation and primary-error identity semantics alongside the injected dual-error test.
- Latest push run 48628294875 (#22122) fails both jobs. Job metadata contains `steps: null` and `logs_url: null`; the log endpoint returns BlobNotFound, so root cause cannot be determined from the available Actions API response.
- Do not treat CI status as a code failure diagnosis or claim test execution. Next: inspect workflow configuration and repository Actions settings/permissions to recover logs; separately restore gofmt using an actual checkout and run `go test ./...` plus Windows cross-compilation.


## Next verification slice: Windows NTSTATUS handling — 2026-12-11

- Added a focused native-call status matrix to pin NT_SUCCESS semantics and completion-status handling. It covers success, informational status, both error channels independently and together, pending status rejection, sentinel mapping, and preservation of unknown NTSTATUS text.
- Tests are guarded by the Windows build tag and still require a Windows runner or cross-compilation for validation.
- Formatting and test execution remain outstanding. Do not report these tests as passing until Actions diagnostics are available.


## Windows staging cleanup callback hardening — 2026-12-11

- Production change: `cleanupHostArgumentTransactionStoreEntryWithOps` now handles nil file and nil callbacks without panicking. It always attempts close when a file exists, even if unlink is unavailable or fails, and aggregates both failures.
- Added tests for simultaneous unlink/close errors, nil-file no-op, missing unlink with close still attempted, and missing close diagnostics.
- Commits: production and tests are recorded in the adjacent commit history. Validation remains pending on a functioning Windows runner; do not infer success from the commit.
- Next: test crash-recovery boundaries after temp creation, file sync, target link, and staging unlink; distinguish orphan-temp cleanup from an already-published immutable target.


## Windows orphan staging recovery slice — 2026-12-11

- Implemented `cleanupHostArgumentTransactionStoreOrphanTemps`: it removes only exact `.govba-txn-<32 lowercase hex>.tmp` entries, resolves children relative to the pinned directory handle, opens with DELETE and OPEN_REPARSE_POINT, rejects directories/reparse points, and unlinks using the opened handle.
- Missing entries during recovery are tolerated as idempotent concurrent cleanup. Unrelated files and published immutable targets are not selected by the name predicate.
- Added strict name-validation tests and a filesystem regression showing orphan removal while preserving committed data and a user-created lookalike file.
- Tests are Windows-build-tagged and not yet run. Next: review race/error semantics and ensure the helper is invoked at the correct transaction-store recovery boundary, not merely exposed as an unused utility.


## Orphan recovery accounting follow-up — 2026-12-11

- Fixed successful-unlink accounting in the orphan recovery loop: only a successful unlink increments the removed count; close failures are still reported independently.
- The code remains unvalidated on Windows. Inspect the final source and run gofmt, Windows cross-compilation, and the Windows test suite before treating the recovery path as complete.


## Follow-up: enforce requested access on recovery handle — 2026-12-11

- Source review caught that the new parameterized relative-open helper still passed the read-only access mask to NtCreateFile. Fixed it to pass `desiredAccess`, so recovery can actually request DELETE while ordinary reads stay least-privileged.
- Must verify Windows compile and runtime behavior; no test pass is claimed.


## Windows staging-store startup recovery integration — 2026-12-11

- The previously isolated Windows orphan cleanup is now connected to OpenFileHostArgumentTransactionStagingStore, before the store instance is returned. Failure to enumerate/open/clean a recognized orphan aborts store opening.
- Recovery recognizes only two exact generated patterns: .govba-txn-<32 lowercase hex>.tmp and .govba-stage-<32 lowercase hex>.tmp. The latter covers durable staging-store temporary files; final <hash>.stage payloads are not selected.
- Added a Windows regression that opens a store containing both orphan families and a committed .stage payload, expecting only the temporary entries to disappear.
- Added platform hook stubs for Linux and other non-Windows targets so the new startup call remains buildable without changing their cleanup policy.
- Verify the actual staging-temp generator naming contract, run gofmt, Windows cross-compilation and Windows runtime tests. None has yet been executed in this environment.


## Staging orphan recovery lease and in-process exclusion — 2026-12-11

- Windows `recoverHostArgumentTransactionStagingTemps` now acquires the staging writer lease before cleanup and releases it afterward, joining cleanup and release errors. Existing markers are not assumed stale; recovery fails closed with `ErrHostArgumentTransactionStagingWriterOwned` and leaves entries alone.
- `hostArgumentTransactionStagingRecoveryGate` is a process-wide RWMutex. Every `Save` holds RLock across its full operation; Windows startup recovery holds Lock, preventing same-process recovery from deleting a live Save temp. The writer marker serializes other processes.
- New Windows test: `TestWindowsTransactionStagingRecoveryDoesNotDeleteTempsWhileWriterLeaseExists`.
- Fixed malformed escaped line separator in the Windows import block (`runtime` / `strings`).
- Crash-left writer markers require explicit external verification and `RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease`; do not add PID/age-based auto-expiry. Startup now intentionally refuses to proceed while an unverified marker exists.
- CI run `48631413211` reports both jobs failed but no steps/logs are available. Do not claim compile/test success. Next: inspect actual GitHub raw workflow/check-run diagnostics; validate with a runner when available, run gofmt, and add a controlled cross-process test proving recovery blocks while a writer lease is held and succeeds after verified release.


## Windows cross-process staging recovery exclusion — 2026-12-11

- Added `TestWindowsStagingStoreReopenRecoveryWaitsForCrossProcessWriterLease` to exercise the Windows startup recovery path while a separate child process holds the staging writer lease.
- The test creates an exact-name orphan temp after the child signals lease acquisition, verifies a second store open fails with `ErrHostArgumentTransactionStagingWriterOwned` and preserves the orphan, then releases the child and verifies a subsequent open removes the orphan.
- Test commit: `0607c795e42072efa5e5ff83594aef627dc7911d`.
- Status addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_WINDOWS_CROSS_PROCESS_STAGING_RECOVERY.md`.
- Validation is pending. The test has not been executed on Windows; no compile, formatting, or test pass is claimed.
- Next: obtain a real Windows runner result, then add the complementary cross-process recovery-success case after a clean writer release.


## Strict stale staging lease marker validation — 2026-12-11

- Fixed a fail-open branch in `RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease`: malformed JSON previously skipped field validation but still proceeded with operator-authorized cleanup.
- Stale cleanup now requires a successfully decoded marker with supported version, positive PID, exact canonical root, 32 lowercase hexadecimal token, and valid RFC3339Nano timestamp. Invalid markers are preserved and cleanup aborts. No PID liveness inference was added.
- Implementation commit: `758aeb25facc75c302d8d4fc7e2c62bbd5c7b911`.
- Regression tests commit: `5e5a368ef38abfbcc8e044246b82647f8d938b51`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STRICT_STAGING_LEASE_MARKER_VALIDATION.md`.
- Validation is pending; no test or formatting pass is claimed.
- Next: inspect the new Actions run and obtain actionable logs, then run targeted tests on Linux and Windows plus the full matrix.


## Strict staging marker JSON protocol — 2026-12-11

- Stale writer lease cleanup now uses a JSON decoder with unknown-field rejection and requires exactly one JSON value; a second value or trailing garbage aborts cleanup.
- Added byte-preservation regression cases for unknown fields, concatenated JSON values, and trailing garbage.
- Implementation: `f58632feab1ca6b0ebe007f8e293a61632a34599`.
- Test commits: `2e9534b877238532e6c3966df739b5d4bd65579a`, `d6e126d477090d653ef754b96d02c5baf9a8e144`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STRICT_STAGING_MARKER_JSON.md`.
- Validation remains pending; no test pass is claimed.
- Follow-up: consider duplicate JSON object-key rejection if marker input is in a hostile trust boundary. Then run gofmt, focused tests, full tests, race, vet, and Windows native CI.


## Duplicate staging marker JSON keys — 2026-12-11

- Added recursive token-level duplicate object key rejection before decoding stale writer lease markers.
- Coverage includes duplicate root/marker keys, nested keys, objects inside arrays, malformed JSON, and multiple values; cleanup tests assert marker bytes are preserved.
- Implementation: `a16266122af0577ed447ae9f015645ce77e20bea`.
- Tests: `6b00d07e0208abfe0dcd623bf27045448541c2f0`, `cf8b9d913c56e7a635e635e3d47e5e898f00a159`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_DUPLICATE_STAGING_MARKER_KEYS.md`.
- No local Go test execution or successful CI result is claimed.
- Next: exercise crash/recovery lifecycle boundaries and move the main implementation effort back toward VBA language/runtime compatibility.


## VBA Like literal closing bracket — 2026-12-11

- `internal/runtime/like.go` now treats `]` as a literal when it is the first character in a Like character class, supporting forms such as `[]]` and `[!]]`.
- Added runtime tests for literal, negated, extended, ranged, and unterminated classes.
- Implementation: `362b7c91f90403673553c4244b7cbeb6b6cd46fa`.
- Tests: `aab78e659f68347de40ef619e8812c9a73e27fae`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_LIKE_LITERAL_CLOSING_BRACKET.md`.
- Validation has not yet been run; do not claim CI or local test success.


## Iterative VBA Like matcher — 2026-12-11

- Replaced recursive memoized wildcard matching with rolling-row dynamic programming to avoid input-proportional recursion depth and per-state map allocation.
- Added a 100,000-character regression case for wildcard matches and misses.
- Preserved the preceding literal closing bracket character-class support and its regression tests.
- Matcher: `117a522ce7ca6122f477b34422894030b8dc0b2e`.
- Long-input tests: `93b8d072b4c382bbe4a6e433b59ea68bd273a04b`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ITERATIVE_LIKE_MATCHER.md`.
- Local Go tests have not been executed; observe CI and do not claim success without actual job steps/results.


## Like matcher equivalence coverage — 2026-12-11

- Added exhaustive small-input comparisons between the iterative Like matcher and a bounded recursive test reference across literals, wildcards, digits, character classes, negated classes, and both compare modes.
- Added Like-level tests for CompareText/CompareBinary, Null/Error/Nothing propagation, invalid compare mode, supplementary UTF-16 pairs, and isolated surrogates.
- Tests: `4fbfe625f34b2fdd5b383d10579bfcaa5214f1f0` and `f9fabaa51bf7018cd1c24fca4adf226d540913e4`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_LIKE_MATCHER_EQUIVALENCE.md`.
- CI jobs in the preceding run failed before step initialization (`steps=null`); local Go tests have not been run. Do not claim validation success.


## Module-scoped Option Compare integration — 2026-12-11

- Added `internal/interpreter/module_compare_mode_test.go` to verify Text/Binary comparison in separately registered modules, caller-to-callee option switching, restoration after return, and `ExecuteModule` option selection.
- Commit: `82b4fb1f0c354d2c0a526199143a23413e59976d`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_MODULE_OPTION_COMPARE_INTEGRATION.md`.
- Actions run `48635333241` failed before job steps were initialized (`steps=null`); no local Go test execution is available in this session.
- Next: expand module compare integration across project-reference contexts and investigate the Actions runner initialization failures; then return to runtime semantics such as Select Case / With rather than over-investing in one operator.


## Option Compare across project references — 2026-12-11

- Added source-level integration tests in `internal/interpreter/project_execution_test.go` for a consumer calling a referenced library module with Option Compare Text, plus a three-project root → middle → leaf chain.
- Verifies callee module mode, caller/middle restoration, unchanged project default options, repeated calls, and shared coordinator depth returning to zero.
- Commit: `6c9c28057a160a5d295df4f9483bd95a53c22819`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_PROJECT_REFERENCE_OPTION_COMPARE.md`.
- Actions run `48635708144` failed before steps initialized (`steps=null`); no local test execution was available.
- Next: extend comparison semantics to `Select Case` / `Case Is` / ranges using each executing module's comparison mode, then audit `With` and object/member evaluation scopes.


## Select Case execution coverage — 2026-12-11

- Added `internal/interpreter/select_case_test.go`: module-scoped Option Compare Text/Binary for Select Case value and Case Is comparisons; inclusive range endpoints; Case Is operator boundaries; first matching clause short-circuit.
- No production code change: current `executeSelect` uses active `c.Options.Compare`; this increment locks down behavior.
- Commit: `16b5022c9450bf9a7ee5615fc22ea51fd69f4fc8`.
- Addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_SELECT_CASE_EXECUTION.md`.
- Actions run `48636133809` was queued at handoff; local Go tests were not run.
- Next: inspect Select Case semantics for invalid/reversed ranges, Null/Error/Empty coercion and selector evaluation count; add conformance tests and fix any semantic gaps. Then continue With receiver and control-flow interactions.


## Select Case evaluation-order regressions — 2026-12-11

- Added `TestSelectCaseEvaluatesSelectorOnceAndStopsEvaluatingLaterClauses`: the selector side effect must occur once, and a later Case expression must remain unevaluated after the first matching clause.
- Added `TestSelectCaseReversedRangeDoesNotMatch` for `Case 10 To 1`.
- Test commit: `93a31758fe311314481ef9faadf8a466a46f33e1`.
- No production semantics were changed: the current execution path already appears to evaluate the selector once and stop after the first matching clause; these tests make those guarantees explicit.
- Validation is pending. No local Go execution or successful CI result is claimed.
- Next: investigate Null/Empty/Error and mixed-subtype range behavior against VBA reference behavior; do not change coercion based on assumptions. Then run focused/full/race/vet and obtain actionable platform CI logs.


## With receiver validation regressions — 2026-12-11

- Added tests rejecting Null, Nothing, and scalar values as With receivers, with assertions that both receiver and UDT-cell stacks remain empty.
- Added a receiver-expression failure regression proving scope is not entered when evaluation fails.
- Test commit: `3ee5da9b6fb99f5225626fe842c2af477c05514e`.
- No production behavior or error mapping was changed. Exact VBA error numbers remain unverified and must not be inferred from the current generic interpreter error.
- Validation is pending; no local Go test or CI pass is claimed.
- Next: test receiver expression evaluation count and nested/member/indexed receiver side effects; verify VBA error mapping with a reference host, then investigate Select Case Null/Empty/Error coercion.


## With receiver evaluation guarantees — 2026-12-11

- Added `TestWithReceiverMemberExpressionIsEvaluatedExactlyOnce`: a factory object's `Target` member is read once while the With body mutates the returned object.
- Added `TestWithReceiverMemberFailureDoesNotEnterScope`: receiver lookup error is preserved, lookup occurs once, and With receiver/UDT-cell stacks remain empty.
- Test commits: `6fb69ecfcc5c45431548a8c1b199d804504798ef` and `4b8b9bd5bdf39e80405ce4e658006bc418572a5d`.
- No production semantics changed. Validation remains pending; no Go test or CI success is claimed.
- Next: cover indexed/default-property and nested receiver chains, then confirm VBA error mapping and resume Select Case Null/Empty/Error conformance.


## Indexed and nested With receivers — 2026-12-11

- Added `TestWithIndexedArrayElementReceiverMutatesReferencedObject` for `With targets(2)`, proving the selected array element's object is the active receiver and mutations reach that object.
- Added `TestWithNestedMemberReceiverUsesLeafObject` for `With parent.Child`, proving the leaf object rather than its parent receives implicit member access.
- Test commit: `ce00cbc604a073a79e4211ac1c6c14edd9c78a9a`.
- These are regression tests only; no production code changed. They have not been executed in this session, so do not report them as passing.
- Next: test side-effect order in indexed/default-property receiver expressions and object-reference ownership across nested With scopes; then investigate Select Case Variant coercion and get actionable CI diagnostics.


## With receiver identity stability — 2026-12-11

- Added `TestWithCapturesObjectReferenceWhenParentMemberIsReplaced`: the body replaces `parent.Child` but subsequent leading-dot access must continue to target the originally evaluated object, not the replacement.
- Test commit: `69b8300315caf557fe233956a7e3d4210ee8f758`.
- This is a regression assertion only; no production behavior changed and the test has not been executed here.
- The preceding Go 1.23 workflow run and Windows Automation run both failed. Fetching the Go job log returned Azure `BlobNotFound`, so the actual failure reason remains unavailable.
- Next: verify this object identity rule against a reference VBA host; add parameterized/default property receiver tests using existing host-member argument dispatch fixtures; recover usable CI diagnostics before claiming validation.


## With Property Get/Set receiver identity — 2026-12-11

- Added `TestWithPropertyGetReceiverKeepsOriginalClassInstanceAfterPropertySet` using real class modules, a Property Get returning an object, and a Property Set replacing that property during the With body.
- The test distinguishes three identities: the originally captured child (mutated), the replacement child (unchanged by the With body), and the holder's current child (replacement).
- It also checks With stacks, call stack, call depth, and execution depth are balanced after execution.
- Test commit: `d4a6966609b7cce71f92604c2af0d0a5c462fb2b`.
- This is a test-only change. It has not been executed in this session; no pass/CI claim is made.
- Next: run the focused test, then investigate object lease retention and cleanup on normal/error exits; expand indexed Property Get receiver coverage.


## Indexed Property Get/Set With receiver — 2026-12-11

- Added `TestWithIndexedPropertyGetReceiverKeepsOriginalInstanceAfterIndexedPropertySet`: a real class-module indexed Property Get returns an object; the body replaces that indexed property through Property Set; subsequent leading-dot access must mutate the originally captured object.
- The test checks the original object, replacement object, and holder's current indexed property independently, plus With/call/execution stack cleanup.
- Test commit: `c86f95eea5bdde45ab80125d9b58f326b58a84ef`.
- CI for the prior Property Get integration test commit `d4a6966609b7cce71f92604c2af0d0a5c462fb2b` reports failure in both Windows Native Automation and Go 1.23 jobs; job details are unavailable (`steps=null`). The new indexed-property test has not been executed here.
- No production code changed. Next: recover usable CI diagnostics or run locally, then test lease/retention cleanup and error-unwind behavior.


## With Property Get temporary lease lifetime — 2026-12-11

- Added `TestWithPropertyGetReceiverReleasesTemporaryObjectLeaseAfterBody` and a small owner-aware Host probe.
- The test drives `With holder.Value` where `Value` is a class Property Get returning a Host object. It checks mutation, expects exactly two live leases after `End With` (source variable + holder field), then checks all leases balance after context close.
- Test commit: `7e3d8c4d2459b99415a7376e13160e83f9fbd88b`.
- The test has not been executed. It is intentionally a regression probe: if the temporary Property Get lease is not released at With-scope exit, the live-reference assertion should expose it. No production behavior change is claimed.
- Next: execute this test; if it fails, trace temporary-result ownership and register the With receiver in the existing tracked cleanup/dependency pipeline, preserving retry behavior for failed Release.


## With receiver temporary ownership — 2026-12-11

- Production fix in internal/interpreter/context.go (executeWith): retain the evaluated receiver Variant separately from the borrowed With stack clone and release the original owned object-reference graph after the scope.
- Failed Release is not discarded: the exact receiver Variant is transferred to pendingVariantCleanup with a cleanupOwnerVariant dependency token. Existing EvaluationContext.Close retry logic drains this queue and preserves failures for another Close pass.
- The defer also runs while a body panic unwinds. A failed cleanup is queued before the panic continues; the original panic is not swallowed.
- Added TestWithReceiverLeaseReleaseFailureIsRetainedForContextRetry: injects one Host Release failure, asserts the With body still mutates the object, checks the pending cleanup queue, then verifies Context.Close retries and balances AddRef/Release.
- Production fix commit: 01c59386e836f133b84baa418b04f45dc9b6d181.
- Test import correction commit: c113adc810d824d9ee6697628292df1124998b37.
- Retry regression test commit: 90275f9b06c04f2a32b4851545e223aff3c2e2d2.
- Tests have not been executed locally in this session. Do not claim passing until CI or a local Go run confirms it.

- Follow-up hardening commit: dd6a7a9dae82686b30a9c57a1b6b3ced42e6a4b2 moves the receiver cleanup defer ahead of receiver-kind validation, so an evaluated but unsupported receiver (including a composite value containing object references) is also released or queued for retry.
- Re-ran failed jobs for workflow run 48657110093; both jobs failed again and their log blobs remain unavailable (BlobNotFound). The follow-up hardening commit has not yet been validated by CI.


## Nested With and Resume continuation receiver ownership — 2026-12-11

- Added TestNestedWithPropertyGetReceiversReleaseAtTheirOwnScopeExit: nested With scopes each evaluate the Property Get receiver and must release their own temporary lease without disturbing the outer scope.
- Found a continuation lifetime hazard: executeWith copies the active With stack into resumeContinuationError, but Variant.Clone deliberately does not retain Host reference ownership. Releasing the original Property Get result on scope unwind could leave the resumed statement using an unowned Host receiver.
- Production fix in executeWith: when the returned error chain contains a resumeContinuationError, transfer the original receiver Variant to the tracked pendingVariantCleanup queue instead of releasing it immediately. Context.Close drains the tracked owner after all execution has completed. This intentionally conservative lifetime keeps the continuation safe, but can retain the lease longer than strictly necessary.
- Added TestWithPropertyGetReceiverRemainsOwnedAcrossResumeNextContinuation to exercise a real class Property Get, fault inside With, Resume Next into the remaining leading-dot statement, and eventual balanced release at Context.Close.
- Added comments clarifying that borrowed continuation stacks require an Environment/frame owner or an explicit tracked temporary owner.
- Commits: nested With test c0dae8bdbeb967ddc6d3447163d52828baa885e6; Resume ownership fix 74022d365d22625465b1b79d12f33b456f8a4e15; Resume integration test b13a4c83d4e6a87fee2a42306f95132dce2cac8e; ownership comments 7b80f6b017446a23d10fae7587fe25c1df444d19.
- No test pass is claimed. CI job logs for recent failures have returned BlobNotFound, and no local Go test run has been performed.


## Abandoned Resume continuation coverage — 2026-12-11

- Added TestWithPropertyGetReceiverRemainsOwnedWhenResumeContinuationIsAbandoned. It raises from inside a Property Get-backed With, routes control to an error handler, explicitly disables the handler and jumps away without Resume, then verifies the skipped With tail did not mutate the object and the transferred receiver owner remains queued until Context.Close balances the leases.
- This locks down the conservative ownership rule for both continuation outcomes: resumed continuations retain the receiver through replay; abandoned continuations retain it until context teardown. Early release at recovery consumption remains deferred because continuation snapshots are cloned and can be copied through multiple error-handling layers without an explicit disposal protocol.
- Test commit: 08123e27c41c30e54ded6fafdec33f696d68a7c1.
- No test pass is claimed; run CI and inspect logs when the Actions API exposes them.

- CI for test commit 08123e27c41c30e54ded6fafdec33f696d68a7c1: workflow run 48658561984 completed with both Go 1.23 and Windows Native Automation jobs failing. The jobs endpoint again returned steps=null and logs_url=null, so failure causes remain unknown; do not attribute them to the new test without logs.

## With receiver cleanup failure under Resume Next — 2026-12-11

- Added `TestWithReceiverCleanupFailureUnderResumeNextContinuesAndRetries` in `internal/interpreter/with_statement_test.go`.
- The test injects one Host Release failure for a class Property Get receiver while `On Error Resume Next` is active. It verifies the With body mutation, continuation to the next statement, one retained pending Variant cleanup obligation, balanced execution/With stacks, and successful cleanup retry during `EvaluationContext.Close`.
- Test commit: `7b9135d0a6067304da375e61a5f7b5bab9b678da`.
- Devlog: `docs/DEVLOG_2026-12-11_WITH_RESUME_NEXT_CLEANUP_FAILURE.md`.
- Status: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_WITH_RESUME_NEXT_CLEANUP_FAILURE.md`.
- Validation is pending. No local formatting, compilation, test, race, vet, or CI pass is claimed.
- Next: inspect the workflow result, then cover a cleanup failure while a Resume continuation is being transferred so the continuation's borrowed With stack remains backed by a tracked receiver owner.


## Nested With cleanup failure under Resume Next

Date: 2026-12-11

- Added `TestNestedWithCleanupFailureUnderResumeNextRestoresOuterReceiver` in `internal/interpreter/with_statement_test.go`.
- The regression nests a Property Get receiver that owns a Host object-reference lease inside an ordinary outer `With` receiver, injects one failure into the inner receiver's `Release`, and executes the following outer leading-dot assignment under `On Error Resume Next`.
- It asserts that the inner body mutation completes, the cleanup failure is handled, the outer receiver is restored and remains the target of the next leading-dot assignment, exactly one pending cleanup obligation is retained, execution stacks are balanced, and `EvaluationContext.Close` retries the lease to a balanced final count.
- Commit: `53850e979337be8612ac2c6bcad8589ebc559e6d`.
- Validation: the GitHub commit-workflow query returned no runs for this SHA; no local Go toolchain/test execution is available in this editing pass. Do not claim this test or the full suite passed.
- Next: execute the focused interpreter test, `go test ./...`, and `go test -race ./...` on a functioning runner. If the regression fails, repair the continuation/With restoration path rather than weakening its assertions.


## Resume continuation receiver cleanup retry — 2026-12-11

- Extended `TestWithPropertyGetReceiverRemainsOwnedAcrossResumeNextContinuation` to inject one Host Release failure during `EvaluationContext.Close` after a Property Get-backed `With` receiver has been transferred to the tracked cleanup queue by a Resume Next continuation.
- The test now verifies that the first context close reports the cleanup failure, does not falsely report all references balanced, and a subsequent `Close` retries retained cleanup until AddRef/Release counts balance.
- The assertions intentionally avoid assuming the order in which context teardown releases unrelated owners sharing the same Host object.
- Commits: `455bf0c869b01c4512c0cb917f1281095d3ab90d` (initial regression) and `9847272f2db02e43a08bffc26f6503a208cbb2f7` (remove teardown-order assumptions).
- Validation remains pending: no local Go test execution was available in this pass, and no passing CI run is claimed. Run the focused test, `go test ./...`, and `go test -race ./...`.
- Next: inspect broader context teardown ordering and retry semantics across pending Variant, clone, LValue, Host lease, and enumerator cleanup queues; ensure retry order respects registered cleanup dependencies and that repeated `Close` remains safe after partial success.

- CI observation after this change: push workflow run `48662548574` completed with both `Windows native Automation (Go 1.23)` and `Test (Go 1.23)` jobs failing. GitHub job-log retrieval returned `BlobNotFound` (404), and the jobs endpoint exposed no step details. The failure cannot be attributed to this regression or to platform setup without logs; investigate the workflow/artifact retention path and reproduce with a local Go 1.23 runner before changing implementation.


## Context teardown dependency integration — 2026-12-11

- Added `internal/interpreter/context_cleanup_dependency_order_test.go` with `TestContextCloseRetriesEnumeratorBeforeReleasingDependentHostLease`.
- The integration test registers a Host ByRef lease before its dependent For Each enumerator, injects one enumerator-close failure, and verifies `EvaluationContext.Close` does not release the backing lease while the enumerator token remains pending.
- It then retries Close and asserts the enumerator is retried before the lease, both dependency tokens complete, the cleanup registry validates, and the context reaches its closed state.
- This covers the cross-layer dependency direction where acquisition order differs from required teardown order; it exercises the actual Context cleanup queues rather than only the standalone dependency registry.
- Commit: `34bbf0df089c7e0a885f9e080f0af45c011cf2b8`.
- Validation pending: no local Go toolchain run was performed. The previous CI job logs were unavailable (`BlobNotFound`); do not claim this new regression or the full suite passed until verified.
- Next: inspect CI infrastructure/log retrieval, run focused interpreter cleanup tests plus `go test ./...`, `go test -race ./...`, and then extend dependency integration to callback reentrancy that transfers new work while a detached Close batch is being drained.


## Cleanup ledger validation API — 2026-12-11

- Added `EvaluationContext.ValidateCleanup()` and sentinel `ErrCleanupDiagnosticsInvalid` in `internal/interpreter/context_cleanup_validation.go`.
- The validator consumes the detached `CleanupDiagnostics` snapshot and aggregates live consistency defects: dependency-registry invariant failures, queue/token count mismatches, missing/foreign/duplicated/misowned queue tokens, and Environment slots retaining foreign or completed/unregistered tokens.
- Historical `RegistrationErrors` are intentionally not treated as current corruption: registration may have degraded while a fallback cleanup path subsequently discharged the resource. The API is a point-in-time diagnostic, not a concurrency barrier.
- Added tests for a clean Context, a consistent pending Enumerator, duplicate/misplaced queue token, foreign Environment registry token, and a completed token still attached to an Environment slot.
- Commits: `7e9f806dbd99d49c0e56122756c214ca80dea0b8` (validator) and `e3987042190b139b55366c399478af31e5c77d7f` (tests).
- CI run `48663253406` failed both Go 1.23 jobs. Job records contain no steps/log URLs; fetching the Linux job log returned `BlobNotFound` 404. The workflow `.github/workflows/ci.yml` already uploads test/runner logs as 14-day artifacts, but this pass did not retrieve those artifacts. Failure cause remains unknown; do not attribute it to the changes.
- Validation pending: no local Go toolchain available in this pass. Run gofmt, focused tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` before treating the API as verified.
- Next: expose validator coverage through public package tests where appropriate, then review whether `CleanupDiagnostics` itself can take a consistent snapshot during concurrent Host callback registration; do not add locking across callbacks or turn diagnostics into a teardown admission barrier.


## Cleanup validator clone-rollback fallback coverage — 2026-12-11

- Extended `internal/interpreter/context_cleanup_validation_test.go` with `TestValidateCleanupReportsUntrackedCloneRollbackHandle`.
- The test creates a real `runtime.PendingObjectReferenceCleanup` by injecting a partial object-reference clone failure and a rollback Release failure, then models the Context's registration-failure fallback by placing the still-live handle in `pendingCloneCleanup` without a dependency token.
- `ValidateCleanup` must report `ErrCleanupDiagnosticsInvalid` and identify the `clone-rollback` queue plus the missing token. The test then retries the handle successfully so it does not leave its fake lease pending.
- Commits: `2e48abc634264b5a451d32e765921a1775a228a3` (coverage) and `cd22132a47eeeffeb1b15adab8d845e62d90fcf0` (import/format cleanup and explicit test-handle release).
- Validation remains pending: no local Go toolchain execution is available through the current repository connector. CI run `48663253406` exposed no step logs and no downloadable artifacts; failure cause remains unknown.
- Next: expand validator tests to cover every tracked cleanup queue's missing/foreign/duplicate token paths, then decide whether Context diagnostics need a dedicated ledger lock or explicit quiescent-only contract. Do not introduce a lock across Host callbacks.


## Clone rollback retained-handle ledger validation — 2026-12-11

- Extended `CleanupDiagnostics` to inspect the live `pendingCloneCleanup` queue against `cloneCleanupRetained` without requiring the retained set to equal the queue. That distinction is intentional: Close detaches a batch while invoking Release callbacks, so retained handles may legitimately exist without a queue entry during an in-flight callback.
- New diagnostics identify queue entries with no retained marker, duplicate queue entries that point to the same `PendingObjectReferenceCleanup`, and impossible nil keys in the retained set. `ValidateCleanup` now aggregates these as `ErrCleanupDiagnosticsInvalid`.
- Added `TestValidateCleanupChecksCloneRetentionLedger` covering all three defects. Test fixtures create actual Runtime rollback handles by injecting partial object-reference acquisition failure plus a failed rollback Release; tests retry those handles successfully before returning.
- Commits: `a95b6ede7794b7eeffdaa395ea69d521546c450f` (diagnostics), `ff836ec089247bad72d3d41e84ffba675353fb82` (validator), `f48f00614b81972b55bae5903155232b208bf59b` (tests), `35a4fceb557d678f651f31ac1ca0aacd00cd759a` and `2a321a3d0cc9bb8068ecfbb63856f99454b75694` (self-contained fixture corrections), `6d5b341f79dce8ed764a7d688dde9b0d955c83fa` (diagnostic field formatting).
- CI remains inconclusive: latest run `48664170247` failed both Linux and Windows jobs, but the GitHub job records expose neither step details nor logs and the run has no artifacts. Local `go test` was not run because the repository cannot be cloned into the current container (outbound GitHub DNS is unavailable); the installed Go toolchain alone is not sufficient to validate the remote source.
- Next: inspect the repository's cleanup diagnostics and test every queue's ownership transfer edge. Keep the detached-batch exception explicit and avoid making `ValidateCleanup` require a quiescent queue/retained-set equality that would reject legitimate reentrant cleanup.


## Validator quiescence contract and fixture cleanup — 2026-12-11

- Clarified `ValidateCleanup` is intended for quiescent lifecycle boundaries. `Close` detaches batches while invoking Host callbacks, so a diagnostic taken from inside such a callback may legitimately observe temporary queue/token count mismatches; the validator is not a synchronization barrier.
- The clone-retention tests now discharge their synthetic dependency tokens after retrying the Runtime cleanup handles, keeping each fixture internally tidy.
- Commits: `56e0668a11b672fcd22db2edae1a308d90b3a3b1` (quiescence contract) and `9763813f6afe2701b4f5143d843fcd49a0603bcc` (fixture token completion).
- No Go test run has completed in this environment. `go version` is available locally, but outbound GitHub DNS is unavailable, so the complete repository cannot be cloned for `go test`, race detection, vet, or full-tree gofmt. The latest GitHub Actions run records still report failure without step logs or artifacts; this does not identify a source failure.


## Cross-queue missing-token coverage — 2026-12-11

- Added `TestValidateCleanupReportsMissingTokensAcrossEveryQueue`, constructing one untracked pending entry in each Context cleanup queue: Host lease, Enumerator, transaction, Clone rollback, Variant, persistent LValue, and procedure frame.
- The regression requires `ValidateCleanup` to identify every queue rather than silently accepting missing dependency tokens in less frequently exercised queues.
- Commit: `bffedafa9d4eca538c4310fec369ccdb0d6d7c52`.
- Validation remains pending; CI job logs and artifacts are still unavailable, and the local environment cannot retrieve the full repository from GitHub.


## Completed Clone rollback handle retained-state validation — 2026-12-11

- `CleanupDiagnostics` already counted completed handles in `cloneCleanupRetained`, but `ValidateCleanup` previously ignored that count. A completed Runtime rollback handle must be removed from the retained set after successful retry; keeping it is stale ownership bookkeeping.
- `ValidateCleanup` now reports `ErrCleanupDiagnosticsInvalid` when the retained set contains completed handles. The check is scoped to the quiescent lifecycle boundary documented above; do not use it as a concurrent synchronization barrier.
- Added `TestValidateCleanupRejectsCompletedRetainedCloneHandle`, which obtains a real `PendingObjectReferenceCleanup` through a partial clone rollback failure, successfully retries it, deliberately leaves it in the retained set, and verifies the validator rejects the stale marker.
- Commits: `0d94689920cd1650d0a158a503a1c4d2b1971049` (validator) and `011d060d56ea083168864f985d84a67386a3e3aa` (regression test). An intermediate diagnostic-field experiment was reverted and leaves no code change.
- Validation: source was reviewed through GitHub file retrieval. No local Go test run is available because the complete repository cannot be fetched into the current container. Latest workflow failures still have `runner_id: 0`, no executed steps, no logs, and no artifacts, consistent with runner provisioning/dispatch failure rather than an identified code failure.


## Clone rollback retained-handle queue reachability validation — 2026-12-11

- Extended `CleanupDiagnostics` with `CloneCleanupRetainedWithoutQueue`, counting non-nil handles present in `cloneCleanupRetained` but absent from `pendingCloneCleanup`.
- `ValidateCleanup` now rejects such orphaned retained handles at its documented quiescent lifecycle boundary. This complements the existing checks for queue entries without retained markers, duplicate queue handles, nil retained keys, and completed handles left retained.
- The check intentionally does not treat a detached in-flight Close batch as a synchronization-safe state: validation remains a point-in-time diagnostic and must be used only after callbacks/batches have settled.
- Added `TestValidateCleanupRejectsRetainedCloneHandleMissingFromQueue`, using a real Runtime `PendingObjectReferenceCleanup` created by partial clone rollback failure.
- Commits: `f04b2a8507375e912cf777b874c34ddf4368feb7` (diagnostic inventory), `bcc6d0dc3631bb800e81745e491f454cf6698939` (validator), `d619355bc56d4271620cce21e6830e857dd1eb25` (regression test).
- Validation: GitHub source retrieval confirms the changes are present. A full local `go test` remains unavailable because this container cannot resolve/fetch GitHub; CI outcomes must be inspected separately and no test pass is claimed.

- Added `TestValidateCleanupAcceptsQueuedRetainedCloneHandle` to guard against false positives for the valid queue-plus-retained-marker state. The diagnostic struct was gofmt-aligned after adding the new field.
- Follow-up commits: `f88e13ea86e9e419590e1985ebe7e63a193fd6ba` (formatting) and `86e43d2f5ac422213ca9830fc89ea66c019c2c03` (valid-state regression test).

 
## Enumerator / Host lease reverse acquisition-order regression — 2026-12-11

- Audited the two dependency-linking paths: when a Host lease is retained after an Enumerator, `retainPendingHostLeaseCleanup` must add the Enumerator-before-lease edge; when the lease is retained first, `linkEnumeratorAndHostLeaseDependencies` adds the same edge as the Enumerator arrives.
- Added `TestContextCloseLinksEnumeratorAndLaterHostLease` to exercise the previously uncovered Enumerator-first order. It verifies the dependency edge, failed Enumerator close retaining the backing lease, successful retry order, and empty/valid registry after completion.
- Existing `TestContextCloseRetriesEnumeratorBeforeReleasingDependentHostLease` continues to cover lease-first acquisition. Both paths now have direct regression coverage.
- Test commit: `e7a701c02f42df482c4b7640a8146f43dcf77f8c`.
- Validation: source was pushed and retrieved from GitHub. Full Go tests and gofmt remain unexecuted in this environment; do not claim a test pass. Recent CI jobs still return no runner steps or logs, so their failure cannot be attributed to this change.

 
## Deep cleanup dependency graph cycle detection — 2026-12-11

- Replaced recursive DFS in `CleanupDependencyRegistry.AddCleanupDependency` with an explicit worklist and visited set. The edge direction and cycle rejection semantics are unchanged: a dependent must complete before its prerequisite.
- Motivation: dependency graphs are built from runtime-owned cleanup obligations, so an unusually deep but valid chain should not consume one Go call frame per edge during cycle checks.
- Added `TestCleanupDependencyCycleDetectionHandlesDeepChains`: constructs a 12,000-token acyclic chain, validates it, attempts the closing edge and expects `ErrCleanupDependencyCycle`, revalidates the unchanged graph, then completes tokens in dependency order.
- Implementation commit: `3674695e7378f3d2467777d41470d4193048ff46`.
- Regression test commit: `80044b4e2841afd017dd0938e469c15644103543`.
- Validation: changes are present on `main`; full `go test`, race tests, and gofmt have not been run in this environment. CI jobs have historically failed before exposing runner steps/logs; no test pass is claimed.


## 2026-12-11 — Root-relative Recovery Gate cross-process regression

- Added `TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess` in `host_argument_transaction_mutation_batch_recovery_gate_test.go`.
- The parent process acquires the gate through `acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot`; a separately started test process opens the same lease store and attempts acquisition through the same root-relative API.
- The child must time out while the parent owns the gate. This exercises the root-relative production path across process boundaries, rather than testing only the legacy pathname opener.
- Commit: `7c366fc2df8c5c3121f35deb453b3b997ca966fc`.
- Validation: no workflow run was returned for this commit, and no local Go execution is available in this workflow. The regression is committed but **not verified as passing**.
- Next: obtain actionable Linux/Windows CI execution; then add deterministic root-replacement tests around the root-relative acquisition path and audit remaining recovery store operations for any pathname-based access that bypasses the captured root identity.


## 2026-12-11 — Cleanup dependency graph cycle validation

- Strengthened `CleanupDependencyRegistry.validateLocked` with iterative Kahn topological validation. The normal `AddCleanupDependency` path already rejects cycles; the validator now also catches a corrupted graph whose forward and reverse indexes are mutually consistent but cyclic.
- The check is non-recursive and O(V+E), preserving support for deep cleanup graphs without consuming one Go stack frame per node.
- Added `TestCleanupDependencyValidateRejectsConsistentCycle`. It injects a three-token cycle directly into both indexes, verifies both `Validate` and `SnapshotWithDependencies` report `ErrCleanupDependencyInvariant`, then repairs the test fixture and discharges all tokens.
- Commits: `d1533ddcf65f7298b3c5b42594578e4264170a56` (validator) and `2cb9972bbc502ec1762d2aebaafe680b97df06ff` (regression).
- CI run `48670074687` was created for the test commit but both Linux and Windows jobs failed with empty step lists and no logs. This does not establish a source-level test failure or a pass. No local full-tree Go test was run.
- Next: restore actionable CI execution; add targeted invariant cases for empty/orphan dependency index buckets and exercise graph validation against larger sparse graphs; then continue the cleanup ledger's ownership-transfer/reentrant callback audit.


## 2026-12-11 — Cleanup dependency index bucket invariants and sparse graph coverage

- Tightened `CleanupDependencyRegistry.validateLocked`: a forward dependency bucket (`mustCompleteBefore`) or reverse bucket (`dependentsByPrerequisite`) with a nil/empty adjacency map is now rejected as stale index state. Normal completion deletes empty buckets, so retaining one indicates bookkeeping drift.
- Added `TestCleanupDependencyValidateRejectsEmptyIndexBuckets`, covering nil and allocated-empty buckets in both indexes. Each case checks both `Validate` and `SnapshotWithDependencies`, removes the injected corruption, and drains the tokens.
- Added `TestCleanupDependencyValidateHandlesLargeSparseGraph`: 20,000 vertices, 2,000 disjoint dependency edges, and the remaining vertices isolated. It validates the graph, completes edges in dependency order, drains isolated vertices, and validates the empty registry.
- Commits: `85bcd167641d9267ed65f73011fb40b84339164b` (invariant checks), `0c30e665a67bbbf81a089743c2bcda23e48a9036` (empty-bucket regression), `f539e05935808671ae08164dd38534fd951d5413` (large sparse graph regression).
- Validation: source commits are present on GitHub. No local Go test, race, vet, or gofmt execution is available here. CI results must be checked; no test pass is claimed.
- Next: add consistency tests for non-empty adjacency buckets whose edge cardinality/index differs in duplicate or stale states; then continue the reentrant cleanup callback and ownership-transfer audit.


## 2026-12-11 — One-sided cleanup dependency index regression

- Added `TestCleanupDependencyValidateRejectsOneSidedEdges` for both corruption directions: a forward edge without its reverse index and a reverse edge without its forward index.
- Each case verifies `Validate` reports `ErrCleanupDependencyInvariant`; `SnapshotWithDependencies` retains the best-effort edge view (one edge for forward-only corruption, zero for reverse-only corruption) while returning the invariant error; the fixture is then repaired and the tokens are completed.
- Commits: `1cc31956c0806c2b2e73e08d2ecf43146ce61f0a` (initial regression) and `14ac42c71e5fa2a57e3dfd3e9639fb0095d81983` (correct snapshot cardinality expectation for reverse-only corruption).
- CI for the prior sparse-graph test commit `f539e05935808671ae08164dd38534fd951d5413` reports both jobs failed with `steps: null` and `logs_url: null`; no test execution is evidenced. No local Go test/gofmt/race/vet run is available.
- Next: continue callback reentrancy and ownership-transfer audit; restore actionable CI before claiming verification.


## 2026-12-11 — Reentrant Context.Close callback ownership regression

- Added `TestContextCloseCallbackReentryDoesNotStealRetryOwnership` in `context_close_reentrant_callback_test.go`.
- A retained transaction cleanup callback calls `Context.Close` recursively, then returns an injected first-attempt failure. The test requires the nested call to return `ErrEvaluationContextCloseReentrant`, the outer call to retain its original token/queue ownership, `ValidateCleanup` to accept the quiescent retry state, and a later Close to retry exactly once and finish teardown.
- Commit: `1c76c2715cd1a9b71dd716696e9a03d0dbc293af`.
- This adds direct coverage for the closeActive single-teardown-owner guard and its interaction with retry ownership. It does not change production behavior.
- Validation: source/test committed; no local Go test, race, vet, or gofmt run is available. CI must be inspected; no pass is claimed.
- Next: extend the reentrancy matrix to callback-driven admission attempts across host lease, enumerator, transaction and environment cleanup; then audit ownership transfer when a callback completes an obligation through a second owner.


## 2026-12-11 — Reentrant cleanup queue handoff coverage

- Extended `context_close_reentrant_callback_test.go` with `TestContextCloseReentrantQueueHandoffRetainsNewObligation`.
- Table-driven coverage exercises both the Enumerator and Host Lease queues. Each callback recursively calls `Context.Close` (which must return `ErrEvaluationContextCloseReentrant`) and transfers a fresh retry obligation into its currently executing queue.
- The outer Close must stop with `ErrHostCleanupPending`, retain exactly one new queue entry, and leave `ValidateCleanup` clean. A later Close must invoke the transferred callback exactly once, drain the queue, and finish teardown.
- Commit: `50e477c5e01db37737a92f7e822b138ae3df06bc`.
- No production code change was needed: the existing detached-batch and retry-queue handoff protocol is the behavior under test. No local Go test/race/vet/gofmt run is available; CI status is recorded separately and is not treated as a pass without executable job steps/logs.
- Next: test cross-queue handoff in both directions while nested Close is attempted, especially Enumerator -> Host Lease and Host Lease -> Enumerator; then inspect ownership/token identity under a callback that completes an obligation through a second owner.


## 2026-12-11 — Cross-queue handoff under reentrant Close

- Added `TestContextCloseReentrantCrossQueueHandoffRespectsPhaseOrder` to `context_close_reentrant_callback_test.go`.
- Enumerator -> Host Lease: the callback attempts nested Close and registers a lease. Because Host Lease is a later phase, the outer Close must safely drain it in the same pass.
- Host Lease -> Enumerator: the callback attempts nested Close and registers an enumerator after the Enumerator phase has passed. The outer Close must stop with `ErrHostCleanupPending`; the next Close drains the enumerator.
- Both paths assert nested Close rejection, exact callback counts, final closed state, and `ValidateCleanup` at stable boundaries.
- Commit: `37c6b92e28a1a9387dbc95a5215154105190baa5`.
- No production change. No local Go test/race/vet/gofmt run is available; inspect CI execution evidence before treating the test as verified.


## 2026-12-11 — Stale queue entries after external cleanup completion

- Added `CleanupDependencyToken.IsCompleted()`, which checks completion and registry membership under the registry mutex. This allows queue owners to distinguish an already-discharged obligation from a pending token that is merely blocked by dependents.
- Updated the Enumerator, Host Lease, and rejected Host transaction cleanup drains in `EvaluationContext.Close`: when a queued token has already been completed by another owner, discard the stale queue entry without invoking the release callback a second time.
- Added table-driven `TestContextCloseSkipsQueueEntryCompletedByExternalOwner`. It simulates an adapter/secondary owner executing the release and completing the shared token while the Context's queue entry remains present; Close must drain the stale entry, call the release exactly once overall, and leave the cleanup ledger valid.
- Commits: `48419c54e45ae93ec25e2eb4d60e5adfe8a4fa60` (token completion query), `46fae4ec419196404de4c9c63335271b8a0f1ba9` (Close behavior), `6ac41954a94e6cd8635fc6c031173fa1909816e3` (regression test).
- Validation: source changes are committed. No local Go test/race/vet/gofmt run is available. CI must be inspected for actual executed steps/logs; a job conclusion without runner steps is not evidence of test execution.
- Next: audit every tracked cleanup queue (including Clone rollback, Variant, LValue, and Environment) for the same stale-completion race; then test owner transfer while a retry is in flight and ensure stale owners cannot complete or requeue the transferred token.


## 2026-12-11 — Extend stale-completion handling to Variant and LValue queues

- Continued the audit beyond Host Lease, Enumerator, and Host Transaction. The Clone rollback, temporary Variant, and persistent LValue queues also retained tracked tokens and could encounter an obligation discharged by a secondary owner before Context.Close drained the stale queue entry.
- Updated the Clone rollback drain to discard an already-completed token and clear the matching `cloneCleanupRetained` deduplication marker. Updated temporary Variant and persistent LValue drains to discard completed tokens without invoking object-reference release a second time.
- Added `TestTrackedVariantQueuesDiscardExternallyCompletedTokens`, covering both temporary Variant and persistent LValue queues. The test simulates a borrower/proxy owner releasing the object graph and completing the token before Context.Close; Close must not release it again and must leave a valid empty cleanup ledger.
- Commits: `d0120b4bd897f01e0da50020ccf673356c9ff97f` (queue handling) and `1488096649a206f74d6eb57e1a75c72019b08551` (regression coverage).
- Validation: no local Go test/race/vet/gofmt execution is available. CI run results must be checked for actual steps and logs; a job failure with null steps/logs is inconclusive.
- Remaining audit: Environment/procedure-frame token detachment, Clone rollback retry-handle identity, and whether diagnostics should report stale completed queue entries distinctly instead of treating them as valid pending queue ownership.


## 2026-12-11 — Environment indexed LValue stale-token cleanup

- Extended the stale-completion audit into Environment-owned indexed LValue snapshots. These entries carry acquisition-time dependency tokens, but a borrower/proxy owner can discharge the shared snapshot before Environment.Close reaches its fallback queue.
- Environment.Close now checks the entry token's completed state before invoking object-reference release. Completed entries are discarded; live entries retain the existing retry behavior and exact token identity.
- Added `TestEnvironmentCloseSkipsExternallyCompletedLValueSnapshot`: an external owner releases the snapshot and completes its token before Environment.Close. The regression requires exactly one release, an empty LValue queue, completed Environment teardown, and zero pending cleanup tokens.
- Commits: `250b27641d7f3390d23c06e39428c362e01b7246` (production fix), `ace5289e3469c6e6153562441b2f7a43545ce669` (regression test).
- Validation remains pending CI; no local Go test/race/vet/gofmt execution is available.
- Follow-up: inspect Environment-owned Clone rollback queue for equivalent completed-handle stale entries and strengthen its diagnostics/identity invariants without changing retry semantics.


## 2026-12-11 — Environment Clone Rollback stale-handle cleanup

- Audited the Environment-owned Clone Rollback queue. The same `PendingObjectReferenceCleanup` handle is also registered in the Environment owner-token diagnostic registry; a secondary owner can successfully retry that exact handle before the ordered Environment queue drains it.
- Environment.Close now checks the handle's authoritative `Status()` before retrying. A completed handle is removed from the queue's deduplication set and discarded. A handle still in progress or still pending is not skipped and continues through the existing retry path, preserving retry ownership and failure semantics.
- Added `TestEnvironmentCloseDiscardsExternallyCompletedCloneRollbackHandle`: inject one failed rollback release, transfer the exact handle to the Environment queue, complete it through a secondary Retry, then Close. The test asserts no extra release attempt, empty queue and owner diagnostic registry, closed Done notification, and completed Environment teardown.
- Commits: `53272c43ae6f39d4bfdf7197e2066e85f71f16c0` (production fix), `5cab8c527d494ec6ef03c7a27dacb48d300c4442` (regression test).
- Validation: no local Go test/race/vet/gofmt execution is available. Inspect CI job steps/logs before treating the workflow conclusion as a test result.
- Follow-up: exercise the narrow concurrent window where a secondary Retry completes after Environment's status preflight but before its own Retry call; confirm the runtime handle serializes this race and that duplicate Retry is idempotent.


## 2026-12-11 — Environment-first Clone Rollback retry race

- Added `TestExternalCloneRetryCannotStealEnvironmentInFlightRetry` to complement the existing external-owner-first race test.
- The regression lets Environment.Close pass its status preflight and enter the blocking Host Release callback. A secondary owner then calls Retry on the same handle and must receive `ErrObjectReferenceReleaseInProgress`; it cannot execute another Release or take over the Environment's detached retry batch.
- After the callback is released, Environment.Close completes, a subsequent Retry is idempotent, and the release count remains exactly two (the initial injected failure plus one successful retry).
- Test commit: `b9c00e8a8b137521d2640f35be9700a46d0ae4aa`.
- Together with `TestEnvironmentClosePreservesCloneCleanupRetainedDuringExternalRetry` and the runtime-level concurrent Retry test, both owner orderings now have deterministic regression coverage.
- Validation: no local Go test/race/vet/gofmt execution is available. CI status must be inspected for actual runner steps and logs; no test pass is claimed.


## 2026-12-11 — Cleanup dependency ownership handoff races

- Added `TestCleanupDependencyOwnershipTransferRejectsStaleOwners`: stale callback transfer is rejected with `ErrCleanupDependencyOwnerMismatch`, current ownership/counts remain unchanged, and the obligation can still complete.
- Added `TestCleanupDependencyRegistrationRacesPrerequisiteCompletion`: 256 deterministic subtests race edge registration against prerequisite completion and verify either edge-first blocking or completion-first rejection, followed by a full drain and registry validation.
- Test commit: `a22108757137dee6684c32f4c61fe8f64b2c61e6`; status addendum: `b9fb21d91619a99afb1cdc071557f54cf82c662e`; README index: `4f885fc3840c9bb738187e8ee98c90e2ad589212`.
- Validation: not executed locally. Do not claim passing until Go 1.23 focused/full/race/vet/format checks run on an assigned runner.
- Next: extend reference-model operations to include ownership transfers and stale-owner attempts, then continue reentrant callback and Context.Close retry auditing.


## 2026-12-11 — Cleanup event-history validation and ownership model

- CleanupDependencyRegistry.Validate now verifies bounded event history, nonzero strictly increasing event sequence values, event sequence values not beyond the latest issued sequence, and no premature event-sequence exhaustion flag.
- Added event-history corruption and valid rolling-window tests.
- Extended deterministic ownership reference-model coverage with registration, Transfer, TransferFrom, stale-owner rejection, and completion; 4,000 operations check owner ledger and Validate after each operation.
- Commits: ed7fd4212eef0a426aa2bacd3a926a15666a54f7, 631bd4ca5d94d9d2b74ee6c8b85eebfce964a5d5, 3c7dde7bd9741ea2ed595b9f889b9ef34bdea932, ce00998f948e9cac31ab91f11f04f51a54b405c2, 7f372244aa12875faf0cafcf07203c58d975c5df, a2d3508aed42d26d41d8804274467104d6608b2e.
- Validation: not run locally. No passing test, race, vet, or formatting claim.
- Next: verify Go 1.23 CI, add diagnostic sequence boundary invariants, continue Context.Close retry and reentrant callback audit.


## 2026-12-11 — Cleanup event sequence exhaustion boundary

- Changed event sequence recording so emitting MaxUint64 immediately marks the sequence space exhausted. Later diagnostic events are ignored without wrapping or mutating retained history.
- Registry validation now enforces exhaustion/counter agreement, nonempty retained history after issuing any sequence, and equality between the latest retained event and the sequence counter.
- Added corruption regressions and a MaxUint64 boundary test.
- Commits: 528e40d1cc2aa79997d72b1aad2658028687e10c, f34e98c5b79fae91a0535d3cdc52c3037086eddb.
- Validation: not executed locally; do not claim tests passed until Go 1.23 CI provides successful job results.
- Next: run full validation and audit leftover cleanup tokens across Context.Close retry passes.


## 2026-12-11 — Context.Close final cleanup dependency gate

- Added a final atomic dependency-registry snapshot and Validate check before Context.Close sets closed state.
- Any outstanding dependency token now blocks terminal close and returns ErrHostCleanupPending with deterministic owner/count detail. This protects against future cleanup queues registering obligations without being included in the explicit queue checklist.
- Added TestEvaluationContextCloseRetainsContextForOrphanedCleanupDependency, proving failed Close remains sealed/retryable and succeeds after the token completes.
- Commits: 8afcbdfe9dc2d5d8377fa58ee8f01c87b59d7a78, a12e387e324affa97dd30978d7d1c70b689a0410.
- Validation: not run locally; inspect Go 1.23 CI and run focused/full/race/vet/gofmt checks before claiming correctness.
- Next: check existing Close paths for legitimately pending tokens, resolve any orphaned owner, then run full validation.


## 2026-12-11 — Concurrent Context.Close serialization

- Added TestEvaluationContextConcurrentCloseRejectsSecondTeardownPass. It pauses the first Close inside a Host lease cleanup callback, invokes a second Close, expects ErrEvaluationContextCloseReentrant, then releases the first pass and checks one callback invocation and a cleared closeActive flag.
- Commit: c63bc689419cbfd29247067776d6264d670f5491.
- Not executed locally; do not claim test or race success.
- Next: run focused lifecycle tests with -race and full Go 1.23 suite; continue concurrent cleanup ownership transfer audit.


## 2026-12-11 — Environment concurrent Close

- Added `TestEnvironmentConcurrentCloseRejectsSecondTeardownPass` in `environment_close_reentrant_release_test.go`.
- The first Close is held inside an owned object's Close callback; a second Close must return `ErrEnvironmentClosing`; after release, the first completes and the callback count remains one.
- Commit: 156bfa30e22c3c404af1c3d1c8b12645df3b6541.
- No local execution. Run focused tests with `-race` and full Go 1.23 validation when CI can provide usable logs.


## 2026-12-11 — Direct Environment Close callback concurrency

- Added `TestEnvironmentConcurrentCloseRejectsSecondTeardownPass` in `environment_close_reentrant_release_test.go`. The first Close pauses inside the ordinary owned-object `Close` callback; the competing call must return `ErrEnvironmentClosing`; callback count remains one.
- This complements the existing clone-rollback-in-flight concurrent Close test in `environment_concurrent_clone_cleanup_close_test.go`.
- Commit: 156bfa30e22c3c404af1c3d1c8b12645df3b6541.
- Not executed locally; run focused lifecycle tests with `-race` and full Go 1.23 validation when CI logs are usable.


## 2026-12-11 — Real STA event callback and connection-point teardown

- Added `TestNativeAutomationConnectionPointLifecycleDuringSTAEventCallback`: a real `NativeAutomationSTA` owns event dispatch; native Invoke starts on a worker; the callback performs Unadvise and connection-point Close reentrantly on the STA; the test closes the sink owner while Invoke is in flight and verifies the temporary reference survives until final callback return.
- The regression asserts Advise, Unadvise, and connection-point Release run on the owning STA thread and that sink state is removed after the final Invoke reference is released.
- Connection-point/IDispatch calls remain controlled test seams; this is not an external Office server integration test.
- Commits: `0940dbf79bbd24420a61b9b77c0228337ac50563`, `7e0078a8f99bddd74c84001f42f3eb5f82ada38f`, `921cf07fc9b598b1d242b8985fa21443908257f6` (callback failure reporting), `96c7accb5899d52a10f82d9522cd83c1e9735fa6` (production STA dispatch helper), and `0fa43b4e84e4bce2e0fecc4e86c4482e0d0ff4b9` (synchronized sink apartment binding).
- Validation: Actions runs #22802 (`48709493171`) and #22811 (`48709849666`) failed with `steps: null` and no logs; no runner execution is evidenced. Previous run #22792 (`48708439205`) failed both Go 1.23 jobs with `steps: null` and no logs. The test is committed but unexecuted; no pass is claimed.
- Next: test ByRef cleanup failure retained across Unadvise/connection-point teardown and owning-STA retry; restore actionable Windows CI logs, then run focused and full format/test/race/vet/native matrix.


## 2026-12-11 — Event unsubscribe retains owners across ByRef cleanup retry

- Extracted `closeNativeAutomationEventSubscription` and changed the production unsubscribe closure to use it. Ordering is Unadvise → retry ByRef cleanup → close connection point → close sink. Failures stop teardown and leave remaining owners alive for retry.
- Added `TestNativeAutomationEventUnsubscribeRetainsOwnersUntilByRefCleanupRetry`: real STA, injected first cleanup failure, verify Unadvise only once, point/sink retained after failure, second call drains cleanup and destroys owners, thread affinity and empty queue. Fixture defers cleanup on assertion failure.
- Connection-point vtable and Release use test seams; no Office server integration. Test has not been executed.
- Commits: `aa4051f1d6ef83aa910ad35d3ffb5ead173e3d8c`, `523c48bd78d0bf23fa479e1f74ec2ed74130a50c`, `e82fcd2e75b97de6c106d37ccf22171a68dc9ab3`, and `3e7b2acc1aa2f686edaa61e86ed2615e9cc09fed`.
- Actions run #22823 (`48710975466`) and its retry failed both jobs with empty step arrays and no downloadable logs/artifacts; no runner command execution is evidenced. Next: higher-level `NativeAutomationEventSource.SubscribeAutomationEvent` returned-closure regression and WithEvents cleanup-boundary retry; then focused and full Windows CI with actual logs.
- Detail: [event unsubscribe ByRef retry addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_BYREF_RETRY.md).


## 2026-12-11 — Foreign COM event sink lease release

- Added a Windows regression that acquires a temporary pointer lease from one event sink and attempts to release it through a different sink.
- The foreign sink must reject the pointer without consuming the owner's COM reference or changing its outstanding lease count; both sinks are then closed with balanced ownership.
- Test commit: `b80d4768c63fd1fff3ba09d49de6c50bdfe665e6`; addendum: `77f7a8e34eef41cc7066eb30640e149c09051747`; README index: `2c2988416f7195a7b379f1a1e3857a839a293226`.
- Not executed. The current Actions blocker is runner allocation, not an observed test failure. Next: continue auditing lease ownership across concurrent Close/Release and Unadvise/in-flight Invoke boundaries, then execute focused/full/race/vet and Windows native validation when runners are available.


## 2026-12-11 — Concurrent temporary COM sink Release/Close

- Added deterministic in-flight release coverage: concurrent duplicate ReleasePointer is rejected; Close refuses to tear down while the native release callback is active; after callback completion, exactly one native Release and successful Close leave no native registry entry.
- Commit: `066591c9e586827059e971f0246e09f570cc2b5c`; addendum: `34f36200539d0e0ac4e994b9854ad63e6f555f2c`.
- Not executed. Next: inspect Unadvise/in-flight Invoke ownership and preserve failure retry semantics; do not mark validation complete until actual runner steps/logs exist.


## 2026-12-11 — Identity-safe COM event sink leases

- Source audit found a limitation in the pointer-only temporary lease API: repeated AddRefPointer calls return the same interface pointer, so a duplicate release can consume a different still-outstanding logical lease.
- Added `NativeAutomationEventSinkLease` and `AcquireLease()`. Each lease has independent single-attempt release state; native Release failure transfers retry ownership to the sink's pending queue. The legacy pointer API remains compatible.
- Added tests proving duplicate release of lease A cannot consume lease B, and failed Release is retried by sink Close rather than by the consumed lease.
- Commits: `afbaaed1e5be642a6914b288209adcbcf2cf5a5a`, `56d8931cd1d077b8c3b50fe546ef9f91eea3d06b`, `762eb8cdadc0c6d643a8a9b5c8d23815252a3102`; addendum `0260f0a9a4da6d66991961c2b7d41fb86f482708`.
- Not executed. Next: inspect real call sites and consider migrating internal ownership paths to AcquireLease; validate public API documentation and compile/test on Windows when runner allocation recovers.


## 2026-12-11 — Event subscription lease migration

- Migrated STA/MTA `AdviseEventSink` to identity-safe `NativeAutomationEventSinkLease`; both wrappers release the exact acquired lease after Advise and preserve combined errors.
- Added concurrent same-lease Release regression with blocked native callback, duplicate attempt, Close rejection during active Release, and final balanced cleanup.
- Commits: `ccf0ee0df04d87d86afe59d3d5cd65ddd2627500`, `7957ff6b80f370bad28d8ed766bcfc7dd84c70aa`; addendum `de9ab21f75c5e42c31703672df2ad4126bdf3fc5`.
- Not executed. Next: inspect event source/subscription ownership and add full Advise → Invoke → Unadvise → Close integration coverage; run the Windows test suite when a runner is available.

- Read-back caught an incomplete first patch: STA wrapper migrated, MTA wrapper still used raw pointer API. Corrected MTA in `fab4e4f04f0778f435c1cdb5ab12e2867b077ab5`; subsequent source read-back confirms both wrapper call sites use leases.


## 2026-12-11 — STA/MTA Advise lease-balance integration tests

- Fixed malformed MTA local variable declaration in `5bd52cda227569bb429f4fe566d9d19dc02d8f8d` after source read-back.
- Added shared test fixture plus STA and MTA public AdviseEventSink tests. They verify temporary AddRef lease is balanced after Advise, the connection point retains one reference, Unadvise releases it, and final sink/point teardown removes the native sink registry entry.
- Test commit `434bebe3c43144c33791f54e2566253b43eed9ec`; addendum `6c585560b3acb7bc1f9fe906ac33332da06663c9`.
- Not executed. Next: verify failure paths where Advise returns HRESULT failure after writing a cookie, including wrapper error propagation and cleanup ownership; run gofmt and Windows tests once an actual runner is available.


## 2026-12-11 — failed Advise cleanup propagation

- Added STA and MTA public AdviseEventSink failure-path tests. Simulated COM writes cookie 91, takes its sink ref, and returns E_FAIL. Tests assert the typed NativeAutomationAdviseError remains discoverable through errors.Join, its cleanup Subscription/Cookie remains available, temporary lease is balanced, and Unadvise via the originating apartment releases the connection-point ref.
- Tests commit: `a6a5822412b6a018724c0d8c19f2675c2b41b13e`; addendum: `f0ff40da149d2fc476795fab1ec9580be7507f7c`.
- Not executed. Next: inspect the apartment affinity and ownership semantics of RetryCleanup itself; consider providing an explicit STA/MTA apartment-bound retry helper so callers cannot accidentally invoke it from the wrong thread.


## 2026-12-11 — apartment-bound failed Advise cleanup retry

- Added `RetryAdviseCleanup(*NativeAutomationAdviseError)` to STA and MTA wrappers. The helpers schedule Unadvise on the apartment thread.
- Updated STA/MTA failed-HRESULT integration tests to use the new APIs, checking typed error and cookie retention through the public wrappers, temporary lease balance, and final COM reference teardown.
- Implementation commit `1eaeda3fc78de87b4fe92d35ddfdf4cc64a4616a`; test commit `7a542258d73c8d22a86acafcc8f4f62d482249c6`; documentation addendum `e7909c535af1522c8b83118a00f135b0919acdb5`.
- Validation remains unexecuted because GitHub Actions runner allocation is blocked. Next inspect panic-after-cookie through the public STA/MTA wrappers and ensure apartment-bound retry preserves typed panic causality as well as HRESULT failures.


## Event-source cleanup retry vs STA shutdown — 2026-12-11

- New regression: `TestNativeAutomationEventSourceCleanupRetryIsAtomicAgainstSTAClosure`.
- It drives the real `NativeAutomationEventSourceCleanupError.RetryCleanup` path with a fake COM connection point. The Release callback blocks, a concurrent STA.Close closes admission, then the test releases the callback and verifies the already-accepted cleanup transaction drains before worker exit.
- Expected assertions: one Release, point closed/pointer zero, retained Apartment and Point fields cleared only after successful cleanup.
- Test commits: `81f10574a59af850642d27250f57dd52a9cfb0b0`, `40a5e2b520bc7bc9840e2a4476bd9aea90ba8ac9` (import correction).
- Latest push Actions run #22989 was queued at the time of inspection. Check job steps/logs before claiming validation. Next extend this to a full `SubscribeAutomationEvent` setup/Advise failure rollback with actual retained subscription + sink owners, then race retry against STA shutdown.


## Failed Advise cookie preservation — 2026-12-11

- Important lifecycle defect fixed: `NativeAutomationEventSource.SubscribeAutomationEvent` previously received `subscription == nil` from `AdviseEventSink` on failed Advise, even when COM returned a nonzero cookie retained inside `NativeAutomationAdviseError.Subscription`. Passing nil into rollback could leave the failed registration active while cleanup later attempted to close the connection point.
- The source now extracts the typed subscription using `errors.As` (works through `errors.Join`) and passes it into the same atomic rollback transaction. This preserves the cookie for Unadvise and for any subsequent `NativeAutomationEventSourceCleanupError.RetryCleanup` retry.
- Regression tests cover joined typed error extraction plus unrelated/nil errors. Commits: fix `e782c3ad5b20f5c9074cdd902eb38cfbc26d285e`, helper `a3085bd0984fe41962daba2600ace5ee0a402fcf`, test `2f2a37ed66416a5648148d61a3368d030c70ae1f`.
- Not yet complete: add full fake-COM integration through `SubscribeAutomationEvent` and inject Unadvise failure to prove retained cleanup retry, point/sink release, and concurrent STA shutdown.
- Validation remains unverified. Check Actions jobs and logs; do not claim tests pass while runner provides no executed steps/logs.


## Failed Advise cleanup retry regression — 2026-12-11

- Added `TestNativeAutomationEventSourceCleanupRetryRetainsFailedAdviseCookie` (commit `b00534af02b5ae0264ac4589cff64496f8968dda`). It creates a real STA worker with a fake IConnectionPoint and retained failed-Advise cookie.
- First Unadvise fails: cleanup retains Apartment/Subscription/Point and cookie 91; no point Release is allowed. Second retry succeeds: exactly two Unadvise calls, one point Release, cookie/pointer cleared, cleanup owners relinquished.
- Still needed: public `SubscribeAutomationEvent` end-to-end fake-COM setup/Advise failure, retained sink owner and sink release, and race with STA.Close. Run Windows focused tests and full quality matrix; execution currently unverified.


## Public SubscribeAutomationEvent failed-Advise integration regression — 2026-12-11

- New test: `TestNativeAutomationEventSourceSubscribeAdviseFailureRetainsAndRetriesFullCleanup` (commits `44b0c371cf94349570146f56fb5ceb060f955420`, `f5a2ba47896152989705abc876bd0255bc4910d0`). It enters through public `SubscribeAutomationEvent`, using fake source IDispatch, connection-point container, and connection point.
- Fake Advise takes a simulated COM sink AddRef, returns failure HRESULT and cookie 91. First Unadvise fails during actual setup rollback. Assert returned CleanupError retains STA/subscription/point/sink/cookie, with no premature point or sink-owner Release and native sink refs still owner+COM. RetryCleanup performs second Unadvise, releases simulated COM sink ref, point, container, and sink owner exactly once, removes sink registry state, and clears all retained owners.
- Next: validate build/format/tests on Windows, ideally race-sensitive focused run plus full Go 1.23 matrix. Prior Actions jobs had no usable step/log detail; do not claim success without new evidence.
- After execution evidence, consider extending this scenario with STA.Close competing against RetryCleanup and verify accepted cleanup transaction drains before STA exit.


## Validation gate — 2026-12-11

- Public Subscribe fake-COM test is written, including a compile-audit fix replacing an invalid struct `const` with a variable (commit `77fe6f6113558356d0332c069690371cc97e931c`).
- Keep its plan checkboxes open until a real Windows runner executes and passes the test. Do not count authored-but-unexecuted tests as complete.
- Latest Actions Run #23008 has two failed jobs with no steps or logs exposed. Treat execution as unverified, not as a code failure or a pass.


## Recovery Lease root replacement and Release retry — 2026-12-11

- Corrected a stale Windows platform audit. Windows already has root-relative NT-handle implementations for Gate, marker read/remove/publication, epoch read/write, and temp cleanup. See `DEVLOG_2026-12-11_RECOVERY_LEASE_PLATFORM_AUDIT.md`.
- Added `TestFileMutationBatchRecoveryLeaseReleaseFailsClosedAcrossRootReplacementAndRetriesAfterRestore` (commit `7c5634dea8501597c8666d7e6c1173703bdf33ce`). It renames the original recovery root while a lease is active, installs an empty replacement at the old path, proves Release fails closed without touching the replacement and preserves the original marker, restores the original directory identity, then proves Release retry succeeds and is idempotent.
- Actual remaining design question: store/lease retain root path plus `os.FileInfo`, not a persistent native directory handle. Release cannot currently reopen the original directory while it remains renamed. Consider retained root-handle ownership only after tracing all store/lease lifetimes, Release retry, stale cleanup, and explicit Close semantics.
- Plan updated in `DEVELOPMENT_PLAN.md`; source audit and continuation checkpoint corrected.
- CI Run #23074 (`48734656795`) and failed-job rerun both failed without steps or downloadable logs. No tests are claimed as executed or passing. Run focused Linux/Windows tests, full Go 1.23 test/race/vet, and Windows native/cross-build matrix when actionable runners are available.


## Recovery Lease Release directory-sync retry — 2026-12-11

- Added `TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure` (commit `621cac5e40137b59e08a96a40ffd492519c54bda`).
- Injects a directory sync failure after Release has unlinked its own marker. Verifies the error is surfaced, the lease records removal-pending state, retry syncs even though the marker is absent, and subsequent Release is idempotent.
- This test is authored, not executed. Run focused tests and full Go 1.23 format/test/race/vet matrix on Linux and Windows with actionable logs.
- Latest observed push run #23077 (`48734829886`) failed both jobs without steps/logs. Direct log retrieval returned BlobNotFound. This is runner/log infrastructure evidence, not a code-level test failure and not a pass.

## Recovery root replacement during directory sync — 2026-12-11

- Added `TestFileMutationBatchRecoveryLeaseReleaseRejectsRootReplacementDuringDirectorySync` (test commit `eca6f4ce946c3fbd164bbef3cb398c2b563083f1`).
- The test replaces the configured root from inside the injected sync callback after Release has unlinked the owner marker. Release must reject the changed root rather than treating a sync of the replacement pathname as durable completion. It then restores the original directory identity and verifies retry succeeds.
- Updated the lease store's `syncDirectory` boundary to validate the expected root identity before and after its path-based sync callback (fix commit `16fcec15e0b5ca5b473ac045e06c82015c96aae0`). This protects lease publication, epoch persistence, orphan cleanup, Release, and verified stale cleanup wherever they use this store sync boundary.
- Important limitation: pre/post identity checks close the deterministic replacement window but do not provide the same guarantee as syncing through one retained directory handle against an adversarial rename-away/rename-back (ABA) race. Persistent directory-handle ownership remains a separate design item; do not claim it is solved.
- Tests are authored, not executed. CI run results without job steps/logs or artifacts are not test evidence.

- The root-rename-during-sync regression lives in `host_argument_transaction_mutation_batch_recovery_lease_root_sync_linux_test.go` (Linux-only). Windows deliberately opens the gate without delete sharing, so the equivalent rename is blocked while the critical section is held; do not force the Linux race test onto Windows.

## Recovery Lease production directory sync handle anchoring — 2026-12-11

- Production `FileHostArgumentTransactionMutationBatchRecoveryLeaseStore.syncDirectory` no longer calls the path-based `syncWALSnapshotDirectory` directly. It dispatches to `syncHostArgumentTransactionRecoveryLeaseDirectory`, which opens and validates the captured root identity and keeps the directory handle open through the sync.
- Linux delegates to `syncHostArgumentTransactionStoreDirectory` and syncs the opened directory descriptor. Close errors are now surfaced as well.
- Other non-Windows platforms retain their verified directory handle through `File.Sync` when the platform advertises directory sync support.
- Windows keeps the existing unsupported directory-entry durability contract, but still opens/verifies the root and closes the handle; no false durability claim is made.
- Injected package-test callbacks remain path-based intentionally, with pre/post identity validation to test replacement behavior deterministically.
- Commits: `7b7ecf5e`, `309e451a`, `3d1ca1a0`, `49352493`, `f3b21604`.
- Tests have not been executed in this environment. Obtain actionable Linux and Windows runner logs before marking verification complete.

## Recovery Lease Release gate-close failure — 2026-12-11

- `fileHostArgumentTransactionMutationBatchRecoveryLease.Release` now returns operation-gate close errors.
- A close failure after marker unlink/sync resets `released` to false. The next Release call therefore reopens the verified root, observes the marker's absence only in the `removalPending` case, and retries directory sync before completing.
- Added a package-test close injection seam and tests for gate close error propagation, idempotent Close, and the full Release retry after an injected close failure.
- Commits: `1eead0dc`, `05d406a2`, `9281c38c`, `53a5b171`, `4bf175ee`.
- Tests are authored but not executed. Continue to require real Linux and Windows CI evidence.

## Acquire gate-close failure rollback — 2026-12-11

- File-backed lease Store now has a package-test-only gate-close injection seam.
- `Acquire` propagates Gate.Close failures. If publication already produced a Lease, it attempts `Release` rollback and returns a nil Lease with the close error (plus any rollback error). This avoids the ambiguous API state of returning both a live Lease and an error.
- Regression test `TestRecoveryLeaseAcquirePropagatesGateCloseFailureAndRollsBackLease` injects a one-shot close failure, verifies the owner marker is removed, and verifies a subsequent Acquire/Release works.
- Commits: `582881ed`, `5788bcac`.
- Tests authored, not executed. Need real Go 1.23 Linux/Windows runner output before claiming verification.

## Verified stale cleanup gate-close retry — 2026-12-11

- `RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease` now propagates Gate.Close errors instead of discarding them.
- The operation remains safely retryable after marker unlink: on retry, an absent marker triggers directory sync again before success.
- Added `TestRecoveryLeaseStaleCleanupPropagatesGateCloseFailureAndRetries` with a one-shot injected close failure.
- Commits: `33c342e4`, `455f5571`.
- Tests authored, not executed. Continue to require actual runner logs and test results.

## Gate close error propagation — additional lease entry points

- Gate.Close errors are now propagated from `ValidateActiveRecoveryLease` and `PublishReceiptWithActiveRecoveryLease`, in addition to Acquire, Release, and verified stale cleanup.
- Receipt publication can already have occurred when Gate.Close fails. The API therefore returns the close error while preserving the fact that the supplied publisher was invoked; callers must treat this as an ambiguous post-publication result and reconcile rather than blindly replay.
- Added `TestRecoveryLeaseGateCloseErrorsPropagateFromValidationAndReceiptPublication`.
- Fixed the stale cleanup regression fixture so its raw JSON string contains valid JSON bytes.
- Commits: `185e8f0d`, `fdef4c02`, `a9beb862`.
- Tests remain authored but unexecuted pending accessible runner logs.


## Native event callback reentrant Unsubscribe regression — 2026-12-11

- Extended `TestNativeAutomationEventSourceSubscribeInvokeAndUnsubscribeLifecycle` so its event handler writes through the borrowed ByRef argument and then calls the subscription's own Unsubscribe closure before returning from `IDispatch::Invoke`.
- The test asserts the reentrant call completed; existing checks cover ByRef caller-memory write-back, idempotent subsequent Unsubscribe, one Unadvise, exactly-once COM owner releases, and sink registry removal after Invoke's in-flight lease ends.
- Commits: `ed6607a288353a05f71dead9c11c2bbd30e1afec`, `58f02e9df0451dc512a0faa007010ee096ef7819`.
- Not executed. Latest rerun of Actions Run `48740447252` again failed before exposing any job steps or logs. Do not mark passed. Next: obtain actionable Linux and Windows runner execution; then add concurrent external Unsubscribe/STA.Close coverage only after this reentrant case passes.


## Follow-up: assert Invoke lease survives reentrant Unsubscribe — 2026-12-11

- Commit `496650500bee266bf0f4d64a32c31f65b8498cff` adds an assertion inside the public event callback: after self-Unsubscribe has completed Unadvise and sink owner Close, `nativeEventState(advisedSink)` must still exist with exactly one reference, held by the in-flight Invoke. After Invoke returns, the existing test requires the sink registry entry to be removed.
- Related lower-level tests already present: `TestNativeAutomationConnectionPointUnadviseDuringInvokeRetainsSinkUntilCallbackReturns` checks COM reference lifetime; `TestNativeAutomationEventUnsubscribeReentryDuringInFlightSTAInvoke` checks reentrant Unsubscribe is rejected when another unsubscribe is already in progress. New public-path test covers callback-initiated first Unsubscribe.
- Not executed. CI jobs currently have empty step arrays and unavailable log blobs; local git checkout is blocked by DNS resolution failure for github.com. Do not mark this test passed. Next action is to obtain an actual Windows/amd64 run and Linux full test matrix before expanding the lifecycle state machine.


## Next task: validate STA wake-message failure rollback — 2026-12-11

- Commits `1656b388050321931d6840ba1c7e5af41c934c8f`, `d8f03b094f3538072973a1083af05dcbd93803f6`, and `53edac42b8d566620b42cac57672a51e77c2473d` add an injectable STA message-post function and make `Close` roll back its final shutdown queue entry and reopen admission when `PostThreadMessageW` fails. `Do` and `Close` now share the same error path.
- New test: `TestNativeAutomationSTAPostFailureRollsBackDoAndCloseAdmission`; it verifies Do/Close wake failures, no stranded queue entry, reopened admission, and successful retry.
- Not executed. Actions has been failing before exposing job steps (`steps=null`) and produced no diagnostic artifacts. Must obtain actual Windows amd64 test execution and Linux full test/race/vet/cross-compile before marking this change complete.
- Next after validation: inspect STA worker terminal failure behavior and make sure pending accepted tasks are completed if posting the shutdown wake fails while earlier tasks are queued; then test concurrent Close callers and accepted-task drain.


## Next: validate concurrent STA shutdown

- New test commit `b3eb3247d5c29190d5281d715b18ad80a82678fc`: `TestNativeAutomationSTAConcurrentCloseDrainsAcceptedTask` checks eight concurrent Close callers, drain ordering for a previously accepted blocked Do callback, and rejection of new work after shutdown.
- Test is authored but not executed. Require actual Windows amd64 execution; additionally run full Go tests, race, vet, and Windows cross-compile where available.
- Keep the previous STA wake-post rollback test in the validation set. The Actions jobs previously completed with `steps=null`, so those runs provide no evidence of test execution.


## Next: validate STA terminal error propagation

- Commits `09da0af91d1d0266da30c551adff1622021e5878` and `8f371102ee78c3c0775f3cbd2e3ced3d3826eaf7` preserve fatal message-pump errors on the STA and return them from later `Close()` calls. Unexpected WM_QUIT is also surfaced.
- Added `TestNativeAutomationSTACloseReturnsMessagePumpTerminalError` using the injectable wait function.
- Not executed. Require actual Windows amd64 test run, then full Go tests, race, vet, and Windows cross-compile. Existing Actions runs have failed with no step logs (`steps=null`); do not count as test evidence.
- After validation, review constructor readiness vs immediate worker failure and verify all waiters on accepted tasks are released with terminal errors on every worker exit path.


## Follow-up: queued waiter release on fatal pump failure

- Added `TestNativeAutomationSTAWaitFailureCompletesAcceptedQueuedTask` (`a134f43bdb59c45227328a3931b54704fe118e70`). It deterministically queues a task while the STA is blocked in the injected message wait, then injects `WAIT_FAILED` and checks that the caller receives the terminal error rather than hanging.
- Not executed. Run on a real Windows amd64 runner. Continue investigating top-level worker panic/unexpected exit handling; do not claim all worker exit paths are covered yet.


## Next: validate STA worker panic boundary and constructor readiness

- STA worker-level recovery converts unexpected loop panics to `ErrNativeAutomationSTAWorkerPanicked`, closes admission, retains the terminal error, and completes queued task waiters. The recovery path uses an explicit completion flag to handle `panic(nil)` semantics.
- Added `TestNativeAutomationSTAWorkerPanicCompletesAcceptedQueuedTasks` with three queued callers.
- Commits: `e9a3d30d0b7e7bde0abf744a54353112ada05ca6`, `00f73a8d1f9f301accbb6b09bf9dcf250f30144a`, `0bd80f1324038b8f63cda17f645ed8bad68f5282`.
- Not executed. Next inspect whether `NewNativeAutomationSTA` can block if the worker exits before publishing `ready`; then run full Windows amd64 tests and Linux test/race/vet/Windows cross-compilation when CI runner provisioning is restored.


## Next: validate STA startup/worker failure paths

- Constructor now observes either `ready` or `done`; a panic before readiness returns the retained worker error rather than blocking indefinitely. COM initialization failures are also retained before signaling readiness.
- Added `TestNewNativeAutomationSTAReportsWorkerPanicBeforeReady` with an injected COM initialization panic.
- Commits: `8f12552c1849aeb818043e3af495045bca933b07`, `2a23d4f417d6b1d1896d63113326aabef6899157`.
- All recent Windows-native tests remain unexecuted. Need real Windows run, plus Linux full tests/race/vet and Windows amd64/arm64 cross compilation. Check package-wide test parallelism before using global injected function variables concurrently.


## Next: validate MTA worker termination parity

- MTA now retains terminal errors, guards constructor readiness with both `ready` and `done`, tracks its in-flight task, and completes in-flight plus queued waiters if the worker panics. `Close()` returns the retained terminal error.
- Added `TestNewNativeAutomationMTAReportsWorkerPanicBeforeReady` and `TestNativeAutomationMTAWorkerPanicCompletesInFlightAndQueuedTasks`.
- Commits: `5069b879bf5d18cc9a81e41f8cce77c882f85723`, `d50b184634f51b574c54e20a8b8a5e5ade65d14b`, `4b3d8e94556fdf023c37c8985d216a52c7188bd6`.
- Not executed. Require Windows amd64 native tests; also run Linux full tests/race/vet and Windows amd64/arm64 cross-compilation. Inspect global test-hook mutation and ensure these tests remain non-parallel.


## Next: validate STA active-task recovery and shared lifecycle

- Fixed a recovery gap: STA previously detached a whole queue batch into a local variable, so panic could strand the current task and the rest of that batch. STA now pops one task at a time, tracks `inFlight`, and recovery completes the active and queued callers.
- Added `TestNativeAutomationSTAWorkerPanicCompletesInFlightAndQueuedTasks` with an injected panic before task dispatch; it checks one in-flight and two queued callers.
- Commits: `de9224633e37241c03a2ac7d33ec4797d0736514`, `caefd30e399311540cfeba3436a8a9db7aa97965`, `be9f503e9850aa3bd4122b4b8f59a2a85301ef63`.
- Not executed. Continue reviewing panic recovery while locks are held, duplicate completion edges, and COM uninitialization ordering. Then run all Windows native tests, Linux tests/race/vet, and Windows cross-compilation. Keep global test hooks non-parallel until converted to per-instance injection.

---

## WAL path identity and store root diagnostics (2026-12-11)

- Added HostArgumentTransactionRegistryWAL.VerifyPathIdentity; it compares the open handle with the configured entry through the platform helper, so Linux verifies through the pinned directory handle instead of the replaceable pathname.
- Receipt, mutation-batch manifest, recovery-lease, and commit-evidence stores expose VerifyRootIdentity.
- Root identity failures wrap ErrHostArgumentTransactionStoreRootUnavailable (missing root) and ErrHostArgumentTransactionStoreRootReplaced (non-directory or identity change).
- These checks are path-based preflight diagnostics, not a directory-handle sandbox.
- Validation remains pending; no unit, race, vet, or platform pass is claimed.


## 2026-12-18 — Fixed-length String aggregate ByRef Variant coverage

- Latest code test commit: `c05f112ea5395ebdaebc14c30f224433541d9de7`; status-record commit: `41ae77964082c61170e08a34c33808ea82bb5262`.
- Continue from `main`. The existing `internal/interpreter/procedure_byref_variant_storage_test.go` now checks that passing fixed-length String array elements and UDT fields to `ByRef Variant` is rejected before callee execution and leaves caller storage unchanged.
- No new test file was introduced. The scalar fixed-length String regression remains in the same test file.
- Validation is pending: the latest known predecessor Actions run #23922 failed both Go 1.23 jobs before runner steps were exposed (`steps: null`, no logs). No local Go execution was available. Query Actions for the current main head and only report test results if actual steps/logs show execution.
- Next: run the focused interpreter tests and full `go test ./...`, `go vet ./...`, race, and Windows native Automation checks on functioning runners. If aggregate ByRef Variant cases expose distinct behavior, fix the shared argument-storage classification rather than adding special cases; preserve the current single-file test grouping.
- Protocol coverage remains incomplete. This narrow test slice does not establish 100% MS-VBAL coverage; continue from P0 validation recovery and P4 semantic slices in `docs/DEVELOPMENT_PLAN.md`.


## 2026-12-18 — Plain Resume retry regression

- Test commit: `60516803082c1203575cbc2657c185aae549e63c`; status commit: `057ce2f9d084c567b98cff2e38762593f8ff9a48`.
- `internal/interpreter/on_error_test.go` now includes `TestOnErrorResumeRetriesFaultingStatement`: a division-by-zero handler repairs the divisor and uses plain `Resume`, which must retry the original assignment rather than skip it.
- Keep error-handling tests grouped in `on_error_test.go`.
- Not executed. Check Actions for the latest main head and obtain actual step logs. Do not infer success from a completed run without test steps/logs.
- Next: extend plain Resume coverage to nested blocks and procedure boundaries, then verify interaction with GoSub frames, For/For Each and With receiver stacks. Compare edge behavior with MS-VBAL before changing implementation.


## 2026-12-18 — Nested plain Resume retry regression

- Test commit: `61903e0115cd850adfadf2a31872bf4262e65d0d`.
- `internal/interpreter/on_error_test.go` now covers a division-by-zero assignment inside a nested If block. The handler repairs the divisor and uses bare `Resume`; the regression checks retry of the exact failing statement, continuation through the remainder of the If body, one handler invocation, Err.Number, and recovery/execution-frame cleanup.
- Test execution is pending. Check Actions for this commit and require actual test steps/logs; previous runs failed before exposing job steps.
- Next: add plain Resume regressions for nested With/loop bodies and procedure boundaries, keeping all error-handler tests in `on_error_test.go`. Continue comparing each behavior with MS-VBAL §5.4.4.2; protocol coverage is not yet 100%.


## 2026-12-18 — Plain Resume inside With

- Regression commit: `a8679e5222ec77d2c41abbac5fe5c4042b117101`.
- Added `TestOnErrorResumeRetriesFaultingStatementInsideWith` to the existing `internal/interpreter/on_error_test.go`; no test file was added.
- Scenario: a member assignment fails inside `With receiver`; the handler repairs the divisor and executes bare `Resume`. Assertions cover retrying the exact member assignment with the With receiver restored, running the remaining body exactly once, Err.Number, handler invocation count, and With/recovery/execution-frame cleanup.
- Validation remains pending. Earlier Actions jobs exposed no steps and their log blobs are no longer available; do not claim this test passed. Run the focused interpreter package and full suite on a functioning runner.
- Next: continue with bare Resume in nested For/For Each and Do/While bodies, then procedure/GoSub boundaries. Keep all On Error protocol tests in `on_error_test.go`; distinguish Resume's retry semantics from Resume Next's skip semantics. Protocol coverage is not yet 100%.


## 2026-12-18 — Plain Resume inside For

- Regression commit: `d878e16cfa49941f7305061c3703b871bfe97a67`.
- Added `TestOnErrorResumeRetriesFaultingStatementInsideFor` to `internal/interpreter/on_error_test.go`, keeping error protocol coverage consolidated.
- The failing division occurs in the active For body. The handler repairs the divisor and uses bare `Resume`; assertions require the exact statement to retry, the current iteration to continue once, the loop to advance normally, and recovery/loop/execution state to be cleared.
- Validation is pending. The previous Actions run reported failed jobs without steps or logs; no test pass is claimed.
- Next: cover plain Resume inside For Each and Do/While bodies, then inspect cross-procedure and GoSub boundaries against MS-VBAL §5.4.4.2.


- Fixture follow-up: `b3e4ce5fbb13fc71185c6103337d56646e3fe756` explicitly declares the For counter under `Option Explicit`; use this commit as the complete test state.


## 2026-12-18 — Plain Resume inside For Each

- Regression commit: `e7a634459c3089397f762dab100387a49b86ef77`.
- Added `TestOnErrorResumeRetriesFaultingStatementInsideForEach` to the consolidated `internal/interpreter/on_error_test.go`.
- The failing division is in a For Each body. The handler repairs the divisor and executes bare `Resume`; assertions cover exact-statement retry, no replay of earlier body work, one tail execution per element, handler/Err.Number values, and recovery/loop/frame cleanup.
- This supplements, but does not replace, the existing For Each control-variable writeback retry tests in `foreach_assignment_resume_test.go`.
- Validation is pending; prior Actions jobs have reported failure without exposing steps or logs. Do not claim tests passed.
- Next: cover plain Resume inside Do/While bodies, then inspect procedure and GoSub boundaries. Keep On Error tests in `on_error_test.go`.


## 2026-12-18 — Do-loop Resume protocol consolidation and body retry

- Consolidation commits: `0e05a8e2bac7d9ff9128d88ebe75143b94c8007c` and `ac0832aef9cae8a90e4a8e6f0b5495d71a40b1c1`.
- Moved the existing Do precondition/postcondition `Resume` and `Resume Next` cases from `do_precondition_resume_test.go` into `internal/interpreter/on_error_test.go`, then removed the standalone test file. This keeps the On Error protocol tests together.
- Regression commit: `b77326e2ec713770931044d6f55ea5c24ee12c38`.
- Added `TestOnErrorResumeRetriesFaultingStatementInsideDoWhile`: the handler repairs a division-by-zero fault in the active Do While body and bare `Resume` must retry the failing statement without replaying prior body effects or duplicating the tail.
- Assertions cover loop completion, body/tail counts, Err.Number, handler count, and recovery/loop/frame cleanup.
- Validation remains pending. Earlier Actions runs exposed jobs without steps/logs; do not claim tests passed. Run the focused interpreter package and full suite on a functioning runner.
- Next: add matching body-retry coverage for Do Until and post-test Do Loop, inspect While Wend, then exercise procedure/GoSub boundaries. Keep On Error protocol tests in `on_error_test.go`.


- Consolidation follow-up: `e0a49653c2675ffd7fa0c6746cd9e513918a0876` removes the duplicate import block while retaining the moved test functions in `on_error_test.go`. The test consolidation is now structurally corrected; compilation still requires a functioning CI/local Go run.


- Follow-up regression commit: `361c65409a79c316fb1b285db1ed71a5752ad128`.
- Added `TestOnErrorResumeRetriesFaultingStatementInsideDoUntil` to `on_error_test.go` for a body fault in a post-test `Do ... Loop Until`. It checks that the body resumes at the failed statement and the postcondition is evaluated after the retried body completes.
- The preceding consolidation fix is `e0a49653c2675ffd7fa0c6746cd9e513918a0876`; a duplicate import block introduced during the move was removed. No local compilation is available, so this correction still needs CI confirmation.


## 2026-12-18 — Bare Resume inside While/Wend

- Test added to the existing `internal/interpreter/on_error_test.go`; keep all On Error protocol regressions in that module file.
- Covers a failing expression in an active While body, correction in the handler, bare Resume retry, exactly-once side effects, loop completion, Err.Number, and recovery/frame cleanup.
- Test has not been executed. Latest inspected Actions run for the preceding head failed before runner assignment; do not claim a pass.
- Next: obtain actionable Go 1.23 runner execution, then continue the MS-VBAL §5.4.4.2 cross-product for Resume with nested loop and GoSub state.


## 2026-12-18 — Resume Next in While/Wend body

- Added `TestOnErrorResumeNextSkipsFaultingStatementInsideWhile` to the existing `internal/interpreter/on_error_test.go`.
- The test complements the bare Resume While-body retry regression: Resume Next must skip only the failed statement, continue the remaining body and subsequent iterations, and leave no recovery/loop frames behind.
- Not executed; latest Actions runs fail before useful test steps, so no passing result is claimed.
- Next: obtain a functioning Go 1.23 runner, then continue the MS-VBAL error-handler/loop interaction matrix.


## 2026-12-18 — Language protocol continuation handoff: Variant/UDT partial Get

- Current `main` test commit: `29db45da69049d20ff18c7a6d13dd718c5b40250`.
- Extended the existing `internal/interpreter/get_put_file_test.go` with Random Variant String partial-payload atomicity and Binary/Random UDT partial-record atomicity regressions.
- Tests are added but unexecuted. The immediate push-run lookup returned no workflow run. Do not claim compilation or test success.
- Next highest-value LP-03/LP-05/LP-06 step: add Binary dynamic-array partial-Get atomicity and malformed complete-record Variant/UDT decode-failure atomicity, then audit Get assignment commit boundaries for every supported shape. Keep tests in `get_put_file_test.go`.
- Continue LP-02 host code-page injection and multibyte-code-page policy separately; do not infer ACP from the process locale.
- LP-04 remains deferred until normative/reference evidence defines bytes after the Random String `FF FF` sentinel. CI runner failures remain non-blocking.


## 2026-12-18 — Continuation handoff: Binary dynamic Variant array partial Get

- Test commit on `main`: `a0dd49dc178d3677fc04dffa2fa0acfadf0e55e9`.
- Added Binary dynamic Variant-array partial-read atomicity regression to the existing `internal/interpreter/get_put_file_test.go`. It truncates the second element after a complete first element and verifies the entire destination remains unchanged.
- Test not executed locally; check Actions status before reporting validation. CI failures do not block the next implementation increment.
- Next: add complete-read malformed Variant element descriptor/payload tests that assert destination atomicity, then inspect Binary dynamic homogeneous array paths and UDT nested-array Get staging. Keep all Get/Put cases in `get_put_file_test.go`.
- Continue tracking exact normative coverage separately; task checkbox completion is not protocol coverage percentage.

## 2026-12-18 — Variant array malformed-element atomicity continuation

- Current `main` head at handoff update: `c2399b74d6cf319b1dc435523ad1b8e621d75fb5`.
- Added `TestVBAFileVariantArrayDecodeIsAtomicOnMalformedCompleteElement` in the existing `internal/interpreter/vba_variant_file_codec_test.go`. It covers Binary and Random decoding with a valid first element and an undefined second descriptor, and asserts no pre-existing destination element is mutated.
- Test commit: `f3782549ea0189950cf809f6f52556ef4fdfa6eb`; plan/status commits: `55143f1f02ba096673100e651089af9b36065d97`, `477691a1e5ad6e10cf866ccc4250d5f9363e2715`, and `c2399b74d6cf319b1dc435523ad1b8e621d75fb5`.
- Validation: no local Go execution is available in this workflow; push-run lookup for the latest plan commit returned no runs. Do not claim compilation or test success.
- Next: extend destination atomicity to recognized-but-malformed Boolean, Decimal, and Date payloads, then nested Variant arrays and actual Get statement assignment boundaries. Keep tests in `vba_variant_file_codec_test.go` / `get_put_file_test.go` as appropriate; do not create sibling test files.
## 2026-12-18 — Recognized malformed Variant payload continuation

- Added `TestVBAFileVariantArrayDecodeIsAtomicOnMalformedRecognizedElement` to `internal/interpreter/vba_variant_file_codec_test.go`.
- Covers Binary and Random arrays where a valid Long element is followed by a recognized but malformed Boolean (noncanonical payload), Decimal (scale 29), or Date (NaN) element. The test checks that existing destination values remain unchanged after failure.
- Test commit: `0adf5504fa2c745becf2e5958af24d93be7458b0`.
- Plan/status commits: `af1611c6cddffd5309d0cdb0ef89b783709045f5`, `4fc8b4e854add06b3d49c52c6fa357a9705b1c45`, `748091e0f1e11e9f993e75c0589bcdc8de322f7e`.
- Validation: not executed; do not claim compile/test success. Continue despite unavailable CI execution.
- Next: inspect nested Variant array decoder implementation, test failure atomicity at nested boundaries, and verify Get assignment/cursor semantics. Keep tests grouped in existing Variant and Get/Put module files.


## Continuation — 2026-12-22 WAL lease-marker entry-race audit

- Current source/test checkpoint: `ef264f57ba0d0e31afacdd237cdb8e67324451ed`; restore-collision regression remains grouped in `host_argument_platform_linux_test.go`.
- The regression proves a replacement at the public marker path is untouched and the original owned marker remains under its quarantine name after restore collision.
- Latest push run #28108 (ID `50867339962`) has Linux Test, Windows native Automation, and macOS Unix validation all queued with no steps/logs. Do not treat queued jobs as passes.
- Next: inspect the Linux lease-marker implementation from identity capture through quarantine/final unlink; close or explicitly bound the marker-entry TOCTOU. Add deterministic coverage in the existing Linux test file only if the real unlink boundary can be injected invocation-locally without global hooks.
- Keep working on main, track validation separately from source completion, and continue independent development while Actions runners are queued.

## Continuation — 2026-12-22 WAL lease-marker replacement-boundary regression

- Latest source/test commit: `2155d67c7e89a358cd9a60103da1ec9d21005db1`.
- Added one regression to existing `host_argument_platform_linux_test.go`; no new test file.
- It deterministically replaces the public marker after initial inode validation and before quarantine, then verifies the replacement is restored and the originally observed marker inode is preserved.
- Production implementation is in `host_argument_transaction_registry_wal_fs_linux.go`. The final quarantine unlink is bounded by the owner-controlled-directory trust assumption: effective-UID ownership, no group/world write bits; same-UID processes and ACL grants remain trusted.
- Hooks are invocation-scoped; avoid introducing package-global test hooks.
- Run focused Linux tests, full tests, race, Vet, and inspect the latest push CI jobs. Do not count queued jobs as passes; continue development independently of queue state.


## Continuation — 2026-12-22 FreeBSD WAL quarantine primitive availability

- Added `TestFreeBSDWALSnapshotTempCleanupFailsClosedWhenRenamePrimitiveUnavailable` in the existing FreeBSD WAL test file.
- The grouped subtests inject a nil rename primitive, `EOPNOTSUPP`, and `EIO`; they verify no ordinary unlink/rename fallback, expected invocation counts, error identity where applicable, and unchanged original inode/content.
- Test commit: `c41ad26e66e89d4a8968acdd84caa46b1e1baf96`. No production change or additional test file.
- Native FreeBSD test execution remains pending. Check the new push workflow for actual runner steps/logs; do not count queued jobs as validation.
- Next: review directory-sync failure and multi-entry cleanup aggregation for the FreeBSD WAL snapshot batch.


### CI checkpoint — FreeBSD WAL primitive test

- Test commit `c41ad26e66e89d4a8968acdd84caa46b1e1baf96` triggered run #28731 (ID `50932672809`).
- Linux Go 1.23, Windows native Automation, and macOS Unix validation remain queued with no steps/logs. The workflow does not provide native FreeBSD execution.
- Do not claim these FreeBSD build-tagged tests passed; continue source audit while waiting for actual runner allocation.


## Continuation — 2026-12-22 owned-reference Commit timeout re-audit

- Current remote `main` HEAD inspected: `7cac37adc8e1750307ce2107df01b867e0e76fd8`.
- Re-read the synchronous Commit transfer test and current implementation. Commit releases `tx.mu`, global commit mutex, and all cell mutexes before external Release callbacks run through `closeOwners`; cleanup retry is non-blocking via `TryLock`.
- No deterministic deadlock is established by source inspection. Do not alter lock ordering speculatively.
- Next required evidence: exact failing checkout SHA plus the complete goroutine dump including the blocked test goroutine. Then reproduce the focused test and Runtime package locally; keep any regression in the existing `internal/runtime/automation_owned_reference_test.go`.
- No Go commands were run and CI was not inspected (ignored by user request). No test pass is claimed.


## Continuation — 2026-12-22 StageBatch sibling rollback retry fix

- Code commit: `1ecfad924d675ce95b35c13a46fb51f21dbd6aea` updates `internal/runtime/automation_value.go`.
- Recursive clone now tracks whether a provider returned an owned partial clone. Failed rollback of already-cloned array siblings is marked defer-first-retry so StageBatch does not invoke Release twice in the same admission pass. Direct provider-returned partial clones retain immediate retry semantics.
- Focused Go tests have not been run. Verify both nested sibling rollback and direct partial-clone retry before treating the patch as complete.
- Still unresolved: concurrent peer StageBatch panic case reports two partial Release calls before explicit retry; trace the actual active cleanup pass and queue drain. Commit timeout still needs full goroutine dump (blocked test goroutine included).
- Keep tests grouped in `internal/runtime/automation_owned_reference_test.go`. No CI inspection; ignore CI per user request.
