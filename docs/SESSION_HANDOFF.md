## Latest continuation — automatic Err.Clear semantics

- Added `TestOnErrorStatementsAutomaticallyClearErrProperties` covering `On Error GoTo Handler`, `On Error Resume Next`, and `On Error GoTo 0`.
- Each case seeds Err.Number, Description, Source, and Erl, then asserts all public properties are reset by the On Error statement.
- This matches Microsoft VBA's Clear method specification; no production code change.
- Code commit: `fd97988f`; devlog/status/plan commits: `d9e1a249`, `46d5a2d8`, `e11e637b`.
- Previous nested Err.Erl test source had an import separator defect fixed in `ba7e8db8`; map alignment follow-up `ff8bf7ed`.
- Test execution and gofmt remain pending. Recent Actions runs report failure but job steps/logs are unavailable (job-log download returns BlobNotFound); do not infer the failure cause.

## Follow-up source hygiene

- Corrected the literal import separator in `ba7e8db8`; aligned the new test's map literal in `ff8bf7ed`.
- CI for `ba7e8db8` still reports both jobs failed, but GitHub's job-log endpoint returns BlobNotFound and the jobs endpoint exposes no steps. No reliable failure cause can be stated.
- Recheck CI after `ff8bf7ed`; do not mark formatting or tests passed without readable output.

## Err.Erl test import correction

- Static source review found the new test's ast/runtime import separator had been inserted as literal backslash-n text. Corrected in `ba7e8db8`.
- This was a compile-blocking source defect; do not treat the preceding test commit as buildable.
- New CI run for `ba7e8db8` must be inspected for actual test results. The previous run's logs/artifacts are no longer retrievable.
- Code test remains unexecuted locally; formatting and CI status are pending.

## Latest continuation — Err.Erl nested procedure propagation

- Added `TestErrErlPreservesFailingCalleeLineAtCallerHandler` in `internal/interpreter/err_object_test.go`.
- Callee raises error 741 on numbered line 100; caller invokes it on line 200 and catches it with `On Error GoTo`. Caller must observe `Err.Erl = 100`, not the call-site line 200.
- Also asserts `Err.Number = 741` and procedure activation state restoration.
- Code commit: `74d71ddc`; docs: `1f1cbff3`, `ff2b1fc7`, `fd059e28`.
- Committed but unexecuted. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- No production code changed; this pins the existing nested continuation line propagation contract.

---

## Latest continuation — Err.Source project identity fallback

- Added `TestErrRaiseUsesProjectIdentityOnlyWhenSourceIsOmitted`: omitted source falls back to `SetProjectIdentity`; explicit empty source remains empty; explicit non-empty source overrides the fallback.
- Added `TestHostRuntimeErrorWithoutSourceUsesProjectIdentity`: Host errors without source metadata expose the configured project identity.
- Tests: `internal/interpreter/err_object_test.go`.
- Commits: `b7019384` (tests), `2f27e977` (public VBA execution path); docs: `8dd951aa`, `f5f4c6c9`, `a21569a3`.
- Committed but unexecuted. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Compatibility detail: do not treat an explicitly supplied empty Source as omitted; only a missing argument triggers project-identity fallback.

---

## Latest continuation — successful Host Commit after GoTo handler recovery

- Added `TestHostTransactionCommitsAfterCalleeGoToHandlerResumeNext` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- Public VBA procedure mutates Host ByRef, handles an unknown-identifier runtime error using `On Error GoTo Handler` and `Resume Next`, then returns normally.
- Asserted that a handled VBA error permits transaction Commit: Host value becomes 11; Begin=1, Commit=1, Rollback=0, Close=1.
- Commits: `6800d11b` (initial), `4403c566` (focused assertion cleanup); devlog: `docs/DEVLOG_2026-12-08_HOST_GOTO_HANDLER_SUCCESSFUL_COMMIT.md`.
- Regression committed but unexecuted. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Combined with P10-HA-04, this now covers both sides of the boundary: handled VBA error permits Commit, but a later Host Commit failure is not swallowed by the handler.

---

## Follow-up — Host Commit failure after GoTo / Resume Next

- Added `TestHostCommitFailureIsNotSwallowedAfterGoToResumeNextHandler` alongside the Resume Next-mode regression.
- Covers `On Error GoTo Handler`, handler execution, `Resume Next`, successful VBA return, and a subsequent Host Commit rejection.
- Confirms handled VBA runtime error does not escape and the post-procedure Commit failure remains a definite `commit-failed` outcome.
- Commit: `5ce379f6`. Verification remains pending; no test pass is claimed.

---

## Latest continuation — Host Commit failure outside procedure-local On Error

- Added `TestHostCommitFailureIsNotSwallowedByCalleeResumeNext` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.
- The VBA procedure handles its own unknown-identifier error with `On Error Resume Next` and returns normally; the Host adapter then rejects Commit.
- Asserted the handled VBA error does not leak, the later Commit failure remains visible, outcome is definite `commit-failed`, no post-dispatch Rollback occurs, and Close runs once.
- Commit: `b80fcb1c`; devlog: `docs/DEVLOG_2026-12-08_HOST_COMMIT_FAILURE_OUTSIDE_VBA_HANDLER.md`.
- Regression is committed but unexecuted. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: add equivalent `On Error GoTo` / `Resume Next` coverage, then validate on runners with actionable Go 1.23 and Windows logs.

---

## Latest continuation — Rollback + Close panic aggregation at public invocation

- Added `TestHostTransactionRollbackAndClosePanicsAggregateAtPublicBoundary` to `internal/interpreter/host_procedure_transaction_outcome_test.go`.
- The public VBA procedure stages a local ByRef mutation then raises an unhandled VBA error. Adapter Rollback and Close both panic during finalization.
- Asserted the aggregate error preserves `ErrUnknownIdentifier`, the Rollback panic cause, and the Close panic cause; structured outcome is `rollback-failed`; Commit=0, Rollback=1, Close=1; Host value remains unchanged.
- Commit: `a0dbf31f`; devlog: `docs/DEVLOG_2026-12-08_HOST_ROLLBACK_CLOSE_PANIC_AGGREGATION_E2E.md`.
- Regression is committed but unexecuted. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: validate with actionable Go 1.23 CI logs, then test public-boundary On Error behavior separately from post-execution Host Commit failures.

---

## Latest continuation — end-to-end Host Stage panic / rollback

- Added `TestHostTransactionStagePanicRollsBackAndPreservesCauseEndToEnd` to `internal/interpreter/host_procedure_transaction_outcome_test.go`.
- A public VBA procedure mutates a transactional Host ByRef argument; the adapter panics during Stage of the writeback.
- Asserted original panic cause is preserved, Host value remains unchanged, Commit=0, Rollback=1, Close=1.
- Commit: `8b6c0cb7`; devlog: `docs/DEVLOG_2026-12-08_HOST_STAGE_PANIC_ROLLBACK_E2E.md`.
- Test is committed but not executed; no gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Complements P10-HA-01: failures before Commit can roll back; panic during Commit has unknown publication outcome and must not roll back.
- Next: public-invocation Rollback/Close panic aggregation and actionable Go 1.23 validation.

---

## Latest continuation — end-to-end Host Commit panic / unknown outcome

- Added `TestHostTransactionCommitPanicPropagatesUnknownOutcomeWithoutRollback` to `internal/interpreter/host_procedure_transaction_outcome_test.go`.
- A public VBA procedure mutates a transactional Host ByRef argument. The adapter fixture simulates publication (Host value becomes 11), then panics during Commit.
- Asserted structured `commit-outcome-unknown`, original panic cause, no Rollback after Commit dispatch, exactly one successful Close, and preservation of the published Host value.
- Commits: `0b2e0d09`, `47bee410`; devlog: `docs/DEVLOG_2026-12-08_HOST_COMMIT_PANIC_UNKNOWN_OUTCOME_E2E.md`.
- Regression is committed but unexecuted; no gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: validate on Go 1.23, then add public-invocation Stage/Rollback/Close failure paths and script-level On Error interaction coverage.

---

## Latest continuation — StageBatch cleanup panic during callback re-entry

- Added `TestAutomationOwnedReferenceTransactionStageBatchCleanupPanicReentryQueuesDisplacedOwner` to `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`.
- A rejected candidate's Release callback re-enters StageBatch, replaces an existing staged owner while cleanup is active, then panics. The displaced owner must be queued, not released recursively; the panic cause must remain discoverable; RetryCleanup must release candidate then displaced owner; Rollback releases the reentrant replacement.
- Expected callback sequence: rejected-candidate → rejected-candidate → initial-staged → reentrant-staged.
- Commit: `94d7f6c4`; devlog: `docs/DEVLOG_2026-12-08_STAGEBATCH_REENTRANT_CLEANUP_PANIC.md`.
- Verification is pending: no gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: execute the focused regression on a working Go 1.23 runner; then prioritize end-to-end VBA error propagation through Host Adapter rather than continuing isolated cleanup permutations.

---

## Latest continuation — reentrant owner Release failure retry

- Added `TestAutomationOwnedReferenceCellReentrantOwnerReleaseFailureIsRetryable` in `internal/runtime/automation_owned_reference_cell_reentrant_failure_retry_test.go`.
- The active Release callback registers a new owner after Close returns; both the active owner and the new owner then fail cleanup. The source owner must still be released, both failed obligations must remain reachable, and later retries must preserve LIFO ordering.
- Expected callback order: active → reentrant → source → reentrant → active → reentrant. Expected attempts: active 2, reentrant 3, source 1.
- Commits: `ddc44d71`, `9c9ef1ab`, `da06797f`; devlog: `docs/DEVLOG_2026-12-08_REENTRANT_OWNER_FAILURE_RETRY.md`.
- Test and formatting are unverified. No Go test, race, vet, or Windows/amd64 pass is claimed.
- Next: run the focused test and complete Go 1.23 / Windows Automation matrix on runners that publish real step logs; if it passes, move from this cleanup micro-domain to the next P10 end-to-end Host Adapter / VBA error-propagation gap.

---

## Latest continuation — panicking clone rollback cleanup

- Added `TestAutomationOwnedReferenceTransactionStageBatchCloneRollbackPanicIsRetryable`: a nested clone rollback callback panics on its first attempt; the panic must be classified and retained, then the scope succeeds on RetryCleanup.
- The test asserts the successful candidate owner is still cleaned during unwind and the clone scope alone is retried.
- Commit: `4b2f6f77`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- Test execution and gofmt remain unverified.
- Next: obtain actionable CI logs or a local checkout, then inspect StageBatch clone cleanup when callbacks enqueue additional cleanup during panic recovery.

---

## Latest continuation — cross-class cleanup order assertion

- Strengthened the mixed StageBatch clone rollback test to assert exact callback order: clone-scope initial failure, candidate-owner initial failure, clone-scope retry, candidate-owner retry.
- This checks that both obligation classes follow the same acquisition sequence and reverse-order retry path.
- Commit: `2b1a06d5`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- Local Go 1.23.2 exists, but the repository is not cloned locally and outbound GitHub access is unavailable. CI run `47908715619` has no steps, logs, or artifacts.
- Next: get an actionable runner result, then expand StageBatch clone failure coverage to multiple partial clones and panicking cleanup callbacks.

---

## Latest continuation — mixed clone rollback cleanup

- Added `TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup` to cover a nested clone rollback scope and a partially prepared candidate owner failing cleanup in the same StageBatch.
- Both failed obligations must survive in transaction cleanup state and succeed on one later retry each.
- Commit: `f22f326c`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- Test execution and formatting remain unverified.

---

## Latest continuation — StageBatch callback re-entry and Release retry

- Added `TestAutomationOwnedReferenceTransactionStageBatchCleanupCallbackCanReenterStageBatch`: re-entry occurs directly from the old staged owner's active Release callback; nested StageBatch must queue displaced owners for later cleanup.
- Added `TestAutomationOwnedReferenceTransactionStageBatchReleaseFailureIsRetryable`: a failed old-owner Release remains retryable after StageBatch returns a cleanup error.
- Commits: `78848772`, `dd87f145`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- No gofmt or tests have been run; these tests remain unverified.
- Next: inspect StageBatch + clone rollback scope interactions and obtain an actionable CI/local Go test run.

---

## Latest continuation — StageBatch atomicity and cleanup ordering

- Added `TestAutomationOwnedReferenceTransactionStageBatchReleasesReplacedOwnersInReverseCellOrder`: two-cell replacement verifies reverse stable cell cleanup order.
- Added `TestAutomationOwnedReferenceTransactionStageBatchValidationFailureIsAtomic`: incompatible declared type must not partially replace the staged set; already-cloned candidates are cleaned.
- Commits: `8b8f5772`, `648e6802`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- No gofmt or tests have been run; all new regressions remain unverified.
- Next: cover StageBatch cleanup callback re-entry and retryable failure, then validate on a working Go runner.

---

## Latest continuation — transaction cleanup retry and terminal arbitration

- Extended `internal/runtime/automation_owned_reference_transaction_cleanup_test.go` with `TestAutomationOwnedReferenceTransactionReentrantStageReleaseFailureIsRetryable`: a Stage rejected after Commit is retained; first Release fails, second RetryCleanup succeeds, and exactly two Release attempts are expected.
- Extended the blocked Commit callback test to call Rollback concurrently. Since Commit has already published and marked the transaction committed before invoking Release callbacks, Rollback must promptly reject.
- Commits: `868d5ce0`, `4493c53f`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- Verification has not run. No gofmt, tests, race, vet, or Windows build is claimed.
- Next: validate the new regression code with a functioning Go runner, then inspect StageBatch failure cleanup ordering and clone rollback scopes for matching retry guarantees.

---

## Latest continuation — owned transaction cleanup re-entry

- Added `TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup` in `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`.
- The test blocks Commit's old-owner Release callback, checks that concurrent RetryCleanup returns promptly, then re-enters Stage after Commit has made the transaction terminal. The rejected candidate must be queued, not lost or concurrently released.
- Lifecycle status must remain (committed, incomplete) until a subsequent RetryCleanup releases the late candidate exactly once, then report (committed, complete).
- Commits: `54bd98ce`, `e74690c1`; devlog: `docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md`.
- Verification has not run. No gofmt, tests, race, vet, or Windows build is claimed.
- Next: inject one Release failure for the reentrantly queued owner, assert stable retry ordering, then audit Commit/Rollback arbitration and clone-scope cleanup identity.

---

## Latest continuation — concurrent and reentrant owned-reference cleanup

- Added `TestAutomationOwnedReferenceCellConcurrentRetryCleanupIsNonBlocking`: a second RetryCleanup caller must return promptly while the first pass is blocked in Release; status reports incomplete, and the Release callback executes once.
- Added `TestAutomationOwnedReferenceCellReentrantRegistrationAfterCloseIsDrained`: Close runs during an active callback, then that callback registers a new owner after Close returns. The active drain must consume active → reentrant → source in order without stranding work.
- Commits: `b99ef4ac`, `7de4faaf`; devlog: `docs/DEVLOG_2026-12-08_CONCURRENT_REENTRANT_CELL_CLEANUP.md`.
- Verification has not run. No gofmt, tests, race, vet, or Windows build is claimed.
- Next: make the reentrantly registered owner's Release fail once and verify retry retention; then audit the owned transaction cleanup path for matching concurrent/reentrant guarantees.

---

## Latest continuation — reentrant cleanup status while a Release callback is active

- Strengthened `TestAutomationOwnedReferenceCellCloseDuringRetryDrainsNewOwner` in `internal/runtime/automation_owned_reference_cell_close_during_retry_test.go`.
- While the newest pending owner's Release callback blocks, both callback re-entry and an external caller query `RetryCleanupStatus`. Both must return promptly with `(false, nil)`; neither may deadlock or claim completion.
- The active drain must still consume the owner registered by concurrent Close, release exactly B → A → source, and finish with complete status and idempotent Close.
- Commits: `ecf80b04`, `642974da`, `39fed993`; devlog: `docs/DEVLOG_2026-12-08_REENTRANT_CLEANUP_STATUS.md`.
- Verification is unexecuted. Do not claim tests, race, vet, or Windows builds pass.
- Next: cover two simultaneous RetryCleanup callers during a blocked Release and reentrant registration of another pending owner after Close.

---

## Latest continuation — aliased IUnknown ByRef cleanup retry

- Added `TestBuildNativeDISPPARAMSUnknownAliasRetriesPendingReleaseAfterWritebackFailure` in `internal/runtime/automation_dispatch_windows_test.go`.
- Combines same-storage VT_UNKNOWN aliasing, non-NULL COM result adoption, first caller writeback failure, pending wrapper Release panic, and resource-scope cleanup retry.
- Expected accounting: one AddRef; two Release callbacks before retry (cell clone and failed pending wrapper); three total after successful retry. The test also verifies the native allocation is not silently freed while the pending wrapper remains owned.
- Commits: `793c2bb3` (test), `e71efd61` (assertion refinement); devlog: `docs/DEVLOG_2026-12-08_ALIASED_UNKNOWN_BYREF_RELEASE_RETRY.md`.
- Verification: not executed. Windows/amd64 compile, gofmt, focused/full tests, race, and vet remain unverified because recent Actions jobs have failed before runner startup.
- Next: obtain actual Windows execution, add equivalent VT_DISPATCH alias coverage, then exercise mixed alias cleanup and independent argument teardown failures.

---

## Latest continuation — incompatible COM interface ByRef aliases

- Added `TestBuildNativeDISPPARAMSRejectsAliasedUnknownAndDispatchByRef`, covering both argument orders when the same caller reference is declared as VT_UNKNOWN and VT_DISPATCH.
- The builder must reject this incompatible typed alias instead of merging unlike interface-pointer cells. A partially built resource scope is also closed in the test. Added positive coverage for both VT_UNKNOWN and VT_DISPATCH: same-type aliases share one native cell and invoke caller writeback exactly once. Added non-NULL simulated interface-pointer coverage asserting one staging-cell AddRef, one staging-cell Release, one caller-wrapper Release, and one writeback. Added failed-then-successful caller writeback retry coverage; retry must not AddRef again and both owners must release once.
- Test commits: `86c7950526a7b1aebf848ff9eedc1ba4648472f4`, `121923a78b4ed0ac36caa207054cd7596742db92`, `fdb37a1961e1afc84c90c4a671a6861b615d49af`, `8bb83e62e1735bd0dc449ba4b015a0329a2531a9`; devlog: `docs/DEVLOG_2026-12-08_BYREF_INTERFACE_ALIAS_TYPE_GUARD.md`.
- CI jobs fail before runner startup: runner_id=0, no runner name, empty step lists, and ~2-second run duration. This is consistent with runner provisioning failure, not evidence of a test assertion; exact infrastructure cause is unknown. No tests are verified.
- Next: restore actionable CI diagnostics or run tests in a Windows/amd64 environment; diagnose the failed jobs before extending failure injection. Then cover caller writeback and Release retry in the non-NULL alias scenario.

---

## Latest continuation — retry pending IUnknown ByRef Release

- Added `TestNativeAutomationUnknownByRefCloseRetriesPendingReleaseFailure`. It forces caller writeback failure, injects a panic in pending IUnknown Release, checks pending ownership and native storage remain retryable, then retries through the resource scope.
- The test asserts two Release callbacks after the first failed Close (shared-cell clone cleanup plus failed pending wrapper cleanup), then three after retry (successful pending wrapper cleanup). This callback ordering/count remains unverified until execution on Windows.
- Test commit: `7e6d249f77ac636cca3f8a9afc36e97009853254`; devlog: `docs/DEVLOG_2026-12-08_BYREF_UNKNOWN_RELEASE_RETRY.md`.
- No Go command was run. Windows/amd64 compile and tests remain unverified.
- Next: run the focused test on Windows, verify actual Release ordering, then run all runtime tests and audit IDispatch parity.

---

## Latest continuation — IUnknown ByRef pending cleanup

- Added `TestNativeAutomationUnknownByRefCloseDisposesPendingAfterWritebackFailure` to cover a COM-produced VT_UNKNOWN* result when caller writeback fails after publishing an independently owned clone to the shared cell.
- The regression verifies native-cell ownership transfer, pending wrapper retention, independent clone release, reset to null VT_UNKNOWN, and safe subsequent scope cleanup.
- Test commit: `675fa2cb277fe133ec1a4a9fe829ba28db778584`; devlog: `docs/DEVLOG_2026-12-08_BYREF_UNKNOWN_PENDING_CLEANUP_TEST.md`.
- No Go command was run. Windows/amd64 compilation and tests remain unverified; do not infer a pass from the commit.
- Next: cover IUnknown ByRef retry-success and Release failure paths, then obtain an actual Windows/amd64 CI run.

---

## Latest continuation — stale ByRef dispatch cleanup field

- Fixed a Windows/amd64 compile-time stale identifier in `NativeAutomationByRefArgument.Close`: the cleanup path referenced removed field `initialDispatch`, while the current struct stores `initialDispatchPointer uintptr`.
- Removed the obsolete preserve-wrapper parameter from `closeNativeAutomationDispatchValue`. The pending dispatch value is an independently adopted wrapper; `initialDispatchPointer` remains used by `readNative` to distinguish the initial native pointer from COM replacements.
- Production commit: `92cf326a687efbc87686e6e27360f957cc02e55d`; devlog: `docs/DEVLOG_2026-12-08_BYREF_DISPATCH_CLEANUP_FIELD_FIX.md`.
- No Go command was run. Windows/amd64 compilation and tests remain unverified; prior runner allocation failures do not establish a successful build.
- Next: get a real Windows/amd64 compile and continue auditing ByRef interface AddRef -> native storage -> read/adopt -> cell publication -> caller writeback -> cleanup retry.

---

## Latest continuation — nested Automation scope lease reuse

- Fixed nested native VARIANT decoding so callers that already hold an outer scope lease do not attempt a second `BeginUse()` after concurrent `Close()` has started.
- `automationValueFromNativeVariantWithScope` remains the top-level entry and acquires its own lease. New internal helper `automationValueFromNativeVariantWithScopeLease` accepts an explicit lease policy; use `false` only when an outer lease already covers native reads and cleanup registration.
- Invoke result decoding reuses the lease held by `InvokeNativeAutomationDispatch`; SAFEARRAY element decoding reuses the lease held by the per-element or full-array traversal.
- Added `TestNativeVariantNestedDecodeReusesOuterScopeLeaseDuringClose`: Close cannot complete under the outer lease, new BeginUse is rejected, nested decode succeeds, and source VariantClear occurs only after final release.
- Commits: Invoke `44fab3f1`, SAFEARRAY `5a28590b`, test `26f37666`, test cleanup refinement `7598dec1`, Close synchronization correction `0e9a14c1`; devlog `docs/DEVLOG_2026-12-08_NESTED_SCOPE_LEASE_REUSE.md`.
- Verification pending: no Go commands were run; Windows/amd64 compile, gofmt, focused/full tests, race, vet, and native COM execution remain unverified.

---

## Latest continuation — borrowed native VARIANT decode scope lease

- Added a scope lease at the start of `automationValueFromNativeVariantWithScope` whenever a caller scope is supplied. It protects borrowed native VARIANT payload reads, BSTR copying, interface AddRef, nested SAFEARRAY decoding, validation, and cleanup registration against concurrent source-scope Close.
- Added Windows regression `TestNativeVariantDecodeHoldsScopeLeaseAcrossBorrowedPayloadRead`; it blocks BSTR length access and asserts the source VARIANT is not cleared until decoding releases its lease.
- Production commit: `2b073f822e214bf913ec181a9fce0f7c7b19a06f`; test commits: `23b3ddbd17026492444527170234efef1796a7d6`, `ef8865491a0c21cf9b56bf0674e4b67afa7d59aa`; devlog: `docs/DEVLOG_2026-12-08_NATIVE_VARIANT_DECODE_SCOPE_LEASE.md`.
- Verification is pending. No local Go command was run; Windows/amd64 compile, gofmt, focused/full tests, race, vet, and native Automation execution remain unverified. Latest Actions runner allocation failure is not a source-level test result.
- Next: audit all borrowed native VARIANT and SAFEARRAY decode entry points. Confirm the lease starts before the first pointer dereference and remains held until decoded references and retryable cleanup are registered in a durable owner.

---

## Latest CI observation — whole-decode SAFEARRAY scope lease

- Actions run `47887330697` for the SAFEARRAY lease test-fixture correction failed before execution. Both jobs have `runner_id: 0`, no runner name, and no steps. This is not evidence of a Go compile/test failure.
- Latest code/test commits: implementation sequence through `8f97cb39`, test fixture correction `b3fc5db1`; devlog CI update `3d6f8db5`.
- Windows compilation and tests remain unverified; local Go execution has not been performed.

---
## 2026-12-08 continuation — lease entire borrowed SAFEARRAY decode

- `automationValueFromNativeSafeArray` now acquires a `scope.BeginUse()` lease before reading bounds and holds it across the full element loop, validation, and cleanup registration. This protects the source SAFEARRAY held by a scope-owned VARIANT, including gaps between individual `SafeArrayGetElement` calls.
- Standalone `ElementWithScope` calls acquire their own scope lease. The bulk decoder uses the private `elementWithScope(..., false)` path because its outer lease already protects the complete traversal; nested per-element lease acquisition would be rejected if Close began between elements.
- Added `TestNativeAutomationSafeArrayDecodeHoldsScopeLeaseAcrossAllElements`: blocks the first element read, starts scope.Close, confirms source and temporary cleanup have not run, then lets both elements decode before cleanup proceeds.
- Implementation commits: `5e4399bd`, `ecb53e52`, `6c4a19a4`, `b12e9bd4`, `8f97cb39`; test `268385bb` (import fix `a8da7900`, close-between-elements coverage `b71f9f76`); devlog `083f2637`.
- Tests remain unexecuted. Next audit: verify all borrowed native pointers used by decoding are covered by a scope lease, especially direct native VARIANT decoding paths outside Invoke and any nested SAFEARRAY decode paths.

---
## Latest CI observation — 2026-12-08 durable decode-scope cleanup

- Latest main head `c4cf98196f8917fe2a6e5b1b6617b1d537c1b004` triggered Actions run `47886075032`.
- Both jobs (`Test (Go 1.23)` and `Windows native Automation (Go 1.23)`) failed before execution: `runner_id: 0`, no runner name, no steps, completed within two seconds. No source-level test result is available.
- Durable caller-scope retry implementation and regression test are committed but remain unexecuted.

---

## 2026-12-08 continuation — durable cleanup ownership for borrowed SAFEARRAY decode

- `automationValueFromNativeSafeArray` wraps a borrowed SAFEARRAY pointer in a short-lived `NativeAutomationSafeArray`. A panic in `SafeArrayGetElement` followed by failed `VariantClear` was retained on that ephemeral wrapper, so caller-scope cleanup could not retry it after decode returned.
- Fixed `ElementWithScope` panic cleanup: if a caller scope is supplied, it now owns `cleanupScope.Close`; otherwise direct array reads keep the retry scope on the array instance.
- Added `TestNativeAutomationSafeArrayDecodeRetainsPanickedElementCleanupInCallerScope`, asserting failed first clear is retried by caller scope and is not repeated after successful cleanup.
- Commits: implementation `73e3ef6f`, test `e14bea8c`; devlog update follows.
- Next: review borrowed SAFEARRAY descriptor pinning across the entire multi-element decode, not just each individual element. Consider reentrant/concurrent destruction of the owning VARIANT between element reads, and whether a scope lease is needed to coordinate source VARIANT teardown with decode.

---

## Latest CI observation — 2026-12-08 successful-copy cleanup ordering

- Latest main head `9b61dba31cf6cf364fd188c309fd78776ded591e` triggered Actions run `47885328640`.
- Both Go 1.23 jobs failed before execution: `runner_id: 0`, empty runner name, no steps, and completion within two seconds. No source-level test result is available.
- The successful GetElement copy cleanup ordering fix and regression test are committed but unexecuted.

---

## 2026-12-08 continuation — successful GetElement copy cleanup ordering

- Fixed a second lifetime hole in `ElementWithScope`: after a successful `SafeArrayGetElement`, `releaseRead` could complete a reentrant parent `Close` and return a `SafeArrayDestroy` error before the temporary copied VARIANT had been registered for cleanup. The copy could then be abandoned.
- The success path now registers and decodes the copied VARIANT, closes the local temporary scope when applicable, and only then releases the parent read pin. Deferred destroy errors are joined with decode/clear errors.
- Added `TestNativeAutomationSafeArrayElementClearsTemporaryBeforeDeferredDestroyFailure`; it verifies the temporary VARIANT is cleared exactly once before a failed parent destroy, and retry only repeats SafeArrayDestroy.
- Commits: implementation `0ee09df7`, regression test `86b4ac2a`; devlog update follows.
- Validation remains blocked: previous Actions jobs had no runner/no steps; do not claim the Windows test passed.
- Next: audit ownership when caller-supplied scope retains a temporary VARIANT after source SAFEARRAY close, plus `VariantCopy`-equivalent paths and partial native writes. Check whether pending scopes must be linked to source array lifetime or whether independent COM copy ownership is sufficient under nested arrays/interfaces.

---

## Latest CI observation — 2026-12-08 GetElement cleanup ordering

- Latest main head `f07e00204f188550ed71f9d32e1855192b8320ab` triggered Actions run `47884723157`.
- Both Go 1.23 jobs again failed before execution: `runner_id: 0`, no runner name, no steps, and completion within two seconds. This provides no source-level compile/test signal.
- SAFEARRAY GetElement panic cleanup ordering fix and its Windows regression test are committed but unexecuted. Local GitHub clone remains unavailable because this environment cannot resolve `github.com`.

---

## 2026-12-08 continuation — SAFEARRAY GetElement panic cleanup ordering

- Fixed a parent/temporary ownership ordering hazard in `ElementWithScope`: on a `SafeArrayGetElement` panic, the output VARIANT is now cleared (or its failed cleanup scope retained) before `releaseRead` can complete a reentrant/deferred parent `Close`.
- This ensures `finishClose` retries retained temporary VARIANT cleanup before calling `SafeArrayDestroy`.
- Added `TestNativeAutomationSafeArrayPanickedElementClearsBeforeDeferredDestroy`: simulates partial output, reentrant Close, first VariantClear failure, successful retry, and asserts cleanup occurs before parent destroy.
- Commits: implementation `e1775f80`, test `b7dea41c`; devlog update follows.
- Tests have not run; GitHub Actions runner assignment remains unresolved. Do not claim Windows test pass.
- Next: inspect nested `VT_ARRAY` decode/encode transfer and whether successful `GetElement` plus decode failure always retains its copied VARIANT until nested child references are released; then audit `VariantCopy` callback panic semantics.

---

## Latest CI observation — 2026-12-08 SAFEARRAY bounds hardening

- Latest main head `e437dd66b39ab9c94f215c1167fc82e026966501` triggered Actions run `47884169761`.
- Both Go 1.23 jobs failed before execution: `runner_id: 0`, empty runner name, no steps, and completion within approximately 2–3 seconds. This is not evidence of a compile/test failure because no runner started.
- The SAFEARRAY bounds/Len changes and regression tests are committed but remain unexecuted. Local clone/testing remains unavailable because the execution environment cannot resolve `github.com`.

---

## 2026-12-08 continuation — SAFEARRAY bounds read pinning

- Fixed `NativeAutomationSafeArray.Len` holding `closeMu` across native bounds calls. It now pins `activeReads`, releases the mutex for native calls, and uses `releaseRead` so reentrant `Close` is deferred until the descriptor read ends.
- Wrapped `SafeArrayGetDim`, `SafeArrayGetLBound`, and `SafeArrayGetUBound` callback seams in `runNativeAutomationCallback`; panics are converted into typed errors. Enforced the SAFEARRAY `USHORT cDims` maximum before allocating or iterating bounds.
- Added tests: `TestNativeAutomationSafeArrayLenRecoversBoundsCallbackPanicAndReleasesPin`, `TestNativeAutomationSafeArrayLenAllowsReentrantCloseDuringBoundsRead`, `TestReadNativeSafeArrayBoundsRejectsDimensionCountBeyondUSHORT`, and `TestReadNativeSafeArrayBoundsRecoversDimensionCallbackPanics`.
- Commits: `1383418f`, `2e5e9507`, `94644e36`, `6a833edf`, `7c2c7497`; devlog update follows.
- Validation is still blocked by Actions runner assignment; Windows-specific code/tests have not run. Do not report them as passing.
- Next: examine whether `SafeArrayGetElement` can leave an ambiguous partially initialized VARIANT after panic and design a conservative cleanup contract; add bounds API HRESULT/panic tests if uncovered. Also review read pin release if cleanup callbacks reenter `Close` after the native copy.

---

## Latest CI observation — 2026-12-08 SAFEARRAY retry fix

- Latest code/docs head `188b7609ec42ce698852aa57b968648668c1775a` triggered Actions run `47883440716`.
- Both jobs again ended in failure with `runner_id: 0`, empty `runner_name`, and no steps (`started_at` and `completed_at` are only two seconds apart). This is consistent with runner assignment failure, not an executed Go test result.
- SAFEARRAY panic tests and deferred-cleanup concurrency regression are committed; neither has been executed in a CI runner yet.

---

## 2026-12-08 continuation — SAFEARRAY deferred cleanup retry serialization

- Fixed a real race in `NativeAutomationSafeArray.retryVariantCleanups`: previously a second caller could see an empty detached queue and return nil while another goroutine was still closing pending temporary VARIANT scopes. Late scopes retained during a retry could also be left queued after the active pass reported success.
- Added `cleanupRetrying` under `cleanupMu`. Concurrent retry attempts return `ErrAutomationResourceCleanupInProgress`; the active pass drains late-arriving scopes before success and requeues failed scopes without losing reverse cleanup ordering.
- Added `TestNativeAutomationSafeArraySerializesConcurrentTemporaryVariantRetries` for concurrent attempts, late registration, full draining, and idempotence.
- Commits: implementation `23dde082`; test `cedc5f82`; docs updates follow.
- No local Windows test execution. GitHub Actions runner assignment remains unresolved; the test is committed but unverified.
- Next: inspect the SAFEARRAY native read path's partial output handling and validate whether `SafeArrayGetElement` panic cleanup can safely call `VariantClear` on every partially written state; also audit descriptor pinning during `Len`.

---

## 2026-12-08 continuation — SAFEARRAY panic cleanup coverage

- Audited `BuildNativeAutomationSafeArray`, `ElementWithScope`, and `finishClose`. The builder already wraps `SafeArrayPutElement` and retains the parent array in its resource scope; `finishClose` wraps `SafeArrayDestroy` and preserves the pointer when cleanup returns an error.
- Added Windows amd64 regressions for the previously untested panic cases: `SafeArrayDestroy` panic preserves ownership and retries; `SafeArrayPutElement` panic is converted to a typed callback error, clears the temporary element VARIANT, and leaves the parent array for scope cleanup.
- Test commit: `ddd622bae117a46789aa7fbba3a718715cce4a1c`; devlog update follows.
- Tests remain unexecuted: current GitHub Actions jobs fail before runner assignment (`runner_id: 0`, empty steps), and no usable logs are available. No test pass is claimed.
- Next: inspect panic/partial-write semantics around `SafeArrayGetElement` and `VariantCopy` output initialization, and check `retryVariantCleanups` against concurrent `Close`/`ElementWithScope` calls.

---

## Verification update — latest VARIANT cleanup commits

- Test/import formatting commits: Windows test panic/reentry coverage `36011b25`, `9c08c571`, concurrent retry expectation `d5f2f409`, import ordering `ddb89418`, fixture formatting `68810068`.
- GitHub Actions run `47882404595` for the latest formatting commit again shows both jobs failed before runner assignment: `runner_id: 0`, empty `runner_name`, and no steps. This confirms the current CI signal still does not execute the workflow steps.
- Latest `main` head at this handoff update: `68810068`.

---

## CI runner diagnosis — 2026-12-08

- Inspected workflow `.github/workflows/ci.yml`: both jobs run checkout, Go 1.23 setup, formatting, tests, and upload diagnostics with `if: always()`.
- Run `47881981318` created both jobs but GitHub reports `runner_id: 0`, empty `runner_name`, `steps: []`, and a roughly 2–3 second job lifetime. No runner ever appears to have been assigned, so the reported failures do not establish a source compile/test failure.
- The diagnostics artifact list is empty because no runner executed the upload step. The most recent five runs show the same pattern; exact account billing/Actions policy cause is not exposed by these API responses.
- Container has Go 1.23.2 installed, but cannot resolve `github.com`, so repository clone/local test execution was blocked. Need restore a working GitHub Actions runner or provide a reachable source mirror before treating CI as a code signal.

---

## 2026-12-08 continuation — Panic-safe reentrant native VARIANT cleanup

- `NativeAutomationVariantArg.Clear` and `NativeAutomationVariantArgBuffer.Clear` now call `VariantClear` through `runNativeAutomationCallback`; panics become retryable errors. Buffer teardown continues clearing other initialized elements and retries only failed/panicked slots.
- Both cleanup methods now mark `closing`, release their mutex during native callbacks, and return `ErrAutomationResourceCleanupInProgress` on reentry rather than deadlocking inside a COM `Release` callback.
- Added Windows amd64 regression tests for single VARIANT panic retry, buffer panic sibling continuation/retry, and reentrant cleanup. Updated the existing concurrent scope-close test to expect an in-progress result and retry after the active clear finishes.
- Commits: production `70a1b523`, `082dd16a`; tests `36011b25`, `9c08c571`, `d5f2f409`; devlog update follows.
- Actions runs `47881491428`, `47881550110`, `47881684613`, `47881882787`, and `47881981318` all fail both Go 1.23 and Windows native Automation jobs. Job step lists are empty and logs cannot be downloaded; no cause can be established. No local Go compiler/test execution is possible because the container cannot resolve GitHub for a clone.
- Next: investigate CI infrastructure/configuration (workflow job metadata, runner setup, checkout/toolchain steps) rather than layering more runtime changes onto an unverified branch; then reproduce Linux tests and Windows amd64 tests on a functioning runner.

---

## 2026-12-08 continuation — Provider panic-safe Automation conversion

- Wrapped the full `AutomationValueToVariant` transaction in a panic boundary. Provider callback panics become `AutomationValueConversionPanicError`; every ByRef snapshot already registered in the temporary resource scope is rolled back before returning.
- Added `TestAutomationValueToVariantRecoversProviderPanicAndRollsBackSnapshots`. The second reference panics on its third read, after root validation and after the first ByRef snapshot has been acquired by conversion.
- Commits: implementation `9fe0dd14`; regression `694a034b`; devlog update follows.
- GitHub reported no workflow run or combined status for regression commit `694a034b`. Earlier related runs failed in Linux and Windows jobs but exposed no usable step logs. No local Go toolchain/test execution has been performed.
- Next: inspect native Windows `VARIANT`/SAFEARRAY decode and encode paths for panic/error cleanup gaps; then obtain an actionable CI runner result before claiming this branch is verified.

---

## CI diagnostic — 2026-12-08 nested ByRef conversion commits

- GitHub Actions runs `47880302586` (test commit `423839d7`) and `47880342351` (devlog commit `fe76cd8f`) both report failure in Linux Go 1.23 and Windows native Automation jobs.
- GitHub's job API returns no step summaries (`steps: []`, `logs_url: null`); fetching job logs returns `BlobNotFound`, and the runs expose no artifacts. The later handoff-only commit has no new workflow run.
- This is an unresolved CI failure, not evidence that the new tests passed or that a particular source change caused the failure. Obtain usable runner logs or reproduce with local `gofmt`, `go test ./...`, `go test -race ./...`, and Windows tests before merging further behavior claims.

---

## 2026-12-08 continuation — Transactional nested VT_BYREF conversion

- Found a conversion transaction leak: an independently-owned nested `VT_BYREF` snapshot could be converted successfully, then become unreachable if a later SAFEARRAY element failed conversion.
- `AutomationValueToVariant` now tracks every independently-owned ByRef snapshot in one temporary `AutomationResourceScope`. Failure rolls back all registered snapshots in reverse acquisition order; success disowns the complete resource set and transfers ownership to the returned Variant.
- Cleanup uses `closeAutomationReferenceSnapshot`, so failed native Release remains retryable through the originating reference cell.
- Added `TestAutomationValueToVariantRollsBackEarlierNestedByRefSnapshotsOnLaterFailure` and `TestAutomationValueToVariantTransfersNestedByRefSnapshotsOnSuccess`.
- Added `TestAutomationValueToVariantRetainsNestedByRefRollbackFailure`: failed rollback Release remains in the reference cell's retry queue and is discharged by `RetryCleanup`.
- Test commits `42298b2e`, `423839d7` (refined to fail specifically during conversion-time rollback); devlog amendment follows.
- Commits: implementation `b0edba4c`; tests `8ad28f37`; devlog `42164ea3`; README `133ad963`.
- No local Go execution; gofmt, compilation, focused/full tests, race, vet, and Windows Automation remain unverified.
- Next: add the complementary nested-ByRef rollback-failure test (Release fails once, cell retains and retries it), then audit `VariantToAutomationValue` for partial native ownership (currently it should remain allocation-free) and verify native adapters' SAFEARRAY/VARIANT buffer cleanup transactions.

---

## 2026-12-08 continuation — Iterative cycle-safe Automation cleanup (authoritative fix)

- Corrected the earlier implementation-location mistake: `automationValueCleanupScope` is defined in `internal/runtime/automation_owned_value.go`. The earlier `486d508c` commit touched the wrong file and did not change the authoritative recursive walker.
- Replaced the actual recursive walker with an explicit pending-value stack in commit `5fca88ce5303a615f561e9b602e73bcef5d2d4e3`.
- Slice backing-view identity uses pointer, length, and capacity. Elements are reverse-pushed so traversal/acquisition remains left-to-right and scope release remains reverse-order.
- Existing test `TestCloseOwnedAutomationValueHandlesCyclicArrayPayload` in `automation_owned_value_cleanup_test.go` covers a self-referential nested Variant and exactly-once Release.
- Updated devlog `efed0c58` and README index `70626828` to correct the record.
- No local Go execution. Formatting, compile, focused/full tests, race, vet, and Windows Automation remain unverified.
- Next: audit `AutomationValueToVariant` and `VariantToAutomationValue` traversal, specifically recursive nested-array conversion and partial clone/rollback ownership on error or panic. Add malformed-cycle safety only where conversion APIs can receive unvalidated values; preserve validated public API behavior and VT_BYREF borrowing.

---

## 2026-12-08 continuation — Cycle-safe Automation value cleanup traversal

- Replaced recursive `automationValueCleanupScope` with an iterative traversal of nested `[]AutomationValue` payloads.
- Track backing-view identity (`pointer`, `length`, `capacity`) to terminate cyclic/self-referential malformed payloads and avoid duplicate traversal; preserve left-to-right acquisition and reverse-order release.
- Added `TestCloseOwnedAutomationValueHandlesCyclicArrayPayload`; it verifies an owned COM wrapper inside a self-referential array is released exactly once without stack overflow.
- Commits: production `486d508c`; regression `588435e6`; devlog `99af8f3b`; README index `fe76c0b9`.
- No local Go toolchain/test execution. Formatting, compile, focused/full tests, race, vet, and Windows Automation remain unverified.
- Next: inspect Automation value-to-Variant conversion and cleanup paths for recursive payload walkers with the same cycle/stack-safety issue; then continue auditing provider callbacks and native resource ownership transfers.

---

## 2026-12-08 continuation — Retryable direct Automation value teardown

- Changed `CloseOwnedAutomationValue` to build an `AutomationResourceScope` and return `AutomationCloseError` when any provider Release remains pending; removed the superseded recursive walker that called provider `Close` directly.
- Cleanup continues across array siblings when a Release panics; successful leaves remain discharged and only failed/panicked callbacks are retried by `RetryCleanup`.
- Added `TestCloseOwnedAutomationValueRetainsReleaseErrorForRetry` and `TestCloseOwnedAutomationValueContinuesAfterReleasePanicAndRetries`.
- Commits: production `e7e4d3fb`, `7d3c7ba9`; tests `b02bd654`; devlog `e015a7ab` (amended); README index updated.
- No local Go execution. Compilation, focused/full tests, race, vet, and Windows Automation validation remain unverified.
- Next: audit every other direct provider `Close`/`Release` call in Automation conversion, partial clone, nested-array, and Variant teardown paths; convert only ownership-bearing paths to retryable cleanup scopes, preserving borrowed `VT_BYREF` semantics.

---

## 2026-12-08 continuation — Invalid clone Release panic and multiple rollback obligations

- Fixed the last direct provider `Close` call found in `cloneOwnedAutomationValue`: invalid cloned objects now use `runAutomationResourceCleanup` and remain retryable after Release panic.
- Regression tests: `TestCloneOwnedAutomationValueRetainsPanicClosingInvalidCloneForRetry`; `TestCloneOwnedAutomationValueAttemptsEveryRollbackReleasePanicAndRetriesInReverseOrder`.
- Multi-obligation test proves two Release panics are both attempted and independently retried in reverse acquisition order.
- Commits: production `876c5560`; tests `29229428`, `94b34e53`; devlog `5855b214`.
- No local Go execution. Actions run `47866648725` has two failed jobs but no steps/log URLs. Do not claim tests passed.
- Next: audit every provider-supplied cleanup callback reachable from value conversion, nested partial clone errors, and close-owned-value paths; then investigate why Actions fails before exposing step metadata and obtain a working local/remote verification path.

---

## 2026-12-08 continuation — Rollback Release panic containment

- Immediate rollback of acquired references in `CloneOwnedAutomationValue` now calls `runAutomationResourceCleanup`, so provider Release panics become retryable cleanup errors rather than escaping the rollback loop.
- The malformed partial-clone cleanup path uses the same panic boundary.
- Added `TestCloneOwnedAutomationValueRetainsRollbackReleasePanicForRetry`; it verifies both the original clone panic and Release panic remain discoverable, then checks retry and idempotence.
- Commits: production `863d1d81`; regression fixture/test `14219c7d`, `404d4e1f`, `5462ce8b`, `e8ccd66c`; devlog `5ae209a2`.
- No local Go execution. CI still needs to be checked; do not claim tests passed.
- Next: inspect rollback ordering when several acquired references panic during Release, and verify all callbacks are attempted and each pending obligation remains independently retryable; then focus on CI runner diagnosis.

---

## 2026-12-08 continuation — Automation clone panic rollback

- Production change: `CloneOwnedAutomationValue` now catches panics from provider-supplied recursive clone calls, turns them into clone errors, and executes the normal reverse-acquisition rollback. Error-valued panic causes remain discoverable via `errors.Is`.
- Failed rollback Release remains reachable via `AutomationCloneError.Cleanup` and can be retried.
- Tests: `TestCloneOwnedAutomationValueRollsBackEarlierReferencesWhenLaterClonePanics`; `TestAutomationOwnedReferenceBeginReleasesSnapshotPinAfterClonePanic`.
- Commits: production `9e28b708`; formatting correction `0857300b`; tests `e4172e5d`, `70348a04`; devlog `f966e803`.
- No local Go execution. Actions run `47864618089` was queued when last checked; do not claim test success without reading its completed jobs/logs.
- Next: audit panics from Release/Close during clone rollback (the current fix addresses clone-provider panics), add regression coverage for a rollback Release panic without losing the original clone panic, then run focused/full/race/vet and Windows Automation.

---

## 2026-12-08 continuation — Multiple Array branches rollback

- Added `internal/runtime/object_reference_transaction_multi_branch_rollback_test.go` with `TestCloneOwnedObjectReferencesRollsBackAcrossMultipleArrayBranches`.
- Scenario: outer UDT Alpha; Array element 1 Beta; Array element 2 Gamma then Omega Retain panic; Array element 3 must not be visited. All acquired leases fail first Release.
- Assertions: original panic is discoverable with `errors.Is`; pending cleanup with `errors.As`; global rollback order Gamma → Beta → Alpha; retry order preserved; repeated retry idempotent.
- Test commit: `3c1d6aa2599e3ca84d24d14e8e7acb1d4d20527a`; devlog `953f2ff2dc663135d670b86010258234b48a7c97`.
- No local Go command was run. Prior Actions jobs had no step/log metadata; do not claim compilation or tests passed.
- Next: extend to multiple nested arrays and mixed returned errors/panics across separate branches; audit partial construction and concurrent cleanup retry; obtain an actual runner for focused/full/race/vet and Windows Automation.

---

## 2026-12-08 continuation — nested Array/UDT transaction rollback

- Added `TestCloneOwnedObjectReferencesRollsBackNestedArrayUDTInReverseAcquisitionOrder` in `internal/runtime/object_reference_transaction_nested_rollback_test.go`.
- Scenario: outer UDT Alpha lease; nested Array → inner UDT Beta returns a lease plus error; Gamma then panics in Retain. Beta and Alpha each fail their first rollback Release.
- Regression asserts reverse global acquisition order (Beta, Alpha), preservation of the original panic and `PendingObjectReferenceCleanup`, ordered retry, and idempotent completion.
- Commits: test `16e6787db758a68973374ca79b0cadd73be5ada0`; devlog and plan/status updates follow in main history.
- No local Go command was run and no workflow run was returned for the test commit. Do not claim compilation/tests/race/vet/Windows validation.
- Next: expand to multiple nested array entries and failures in separate branches; audit lease implementations that return partial leases or panic; obtain a functioning runner for focused/full/race/vet and Windows Automation checks.

---

## 2026-12-07 continuation — pointer-backed TypeLib defaults

- Refactored Windows event TypeLib default conversion to accept both `typelib.AutomationValue` and `*typelib.AutomationValue`; the pointer form is validated and follows the same subtype mapping.
- A nil pointer is rejected when passed as an explicit default; it is not silently interpreted as Empty.
- Valid `VT_BYREF` wrappers are rejected as TypeLib defaults. The reference cell is invocation metadata and must not be collapsed into a value default.
- Added `TestNativeAutomationEventDefaultAcceptsPointerPayloadAndRejectsByRef` for pointer Missing, nil pointer, and ByRef rejection.
- Commits: refactor `bd17f386`, boundary correction `4ed302fd`, regression `ea888333`, formatting `cb20757` / `ad1096c8`, devlog `297b07b7`, README `2dc88936`.
- No compiler, gofmt, or tests were executed; Windows/amd64 changes remain unverified.
- Next major task: implement a separate Windows native TypeLib reader that extracts `PARAMDESCEX` into portable `typelib.AutomationValue`, carefully balancing `ITypeLib` / `ITypeInfo` and descriptor/VARIANT lifetimes. Feed its host-neutral `LibraryDescriptor` into existing `ImportLibrary`; do not put COM calls into `internal/typelib`.

---

## 2026-12-07 continuation — extended Automation scalar defaults and optional flags

- Extended `nativeAutomationEventDefault` to convert `typelib.VariantDate` via `DateFromOADate`, exact `VariantCurrency` decimal text to VBA Currency's four-decimal scaled integer, exact `VariantDecimal` text to runtime Decimal, and nested `VariantVariant` recursively. Inexact Currency and unsupported compound values fail explicitly.
- Added `TestNativeAutomationEventDefaultConvertsExtendedScalarKinds` for Currency, Decimal, Date, nested Missing, and excess Currency scale.
- Extended the multi-source/inherited event TypeLib resolver fixture with an `FOPT`-only parameter (`ParamFlagOptional` without `ParamFlagHasDefault`). It asserts `Optional=true` and `HasDefault=false`, distinct from the prior explicit `VT_ERROR / DISP_E_PARAMNOTFOUND` default.
- Commits: conversion `77e5d22f`, conversion tests `bdb35890`, FOPT-only regression `1f723a8a`, devlog `d609c412`, README index `d29d3e52`.
- No Go compiler, gofmt, or test command was executed. Windows-only changes remain unverified. Recent Actions jobs fail immediately with no step records/logs; do not interpret them as source test results.
- Next: locate or implement the native Windows `ITypeLib` / `ITypeInfo` reader that fills `LibraryDescriptor`. The portable `ImportLibrary` only normalizes host-supplied descriptors. Focus on safe `PARAMDESCEX.varDefaultValue` extraction, FOPT/FHASDEFAULT flags, VARIANT cleanup on all error paths, and balanced `ReleaseFuncDesc` / `ReleaseTypeAttr`.

---

## 2026-12-07 continuation — preserve omitted optional TypeLib defaults

- Fixed `nativeAutomationEventDefault` in `internal/runtime/automation_event_typelib_windows.go` to consume portable `typelib.AutomationValue` defaults. `VariantMissing` and `VariantError` with `DISP_E_PARAMNOTFOUND` (`0x80020004`) now map to VBA `Missing()`, while ordinary `VariantError` remains `ErrorValue` and Empty/Null stay distinct. Common scalar values are converted with bounds checks; unsupported compound defaults fail explicitly.
- Added focused Windows regression `TestNativeAutomationEventDefaultConvertsMissingAutomationSentinel` and extended the multi-source/inherited event fixture so an optional Variant default encoded as `VT_ERROR / DISP_E_PARAMNOTFOUND` is verified end-to-end as `MissingKind`, with its own formal argument DISPID.
- Commits: production `087115bd`, focused test `dbc71d29`, resolver regression `f230f184`, devlog `b8d31500`, README index `9f40fc11`.
- No Go compiler/test command was executed. The Windows-only changes are committed but unverified. Run `go test ./internal/runtime -run 'TestNativeAutomationEventDefault|TestResolveNativeAutomationEventInterfaces'` on Windows amd64, then full Linux/Windows suites.
- Next: inspect the Windows TypeLib adapter's `PARAMDESCEX` / VARIANT extraction path. Verify it materializes `VT_ERROR / DISP_E_PARAMNOTFOUND` as `typelib.AutomationValue{Kind: VariantError, ErrorCode: ...}`; separately cover `FOPT` without `FHASDEFAULT`. Keep native VARIANT ownership and cleanup in the Windows adapter.

---

## 2026-12-07 continuation — multiple and inherited Automation event sources

- Added Windows amd64 regression `TestResolveNativeAutomationEventInterfacesResolvesMultipleSourcesAndInheritedMembers` in `internal/runtime/automation_event_typelib_windows_test.go`.
- The fixture declares two outgoing source interfaces; the default source inherits a base dispatch interface. It checks both source contracts, default-source flags, root-first inherited event ordering, and an optional event parameter's zero-based DISPID plus converted explicit default value.
- No production change was required: existing CoClass source resolution and TypeLib interface inheritance projection already cover this model. This adds evidence for the current behavior rather than duplicating resolver logic.
- Commits: regression `75e9a6cb`, devlog `0bc02454`, README index `f0efc4b8`.
- No Go compiler/test command was executed. This Windows-only test is committed but unverified; run focused TypeLib resolver tests on Windows amd64, then full Linux/Windows suites.
- Next: inspect the Windows TypeLib importer path for real outgoing dispinterface metadata, especially optional/default flags, VT_ERROR/DISP_E_PARAMNOTFOUND, dual/dispatch inheritance, and default-source flag projection. Add imported-metadata fixtures before changing runtime projection.

---

## 2026-12-07 continuation — TypeLib parameter DISPID convention verified

- Checked Microsoft's `ITypeInfo::GetIDsOfNames` documentation: parameter DISPIDs are zero-based formal argument ordinals (0 for the first parameter, 1 for the second, etc.). Checked MS-OAUT `ITypeInfo::GetNames`: dispinterface parameter-name lists omit `[lcid]` and `[retval]` entries. Thus `ResolveNativeAutomationEventInterfaces` assigning `int32(len(event.Parameters))` after those exclusions is correct; no ordinal algorithm change is needed.
- Hardened `NativeAutomationEventCall.AutomationArguments` to reject duplicate DISPID values in its parameter metadata before mapping caller arguments. Previously the first matching parameter silently won, which could leave an ambiguous formal argument frame.
- Added `TestNativeAutomationEventCallRejectsDuplicateParameterMetadataDISPIDs`; the existing resolver fixture already checks visible parameter DISPIDs `[0, 1]` after excluding LCID/retval.
- Commits: guard `52755b24`, resolver comment `fd42b673`, regression `398f3d3e`, devlog `b97b334b`, README index `1e4669c5`.
- References: https://learn.microsoft.com/en-us/windows/win32/api/oaidl/nf-oaidl-itypeinfo-getidsofnames and https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-oaut/78533af1-f186-40f7-8b3d-c65ba9c6ee3c.
- No Go compiler/test command was executed. The changes are committed but unverified; run focused Windows runtime/TypeLib tests and full Linux/Windows suites on a functioning runner.
- Next: add TypeLib resolver coverage for optional/default argument holes and inherited source-interface members; inspect real Office source-interface metadata fixtures for selection/inheritance behavior without altering the documented parameter ordinal rule.

---

## 2026-12-07 continuation — event argument binding validation

- Added `TestWithEventsAutomationArgumentBindingFailureUpdatesErrWithoutWriteBack` in `internal/interpreter/automation_events_test.go`: a non-numeric string supplied for a ByRef LONG event parameter fails conversion before the VBA handler body; the host reference remains unchanged and the EvaluationContext retains `Err.Number` / `Err.Description`.
- Added `TestNativeAutomationEventCallRejectsInvalidNamedArgumentDISPIDs` in `internal/runtime/automation_event_sink_windows_test.go`, covering unknown named parameter DISPID, duplicate named parameter, and named-DISPID/argument-count mismatch. Each asserts no partially mapped frame is returned.
- Audited the native sink's `rgvarg` copy path: it preserves named slots first and reverses the positional suffix while snapshotting, so `NativeAutomationEventCall.Arguments` is already in normalized named-then-formal-positional order. Do not reverse again in `AutomationArguments`.
- Commits: interpreter test `1fdb5fe0`, robustness follow-up `0e3cd3d0`, native mapping test `931e7044`, test import `bbfe0d20`, devlog `675890ec`, README index `0ae4a7b4`.
- No Go compiler/test command was executed. Interpreter regression and Windows-only native test are committed but unverified. Run focused Linux interpreter tests and Windows Automation tests, then full suites.
- Next: validate TypeLib parameter-name DISPIDs against real outgoing dispinterfaces and `ITypeInfo::GetIDsOfNames`; extend the event mapping matrix for mixed named/positional arguments and optional holes. Keep native COM memory/apartment code in the Windows adapter.

---

## 2026-12-07 continuation — WithEvents argument binding failure boundary

- Added `TestWithEventsAutomationArgumentBindingFailureUpdatesErrWithoutWriteBack` in `internal/interpreter/automation_events_test.go`. A metadata-aware Automation source declares a ByRef LONG event parameter and supplies a non-numeric string to a VBA Long handler, exercising argument conversion failure before the handler body executes.
- The regression asserts the callback returns an error, the host ByRef reference remains unchanged, and the owning EvaluationContext exposes non-zero `Err.Number` plus non-empty `Err.Description` after callback return.
- This complements existing event procedure-body failure and typed Automation ByRef write-back failure coverage. The three failure boundaries are now explicitly represented: binding, handler execution, and host write-back.
- Commits: test `1fdb5fe0`; assertion robustness follow-up `0e3cd3d0`; devlog `934e73a6`; README index `ff5c384d`.
- No Go compiler/test command was executed; test is committed but unverified. Run focused interpreter event tests and full Linux/Windows suites when a working runner is available.
- Next: inspect the callback binder's precise conversion semantics and add duplicate/unknown named event argument mapping tests at the native DISPPARAMS boundary. Validate parameter DISPID behavior with real `ITypeInfo::GetIDsOfNames` evidence before modifying TypeLib mapping.

---

## 2026-12-07 continuation — typed Automation exception across WithEvents

- Added Windows-independent `TestWithEventsAutomationCallbackPreservesTypedAutomationException` in `internal/interpreter/automation_events_test.go`. It injects a typed `runtime.AutomationExceptionError` at synchronous ByRef write-back, then verifies `errors.As` still finds the original typed cause and the owning context exposes WCode/Description/Source through `Err`.
- The test exercises the entire interpreter boundary: WithEvents binding, event procedure invocation, staged ByRef argument, host write-back failure, callback error return, and Err-state recording.
- Commits: regression `1a1f3fbd`; devlog `7334a7e2`; README index `7581958e`.
- Audited `ResolveNativeAutomationEventInterfaces`: parameter named-argument DISPIDs are currently synthesized from formal parameter ordinal because the portable FUNCDESC/PARAMDESC model has no independent parameter DISPID. This assumption is documented for validation against real outgoing dispinterfaces / `ITypeInfo::GetIDsOfNames`; do not alter without authoritative COM behavior evidence.
- Validation remains pending: no Go test command was executed in this session. Run the new focused test and full Linux/Windows suites on a functioning runner.
- Next: test Automation callback failures from argument binding (before procedure entry) and from ByRef write-back separately; then validate the parameter DISPID convention using a real TypeLib fixture or Windows-native `ITypeInfo::GetIDsOfNames` integration test. Continue preserving source-interface and adapter boundaries.

---

## 2026-12-07 continuation — WithEvents callback error state handoff

- Updated both metadata-aware `AutomationEventSource` and legacy `EventSource` WithEvents callback paths to call the owning `EvaluationContext.recordRuntimeError` whenever the callback returns an error. The original error object is returned unchanged to the source, so typed `AutomationExceptionError` / EXCEPINFO causes remain discoverable by the native event sink.
- Callback lease release remains deferred; stale/closed generations still return before entering VBA code. The change covers procedure errors, event argument binding failures, and synchronous ByRef write-back failures at the callback boundary.
- Extended `TestAutomationEventByRefHandlerFailureDoesNotWriteBack` to verify `Err.Number` and `Err.Description` remain visible after the host callback returns the failure.
- Commits: callback recording `ca9091be`; regression assertion `e1ff909b`; devlog `689024f1`; README index `668891bb`.
- This is an interpreter error-state handoff, not a claim that an EvaluationContext supports concurrent arbitrary execution or that VBA `On Error` semantics were changed. Native apartment/thread affinity remains the source adapter's responsibility.
- Validation remains pending; run the focused interpreter event tests plus Linux and Windows suites when GitHub Actions exposes actual steps/logs.
- Next: add a Windows-independent test using a typed `AutomationExceptionError` from an Automation event callback and assert both `errors.As` preservation at the source boundary and the corresponding `Err` properties. Then audit COM event argument mapping: named DISPID assignment, optional/missing defaults, and the current typelib parameter DISPID synthesis (which must be checked against actual FUNCDESC metadata rather than inferred from ordinal positions).

---

## 2026-12-07 continuation — Native Invoke and event EXCEPINFO integration

- Connected Windows amd64 `InvokeNativeAutomationDispatch` failures to `NewAutomationExceptionHostError`; native EXCEPINFO now preserves WCode, SCODE, description, source, help file/context, original Invoke HRESULT, and raw `puArgErr` for `DISP_E_TYPEMISMATCH` / `DISP_E_PARAMNOTFOUND` only.
- Corrected the Windows EXCEPINFO copy path and both Windows tests to use `AutomationExceptionInfo.WCode` consistently (the earlier `Code` references did not match the platform-neutral struct).
- Event sink handler errors now populate COM EXCEPINFO description/source/help fields and preserve typed Automation WCode/SCODE/Invoke HRESULT where present. Panic containment remains intact.
- Added Windows-specific tests for native Invoke error transport/classification and outgoing event EXCEPINFO export. Devlog: `docs/DEVLOG_2026-12-07_NATIVE_EXCEPINFO_INTEGRATION.md`.
- Commits: Invoke wiring `3f626f01`; WCode test correction `c140d8a5`; event EXCEPINFO export `c613dd30`; event test `5553fb6e`; Invoke integration test `2478a313`; deferred-fill WCode correction `ebfd1c9c`; devlog `ec83ee1f`; README index `ab1b2c78`.
- Latest observed Actions run `47839529666` failed both Go 1.23 and Windows native Automation jobs with `steps: null` and `logs_url: null`. No compiler/test logs are available. The latest test correction was committed after that run and remains unverified. Do not claim successful compilation or tests.
- Next: resume the interpreter-facing WithEvents callback path. Specifically trace the metadata-aware event call from the native sink into the event dispatcher, ensure mapped RuntimeError reaches the VBA Err state without losing the AutomationExceptionError cause, and add a Windows-independent integration test at the runtime/interpreter boundary. Then revisit formal parameter-index translation using typelib metadata.

---

## 2026-12-07 continuation — Automation EXCEPINFO / Err mapping

- Added platform-neutral `AutomationExceptionInfo` and `AutomationExceptionError` in `internal/runtime/errors.go`. The payload retains EXCEPINFO wCode/scode, original Invoke HRESULT, Description, Source, HelpFile, HelpContext, and raw puArgErr index.
- Added `NewAutomationExceptionHostError` to route the payload through the existing HostError / RuntimeError mapping without introducing Windows or Office dependencies into the language runtime.
- Error-number precedence: non-zero wCode is authoritative; otherwise scode is mapped; if scode is absent, the original Invoke HRESULT is mapped. Raw puArgErr remains in COM rgvarg order and is deliberately not guessed into formal VBA argument order.
- Added interpreter tests for scode precedence, wCode precedence, Invoke-HRESULT fallback, preserved native metadata, raw puArgErr retention, and visibility through Err.Number / Description / Source / HelpFile / HelpContext. Devlog: `docs/DEVLOG_2026-12-07_EXCEPINFO_ERR_MAPPING.md`.
- Commits: runtime type `292dde6d`; mapping tests `0e7cc594`; Err integration test `7920cf4e`; devlog `8c966f69`; README index `6748fef0`; formatting follow-ups `70ae361e`, `6236bd0e`, `5a757380`.
- Verification remains pending. Actions run `47838874625` for this handoff failed in both Go 1.23 and Windows native Automation jobs with `steps: null` and `logs_url: null`; no Go commands were observed. No test pass is claimed.
- Next: wire the Windows native IDispatch event sink's EXCEPINFO and puArgErr outputs into `NewAutomationExceptionHostError`, then exercise the full native Invoke -> host adapter -> interpreter Err path on Windows. Keep callback panics and callback-scoped ByRef lifetime rules intact.

---

## 2026-12-07 continuation — CI runner availability and workstream reset

- Inspected the current `main` head at `5f6a6c0078d7c320745395d388407acd17e31724` and its push workflow run `47838275942`.
- Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` completed with failure, but GitHub returned `steps: null` and `logs_url: null`. The jobs therefore provide no evidence that a Go compiler or test command actually ran; do not classify this as either a source regression or a passing validation.
- This confirms the current runner/log visibility blocker. No local Go toolchain execution is available in this session, so `gofmt`, focused tests, `go test ./...`, race, vet, and native Windows behavior remain unverified.
- The Read/Close final-pin cleanup regression is committed; stop expanding cleanup-only coverage until a runner can execute it.
- Next workstream: return to VBA compatibility. Prioritize completing the native Automation EXCEPINFO / puArgErr to structured Err mapping and the interpreter-facing WithEvents callback path, then resume Type Library metadata binding. Keep COM-specific code behind the host adapter and preserve the independent interpreter/runtime boundary.

---

## 2026-12-07 continuation — Read/Close final-pin Release failure

- Added `TestAutomationOwnedReferenceCellReadCloseRetriesFinalReleaseFailure`. It blocks Read inside the clone callback after the snapshot pin is acquired, closes the cell while pinned, then resumes cloning so final-pin cleanup hits an injected one-time source-owner Release failure.
- The regression asserts the Read reports the cleanup failure, the detached owner is immediately retried through the closed-cell path, the second Release succeeds, the cell remains closed with no current owner and no stranded pending owner, and a subsequent RetryCleanup is idempotent.
- Test helper was corrected in commit `c6987d800c3e1ae995c651ec04454f926307dd2f` so `failFirst` applies to the source object only, not to its independently cloned snapshot object.
- The prior test commit `38d1199be815936a556a0014349da4c1a3bfdc99` failed CI; missing `fmt` import was fixed in `08134126dfa3527ad91919203d797145cb2cebd9`. The Read/Close test was added in `ffcca6a6ccbee9156bf07ac5af0f9f3b26587851`. No workflow run was returned for either correction/new test commit, so validation remains pending.
- Next: obtain a fresh CI run and confirm both Go and Windows jobs; then move effort back toward VBA language/runtime compatibility instead of extending cleanup-only coverage indefinitely.

---

## 2026-12-07 continuation — Concurrent Read/Write Release failure

- Added `TestAutomationOwnedReferenceCellReadWriteRetainsFinalReleaseFailure`: Read pins the old owner and pauses during clone; Write publishes a replacement; the final snapshot pin then triggers a deliberately failing Release. The test checks the detached old owner remains in Cell.pending, the replacement/version remain intact, and RetryCleanup discharges the old owner.
- Adjusted the test helper so the injected source-owner Release failure is not copied into the independent cloned snapshot wrapper. This isolates the exact failure boundary under test.
- CI for test commit `38d1199be815936a556a0014349da4c1a3bfdc99` completed with failure for both Go and Windows Automation jobs. Job log retrieval returned BlobNotFound; inspection found the new test file used fmt.Errorf without importing fmt. Added the missing import in `08134126dfa3527ad91919203d797145cb2cebd9`.
- No workflow run was returned for the import-fix commit, so the correction is not yet verified. Do not claim tests pass. Re-run CI / inspect logs when available.
- Next: validate the import fix on CI, then add the corresponding Read/Close final-pin Release failure case and ensure Close-path retry semantics are explicit.

---

## 2026-12-07 continuation — Concurrent Cell Read handoff

- Added a clone-callback synchronization hook to reentrantOwnedReferenceObject so tests can pause the real Cell.Read path after beginSnapshot has pinned the owner and while CloneOwnedAutomationValue is executing.
- Added TestAutomationOwnedReferenceCellReadSnapshotSurvivesConcurrentWrite: Write replaces the current value while Read is paused; the old owner must remain alive until snapshot cloning finishes, the read returns the original version, and subsequent reads observe the replacement/version increment.
- Added TestAutomationOwnedReferenceCellReadSnapshotSurvivesConcurrentClose: Close detaches the owner while Read is paused; the pinned read still returns its independent snapshot, and the old owner is released only after the final pin completes.
- Test commits: 57a56cd329eff392fe7d1e151e7a1a49b62f4219 (clone synchronization hook), f6aa1398c354b890ab8687ad73a9a4317ecdd19d (Read/Write), 291905639a9e8dae897b1a533624917f79733bdd (Read/Close).
- GitHub Actions returned no workflow run for the latest test commit. Compilation, focused/full tests, race, vet, and Windows native Automation remain unverified.
- Next: cover the failure branch where final-pin cleanup fails after concurrent Write/Close, and ensure the detached owner is retained by the Cell for explicit retry; then run the suites on a Go-capable CI runner.

---

## 2026-12-07 continuation — Final snapshot Release retry

- Added `TestAutomationOwnedValueCloseWaitsForLastSnapshotAndRetriesRelease`.
- The test acquires two snapshot pins, closes the owner while both are active, verifies cleanup is deferred until the final pin finishes, injects a transient Release failure on that finalization path, and verifies the failed scope remains in `pendingCleanup` and succeeds through `RetryPendingCleanup`.
- This is deterministic and does not depend on goroutine scheduling or sleeps; it directly exercises the pin lifecycle boundaries used by `Read`/`Snapshot`.
- Test commit: `02f4e9788ff8213f72bf5bc7fdeade8b353379b3`.
- GitHub Actions returned no workflow run for this commit. Compilation, focused/full tests, race, vet, and Windows native Automation remain unverified.
- Next: add a real concurrent `Read` versus `Write`/`Close` test using channels to pause the clone/release boundary, then execute CI on a Go-capable runner.

---

## 2026-12-07 continuation — Reentrant Write and cross-Cell close callbacks

- Added `TestAutomationOwnedReferenceCellWriteCanReenterDuringRelease` covering a pending owner's Release callback writing a new value into the same Cell. The test asserts bounded completion, the callback's value remains published, version advances exactly once, and the pending cleanup queue is drained.
- Added `TestAutomationOwnedReferenceCellsCrossCloseReentryCompletes` covering A's Release callback closing B while B's Release callback closes A. The test asserts no deadlock, both cells become closed, no owners/scopes remain pending, and each callback runs once.
- The implementation under test is the prior `RetryCleanup` drain loop: it drains newly enqueued batches without holding `cell.mu` across external callbacks and preserves failed obligations for later retry.
- Regression commits: `6afa59e0396b6ff38b34097b0cb27106df2a83a7` (same-cell Write), `f2233f933b5ec61b441cf392cea8994aaacaf11e` (cross-Cell callback cycle).
- GitHub Actions returned no workflow run for the latest regression commit. Formatting, compilation, focused/full tests, race, vet, and Windows native Automation remain unverified.
- Next: inspect snapshot completion racing Close and add deterministic tests for active snapshot pin release failure; then run tests on a Go-capable CI runner.

---

## 2026-12-07 continuation — Drain cleanup queued by reentrant Cell.Close

- Follow-up audit found a lifecycle gap after switching cell cleanup to `TryLock`: a Release callback that re-entered `Cell.Close()` could detach the cell's current owner and enqueue it, while the nested retry returned immediately because the outer pass owned `cleanupMu`. Without another explicit retry, `Close()` could return before that newly queued owner was released.
- `AutomationOwnedReferenceCell.RetryCleanup` now drains newly queued owner/scope batches before releasing the cleanup lock. Failed obligations are retained for a later explicit retry rather than retried indefinitely in the same pass. Failed scope order is normalized per batch before merging.
- Added `TestAutomationOwnedReferenceCellCloseDrainsReentrantCloseWork` to assert that a callback-triggered `Close()` leaves the cell closed, detaches the current owner, and drains the reentrant queue in the active pass. The earlier same-cell `RetryCleanup` reentry regression remains.
- Commits: `a5b8f7ef` (drain reentrant batches), `e981c479` (preserve scope retry order), `2737fed5` (regression test).
- GitHub Actions returned no run for the regression commit. Formatting, compilation, focused/full tests, race, vet, and Windows native Automation remain unverified.
- Next: test reentrant `Write` and snapshot completion racing `Close`; review cross-owner callback cycles and cleanup ordering.

---

## 2026-12-07 continuation — Owned reference cell cleanup re-entry

- Fixed a cell-level self-deadlock: `AutomationOwnedReferenceCell.RetryCleanup` previously blocked on `cleanupMu` while running external Release callbacks. A callback re-entering `RetryCleanup` on the same cell could wait forever on the lock held by its own call stack.
- `RetryCleanup` now uses `TryLock`; an overlapping/reentrant request returns promptly. The active pass remains responsible for merging failed owners and reentrant registrations back into the pending queue, which a later explicit retry can drain.
- Added `TestAutomationOwnedReferenceCellRetryCleanupCanReenterSameCell`, with a Release callback re-entering the same cell and bounded completion assertions.
- Commits: runtime fix `b643b30befda88b5f750d755eb5cc869c102088c`; regression `64720656882bc484ac490851f05ac2604c3b0f6f`.
- GitHub Actions returned no run for the regression commit. `gofmt`, compilation, focused/full tests, race, vet, and Windows native Automation remain unverified.
- Next: audit all cell cleanup entry points for the same callback-under-lock pattern, then add cross-operation Write/Close/RetryCleanup interleaving tests.

---

## 2026-12-07 continuation — RetryCleanupStatus preserves reentrant work

- Added `TestAutomationOwnedReferenceRetryCleanupStatusReportsReentrantWork`.
- An active cleanup callback calls `closeOwners` reentrantly. The nested batch must be queued because the current pass owns `cleanupMu`; the first status result must be incomplete, and the next pass must discharge the queued owner exactly once.
- Test commit: `0556a242d6e06dfe5cdc5e6c02949fb8a99f7b97`.
- No Actions run has been obtained for the test commits; execution remains unverified.

---

## 2026-12-07 continuation — RetryCleanupStatus concurrent-pass contract

- Added `TestAutomationOwnedReferenceRetryCleanupStatusReportsConcurrentPass`.
- The test blocks an active native-resource cleanup callback, invokes `RetryCleanupStatus` concurrently, and verifies the second caller returns promptly with `complete=false` rather than waiting or claiming the queue is drained.
- After the active callback resumes, the owning pass must report `complete=true`, with no pending owner and the resource marked discharged.
- Test commit: `e570fd7d6654f7ca61b6205866492fd0ee3df6da`.
- Validation: no push-triggered workflow run was returned for this commit. Compilation, gofmt, focused/full tests, race, vet, and Windows native Automation remain unverified.
- Next: add a deterministic reentrant-enqueue case for `RetryCleanupStatus`, then execute the cleanup/transaction regression group on Linux and Windows.

---

## 2026-12-07 continuation — Commit post-publication cleanup re-enters terminal Stage

- Added `TestAutomationOwnedReferenceCommitRetainsReentrantRejectedStageCleanup` in `internal/runtime/automation_owned_reference_rejected_cleanup_test.go`.
- The test drives the Commit path rather than Rollback: a superseded cell owner's Release callback re-enters `Stage` after Commit has closed the transaction. The rejected candidate's cleanup and the old snapshot/cell-owner cleanup are expected to remain retryable.
- It asserts the committed cell remains published at version 1 despite the typed `AutomationOwnedReferenceCommitCleanupError`, checks the transaction has detached its private maps, and retries retained cleanup in reverse acquisition order.
- Test commit: `fe44d9601cd699698646f463c8da859d873af699` (fixture follow-up after initial test commit `0ea6697fc5d0d183457f55bae741b83b78aff527`).
- Validation: no workflow run was returned for the current head; no gofmt, compile, focused test, full test, race, vet, or Windows Automation pass is claimed.
- Next: execute this test on a real Go runner and correct any fixture/order assumptions exposed by execution; then cover Commit cleanup with concurrent RetryCleanup and reentrant Stage.

---

## 2026-12-07 continuation — Rollback terminal cleanup re-enters Stage

- Added `TestAutomationOwnedReferenceRollbackRetainsReentrantRejectedStageCleanup`.
- Rollback marks the transaction closed before releasing staged owners. The staged owner's Release callback re-enters `Stage`; the new candidate is rejected and its cleanup fails, while the original staged owner also fails cleanup.
- Verified both obligations remain pending and retry in reverse acquisition order (new rejected candidate, then original staged owner). No production fix was required.
- Commit: `33ab8f5dbb0f6d57b7a4a56d9478faa5e8c0d63c`.
- Next: add equivalent coverage for Commit's post-publication cleanup path, including whether cleanup failure from the previous cell owner and reentrant rejected Stage remain recoverable after the new value has been published.
- Test execution is unverified until CI obtains a runner.

---

## 2026-12-07 continuation — concurrent RetryCleanup and reentrant pending work

- Added `TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss`.
- The first retry detaches A/B, and B's callback re-enters `Stage` to queue N before blocking. A concurrent second retry completes N without blocking on the first callback. The first retry then resumes, A fails and is re-queued; a final retry completes A.
- Assertions verify queue state at each barrier, B/N/A/A callback order, nonblocking concurrent retry, and no lost or duplicated cleanup.
- Commits: test `bbbdf15111b8f4cad5332307c8bde26a174d6816`; sync import `ee08584c1d8fb2db5df7a7d158d667c855db2913`.
- Next: inspect `closeOwners` and terminal Commit/Rollback cleanup for the analogous interleaving, especially whether terminal state and a concurrent reentrant Stage can cause an obligation to be retained after the final cleanup sweep.
- CI/test execution remains unverified unless a runner starts and reports actual test steps.

---

## 2026-12-07 continuation — reentrant pending additions during RetryCleanup

- Added `TestAutomationOwnedReferenceRetryCleanupPreservesReentrantPendingOwner`.
- The first cleanup pass starts with owners A/B. B's Release callback re-enters `tx.Stage` and queues a newly rejected owner N; A independently fails with a transient error.
- The test asserts both obligations survive, and the next reverse-release pass is N then A. Thus the detached batch's failed owners are merged ahead of reentrant additions, preserving the newer owner's later-acquired/LIFO cleanup position.
- Commits: initial test `2c53f914905852c700cfbcc92712ec2c5c4a7d9f`; callback isolation correction `f44ffd71ddf174a0c47c7fba3cbba7d72a3162cf`; expanded ordering assertions `32d0ea7ab995d4fab09ecbb6caa63c998556facf`.
- Next: examine concurrent RetryCleanup calls when new pending work arrives during an in-flight callback; ensure a second retry cannot race with the first pass's queue merge or reorder ownership.
- CI result for this batch is pending/unverified; do not claim tests passed.

---

- Follow-up: applied the same failed-slice reversal directly to the separate `RetryCleanup` method; the earlier patch had updated `closeOwners` only. Commit: `450258583795429f347ab7a3b5a3262fb04c0c9f`. Both paths now preserve retry order.
## 2026-12-07 continuation — multi-owner cleanup failure ordering

- Added `TestAutomationOwnedReferenceRetryCleanupContinuesAndPreservesFailureOrder` with four owners (A/B/C/D), where C panics and B returns an ordinary error on the first pass while A/D succeed.
- Verified the first pass attempts all owners in reverse acquisition order (D/C/B/A), preserves both error causes, and does not retry successful owners.
- The test exposed a real ordering defect: failed owners were accumulated in reverse traversal order and then traversed in reverse again on retry. `RetryCleanup` now reverses the failed slice before merging it back, so the next pass retries C/B in the same reverse-release order.
- Commits: test `3d9275a4bdad6c1944402d0bf6c9d8d89a1afebe`; fix `120e9ae6129b2ea2aec50e67cb5004824a5b6a81`; test import correction `177206c7dce62b63b66ad8f9bfa5cc6153f562f5`.
- CI has not run Go tests successfully; observed failures occur before runner allocation. Do not interpret workflow failure as a test failure or pass.
- Next: test reentrant additions to the pending queue during a multi-owner retry, and confirm the merge preserves both existing failed owners and newly queued cleanup obligations without reordering either group.

---

## 2026-12-07 continuation — transaction cleanup panic recovery

- Added `TestAutomationOwnedReferenceTransactionRetryCleanupRetainsPanickingOwner`: the first cleanup callback panics, the resource layer classifies it, the transaction retains the exact owner in pending, and a later retry succeeds.
- Assertions verify `errors.Is(err, ErrAutomationResourceCleanupPanicked)`, preservation of the original panic cause, no premature resource completion, and exactly two cleanup attempts.
- The resource layer already recovers cleanup callback panics in `runAutomationResourceCleanup`; this is transaction-level coverage, not a new panic-recovery wrapper.
- Commits: `4dfd18609794af2e9b4ebc0b7472ea5220234f29`; import fix `24a39eeddacdfc78846a29a8709a600380931546`.
- No CI run for the corrected test commit has been observed. Previous runs failed before runner allocation (`runner_id=0`, `steps=[]`); no test pass is claimed.
- Next: broaden transaction cleanup fault injection across multiple owners (panic + ordinary error in one pass), verify every callback is attempted, and verify retry ordering preserves the failed obligations while successful owners are not released twice.

---

## 2026-12-07 continuation — transaction RetryCleanup reentrancy/concurrency

- Added transaction-level tests for Release callback re-entry into `tx.RetryCleanup()` and for a second concurrent retry arriving while the first retry's Release callback is blocked.
- Assertions cover no deadlock, no duplicate Release call for the in-flight owner, and no pending-owner loss after successful cleanup.
- Commits: `5debb73c08080743ec98fd8b505a6a2c2cb3e8db`; callback-gate correction `59e5d91cce0b0fb8258540ccd9bfe6b1460a2152`.
- CI run `47757721613` for the initial test commit had Linux and Windows jobs fail before runner allocation (`runner_id=0`, `steps=[]`). The corrected commit has no observed run yet; no test pass is claimed.
- Next: inspect panic behavior from COM Release callbacks and ensure a panic cannot permanently lose a detached transaction pending owner. Preserve the rule that external callbacks execute outside `tx.mu`.

---

## 2026-12-07 continuation — transaction RetryCleanup reentrancy and concurrency

- Added `TestAutomationOwnedReferenceRetryCleanupReleaseCanReenterTransaction`: a retained staged owner retries Release, whose callback re-enters transaction RetryCleanup; the nested retry must not deadlock or duplicate the in-flight release.
- Added `TestAutomationOwnedReferenceConcurrentRetryCleanupDoesNotDoubleRelease`: pause a Release callback after the pending owner is detached, invoke a second RetryCleanup concurrently, and verify the second call returns without waiting for external Release or invoking it again.
- Both tests use a declared ByRef type to force candidate cleanup retention, then verify pending obligations are drained and transaction/cell teardown succeeds.
- Test commit: `5debb73c08080743ec98fd8b505a6a2c2cb3e8db`.
- No test or CI result is claimed yet. The key behavior under test is that transaction RetryCleanup detaches its pending slice under tx.mu, releases outside the lock, and merges failed obligations back without overwriting reentrant additions.
- Next: check Actions runner allocation for this commit; if runner execution remains unavailable, keep the code unverified and continue review of panic/error paths in cleanup callbacks rather than adding a mutex that would deadlock reentrant Release.

---

## 2026-12-07 continuation — Commit/Rollback single-winner semantics

- Added `TestAutomationOwnedReferenceCommitAndRollbackHaveSingleWinner`: concurrently invoke Commit and Rollback after staging a replacement, assert exactly one succeeds, and verify cell value/version match the winner.
- The test drains transaction cleanup and closes the cell after checking committed-vs-rolled-back state.
- Commits: `1f9d1af7aa60cb3d1a3cb07f8f5d8aa674596bc4` (test), `de86da6f68e9a107a1fe92943243ff286666872f` (correct test imports).
- CI run `47757506677` for `de86da6f`: Linux and Windows both failed before runner assignment (`runner_id=0`, `steps=[]`). No Go command ran; no pass is claimed.
- Next: inspect and test concurrent `RetryCleanup` semantics. Avoid adding a non-reentrant mutex around Release callbacks; explicitly define what a reentrant retry should do before changing synchronization.

---

## 2026-12-07 continuation — transaction Stage terminal races

- Added `TestAutomationOwnedReferenceStageBatchConcurrentCommitRejectsLateBatch`: Commit completes while a StageBatch candidate Clone callback is blocked; when Clone resumes, StageBatch must reject the candidate and must not resurrect staged state.
- Added `TestAutomationOwnedReferenceStageConcurrentTerminalRejectsLateCandidate`: table-driven coverage for Stage racing with both Commit and Rollback.
- Existing `TestAutomationOwnedReferenceStageBatchConcurrentRollbackRejectsLateBatch` covers the matching batch/Rollback path.
- Tests assert no deadlock behind external Clone callbacks, no published staged entries, no leaked pending owners after successful candidate cleanup, and unchanged cell values/versions.
- Commits: `52435c5a2dbb7f6c547be61240e02d2360c8b0f9` and `2f8a873fa39a2b3016ddb88ddb01b7977489e2f6`.
- CI run `47757291033` (head `2f8a873f`) and run `47757245108` (head `52435c5a`) both failed before runner assignment on Linux and Windows (`runner_id=0`, `steps=[]`). No Go command ran; no test pass is claimed.
- Next: inspect terminal-operation interleavings (Commit vs Rollback), then harden transaction pending-cleanup retry serialization without holding locks across reentrant Release callbacks.

---

## 2026-12-07 continuation — StageBatch concurrent Rollback

- Added `TestAutomationOwnedReferenceStageBatchConcurrentRollbackRejectsLateBatch`: pause candidate Clone, Rollback the transaction while cloning is outside tx.mu, then resume cloning and verify the late batch is rejected and its candidate is cleaned without publishing staged entries.
- The test checks no pending cleanup remains after successful candidate cleanup and the original Cell value/version are unchanged.
- Test commit: `d949ced32b176dd0edccf170776d551650057672`.
- No CI run for this head has been observed yet; do not claim gofmt, compile, tests, race, or vet passed.
- Next: add the matching Commit race and test concurrent terminal calls against Stage/StageBatch; keep external Clone/Release callbacks outside transaction locks.

---

## 2026-12-07 continuation — StageBatch replacement cleanup failure

- Added `TestAutomationOwnedReferenceStageBatchReplacementCleanupFailureKeepsNewBatch`: a superseded staged COM object's Release fails after replacement; the typed cleanup error is returned while both replacement entries remain visible; retry releases the old owner; Commit publishes the replacement batch.
- Test commit: `8d73af038596cf2c8093e8a4f06b61243bdf380c`.
- CI run `47756914534`: Linux and Windows jobs both failed before runner assignment (`runner_id=0`, `steps=[]`). No Go command ran; do not report formatting, compilation, or tests as passed.
- Next: continue transaction lifecycle/ownership tests and track CI runner allocation separately from code correctness.

---

## 2026-12-07 continuation — StageBatch terminal-state consistency

- CI follow-up: run `47756625202` created Linux and Windows jobs, but both ended before runner assignment (`runner_id=0`, `steps=[]`). No Go command ran; implementation and regression are not verified. Status note commit: `a943951a`.

- Source review found that `StageBatch` returned nil for an empty map before checking `tx.closed`. Thus an empty batch was accepted after both Commit and Rollback, unlike all non-empty operations on a terminal transaction.
- Moved the empty-batch fast path behind a transaction-state check. Empty maps remain no-op successes only while the transaction is active; closed transactions return the normal terminal-state error without cloning or allocating resources.
- Added table-driven regression coverage for nil and explicit empty maps after both Rollback and Commit; verifies the underlying cell value remains unchanged and closes cleanly.
- Commits: implementation `f1908511`; tests `7a78ed14`; status `0345c30c`.
- CI execution is not yet established for these commits. Do not claim gofmt, compilation, tests, race, or vet passed until a runner executes the Go steps.
- Next: continue auditing transaction terminal operations and cleanup reentrancy; prioritize observable state-machine inconsistencies and end-to-end ownership regressions over adding duplicate happy-path tests.

---

## CI follow-up — latest For Each changes

- Latest run `47741064727` failed both Linux and Windows jobs before steps/logs (`steps: null`, `logs_url: null`). No compilation or tests executed. For Each `Nothing` assignment and enumerator recovery remain unverified pending a functioning runner.

---

## Latest For Each object assignment regression

- Added `TestForEachArrayCanYieldNothingThenObject` to exercise the real interpreter path over an array containing `Nothing` and an object, checking two loop iterations and preservation of the final object reference.
- Test commit `20efb304`; devlog `58de6f28`; runtime fix `bfac4f03`.
- Run CI for the latest head; previous jobs failed before any step/log was created. Do not claim tests passed until a runner executes them.

---

## Next handoff — For Each Nothing assignment

- `assignForEachValue` now selects `SetAssignment` for both `runtime.ObjectKind` and `runtime.NothingKind`; scalar values continue to use `LetAssignment`.
- Added direct tests in `internal/interpreter/foreach_assignment_test.go` for both object and Nothing assignment.
- Commits: runtime `bfac4f03`; tests `23554b09`; devlog `30ddf051`.
- No local Go test result is claimed. Check latest Actions run and ensure jobs actually start before treating this slice as validated.

---

## Latest CI observation — For Each recovery

- Run `47740476046` has both Go 1.23 jobs failed with no steps or logs. No source compilation or test execution was observed.

---

## Next handoff — For Each assignment and recovery

- `executeForEachWithGoSubCursor` now preserves the active enumerator for `Next()` recovery and retains a yielded item if control-variable assignment fails.
- `assignForEachValue` was added after source review found the call lacked an implementation: object elements use `ast.SetAssignment`; scalar/Variant elements use `ast.LetAssignment`.
- New transient enumerator Resume/Resume Next tests are in `internal/interpreter/foreach_resume_next_error_test.go`. The handler assertion was corrected to check only `ctx.resumeState.handlerActive`.
- Commits: `4bc3f3a8`, `e700e9ba`, `2a438c9b`, `f15853c9`; devlog `697b0be6`.
- Validation remains blocked: run `47740258501` has both jobs failed with `steps: null` and `logs_url: null`. Do not report tests or compilation as passed.
- Next: review and test object-valued For Each control variables, assignment-error Resume/Resume Next, and nested enumerator continuation ordering; obtain executable Linux/Windows CI results.

---

## CI follow-up — For Each recovery validation blocked

- Actions run `47739698260` failed both Linux and Windows jobs before step details/logs were available (`steps: null`, `logs_url: null`). Retried failed jobs as attempt 2; same pre-step failure.
- No compilation or test result exists. Do not claim gofmt/tests/race/vet/Windows Automation passed; retry once Actions jobs can start.

---

## 2026-12-07 continuation — For Each Next-error recovery

- Runtime fix: `executeForEachWithGoSubCursor` now installs a loop continuation on `Enumerator.Next()` failure, preserving the same enumerator instance across Resume. Failed loop-variable assignment retains the yielded element; Resume retries assignment and Resume Next skips that element before continuing enumeration.
- Added transient enumerator error regressions for `Resume` and `Resume Next` in `internal/interpreter/foreach_resume_next_error_test.go`.
- Commits: runtime `4bc3f3a8a835569a46c314ad4924107d2adb9bfa`; tests `e700e9ba770998d18b976cb042b29c81b94fd234`; devlog `0835a97ad4e6689876e6cdc560e46fc3854ebdf4`.
- No local gofmt/test/race/vet was run. No push workflow run or combined status was returned for the test commit.
- Next: test assignment-failure recovery and get real Linux/Windows CI results.

---

## CI follow-up — Actions runner startup failure

- Run `47739068504` failed on Linux and Windows before any job step ran (empty step lists; no runner assigned; no job logs). Retried failed jobs as attempt 2; same result.
- Do not interpret this as a code/test failure or a pass. New loop-control tests remain unverified until jobs actually start and report results.

---

## 2026-12-07 continuation — mixed three-level loop control

- Added tests in `internal/interpreter/nested_loop_control_test.go` for `Exit Do` crossing an inner `For` while preserving an outer `For`, and nearest `Exit For` in three-level `For -> Do While -> For` nesting.
- Commits: `812eef29a40bd40dbe5705affccf1260f2e9443b`, `42c8788811e480e4af4c89de9ca823806b92206e`; devlog `e91562ed8d0ca90e8d914ccae4b49b93c0877cac`.
- Tests are not yet verified: no local Go toolchain run and no confirmed Actions result.
- Next: obtain actual runner output and address implementation defects if the regressions expose any.

---

## 2026-12-07 continuation — nested Exit For runtime regression coverage

- Added `internal/interpreter/nested_loop_control_test.go` proving `Exit For` exits only the innermost active loop in nested `For` / `For` and `For Each` / `For` combinations. Tests assert the inner body runs once per outer iteration, the outer tail runs every time, and code after the outer loop executes.
- Commits: tests `ba60d9c134a19330c3b1940cd1d1ee046fb9397d`, `d12c57c65cba79ce7f03041be6f64f9942c580a6`, `740e81b8dca4ad36d9c0a8692a96e63630a45efb`; devlog `334f332754b30e12199d1b2a172175fcd2454c21`; status `80421276dbcf5df29f14f786f7cd202bb296dcc7`; plan `f4a40f2ceb18e4bb2da198051b12056832cc0248`.
- No runtime code changed. CI workflow is active, but no workflow run was returned for these commits. Formatting, tests, race, vet, and Windows Automation are not verified.
- Next: extend nearest-loop targeting to three levels and `Exit Do` crossing an inner `For`, then obtain real runner results.

---

## 2026-12-07 continuation — Next recovery separators and mixed nesting

- Added source-level regression coverage for malformed multi-counter `Next` clauses followed by a colon-separated statement or trailing comment.
- Added mixed `For Each` / `For` nesting coverage for `Next index,,item`, with an exact-one-valid-`PAR123` assertion.
- Commits: tests `2cb18f33aaaca7ed7e07151ad1ee8154b5d969a6`, `819e205e8699f3481958394edeff3ab0f9d54efb`; devlog `143414cdafbdfb9ee2129d2e3682cf0d0ee9045f`; status `a38953f5df71c071d352c4fca701a3cd5478feaf`; plan `a314424effe57e2566771f4c3b8867389185d2de`.
- Validation is still pending: no local Go test execution, and no push workflow run was returned. Do not claim gofmt, compilation, tests, race, vet, or Windows Automation passed.
- Next: get the focused parser suite executed on a Go runner, then probe malformed counter lists at EOF and with three-or-more nested loops.

---

## 2026-12-07 continuation — malformed multi-counter Next recovery

- Latest parser work hardens malformed Next counter-list recovery. `Next inner,,outer` now diagnoses the missing middle slot and preserves `outer`; `Next ,outer` diagnoses the missing innermost slot and preserves the enclosing counter.
- Added source-level regressions asserting nested loop structure, following-statement recovery, and exactly one valid `PAR123` diagnostic.
- Commits: parser `b204725c5a556d26f745dee657daa6267f06c160`; leading omitted counter `f9bed714c3946cc6804db80a15125c5a8184ecfe`; tests `5ace1d8a70d2833762b7590ebe2019e56b4f611d`; devlog `9d93a8ebb38db2eda1ce7a783ee8685ade2e8088`; status `47b0e93fe2094cd2650ef634fe07b7eeae56d8a4`; plan `53aa6ed3d33b1f93ecbc2c7ca5d2a6e72904f8b7`.
- Verification is not established: no local Go commands ran, and no push workflow run was returned for the final test commit. Do not report formatting, compilation, tests, race, vet, or Windows Automation as passed.
- Next: test malformed Next recovery with comments and colon separators, then mixed For / For Each nesting; obtain actual Linux and Windows runner execution before considering this parser slice complete.

---



## 2026-12-07 continuation — Host transaction Begin panic ownership

- Clarified the public `HostArgumentTransactionCoordinator.Begin` contract: when Begin returns a non-nil partial transaction with an error, GoVBA closes that handle once and does not Rollback; when Begin panics, no handle can be transferred, so the adapter itself must clean up every resource acquired before panicking. GoVBA converts the panic into an invocation error.
- Added `TestBeginHostArgumentTransactionPanicRequiresAdapterOwnedCleanup`. The regression simulates resource allocation followed by a Begin panic and asserts that the runtime does not invent a transaction handle or call Rollback/Close on an inaccessible handle.
- Commits: test `ead58297f7221b7498a69b3d0b2912e8935900af`; public contract `c14b29f80169abd098269610f689612f6af0bc01`; internal runtime contract `f2eea0108f1b1cf1f76c40020193d83428fdc6c3`.
- Validation remains pending an assigned CI runner; no local Go test result is claimed.


CI follow-up: Actions run `47687530664` for main head `8e4f0c9d` completed with both Linux Go 1.23 tests and Windows native Automation jobs unassigned (`runner_id=0`, empty steps). No test command ran; this is an infrastructure allocation failure, not a code test result.
## 2026-12-07 continuation — block Context.Close during Host ByRef callbacks

- `EvaluationContext.Close` now treats `hostArgumentInvocationActive` as an active execution boundary, returning `ErrResetDuringExecution` instead of tearing down the context from inside a Host adapter callback.
- This closes a lifecycle hole specific to Host lease release callbacks: without the guard, an adapter could close the context before a failing release callback's retry handle was transferred to the context, leaving a cleanup obligation attached to an already-closed context.
- Added `TestEvaluationContextCloseRejectsCallFromHostLeaseReleaseCallback`, which attempts Close from the release callback, verifies the context remains open and the lease is released, then closes the context successfully after the Host invocation returns.
- Commits: Close execution guard `1f3d219885ef69a3f2cbd29967bdadf069bb1ad7`; regression test `b01f5bca7069e06fa35eb19c5c06f9c824f8d473`.
- No local test execution is claimed; verify CI runner assignment and executed steps.

---
### CI check for this continuation

- Actions run `47687066751` for main head `512c71eb` completed with both Go 1.23 Linux test and Windows native Automation jobs unassigned (`runner_id=0`, `steps=[]`). No test process ran; this is not a code test failure and does not verify the changes.
## 2026-12-07 continuation — multi-lease LIFO retry and Close reentrancy guard

- Added a regression test proving two failed Host lease releases are retried in strict reverse-acquisition order, and that both obligations remain held after the first failed pass until the retry succeeds.
- Added `EvaluationContext.closeActive` and `ErrEvaluationContextCloseReentrant`. A cleanup callback that recursively calls `Close` now receives a deterministic error instead of recursively traversing and mutating the same teardown registries. The guard is cleared with `defer`, so a later sequential Close remains available after an unsuccessful teardown.
- Added `TestEvaluationContextCloseRejectsReentrantCloseFromHostLeaseCleanup` to verify nested Close rejection, one-time cleanup callback execution, and idempotent later Close.
- Commits: Close guard state/sentinel `852b5536`; Close reentrancy implementation `42c50fa0`; LIFO retry regression `49072323`; Close reentrancy regression `f63a1569`.
- These are targeted tests added to the repository; no local test execution is claimed. Check CI runner assignment before reporting verification.

---
### CI follow-up

- Actions run `47686630287` for the current `main` head `312bbca4` completed without assigning either Linux or Windows runner (`runner_id=0`, `steps=[]`). This is infrastructure-level failure evidence only; no compilation or test result was produced.
- Local Go 1.23.2 is available, but no checkout of the private repository exists in the execution container. Do not report gofmt, unit tests, race, or vet as passed.
## 2026-12-07 continuation — acquisition-panic cleanup ownership handoff

- `HostArgumentLeaseAcquirePanicError` now carries the exact retryable cleanup closure in addition to the original panic payload and the first cleanup error.
- The Host invocation boundary catches only this structured acquisition panic long enough to transfer its cleanup closure to `EvaluationContext.pendingHostLeaseCleanup`, then re-panics the same structured value. Existing panic semantics and errors.Is/errors.As inspection are preserved.
- Added `TestHostProcedureTransfersFailedLeaseCleanupWhenLaterAcquirePanics`: first lease acquisition succeeds; a later provider panics; the first release attempt fails transiently; the context retains the exact cleanup closure and `Close` retries it successfully.
- Clarified the public `HostArgumentLease` contract: an adapter that panics during acquisition must ensure the currently attempted acquisition did not leave an unreported held lease, because the runtime can only clean up leases for which an acquisition returned a release function.
- Commits: panic retry handle `d8d74e2a`; invocation handoff `0e2a7c07`; integration regression test `b849ce2b`; public contract `ebfddd4d`.
- No local gofmt/test/race/vet result is available in this session. CI must be checked for actual runner assignment and executed steps.

---
### Follow-up verification note

- Corrected the placement of the Context.Close error accumulator before the newly added lease retry loop; cleanup registry is also cleared on successful final teardown. Documentation comment placement was corrected in the same follow-up.
- Follow-up commit: 5095880d361c5ca9b029c781766fbf0255bad974.
- Actions run 47686221960 for the current main head again reports both Linux and Windows jobs as failure with runner_id=0 and empty steps; this is runner-allocation failure evidence, not a Go compilation/test result.
- The container has Go 1.23.2 installed, but the repository is private and outbound DNS/network access is unavailable, so a local checkout could not be obtained for gofmt or tests.
## 2026-12-07 continuation — retryable Host ByRef lease release

- 修复 legacy Host ByRef lease 的释放失败路径：此前 acquireHostArgumentLeases 返回的 release closure 采用一次性 released 标记；即使某个 unlock/lease release 返回瞬时错误，也无法再次调用同一 closure 重试。
- release closure 现在只保留失败项，成功项立即从待释放集合移除；每轮仍按获取顺序的逆序释放，后续重试只触及尚未成功释放的 lease。
- Host 调用结束时若释放失败，EvaluationContext 接管 closure；Close 首先重试这些外部锁/lease，再执行 Class_Terminate 和其他对象资源清理。若仍失败，保留到下一次 Close。
- 部分获取后返回 error 的 lease 也纳入同一 LIFO 清理与重试链；Host procedure 在 acquisition error 路径接管剩余 closure。
- 明确公共 HostArgumentLease 契约：release 返回非 nil error 必须保证 lease 仍处于 held 状态且同一 release 函数可安全重试；结果不确定的释放操作不能通过此 capability 暴露。
- 新增 TestHostProcedureRetainsFailedLeaseReleaseUntilContextCloseRetry：验证写回已提交、首次 release 失败、Context.Close 重试成功、第二次 Close 不重复释放。
- 提交：lease retry e59c99ec；partial acquisition handoff bb30ef47；context registry 67af2243；invocation handoff e066914a；context teardown retry 9cd2d5cd；integration test 2a9198e6；public contract 5b42ce84。
- 尚未执行本地 gofmt / go test / go test -race / go vet。历史 Actions Job 未分配 Runner（runner_id=0、空 steps），本轮也必须以实际 Job steps/logs 为验证依据。
- 下一步：补齐 Acquire panic 时失败 lease closure 的交接；随后验证部分获取错误、panic unwind、Context.Close 多次重试和多 lease LIFO 顺序。

---
## 2026-12-07 continuation — failed owned ByRef snapshot Release remains retryable

- 修复 `AutomationValue.Validate` 与 `AutomationValueToVariant` 对 owned VT_BYREF Read 快照的清理路径：此前虽然将 Release 错误并入主错误，但快照 Release 失败后，独立快照所有权没有交还给引用 Cell，后续 teardown 无法重试。
- `AutomationOwnedReferenceCell.closeSnapshot` 现在将 Read 快照接管为 `AutomationOwnedValue`；Close 失败时登记到 Cell.pending，由 `RetryCleanup` / `Close` 重试。
- 普通 AutomationReference 仍使用原有 `CloseOwnedAutomationValue` 路径，不改变借用引用语义。
- 新增 `TestAutomationValueToVariantRetainsFailedOwnedByRefArraySnapshotCleanup`：嵌套 SAFEARRAY 转换遇到 Decimal 溢出，同时注入快照对象 Release 一次性失败；验证失败 obligation 保留、Retry 成功后不重复释放，源 Cell 对象只在 Cell.Close 时释放。
- 代码提交：Cell 所有权接管 `f7e3a9a8848ea83b4863cf04114723f862a36f52`；转换路径 `9cdae3d47cfc3454d334663ffa667566e15e1b15`；回归测试 `3dd52fdfd231f01a4725bf1097a3b354f1766fde`。
- 尚未执行本地 gofmt / go test / race / vet；需要可用 Go Runner 验证，不能把提交或 workflow 创建视为测试通过。

---

## 2026-12-07 continuation — owned VT_BYREF SAFEARRAY 转换失败回滚

- 新增 TestAutomationValueToVariantReleasesOwnedByRefArraySnapshotOnNestedConversionFailure：构造由 owned reference cell 管理的 SAFEARRAY，首元素为拥有独立 COM wrapper 的对象，后续 Decimal 元素超出 VBA Decimal 范围，触发递归转换失败。
- 验证最外层 ByRef 转换会释放整个独立快照：已转换对象 wrapper 恰好 Close 一次，cell 中的源 wrapper 不会被误释放；cell 最终 Close 时源 wrapper 恰好 Close 一次。
- 本测试覆盖此前修复的失败路径：递归转换失败后，ByRef 分支释放完整快照，而不是仅清理已转换的局部 Variant。
- 测试提交：48236b6359c0ac64c395e09d238d6344ca17a2de。
- 尚未执行 gofmt / go test / race / vet；CI 需要确认 Runner 是否实际启动。

---

## 2026-12-07 continuation — VT_BYREF owned snapshot 清理错误传播

- 修复 `AutomationValue.Validate`：当 VT_BYREF 引用实现 owned snapshot 契约时，Read 返回的独立快照必须释放；原实现 defer 调用 CloseOwnedAutomationValue 却丢弃 Release 错误。现在校验错误与快照释放错误通过 `errors.Join` 一并返回，VARTYPE 不匹配分支同样执行清理。
- 修复 `AutomationValueToVariant`：owned ByRef Read 产生的快照在 base VARTYPE 检查、递归 Validate 或转换失败时均释放；转换成功则将快照中的对象引用所有权交给返回 Variant，由调用方使用 `CloseAutomationVariantObjects` 释放。
- 新增 `TestAutomationValueValidatePropagatesOwnedByRefSnapshotReleaseFailure`，验证 ByRef 校验不吞掉快照 Release 错误。
- 新增 `TestAutomationValueToVariantClosesOwnedByRefSnapshotOnTypeMismatch`，验证类型不匹配时独立快照释放一次。
- 代码提交：Validate `8a25a1df`；Validate 测试 `121d87bb`；转换清理 `82d8de08`；转换测试 `1c82ab58`。
- 尚未运行 gofmt / go test / race / vet；需要后续在 Go 环境中验证新增代码。

---
## 2026-12-07 continuation — 多个并发 Snapshot 的延迟释放验证

- 新增 `TestAutomationOwnedValueCloseWaitsForAllConcurrentSnapshots`：两个 Clone/AddRef 回调同时阻塞时调用 owner.Close，验证源 COM 引用在两个快照均完成前不释放；最后一个 Snapshot 完成后源对象恰好释放一次，并分别关闭两个独立快照。
- 对 Actions run `47683919985` 进一步读取原始 Jobs API：两个 job 的 `steps` 均为空、`runner_id=0`、`runner_name` 为空，创建后约 2–3 秒即失败；这不是已观察到的 Go 测试失败，说明 GitHub 没有分配 Runner，故不能据此判断代码是否编译或测试失败。该 run 的 artifacts 列表也为空。
- 本轮测试提交：`c7eba266`。该提交目前未查到对应 push workflow run；尚未执行本地 gofmt / go test / race / vet。
- 下一步：先处理可验证性问题（获取可用 Runner 或本地 Go 环境），再对当前所有变更运行 gofmt、全量测试、race 和 vet；随后继续审查 Owner/Scope 并发清理状态机。

---
## 2026-12-07 continuation — OwnedValue Replace / Take 原子资源转移

- 发现 `AutomationOwnedValue.Replace` / `Take` 逐个调用 `AutomationResource.Disown`：若中途某个 resource 正在 closing，前面已成功 Disown 的资源无法回滚，旧 owner 仍持有原 cleanup scope 却已经丢失部分清理责任。
- 新增 `disownAutomationResources`：按固定切片顺序取得全部 resource mutex，先完整检查不存在 in-flight close，再一次性标记未完成资源为 transferred；若检查失败，全部锁释放且不改变任何资源状态。已成功关闭的资源允许跳过。
- Replace 原子转移失败时，锁外关闭新 replacement scope；若清理失败，将其保留在 owner.pendingCleanup，避免失败分支泄漏 replacement 引用。
- 新增 `TestAutomationOwnedValueReplaceAndTakeDoNotPartiallyDisown`：人为构造第二个旧资源处于 closing，验证 Replace/Take 均失败但第一个资源仍由旧 owner 持有；拒绝的 replacement 立即释放；恢复后旧 owner.Close 完整释放两项旧资源。
- 提交：runtime `00f92831`；测试 `87bc5263`。
- Actions run `47683919985` 的 Go 1.23 和 Windows native Automation jobs 均 failure，Jobs API 仍无 steps/logs；不能确认是否真正分配 Runner。未执行本地 gofmt / go test / race / vet。
- 下一步：继续审查 Owner Snapshot 与 Close/Replace/Take 的状态机，重点处理多个 active snapshots 下 Close 延迟清理与并发失败 retry；取得真实执行环境后先验证全部未执行测试。

---
## 2026-12-07 continuation — Scope late Own / Disown 竞争覆盖

- 审查 `AutomationResourceScope.Own` 在 Close 已开始后的 late registration：失败清理必须留在 scope，且若在正在执行的 Close 回调期间登记，外层 Close 收尾不得覆盖该 obligation。
- 新增 `TestAutomationResourceScopeRetainsLateOwnFailureDuringClose`：阻塞 scope 原有 cleanup，期间注册 late resource 并注入一次性失败，验证外层 Close 收尾后仍保留 late obligation，第二次 Close 成功重试。
- 新增 `TestAutomationResourceDisownAndCloseRaceHasSingleOwner`：128 轮并发 Disown/Close，验证只有一种所有权结果——Disown 成功则 cleanup 不执行；Close 获得所有权则 cleanup 恰好执行一次。
- 测试提交：`fa55fe0a`。未运行 gofmt / go test / race / vet；测试代码尚未执行验证。
- 下一步：检查 AutomationOwnedValue Replace/Take 与资源 scope Disown 的部分转移失败路径，尤其多个资源中途 Disown 失败时是否会留下半转移状态。

---
## 2026-12-07 continuation — ByRef descriptor Clone/AddRef 锁隔离

- `AutomationOwnedByRefValue` 不再持有 `cell.mu` 调用 `owner.Snapshot`；改为锁内登记 Snapshot pin、捕获 owner/version，锁外执行 Clone/AddRef 和快照释放。
- 克隆及临时快照释放完成后重新取得 cell.mu，核对 cell 仍然引用同一 owner 且 version 未变化，才登记 declared VARTYPE。并发 Write/Close 导致版本变化时拒绝创建描述符，不污染新值的类型声明。
- 新增 `TestAutomationOwnedByRefValueCloneCanReenterCellClose`：Clone callback 关闭源 Cell，构造过程必须返回错误而不死锁，源引用只释放一次。
- 新增 `TestAutomationOwnedByRefValueRejectsCellChangedDuringClone`：Clone 阻塞期间并发 Write，描述符创建必须因版本变化失败，且不得写入 declared type。
- 本轮提交：runtime `0776dbc5`；测试 `f8cf68be`。
- 当前 `automation_owned_reference.go` 已无直接 `.Snapshot()` 调用；Cell.Read、Transaction.Read、BeginTransaction 和 ByRef descriptor validation 均通过 pin API 在锁外执行 Clone/AddRef。
- Actions run `47683605217` 的 Go 1.23 与 Windows native Automation jobs 均失败；Jobs API 无 steps/logs，不能确认是否实际启动 Runner 或执行测试。尚未运行本地 gofmt / go test / race / vet。
- 下一步：审计 `AutomationOwnedValue` 的所有外部 Clone/Release 入口和 `AutomationResourceScope.Own/Disown` 与 Close 的交错；优先获取可运行验证环境，避免继续叠加未经编译的改动。

---
## 2026-12-07 continuation — Cell / Transaction Snapshot callback 锁隔离

- 抽出 `AutomationOwnedValue.beginSnapshot` / `snapshotPinned`：调用方可在保护 owner 生命周期的锁区内登记快照 pin，随后在锁外执行 Clone/AddRef callback。
- `AutomationOwnedReferenceCell.Read` 现在只在 cell 锁内登记 pin 和读取版本，释放 cell.mu 后才克隆。
- `AutomationOwnedReferenceTransaction.Read` 只在 tx.mu 内确定快照/暂存 owner 并登记 pin，释放 tx.mu 后才克隆。
- `BeginAutomationOwnedReferenceTransaction` 先在 commitMu + 排序后的 cell locks 下捕获一致版本并 pin 所有源 owner；释放全部锁后才逐个 Clone/AddRef，再建立事务快照。失败时释放尚未消费的 pins 和已建立的快照 owners。
- 新增回归测试：Cell.Read 的 Clone callback 重入 Cell.Close；Transaction.Read 的 Clone callback 重入 Rollback；BeginTransaction 的 Clone callback 重入 Cell.Close。
- 本轮提交：`90cda2b2`（内部 Snapshot pin API）、`35a47ad7`（Cell/Transaction Read 锁外克隆）、`bfcc77bc`（BeginTransaction 锁外克隆）、`b94e8d2d` / `f7f37ef3`（重入测试及 fixture 修正）。
- GitHub Actions run `47683309084` 的 Go 1.23 与 Windows native Automation jobs 均失败；Jobs API 没有提供 steps/logs，无法确认根因。本地 gofmt / go test / race / vet 尚未执行。
- 下一步：继续检查 Write/Commit/Stage/Close 的锁顺序和 owner 快照 pin 交错；同时获取可执行验证环境，先定位 CI 失败再扩大改动。

---
## 2026-12-07 continuation — OwnedValue Snapshot 生命周期 pinning

- `AutomationOwnedValue.Snapshot` 不再持有 `owned.mu` 调用 `CloneOwnedAutomationValue`，避免 COM Clone/AddRef callback 重入时死锁。
- Snapshot 在锁内登记 `activeSnapshots`，复制当前 AutomationValue 视图后解锁克隆；owner Close 在存在快照操作时延迟释放源引用，最后一个 Snapshot 通过 `finishSnapshot` 完成清理。
- `Replace` 和 `Take` 在存在 active snapshot 时明确拒绝转移，避免调用方提前释放 Snapshot 正在 AddRef 的源对象。
- active snapshot 期间被拒绝的 Replace 会在锁外清理 replacement；若清理失败，将 scope 放回 owner 的 `pendingCleanup`。
- 新增测试覆盖 Clone callback 重入 Close、Close 延迟释放直到 Clone 完成、以及 active snapshot 期间 Replace/Take 拒绝。
- 本轮提交：`9131e29b`（Snapshot 锁外克隆与 pinning）、`ea4a7aeb`（失败 replacement 清理保留）、`1e885ce7`（重入和并发生命周期测试）。
- GitHub Actions run `47682984716` 的 Go 1.23 与 Windows native Automation jobs 均失败；Jobs API 未提供 steps/logs，无法定位根因。尚未本地运行 gofmt / go test / race / vet。
- 下一步：检查 `AutomationOwnedReferenceCell.Read`、Transaction.Read 和 BeginTransaction 的 Snapshot/AddRef 是否仍在 cell/transaction/commit 锁内执行；随后补齐并发测试与可执行验证。

---
## 2026-12-07 continuation — OwnedValue / ResourceScope 递归 Release 安全

- `AutomationOwnedValue.Close` 不再持有 owner.mu 执行 `AutomationResourceScope.Close`；关闭时先标记 closed/closing 并 detach cleanup scopes，锁外执行 Release，失败 scope 重新挂入待清理队列。
- `AutomationOwnedValue.Replace` 对 closed/closing owner 的拒绝清理也移出 owner.mu；失败的 scope 保留在 `pendingCleanup`，供后续 Close 重试。
- 对同一个 owner 的递归 Close 采用非阻塞幂等语义，避免 Release callback 等待当前正在执行的自身回调。
- `AutomationResourceScope.Close` 与 `AutomationResource.Close` 遇到 active cleanup 时不再等待，避免 callback 递归调用同一 scope/resource 导致自等待死锁。
- 新增测试：OwnedValue Release callback 重入 Snapshot/Close；首次 Release 失败后递归 Close + 外部重试；Resource 和 Scope 的 cleanup callback 递归 Close。
- 并发 Close 测试同步调整为验证不阻塞、不重复执行；失败 cleanup 仍由显式后续 Close 重试。
- 本轮提交：OwnedValue `1512075e`；OwnedValue 回归 `e5920bb4`；Resource/Scope 重入修复 `17d2436b`；资源回归 `0e91d65d`。
- 尚未执行 gofmt / go test / go test -race / go vet / Windows Automation；不宣称测试通过。
- 下一步：审查 scope closing 期间 late Own、Disown 与失败回滚交错；再运行完整验证并处理 CI 失败根因。

---
## 2026-12-07 continuation — Automation reference transaction 并发竞争回归

- 新增 `TestAutomationOwnedReferenceTransactionStageCommitRollbackRace`：64 轮并发执行 Stage、Commit、Rollback，要求 Commit/Rollback 恰有一个成功，最终 cell 保持可读且值只能是原值或已提交值。
- 该测试用于验证事务状态锁、staged owner 转移及 terminal operation 竞争；需在 Race Detector 下执行，当前仅提交测试，不代表竞态验证通过。
- 测试提交：`fdee5af8`，断言修正 `80963ae8`、`1f9bb4af`；开发记录 `54ca4a09`。
- 最新 Actions run `47682091333` 的 Go job failure；Jobs API 尚未提供 step summary 或日志，不能判断测试是否实际执行。
- 下一步：检查 AutomationOwnedValue / AutomationResourceScope 的同 owner 重入路径，之后安排 Go 1.23 全量、race、vet 和 Windows Automation 验证。

---

## 2026-12-07 continuation — Automation reference transaction Release 重入安全

- 将 `AutomationOwnedReferenceTransaction` 的 staged/snapshot Release 回调移出 `tx.mu` 临界区，覆盖 Stage 替换/拒绝、Commit、版本冲突、Rollback 和 RetryCleanup。
- Commit 仍在原有 commit mutex 与按 identity 排序的 cell 锁下完成版本校验及所有权发布；释放 cell/commit/transaction 锁后才调用外部 Release。
- Rollback/冲突路径先在锁内 detach 私有 owners，再在锁外释放；失败 owner 重新进入 pending 队列。
- RetryCleanup 先 detach pending 列表，回调执行期间新加入的清理项不会被覆盖。
- 新增回归：Rollback Release 回调重入 Read，注入一次 Release 失败后 RetryCleanup 再次重入；Commit 替换旧 owner 时 Release 回调重入 Read。
- 提交：cell 重入修复 `fdf14573`；cell 测试 `5cf8487d`、`371b03b4`、`b98f467b`；事务重入实现 `541b90be`、`92985982`；事务测试 `aa0ff9c3`、`a79ad90e`、`19defd28`；开发记录 `98205383`、`6c674142`。
- 尚未执行 gofmt / go test / race / vet / Windows Automation；Actions jobs 没有可用 step summary 或日志，不能声称验证通过。
- 下一步：检查 AutomationOwnedValue / AutomationResourceScope 对同一 owner 的递归 Close；补齐并发 Stage/Commit/Rollback 与 pending retry 压力测试。

---

## 2026-12-07 continuation — Owned Automation cell Release reentrancy

- 修复 `AutomationOwnedReferenceCell.Close` / `RetryCleanup` 在持有 cell 状态锁时执行外部 COM Release callback 的死锁风险。
- 新增独立 cleanup mutex 串行化 pending drain/restore；Release 回调执行期间释放 cell 状态锁，允许安全读取状态或产生新的待清理项。
- RetryCleanup 将失败旧项放在回调期间新入队项之前恢复，避免重入写入产生的 pending cleanup 被覆盖。
- 新增测试：Close 时 Release 回调重入 Read；失败 Release 重试时重入 Read；Release 回调中对已关闭 cell 写入并产生第二个待重试清理项。
- 提交：runtime `fdf14573`；测试 `5cf8487d`、`371b03b4`、`b98f467b`；devlog `98205383`。
- 尚未执行 gofmt / go test / race / vet / Windows Automation；不声称测试通过。
- 下一步：审查 `AutomationOwnedReferenceTransaction` 在持有 tx.mu 时执行 Release callback 的重入死锁风险，先补测试再调整锁与 cleanup 所有权。

---

## 2026-12-07 continuation — Type Library cache load coalescing

- `CachingProvider` now coalesces concurrent misses for the same Type Library identity and cache generation into one underlying provider load; each caller receives an isolated clone.
- Waiters can cancel independently. `Invalidate`/`Clear` generation fencing prevents stale in-flight loads from repopulating or overwriting newer cache state. Errors and invalid snapshots remain uncached.
- Added deterministic tests for 16 concurrent callers sharing one provider load and for canceling a waiter without canceling the leader.
- Commits: `2eda4ed6`, `b6cee50c`, `98a1be14`, `08b30640`, `3c1a20f2`, `5b67d4f6` (devlog), `5ebd0430` (status), `9ccdd5c2` (handoff).
- Not execution-verified. The push workflow query returned no run for the new commit; no Go test/race/vet result is claimed.
- Next: resume the Host indexed-property l-value panic-unwind and cleanup-retry chain, then verify the accumulated changes on a functioning Go 1.23 runner.

---

## 2026-12-07 continuation — Type Library cache load coalescing

- `CachingProvider` now coalesces concurrent misses for the same Type Library identity and cache generation into one underlying provider load; each caller still receives an isolated clone.
- Waiters can cancel independently. `Invalidate`/`Clear` generation fencing prevents stale in-flight loads from repopulating or overwriting newer cache state. Errors and invalid snapshots remain uncached.
- Added `TestCachingProviderCoalescesConcurrentMisses` with a blocked leader and deterministic follower-join synchronization.
- Commits: `2eda4ed6` (single-flight implementation), `b6cee50c` (contract comment), `98a1be14` (concurrency regression), `08b30640` (bounded test wait), `5b67d4f6` (devlog).
- Not execution-verified. No Go test/race/vet result is claimed; recent Actions runner allocation failures remain the verification blocker.
- Next: add a waiter-cancellation regression, then return to the Host indexed-property l-value panic-unwind and cleanup-retry chain recorded below.

---

## 2026-12-06 continuation — UDT field ByRef panic unwind

- Added nested UDT-field ByRef mutation followed by Host panic; verifies the caller's UDT field retains the committed write and procedure state is restored.
- Commits: `672675be`, `a14038ae`; see `docs/DEVLOG_2026-12-06_BYREF_PANIC_UNWIND_RETRY.md`.
- Not execution-verified (Actions runner allocation failure).
- Next: Host indexed-property l-value panic unwind and cleanup retry interaction.

---

## 2026-12-06 continuation — ByRef panic unwind and repeated activation retry

- Added nested array-element ByRef mutation followed by Host panic; asserts the completed write remains in caller storage and all procedure state unwinds.
- Extended activation cleanup retry to two consecutive Release failures and verified the test expects a later Context.Close to finish cleanup.
- Commits: `75cd5f98`, `ceb0daf4`, `b5f8a629`; devlog `docs/DEVLOG_2026-12-06_BYREF_PANIC_UNWIND_RETRY.md`.
- Not execution-verified (Actions runner allocation failures).
- Next: extend panic coverage to UDT fields and Host indexed-property l-values, with failed Release during unwind.

---

## 2026-12-06 continuation — ByRef unwind review and array forwarding

- Reviewed panic unwind and cleanup retry ordering. Retained procedure frames are retried before l-value snapshots and parent environments; ByRef remains a borrowed alias.
- Extended duplicate array-element alias forwarding to three procedure layers.
- Commits: `da83171b`, `84268829`; devlog `docs/DEVLOG_2026-12-06_BYREF_UNWIND_AND_ARRAY_FORWARDING.md`.
- Not execution-verified (CI runner allocation failure).
- Next: test ByRef mutation followed by panic and repeated cleanup failures.

---

## 2026-12-06 continuation — ByRef proxy ownership audit

- Audited cell-backed array/UDT proxies, class/module storage proxies, and Host/external proxies with retained indexed argument snapshots.
- Extended indexed-property ByRef forwarding to three procedure layers.
- No runtime transfer semantics changed; ordinary ByRef remains a borrowed alias to caller storage.
- Commits: `b7e5127b`, `e6d994ef`; devlog `docs/DEVLOG_2026-12-06_BYREF_PROXY_OWNERSHIP_AUDIT.md`.
- Not execution-verified (CI runner allocation failure).
- Next: review retained-frame cleanup retry during panic/error unwind and add UDT/array proxy multi-depth lifetime tests.

---

## 2026-12-06 continuation — ByRef alias activation boundary

- ByRef aliases borrow the caller's cell; closing a nested callee must not release the caller's indexed Host l-value snapshot. Added a regression test for this forwarding boundary.
- Clarified that Host `ArgumentReferenceLease` protects one invocation only and cannot be treated as a long-lived retention lease.
- Commits: `bba74b33`, `2a9672d1`, `66abc83d`; devlog `docs/DEVLOG_2026-12-06_BYREF_ALIAS_ACTIVATION_BOUNDARY.md`.
- Not execution-verified; CI runner allocation remains unavailable.
- Next: audit all other ByRef-capable proxy constructors and test forwarding across nested activation depths.

---

## 2026-12-06 continuation — procedure-activation-scoped l-value cleanup

- Persistent indexed l-value snapshots are now owned by the active Environment, so procedure-local proxies are released when their activation closes. Release failures remain retryable on that Environment.
- Added activation lifetime and retry tests. Commits: `ffac82fd`, `9d974d86`, `2688f18f`; devlog `docs/DEVLOG_2026-12-06_ACTIVATION_LVALUE_LIFETIME.md`.
- Not execution-verified; CI runner allocation remains unreliable.
- Next: classify ByRef proxy escape across activation boundaries and formalize Host adapter retention leases.

---

## 2026-12-06 continuation — persistent indexed l-value argument ownership

- Indexed Host and registered external indexed Property Get proxies now retain independent snapshots of object-valued index arguments in a context-owned cleanup registry.
- `EvaluationContext.Close` releases snapshots before Environment owners and retains failed Release operations for retry. Tests cover normal cleanup and retry after transient failure.
- Follow-up also covers default external indexed Property Get proxies. Teardown now closes retained procedure frames before releasing their captured l-value indices. Commits: `08656b37`, `b50a056d`; devlog refinement `7c77e6c5`.
- Commits: `7b433f9c`, `8335a8c3`, `534276a7`, `c12be08c`, `70ce416b`, `a586fe1b`, `a6399ec5`; devlog `docs/DEVLOG_2026-12-06_PERSISTENT_LVALUE_OWNERSHIP.md`.
- Not execution-verified; CI runner allocation remains unavailable.
- Next: inspect default external property l-values and ByRef activation escape before narrowing cleanup to procedure activation lifetime.

---

## 2026-12-06 continuation — opaque Host Let/Set argument ownership

- Added `EvaluationContext.invokeHostMemberSetter` and integrated it into direct and indexed Host l-value Let/Set operations. Each callback receives independent snapshots; retained values must be cloned by the Host adapter.
- Added regression coverage for all four paths, borrowed Environment values, and callback error/panic cleanup. Devlog: `docs/DEVLOG_2026-12-06_HOST_LET_SET_OWNERSHIP.md`.
- Commits: `59e84aba`, `0a1a1ef9`, `02a3d425`, `8bd1093f`, `248948b8`, `2a1385d7`, `56cb8b2a`.
- Not execution-verified; Actions jobs still fail before runner allocation (`runner_id: 0`, empty steps).
- Next: add explicit ownership and deterministic disposal for captured indexed Host and external Property Get l-value argument graphs.

---

## 2026-12-06 continuation — external Property Put/PutRef borrowed RHS ownership

- Fixed external setter RHS ownership: setter assignment now snapshots a potentially borrowed Environment value before the trailing-argument binder takes ownership. The binder releases transferred input snapshots exactly once, including early signature-binding failure.
- Regression tests cover both Property Put and Property PutRef preserving a borrowed COM-backed Environment value, as well as releasing the private RHS snapshot when an indexed setter's required index argument is missing.
- Follow-up hardening commits `978b16c8` and `433865a6` separate cleanup ownership before binding, while slots still own the trailing input, and after detachment, when the binder owns it. This covers early bind errors, post-bind validation failures, and avoids duplicate Release.
- Commits: `61074a63`, `fda00184`, `25af7b80`, `287ed0f7`, `09656ea9`; devlog `docs/DEVLOG_2026-12-06_EXTERNAL_PROPERTY_SETTER_OWNERSHIP.md`.
- Not execution-verified. Latest Actions run `47668202512` failed before runner allocation (`runner_id: 0`, empty step arrays); no Go or Windows test pass is claimed.
- Next: audit opaque Host `LetMemberWithArguments` / `SetMemberWithArguments` paths, then add deterministic disposal for persistent indexed external Property Get l-value snapshots.

---

## 2026-12-06 continuation — repeated Host cleanup retry regression

- Added `TestHostMemberCallCleanupRemainsRetryableAcrossRepeatedContextClose` in commit `533e6e12`.
- The test drives two consecutive transient Release failures across the Host invocation boundary and the first context teardown, then verifies a second teardown completes cleanup without losing the pending owner.
- Devlog: `docs/DEVLOG_2026-12-06_HOST_CLEANUP_REPEATED_RETRY.md`; status entry: `docs/DEVELOPMENT_STATUS.md`.
- Runtime behavior is unchanged; this batch adds regression coverage for repeated retryability.
- Not execution-verified. No passing test claim is made because recent CI jobs have failed before runner allocation.
- Next implementation batch: Host Let/Set and Property Put/PutRef ownership audit, then deterministic disposal of persistent indexed external Property Get l-value snapshots and clone-on-retain adapter fixtures.

---

## 2026-12-06 continuation — Host member argument ownership and result handoff

- Added an explicit borrowed-argument / transferred-result contract for MemberInvoker, NamedMemberInvoker, and DispatchMemberInvoker.
- Ordinary Host method calls now clone independently owned argument snapshots before invoking the adapter, clone the returned result before cleanup, then release the adapter result and argument snapshots. This preserves results that alias an input.
- Registered Type Library dispatch now uses the same ownership boundary. External argument slots own snapshots rather than borrowing caller Environment cells; partial argument evaluation and setter RHS failures release acquired snapshots.
- Indexed external Property Get l-values clone their persistent index snapshots per invocation so a read/write dispatch cannot consume the l-value's captured values.
- Failed COM Release callbacks are retained in EvaluationContext.pendingVariantCleanup; Release panics are converted to cleanup errors so they do not replace the original Host callback panic. EvaluationContext.Close retries pending Variant cleanup before closing parent environments.
- Added internal/interpreter/host_member_ownership_test.go for aliasing results, adapter errors, transient Release failures, invocation panics, Release callback panics, repeated Close retries, and registered external dispatch.
- Devlog: docs/DEVLOG_2026-12-06_HOST_ARGUMENT_OWNERSHIP.md. Later commits 7e44408e, b5a9bf49, and 7fe30ca0 ensure borrowed Environment reads are not consumed, owned expression temporaries are released after snapshotting, and plain Host calls preserve alias-returned objects.
- Remaining audit: deterministic disposal of persistent indexed Property Get snapshots; Host Let/Set and Property Put/PutRef ownership paths; adapter retention contract fixtures.
- Verification is not complete. Latest observed Actions run 47667680352 had both jobs fail with steps:null and logs unavailable. No passing test claim is permitted until an actual runner exposes logs.

---

## 2026-12-06 continuation — panic-safe procedure activation cleanup retry

- Confirmed existing invocation behavior: each procedure activation owns a child Environment, Function/Property Get results are independently cloned before frame cleanup, ByRef aliases remain borrowed, and Static storage is outside the activation owner.
- Fixed a lost-cleanup case: when a host COM Release failed during Go panic unwinding, the deferred frame cleanup error was assigned to a named return value that the panic path never returned. Failed activation environments are now retained in `EvaluationContext.pendingFrameCleanup`.
- `EvaluationContext.Close` retries retained activation cleanup before releasing module/project parent environments. Successful scopes are detached; failed scopes remain retryable. The original panic value and propagation policy are unchanged.
- Added panic-path tests for successful ByVal object cleanup, interpreter state restoration, failed Release retention, and retry during context teardown.
- Commits: `13772071`, `c4810f1e`, `09e222ac`, `4f717e8c`; devlog `DEVLOG_2026-12-06_PROCEDURE_FRAME_PANIC_CLEANUP.md`.
- GitHub Actions run `47665831807` completed with both Go and Windows jobs failing while reporting `steps: null`; no execution logs are available, so this is not evidence of a code/test failure or success. A failed-job retry was requested.

---

## 2026-12-06 continuation — COM object ownership in Variant and Environment storage

- Added `runtime.CloneOwnedObjectReferences` and `runtime.CloseOwnedObjectReferences` for VBA Variant graphs. They preserve ordinary Host object identity, clone native COM wrappers through the explicit clone contract, and recurse through arrays (including the array default value) and UDT fields. Each COM reference stored in an array element/default receives an independent wrapper; do not use shallow `Variant.Clone` as an ownership transfer.
- `Environment.Declare` now stores an independently owned COM-reference graph. Local `Set` replacement clones the incoming graph before publishing it, then releases the old graph. Failed releases remain queued on the variable and are retried on later assignment or scope close.
- Added `Environment.GetOwned` for callers that need an independent COM reference snapshot. Existing `Get` remains a borrowed read: its object wrappers are valid while the declaring Environment owns the slot. Callers of `GetOwned` must release the result with `runtime.CloseOwnedObjectReferences`.
- Added `Environment.Close` with idempotent/retryable cleanup. It releases only variables declared by that environment; `BindReference` aliases do not become owners, so closing a child frame does not release a parent variable. Reads and assignments after close return `ErrEnvironmentClosed`.
- Added tests for declare/assign/scope cleanup, independent snapshots, borrowed ByRef alias behavior, retry after failed Release, closed-scope access, and nested array/UDT COM reference ownership.
- Commits: `c8d12927` (Variant ownership graph helpers), `57edc296` (composite ownership transfer correction), `357f7782` (Environment owned slots and cleanup), `ede49792` (independent COM refs in array elements), `63a01b1b` (Environment lifecycle tests), `ba21aedc` (nested composite tests), `a4f81d31` (closed environment guards), `22961dc7` (closed-scope regression test).
- CI run `47635558284` for the latest code/test commit failed for both Go and Windows native jobs. GitHub returned null job steps and the Go job log endpoint returned `BlobNotFound`, so the failure cause is unknown. Do not treat the implementation as verified or claim tests passed.
- Subsequent audit confirmed that activation cleanup and Function/Property Get result cloning were already integrated in `invokeProcedureDeclaration`; the above integration-gap note was stale. See `DEVLOG_2026-12-06_PROCEDURE_FRAME_PANIC_CLEANUP.md` for the follow-up fix that retains failed activation cleanup after panic and retries it from `EvaluationContext.Close`. Remaining audit items include panic inside a host Release callback and temporary owned argument values created before activation entry.
- Architecture remains unchanged: GoVBA implements the VBA runtime; Office object-model integration remains a later adapter over the user's existing Go Office kernel.

---
## 2026-12-06 continuation — Windows Invoke owned ByRef staging and VT_UNKNOWN*

- Extended the `AutomationReference` contract with `Write`, allowing native ByRef adapters to publish decoded values through either legacy or ownership-aware cells. `NativeAutomationByRefArgument` now retains the interface rather than a concrete legacy cell pointer.
- Updated the Windows DISPPARAMS builder to use an `AutomationOwnedReferenceCell` for COM interface pointer arguments (`VT_DISPATCH*` and `VT_UNKNOWN*`) and for values whose object graph contains explicitly owned native COM wrappers. Other scalar/ordinary Host values retain the legacy cell behavior.
- Owned staging cells are attached to the corresponding native ByRef argument and closed only after its native pointer cleanup. Build failures also close partially created owned staging cells. Independently owned initial snapshots read by the native argument builder are released after the native pointer has acquired its own reference.
- Added native `VT_UNKNOWN*` support: AddRef when preparing the pointer cell, adopt the returned IUnknown pointer after Invoke, release retained pointers during cleanup, and support pure [out] initialization / null values. A pointer that remains unchanged is adopted from native storage rather than returning a wrapper that may already have been closed.
- Added Windows tests for owned `VT_UNKNOWN*` null round-trip and DISPPARAMS staging/writeback. Existing `VT_DISPATCH*` behavior remains supported.
- Commits: `30d12beb` (reference write contract), `9c3b1430` (native ByRef reference abstraction), `9946867d` (Invoke builder staging), `e8e5ecb6` and `cddba0f7` (writeback ownership correction), `08370e7a` / `a0c6094c` (owned graph detection and staging), `1b15bb8f` (VT_UNKNOWN pointer support), `4dc33b84` / `3055add5` (IUnknown pointer lifetime), `7be2a98a` / `e87b23b2` (Windows tests), `758710a5` (pure [out] VT_UNKNOWN), `6d650a9d` / `f8d0cdbb` (staging cell cleanup), `bf5f91e7` (pointer identity cleanup).
- CI run `47634864402` completed with failure for both Go and Windows native Automation jobs. GitHub returned null job steps, so there is no compiler/test log to identify the failure. No tests are claimed as passing.
- Remaining ownership boundary: the native staging cell now owns an independent COM reference, while the caller's existing `DispatchArgument.Reference.Write` still uses the evaluator's Variant storage contract. Audit that evaluator-side object-variable replacement and destruction also releases the transferred wrapper; do not assume the new staging cell alone closes caller-held object variables.
- Next: add a Windows fixture that returns a non-null IUnknown pointer through `IUnknown**`, then test replacement, unchanged pointer, null replacement, writeback failure, and retryable Release. After that, integrate evaluator-side owned object slots so COM references transferred into VBA object variables have deterministic release on reassignment and scope exit.

---

## 2026-12-06 continuation — explicit ownership handoff for Invoke results

- Added `AdoptAutomationVariantResult` to transfer object references represented by a VBA Variant into an `AutomationOwnedValue`. This provides a clear owner for COM references returned by the native Invoke path without changing the existing Variant API.
- Added `SnapshotAutomationVariantResult` to create an independent Variant snapshot from an owner. Any native wrappers in that returned Variant belong to the caller and must be released with `CloseAutomationVariantObjects`.
- Added Windows-only `InvokeNativeAutomationDispatchOwned`: it calls the existing synchronous Invoke implementation and immediately adopts the result. If adoption fails, it attempts to release the decoded COM object graph and returns both errors.
- Added portable tests for COM-wrapper adoption, independent snapshots, owner cleanup, and ordinary Host object identity preservation.
- Commits: `6aa3a734` (owned Variant result API), `cdd3bd7d` and `7adfc2c6` (tests/fix), `468c468b` (Windows owned Invoke entry point).
- CI run `47634097914` completed with failure in both general Go and Windows native Automation jobs. The job step endpoint returned empty lists and log downloads returned BlobNotFound; there is no compiler/test output to diagnose. No test pass is claimed.
- Important remaining gap: `BuildNativeAutomationDispatchParameters` and `NativeAutomationByRefArgument` still build their internal native ByRef staging cells as legacy `*AutomationReferenceCell`. Although `AutomationValue.Reference` now accepts the common `AutomationReference` interface and owned cells can form VT_BYREF descriptors, those owned cells are not yet wired into the Windows Invoke argument builder. Do not claim native COM ByRef writeback is ownership-aware until this integration is implemented.
- Next: generalize native ByRef staging to use the reference contract end-to-end, preserving alias identity and caller writeback. Then add native `VT_UNKNOWN*` support alongside `VT_DISPATCH*`, because the current native ByRef storage handles dispatch pointers but not unknown-interface pointer cells. Add fixture tests for both interface kinds and for cleanup/retry on writeback failures.

---

## 2026-12-06 follow-up — connect owned cells to VT_BYREF descriptors

- Generalized `AutomationValue.Reference` to the `AutomationReference` interface so both legacy and ownership-aware cells can back a native `VT_BYREF` descriptor.
- Added `AutomationOwnedByRefValue`, including base-VARTYPE declaration and enforcement in owned cell writes and transaction staging.
- Added an ownership marker for independent snapshots. Validation closes only snapshots explicitly marked as independently owned; it must not close the shallow/borrowed snapshot returned by the legacy `AutomationReferenceCell`. A regression test protects that compatibility boundary.
- Added `CloseAutomationVariantObjects` to explicitly release native wrappers returned through an owned ByRef decode. Callers receiving an object-containing Variant from this path must invoke the helper when finished; the returned Variant itself does not carry an automatic finalizer.
- Commits: `ffccd62e` (reference interface), `0a3f546d` (owned ByRef descriptor), `3ed3b071` (generalized AutomationValue reference field), `73378603` (owned snapshot marker), `6f2c75ce` (preserve legacy borrowed snapshot), `8f7382e5` (regression test), plus `2c262e13`, `c9864521`, `a3db8082`, `fdce8f9a` for cleanup and descriptor tests.
- CI run `47633832460` completed as failure for both Windows native Automation and general Go tests; job steps are null, so there is no actionable compiler or test output. No pass is claimed.
- Next: review all call sites of `AutomationValueToVariant` for owned ByRef object results and define an explicit return-value ownership handoff into the evaluator's object lifetime. Then connect the owned reference cell to the Windows Invoke argument builder and native pointer writeback.

---

## 2026-12-06 continuation — ownership-aware ByRef cells and transactions

- Added `AutomationReference` as the interface retained by a `VT_BYREF` descriptor and generalized `AutomationValue.Reference` from the legacy concrete cell pointer to that interface. The original `AutomationReferenceCell` and its shallow-copy semantics remain available for ordinary Host/VBA object identity.
- Added `AutomationOwnedReferenceCell` and `AutomationOwnedByRefValue` for native COM-backed ByRef locations. Reads return independent owned snapshots; writes clone before publication and release the replaced value; closed cells reject further reads/writes; declared VARTYPE constraints are enforced.
- Added `AutomationOwnedReferenceTransaction`: deduplicates aliases, snapshots each cell once, stages independent owners, checks all versions before publishing, transfers staged owners atomically, and releases old values and snapshots on commit. Rollback and version conflicts release private staged values without mutating cells.
- Added retryable cleanup retention for failed COM releases on cells and transactions. `RetryCleanup` retries failed releases rather than dropping the only owner handle.
- Added `CloseAutomationVariantObjects` for callers that receive an object-containing Variant from an owned ByRef decode; ordinary Host objects are unaffected.
- Added tests for commit/rollback/conflict ownership, alias deduplication, replacement release, closed-cell behavior, typed ByRef validation, Variant object cleanup, and retrying failed releases.
- Commits: `0d528ad6` (owned cell/transaction), `7f4dfac3` and `562d8cdf` / `08bfb349` (closed state and retryable cleanup), `1ed52ad0` (transaction lifecycle tests), `e6fba192` (cleanup retry tests), `ffccd62e` (ByRef reference interface), `0a3f546d` (owned ByRef descriptor), `2c262e13` (validation snapshot cleanup), `c9864521` (typed staging), `a3db8082` / `fdce8f9a` (ByRef tests), `3ed3b071` (AutomationValue reference interface).
- CI run `47633706364` completed with failure for both Windows native Automation and general Go tests. The job response contained no step details or logs, so the cause cannot be diagnosed and no passing test result is claimed.
- Next: audit the native VARIANT adapter's incoming/outgoing ownership contract and make native result adoption explicit. Then wire owned ByRef cells into the COM Invoke argument builder, including native pointer writeback and SAFEARRAY element ownership. Preserve legacy Host object alias semantics and keep Office document behavior in the separate Office kernel.

---

## 2026-12-06 continuation — explicit Automation value owner and transfer operations

- Added `internal/runtime/automation_owned_value.go` with a synchronized owner for an AutomationValue tree.
- `AdoptAutomationOwnedValue` takes over an already-owned value without AddRef; `NewAutomationOwnedValue` creates an independent owner by cloning owned COM wrappers; `Snapshot` returns an independently owned clone; `Replace` transfers the old value back to the caller and adopts the replacement; `Take` transfers the current value out without Release; `Close` releases owned references and retains the value after a failed cleanup so a later Close can retry.
- This creates a concrete Adopt / Clone / Transfer / Close lifecycle without changing ordinary VBA Variant aliasing semantics. It deliberately does not yet change AutomationReferenceCell's snapshot/writeback behavior; that needs a separate transactional ownership design to prevent rollback leaks and double releases.
- Added portable tests for independent snapshots, Take transfer, Replace ownership hand-back, and retryable Close failures.
- Commits: `e975a659` (owner API), `d547c4cf` (lifecycle tests).
- CI workflow run lookup for the test commit did not return a run; no test result is verified. Continue to treat Windows native COM behavior and Go test status as unverified until actionable runner logs are available.
- Next: use this owner at native VARIANT result boundaries (adopt returned COM pointers exactly once), then design ownership-aware ByRef transaction commit/rollback and SAFEARRAY element replacement. Keep all Office document semantics in the user's separate Office kernel.

---

## 2026-12-06 continuation — explicit owned COM references in AutomationValue

- Added the platform-neutral `AutomationOwnedObjectReference` contract and explicit `CloneOwnedAutomationValue` / `CloseOwnedAutomationValue` operations.
- Owned clone duplicates only values whose VARTYPE is `VT_UNKNOWN` or `VT_DISPATCH` and whose object wrapper implements the ownership contract. Ordinary Host objects preserve identity; nested SAFEARRAY elements are cloned recursively; VT_BYREF descriptors preserve their shared cell and do not close the borrowed target.
- Implemented the contract on Windows/amd64 generic-IID, IUnknown and IDispatch wrappers. Each clone obtains an independent AddRef and returns a distinct wrapper; failed wrapper adoption releases the just-acquired native reference.
- Added portable tests for object duplication, array recursion, ordinary Host identity, partial-array rollback and ByRef borrowing. Added Windows fixture coverage proving a cloned custom-IID Variant can be closed independently and reference counts return to baseline.
- Commits: `00f52b32` (API), `7cb0321b` (partial-clone cleanup), `fcb14932`, `27fc0eba`, `90ebd822` (native wrapper clone methods), `699d52bd` (portable tests), `33f90c55` (Windows lifetime test), `bbdb1a95` (error aggregation import).
- CI run `47632960404` completed as failure, but both jobs report `steps:null`; no compiler/test output is available. Do not mark tests as passing.
- Important boundary: these APIs are explicit ownership operations. Existing `Variant.Clone` and internal `cloneAutomationValue` remain shallow with respect to opaque object wrappers. Do not silently replace them until the language runtime defines when object variables alias a shared VBA object identity versus when an Automation temporary owns a distinct COM AddRef.
- Next: add explicit ownership transfer from a native VARIANT result into the Go wrapper (Adopt, not AddRef), then audit ByRef writeback and SAFEARRAY element replacement so overwritten owned references are released exactly once. Keep Office-kernel integration outside this runtime layer.

---

## 2026-12-06 continuation — generic COM interface Variant round-trip

- Updated `NativeAutomationInterfaceReference` with the native-object marker used by `VariantToAutomationValue`. Arbitrary/custom IID wrappers now encode as `VT_UNKNOWN`; they are not misclassified as `VT_DISPATCH`.
- Added Windows/amd64 fixture regression `TestNativeAutomationGenericInterfaceVariantRoundTripPreservesUnknownType`. It checks custom IID → `VT_UNKNOWN` → VBA Object Variant → `VT_UNKNOWN`, preserving the same wrapper identity. It separately queries IID_IDispatch and verifies that only the typed dispatch wrapper encodes as `VT_DISPATCH`.
- Commits: `af1e2e9daca77f5bed5db4fde73afac0c5f782e8` (runtime marker), `40fb4776f7bc3f30232d69adb60da7791e5a653a` (regression test).
- CI run `47632685039` for the runtime commit completed as failure; both Go 1.23 jobs have no runner steps/log output. The test commit has not yet exposed a workflow run. No build or test result is verified.
- Ownership boundary: this change deliberately preserves the existing wrapper object rather than implicitly AddRef'ing on every Go Variant copy. The wrapper remains one explicit owned COM reference; callers must not independently Close aliased Variant copies. A follow-up must define safe duplication/transfer semantics before treating ordinary Variant.Clone as an independent COM owner.
- Next: design an explicit Automation object-reference holder with well-defined Clone/AddRef and Close/transfer behavior, then integrate it at the AutomationValue conversion boundary without changing the platform-neutral VBA object model or duplicating the Office kernel.

---

## 2026-12-06 continuation — stress Automation resource ownership races

- Added `TestAutomationResourceScopeConcurrentOwnAndCloseDoNotLeak`: 64 concurrent registrations race with scope closure. Each successful registration is released by the scope; each late registration is cleaned synchronously by `Own`. The total cleanup count must be exactly 64, including after repeated scope Close.
- Added `TestAutomationResourceConcurrentCloseFailureIsRetryable`: concurrent Close callers share the active failed attempt, observe the same cleanup error, and a later Close retries successfully. The callback is not invoked concurrently or silently marked complete after failure.
- Commit: `23be57d936953897c7dde7b6435948927a3016af`.
- GitHub Actions run `47632550796` completed as failure, but both Go 1.23 jobs expose no steps/logs. No formatter, compiler, unit-test or race-detector result is available; do not report these tests as passing.
- The scope implementation already serializes concurrent Close, retains failed resources for a later retry, and immediately cleans late registrations. The new tests target the concurrent registration/closure boundary rather than duplicating its existing sequential coverage.
- Next: audit the AutomationValue ↔ COM reference boundary. Preserve the distinction between VT_UNKNOWN and VT_DISPATCH, and define explicit ownership/adoption semantics before introducing a generic COM pointer into the portable Variant object model.

---

## 2026-12-06 continuation — exercise generic COM reference concurrency

- Added concurrent Windows/amd64 fixture coverage for `NativeAutomationInterfaceReference.QueryInterface` racing with `Close`. A query either acquires a separately owned reference before Close or receives the closed-state error; successful child references are always closed.
- Added a 32-goroutine concurrent Close regression proving the wrapper releases its single owned COM reference exactly once.
- Made fixture reference-count increments/decrements atomic so the new concurrency tests do not introduce a data race in the fake COM object.
- Commit: `f1dae9a4`.
- CI run `47632294634` completed as failure, but both jobs have no runner steps/logs. This is not evidence of a test failure or pass; Windows race behavior remains unverified until a runner executes the tests.
- Next: inspect and test the `AutomationResourceScope.Own` / `Register` race boundary, then connect generic interface references to AutomationValue conversion with explicit ownership-transfer semantics.

---

## 2026-12-06 continuation — make generic COM interface references queryable

- Added `NativeAutomationInterfaceReference.QueryInterface`, allowing an arbitrary-IID reference to query another IID while retaining a separately owned generic wrapper.
- Added explicit `QueryInterfaceUnknown` and `QueryInterfaceDispatch` conversions. The generic wrapper remains interface-neutral and does not gain an Invoke method; only the typed dispatch wrapper exposes dispatch invocation.
- Added Windows/amd64 fixture tests for custom-IID → IDispatch/IUnknown conversions, independent reference ownership, exact Release accounting, and rejection of QueryInterface after Close.
- Commits: `0ba281c2` (runtime) and `2fcfd66d` (tests).
- Validation is pending. The native fixture tests are Windows/amd64 build-tagged; do not claim execution until Actions exposes real runner steps/logs or a Windows runner is used.
- Next: add generic-reference AddRef/Close concurrency and scope-registration races; then wire the generic/typed interface references into AutomationValue conversion without collapsing IUnknown and IDispatch capability boundaries.

---

## 2026-12-06 continuation — make identity callback guard tests reach the callbacks

- Review of the zero-sized-object rejection exposed a test-fixture flaw: `panickingIdentityView` and `nilIdentityView` were zero-sized structs, so `objectIdentity` rejected them before invoking `VBAObjectIdentity()`. Their tests therefore passed without exercising panic containment or nil-result validation.
- Commit `37d3a815` gives both fixtures a non-zero-sized marker field. The existing panic and nil-result tests now reach the callback boundary and validate the intended behavior.
- This is a test-correctness fix; runtime behavior is unchanged. Do not infer test success until GitHub Actions exposes actual executed steps/logs.

---

## 2026-12-06 continuation — reject nil identity targets from Host object views

- Follow-up review found that `VBAObjectIdentity()` could return a nil interface or typed-nil pointer. The prior resolver converted either result to the zero identity key, allowing two unrelated invalid views to compare equal under `Is`.
- Commit `1df8fa43` rejects nil and typed-nil identity-provider targets with `ErrNotComparable`; the check covers all nil-able Go reflection kinds returned through the Object interface.
- Commit `87dceb46` adds table-driven regression coverage for nil-interface and typed-nil-pointer provider results.
- Existing callback panic containment, composite `(dynamic pointer type, address)` identity keys, zero-size rejection, and cycle detection remain in place.
- CI status remains unverified: recent runs fail with `steps:null`, so there is no evidence that Go tests ran. Do not mark the tests as passing until actual step logs are available.

---

## 2026-12-06 continuation — strengthen VBA object identity keys

- `runtime.ObjectIs` previously reduced pointer-backed Host objects to `uintptr`. This discarded the dynamic pointer type and could equate distinct typed references if their addresses coincided.
- Commit `c624fb56` changes the identity key to `(reflect.Type, pointer)` and uses the same composite key for detecting cycles in transparent identity-provider chains.
- Go does not guarantee unique addresses for distinct zero-sized allocations. Since those pointers cannot reliably model VBA object identity, zero-sized Host objects now return `ErrNotComparable` rather than risk a false-positive `Is` result.
- Commit `250cc705` adds regression coverage for zero-sized object rejection and distinct pointer types. Existing nested identity, cycle, panic-containment and alias tests remain relevant.
- CI execution must be checked from actual workflow job steps/logs; no local test execution is available in this workflow.

---

## 2026-12-06 continuation — contain host object identity callback panics

- `runtime.ObjectIs` follows optional `VBAObjectIdentity()` callbacks to resolve transparent host/interface views. Previously, a panic in that adapter callback escaped the runtime comparison path.
- Commit `e19977f4` wraps the callback boundary and converts a panic into `runtime.ErrNotComparable`, consistent with the runtime's existing invalid-identity/cycle/depth failure category. Ordinary callback return values and nested identity resolution are unchanged.
- Commit `8a54de0a` adds `TestObjectIsConvertsIdentityProviderPanicToComparisonError` to prove the interpreter receives an error instead of a Go panic.
- No Go tests are confirmed executed. The latest GitHub Actions runs still fail before providing job steps; check actual step logs before marking this regression verified.

---

## 2026-12-06 continuation — normalize typed-nil object Variants

- Source review found `runtime.ObjectValue` only recognized a nil `*T` payload. A non-nil interface containing a nil map, slice, function, channel, or interface could therefore be wrapped as `ObjectKind`, even though the underlying host value is nil. Such a value can pass object-kind checks and later panic when dispatched.
- Commit `12033962` updates `ObjectValue` to normalize nil values for all supported nil-able reflection kinds (`Chan`, `Func`, `Interface`, `Map`, `Ptr`, `Slice`) to VBA `Nothing`; non-nil object references remain identity-preserving.
- Commit `dadd5e3d` adds table-driven regression coverage for typed-nil pointer/map/slice/function/channel values and a non-nil object identity control.
- Go tests have not been run in this environment. The recent Actions runs continue to fail before exposing job steps; verify actual runner logs before claiming validation.

---

## 2026-12-06 continuation — repair GoTo -1 Err metadata assertion placement

- Commit `cdde901e` put two assertions in the wrong nested-handler test. Corrected by `bdb3e83c`: the assertions now belong to `TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError` and verify the second error's `Err.Source` and `Err.Description`.
- Updated `docs/DEVLOG_2026-12-06_ON_ERROR_MINUS_ONE_VS_ZERO.md` to match the tests that remain in the repository.
- Workflow run `47630956920` failed before exposing steps for both OS jobs; no Go test command has been verified. Do not claim pass/fail for the Go test suite itself.
- Source inspection confirms `err_object.go` already handles Err.Clear/Raise, optional and Missing arguments, LastDllError, Erl, overflow boundaries, and last-raised Error() history. Continue by inspecting an uncovered runtime path rather than adding redundant Err object tests.

---

## 2026-12-06 continuation — On Error GoTo -1 handler re-entry and Err metadata

- Fixed newline escaping in the newly added test source (`69f6d044`).
- Strengthened existing `TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError` (`cdde901e`) instead of retaining duplicate standalone tests. The handler clears the active error using `On Error GoTo -1`, raises another error, and must be re-entered by the same configured handler. Assertions now cover `Err.Number`, `Err.Source`, and `Err.Description` for the second error, followed by Err cleanup after `Resume Next`.
- Updated `docs/DEVLOG_2026-12-06_ON_ERROR_MINUS_ONE_VS_ZERO.md` (`2383a258`).
- CI run `47630634397` again failed before any steps were exposed on Linux and Windows. No test execution has been verified.

---

## 2026-12-06 continuation — recursive Property Get ByRef index error unwind

- Added `TestIndexedPropertyGetByRefIndexSurvivesRecursiveErrorUnwind` in commit `911da6b1` (declaration-slice correction in `fa2b732e`).
- A ByRef index enters an indexed Property Get, is forwarded through three recursive activations, and is incremented before the deepest activation raises. Caller Resume Next must retain index=43, leave the failed result target unchanged, preserve Err metadata, and restore frames/handler state.
- Added `docs/DEVLOG_2026-12-06_PROPERTY_GET_RECURSIVE_BYREF_ERROR.md` in commit `1fa9381b`.
- Validation pending: no local Go test execution is available in this workflow. CI status is not a code-test result unless runner steps actually execute.

---

## 2026-12-06 continuation — recursive ByRef and parenthesized temporary isolation

- Added `TestRecursiveMixedByRefAndParenthesizedByRefTemporaryStayIsolatedOnError` in commit `bd2e7d38`.
- The call mixes a true ByRef caller alias with a parenthesized actual bound to a ByRef formal (forced temporary). Recursive forwarding preserves the first alias while taking a fresh value snapshot for the second at each activation.
- The deepest activation raises an unhandled error; the caller's Resume Next receives it. Assertions cover caller value 3, deepest temporary value 30, caller continuation, Err metadata, and restored procedure/Resume state.
- Added `docs/DEVLOG_2026-12-06_RECURSIVE_MIXED_BYREF_TEMPORARY.md` in commit `ab774570`.
- Validation pending: no local Go test was executed. CI status must be judged only after a runner allocates and reports test steps.

---

## 2026-12-06 continuation — recursive duplicate ByRef aliases during error unwind

- Added `TestRecursiveDuplicateByRefAliasesRemainSharedAcrossErrorUnwind` in commit `3e28d30e`.
- The caller passes one storage cell to two ByRef formals in a three-level recursive call. Every activation mutates through both aliases; the deepest activation raises an unhandled error and the caller's Resume Next receives it.
- Assertions cover shared alias visibility, all six writes (final value 33), caller continuation, preserved Err metadata, and restored procedure state.
- Added `docs/DEVLOG_2026-12-06_RECURSIVE_DUPLICATE_BYREF_ALIAS_ERROR_UNWIND.md` in commit `252fe2a2`.
- Validation pending: no local Go test was executed. Runner allocation and test steps must be visible before claiming CI success.

---

## 2026-12-06 continuation — recursive ByRef writes survive forwarded errors

- Added `TestRecursiveByRefMutationsSurviveForwardedErrorAndCallerResumeNext` in commits `03ca44ca` and `0d789e10`.
- Three recursive activations mutate the same ByRef Long cell. The deepest activation raises an unhandled VBA error; the outer caller's `On Error Resume Next` must receive it without rolling back any completed writes.
- Assertions cover final ByRef value 3, caller continuation, Err.Number/Source/Description, and complete procedure/Resume frame restoration.
- Added `docs/DEVLOG_2026-12-06_RECURSIVE_BYREF_ERROR_PROPAGATION.md` in commit `c6dde53e`.
- Validation pending: no local Go test was executed; CI must show allocated runners and test steps before results can be claimed.

---

## 2026-12-06 continuation — recursive Resume retry inside GoSub

- Added `TestRecursiveResumeRetryInsideGoSubRestoresEachActivation` in commit `dff04027`.
- The three-level recursive procedure has an independent ByVal divisor and a live GoSub return frame in every activation. The deepest worker first faults, its handler retries the same statement and faults again, then repairs its own divisor and retries successfully. After unwind, both parent activations must still handle their own division failures and return through their own GoSub frames.
- Assertions cover four handler entries (including deepest re-entry), exactly three worker tails, three post-GoSub continuations, three completed activations, quotient 5, and clean procedure/Resume state.
- Added `docs/DEVLOG_2026-12-06_RECURSIVE_RESUME_RETRY_GOSUB.md` in commit `c7ac7527`.
- Validation pending: no local Go test was executed; do not infer success from a queued workflow or jobs that fail before runner allocation.

---

## 2026-12-06 continuation — recursive Err.Clear preserves parent handler policy

- Added `TestRecursiveErrClearDoesNotDisableParentErrorHandler` in commit `116c152f`.
- Three recursive activations each install `On Error GoTo Failed`, raise a distinct error after the child returns, record Err.Number, call `Err.Clear`, and execute `Resume Next`.
- The regression asserts all three activation-local handlers run, clearing the shared Err object in a child does not disable the parent's handler, the outermost activation records error 731, and Err.Number is zero after completion.
- Added `docs/DEVLOG_2026-12-06_RECURSIVE_ERR_CLEAR_SCOPE.md` in commit `f21abde7`.
- Validation pending: no local Go test execution. Actions has repeatedly failed before runner allocation with empty steps; check for actual runner execution before claiming test success.

---

## 2026-12-06 continuation — recursive procedure error-handler frame isolation

- Added `TestRecursiveProcedureActivationsKeepErrorHandlersIsolated` in commit `4622ce5a`.
- A three-level recursive procedure installs `On Error GoTo Failed` in every activation. Each activation raises its own error after the child returns; its own handler must run exactly once, proving that child unwind restores the parent's enabled handler.
- The outermost activation records error 723; all three handlers run and the procedure/execution frame state returns to baseline.
- Added `docs/DEVLOG_2026-12-06_RECURSIVE_ERROR_HANDLER_FRAMES.md` in commit `67cc15d5`.
- Validation pending: no local Go test execution is available. Recent Actions jobs have failed before runner allocation; inspect job steps and runner IDs rather than treating the conclusion alone as a source test failure.

---

## 2026-12-06 continuation — Property Get ByRef error flows through caller Resume Next

- Added `TestIndexedPropertyGetByRefAccessorErrorFlowsThroughResumeNext` in commit `01a3e2f7`.
- The indexed class Property Get mutates its ByRef index and then raises an unresolved-identifier error. Its caller uses `On Error Resume Next`, verifies the failed assignment does not overwrite the destination, captures a non-zero `Err.Number`, and continues after the property read.
- The test also asserts that completed ByRef writes remain visible and that handler, call-stack, and execute-depth state are cleaned up.
- Added `docs/DEVLOG_2026-12-06_PROPERTY_GET_BYREF_RESUME_NEXT.md` in commit `1ca0b0e8`.
- Validation pending: no local Go test was run. Check runner allocation and step logs before interpreting GitHub Actions results; no green test claim is permitted yet.

---

## 2026-12-06 continuation — caller named Resume preserves GoSub across callee error

- Added `TestCallerNamedResumePreservesGoSubFrameAcrossCalleeError` in commit `ffd8267b`.
- Scenario: caller enters a GoSub target, calls a nested VBA procedure, and receives an unhandled `Err.Raise` from that callee. The caller handler executes `Resume Recovery`; the recovery label executes `Return`, which must consume the caller's suspended GoSub return address exactly once.
- Assertions cover caller handler/recovery counts, skipped fault-tail statements, caller post-GoSub continuation, procedure/execution stack cleanup, Resume state cleanup, and Err public-property clearing.
- Added `docs/DEVLOG_2026-12-06_RESUME_LABEL_CALLER_GOSUB.md` in commit `cd1567d5`.
- Validation is pending: no local `go test` was run. Recent GitHub Actions runs have returned failed jobs without step details; do not mark this regression as passing until a usable run is available.

---

## 2026-12-06 continuation — named Resume restores nested GoSub return frames

- Added `TestResumeLabelRestoresNestedGoSubReturnFrames` in commit `7e3f7571`; the test covers a two-level GoSub call chain whose inner target raises an error and whose procedure handler executes `Resume Recovery`.
- The recovery label executes one `Return` to the inner GoSub continuation, then the outer `Return` to the original call site. Assertions verify each return frame is consumed exactly once, the failed inner tail is not executed, outer and caller continuations run, and all handler/call/execute/Resume state is cleared.
- Added `docs/DEVLOG_2026-12-06_RESUME_LABEL_NESTED_GOSUB.md` in commit `04b01c95`.
- Validation is pending: no local Go test run was performed, and recent Actions jobs have failed without step details. Do not claim this regression or the suite passed until usable CI output is available.

---

## 2026-12-06 continuation — caller Resume retries a nested call after callee-handler failure

- Added `TestCallerResumeRetriesCallAfterNestedHandlerRaisesError`; implementation/test commits: `25efd353`, `6b9ff3a5`, `eb8f9cd0`.
- Scenario: the caller invokes a callee with its own enabled handler. The callee's first error enters that handler; the handler raises a second explicit error while active. The caller catches that second error and executes plain `Resume`, which must retry the original procedure-call statement.
- The retry is checked end-to-end: the callee is invoked exactly twice; its Static local survives the retry and causes the second pass to take the non-failing recovery path; caller execution reaches the post-call continuation; the caller captured the second error's number (787), source, and description before Resume; all procedure/execution frames unwind and caller handler state is restored.
- This closes a gap between existing tests for caller Resume Next on nested failures and caller Resume retry on a direct nested call failure: it specifically covers a failure originating inside the callee's already-active error handler.
- Validation remains pending. GitHub Actions has returned failed jobs without step details in recent runs; do not claim execution success until a run supplies usable logs or a green result.

---

## 2026-12-06 continuation — nested active-handler propagation

- Added `TestOuterHandlerReceivesErrorRaisedByNestedActiveHandler` in commit `0b727a69`.
- Scenario: a leaf raises error 784; a middle procedure's enabled handler catches it; while that handler is active, it raises a second explicit error 785. The middle handler must not catch its own active-handler failure again. The caller's enabled, inactive handler must receive the second error.
- Assertions cover handler invocation counts, `Err.Number`, `Err.Source`, `Err.Description`, `Resume Next` continuation, and complete call/execution-frame unwinding.
- This directly follows the VBA rule that an error raised while a procedure's handler is active is returned to the caller; propagation continues until an enabled, inactive handler is found. References: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement and MS-VBAL §5.4.4: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/47b18690-3175-44d9-9de1-31629f0aacc7.
- Validation pending: the GitHub Actions runner has previously returned failed jobs without step details. Do not interpret this test as executed until a successful run or usable logs are available.

---

## 2026-12-06 continuation — GoTo -1 handler re-entry regression

- Added `TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError` in commit `b520bb4b`.
- The test exercises a procedure whose first error enters its handler, executes `On Error GoTo -1`, raises a second error before changing the handler label, and verifies that the same enabled handler is entered again. It also verifies the second Err.Number and successful `Resume Next` cleanup.
- This supplements the existing test that reconfigures a different handler after GoTo -1, distinguishing “reset active error state” from “disable handler” or “replace handler”.
- Normative references: MS-VBAL §5.4.4.1 On Error Statement and §5.4.4.2 Resume Statement; the latter specifies that Resume requires an active error and resets Err before resuming. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a and https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/00439540-cf97-451d-9f20-7856d4d98c9b.
- Validation is pending. GitHub Actions failures have not exposed step logs, so this regression has not been executed in CI or locally in this environment.

---

## 2026-12-06 correction — restore VBA On Error GoTo -1

- Microsoft MS-VBAL §5.4.4.1 explicitly includes `On Error GoTo -1` in the VBA grammar. The earlier removal was incorrect; restore and retain this feature.
- Runtime model: `GoTo -1` clears the active error condition and resets Err while leaving the procedure able to configure another handler; `GoTo 0` disables error handling. Do not conflate the two.
- Restored parser/AST/interpreter support in commits `127ddb02`, `d522067e`, `4db16371`; restored parser/runtime regressions in `ef2ff008` and `a4288504`.
- Added conformance coverage for installing a second handler after GoTo -1 in the current batch.
- Normative reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a
- The previous statement that GoTo -1 is VB.NET-only is superseded. CI remains non-actionable because failed jobs have no steps/logs; no successful test claim is permitted.

---

## 2026-12-06 continuation — enforce documented VBA On Error grammar

- Removed support for `On Error GoTo -1` from the VBA parser. Microsoft Office VBA documents only `On Error GoTo line`, `On Error Resume Next`, and `On Error GoTo 0`; `GoTo -1` is a Visual Basic .NET construct and must not be treated as a VBA reset mode.
- Removed the corresponding AST mode and interpreter branch. The parser now emits a syntax diagnostic for `On Error GoTo -1`.
- Replaced the prior parser acceptance tests with `TestParseOnErrorGoToMinusOneIsRejected` and removed the runtime test that exercised this non-VBA syntax.
- Commits: parser `f7466f8b`, AST `75d691c4`, interpreter `530258e6`, parser regression `78caa47e`, runtime test cleanup `08f6c893`.
- Confirmed the Err-clearing semantics from the preceding correction remain intact: every `On Error` statement clears public Err properties as specified by Microsoft Learn.
- Validation remains pending; Actions jobs have been failing without steps/logs. Do not report tests as passing.

---

## 2026-12-06 correction — retain VBA's automatic Err clearing semantics

- The preceding experiment that removed `Err.Clear` behavior from `On Error` was incorrect and has been reverted. Microsoft VBA documentation explicitly states that the Err object's properties are automatically cleared by any `On Error` statement, any `Resume` form, and `Exit Sub/Function/Property` in an error handler.
- Restored the original runtime behavior and the regression `TestErrStateClearsOnOnErrorStatement`. The experiment commits `2a8300ce` and `d55c1e1c` are superseded by `8a594eae` and `d54f2d92`.
- References: Microsoft Learn, “Clear method (Visual Basic for Applications)” and “On Error statement (VBA)”.
- Latest CI remains non-actionable: jobs fail without step summaries or logs. No local Go test execution is available; compilation and tests remain unverified.
- Next work should follow documented VBA behavior and prioritize substantive coverage of handler re-entry, nested procedure propagation, and repeated Resume faults.

---

## 2026-12-06 continuation — preserve Err metadata across On Error mode changes

- Corrected `On Error` execution semantics: changing or disabling the current procedure's error-handling policy no longer calls `Err.Clear` or discards the public `Err` metadata. `On Error` configures handling; `Err.Clear` remains the explicit public-state reset, while successful Resume / handler-exit lifecycle retains its separately implemented cleanup behavior.
- Replaced the prior test that encoded implicit clearing with `TestOnErrorStatementPreservesErrState`, covering both `On Error GoTo 0` and switching back to `On Error Resume Next`. It also checks that `Error()`'s last-raised description remains available.
- Implementation commits: `2a8300ce` (runtime semantics), `d55c1e1c` (regression test).
- Validation is pending; GitHub Actions has repeatedly failed with jobs lacking step data/logs. Do not claim compilation or tests passed until actionable runner output is available.
- Next: audit procedure-exit and nested-handler Err clearing against the VBA lifecycle, add end-to-end coverage for error-state visibility across caller/callee boundaries, then continue Resume retry/re-raise coverage.

---

## 2026-12-06 follow-up — repair helper formatting and verify Resume handoff

- Follow-up commit `1c8a381b` corrects the generated source formatting for `cloneStatementSlice`; the helper is now ordinary Go source with real line breaks.
- Re-inspected `context.go`: nested Resume recovery stores independent copies of both `nestedContinuation.remaining` and `nestedContinuation.retry`.
- The regression test source is present and checks backing-array isolation plus preservation of untouched AST node identity.
- The preceding source-writing batch introduced a malformed literal-escape comment/helper block in `execution_frame.go`; it has been corrected in `1c8a381b`. Treat the earlier intermediate commit as superseded.
- CI has not yet produced actionable logs. No claim of successful compilation or tests until a runner provides step results.

---

## 2026-12-06 continuation — isolate nested Resume statement slices

- Added `cloneStatementSlice` as the shared helper for copying statement-slice backing arrays in execution-frame construction and suspended GoSub frame snapshots. AST nodes remain shared intentionally; execution treats parsed nodes as immutable, while mutable slice storage is isolated.
- Updated nested Resume error-handler handoff to copy `remaining` and `retry` statement slices when storing them in procedure recovery state. This prevents a continuation payload and active recovery state from sharing mutable slice storage.
- Added `TestCloneStatementSliceIsolatesBackingArray` to assert replacement in the clone cannot change the source slice while untouched AST node identity is preserved.
- Source audit confirmed GoSub frame stacks use `cloneGoSubReturnFrames` at cursor import/export and Resume handoff boundaries.
- Validation remains pending: GitHub Actions jobs have repeatedly failed before exposing steps/logs; no local Go toolchain execution is available here. Do not claim tests pass.

---

## 2026-12-06 continuation — deep-copy GoSub frame snapshots

- Latest implementation commits: `38a1c236`, `ef54df0c`, `0ce020ae`.
- `cloneGoSubReturnFrames` now isolates each suspended frame's statement slice, label map, and PC. The helper is used across execution-frame construction and all explicit GoSub cursor / Resume / nested-continuation handoffs.
- Regression: `TestCloneGoSubReturnFramesIsolatesSnapshots`.
- CI run `47621767573` remains uninformative: Go and Windows jobs have no step list or logs. Do not claim tests passed.
- Next: inspect remaining frame-sharing paths outside the explicit GoSub stack copies; restore actionable CI, run focused tests, gofmt, `go test ./...`, `go vet ./...`, and Windows Automation.
- Keep the product boundary: implement the VBA language runtime only; Office integration remains a future adapter to the user's existing Go Office kernel.

---

## 2026-12-06 continuation — panic-safe GoSub cursor regression added

- Latest code commits: `4769098d` updates two stale `loopContinuation` test callbacks to the explicit cursor signature; `ca11cefd` adds panic-unwind coverage.
- New test `TestGoSubCursorSurvivesPanicDuringContinuationExecution` uses a registered builtin that panics after a GoSub jump. It verifies the execution defer writes the suspended GoSub frames back to the cursor and restores `executeDepth`; a subsequent explicit Return execution consumes only the worker frame and preserves the older caller frame.
- CI run `47621420715`: Go 1.23 and Windows Automation jobs failed with no step data or per-job logs. Run-level log retrieval did not yield diagnostics. Do not report test success.
- Next: search remaining interpreter tests for stale loop-continuation callback signatures, then obtain a working runner and execute focused tests, `gofmt`, `go test ./...`, `go vet ./...`, and Windows Automation.
- Maintain the architecture boundary: GoVBA is the VBA runtime; Office integration remains a future Host Adapter to the user's existing Go Office kernel.

---

## 2026-12-06 continuation — direct loop exits fixed; repeated For Each retry added

- Latest code/test commits: `7ca4066b` (clear loop-owned cursor on direct Exit For / Exit Do), `483412cf` (repeated Resume faults inside a For Each GoSub target), `fe0fb7af` (normalize indentation), and `be24ed5f` (direct loop-exit cleanup regressions).
- Direct Exit For in both For and For Each now clears the cursor owned by that loop body. Direct Exit Do in the resumable Do body path does the same. This matches the existing resumed Exit For / Exit Do cleanup behavior.
- New regression `TestForEachGoSubResumeRetriesTwiceWithoutRestartingEnumerator` drives two faults at the same GoSub target statement, re-enters the handler, repairs the divisor, and verifies the For Each enumerator is created exactly once, every item is visited once, GoSub Return and caller continuation complete exactly once, and execution/handler frames are clean.
- New `TestDirectLoopExitDiscardsLoopOwnedGoSubFrames` covers direct Exit For for For / For Each and direct Exit Do for Do.
- CI run `47621045732` for `be24ed5f` failed before steps started: both jobs have `steps=[]`, `runner_id=0`, and empty runner identity. This is a runner infrastructure failure; it provides no compile or test result. No local tests could be run here. Do not report validation as passed.
- Next: restore a functioning runner; run focused interpreter tests, `gofmt`, full `go test ./...`, `go vet ./...`, and Windows Automation. Then continue cursor cleanup on replay errors and panic unwinding.
- Keep the architecture boundary: VBA runtime only; future Office integration is through a Host Adapter to the user's existing Go Office kernel.

---

## 2026-12-06 continuation — loop cursor ownership refined, validation blocked

- Latest code commit: `f4773a3b` (loop executors initialize scoped cursors); preceding implementation commits include `f782cf85` (For/For Each pass the callback cursor through iteration replay) and `83f6fc90` (clear loop-owned frames on resumed loop exit).
- Each loop executor owns a cursor for its own body stream. For / For Each iteration callbacks now accept the current cursor explicitly; after replay they pass that same updated cursor into the next iteration/item. This avoids the stale-captured-cursor bug where a successful Return in a resumed worker was invisible to the next iteration.
- For Each retains the original enumerator closure across Resume. It does not re-evaluate the collection or restart enumeration.
- Resumed Exit For / Exit Do clears the cursor belonging to the abandoned loop-body stream. Ordinary `Execute` still creates a fresh empty cursor; do not reintroduce context-wide pending-frame or active-cursor state.
- Existing regression coverage includes `TestResumeNextInsideGoSubNestedInForPreservesBothContinuations`, `TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator`, `TestResumeNextInsideGoSubNestedInDoWhilePreservesBothContinuations`, and nested GoSub Exit For / Exit Do cases.
- Latest CI run `47620513812` for `f4773a3b`: both Go 1.23 and Windows Automation jobs failed immediately and returned `steps=null` / `logs_url=null`. No usable test diagnostics exist. No local test run was possible in this execution environment; do not claim test success.
- Next: restore actionable CI logs or another runner, run focused tests and full test/vet suites, then add repeated Resume-fault coverage for For Each and verify cursor cleanup on replay errors and panic unwinding.
- Architecture constraint remains: GoVBA implements the VBA language runtime; Office integration is a later Host Adapter to the user's existing Go Office kernel.

---

## 2026-12-06 continuation — GoSub cursor refactor landed, validation pending

- The ambient `pendingGoSubFrames` handoff has been removed. `resumeExecutionState` no longer stores pending frames, and `gosub_continuation_scope.go` has been deleted.
- `goSubFrameCursor` is an explicit mutable object passed only through the loop-recovery continuation chain. `executeWithGoSubFrames` seeds the intended execution frame from the cursor and writes back the remaining return stack on every exit.
- `pushLoopContinuation` shares the cursor across nested callbacks. For / For Each continuation replay and Do / While body and condition retry paths now receive the same cursor. This is required so a nested Return cannot leave an outer continuation holding an obsolete frame snapshot.
- Procedure exits clear frames owned by the exiting procedure frame; resumed loop exits clear frames owned by the abandoned loop-body stream.
- New tests: `TestUnrelatedExecuteCannotConsumeSuspendedGoSubFrames` proves an ordinary Execute sees Return without GoSub even while a separate cursor holds frames; `TestNestedLoopContinuationsShareUpdatedGoSubCursor` proves an inner Return updates the cursor observed by the outer continuation.
- Latest CI run: `47619627605`; Go 1.23 and Windows Automation jobs both failed with `steps=null` and `logs_url=null`. No compiler or test diagnostics are available. Treat the refactor as committed but unverified.
- Next: get actionable CI output, run focused interpreter tests and full Go 1.23 test/vet suites, and extend regression coverage for cursor preservation on Exit For / Exit Do, repeated replay faults, and panic/error cleanup.
- Do not restore ambient state as a shortcut. Keep GoSub frames bound to their owning statement stream and explicitly passed through the intended continuation.
- Architecture constraint remains: GoVBA implements the VBA language runtime; Office integration is a later Host Adapter to the user's existing Go Office kernel.

---

## 2026-12-06 continuation — explicit GoSub frame handoff is next

- Latest regression: `TestResumeRetryReentersHandlerInsideGoSubAndReturnsOnce`, commit `df36909c`. It retries a failing statement twice inside a GoSub target, re-enters the same procedure handler, repairs the input, then verifies exact-once worker tail / Return / caller continuation and no stale handler, call-stack, or Resume state.
- Latest CI run observed during this handoff: `47618449903`; both Go 1.23 jobs failed, but each job reports `steps=null` and `logs_url=null`. Treat all recent interpreter regressions as committed but not test-verified.
- Code audit: `executionFrame` owns its statement stream, labels, PC and GoSub stack. However, `resumeExecutionState.pendingGoSubFrames` is still ambient context state; `Execute` consumes it on entry via `takePendingGoSubFrames`. The loop-recovery path temporarily installs it through `withPendingGoSubFrames` before invoking a continuation closure. This is an implicit handoff: the next Execute reached inside that closure is expected to be the intended continuation executor.
- Do not convert the frames to a process-global stack. Their PCs and label maps are tied to an owning statement stream. Do not remove the current mechanism until all replay paths carry explicit frame arguments.
- Next implementation batch: change the loop continuation callback contract to accept the suspended `[]goSubReturnFrame`; add an internal `executeWithGoSubFrames(statements, inheritedFrames)` entry point; route only the intended continuation replay through it; leave ordinary nested `Execute` calls isolated. Then remove `pendingGoSubFrames` / `takePendingGoSubFrames` / `withPendingGoSubFrames` if no remaining call sites need them.
- Required regressions: nested GoSub + Resume Next in For/For Each/Do; repeated Resume retry; a nested unrelated Execute before the continuation executor; error during replay; early exit via Exit Do/Exit For/Exit Sub/Exit Function; exact cleanup on success and failure.
- Progress metric: current plan has 1,143 completed and 701 open tasks before this new section (61.98%). Recompute after task additions; this is registered-task completion, not VBA compatibility percentage.
- Architecture constraint remains: GoVBA owns the VBA language runtime. Office integration is a later Host Adapter to the user's existing Go Office kernel; do not reimplement the Office document engine.

---

## 2026-12-06 continuation — repeated Resume retry inside GoSub

- Added `TestResumeRetryReentersHandlerInsideGoSubAndReturnsOnce` in `internal/interpreter/gosub_resume_retry_reentry_test.go` (test commit `df36909c15a6b4839d56507f66a3fd5a04ff061b`).
- A GoSub target faults on division by zero. The first handler retries the same statement without changing the divisor, forcing a second error and handler re-entry; the second handler repairs the divisor and retries successfully.
- Assertions verify exactly two handler entries, one execution of the target tail, exactly one GoSub return/caller continuation, correct result, and no leaked procedure or Resume/GoSub state.
- This regression is committed but not confirmed by a successful CI execution; current workflow jobs do not expose usable step logs.

---

## 2026-12-06 continuation — Resume Next followed by nested GoSub Exit Do

- Added `TestResumeNextThenExitDoFromNestedGoSubTargetUnwindsBothFrames` in `internal/interpreter/gosub_resume_next_nested_exit_do_test.go` (test commit `5a8d5d9c666bee8eb73bdb7311cca203f012cfa0`).
- The regression mirrors the nested GoSub/Resume Next/Exit For scenario with a Do While loop. It verifies the resumed inner target can exit the enclosing Do, both GoSub Return paths and their tails are abandoned, code after the loop and in the caller runs, and handler/procedure/Resume/loop/GoSub state is clean.
- The regression is committed; CI execution and logs are not yet available for confirmation.

---

## 2026-12-06 continuation — Resume Next followed by nested GoSub Exit For

- Added `TestResumeNextThenExitForFromNestedGoSubTargetUnwindsBothFrames` in `internal/interpreter/gosub_resume_next_nested_exit_for_test.go` (test commit `4dc0bc7a24b135330a94807ccf5142b2b42d8afe`).
- The procedure enters a For Each loop, calls an outer GoSub which calls an inner GoSub, raises an error in the inner target, resumes with Resume Next, and then exits the enclosing For Each from the resumed inner target.
- Assertions cover resumed-statement execution, abandonment of both GoSub Return paths, skipping post-call continuations, post-loop/caller execution, cleared handler state, no leaked procedure frames, and no stale Resume/loop/GoSub continuation state.
- This is a committed regression; execution is pending an allocated runner with retrievable logs.

---

## 2026-12-06 continuation — loop exits from nested GoSub targets

- Added `TestExitDoFromNestedGoSubTargetsUnwindsBothReturnFrames` (`c93f22b22a8c646f4c8c27b3856096d2345f8e52`) and `TestExitForFromNestedGoSubTargetsUnwindsBothReturnFrames` (`e7f97dd4c1bc972ec70ff32b776589b64c31d14f`).
- Each test enters an outer GoSub target, enters an inner GoSub target, then exits the enclosing Do While / For Each from the inner target. Assertions check both GoSub tails and Return statements are skipped, post-call continuations are abandoned, post-loop and caller code execute, and procedure frames are cleaned up.
- These tests extend single-level GoSub Exit Do/Exit For coverage to two simultaneously suspended GoSub return frames. CI validation is pending actual runner logs.

---

## 2026-12-06 continuation — Exit Do from GoSub target

- Added `TestExitDoInsideGoSubUnwindsDoWhileAndSkipsReturn` in `internal/interpreter/gosub_exit_do_while_test.go` (test commit `33c672d8812a729a4e3be460197bf9b7a62cb585`).
- The test issues Exit Do from a GoSub target inside Do While and checks the loop exits after one iteration, the GoSub tail/Return and post-call statement are skipped, post-loop and caller statements execute, and procedure frames are restored.
- Together with the preceding Exit For regression, this extends coverage of both structured loop-exit statements across an intra-procedure GoSub transfer. CI execution remains unverified until a runner provides usable logs.

---

## 2026-12-06 continuation — Exit For from GoSub target

- Added `TestExitForInsideGoSubUnwindsForEachAndSkipsReturn` in `internal/interpreter/gosub_exit_for_foreach_test.go` (test commit `7062542438aecfe23ec8583ed32a42d1ece36570`).
- The test exercises `Exit For` from a GoSub target while a For Each is active. It checks the enumerator loop is exited, GoSub tail/Return and post-GoSub statements are skipped, post-loop code and caller code execute, and procedure frames are cleaned up.
- This specifically checks that a same-procedure loop-exit transfer also discards the suspended GoSub return address. Validation remains pending an allocated CI runner.

---

## 2026-12-06 continuation — Exit Do / Exit For across nested With and loop scopes

- Added `TestExitDoInsideNestedWithForEachRestoresReceiversAndEnumerator` and `TestExitForInsideNestedWithAndForEachExitsNearestFor`.
- Coverage distinguishes exiting an inner Do versus the nearest counted For while both are nested in With scopes and an outer For Each. Assertions cover receiver cleanup, enumerator preservation, iteration counts, and post-loop execution.
- Test commits: `89a65e020cdcbab77c6dd179a2b7b1f92eae6ba0`, `481c18ba4b3d2d2d0a9b1d881e586dfdec7b7c38`; devlog recorded separately.
- Validation is pending an allocated Actions runner; no passing test result is claimed.

---

## 2026-12-06 continuation — Exit Do inside nested With in For Each

- Added `TestExitDoInsideNestedWithForEachRestoresReceiversAndEnumerator` (`89a65e020cdcbab77c6dd179a2b7b1f92eae6ba0`).
- The test exits an inner Do from two nested With scopes inside a For Each body; it checks both receiver stacks unwind, the outer enumerator continues through all items exactly once, and following code executes.
- CI validation is pending; latest Actions runs still fail before runner allocation and provide no test logs.

---

## 2026-12-06 continuation — Exit Function with active GoSub/For Each continuation

- Added `TestExitFunctionFromErrorHandlerUnwindsGoSubInsideForEach`, complementing the Exit Sub regression with Function return-value preservation.
- It asserts the assigned Function result survives Exit Function in the handler; suspended GoSub/Return and For Each continuations are abandoned; caller execution resumes; no handler/call frame leaks remain.
- Test commit: `3e5d8a88a33c903dbf10ca015e033ef7774c449f`; devlog commit recorded separately.
- CI remains unverified until a runner actually executes the Go 1.23 jobs; recent Actions failures still provide no usable test logs.

---

## 2026-12-06 continuation — Exit Sub unwinds GoSub and loop continuations

- Added source-level regression `TestExitSubFromErrorHandlerUnwindsGoSubInsideForEach`: a trappable error raised in a GoSub target inside For Each is handled by the procedure handler, which exits the Sub.
- The test asserts the GoSub tail, post-GoSub body, next enumerator item, and post-loop statement are skipped; the caller continues under its own Resume Next policy; and handler/call/execution state is restored.
- Test commit: `6373844683a128d02eee9a42e075ebbaae81a97e`; devlog commit: `9f66a15519878b2b64d1ed6af58f2e10392df0f2`.
- Validation is pending. The prior Actions run `47617113885` failed before runner allocation (`runner_id=0`, `steps=[]`) for both Go 1.23 jobs. Inspect the new commit's run before claiming any test result.

---

## 2026-12-06 compatibility correction — normative On Error GoTo -1

- Important correction: MS-VBAL §5.4.4.1 explicitly includes `On Error GoTo -1` in its grammar. The earlier statement rejecting it was incorrect; do not reintroduce that rejection.
- Current implementation restores AST `OnErrorReset`, parser support, and interpreter reset of Err/active-handler state while preserving the configured error policy. `On Error GoTo 0` disables the policy and remains distinct.
- Regression tests distinguish the forms and verify a configured handler handles a later error after -1. Standard runtime error 3 (`Return without GoSub`) is now catalogued and returned by the interpreter.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a
- CI still requires a real runner execution; current recent jobs have failed before runner allocation.

---

## 2026-12-06 continuation — GoSub error recovery

- Regression tests now exercise `Err.Raise` inside a GoSub target with `On Error GoTo Handler` / `Resume Next`, verifying that execution continues in the subroutine and the original caller continuation is retained.
- Nested GoSub variant verifies both nested return addresses survive error-handler execution.
- Test commit: `ff494bde8351f92316dd125aaf118e5593ef7d36`.
- Next: inspect whether GoSub labels and Return are constrained to procedure scope, then verify On Error GoTo -1 and Err.Clear behavior against VBA semantics. CI runner allocation remains unresolved; do not claim test success.

---

## 2026-12-06 continuation — numeric recovery and GoSub/Return

- Numeric label integration now has tests for `GoTo 100`, `On Error GoTo 900`, and `Resume 200`.
- Completed GoSub/Return language path: lexer keywords, parser methods, AST dispatch, execution signals, and local LIFO return stack. Nested GoSub calls and Return-without-GoSub are covered.
- Key implementation commits: `348c0feb0c7d65769ecc82009196ebf0b06b6660`, `f90f4f5cfc6eb72cbfb9528e28d66de5af71782f`, `483897073e4daa54a422a8cbd48c57e0650e5694`; nested stack test `4e62494d157e0e87c8ad4f7db85ff2d49d0af44f`.
- CI has not executed tests because Actions jobs terminate before runner allocation (`runner_id=0`, no steps). Do not report tests as passing.
- Devlog: `docs/DEVLOG_2026-12-06_NUMERIC_ERL.md`.

---

## 2026-12-06 continuation — numeric line labels and Erl

- Important correction: the earlier Err.Erl implementation used physical source line numbers. It has now been replaced with VBA numeric line-label semantics.
- AST: `LabelStatement.NumericLine`; `NodeBase.ErlLine` plus `ErlLineNode`.
- Parser: supports `10 Print`, `20: x = 1`, and standalone numeric labels; propagates effective line metadata into nested blocks and inline If statements.
- Interpreter: reads the failed statement's numeric `ErlLine`; no numeric label means 0. Nested continuation errors preserve the originating inner line.
- Tests added for parsing, numeric `GoTo`, numeric `On Error GoTo`, numeric `Resume`, nested inheritance, nested numeric override, and unnumbered code.
- Devlog: `docs/DEVLOG_2026-12-06_NUMERIC_ERL.md`. CI still needs a real runner execution; do not claim tests pass based on runner-allocation failures.

---

## 2026-12-06 continuation — Err.Erl source-line tracking

- Added read-only `Err.Erl`; execution records the source line of the failing statement.
- `Err.Clear` clears Erl. Synthetic/source-less errors report 0.
- `resumeContinuationError` carries the original nested failing line through outer execution loops so nested faults retain their real line.
- Added `err_object_test.go` coverage for line 3, `Err.Clear`, source-less errors, and nested If fault-line preservation (follow-up commit `468a475`).
- Commits: `47c4545`, `3572944`, `381436f`, `d5213cb`, `35586c7`; devlog: `docs/DEVLOG_2026-12-06_ERR_ERL.md`.
- CI verification is pending; do not claim tests pass until a runner actually executes them.

---

## 2026-12-06 continuation — expanded built-in VBA error catalog

- Expanded `runtime.VBAErrorCatalog` with 18 Microsoft-documented trappable error definitions missing from the existing common subset.
- Added runtime definition assertions plus interpreter coverage for `Error(number)` and `Err.Raise` catalog descriptions.
- Commits: `11a9502c7ffa68d6e05e33c5d0d3bf76b79e47f4`, `ae41a8a8ee71bcda25625c6c5e89387b1e952212`, `94684215463b9c0a2299f802f543350f57a7e508`; devlog: `docs/DEVLOG_2026-12-06_ERROR_CATALOG.md`.
- Verification is pending a functioning Actions runner. Prior failures showed `runner_id=0` and empty steps; do not report tests as passing.

---

## 2026-12-06 continuation — repeated Resume retry fault recovery

- Added `internal/interpreter/resume_retry_reentry_test.go` covering a failing statement retried by `Resume`, a second failure that re-enters the same procedure handler, and a second `Resume` after repairing the cause.
- Assertions check exactly two handler invocations, quotient/result = 5, handler deactivation, and no stale continuation/retry/loop recovery state.
- Commit: `512edeb46bebeff04e332a93d24a591561e744c8`; devlog: `docs/DEVLOG_2026-12-06_RESUME_RETRY_REENTRY.md`.
- Verification remains pending. Actions has repeatedly failed before runner allocation (`runner_id=0`, empty steps); do not report the regression as passing.

---

## 2026-12-06 continuation — With + For Each control-flow coverage

- Added `internal/interpreter/with_foreach_control_test.go` with two source-level regressions: Exit For inside With/For Each, and nested With inside For Each with repeated Resume Next recovery.
- The Exit For test checks that enumeration stops after the second item, the following statement executes, and the With receiver stack is empty.
- The nested-recovery test checks that both nested receivers are restored correctly on each resumed tail and that the enumerator factory is called once.
- Commit: `820a3b035b0ea49ed9a88e77b5c3517d5e5faf6c`; development log: `docs/DEVLOG_2026-12-06_WITH_FOREACH_CONTROL.md`.
- Verification is pending. The previous Actions retry failed with runner_id=0 and no steps, so it did not execute Go tests.

---



## 2026-12-06 continuation — integration coverage for pure `[in]` ByRef isolation

- Added `TestNativeIDispatchInvokeFixtureDoesNotPublishPureInByRefMutation` to exercise the full native IDispatch fixture path rather than only constructing DISPPARAMS directly.
- The fixture deliberately mutates the native `VARIANT*` cell during a successful Invoke. The caller reference must receive zero writes and retain its original value, proving that input-only scratch mutation is not published after the call.
- Audited existing failed-HRESULT fixture coverage: the suite already checks BSTR, VARIANT, and SAFEARRAY `[out]` publication on failure, combined Invoke/writeback errors, and release of dispatch/BSTR/SAFEARRAY outputs when caller writeback fails. No duplicate tests or policy change were added for those cases.
- The remaining validation gap is execution on Windows/amd64; recent Actions runs have returned failed jobs without usable step logs.


## 2026-12-06 continuation — honor `[in]` direction during native ByRef publication

- Native ByRef marshalling now precomputes output capability per normalized caller-reference identity. Explicit `[in]` arguments do not attach a caller writeback callback; `[out]` and `[in,out]` aliases enable one callback for their shared native cell.
- This is identity-based rather than parameter-order-based: an `[in]` alias appearing before an `[out]` alias still shares one cell and publishes exactly once. A pure `[in]` reference can be modified in native scratch storage without changing the caller's VBA variable.
- Added `TestBuildNativeDISPPARAMSPureInByRefDoesNotWriteBack` and `TestBuildNativeDISPPARAMSAliasedInAndOutWritesBackOnceRegardlessOfOrder`.
- Existing `IDispatch::Invoke` flow still attempts ByRef synchronization on failed HRESULTs, then joins the invoke and synchronization errors. This behavior was audited but intentionally left unchanged pending a documented compatibility policy and targeted HRESULT/output fixtures.
- Windows/amd64 execution remains unverified until actionable CI logs or a local Windows runner are available.


## 2026-12-06 continuation — native ByRef alias identity matches the shared dispatch binding contract

- Native DISPPARAMS construction previously recognized aliases only when a `DispatchReference` implemented `DispatchReferenceIdentity`. A comparable reference object without that optional interface was treated as a distinct caller variable, even when the exact same reference object occupied multiple argument slots.
- Reused the platform-neutral `dispatchReferenceIdentity` keying contract in native parameter construction. Explicit identities remain supported; comparable reference objects now fall back to their own stable object identity; nil or non-comparable identity implementations fail early instead of silently losing aliasing.
- The same normalized key is now used for the pre-Invoke input snapshot, [out]/[in,out] alias initialization, and native-cell reuse, preventing those phases from disagreeing about whether two arguments alias.
- Added `TestBuildNativeDISPPARAMSUsesComparableReferenceAsAliasIdentity`: `[out]` first and `[in,out]` second share one native VARIANT cell, the caller is read once, and the shared cell is written back once.
- No local Windows test was executed. Check the Actions run for commit `5d92b4bc`; do not claim test success without usable logs or a Windows amd64 run.


## 2026-12-06 continuation — retry only failed caller references after partial ByRef synchronization

- Added `TestNativeDISPPARAMSSyncRetriesOnlyFailedByRefReference` with two independent `VT_VARIANT|VT_BYREF` arguments. The first caller writeback succeeds; the second is configured to fail once.
- The first `SyncByReferences` pass must return the second writeback error while preserving the first published value and leaving the second caller value unchanged.
- A second pass must skip the already completed first reference and retry only the second. The regression asserts write-attempt counts `(1,1)` after the first pass and `(1,2)` after retry, and verifies both final values.
- This exercises call-level partial progress without pretending that arbitrary external caller writers can be made globally atomic. Per-reference completion is the recovery boundary.
- Windows/amd64 execution remains unverified pending actionable CI logs.


## 2026-12-06 continuation — successful ByRef synchronization is idempotent

- Added a completion latch to `NativeAutomationByRefArgument.Sync`. After both the shared AutomationReferenceCell and any original storage writer have accepted the output, subsequent Sync calls return without decoding native storage or publishing the same result again.
- This closes a lifecycle gap for non-dispatch values, especially `VT_VARIANT` and `SAFEARRAY(VARIANT)` graphs: unlike the dispatch-specific path, a repeated successful Sync previously could decode the same native graph again and acquire duplicate interface references.
- Failed writeback remains retryable: the completion latch is set only after all publication steps succeed, while the pending decoded value and cell-written marker remain intact on failure.
- Added `TestNativeAutomationByRefSyncIsIdempotentAfterSuccessfulWriteback`, asserting two SyncByReferences calls produce exactly one caller write.
- Windows/amd64 execution remains unverified until CI provides usable job logs or a local Windows runner.


## 2026-12-06 continuation — reject incompatible native types for aliased ByRef variables

- Dispatch parameter construction now validates the native VARTYPE every time an aliased caller reference reuses an existing native ByRef cell.
- A single VBA storage location cannot safely be represented by one native cell with conflicting declared Automation types. Previously, the later argument silently inherited the first cell's VARTYPE while its formal declaration could differ.
- Added TestBuildNativeDISPPARAMSRejectsAliasedByRefTypeMismatch to cover a shared caller reference passed once as VT_I4 and once as VT_BSTR; construction must fail before Invoke rather than emit contradictory DISPPARAMS metadata.
- The partially constructed scope remains responsible for already allocated native resources and is explicitly closed in the regression test.
- Windows/amd64 test execution is pending actionable Actions logs.


## 2026-12-06 continuation — nested COM graph cleanup retry is per-reference idempotent

- Added TestCleanupDecodedNestedGraphRetriesOnlyFailedCOMRelease. A nested object graph contains an IDispatch whose Release succeeds and an IUnknown whose Release vtable entry is temporarily unavailable.
- The first cleanup must release the dispatch, retain the failed unknown reference in the resource scope, and report the failure. After restoring the unknown Release entry, scope retry must release only that remaining reference; it must not double-release the already closed dispatch.
- This validates recursive cleanup plus retry of the original object graph as an idempotent operation at each wrapper boundary.
- Windows/amd64 execution remains unverified until Actions exposes actionable job logs.


## 2026-12-06 continuation — preserve Invoke-result SAFEARRAY ownership on partial decode failure

- Audited automationValueFromNativeSafeArray: its local wrapper is a non-owning view over the SAFEARRAY pointer held by the containing native result VARIANT. It must never destroy that source array during element-copy or decode failure; the outer VARIANT remains the sole destruction owner.
- Added TestAutomationValueFromNativeSafeArrayPartialDecodeFailureKeepsSourceOwnedByVariant. It decodes one valid element, forces the second element to an unsupported VARTYPE, verifies both temporary output VARIANTs are cleared, and asserts SafeArrayDestroy is not called.
- This protects the distinction between temporary element VARIANT ownership and the containing SAFEARRAY ownership. Windows/amd64 execution is still pending usable CI logs.


## 2026-12-06 continuation — prevent SAFEARRAY transfer during active element reads

- Added TestNativeAutomationSafeArrayElementSerializesAgainstTransfer. The test blocks an injected SafeArrayGetElement, races TransferToVariant, and asserts ownership is not transferred until the native read and temporary VARIANT cleanup complete.
- The test registers the SAFEARRAY with an AutomationResourceScope and verifies the transferred pointer is returned to the caller while later scope cleanup does not destroy the transferred array.
- The test uses the existing closeMu contract shared by ElementWithScope, Len, Pointer, Close, and TransferToVariant.
- Verification is pending a usable Windows/amd64 Actions runner. The injected API seam checks ownership ordering, not Office/COM end-to-end behavior.
- Next: audit the native Invoke result decoder's unowned SAFEARRAY wrapper and ensure the outer result VARIANT remains the sole destruction owner through all element copies; add a failure-path test proving partially decoded element graphs are released without destroying the source SAFEARRAY prematurely.


## 2026-12-06 continuation — serialize SAFEARRAY reads with close/transfer

- Extended `closeMu` protection to `Pointer`, `Len`, and `ElementWithScope`. Element access holds the owner lock across descriptor/bounds reads, `SafeArrayGetElement`, decoding, and temporary VARIANT cleanup registration, preventing Close or transfer from invalidating the descriptor mid-read.
- Added `TestNativeAutomationSafeArrayElementSerializesAgainstClose`: the injected element read blocks while another goroutine calls Close; destruction must wait until the read completes and then run exactly once.
- Validation remains pending until Windows/amd64 Actions provides actionable job logs. The test uses injected API seams and is not real OLE Automation integration testing.
- Next: audit lock ordering with resource-scope callbacks and nested SAFEARRAY decoding; consider a lease/ref-count model if reentrant same-array access is required from callbacks.


## 2026-12-06 continuation — serialize SAFEARRAY destruction

- Added a dedicated `closeMu` to `NativeAutomationSafeArray`. `Close` now serializes the full temporary-cleanup retry and `SafeArrayDestroy` attempt, preventing concurrent explicit and scope-driven cleanup from destroying the same native pointer twice.
- `TransferToVariant` shares the same lock, so ownership transfer cannot race a close attempt.
- Added `TestNativeAutomationSafeArrayConcurrentCloseDestroysOnce`, which blocks the first injected destroy call while a second Close runs and asserts exactly one native destruction.
- Source/test commits are recorded by the GitHub update operations for this continuation. The test is Windows/amd64 build-tagged and has not been executed locally; recent Actions failures with missing job steps/logs remain inconclusive.
- Next: extend the same synchronization contract to SAFEARRAY operations that read or copy elements while Close/TransferToVariant is in flight, then run the Windows native Automation suite on a runner with usable logs.


## 2026-12-06 continuation — retry-safe VARIANT cleanup

- Fixed a partial-cleanup retry bug in `NativeAutomationVariantArgBuffer.Clear`: it now tracks initialization/ownership per slot, marks each slot cleared only after a successful `VariantClear`, and retries only slots whose clear call failed. This prevents a later retry from clearing already-released BSTR/SAFEARRAY/COM payloads a second time.
- Added the `variantClearCall` seam and routed scalar `NativeAutomationVariantArg.Clear` through it. Added Windows/amd64 tests for a failed scalar clear followed by success, and for a three-slot buffer where the middle clear fails once; the second pass must call VariantClear only for that middle slot.
- Code commits: `ca22cec0` (per-slot retry state), `6e7c59e6` (clear-call seam), `4543c41a` (buffer retry regression test), `f1a51bb4` (scalar retry test).
- Workflow runs `47596424818`, `47596446556`, `47596464211`, and `47596503951` all report failure in both Go 1.23 jobs. Although the run metadata exposes a logs URL, the jobs endpoint still returns `steps=null` and `logs_url=null`; no actionable test output is available. No local Windows amd64 test was run. Treat this batch as unverified, not as a code-test failure or a pass.
- Remaining lifecycle concern: a failed `VariantClear` for a stack-local VARIANT produced by SAFEARRAY element retrieval or temporary SAFEARRAY insertion currently has no durable owner to retry cleanup. Next work should give those temporary VARIANTs explicit resource-scope ownership or another durable cleanup owner, then test clear-failure retry without double-clearing successful slots.
- Also still open: confirm zero-element SAFEARRAY representation against Windows API/VBA semantics before changing portable array semantics. GoVBA remains a VBA runtime; Office integration stays in an adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — SAFEARRAY bounds and element-read failure handling

- Centralized native SAFEARRAY descriptor inspection in `readNativeSafeArrayBounds`. It checks null pointers, zero dimensions, each `SafeArrayGetLBound` / `SafeArrayGetUBound` HRESULT, inverted bounds, and restores the portable model's dimension order. `Len` and `Element` now share this path; `Element` reports descriptor errors rather than collapsing them into a generic out-of-range result.
- Added narrow injectable call seams for dimension, lower/upper-bound, and element reads. A failed `SafeArrayGetElement` returns its HRESULT without calling `VariantClear` on an output VARIANT that was never successfully initialized.
- Added `nativeSafeArrayBounds` to validate both lower and upper bounds against Windows LONG and element counts against ULONG before calling `SafeArrayCreate`. This closes a prior gap where an in-range lower bound plus an out-of-range upper bound could overflow the Windows representation.
- Added Windows/amd64 tests for dimension reversal, count calculation, lower/upper-bound HRESULT failures, inverted bounds, zero-rank descriptors, failed element reads, and native LONG conversion.
- Code commits: `523c686f` (shared bounds/read path), `bfb7608d` (array count type alignment), `5441a352` (bounds and read failure tests), `cd77312a` and `0f118881` (syscall seam result arity fixes), `d48eaa27` (LONG/ULONG validation), `faabab8a` (native bounds tests), `c6558265` (upper-bound/rank tests).
- Workflow run `47596133809` for the earlier bounds/read refactor failed both Go 1.23 jobs with `steps=null` and no job logs. Later commits currently have no workflow run visible. No local Windows test run was performed; this batch remains unverified.
- Open issue retained for the next pass: establish the exact Windows SAFEARRAY representation and VBA semantics for allocated zero-element arrays before changing the portable array model. Do not infer that an inverted native upper/lower pair is necessarily a corrupt descriptor without confirming the API contract. Next also test VariantClear failure and native read cleanup on a functioning Windows runner.
- Architecture constraint unchanged: GoVBA implements the VBA language/runtime; Office object-model integration will be an adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — concurrent cleanup and SAFEARRAY destroy retry

- Refined `AutomationResource.Close`: cleanup callbacks now run outside the resource mutex, while an in-flight marker/channel serializes concurrent callers. This avoids holding the resource lock across OS cleanup calls; concurrent Close callers wait for the active attempt. `Disown` rejects resources currently closing.
- Corrected retry ordering in `AutomationResourceScope.Close`: retained failed resources are restored to registration order so the next reverse-order pass preserves LIFO release semantics.
- Added portable regression tests for concurrent resource Close, callback re-entry into read-only resource state, Disown during in-flight cleanup, and LIFO order across retry passes.
- Added a narrow SAFEARRAY destroy call seam and Windows/amd64 test proving failed `SafeArrayDestroy` retains pointer ownership and a later `Close` retries; successful retry clears ownership exactly once.
- Code commits: `1066c6ad` (serialized callback execution), `3a0d6063` (concurrency/order tests), `407761bf` (SAFEARRAY destroy seam), `e9c6723c` (destroy retry test).
- Workflow run `47595805704` for the resource concurrency commit failed both Go 1.23 jobs with `steps=null` and no job logs. This remains an unclassified CI/runner failure; it does not establish that tests executed. The SAFEARRAY test commit has no run visible yet. No local test run was performed; this batch is unverified.
- Next: add injectable SAFEARRAY bounds/read calls only where they materially improve deterministic HRESULT failure tests; audit zero-element and multidimensional bounds semantics against Windows SAFEARRAY contracts; then exercise VariantClear failure handling and native integration on a functioning Windows runner. Keep Office object-model integration in a future adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — retryable Automation cleanup obligations

- Changed `AutomationResource.Close` so a failed cleanup no longer marks the resource completed or discards its callback. Successful cleanup is still exactly-once; failed cleanup remains retryable. The callback is serialized under the resource mutex to prevent concurrent duplicate release.
- Changed `AutomationResourceScope.Close` to retain resources whose cleanup failed and retry them on a later Close call, while continuing to release the other resources in reverse registration order. Concurrent callers still wait for an in-progress close. Failed cleanup for a resource registered after the scope is closed is also retained for a subsequent retry, including when a Close is concurrently finishing.
- Added portable tests for resource-level retry, scope-level retry, successful resources not being released twice, continued release of other resources, and failed late-registration cleanup remaining reachable.
- Code commits: `886c2692` (retry semantics), `07d90244` (retry tests), `330082d4` (contract comments), `7df4ca69` (late-resource retention), `13a7885b` (late-resource retry test).
- Workflow run `47595599636` for the first resource retry commit failed both Go 1.23 jobs with `steps=null` and no logs URL, matching the earlier runner diagnostics. No local test run was performed. The follow-up late-registration test commit has no run visible yet. Treat this batch as unverified pending executable CI/local test results.
- Next: inspect for lock/reentrancy risks in cleanup callbacks and test concurrent failed-close/retry behavior. Then continue native SAFEARRAY bounds and SafeArrayDestroy retry coverage. Keep GoVBA focused on the VBA runtime; Office integration remains an adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — partial SAFEARRAY decoding and insertion cleanup

- Strengthened `TestNativeIDispatchInvokeClearsMalformedSafeArrayResultAfterElementDecodeFailure` (commit `8b8c20f4`). The native SAFEARRAY now has two elements: a valid VT_I4 first element and a VT_DISPATCH second element that the current decoder rejects. The assertion requires the failure to identify element index 1, proving the decoder has already copied an earlier element before failing. It also checks the nested IDispatch reference count before and after closing the Invoke result scope.
- Updated `BuildNativeAutomationSafeArray` (commit `daf72a01`) to preserve both `SafeArrayPutElement` and temporary-element `VariantClear` errors via `errors.Join`. The native temporary VARIANT is still cleared after every insertion attempt; a failure in either operation no longer masks the other.
- CI for test commit `8b8c20f49a7315e2f15c5897b61c06cda26a5a27` created run `47595404907`, but both Go 1.23 jobs failed with `steps=null` and no job logs. This is insufficient evidence to determine whether compilation or tests ran; do not treat it as a code failure or a passing test. CI for `daf72a014d01f5367d45e729584ee380e9cc4dd9` was queued at the time of inspection (run `47595428353`). No local Windows amd64 test run was available.
- Next: inspect the queued run; add targeted tests around SAFEARRAY bounds/get-element failures and resource-scope retry behavior after `SafeArrayDestroy` failure. When Windows execution is available, run gofmt and the complete Windows amd64 runtime suite before treating this batch as verified.


## 2026-12-06 continuation — SAFEARRAY element decode and cleanup

- Updated `NativeAutomationSafeArray.Element` in `internal/runtime/automation_safearray_windows.go` (commit `aaeff174`) to retain both the element conversion error and a subsequent `VariantClear` HRESULT failure using `errors.Join`. The function already attempted VariantClear after conversion; the previous branch order could hide a decode error whenever cleanup also failed. It now reports either or both errors without changing the cleanup attempt.
- Added a native IDispatch result fixture path for returning an owned `SAFEARRAY(VARIANT)` and regression `TestNativeIDispatchInvokeClearsMalformedSafeArrayResultAfterElementDecodeFailure` (commit `64095736`). The array contains a VARIANT holding a real IDispatch reference, which the current element decoder rejects. The test checks that Element clears its temporary copy and that closing the Invoke result scope destroys the original SAFEARRAY and releases its contained COM reference.
- The test is specifically a mid-array decode failure at the first element; additional coverage should add a valid first element followed by an unsupported element to prove partial Go-side copy does not affect native container cleanup.
- Workflow lookup for commit `6409573646c62ed5f239182f7f2002e3822e5213` returned no run. No local Windows test or gofmt/build was run. Keep this batch unverified.
- Next: inspect and test SAFEARRAY dimension/bounds failures, partial element-copy failures, and errors.Join identity for simultaneous decode/VariantClear failures. Then run gofmt and Windows amd64 tests when a Windows runner is available.


## 2026-12-06 continuation — unsupported VT_DISPATCH Invoke result cleanup

- Added `TestNativeIDispatchInvokeFixtureClearsUnsupportedDispatchResult` in `internal/runtime/automation_dispatch_fixture_windows_test.go` (commit `3ee65626`). The native fixture returns a real AddRef'd `VT_DISPATCH` result while the current result decoder intentionally rejects that VARTYPE.
- The regression verifies the conversion error is surfaced, the result object's reference count includes the VARIANT-owned reference before scope close, and closing the Invoke resource scope releases exactly that reference. It then closes the fixture/source wrappers and checks both COM objects return to their baseline fixture reference count.
- This exercises the production result VARIANT's registered `Clear` cleanup on a post-Invoke decode failure. It does not expand supported result VARTYPEs; VT_DISPATCH result decoding remains a separate compatibility task.
- Workflow lookup for commit `3ee65626fdd719d5b50574da96b05aae63207a5c` returned no run. No local Windows test was run. Keep this regression unverified until Windows CI executes with actionable logs.
- Next: add a malformed SAFEARRAY(VARIANT) result fixture that fails during element decoding after at least one element has been copied, and verify the containing result VARIANT still destroys the original SAFEARRAY. Then audit SAFEARRAY.Element so VariantClear is attempted even when decoding fails, while preserving both errors.

- Follow-up fixture correction (commit `460cedd7`): the SAFEARRAY ByRef writeback-failure case now starts from a correctly typed, allocated Variant array instead of Empty, so the regression reaches the intended native replacement/writeback path rather than failing during input marshalling. No workflow run was returned for this correction commit.


## 2026-12-06 continuation — BSTR and SAFEARRAY ByRef writeback-failure cleanup

- Added two Windows/amd64 native IDispatch fixture regressions in `internal/runtime/automation_dispatch_fixture_windows_test.go` (commit `70893874`): `TestNativeIDispatchInvokeFixtureReleasesBSTRWhenCallerWritebackFails` and `TestNativeIDispatchInvokeFixtureReleasesSafeArrayWhenCallerWritebackFails`.
- Both exercise the production `InvokeNativeAutomationDispatch` path with a COM fixture that replaces the native output pointer. Caller storage rejects publication with the stable writeback sentinel. The tests assert the caller error remains discoverable with `errors.Is`, the fixture executed without an internal error, exactly one caller write was attempted, and the Automation scope closes without cleanup errors. The BSTR case includes embedded NUL and non-ASCII text; the SAFEARRAY case includes non-zero lower bounds and mixed scalar/BSTR elements.
- These tests cover scope-owned BSTR/SAFEARRAY output cells after failed caller publication. They do not independently prove allocator-level absence of leaks; that still requires Windows execution or deeper instrumentation.
- CI run `47594848161` failed both Go 1.23 jobs. GitHub returned `steps=null` and no job logs, so this is inconclusive and does not establish whether compilation/tests ran. No local Windows test was run. Keep the batch unverified.
- Next: inspect VARIANT* result conversion failure and ensure a successfully populated native VARIANT is always cleared by the scope, including unsupported VARTYPE and malformed SAFEARRAY element cases. Add a fixture where the Invoke result is deliberately unsupported and assert scope cleanup; then audit SAFEARRAY element decode/VariantClear ordering.


## Native IDispatch output cleanup when caller ByRef writeback fails

- Added `TestNativeIDispatchInvokeFixtureReleasesDispatchOutputWhenCallerWritebackFails` (commit `d5566b11`). A real native `IDispatch::Invoke` fixture replaces an `IDispatch**` value; the caller's ByRef writer then rejects publication with a stable sentinel error.
- The regression checks `errors.Is` preserves the caller error and, critically, checks COM reference counts: the newly adopted output reference must be released on the failed writeback path, while the original caller-owned reference, source wrapper, and fixture references remain balanced through scope cleanup.
- This directly covers the previously identified ownership gap in test coverage. It does not establish BSTR/SAFEARRAY cleanup behavior, which remains the next audit target.
- No local Windows Go test was run. Workflow lookup for this commit returned no run; keep the regression unverified.
- Next: add failure-path ownership tests for SAFEARRAY and BSTR output cells, then audit VARIANT output conversion for partial ownership if decoding fails midway.
## 2026-12-06 — Native Invoke preserves joined ByRef writeback error identity

- Strengthened the Windows/amd64 native IDispatch regression so it checks `errors.Is(invokeErr, errNativeFixtureCallerByRefWriteback)` in addition to retaining the failing HRESULT and the caller writeback message.
- This verifies that the native Invoke error aggregation preserves the original caller-side error identity, not only its text.
- Commit: `17c30246`; devlog documentation commit: `3590c57f`.
- CI: the preceding run `47594429203` failed both Go 1.23 jobs with `runner_id=0`, `steps=null`, and no downloadable logs. No workflow run had appeared for the new test commit when recorded. No local Windows test was run; this regression is unverified.
- Next: inspect native VARIANT output conversion and cleanup when `Sync()` fails before caller writeback. Add ownership-focused BSTR, SAFEARRAY, and IDispatch regressions; do not infer complete cleanup from a single IDispatch refcount assertion.

## 2026-12-06 — Shared Type Library reference resolution

- Added `resolveRegisteredTypeReference` as a shared identity-aware resolver and migrated CoClass interface resolution to it.
- Local names resolve only in the declaring library. External references must be declared in `Library.References`, resolve against the exact canonical library identity, and be unique by type name within that library.
- Missing/unreferenced types, ambiguous names and inconsistent registry identity keys fail closed. The resolver returns a cloned type definition.
- Added focused resolver regression tests; commits: `a9588676`, `6510108f`, `737e90d6`; devlog `34cd4b23`.
- Next: migrate remaining cross-library resolution paths (base interfaces, alias targets, member parameter/return types) to this resolver, then define inherited-member collision rules for name/DISPID/default-member selection.
- CI status pending for this batch.

## 2026-12-06 — CoClass factory registration lifecycle

- CoClass factory registration now coordinates with project execution state. It returns `ErrProjectReferencesFrozen` after graph freeze or during active project execution, and `ErrResetDuringExecution` if local call/execute depth is active.
- Factory aliases (VBA type name, CLSID, ProgID) are still published only after metadata validation; a new regression verifies no aliases are installed after a frozen-graph rejection.
- Added explicit canonical interface-role consistency checks between ordinary implemented interfaces and source interfaces.
- Commits: `eaff39c6`, `1f8e19b2`, `07c53570`; devlog `86e57656`.
- CI run `47589415399` (run 9291) failed for Windows native Automation and Go test jobs. No step summaries or downloadable logs were returned, so the cause remains unknown and the batch is unverified.
- Next: extract the Type Library reference resolver into a shared identity-aware helper; audit registration paths for consistent graph-freeze and atomic-publication behavior; then continue inherited member conflict resolution and event connection-point contracts.

## CI follow-up — run 47589091430

- The run for commit `6ee15209fdd7464fc6b0d39f40a9741d64216dc0` completed with failure in both Windows native Automation and Go test jobs.
- GitHub returned neither step summaries nor downloadable job logs. The cause remains undiagnosed; do not infer that the new regressions themselves failed.
- The batch remains unverified until tests can be run locally or actionable CI logs are restored.

## 2026-12-06 — CoClass activation metadata isolation and cross-library interfaces

- Added a detached `CoClassActivation.clone()` snapshot for each host factory invocation. The runtime validates against its private registration metadata, preventing host callbacks from mutating interface identity/name slices to bypass validation.
- Added a mutation-bypass regression: a factory rewrites the additional interface metadata and returns an object missing that interface; activation must reject it.
- Added cross-library coverage for default, additional, and source interfaces referenced from another registered Type Library. Exact identity and flags are checked; source interfaces remain separate from ordinary membership validation.
- Commits: `6b2cf750`, `39e28046`, `6ee15209`; devlog `e6ffc779`.
- CI run `47589091430` for the cross-library regression commit was queued when recorded. Recheck its result before treating the batch as verified.
- Next: extract one canonical Type Library reference resolver shared by CoClass factory registration, external type registration, and identity graph construction; then address inherited-member ambiguity and source-interface connection-point contracts.

## 2026-12-06 — Validate all CoClass implemented interfaces during activation

- Factory activation now validates every ordinary implemented interface, not only the default interface. It prefers exact identity membership; a per-interface identity provider must return the expected canonical key; name-only fallback is allowed only when the name is unambiguous.
- Source interfaces are included in `CoClassActivation` metadata but remain separate from ordinary object-interface membership validation. Event connection-point wiring remains a host-adapter responsibility.
- Added a host fixture and regression for CoClasses with a default interface, an additional interface, and a source/event interface.
- Commits: `04e72791`, `0cefbb2f`, devlog `be79c679`.
- CI run `47588800078` (run 9277) again ended in failure for both Go jobs; the GitHub job response contains no steps or downloadable logs. Cause remains unknown, so the current code/test batch is unverified.
- Next: consolidate identity resolution into a reusable CoClass/type-library resolver, then cover cross-library additional and source interfaces and inherited-member ambiguity.

## 2026-12-06 — Identity-aware CoClass activation

- Extended `CoClassActivation` with canonical CoClass identity, default-interface identity, and ordered metadata for all ordinary implemented interfaces and source interfaces.
- Added `CoClassInterfaceIdentity` to preserve names, canonical identity keys, default/source flags, restricted status, and default-vtable metadata for host adapters.
- CoClass factory registration resolves qualified default/implemented/source interface references. Cross-library references require the target Type Library to have been registered in the context first.
- Activation validates the default interface with exact identity membership when the host exposes it; name-only evidence is rejected when the default interface name collides across registered libraries.
- Tests cover activation identity metadata, secondary/source interfaces, exact-vs-name-only evidence, and a qualified cross-library default interface.
- Commits: `e92dcd3c`, `ed048b67`, `7dbee888`, `4bf0ffd9`, `9af49bd1`; devlog `0a08ff2a`.
- CI run `47588674667` (run 9272) ended in failure for both Linux and Windows jobs. GitHub returned no step summaries and no downloadable job logs, so the failure cause is unknown. Do not treat this batch as verified.
- Next: add a first-class CoClass identity resolver for factory registration, unify CoClass metadata with the registry's identity graph, and cover cross-library additional/source interfaces plus ambiguity in inherited member selection.

## 2026-12-06 — CoClass multi-interface identities and ambiguity-safe type lookup

- Added public identity APIs for CoClass metadata: `ExternalDefaultInterfaceIdentity` and `ExternalImplementedInterfaceIdentities`. The latter returns default interface first, then additional non-source interfaces in declaration order; source interfaces remain separately available.
- Added ambiguity-aware name lookup: `ExternalTypeDefinitionIdentitiesByName`, `ExternalTypeDefinitionsByName`, and strict `ExternalTypeDefinitionByName`. The legacy `ExternalTypeDefinition` remains for compatibility and should not be used when a name may collide.
- Registration now rejects duplicate canonical TypeIdentity keys even if two declarations use different names, and rejects an identity already present in the target context during preflight.
- Added regression coverage for CoClass default/additional/source interface identity lists, strict name ambiguity, defensive copies, and duplicate identity rejection without partial registry mutation.
- Commits: `9a2b5377`, `7ce4d94d`, `1d3f8cbb`, `b40b20c2`, `2116f304`, `c4e63ab7`; devlog `aaa1f64f`.
- CI run `47588280569` for the preceding CoClass test commit ended in failure with no step summaries/logs available. The current batch has not yet been verified; check Actions and do not claim tests pass without a usable run or local test execution.
- Next: carry canonical CoClass/default-interface identities into `CoClassActivation` so host adapters can activate without name-only resolution; validate the returned host object's default and additional interface membership using exact identity evidence.

## CI observation — identity migration batch

- GitHub Actions runs `47587711072` (run 9252) and `47587840057` (run 9254) both ended in failure for the Windows native Automation and Linux test jobs.
- Both jobs returned no step summaries; downloading job logs returned `BlobNotFound`. The failure cause is therefore unknown and cannot be attributed to the code from available evidence.
- Failed jobs were retried, but the retry also failed without retrievable logs. Treat all new tests as unverified until CI infrastructure/log access is restored or the suite is run locally.
- The latest code change before this CI observation is `7fad6d5b`, correcting identity-member index keys to use `InvokeKind`; the devlog is `0d69e7f5`.

## 2026-12-06 — Identity member-index key correction

- Found and corrected a mismatch: identity-qualified member lookup requests the inner key by `InvokeKind`, so both direct registration and batch registration now store identity-index entries under `string(Member.InvokeKind)`.
- The legacy name index continues using the composite registration key, allowing multiple same-named declarations to coexist for ambiguity-aware fallback.
- Transactional preflight now checks the same invocation-kind key as runtime lookup.
- Commit: `7fad6d5b`; devlog: `0d69e7f5`.
- CI run `47587711072` initially failed immediately; rerunning its failed jobs also failed without retrievable job logs. A newer push run is queued for the current head. Do not claim tests pass until that run completes and logs are inspected.

## 2026-12-06 — Default-member lookup identity migration

- Default-member discovery now starts from `VBATypeIdentity()`, resolves the definition in `externalTypeDefinitionsByIdentity`, and traverses identity-keyed base and implemented-interface edges breadth-first.
- If a host supplies an explicit identity but no identity-graph default member is found, lookup stops instead of falling back to a same-named type.
- The same-name regression exercises explicit `.Run()` and implicit `()` calls through both identity-specific interface views.
- Commits: `283418ef`, `daffbc91`, `4461651a`, devlog `3499693a`.
- No Actions run or status check has been reported for the recent commits; local tests/gofmt/vet remain unexecuted.

## 2026-12-06 — Identity-aware external default-member lookup

- `registeredExternalDefaultMember` now resolves the receiver's type definition by canonical identity and traverses base plus implemented-interface identity edges in deterministic breadth-first order.
- If the host exposes a type identity, default-member lookup no longer falls back to an unrelated same-named type when the identity graph has no match.
- Extended the same-named interface regression to cover both explicit `sharedX.Run()` and implicit default-member `sharedX()` invocation.
- Commits: `283418ef`, `daffbc91`, `4461651a`, devlog `1fe7f297`.
- Local Go verification remains unavailable; CI must be checked.

## 2026-12-06 — Identity-keyed inheritance validation follow-up

- Added cycle validation over the canonical external object base-identity graph, separate from the compatibility name graph.
- The legacy name graph now preserves the first edge for same-named interface declarations; it no longer lets a later Type Library overwrite the compatibility edge.
- Added a regression for an inheritance cycle between two same-named interfaces declared in different Type Libraries.
- Commits: `ccce9d34` (identity graph cycle validation), `891b4542` (regression), `aa953b43` (devlog).
- Tests remain unexecuted locally; Actions status must be checked before claiming verification.

## 2026-12-06 — Same-named external interface identity support

- Registration now permits different canonical interface identities to share one VBA-visible name across Type Libraries. Duplicate canonical identities remain invalid; CoClass name collisions remain rejected.
- Name-only compatibility indexes preserve the first declaration. Identity-sensitive definitions, member bindings, base-interface edges, and source-interface edges use the canonical identity indexes.
- Added `QueryExternalInterfaceByIdentity` and identity-carrying interface views so dispatch lookup retains the selected TypeIdentity.
- Added `ExternalInterfaceIdentityMembershipProvider.ImplementsVBAInterfaceIdentity(identityKey)` for exact host-side membership checks where interface names collide. Ambiguous queries fail closed if the host can only report a name.
- Cross-library return projection prefers exact identity membership. Added regression coverage for two `IShared` declarations in different libraries, distinct `Run` dispatch, and rejection of name-only ambiguous hosts.
- Commits: `2f811a4a`, `e3ecf8ed`, `c4e87ccc`, `d8f5b113`, `47433df5`, `78133903`, `b0dbdfa6`, `572ad714`, `46f53ffb`, `10e851ac`, `7062225c`, `d0a2a36d`, `9841328d`, `176bddfd`, devlog `71e3d3b6`.
- Verification remains pending: no local Go test/gofmt/vet run was available; check Actions before claiming the suite passes.
- Next: make the public name-based type-definition/default-member APIs identity-aware or explicitly ambiguity-reporting; then add cross-library CoClass implementation tests with same-named interfaces and verify event/source-interface identities remain distinct.

## 2026-12-06 — Qualified cross-library Automation return interface projection

- `projectExternalDispatchResult` now resolves declared return interfaces by canonical `TypeIdentity`, using an explicit `ReturnTypeLibrary` when present and the declaring member's library for unqualified return types.
- Cross-library projection requires the returned host object to implement `ExternalInterfaceTypeIdentityProvider` and report the exact expected interface identity. Same-named interfaces from another library are rejected rather than silently projected.
- Added `TestExternalDispatchProjectsQualifiedReturnInterfaceByTypeIdentity`: a root-library member returns an interface from a referenced library; the test dispatches a method through the projected interface and verifies a mismatched identity is rejected.
- Commits: implementation `c93fcc66`, regression `4fe1cf60`, devlog `c4314427`.
- CI lookup for the regression commit returned no workflow run. No local Go tests, gofmt, or vet were executed; verification remains pending.
- Next: add same-named interface definitions in separate referenced libraries to one CoClass and complete identity-only registration/preflight for duplicate names; then migrate default-member and object-type discovery away from ambiguous name-only indexes.

CI run `47581969984` for commit `d8e77d4f` completed with both Go 1.23 jobs marked failed; both expose `steps=null` and `logs_url=null`. The test execution outcome is unverified, not a confirmed source failure.

## 2026-12-06 — Nested UDT field chain with multidimensional explicit AST aliases

- The explicit AST UDT array-field regression now traverses `Record.Payload.Values(1, 0)`: the outer UDT contains a nested UDT, which owns the 2-D fixed array.
- Two ByRef aliases of the same outer record are forwarded through two procedures. The terminal procedure writes through explicit AST index nodes whose target is a nested member chain; the caller verifies the final value through the same nested path.
- Commits: `b71e61d2`, `1727a991`, `d8e77d4f`.
- No local Go tests, gofmt, or vet were run. CI diagnostic records have repeatedly omitted job steps/logs.
- Next: test the same nested member/index chain when the array element itself is a UDT, so both the receiver chain and selected element carry user-defined type identity.

CI run `47581782230` for the multidimensional explicit AST alias test commit completed with both Go 1.23 jobs marked failed, but both jobs have `steps=null` and `logs_url=null`. The test execution outcome is unverified; do not infer a source failure.

## 2026-12-06 — Multidimensional explicit UDT array-field alias forwarding

- The explicit AST UDT array-field regression now uses a 2-D fixed array with bounds `1 To 1` and `-1 To 0`.
- Two ByRef aliases of the same UDT instance are forwarded through two procedures. The terminal procedure assigns the same multidimensional element through explicit AST `IndexExpression` lvalues; the caller checks `record.Values(1, 0)`.
- Commits: `b71e61d2`, `1727a991`. The second commit added the missing second subscript to the direct explicit-expression read/write path.
- No local Go tests, gofmt, or vet were run. Inspect Actions diagnostics; prior runs have failed without exposing steps/logs.
- Next: validate that explicit AST index resolution preserves the same array element reference when the target is nested below a UDT field chain, not merely when the indexed array is the direct field of the ByRef UDT parameter.

## 2026-12-06 — Explicit AST indexed UDT aliases across three procedure frames

- The explicit AST UDT array-field test now passes the same UDT caller variable to two ByRef parameters, forwards both references through two procedures, and writes through both explicit `ast.IndexExpression` LValues in the terminal procedure.
- The final caller-visible value verifies that the second alias still targets the original record after three frames.
- Test commit: `bea1cb6d`. No local Go tests, gofmt, or vet were run.
- Next: inspect the Actions run for this test commit; add an explicit AST multidimensional nested-UDT variant only if it exercises a different resolver path than the parsed nested-field alias test.

## CI observation — run `47581330004`

Both Go 1.23 jobs completed as failed, but the connector exposed no steps or logs. The available record is insufficient to determine whether the failure came from source compilation/tests or runner/infrastructure. Do not infer a source defect or claim CI success; inspect Actions logs through repository UI when available.

## 2026-12-06 — Nested UDT aliases and versioned Host array alias commit

- Nested UDT array alias regression now traverses three procedure frames while passing the same multidimensional array element field to two ByRef parameters. Final caller state verifies that aliases remain unified.
- New versioned Host array regression passes one Host array reference to two ByRef array parameters, resizes via the first alias, then mutates via the second. It asserts a single atomic snapshot/CAS and synchronized array bounds, metadata, and returned argument values.
- Commits: `2c15aa00`, `e900a07c`.
- No local Go tests, gofmt, or vet execution is claimed. Check Actions after the latest commit and inspect job logs before classifying failures.
- Next: exercise duplicate Host aliases across mixed array/scalar transactions and validate alias metadata conflicts before any Host callbacks; then add a three-frame explicit AST indexed UDT-array alias case if it exposes a distinct path not already covered by parsed-call tests.

---

## 2026-12-06 — Three-frame explicit indexed UDT array ByRef forwarding

- Extended the explicit indexed UDT array-field regression through three procedure frames: `ForwardThird` forwards its ByRef UDT parameter to `ForwardSecond`, which forwards to `SetSecond`; the final procedure writes `target.Values(2)` using an explicit `IndexExpression`.
- The caller verifies the updated array element after all frames return. This tests repeated ByRef parameter-cell forwarding and write-through to the original UDT array field.
- Test commits: `5ed9f3b2`, `973a64bb`.
- Actions lookup for `973a64bb` returned no run yet. No local Go test, gofmt, or vet execution is claimed.
- Next: test multi-frame forwarding with nested UDT array fields and duplicate aliased element parameters; review Host adapter versioned-array + lease negotiation for consistent array metadata under concurrent writes.

---

## 2026-12-06 — ByRef forwarding into explicit indexed UDT array fields

- Extended `TestExplicitIndexExpressionResolvesUDTArrayFieldLValue` with a procedure whose ByRef UDT parameter is modified through an explicit `IndexExpression` target (`target.Values(2)`). The caller is verified to observe the updated element after the procedure returns.
- The regression now covers direct lvalue proxy write-through and procedure argument binding/writeback through the explicit-index normalization path.
- Test commit: `9ded8a59`.
- No local Go test, gofmt, or vet execution is claimed. Check Actions run associated with this commit before claiming CI verification.
- Next: test multiple forwarding frames and indexed nested UDT array elements; inspect Host array ByRef ReDim staging and rollback paths for metadata consistency.

---

## 2026-12-06 — Shared array subscript evaluation

- Added `evaluateArrayIndexExpressions` in `internal/interpreter/arrays.go`. Both parser-produced `CallExpression` array arguments and explicit `IndexExpression` nodes now use this shared evaluator after their syntax-specific argument validation.
- Each subscript expression is evaluated once, converted once through VBA Long conversion, and conversion failures identify the one-based subscript position. Nil and empty subscript lists are rejected.
- Added regression coverage for positive/negative values, exactly-once evaluation, nil nodes, and nonnumeric values.
- Audited `Variant.ReDim`: Preserve constraints and row-major overlap copying were already implemented and covered, including multidimensional growth/shrink, unchanged non-final bounds, nested UDT identity, and deep-copy behavior.
- Commits: `f032d74d`, `b8e0994a`, `b55e6fd0`.
- No local Go test, gofmt, or vet execution is claimed. Check the latest Actions run before claiming CI verification.
- Next: add end-to-end ByRef coverage for explicit indexed UDT array fields, including forwarding across procedure frames; continue reviewing Host array metadata/writeback behavior for ReDim through ByRef parameters.

---

## 2026-12-06 — Explicit indexed-member lvalue resolution

- `resolveLValue` now normalizes `ast.IndexExpression` to the existing `ast.CallExpression` indexed-target path. This avoids a separate implementation and allows member targets to reuse module-member and UDT-field storage resolution.
- A regression test constructs a UDT with a fixed Long array field, resolves `record.Values(2)` as an explicit index lvalue, writes through the resulting proxy cell, and reads the same element through the expression evaluator.
- Commits: implementation `a07d452b`; regression test `f415c516`.
- Actions run `47580422742` was queued at the last check; no local Go test, gofmt, or vet execution is claimed.
- Next: validate parser-produced explicit index nodes and ByRef forwarding for indexed UDT fields; then check runtime error mapping and multidimensional index parity across read/write paths.

---

## 2026-12-06 — Explicit array-index expression execution

- Added an `ast.IndexExpression` branch to `evaluateExpression` in `internal/interpreter/expression.go`. It evaluates the array target and each index expression once, converts each index to VBA Long, then delegates rank/bounds validation and element retrieval to `Variant.ArrayAt`.
- Errors are returned for missing targets/indices, nil index nodes, conversion errors, wrong rank, and out-of-range indices.
- `internal/interpreter/expression_test.go` now covers multidimensional indexing with non-zero and negative lower bounds, exactly-once evaluation of target and index expressions, malformed shapes, rank mismatch, and bounds errors.
- Commits: implementation `0689825d`; tests `e57f8b42`.
- Actions run `47580178999` was queued at the last check. No local Go test, gofmt, or vet execution is claimed.
- Next: connect the explicit IndexExpression path to parser-produced syntax where appropriate, then audit array lvalue/index reads for consistent Variant-to-Long conversion and VBA error mapping.

---

## 2026-12-06 — UDT array index constant evaluation

- In `internal/semantic/type_members.go`, resolve each UDT field's declared type using `resolveTypeReferenceInScope` when its `DeclarationScope` exists. This keeps `UDTFieldResolution.Type` consistent with `ArrayTypeDescriptor.Element` for imported UDT fields.
- `ResolveUDTArrayFieldPath` now uses `evaluateReDimInteger` against the field's declaration scope instead of the literal-only `constantIntegerExpression`. Constant arithmetic and imported Enum members are checked against fixed bounds. Expressions that return `ErrNotConstantExpression` are deferred to runtime; other evaluator failures (e.g. overflow/division by zero) are surfaced.
- Extended `TestResolveImportedUDTArrayFieldBoundsInDeclaringProjectScope` to assert imported element type identity, in-range/out-of-range Enum-member index expressions, and runtime-dependent index deferral.
- Commits: implementation `5e9765ce`; regression tests `433a2cd1`.
- Actions run `47579931934` failed before runner steps/logs were exposed (`steps=null`); no local Go test, gofmt, or vet execution is claimed.
- Next: audit index rank rules for dynamic UDT arrays and multidimensional fixed arrays, then route runtime index expressions through the interpreter's actual array access path so deferred checks are guaranteed at runtime.

---

## 2026-12-06 — Imported UDT fixed-array field scope

- Fixed `ResolveUDTFieldPath` in `internal/semantic/type_members.go`: array field descriptors now use `field.DeclarationScope` through `ResolveArrayTypeDescriptorInScope` when declaration provenance is available. This is required because the imported source module is not necessarily present in the consuming project's module map.
- Added scope-aware element type resolution in `internal/semantic/types.go`. A fixed array field in an imported UDT can now use an element UDT declared in the same source module; resolution preserves the source project's type identity.
- Regression test `TestResolveImportedUDTArrayFieldBoundsInDeclaringProjectScope` covers source-module Const plus arithmetic, imported Enum-member bounds, a nested imported-project element UDT, fixed bounds, and declaration provenance.
- Commits: field-scope fix `a08edb00`; scope-aware element type resolution `01124d9c`; tests `82b2eb4c`, imported element type coverage `8b4ee4a5`, Enum-member coverage `fa31a4c1`.
- No local Go test, gofmt, or vet execution is claimed. Actions status must be checked for the latest test commit; runs `47579545112`, `47579685068`, and `47579755271` failed with no steps/logs exposed.
- Next: cover UDT fields whose bounds reference imported Enum members and constants from transitive project references; then align UDT array index validation with the shared constant evaluator rather than literal-only checks.

---

## 2026-12-06 — Fixed array declaration constant expressions

- Updated `ProjectScopes.ResolveArrayTypeDescriptor` and added `ResolveArrayTypeDescriptorInScope` in `internal/semantic/types.go`; fixed-array bounds now use the shared `EvaluateConstantExpression` path in the declaration's lexical scope.
- Supports named module constants and supported integer arithmetic in bounds; omitted lower bounds still honor module `Option Base`. Non-integer values and unresolved/non-constant expressions fail closed.
- Added `internal/semantic/fixed_array_constant_bounds_test.go` for named constants, arithmetic, multidimensional bounds, Option Base, Enum members, procedure-local constants, and floating-point rejection.
- Commits: implementation `f9993b17`, lexical-scope API `afead6a0`; tests `b24745aa`, Enum coverage `b6a6efc6`, local-scope coverage `ab5e7859`.
- No local Go test, gofmt, or vet execution is claimed. Check the Actions run for the test commit; the recent run pattern has been failure before runner allocation with no steps/logs.
- Next: validate imported project constants in lexical bounds and unify UDT fixed-array field descriptors with the same evaluator; then add runtime-dependent ReDim bound evaluation at the interpreter boundary.

---

## 2026-12-06 — Qualified Optional default failure restores declaring/caller module scope

- Added `TestQualifiedModuleOptionalDefaultFailureRestoresCallerScope` in `internal/interpreter/module_optional_default_error_scope_test.go`.
- A caller invokes a public procedure in another standard module while omitting an Optional argument. The default expression calls a helper in the declaring module and raises error 718. The caller handles it with `On Error Resume Next`, then reads its own private `seed`.
- Assertions verify caller seed remains 7, declaring-module seed remains 40, Err metadata is preserved, and module/procedure execution state is restored after the failed default evaluation.
- Test commit: `4d44586e`; devlog: `docs/devlog/DEVLOG_2026-12-06_QUALIFIED_OPTIONAL_DEFAULT_FAILURE_SCOPE.md` (commit `4133cc28`).
- The test source was fetched back and inspected, but has not been executed. No local Go test/gofmt/vet result exists.
- Next: inspect parameter type-conversion and local-variable initialization transactions; add only distinct failure-boundary tests backed by actual code paths. Continue tracking CI runner allocation separately from test conclusions.

---

## 2026-12-06 — Optional default evaluation failure before callee entry

- Added `TestOptionalDefaultEvaluationErrorDoesNotEnterCalleeOrLeakFrame` in `internal/interpreter/procedure_optional_default_binding_error_frame_test.go`.
- Scenario: caller supplies a ByRef scalar but omits an Optional ByVal parameter. The declaration default invokes a Function that raises error 717. The callee would mutate the ByRef scalar.
- Assertions cover unchanged caller storage, caller continuation under `On Error Resume Next`, no callee-body execution, Err metadata, and restored procedure/module execution state.
- Test commit: `19f5dce4`; devlog: `docs/devlog/DEVLOG_2026-12-06_OPTIONAL_DEFAULT_BINDING_FAILURE.md` (commit `2e53765c`).
- This is a distinct pre-entry boundary from failure while evaluating a later explicit argument. Source was fetched back for inspection; test remains unexecuted and no local Go test/gofmt/vet result exists.
- Next: inspect whether argument binding and frame setup preserve caller state when a declaration default references the declaring module's globals and the evaluation fails. Then prioritize a real CI runner result before expanding more tests.

---

## 2026-12-06 — Procedure argument evaluation failure before callee frame entry

- Added `TestLaterArgumentEvaluationErrorDoesNotEnterCalleeOrLeakFrame` in `internal/interpreter/procedure_argument_binding_error_frame_test.go`.
- Scenario: first argument resolves a caller ByRef cell; evaluation of the later ByVal argument calls a Function that raises error 716. The callee would mutate the ByRef target, so the test verifies the target remains unchanged, caller code continues under `On Error Resume Next`, Err metadata is retained, and procedure/caller execution state is restored.
- Test commit: `397ee687`; devlog: `docs/devlog/DEVLOG_2026-12-06_ARGUMENT_BINDING_FAILURE_FRAME_RESTORE.md` (commit `683af43a`).
- This tests a binding-time expression failure before callee entry, not a failure after partial callee-frame initialization. It remains unexecuted; no local Go test, gofmt, or vet result is available.
- Next: inspect conversion/type-validation and frame-construction paths for a failure after some parameter slots have been prepared; add regression coverage only where actual code exposes a distinct cleanup boundary. Keep CI runner startup status explicit.

---

## 2026-12-06 — Three-level Variant-held interface forwarding

- Added `TestThreeLevelMixedByValByRefVariantInterfaceForwardingKeepsSlotBoundaries` in `internal/interpreter/byval_byref_three_level_variant_interface_forwarding_test.go`.
- Scenario: caller stores a typed interface view in a Variant; call chain is caller Variant → outer ByVal Variant → middle ByRef Variant → inner ByVal Variant. Inner clear is local; middle clear aliases the outer slot; caller Variant remains identical to the typed interface variable and retains concrete implementation identity.
- Test commit: `61e1a790`; devlog update: `a41c6a21`.
- Current three-level matrix now covers Object, typed interface, Variant-held object, and Variant-held interface. All remain unexecuted regression tests until a Go runner actually runs them.
- Next: investigate argument-binding failure and error-unwind behavior. Avoid speculative assertions about direct ByRef Property Get arguments without confirming VBA's assignability/write-back rules.

---

## 2026-12-06 — Three-level interface and Variant-object forwarding

- Added `TestThreeLevelMixedByValByRefInterfaceForwardingKeepsSlotBoundaries` in `internal/interpreter/byval_byref_three_level_interface_forwarding_test.go`.
  - Caller interface view → outer ByVal → middle ByRef → inner ByVal.
  - Inner clear is isolated; middle clear aliases and clears the outer ByVal slot; caller keeps the original implementation identity.
  - Test commit: `f926b957`.
- Added `TestThreeLevelMixedByValByRefVariantObjectForwardingKeepsSlotBoundaries` in `internal/interpreter/byval_byref_three_level_variant_object_forwarding_test.go`.
  - Caller Variant → outer ByVal Variant → middle ByRef → inner ByVal Variant.
  - Inner call mutates shared object Value 30→31 and clears only its own slot; middle clears the outer local slot; caller Variant retains the object.
  - Test commit: `0ffc9b77`.
- Devlog: `docs/devlog/DEVLOG_2026-12-06_THREE_LEVEL_INTERFACE_VARIANT_FORWARDING.md` (commit `acf12a55`).
- Both tests are committed but unexecuted. No local Go test, gofmt, or vet execution is available. Do not claim pass status.
- Next: add three-level Variant-held interface view coverage, then inspect argument-binding failure and error-unwind paths for frame/alias cleanup. Restore actual test execution as a priority.

---

## 2026-12-06 — Three-level mixed ByVal/ByRef object forwarding

- Added `TestThreeLevelMixedByValByRefObjectForwardingKeepsSlotBoundaries` in `internal/interpreter/byval_byref_three_level_object_forwarding_test.go`.
- Call chain: caller → outer ByVal → middle ByRef → inner ByVal. The inner frame mutates the shared object and clears its own slot; middle verifies its alias still holds the object, then clears the middle ByRef slot (therefore the outer ByVal slot). Outer sees Nothing, caller still holds the object and sees Value 21.
- Assertions include inner-slot isolation, outer-slot rebinding, shared instance mutation, caller reference preservation, and execution/call-stack cleanup. Test commit: `3d8c55fc`, strengthened assertion commit: `17065bf6`; devlog: `4c4d76dc`.
- The regression is committed but unexecuted. Do not treat it as passing until Go tests run. Previous CI failures were at runner allocation/startup; no local Go test, gofmt, or vet was performed.
- Next: extend the same mixed-depth boundary to typed interface and Variant-held object/interface references, then investigate parameter binding errors and frame cleanup. Keep direct ByRef Property Get expressions separate until VBA assignability semantics are established.

---

## 2026-12-06 — Object-valued Property Get passed through ByVal and nested ByRef

- Added `TestPropertyGetObjectPassedByValThenClearedByNestedByRefKeepsPropertyReference` in `internal/interpreter/byval_property_get_object_nested_byref_test.go`.
- Scenario: `owner.Child` Property Get supplies an object to an outer ByVal parameter; a nested ByRef procedure mutates the shared child (12→13) and clears only the outer local reference slot. The caller's `owner.Child` and `source` remain references to the same child.
- The test also checks `owner.Child Is source` and interpreter call/execution stack restoration. Test commit: `6cc4c567`; devlog commit: `666df05a`.
- This is ByVal consumption of a Property Get result, not a claim that arbitrary Property Get expressions are valid direct ByRef arguments. Direct ByRef rules require separate VBA assignability/write-back analysis.
- Still unverified: no local Go test, gofmt, or vet execution. Earlier CI jobs failed before runner assignment; inspect the new run before making any validation claim.
- Current matrix includes Object, typed interface, Variant-held object, Variant-held interface, and object-valued Property Get result forwarded through ByVal→nested ByRef.
- Next: validate the full focused matrix once execution is available; investigate direct Property Get ByRef behavior against VBA semantics before implementing it.

---

## 2026-12-06 — Variant-held interface view through nested ByVal/ByRef frames

- Added `TestNestedByRefRebindingOfForwardedByValVariantInterfaceKeepsCallerView` in `internal/interpreter/byval_variant_interface_nested_byref_forwarding_test.go`.
- Scenario: caller stores an implemented interface view in a Variant via `Set payload = view`; outer procedure receives Variant ByVal; inner procedure receives the local Variant ByRef and assigns Nothing. The outer local slot becomes Nothing while caller `payload Is view` remains True and the original implementation class identity is retained.
- Added devlog `docs/devlog/DEVLOG_2026-12-06_BYVAL_VARIANT_INTERFACE_NESTED_BYREF_FORWARDING.md`. Test commit: `0e904eea`; devlog commit: `c25a0cbc`.
- This completes the current parameter-storage coverage set across Object, typed interface, Variant-held object, and Variant-held interface references. All are regression tests only; none should be counted as verified until executed.
- CI run `47578130059` again failed before execution: Linux and Windows jobs have empty step lists and `runner_id: 0`. No local Go test, gofmt, or vet execution was performed.
- Next: inspect and test object-valued Property Get return expressions passed ByRef, then add multi-hop mixed ByVal/ByRef interface/Variant forwarding. Prioritize restoring executable CI/local validation before claiming correctness.

---

## 2026-12-06 — Variant-held object reference through nested ByVal/ByRef frames

- Added `TestNestedByRefRebindingOfForwardedByValVariantObjectKeepsCallerReference` in `internal/interpreter/byval_variant_object_nested_byref_forwarding_test.go`.
- Scenario: caller stores a class instance in a Variant; outer procedure receives Variant ByVal; inner procedure receives that local Variant ByRef, increments the shared object's field (41→42), then assigns Nothing to its Variant slot. The outer local slot becomes Nothing while the caller's Variant still references the original object and observes Value=42.
- This adds the third storage shape to the same contract matrix: Object-typed slot, interface-typed slot, and Variant-held object reference. Test commit: `2ff08a63`; devlog commit: `f4e9d508`.
- Not verified: no local Go test/gofmt/vet run; Actions jobs continue failing before runner assignment. Treat all new forwarding tests as unverified until a runner executes steps.
- Next: cover Variant-held interface views and multi-hop mixed ByVal/ByRef forwarding; prioritize execution and CI recovery before claiming compatibility.

---

## 2026-12-06 — Latest interface-forwarding test hardening and CI status

- Hardened the interface-view regression assertion to check `runtime.ObjectTypeProvider` safely rather than using an unchecked type assertion. Commit: `a472752e`.
- CI run `47578000532` for that commit again failed before execution. Both Linux and Windows jobs report `steps: []`, `runner_id: 0`, and empty runner names. No Go diagnostics are present.
- Current unverified regression coverage:
  - Object-typed ByVal local slot forwarded ByRef: nested call mutates shared object state (41→42), then clears only the outer local reference slot; caller still sees the object and value 42.
  - Interface-typed ByVal local slot forwarded ByRef: nested call clears only the outer local interface slot; caller retains the original implementation view.
- Latest code commits: object test `13594bd8`; interface test `268373bf`; safe assertion `a472752e`. Interface devlog: `a96f0d52`; handoff contains both cases.
- No local Go test, gofmt, or vet execution was performed. Do not report these tests as passing.
- Next: restore/obtain a functioning CI runner or local Go execution, then run targeted tests followed by `go test ./...`, `gofmt`, and `go vet ./...`. After validation, continue with Variant-held interface references and mixed interface-view aliasing.

---

## 2026-12-06 — Nested ByRef forwarding across ByVal object and interface boundaries

- Extended the Object-typed regression: nested ByRef increments the shared instance field from 41 to 42, then clears only the outer ByVal reference slot. The caller retains the original object and observes Value=42. Test commit: `13594bd8`.
- Added `TestNestedByRefRebindingOfForwardedByValInterfaceKeepsCallerView` in `internal/interpreter/byval_interface_nested_byref_forwarding_test.go`. It verifies that a typed interface variable also remains bound to its original class implementation when an inner ByRef procedure clears the outer ByVal interface slot. Test commit: `268373bf`.
- Added devlog `docs/devlog/DEVLOG_2026-12-06_BYVAL_INTERFACE_NESTED_BYREF_FORWARDING.md` (commit `a96f0d52`).
- The Actions run for handoff commit `e87635df` failed before step initialization. Both Ubuntu and Windows jobs report empty steps, `runner_id: 0`, and empty runner names. This is not a Go test result.
- Neither new test has been executed locally; no gofmt or vet result is available. Treat both as unverified until CI reaches actual steps.
- Next: validate both tests when runners are available; then cover Variant-held interface references and interface view identity through mixed ByVal/ByRef nested frames.

---

## 2026-12-06 — Distinguish object mutation from ByVal slot rebinding

- Extended `TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference`: the nested ByRef procedure now increments `value.Value` from 41 to 42 before assigning `Nothing` to its parameter.
- The outer procedure asserts its own ByVal slot is Nothing after the nested call. The caller asserts its reference still points to the object and sees Value=42.
- This explicitly verifies the two separate VBA semantics in one scenario: object-instance mutation is shared across copied object references; rebinding the outer ByVal reference slot through nested ByRef does not replace the caller's variable.
- Devlog updated in `docs/devlog/DEVLOG_2026-12-06_BYVAL_TO_BYREF_NESTED_FORWARDING.md`.
- Commits: test `13594bd8`, devlog `27a948fc`. The test is still unverified: previous Actions jobs never initialized a runner, and no local Go test/gofmt/vet execution was available.
- Next: once a runner is assigned, run the targeted test and full CI gates. Continue with interface-typed ByVal parameters and object/Variant boundary coverage after this regression is validated.

---

## 2026-12-06 — Strengthened nested ByVal-to-ByRef regression

- Strengthened `TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference`: the outer procedure now records whether its ByVal local parameter became `Nothing` after forwarding it to the nested ByRef procedure. The caller independently asserts its original object reference remains intact and its field remains 41.
- This checks both sides of the storage contract: nested ByRef aliases the outer frame's local parameter cell; it does not alias the original caller variable behind the ByVal boundary.
- Corrected the test body to avoid dereferencing the local parameter after it is intentionally cleared.
- Latest CI run `47577768628` again failed before step initialization: both jobs have empty steps, `runner_id: 0`, and no runner name. No test result is available.
- Latest devlog update: `3fbb54e0`. Test commits include `a263920a` and `ea2eb982`. No local Go execution, gofmt, or vet was performed; test remains unverified.
- Next: when Actions runners are assigned, run the full suite and address any actual compile/runtime failure. Until then, keep the CI infrastructure blocker explicit.

---

## 2026-12-06 — CI confirmation for nested ByVal-to-ByRef coverage

- CI runs `47577580173`, `47577595376`, `47577611001`, and `47577626526` all failed before any step started. Jobs API consistently reports `steps: []`, `runner_id: 0`, and empty `runner_name` for both Ubuntu and Windows; the latest run has no test output or diagnostics artifacts.
- This confirms the current blocker remains runner assignment/startup. It does not indicate a compile or test failure in the newly added test.
- Corrected the devlog wording to state precisely that the nested ByRef call rebinds the outer ByVal local slot while the caller's independent variable remains unchanged.
- Latest documentation commit: `fa19291d`. No Go tests, gofmt, or vet were executed locally.
- Next: when runner execution is restored, validate the latest test and run the complete CI gates. Until then, do not describe the test as passing.

---

## 2026-12-06 — ByVal local slot forwarded to nested ByRef

- Added `TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference` in `internal/interpreter/byval_object_nested_byref_forwarding_test.go`.
- This is distinct from direct mixed ByVal/ByRef calls and nested ByVal forwarding: the outer procedure receives an object ByVal, then forwards that local parameter storage to an inner ByRef procedure which assigns `Nothing`.
- Expected contract: the inner ByRef assignment may rebind the outer procedure's local ByVal slot, but must not replace the caller's original variable. The test checks the caller still references the original object and its field remains 41.
- Devlog: `docs/devlog/DEVLOG_2026-12-06_BYVAL_TO_BYREF_NESTED_FORWARDING.md`.
- Commits: test `c0c78d97`, devlog `0819cc54`. No local Go tests were run; test remains unverified.
- Next: inspect CI for the test commit; if Actions starts runners, run formatting, full tests, and vet. If jobs again have no runner assignment or steps, record infrastructure status and continue semantic review without asserting test success.

---

## 2026-12-06 — CI retry after runner-startup failure

- Re-inspected run `47572172203`: both initial jobs had `steps: null` and `logs_url: null`; this provides no evidence of a Go formatting, test, or vet failure.
- Re-ran failed jobs through GitHub Actions. The retry is now queued; at handoff time the Windows job is queued and has not produced steps or logs.
- Re-read `TestNestedByValObjectForwardingKeepsEachReferenceSlotIndependent`: it exercises three distinct reference slots while preserving shared object-instance mutation. The assertions are coherent with the intended ByVal object-reference contract; no runtime change is justified without an executable failing result.
- No local Go tests were run. Do not mark this test or the current branch as verified.
- Next: inspect the retry after jobs start; if diagnostics become available, run the full Go 1.23 gates and fix concrete failures. If jobs again fail before step initialization, treat it as an Actions runner/service issue rather than changing interpreter semantics.

---

## 2026-12-06 — Nested ByVal object reference forwarding

- Added `TestNestedByValObjectForwardingKeepsEachReferenceSlotIndependent` in `internal/interpreter/byval_object_nested_forwarding_test.go`.
- Three parameter/reference slots are checked: caller, outer ByVal procedure, and inner ByVal procedure. The inner call mutates the shared object then sets its own local parameter to `Nothing`; the outer procedure must still mutate the same object. Caller should retain the object and observe Value 41 → 43.
- Test commit: `376f63dd`; devlog: `docs/devlog/DEVLOG_2026-12-06_BYVAL_OBJECT_NESTED_FORWARDING.md`.
- CI run `47572172203`: Linux and Windows jobs again failed with no executed steps and no logs. No local Go tests were run; this test is not verified as passing.
- Next: investigate Actions runner/job startup; when jobs execute, inspect the diagnostics artifacts and address concrete test failures.

---

## 2026-12-06 — ByVal object instance mutation versus local slot rebinding

- Added `TestByValObjectParameterSharesInstanceMutationsButNotReferenceRebinding` in `internal/interpreter/byval_object_parameter_shared_instance_test.go`.
- The ByVal `Object` parameter mutates a public field (caller should observe 41 → 42), then sets its local reference to `Nothing` (caller variable should remain an object). This separates shared instance state from copied parameter-slot state.
- Test commit: `99876666`; devlog: `docs/devlog/DEVLOG_2026-12-06_BYVAL_OBJECT_INSTANCE_MUTATION.md`.
- No local Go tests were executed; this is not yet a passing-test claim.
- Next: inspect Actions for this commit. If the runner starts, use uploaded logs/artifacts to verify the new test. If not, continue diagnosing runner assignment rather than altering runtime behavior without a failing reproduction.

---

## 2026-12-06 — CI diagnostic artifacts and runner startup

- Updated `.github/workflows/ci.yml`: Linux and Windows jobs now capture gofmt, `go test ./...`, and `go vet ./...` output and upload diagnostics with `if: always()` (14-day retention).
- Latest run `47571826195` for workflow commit `0b5bef2d` failed before any step. The Jobs API reports `steps: []`, `runner_id: 0`, and an empty `runner_name` for both Ubuntu and Windows jobs. No artifacts exist. This points to a runner/job startup failure, not a demonstrated Go test failure.
- Devlog: `docs/devlog/DEVLOG_2026-12-06_CI_DIAGNOSTIC_ARTIFACTS.md`.
- No local Go tests were run; workflow syntax was reviewed, but no successful Actions execution is available.
- Next: retry the latest run; verify runner assignment. If jobs reach steps, inspect uploaded diagnostics before making runtime changes.

---

## 2026-12-06 — ByVal object CI retry diagnostics

- Reviewed existing `TestInterfaceTypedByRefAndByValArgumentsPreserveReferenceSemantics` (`49acf8cb`): its ByVal Echo path already checks preservation of the underlying object identity, so no duplicate identity-only test was added.
- Re-ran failed jobs for workflow run `47571501034`; both Go 1.23 jobs failed again. Job metadata still has `steps: null` and `logs_url: null`; direct log retrieval returns `BlobNotFound`. Cause remains unknown.
- Diagnostic note added to `docs/devlog/DEVLOG_2026-12-06_BYVAL_OBJECT_PARAMETER_SLOT_ISOLATION.md`.
- No local Go tests were executed; do not mark the test passed.
- Next: recover actionable CI diagnostics (inspect workflow configuration / runner setup) before making runtime changes; continue ByVal object semantics only where coverage is distinct from the existing Echo and rebinding tests.

---

## 2026-12-06 — ByVal object parameter reference-slot isolation

- Added `TestByValObjectParameterRebindingDoesNotReplaceCallerReference` in `internal/interpreter/byval_object_parameter_rebinding_test.go`.
- An interface-typed caller variable refers to `ByValOriginalObject`; the ByVal callee rebinds its local parameter to `ByValReplacementObject`. The caller must still refer to the original instance.
- Test commit: `8e5d999b`; devlog: `docs/devlog/DEVLOG_2026-12-06_BYVAL_OBJECT_PARAMETER_SLOT_ISOLATION.md`.
- This covers ByVal object-reference slot semantics, not UDT object fields. Verify VBA's UDT member restrictions before introducing such a test. No local Go test execution or production runtime change is claimed.
- Next: inspect CI; add object-identity preservation coverage for ByVal parameters and confirm UDT declaration rules.

---

## 2026-12-06 — ByVal snapshot of a complete UDT array element

- Added `TestByValUDTArrayElementNestedMutationDoesNotWriteBack` in `internal/interpreter/udt_array_element_byval_snapshot_test.go`.
- The complete `records(0)` UDT value is passed ByVal through a Variant parameter. Mutating the nested field in the callee should leave caller `records(0).Payload.Value` at 11 while the callee observes 111.
- Test commit: `ec5ac097`; devlog: `docs/devlog/DEVLOG_2026-12-06_BYVAL_UDT_ARRAY_ELEMENT_SNAPSHOT.md`.
- CI run was queued at first inspection; no local Go test execution and no passing-test claim.
- Next: inspect CI, then add object-valued UDT field coverage to separate value-copy behavior from object identity.

---

## 2026-12-06 — Mixed argument passing for nested fields in UDT array elements

- Added `TestUDTArrayElementNestedFieldMixedByRefAndByVal` in `internal/interpreter/udt_array_element_nested_field_mixed_passing_test.go`.
- The same `records(0).Payload.Value` is passed twice ByRef and once ByVal. Starting at 3, the caller field is expected to become 8 through the two live aliases; the local ByVal snapshot is expected to become 103 without writing back.
- Test commit: `426b1abd`; test-state correction: `f95b29ac`; devlog: `docs/devlog/DEVLOG_2026-12-06_UDT_ARRAY_ELEMENT_MIXED_ARGUMENTS.md`.
- This is regression coverage only. No local Go test execution and no production runtime change are claimed.
- Next: verify CI, then add whole-UDT ByVal snapshots for array elements and object-valued field identity coverage.

---

## 2026-12-06 — ByVal UDT nested-field isolation

- Added `TestByValUDTParameterNestedFieldMutationDoesNotWriteBack` in `internal/interpreter/udt_byval_nested_field_isolation_test.go`.
- The callee receives a nested UDT ByVal, mutates `record.Payload.Value` from 7 to 107, and records the callee-local result. The caller's original field is expected to remain 7.
- Test commit: `12c5c89d`; devlog: `docs/devlog/DEVLOG_2026-12-06_BYVAL_UDT_NESTED_FIELD_ISOLATION.md`.
- This is coverage, not a passing-test claim. No local Go test was executed and no production runtime code changed.
- Next: inspect the CI result; if actionable and failing, trace ByVal materialization and nested-field l-value storage; if passing, extend to UDT arrays.

---

## 2026-12-06 — Nested UDT mixed ByRef aliases and ByVal snapshot

- Added `TestNestedUDTFieldByRefAliasesRemainLiveBesideByValSnapshot` in `internal/interpreter/udt_nested_field_mixed_byref_byval_test.go`.
- One nested UDT field is supplied twice ByRef and once ByVal. The test checks that the two ByRef parameters continue to address the same caller field (final value 6 from initial value 2), while the ByVal copy can be changed and observed locally (102) without writing back to the caller field.
- Test commit: `b837ccf2`; devlog: `docs/devlog/DEVLOG_2026-12-06_NESTED_UDT_MIXED_BYREF_BYVAL.md`.
- No production runtime change and no local Go test execution in this pass. CI verification is pending; do not mark the test passed without actionable runner logs.
- Next: verify the focused test, then extend mixed alias coverage to nested UDT fields inside UDT arrays and ByVal UDT snapshots.

---


## 2026-12-06 — Nested UDT field ByRef alias forwarding

- Added `TestDuplicateNestedUDTFieldByRefAliasesSurviveForwarding`: the same nested UDT field (`source.Payload.Value`) is passed twice ByRef and forwarded through an outer procedure to an inner procedure; writes through either alias must affect the same field.
- Inspected `resolveUDTFieldParent` and `udtFieldCell`: nested field proxies re-read and write back through their parent cells, composing the storage path recursively. No production runtime change is claimed without a failing reproduction.
- Also corrected the missing composite-literal closing brace in the preceding array-element alias test.
- Test commit: `0b25e50c`; array test correction: `538e659b`; devlog: `docs/devlog/DEVLOG_2026-12-06_NESTED_UDT_FIELD_BYREF_ALIAS.md`.
- CI run `47557379126` failed but runner steps/logs must be inspected; no local Go test execution was performed.

---


## 2026-12-06 — Duplicate array-element ByRef aliases

- Added `TestDuplicateArrayElementByRefAliasesSurviveNestedForwarding`: the same typed array element is passed as two ByRef arguments, forwarded through an outer procedure, and mutated/read through both aliases in the inner procedure.
- Inspected `resolveLValue`: array-element proxies read and write through the original base cell on each access, rather than retaining a detached array snapshot. This pass adds focused regression coverage; no production change is claimed without a failing reproduction.
- Test commit: `17e78679`; devlog: `docs/devlog/DEVLOG_2026-12-06_ARRAY_ELEMENT_DUPLICATE_BYREF_ALIAS.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Nested forwarding of distinct interface views

- Added `TestDifferentInterfaceViewsRetainIdentityThroughNestedByRefForwarding`.
- Two independently stored variables expose one concrete object through different interface contracts. The outer procedure forwards both ByRef parameters to an inner procedure, which checks identity with VBA `Is` and conditionally writes the reference back.
- The caller verifies that the interface views still identify the same concrete object after nested forwarding and typed write-back.
- Test commit: `a5cb04d5`; devlog: `docs/devlog/DEVLOG_2026-12-06_NESTED_INTERFACE_VIEW_BYREF_IDENTITY.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Interface object identity versus ByRef storage identity

- Added `TestDistinctInterfaceByRefSlotsShareObjectIdentityNotStorage`.
- Two different interface variables initially refer to the same concrete object. A ByRef procedure confirms identity with `Is`, replaces one parameter, and verifies the other caller variable still refers to the original object.
- This separates VBA object identity from variable-storage identity: interface views can identify one object without making independently declared variables aliases.
- Reviewed `interface_view.go`, `external_interface_view.go`, and the ByRef argument binding path. Existing wrappers preserve concrete object identity, while ByRef binds caller variable cells; no production change is claimed.
- Test commit: `b62c5c52`; devlog: `docs/devlog/DEVLOG_2026-12-06_INTERFACE_BYREF_STORAGE_IDENTITY.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Duplicate interface-valued ByRef aliases

- Added `TestDuplicateInterfaceByRefArgumentsShareReferenceReplacement`.
- The same interface-typed caller variable is passed to two ByRef parameters. The callee replaces the object through one parameter, observes that replacement through the other alias, and replaces it again.
- Reviewed the runtime binding path: `bindProcedureArgumentValue` retains the resolved caller `*variable`, and `invokeProcedureDeclaration` binds each ByRef parameter to that reference using `frame.BindReference`. No production runtime change was needed for this path in this pass.
- Test commit: `5cbd40f0`; devlog: `docs/devlog/DEVLOG_2026-12-06_INTERFACE_DUPLICATE_BYREF_ALIAS.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Nested forwarding of duplicate ByRef aliases

- Added `TestDuplicateByRefAliasesSurviveNestedProcedureForwarding`.
- The caller passes one variable to two ByRef parameters; the outer procedure forwards both aliases through separate nested procedure calls.
- The nested writes must remain visible through the shared original caller storage, proving that alias identity survives multiple invocation boundaries.
- Test commit: `8220b80c`; devlog: `docs/devlog/DEVLOG_2026-12-06_NESTED_BYREF_ALIAS_FORWARDING.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Duplicate ByRef argument aliasing

- Added `TestSameCallerVariablePassedToTwoByRefParametersRemainsAliased`.
- The same caller variable is passed to two ByRef parameters; the second parameter must observe the first parameter's completed write.
- This guards against treating repeated ByRef arguments as independent snapshots when both designate the same caller storage.
- Test commit: `e237b2ce`; devlog: `docs/devlog/DEVLOG_2026-12-06_DUPLICATE_BYREF_ARGUMENT_ALIAS.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Interface ByRef writes remain visible after later errors

- Added `TestInterfaceTypedByRefReplacementRemainsVisibleAfterLaterError`.
- The callee validly replaces an interface-typed ByRef argument and then raises a later runtime error; the caller must observe the replacement despite the error.
- This explicitly distinguishes invalid-assignment atomicity from blanket rollback: VBA ByRef aliases are live references, and completed assignments are not generally undone by a later procedure error.
- Test commit: `06d05d73`; devlog: `docs/devlog/DEVLOG_2026-12-06_INTERFACE_BYREF_ERROR_VISIBILITY.md`.
- No local Go test execution was performed; CI verification is pending.

---


## 2026-12-06 — Interface-valued Property Get ByRef write-back

- Added `TestInterfaceValuedPropertyGetPassedByRefWritesBackThroughSetter`.
- The test passes a writable interface-valued Property Get to a ByRef helper, replaces the object, and verifies that the matching Property Set publishes the new concrete object.
- Test commit: `aabd5766`; devlog: `docs/devlog/DEVLOG_2026-12-06_INTERFACE_PROPERTY_BYREF_WRITEBACK.md`.
- No local Go test execution was performed; CI verification is pending.

---

## 2026-12-06 — Interface ByRef invalid replacement

- CI run `47555801954` initially returned two failed jobs with `steps: null` and `logs_url: null`; failed jobs were re-run (attempt 2 is queued at handoff time). Verification remains pending.

- Added `TestInterfaceTypedByRefRejectsNonImplementingReplacementWithoutWriteback`.
- A procedure receives an interface-typed variable ByRef and attempts to assign an unrelated concrete class. The test requires failure and verifies the caller retains its original implementing object.
- Test commit: `1b0e46b1`; devlog: `docs/devlog/DEVLOG_2026-12-06_INTERFACE_BYREF_INVALID_REPLACEMENT.md`.
- No local Go test was run. Verification is pending; do not describe the test as passing until a runner produces test logs.
- Next: cover interface-valued Property Get results passed ByRef, including whether the host property reference is written back or treated as a temporary according to VBA-compatible semantics.

---

## 2026-12-06 — Interface ByRef / ByVal reference semantics

- Added `TestInterfaceTypedByRefAndByValArgumentsPreserveReferenceSemantics`: a service receives interface-typed parameters and reassigns them with `Set`.
- ByRef case verifies the caller's interface variable is rebound to the replacement concrete object.
- ByVal case verifies local rebinding does not change the caller's variable.
- Echo case verifies passing and returning an interface ByVal preserves the exact concrete object identity.
- Commit: `49acf8cb`; devlog: `DEVLOG_2026-12-06_INTERFACE_BYREF_BYVAL.md`.
- CI run `47551296910` reported both Go 1.23 jobs failed without step/log metadata; failed jobs re-run requested. No local Go test result; verification pending.
- Next: test interface-valued object properties passed ByRef and rejection of assignments from objects that do not implement the declared interface, including no-write-on-failure behavior.

---

## 2026-12-06 — Optional indexed interface properties

- Added `TestImplementsOptionalIndexedPropertyUsesContractDefault`: Optional index parameters with defaults are exercised through interface Property Get/Let, both omitted and explicitly supplied by named argument. Implementation parameter names differ from the interface names.
- Commit: `a6cb9a4d`; devlog: `DEVLOG_2026-12-06_OPTIONAL_INTERFACE_PROPERTIES.md`.
- CI run `47550967771` reported both Go 1.23 jobs failed but exposed no steps/logs. Failed jobs were re-run; no local Go test execution. Verification pending.
- Next: inspect object argument binding and add interface-typed ByRef reassignment and ByVal identity tests only after confirming how interface-typed variables are represented at runtime.

---

## 2026-12-06 — Interface property isolation and indexed Property Set

- Added a multi-interface runtime regression: one concrete class implements `ILeftValue` and `IRightValue`; both expose `Value`, but their private accessor dispatch remains isolated and stores independent values.
- Added indexed object Property Set runtime coverage. Interface parameters `index/value` map to implementation parameters `slot/position/newChild`, and Property Get preserves the assigned host-object reference identity.
- Corrected the Property Set mismatch registration test to validate a complete Get/Set pair: the interface uses FirstObject on both accessors, while the implementation setter incorrectly accepts SecondObject. Failed registration must not publish the class.
- Commits: `7c84b255`, `12054a79`, `866aed25`, `422bad7a`; devlog: `DEVLOG_2026-12-06_INTERFACE_PROPERTY_ISOLATION.md`.
- Workflow lookup for the latest test commit returned no run yet. No local Go execution; verification remains pending.
- Next: audit interface-view conversion through ByRef/ByVal boundaries, concrete object identity, and Optional indexed setter parameters.

---

## 2026-12-06 — Implements property signature validation

- Added table-driven negative registration coverage for interface Property Get return types, indexed getter parameter types, Property Let value types (indexed and non-indexed), and Property Set object value types.
- Every rejected implementation is checked for registry atomicity.
- Added positive registration coverage showing interface Property Get/Let parameters can be renamed in the Private implementation when the remaining signature metadata matches.
- Test commits: `3d781ae9`, `b94d7fd5`; devlog: `DEVLOG_2026-12-06_IMPLEMENTS_PROPERTY_SIGNATURES.md`.
- Runtime assessment: `validateInterfaceImplementation` already delegates to `sameProcedureSignature`, which compares accessor kind, return type, parameter count/types, passing mode, Optional/ParamArray metadata, array shape/bounds and defaults while ignoring parameter names. This batch adds focused property regression coverage; no runtime code changed.
- CI run `47550516404` failed without job steps/logs; failed jobs were re-run. No local Go execution; verification pending.
- Next: cover indexed Property Set mapping and same-named properties across multiple implemented interfaces, then test interface-view conversion through ByRef/ByVal boundaries.

---

## 2026-12-06 — Property Get/Set value-type compatibility

- Fixed `validatePropertyAccessorContracts`: a Property Set now requires a matching Property Get whose return type is Object, a class type, or Variant.
- When neither side is Variant, the getter return type and setter's final value parameter must match. Variant remains supported as the flexible object-value type.
- Added negative registration tests for scalar getter + object setter and mismatched concrete object types. Both verify failed registration leaves the class registry unchanged.
- Existing Variant Get + Object Set coverage remains the positive compatibility guard.
- Runtime commits: `443e91f5`, `0c6a115e`; test commits: `a07020ae`, `1b1cc7e5`; devlog: `DEVLOG_2026-12-06_PROPERTY_SET_CONTRACT_VALIDATION.md`.
- CI run `47550235724` failed but returned no job steps/logs; failed jobs were re-run. No local Go execution. Verification remains pending.
- Next: expand interface accessor registration checks for indexed Property Get/Set and type compatibility.

---

## 2026-12-06 — Implements property accessor dispatch

- Added `internal/interpreter/class_interface_property_test.go`.
- `TestImplementsIndexedPropertyGetAndLetDispatch` exercises indexed scalar Property Get/Let through an interface-typed variable. The interface declares index parameter `index`; implementation accessors rename it to `key`/`slot`. The caller uses `index:=3`; expected getter result is 42 after storing 39.
- `TestImplementsObjectPropertySetPreservesReferenceIdentity` assigns a host object through interface Property Set and verifies Property Get returns the identical object reference.
- Test commits: `9f53819d`, `2e89280f`; devlog: `DEVLOG_2026-12-06_INTERFACE_PROPERTY_DISPATCH.md`.
- CI run `47549913317` failed but both jobs returned `steps: null` and `logs_url: null`; failed jobs were re-run. No local Go test was executed. Verification remains pending.
- Next: add negative interface accessor coverage (missing or incompatible Property Get/Let/Set) and validate failed calls do not mutate state.

---

## 2026-12-06 — Implements named-argument validation before mutation

- Added `TestInterfaceDispatchRejectsInvalidNamedArgumentsBeforeByRefMutation`.
- Covers unknown interface parameter name, duplicate binding, and positional-after-named ordering through an interface-typed receiver.
- Every case asserts the call fails and the caller's ByRef target remains unchanged at 10.
- Test commit: `9ab06ffc`; details appended to `DEVLOG_2026-12-06_INTERFACE_NAMED_ARGUMENTS.md`.
- No local Go execution; CI must be inspected. Do not mark tests passed without actual runner logs.
- Next: investigate Property Get/Let/Set dispatch through Implements, especially indexed properties and setter final-value parameter handling.

---

## 2026-12-06 — Named argument mapping through Implements interface

- Added `TestInterfaceDispatchMapsNamedArgumentsUsingContractParameterNames`.
- The interface exposes parameter names `target` and `amount`; the Private implementation deliberately uses `destination` and `increment`.
- The caller invokes the interface in reverse named-argument order: `service.Apply(amount:=7, target:=counter)`.
- The implementation adds the Optional argument to the ByRef target; expected caller value is 17 from initial value 10.
- This directly checks that named-argument resolution uses the interface contract's public parameter names and still forwards values to renamed implementation parameters.
- Test commit: `77ebb345`. No local Go execution was run; CI must be checked for this commit and tests remain unverified until runner output is available.
- Devlog: `DEVLOG_2026-12-06_INTERFACE_NAMED_ARGUMENTS.md`.
- Next: verify interface named-argument failures (unknown name, duplicate binding, positional-after-named) do not enter the implementation or mutate ByRef arguments.

---

## 2026-12-06 — End-to-end Implements argument dispatch

- Added `TestInterfaceDispatchPreservesByRefOptionalAndParamArrayArguments` to `internal/interpreter/class_registration_test.go`.
- Registers the implementation before its interface through `RegisterClassModules`, declares the receiver as the interface type, and invokes the method through that interface.
- The call omits an Optional argument while supplying two ParamArray values. The implementation adds the Optional default and both packed values to a ByRef caller variable; expected caller value is 22.
- This exercises interface dispatch, implementation parameter-name remapping, Optional default binding, ParamArray indexing, and ByRef writeback in one runtime-level regression.
- Test commit: `d06a2e69`. No local Go test was run; CI status is pending. Do not report as passing until runner output is available.
- Next: add named-argument invocation through the interface, then split failures into focused tests if the broad end-to-end fixture exposes an unsupported syntax/runtime edge.
- Devlog: `DEVLOG_2026-12-06_INTERFACE_DISPATCH_ARGUMENTS.md`.

---

## 2026-12-06 — Positive Implements ParamArray compatibility

- Added `TestRegisterClassModuleAcceptsMatchingParamArrayAndOptionalImplementsSignature`.
- The positive registration case combines a ByRef required argument, an Optional ByVal argument with the same default expression, and a final Variant ParamArray.
- Interface and implementation use different parameter names throughout, verifying that binding metadata—not implementation parameter spelling—defines compatibility.
- Test commit: `78fa2064`.
- The test has not been executed locally or confirmed by CI. Existing Actions runs have been failing without runner-step metadata; keep verification pending.
- Devlog: `DEVLOG_2026-12-06_IMPLEMENTS_PARAMARRAY_COMPATIBILITY.md`.

---

## 2026-12-06 — Implements parameter metadata compatibility

- Added `TestRegisterClassModuleRejectsIncompatibleImplementsParameterMetadata` covering ByRef/ByVal mismatches in both directions, ParamArray presence mismatches, Optional-vs-required mismatches, and differing Optional defaults.
- Added `TestRegisterClassModuleImplementsSignatureIgnoresParameterNames` to preserve the intentional rule that implementation parameter names may differ from interface names while their binding metadata remains compatible.
- The tests exercise public class registration and assert failed implementation registration does not mutate the class registry.
- Production signature comparison already checks Passing, Optional, ParamArray, array shape/bounds, default expression, and type; this batch locks those contract fields down with registration-level regressions.
- Code/test commit: `15648c01`.
- Latest Actions run `47549014706` still fails with both jobs exposing `steps: null` and `logs_url: null`. No local Go execution was available; the new tests are unverified.
- Devlog: `DEVLOG_2026-12-06_IMPLEMENTS_PARAMETER_METADATA.md`.

---

## 2026-12-06 — Class and property argument planning

- `classInstance.invokeCall` delegates to `bindPlannedProcedureArguments` and supplies `bindOptionalClassProcedureArgument` as its Optional strategy, preserving instance-scope defaults.
- `invokePropertySetter` now delegates caller-visible index layout to `planArgumentPositions`; it still binds the final Property Let/Set value parameter separately and retains host ByRef reference conversion.
- `invokeNamedProcedure` now delegates Host positional/named/ParamArray layout to `planHostProcedureArgumentPositions`. Its ByRef alias identity, staged writes, rollback, and output synchronization remain specialized and unchanged.
- Regression test covers positional-after-named property index rejection before mutation. Existing class suites cover ByRef, Optional defaults, ParamArray, and indexed setters.
- Go 1.23.2 is installed, but repository checkout failed because outbound DNS/network access to github.com is unavailable. Latest Actions run `47546460859` has no step/log metadata; the previous detailed run `47545865954` showed `runner_id: 0` and `steps: []`, so no test step ran. Verification remains pending.
- Devlog: `DEVLOG_2026-12-06_CLASS_PROPERTY_ARGUMENT_PLANNING.md`.

---

## 2026-12-06 — Shared procedure argument execution binder

- `context.go` now delegates planned source-call argument execution to `bindPlannedProcedureArguments` in `argument_binding_execute.go`.
- Planner validates all argument structure before evaluation; execution binder evaluates explicit arguments in source order, retains ByRef cells, packs ParamArray values, and evaluates omitted Optional defaults in the correct declaring-module context.
- Regression tests cover ByRef retention, ParamArray packing, and evaluation order.
- Commits: `e0a07570`, `0488ebbb`, `1688eb89`, `4b771870`.
- CI run `47545171295` exposes no job steps/logs despite failure. No local Go execution was available; do not claim pass.
- Devlog: `DEVLOG_2026-12-06_ARGUMENT_EXECUTION_BINDER.md`.

---

## 2026-12-06 — Unified argument planner

- `argument_binding_plan.go` now has a normalized input type and one `planArgumentPositions` algorithm shared by source procedure and Host Automation calls.
- Source and Host wrappers preserve their respective input semantics; Host's `HasReference` flag still prevents Missing placeholders from being bound to references.
- `argument_binding_plan_test.go` now asserts source/Host parity for positional/named arguments, ParamArray, Missing required parameters, and ordering failures.
- Commits: `e7c6c4ce`, `247a58c3`.
- No local Go execution was available. Do not claim tests pass until a functioning runner produces logs.
- Devlog: `DEVLOG_2026-12-06_UNIFIED_ARGUMENT_PLANNER.md`.

---

## 2026-12-06 — Property accessor signature validation

- `class_runtime.go`: class registration now applies the shared parameter validator to Property Get signatures and the full setter signature validator to Property Let/Set.
- The full setter validator catches duplicate names across the index slots and final assigned-value slot, case-insensitively.
- Regression coverage added to `property_setter_signature_test.go` and `class_registration_test.go`.
- Commits: `a7624444`, `84f5e7df`, `2fd97328`.
- CI run `47544494940` reports both Go 1.23 jobs failed but supplies no steps/logs. No local Go execution was available. Do not mark verification as passed.
- Devlog: `DEVLOG_2026-12-06_PROPERTY_ACCESSOR_SIGNATURE_VALIDATION.md`.

---

## 2026-12-06 — Procedure parameter signature validation

- Production code: `internal/interpreter/argument_parameter_validation.go` rejects duplicate parameter names case-insensitively and rejects default expressions on ParamArray declarations.
- Tests: `internal/interpreter/argument_parameter_validation_test.go` covers duplicate required names, duplicate Optional names, and defaulted ParamArray.
- Commits: `fee97664` and `47081c9e`.
- CI run `47544188358` marks both Go 1.23 jobs failed but returns no steps/log URLs. No local Go execution was available. Verification remains pending; do not claim pass or source-level failure.
- Devlog: `DEVLOG_2026-12-06_PARAMETER_SIGNATURE_VALIDATION.md`.

---

## 2026-12-06 — Qualified module Optional ByRef binding

- Added `TestQualifiedModuleOptionalByRefDefaultIsLocalAndSuppliedArgumentAliases` in `internal/interpreter/module_optional_default_integration_test.go`.
- A real qualified call from a caller standard module to an owner module checks that omitted Optional ByRef uses a local default (5 -> 6, caller counter stays 20), while an explicit supplied ByRef argument writes back (20 -> 21).
- Code commit: `163f132a`; development status and focused devlog updated.
- Actions run `47543912906` completed with both jobs failed, but both expose `steps: null` and `logs_url: null`; no actionable logs are available. No local Go test was run. Treat the test as unverified, not as a confirmed source failure.

---

## 2026-12-06 — Class Optional default Private-helper resolution

- Added `TestClassOptionalDefaultCanCallPrivateHelperInDeclaringClass` in `internal/interpreter/class_optional_default_helper_integration_test.go`.
- The class's Private `GetSeed` returns 40; the caller standard module has a same-named `GetSeed` returning 7. The class method's omitted Optional default calls `GetSeed() + 2`; expected value 42 checks class-instance scope and Private helper access.
- Test commit: `399d3cc3`; development plan/status and a focused devlog were updated.
- Latest code Actions run `47543616201` failed with both jobs returning no steps or logs. No local Go test was run. Treat as unverified, not as a source failure or a pass.
- Compatibility caveat: this is an internal scope-isolation probe; verify VBA's constant-expression restrictions before claiming arbitrary function calls are legal Optional defaults.

---

## 2026-12-06 — Qualified module Optional default integration

- Added `TestQualifiedModuleOptionalDefaultUsesDeclaringModuleDuringRealCall`.
- A real qualified call from `OptionalCaller` into `OptionalOwner` omits an Optional argument whose default is `seed + 2`; the two modules deliberately hold different private `seed` values (7 and 40).
- Expected result is 42; follow-up reads assert both module values remain unchanged, checking caller-state restoration.
- Commits: `d9c29cc0` (initial test), `d64f0816` (state-preservation assertions).
- No local Go test was run. Actions run `47543362007` failed without accessible steps/logs; direct log retrieval returned a missing-blob error. Do not infer a source failure or a pass.
- Latest Actions run `47543384704` (after the handoff update) also failed with both jobs exposing `steps: null` and `logs_url: null`; no actionable test output is available. Treat CI as infrastructure-blocked, not as a source-level test failure. Continue targeted code review without claiming test success.

---

## 2026-12-06 — Class Optional default shadowing integration

- Added `TestClassOptionalDefaultResolvesInstanceFieldInsteadOfCallerShadow` in `internal/interpreter/class_arguments_test.go`.
- Class field `seed=40` shadows caller `seed=7`; omitted Optional default `seed + 2` must resolve to 42, and caller `seed` must remain 7.
- Existing related test: `TestClassMethodOptionalDefaultUsesInstanceScope`.
- Code commit: `c80930b2`.
- No Actions run was returned and no local Go test was run. New test remains unverified.
- Next: inspect standard-module optional default invocation path and verify module ownership for defaults through a real module procedure call; do not infer correctness solely from helper-level tests.

---

## 2026-12-06 — Optional default evaluation scope

- Added `TestBindOptionalProcedureArgumentUsesOwnerModuleAndRestoresCaller`: owner module `seed=40` shadows caller `seed=7`; Optional default `seed + 2` must produce 42 and restore caller Variables/currentModule/Options.
- Added `TestBindOptionalProcedureArgumentRestoresCallerAfterDefaultError`: a name present only in caller scope must not resolve while evaluating the owner's default; caller environment must be restored after error.
- Code commit: `0084591f`.
- No Actions run was returned for this commit and no local Go test was run. Tests remain unverified.
- Next: run focused tests under Go 1.23; inspect actual argument binding callers for module/class owner selection and test the same behavior through a real procedure invocation, not only the binding helper.

---

## 2026-12-06 — Named arguments and omitted Optional mixed binding

- Added `TestStandardProcedureNamedMixedFixedStringByRefWithOmittedOptional` in `internal/interpreter/fixed_string_byref_test.go`.
- The procedure receives the same fixed-width caller variable through two ByRef parameters supplied in reverse named order; a trailing Optional ByVal String is omitted and its local default is mutated. Caller storage is asserted to reflect ByRef writes only.
- Code commit: `5fa675db`.
- No Actions run was returned for this commit at inspection time and no local Go test was run. The VBA fixture's parser/runtime acceptance is therefore unverified.
- Next: obtain executable test output; then add Optional Variant/Missing and invalid named-binding recovery cases. Do not assume this new fixture passes merely because the commit succeeded.

---

## 2026-12-06 — Fixed-width String array-element mixed binding

- Added `TestStandardProcedureMixedFixedStringArrayElementAliasesAndByValSnapshot`: one `String * 5` array element is supplied as two ByRef aliases and one ByVal snapshot; the two ByRef writes are retained and the ByVal write is isolated.
- Added `TestStandardProcedureForwardedMixedFixedStringArrayElementAliasesAndByValSnapshot`: same case forwarded through `Forward`.
- Code commit: `e31b6767`.
- No Actions run was returned for this commit at inspection time and no local Go test was run. Treat both tests as unverified.
- Next: combine named/optional argument binding with mixed array-element parameters, then obtain actionable CI diagnostics.

---

## 2026-12-06 — Mixed typed UDT-array parameter identity

- Added `TestMixedByRefUDTArrayAliasesAndByValSnapshotAcrossFrames` in `internal/interpreter/udt_parameter_execution_test.go`.
- A typed UDT array is passed as two ByRef aliases and one ByVal snapshot, forwarded through `Forward` to `MutateInner`; caller UDT fields should reflect only the ByRef mutations.
- Code commit: `dbe33a70`.
- Actions run `47539822040` concluded failure for both Go 1.23 and Windows Native Automation jobs, but job metadata exposed no steps or logs. Treat the test as unverified.
- Next: establish a functioning CI/local test path; then cover fixed-width String array elements and nested UDT fields in mixed parameter calls.

---

## 2026-12-06 — Mixed array alias forwarding

- Added `TestStandardProcedureMixedByRefAliasesAndByValArraySnapshot`: one dynamic array is passed as two ByRef aliases plus one ByVal snapshot; caller sees writes through both aliases but not the snapshot mutation.
- Added `TestStandardProcedureForwardedMixedByRefAliasesAndByValArraySnapshot`: same identity topology forwarded through an intermediate procedure frame.
- Code commits: `f7f23c99`, `17666a0f`.
- Actions run `47539560770` for the first test ended with both Go 1.23 and Windows Native Automation jobs failing; neither job exposed steps/logs. No run was returned for the second test commit. Treat both tests as unverified.
- Next: get actionable CI diagnostics; then cover mixed ByRef aliases and ByVal copies for UDT arrays and fixed-width String array elements.

---

## 2026-12-05 — Mixed parameter binding and call recovery

- Added `TestStandardProcedureMixedByRefByValFixedStringSameArgumentIsIsolated`: one caller `String * 5` is passed to both ByRef and ByVal parameters; the ByRef callee mutation is written back and ByVal-local mutation is isolated.
- Added `TestStandardProcedureByRefBindingFailureDoesNotPoisonNextCall`: a failed second-argument ByRef binding is followed by a valid call; both pre- and post-call frame restoration are asserted.
- Code commits: `0e912419` and `d858d155`.
- Actions run `47539351163` for the mixed-parameter test concluded failure. Inspect jobs/logs before interpreting; no successful verification is established. No run was returned for the recovery test at inspection.
- Next: diagnose CI infrastructure or test failure from actual logs, then broaden mixed alias coverage.

---

## 2026-12-05 — Fixed-string ByVal isolation

- Added `TestStandardProcedureByValFixedStringDoesNotWriteBack`: a `String * 5` caller value is passed ByVal, modified by RSet in the callee, and asserted unchanged in caller storage.
- Code commit: `6ae23a94`.
- The preceding forwarded-local ByRef test is in `1517264c`; Actions run `47539144681` completed with both jobs failing before any steps/logs were available. No successful test evidence.
- No workflow run was returned for `6ae23a94` at inspection time.
- Next: validate the fixed-string ByVal case and then cover one procedure call containing both ByRef and ByVal parameters that receive the same source variable.

---

## 2026-12-05 — Forwarded local fixed-string ByRef

- Added `TestStandardProcedureForwardedByRefFixedStringLocalVariablePreservesWidth`.
- A local `String * 5` is passed through `Forward` to `Assign`; `RSet` updates the original local storage and the test checks the copied result is `  abc`.
- Code commit: `1517264c`.
- GitHub Actions run `47539144681` was queued at inspection; verification is pending.
- Next: inspect that run, then add mixed ByRef/ByVal alias-isolation coverage.

---

## 2026-12-05 — Nested UDT and local fixed-string ByRef coverage

- Added `TestStandardProcedureByRefFixedStringNestedUDTFieldPreservesWidth`: `record.Details.Name` is passed ByRef and updated by LSet.
- Added `TestStandardProcedureByRefFixedStringLocalVariablePreservesWidth`: a procedure-local `String * 5` is passed ByRef and updated by RSet.
- Commit: `c138ba34`.
- No local Go tests were run, and no Actions run was returned for this commit at inspection time. Treat both tests as unverified.
- Next: add local-variable forwarding through multiple procedures, then obtain actual Go 1.23 test output. Do not claim Office compatibility without differential testing.

---

## 2026-12-05 — Follow-up correction to forwarded UDT ByRef fixture

- Corrected the newly added Go test fixture's embedded VBA source separators from literal backslash sequences to actual newlines.
- Correction commit: `af77a575`.
- The test remains unverified: no workflow run is currently associated with this correction commit, and no local Go execution was performed.

---

## 2026-12-05 — Forwarded fixed-string ByRef through a UDT array field

- Added `TestStandardProcedureForwardedByRefFixedStringUDTArrayFieldPreservesWidth`.
- The test passes `records(1).Name` through a `Forward(ByRef target As String * 5)` procedure into a second procedure, then applies `RSet`.
- It verifies the original UDT array field receives the padded value `  abc`, covering reference identity across the UDT-array l-value and nested procedure frame.
- Commits: `c28a2088` (regression), `e77449e4` (work-batch record).
- No local Go tests were run. Latest checked Actions run `47538721851` had both jobs fail with `steps: null` and no logs; this is not evidence of a source/test failure or a pass.

Next: expand the fixed-string ByRef matrix to nested UDT fields and procedure-local storage, then obtain an actual Go 1.23 test run. Keep Office differential claims separate from interpreter-only coverage.

---

undefined

- Follow-up: `ReadMember` routes implicit Property Get calls through `invokeCall` (zero supplied source arguments), ensuring Optional getter defaults use the same class-scope binder as explicit calls. Regression test: `TestImplicitPropertyGetUsesSharedOptionalArgumentBinder`.


---

## 2026-12-06 — Host named Property Get through typed interfaces

- Added `ReadMemberWithNamedArguments` to the stable `HostObject` API.
- `classInterfaceView` now validates the requested Property Get against the static interface contract and remaps named arguments from interface parameter names to the private implementation's parameter names before invoking the shared Host binder.
- The returned argument values are copied back while preserving the original interface-facing names and references.
- Regression test: `TestHostObjectNamedPropertyGetThroughInterfaceView`.
- Commits: `49efad78`, `4e779816`, `8a93e2c8`.
- CI run `47547395046` failed before creating job steps; both jobs expose `steps: null` and no logs. No local Go test was run. Treat the change as unverified until an actual Go 1.23 run is available.
- Next: complete parity tests for interface-view named Property Let/Set and ByRef write-back, then obtain actionable CI output before expanding Automation dispatch behavior.


---

## 2026-12-06 — Interface Host argument validation follow-up

- `InvokeMemberWithNamedArguments` now rejects unknown named arguments against the static interface declaration instead of forwarding them to the implementation binder.
- Added regression coverage for unknown method names and named interface Property Get ByRef write-back with interface-to-implementation parameter-name translation.
- Commits: `7088bd86`, `7f9ae1dd`, `453855ef`.
- Latest Actions run `47547583817` failed with both jobs lacking steps/log URLs. A failed-job rerun was requested; inspect its result before treating verification as complete. No local Go tests were run.
- Next: validate interface Property Set and object assignment semantics; then consolidate parameter remapping into one helper to avoid drift among method, getter, and setter host entry points. Obtain a real Go 1.23 test result before claiming the implementation is verified.


---

## 2026-12-06 — Shared Host argument remapping

- Unified named-argument mapping for interface-view Property Get, InvokeMember, and Property Let/Set using `remapHostInterfaceArguments`.
- The helper clones caller arguments, preserves positional argument names and values, maps public interface names to private implementation names, and rejects unknown names or missing implementation parameter slots.
- Added helper-level regression test for reordered arguments, immutability, unknown names, and incompatible signatures.
- Commits: `b3547744`, `51b52bec`.
- No successful Go test evidence yet; latest CI runs have failed before producing step/log metadata. Do not mark this change verified until a real Go 1.23 run completes.
- Next: inspect interface Property Set semantics and add end-to-end object assignment coverage; continue Automation dispatch mapping after interface behavior is validated.


---

## 2026-12-06 — Property Set object assignment regression

- Added `TestHostObjectNamedPropertySetThroughInterfaceView`: a typed interface Property Set receives a named Object argument, stores it in the implementation, and returns the same object identity through Property Get.
- Commit: `56039c70`.
- Verification is pending; do not treat the test as passing until a real Go 1.23 test run is available.
- Next: validate object Set through default-member assignment and AST-based VBA call paths, then inspect COM invocation-kind mapping and DISPIDs.


---

## 2026-12-06 — AST interface dispatch and object assignment

- AST-level interface named-argument remapping now validates names against the static contract and rejects unknown names or incompatible implementation parameter slots.
- Method invocation and indexed Property Let/Set AST paths now propagate remapping failures instead of silently forwarding unrecognized names.
- Added regression tests for AST remapping and full VBA syntax object assignment: `Set slot.Value = payload`, followed by reading the same object through the interface.
- Commits: `af595ce5`, `0c92d817`.
- No test pass claimed; CI job metadata still lacks logs/steps and local Go tests were not run.
- Next: extend the AST syntax coverage to indexed/default-member object assignment (`Set slot(index) = payload`), then map COM invocation kinds and DISPIDs against the host adapter contract.


---

## 2026-12-06 — Default indexed interface object assignment

- Added end-to-end coverage for default indexed object Property Set through VBA syntax: `Set slot(1) = payload` followed by `Set result = slot(1)`.
- The fixture uses an interface default member marked with `VB_UserMemId = 0` and verifies object identity across Property Set/Get dispatch.
- Commit: `390d7a2b`.
- No passing test result claimed; Actions currently provides no usable step/log details and local Go tests were not run.
- Next: add named index and named assigned-value arguments to the same default-member path, then validate default Property Get/Set error and ByRef propagation before extending Automation metadata coverage.


---

## 2026-12-06 — Named default-member index argument

- The default indexed object assignment regression now exercises `Set slot(index:=1) = payload` and `Set result = slot(index:=1)`, rather than positional-only syntax.
- Public interface parameter `index` maps to implementation parameter `position` for both Property Set and Property Get; object identity remains the assertion target.
- Commit: `f4d9faeb`.
- Verification pending; no local Go test execution and no actionable Actions logs are available.
- Next: add an AST-level negative test proving an unknown named default-member index is rejected before reaching the implementation, then broaden named-argument coverage to optional/default and ByRef index parameters.


---

## 2026-12-06 — ByRef default-member index aliasing

- Expanded the named default-index interface test to exercise ByRef aliasing end to end. The interface parameter `index` maps to implementation parameter `position`; the implementation increments it, and the caller's `row` must reflect the change.
- The same test continues to verify that the assigned object is returned unchanged by the default Property Get.
- Commits: `44c1eed0`, `bde8e47e`, `395f7b59`.
- No test pass claimed; local Go tests were not run and Actions diagnostics remain unavailable.
- Next: add the matching negative case for an unknown named argument in a real default-member call, then test Optional index omission/default evaluation through an interface view.


---

## 2026-12-06 — AST negative coverage for default-member named arguments

- Added a VBA-level negative test for `slot(unknownIndex:=1)` on a typed interface default member. It asserts `errors.Is(err, ErrUnsupportedArgument)`.
- This complements the successful named-index mapping and ByRef writeback tests: valid interface names are translated to implementation names, while unknown names are rejected at the AST dispatch boundary.
- Commit: `799fc0ed`.
- No passing test claim; local Go tests have not been run.
- Next: verify Optional default arguments through interface Property Get/Set, including the case where the interface and implementation use different parameter names, then assess whether interface compatibility validation should compare Optional/ParamArray/ByRef metadata at registration time.


---

## 2026-12-06 — Optional defaults through interface Property Let/Get

- Added an end-to-end regression test for omitted Optional index arguments through a typed interface view. The contract parameter `index` maps to implementation parameter `position`; both accessor declarations use the same default expression.
- The test assigns `slot.Value = 10` and reads `slot.Value()`, expecting the default index to be applied by both accessors.
- Commit: `d3b7baa9`.
- No passing test claim; local Go tests have not been run.
- Next: cover explicit named Optional arguments through the interface view, then add direct signature-compatibility tests for ParamArray and ByRef metadata so interface registration rejects incompatible implementations before invocation.


---

## 2026-12-06 — CI runner startup investigation

- Investigated Actions run `47572172203` after the nested ByVal object-forwarding test.
- Both Linux and Windows jobs completed in approximately two seconds with `runner_id: 0` and `steps: []`; neither reached checkout, Go setup, formatting, tests, vet, or artifact upload.
- The workflow YAML uses ordinary GitHub-hosted runners. Current evidence indicates job/runner provisioning failure, not a source-level test failure. No workflow command change is justified by this run.
- Recorded details in `docs/DEVLOG_2026-12-06_CI_RUNNER_STARTUP.md`.
- Documentation commit: `e2bb94dd`.
- Verification remains unavailable. Retry after a subsequent push/manual dispatch and inspect actual job logs if a runner is allocated.
- Next implementation direction remains the nested ByVal object/reference semantics matrix; do not claim passing tests until Go 1.23 actually executes.


---

## 2026-12-06 — Mixed ByVal/ByRef object alias isolation

- Added `TestStandardProcedureMixedByValByRefObjectArgumentsKeepSlotsIndependent` in `internal/interpreter/standard_procedure_mixed_byval_byref_object_test.go`.
- The same caller object variable is passed into one procedure as both ByVal and ByRef. The callee sets the ByVal local slot to Nothing, then mutates the object through the ByRef alias. The caller must retain its object reference and observe the member change (70 → 71).
- Test commit: `06f31150`.
- Actions run `47572378515` again failed before any job steps: both Linux and Windows report `runner_id: 0` and `steps: []`. The new test was not executed; no pass is claimed.
- Next: continue the object-reference matrix with mixed argument ordering and nested forwarding, while tracking runner provisioning as a separate infrastructure issue. Do not alter workflow test commands without evidence from an allocated runner.


---

## 2026-12-06 — Mixed object passing in Property Set

- Added `TestPropertySetMixedByValByRefObjectParametersKeepSlotsIndependent` in `internal/interpreter/property_set_mixed_byval_byref_object_test.go`.
- The indexed Property Set accessor receives an object index as ByVal and the implicit assigned value as ByRef. The body clears both local parameters.
- Expected contract: clearing the ByVal index parameter does not replace the caller's index object; clearing the ByRef assigned-value parameter does replace the caller's assigned-value variable with Nothing.
- Test commit: `6296c032`.
- Execution status: pending CI evidence. The previous Actions runs failed before allocating runners (runner_id 0, empty steps); this test is not considered verified until a runner executes it.
- Next: extend the matrix to nested forwarding through Property Set and object-valued array elements, then resume runtime implementation work based on executable test evidence.


### CI follow-up for the Property Set test

- Actions run `47572484124` (head commit `6296c032`) completed with failure on both jobs.
- Both jobs again have `runner_id: 0` and empty `steps`; neither Go 1.23 job started a runner or executed checkout/tests.
- This is not evidence of a test assertion or compilation failure. The new Property Set regression remains unverified.


---

## 2026-12-06 — Object array element argument passing

- Added `TestObjectArrayElementByRefForwardingAndByValIsolation` in `internal/interpreter/object_array_element_argument_passing_test.go`.
- Exercises ordinary VBA call syntax with a dynamic `Object()` array:
  - `ForwardClearByRef items(0)` forwards an array-element l-value through a second procedure and must replace the caller's element with `Nothing`.
  - `ClearByVal items(1)` must only clear the callee's local parameter slot, leaving the caller's second element as an object.
- This adds executable regression coverage for the object-array element l-value path, not a claim of a runtime implementation change.
- Commit: `19b9efbf`.
- Execution status: pending CI; no local Go test execution was available through the repository connection.


### CI follow-up for object array element regression

- Actions run `47572593578` (head commit `19b9efbf`) failed before job execution.
- Both Go 1.23 jobs report `runner_id: 0` and `steps: []`; no compile or test output exists.
- The object-array test remains unverified; the failure is runner provisioning evidence, not a code-level test result.


---

## 2026-12-06 — Typed object-array ByRef constraint

- Added `TestTypedObjectArrayElementByRefRejectsIncompatibleObjectAtomically` in `internal/interpreter/typed_object_array_element_byref_test.go`.
- A typed `ExpectedArrayElementObject()` array element is passed ByRef to a parameter declared as that class. The callee attempts `Set target = New WrongArrayElementObject`.
- The test requires `ErrObjectTypeMismatch` and verifies the original array element remains an instance of the expected class.
- This targets the metadata handoff in `resolveLValue` / `arrayElementCellFromBase`: the proxy cell must preserve the array element's declared object type while forwarding writes.
- Commit: `31a93151`.
- Execution status: pending CI; no test result is claimed until a runner executes the Go test job.


### CI follow-up for typed object-array ByRef test

- Actions run `47572725423` (head commit `31a93151`) completed as failure before execution.
- Both jobs have `runner_id: 0` and `steps: []`; no Go compiler or test process ran.
- The new typed-object-array regression remains unverified. This infrastructure failure is not a code-level test failure.


---

## 2026-12-06 — Nested forwarding of typed object-array element references

- Extended `TestTypedObjectArrayElementByRefRejectsIncompatibleObjectAtomically` so the typed array element is first passed to `ForwardReplaceWithWrongType`, whose ByRef parameter forwards it again to `ReplaceWithWrongType`.
- This checks that the proxy Cell produced by `arrayElementCellFromBase` retains `declaredObjectType` and `declaredObjectIdentity` through `Environment.BindReference` and a second procedure boundary.
- The test still requires `ErrObjectTypeMismatch` and verifies the original array element remains an instance of `ExpectedArrayElementObject`.
- Implementation inspection: `arrayElementCellFromBase` copies array element object type and identity onto the proxy Cell; procedure ByRef binding checks these fields before `BindReference`. No production-code change was justified by this trace, so this batch strengthens the regression boundary rather than claiming a runtime fix.
- Test extension commit: `1d9a91f6`.
- Execution status: pending CI; no Go test result is available yet.


### CI follow-up for nested typed object-array forwarding

- Actions run `47572920579` (head commit `1d9a91f6`) failed before execution.
- Both Go 1.23 jobs report `runner_id: 0` and `steps: []`; neither compiled nor executed the test.
- The nested forwarding regression remains unverified; no source-level failure can be inferred from this runner allocation failure.


---

## 2026-12-06 — Preserve typed object-array metadata on UDT field l-values

- Found a production gap in `udtFieldCell`: it exposed an array field's element default and UDT metadata, but omitted `arrayElementObjectType` and `arrayElementObjectIdentity`.
- For object arrays, the element default is only `Nothing`; therefore a proxy created for `container.Items(0)` lost the declared class/interface contract. Passing that proxy ByRef could bypass the early declaration check, even though later assignment paths might still validate other constraints.
- Fixed `udtFieldCell` to populate both object-array declaration fields from the UDT field's declared `TypeReference`. This makes `arrayElementCellFromBase` inherit the same type name and project/declaration identity used for ordinary arrays.
- Added `TestTypedObjectUDTArrayFieldElementByRefPreservesDeclaration`: a UDT contains a typed object array; an element is passed through two ByRef procedure frames; an incompatible replacement must fail with `ErrObjectTypeMismatch` and leave the original element intact.
- Implementation commit: `6a5a0191`; regression test commit: `04c8d21c`.
- Verification: pending GitHub Actions; no local Go test execution was available in this workflow.


### Nested UDT object-array coverage refinement

- Extended the typed object-array-field regression through an additional containing UDT: `source.Inner.Items(0)`. This exercises recursive UDT field-cell resolution before array-element proxy creation.
- Corrected the fixture's class type reference to use the class-name type form (without `IsObject: true`). In this AST, `IsObject` denotes the generic Object type; named class types are resolved through the registered class table. This ensures the regression actually exercises the declared class constraint rather than a late-bound generic Object slot.
- Test refinement commit: `2f0ad389`.


### CI follow-up — nested UDT object-array field regression

- Actions run `47573208151` for test commit `2f0ad389` failed before runner startup.
- Both jobs have `runner_id: 0` and empty `steps`; no checkout, build, or test was executed.
- The nested UDT regression remains unverified pending an available Actions runner.


### Whole-array assignment validation for typed object arrays inside UDT fields

- Found a separate assignment path from indexed element writes: `udtFieldCell.writeValue` accepted an entire array replacement after checking nested UDT array identities, but did not validate the declared class/interface element contract for object-array fields.
- Added `validateObjectArrayElementTypes` and invoke it before replacing a UDT object-array field. Every allocated element is checked against the declared object type and project identity; `Nothing` remains valid, consistent with object-reference semantics. The field is only updated after validation succeeds.
- Added `TestTypedObjectUDTArrayFieldWholeAssignmentValidatesElements`: incompatible whole-array replacement is rejected without mutating the original field, while a compatible array replacement succeeds.
- Production fix commit: `d40df794`; regression test commits: `79309342` and syntax-fixture correction `369ae091`.


### CI follow-up — whole-array UDT object field assignment

- Actions run `47573417494` for regression fixture commit `369ae091` failed before runner startup.
- Both jobs report `runner_id: 0` and empty `steps`; no Go compilation or tests ran. The new regression is therefore not yet verified by CI.


### UDT object-array aggregate assignment now preserves interface views

- Follow-up inspection found that validating every element was not sufficient for interface-typed UDT array fields. Indexed object assignment calls `interfaceViewValue`, but the whole-array path previously copied concrete class references directly into the field.
- Replaced the validator with `projectObjectArrayElementTypes`: it validates each element's declared type and project identity, then creates the declared interface view while preserving bounds, rank, lower bounds, and element default. Unallocated arrays remain unallocated.
- Added `TestTypedObjectUDTArrayFieldWholeAssignmentProjectsInterfaceElements`, using a 1-based array with two concrete class instances assigned into an interface-typed UDT array field. It checks that both elements expose the declared interface view and retain concrete object identity.
- Production change: `1c671945`; regression: `d8041a89`.
- CI has not yet been inspected for this pair; do not claim the new regression passes until a runner executes it.


### CI follow-up — UDT object-array interface projection

- Latest workflow run `47573614141` targets regression commit `d8041a89` and failed before runner startup.
- Both Go 1.23 jobs report `runner_id: 0`, empty `runner_name`, and no steps. Neither compilation nor tests ran; the new interface-projection regression remains unverified by CI.


### Interface identity correction for UDT object-array replacement

- While following the new interface-array regression, found an identity-model mismatch: an implementing object's `VBATypeIdentity` names its concrete Class, whereas the declaration identity on an interface-typed field names the interface contract. Comparing those strings directly incorrectly rejects a valid implementation.
- Updated `validateObjectTypeIdentity` to receive the declared type name. Concrete class identity remains strict for class-typed references; for a value already accepted as an implementation of the declared interface (including typed interface views), concrete class identity is not compared to the interface declaration identity.
- Updated the UDT aggregate array projection path to use the same interface-aware check.
- Commits: `b733eb82` (identity semantics), `5a689205` (array-field call site).
- This change specifically addresses interface declaration identity versus concrete class identity; CI runner availability remains unresolved.


### CI follow-up — interface-aware identity validation

- Latest run `47573756623` targets `5a689205` and failed before runner startup.
- Both Go 1.23 jobs have `runner_id: 0`, empty runner names, and no steps. No compilation or test execution occurred; all interface-array changes remain unverified by CI.


---

## 2026-12-06 — Next implementation boundary: argument binding transaction

- Reviewed the latest development status and the repeated Go 1.23 Actions failures. The current latest documented source work is interface-aware object identity validation; the recorded CI jobs failed before runner allocation, so no compile/test conclusion is available.
- Selected the next bounded semantic slice: Optional Variant Missing-vs-Empty-vs-Nothing behavior and atomic failure handling for named/optional argument mapping.
- Added explicit acceptance criteria to `docs/DEVELOPMENT_PLAN.md`: normalize names before duplicate detection; validate the complete argument map before committing ByRef aliases; restore execution context after mapping/default-evaluation failures; preserve caller storage on failure.
- Do not implement speculative behavior before tracing the shared argument planner and existing `IsMissing`/Missing representation. First identify all call paths (standard procedures, class methods, Property Get/Let/Set), then add a minimal failing regression at the shared boundary.
- CI remains a separate blocker. Retry acceptance alone is not evidence of runner execution; require non-empty job steps and actual Go test output before recording a pass.


## 2026-12-06 — IsMissing intrinsic landed

The interpreter now registers `IsMissing`. It tests only `runtime.MissingKind`; explicit Empty and Nothing are not considered missing. Added real Optional Variant procedure-call tests for omitted, Empty, Nothing, scalar, and invalid arity.

Next implementation slice:
1. Carry the IsMissing test matrix through class instance methods and named argument calls.
2. Inspect shared argument planning/evaluation paths for observable mutation before a later argument mapping failure.
3. Add ByRef caller-variable preservation tests for unknown/duplicate names and positional-after-named failures.
4. Execute focused tests and the full suite on a functioning Go 1.23 runner; no passing CI evidence is currently confirmed.

Relevant commits: implementation `95b8020f`, tests `5481302c`, status `4bc812f7`.


## 2026-12-06 continuation — Host named-argument callback preflight

Latest work:
- Added a Host procedure regression proving duplicate/unknown named argument mapping errors occur before Host ByRef identity, Read, or Write callbacks are invoked.
- Confirmed existing Property Let/Set atomicity coverage already exercises final ByRef value binding failures, required index preflight, and multi-index caller-storage preservation; do not add redundant copies without identifying a new gap.
- Commits: `fb4cee70` (test), `fb091d5d` (devlog), `a6f28899` (development status).

Next:
1. Inspect Host transaction descriptor and identity snapshot ordering for callback side effects, including typed-nil and aliased references.
2. Add a regression for class method/Property invocation context restoration on binding/runtime errors if a concrete gap is found.
3. Validate the newly added class IsMissing and Host callback tests on an actual Go runner; do not claim they pass without output.
4. Continue one end-to-end behavior slice (test + implementation when needed), not docs-only work.


## 2026-12-06 continuation — Host invocation context restoration

- Added `TestHostProcedureRestoresModuleAndInvocationStateAfterReadFailure`. A failing Host ByRef Read must restore the previous module context, clear the reentrancy guard, and never call Write.
- Existing Host transaction identity tests already verify exactly-once transaction identity callbacks and typed-nil rejection before capability callbacks.
- Commits: `3b5e65c6` (test), `52351268` (devlog), `6ce40961` (development status).

Next:
1. Add corresponding context restoration coverage for Host adapter panic (not only returned error), including lease cleanup.
2. Verify context and guard restoration after write-back failure and transaction Commit/Rollback/Close errors.
3. Continue inspecting Host transaction identity and location alias callback sampling for a concrete gap before changing production code.
4. Run focused tests and the full Go suite on a working Go runner; no successful run is confirmed yet.


## 2026-12-06 continuation — Host adapter panic cleanup

- Added `TestHostProcedurePanicRestoresContextAndReleasesLease` to exercise panic unwinding after Host lease acquisition and temporary module-context installation.
- Assertions cover original panic propagation, previous module restoration, reentrancy-guard reset, and exactly-once lease release.
- Commits: `b3127e7c` (test), `e158596b` (devlog), `4a67b7cb` (development status).

Next:
1. Add context/lease cleanup coverage for panic during Host write-back and lease-release panic aggregation.
2. Exercise transactional Begin/Read/Stage/Commit/Rollback/Close failures and verify context restoration plus transaction resource closure.
3. Inspect production transaction cleanup paths for any real defect; do not infer behavior from the test-only transaction model.
4. Run focused and full Go tests on a working runner; no successful run is confirmed yet.


## 2026-12-06 continuation — Transaction Close panic

- Added `TestHostProcedureClosePanicPreservesCommittedValuesAndRestoresContext`: Commit must remain published if the subsequent adapter Close panics; Rollback must not run; context and invocation guard must still be restored.
- Commits: `7473cc5e` (test), `31c43521` (devlog), `094ec035` (development status).
- CI run `47574988917` could not be diagnosed: job log blob returned BlobNotFound and step queries were empty.

Next:
1. Check the new commit's workflow run and retrieve job logs promptly if available.
2. Add complementary panic coverage for Rollback and verify Close still runs exactly once.
3. Inspect the panic path where both Rollback and Close panic/fail; verify error aggregation preserves the original operation error and both cleanup errors.
4. Run focused and full Go tests on a working Go runner; no successful run is confirmed yet.


## 2026-12-06 continuation — Rollback + Close panic

- Added scalar-path regression `TestHostProcedureRollbackPanicStillClosesAndPreservesExecutionError`: VBA execution fails after staging; adapter Rollback and Close both panic; original execution error and both cleanup diagnostics must survive; Close still runs once; Host snapshot and interpreter context remain unchanged.
- Updated atomic test-double Rollback counter to count attempted calls before injected panic.
- Commits: `96de6bfa` (test), `5b0bc6a5` (devlog), `db6a6e43` (status).
- No successful Go test/CI result confirmed yet.

Next:
1. Check Actions runs for latest source commit and inspect job logs as soon as available.
2. Run focused tests for `TestHostProcedureRollbackPanicStillClosesAndPreservesExecutionError`, `TestHostProcedureConvertsArrayTransactionPanicsAndStillCleansUp`, and the transaction test package.
3. Review whether a panic from Rollback after a successful Commit is unreachable by design; never invoke Rollback once Commit has been attempted.


## 2026-12-06 continuation — Commit error cleanup boundary

- Added TestHostProcedureCommitFailureClosesWithoutRollbackAndRestoresContext.
- The regression stages a Host ByRef update, makes Commit return an error, and makes Close return a second error. It asserts Commit once, Rollback zero times (Commit has already been attempted and its publication outcome must not be guessed), Close once, both causes remain discoverable with errors.Is, staged value is not published by the test coordinator, and interpreter module/reentrancy state is restored.
- Commits: 4a500206 (regression), 09de04df (development plan).
- The test has not yet been executed by a functioning Go runner; do not report it as passing.

Next:
1. Inspect the Actions run for 4a500206; distinguish runner-allocation failure from an actual test failure using job steps/logs.
2. Add the paired Commit-panic regression and assert runtime.ErrHostArgumentCommitOutcomeUnknown, no Rollback, exactly-once Close, and context restoration.
3. Review transaction coordinator documentation to make the Commit error/panic outcome contract explicit: once Commit is invoked, the caller must not retry or Rollback unless the coordinator can prove no publication occurred.
4. Run focused and full Go 1.23 tests when an actual runner is available.


## 2026-12-06 continuation — Commit panic outcome classification

- Added TestHostProcedureCommitPanicMarksOutcomeUnknownAndClosesWithoutRollback.
- The paired regression asserts a Commit panic is classified with runtime.ErrHostArgumentCommitOutcomeUnknown, a Close failure is retained in the error chain, Rollback is not attempted after Commit starts, Close runs exactly once, and interpreter context/reentrancy state is restored.
- Commit: f2f94eb3 (regression).
- Neither the returned-error regression nor the panic regression has a successful Go execution result yet; Actions must provide non-empty job steps before verification can be claimed.

Next:
1. Inspect the workflow run for f2f94eb3 and its job metadata.
2. Clarify the public HostArgumentTransaction contract for ambiguous Commit outcomes and prohibit automatic rollback/retry after Commit is entered.
3. Once a functioning Go 1.23 runner is available, run both focused tests, the complete suite, race detector, and vet.


## 2026-12-06 continuation — Internal/public transaction contract alignment

- Reviewed the actual invocation flow: Host transaction scope is installed with deferred finish; Commit moves the scope to CommitAttempted before adapter invocation; rollback is permitted only while Active; finish always attempts Close once. Therefore a Commit error/panic is intentionally not followed by Rollback.
- Aligned internal/runtime/host_argument_transaction.go comments with the public host_argument_transaction.go contract: partial Begin handles are Close-only; ordinary Commit errors guarantee no publication; ambiguous errors wrap ErrHostArgumentCommitOutcomeUnknown; every Commit attempt is terminal; Close must not alter the established outcome.
- Commits: 83cdb66e (runtime contract), 18d4dace (development plan).
- No Go test execution has been confirmed. The recent Actions jobs expose runner_id=0 and empty step arrays, so their failure is not evidence of a code/test failure.

Next:
1. Review alias handling for duplicate descriptors and opaque-handle consistency; decide whether same identity with different handles is valid and document/test the canonical-first rule.
2. Add transaction conformance tests for a definitive Commit error versus an ambiguous Commit error that wraps ErrHostArgumentCommitOutcomeUnknown.
3. Obtain a functioning Go 1.23 runner and run focused, full, race, and vet checks.


## 2026-12-06 continuation — Ambiguous Commit error conformance

- Added TestHostProcedureAmbiguousCommitErrorIsPreservedWithoutRollback. The adapter returns an error wrapping ErrHostArgumentCommitOutcomeUnknown to model a transport interruption after dispatch.
- The regression asserts both the sentinel and original adapter error remain discoverable, Commit is attempted once, Rollback is never called, and Close runs exactly once.
- Commit: 7a2c4d13 (regression).
- Not yet executed on a Go runner; no passing status is claimed.


## 2026-12-06 continuation — Per-descriptor coordinator identity validation

- Found a validation gap in snapshotHostArgumentTransactions: it sampled Coordinator.Identity() only for the first ByRef descriptor, then trusted CoordinatorID strings on later descriptors. A later wrapper could therefore claim the first coordinator ID while carrying a coordinator object that identifies itself differently.
- Changed preflight to sample and compare each descriptor's actual coordinator Identity() against its declared CoordinatorID before Begin. This keeps the invocation pinned to the first coordinator while rejecting inconsistent later descriptors.
- Added TestSnapshotHostArgumentTransactionsValidatesEveryCoordinatorIdentity. It gives the second descriptor a coordinator whose Identity() differs while its descriptor claims the first coordinator's ID, and asserts rejection attributed to argument 2 before Begin.
- Commits: 45e30111 (production fix), 8f2e5e88 (regression), 134331c4 (development plan).
- No successful Go test run is confirmed yet.

Next:
1. Inspect Actions status for 8f2e5e88 and obtain job logs if a runner starts.
2. Consider callback stability: coordinator Identity() is now sampled per descriptor; ensure this is consistent with the documented adapter purity contract.
3. Add tests for Identity() panic on a later descriptor and verify rejection before Begin.
4. Continue into snapshot descriptor immutability and concurrency behavior after the coordinator validation boundary is covered.


## 2026-12-06 continuation — Coordinator identity stability and panic containment

- Clarified the adapter contract: Coordinator.Identity() must be stable and non-empty for the coordinator instance, and adapters should make it side-effect-free and safe during preflight. The interpreter now samples it for every descriptor to prevent forged CoordinatorID claims.
- Added TestSnapshotHostArgumentTransactionsRejectsPanickingSecondaryCoordinatorIdentity. It verifies a panic from the second coordinator is surfaced as a preflight error attributed to argument 2, rather than escaping the interpreter.
- Commits: 4c809e53 (runtime contract), 29f66edc (panic regression).
- Tests remain unverified: Actions jobs so far have failed before runner allocation (runner_id=0, no steps).

Next:
1. Verify both secondary-identity tests compile and pass once a runner is available.
2. Inspect whether descriptor values (especially opaque Handle) are mutable references; document snapshot ownership and avoid copying opaque handles that adapters expect to remain identity-stable.
3. Add conformance coverage for Identity() returning empty or changing between calls, and for alias descriptors that disagree on declaration metadata.
4. Continue with concurrent transaction/version-conflict semantics.


## 2026-12-06 continuation — Descriptor snapshot and alias handle contract

- Clarified `HostArgumentTransactionReference` semantics: it is sampled once per supplied ByRef argument during preflight. The descriptor is captured as a value; its opaque Handle is not deep-copied and remains adapter-owned/valid through transaction Close.
- Clarified alias canonicalization: when descriptors share `Location.Identity`, the first supplied argument's descriptor wins. Its Handle is passed to Begin and mapped to every alias argument. Later alias Handles are intentionally ignored; this makes the existing canonical-first implementation explicit and deterministic.
- Added `TestBeginHostArgumentTransactionUsesFirstDescriptorHandleForAllAliases`, using distinct pointer handles for the same identity and asserting deduplication plus canonical handle propagation to both argument indices.
- Commits: 8f9c54f0 (runtime contract), be297463 (regression).
- No successful Go test run is confirmed. Earlier Actions failures occurred before runner allocation.

Next:
1. Validate this new test against the current `finish` lifecycle and compile it on a functioning Go runner.
2. Add a regression for a descriptor provider whose returned descriptor is mutated after sampling; ensure invocation uses the captured descriptor values rather than re-querying the provider.
3. Consider whether alias arguments with incompatible declared types should be rejected during preflight or validated at each conversion boundary; inspect current argument binding/conversion code before choosing.
4. Continue version-conflict and array/scalar overlapping-location coverage.


## 2026-12-06 continuation — Descriptor mutation isolation

- Added `TestHostArgumentTransactionDescriptorIsCapturedBeforeProviderMutation`.
- The test samples a descriptor, mutates the provider's stored CoordinatorID/domain/location identity/Handle, and then begins from the captured descriptor map. It asserts Begin still receives the original location and original opaque handle.
- Commit: `078780ad`.
- No successful Go test execution is confirmed.

Next:
1. Inspect typed argument binding/conversion for alias references declared with different VBA types. Preserve conversion at each parameter boundary while ensuring the shared storage identity remains canonical.
2. Add scalar/array alias collision tests and verify optional array transaction capability behavior.
3. Expand transaction version-conflict coverage for atomic multi-location commit: if any location is stale, none of the staged values may publish.
4. Recheck CI runner allocation status before reporting validation.


## 2026-12-06 continuation — Scalar/array alias collision

- Added `validateHostArgumentAliasShapes` in `internal/interpreter/host_array_argument.go` and wired it immediately after the invocation-wide Host storage identity snapshot in `host_procedure.go`.
- Any two supplied parameters sharing a non-empty Host ByRef identity must use the same storage shape (scalar or array). A scalar/array collision is rejected during preflight, before leases, array metadata reads, transactional Begin, or Host value reads. Scalar/scalar and array/array aliases remain allowed and continue through existing declaration/type/metadata validation.
- Added table-driven coverage for both collision orders and the compatible cases in `host_array_argument_test.go`.
- Commits: `2fa6a22b` (validator), `07bc63ed` (preflight integration), `c73e678c` (tests).
- Test execution is not confirmed; recent Actions runs continue to fail without an established successful Go test run.

Next:
1. Add an invocation-level regression using instrumented Host references to assert scalar/array alias rejection happens before any metadata/read/lease/transaction callback.
2. Inspect typed scalar aliases (e.g. Integer and Long) and define whether Host adapters can legally expose one storage identity through distinct VBA declarations; do not reject them solely by name without tracing coercion and staging semantics.
3. Add transaction tests where one stale location in a multi-location set prevents publication to every other location.
4. Recheck Actions runner allocation diagnostics.


## 2026-12-06 continuation — Invocation-level alias preflight test

- Added `aliasPreflightScalarReference` and `TestHostProcedureRejectsScalarArrayAliasBeforeHostReadsOrMetadata` to `host_procedure_versioned_array_test.go`.
- The test invokes a real public Host procedure with a scalar wrapper and a versioned array wrapper that report the same storage identity. It verifies rejection with `ErrUnsupportedArgument` and zero scalar reads/writes, array metadata calls, versioned snapshots, legacy reads, or CAS calls. This proves the collision guard runs before Host data access, not merely that the standalone predicate returns an error.
- Commit: `21db3104`.
- Existing interpreter flow also contains a later alias declaration compatibility check using `hostByRefParameterTypeKey`; typed scalar aliases are rejected when their declaration keys differ. The exact intended VBA compatibility policy still needs dedicated tests before changing that behavior.
- No successful Go test execution is confirmed.

Next:
1. Add a table-driven invocation test for same-identity scalar aliases with matching and differing declarations, covering Integer/Long and Variant/Long; verify no Host reads occur for rejected aliases.
2. Review `hostByRefParameterTypeKey` implementation and decide whether coercible numeric declarations may share storage or must remain rejected because Host storage type is not declared.
3. Add a coordinator transaction regression with two locations where a conflict on one location guarantees neither staged location is published (adapter contract-level test), and ensure ambiguous Commit outcomes remain distinct from known conflicts.
4. Recheck Actions runner allocation diagnostics.


## 2026-12-06 continuation — Typed scalar aliases and multi-location conflict atomicity

- Added TestHostProcedureScalarAliasesRequireMatchingDeclarations in internal/interpreter/host_procedure_versioned_array_test.go.
  - Same-identity Long/Long aliases remain supported and are read once through the canonical Host location.
  - Integer/Long and Variant/Long aliases are rejected with ErrUnsupportedArgument before Host reads or writes. This preserves the existing conservative declaration-key policy; no coercion-based relaxation was introduced.
- Added TestExternalHostTransactionConflictOnOneLocationPublishesNone in host_argument_transaction_external_conformance_test.go.
  - The test begins a transaction over A1 and B1, stages both, advances only B1's version externally, and attempts Commit.
  - It asserts the stale-set conflict publishes neither staged value and does not advance A1's version.
- Commits: bdd89c9a (typed alias tests), cddd7de3 (multi-location atomicity test).
- Tests are committed but not yet confirmed as executed successfully.

Next:
1. Expand alias declaration matrix to Enum/UDT/fixed String/object/interface, especially verifying identity-sensitive declarations do not collapse to display-name equality.
2. Review conformance test transaction cleanup expectations after conflict: ensure Close is exercised when testing the adapter contract through the public lifecycle, while direct transaction contract tests remain explicit.
3. Inspect latest Actions jobs and diagnose runner allocation failures; do not classify runner startup failures as test failures.


- Follow-up `c3b62b4f`: the direct multi-location conflict conformance test now explicitly calls Close after the rejected Commit and asserts exactly one Close. This checks resource cleanup without changing the no-partial-publication assertion.


## 2026-12-06 continuation — Canonical scalar wrapper selection

- Updated TestHostProcedureScalarAliasesRequireMatchingDeclarations to use two distinct Host reference objects that expose the same storage identity.
- Matching Long/Long aliases now assert that only the first (canonical) wrapper receives one Read and one Write; the second wrapper receives neither. Added a Long/long case to cover case-insensitive VBA type-name handling.
- Integer/Long and Variant/Long remain rejected before either wrapper is read or written.
- Commit: 09cfd4f8.
- This is a regression-only change; the alias declaration policy is unchanged. Go test execution remains unconfirmed because the latest Actions failures have runner_id=0 and no steps.


## 2026-12-06 continuation — Multidimensional UDT mixed ByRef/ByVal

- Added `TestMultidimensionalUDTArrayNestedFieldMixedByRefAndByVal` in `internal/interpreter/udt_array_multidimensional_nested_field_mixed_passing_test.go`.
- The test builds a two-dimensional fixed UDT array with bounds `1 To 1` and `-1 To 0`, passes the same nested field `records(1, -1).Payload.Value` to two ByRef parameters and one ByVal parameter, and forwards them through an intermediate procedure.
- Expected behavior: the two ByRef aliases share the caller's storage and produce 8 from an initial value of 3; the ByVal snapshot is isolated and records 103.
- Commit: `678f9b8f`.
- No local Go execution has been performed. CI verification remains pending; do not report this test as passing until a runner executes it.

Next:
1. Inspect the workflow run triggered by `678f9b8f`; determine whether a runner was allocated and retrieve actual job steps/logs.
2. If CI is unavailable, continue static review of the explicit AST nested UDT array LValue path and add distinct-element coverage without duplicating the existing source-expression tests.
3. Run focused test, full suite, race, and vet on a functioning Go 1.23 runner before updating verification status.


## 2026-12-06 continuation — Host Enum alias declaration identity

- Added `TestHostProcedureEnumAliasesRequireMatchingDeclarationIdentity` to `internal/interpreter/host_procedure_versioned_array_test.go`.
- The test declares two distinct Enum types, passes both ByRef parameters backed by the same Host identity, and asserts rejection with `ErrUnsupportedArgument` before any Read or Write callback.
- Commit: `d3187c45`.
- This extends the scalar alias compatibility matrix beyond primitive Long/Integer/Variant declarations and protects declaration identity rather than display-name or underlying numeric-kind equality.
- Test execution remains unconfirmed; the Actions failures observed on earlier commits had no runner steps.

Next:
1. Check whether the latest Actions failure is still runner allocation (runner_id=0 / no steps) or an actual compile/test failure.
2. Continue the alias declaration matrix with UDT identity and fixed-length String width only after confirming the Enum regression compiles.
3. Preserve the rule that incompatible aliases are rejected before Host callbacks.


## 2026-12-06 continuation — Host fixed-length String alias width

- Added a regression for two fixed-length String ByRef parameters with different widths that share one stable Host storage identity.
- The test asserts preflight rejection before either Host wrapper is read or written; width is part of the declaration contract, not merely the Variant String kind.
- Commits: `c981d5e1` (test), `7495f68e` (import fix). Devlog: `docs/devlog/DEVLOG_2026-12-06_HOST_FIXED_STRING_ALIAS_WIDTH.md`.
- Actions runs for both commits failed with empty step summaries and unavailable logs. Do not treat this as a confirmed test failure or pass.

Next:
1. Verify whether fixed-length String width is included in `hostByRefParameterTypeKey`; if not, implement it and retain this regression.
2. Extend the alias matrix to UDT declaration identity and object/interface declaration identity.
3. Obtain a functioning Go 1.23 runner and execute the focused test, full suite, race tests, and vet.


## 2026-12-06 continuation — Host alias semantic type-key normalization

- Located `hostByRefParameterTypeKey` in `internal/interpreter/class_runtime.go`.
- Corrected two syntax-identity mistakes: fixed String width was keyed by `FixedLength` AST pointer, and array shape included the first bound AST pointer. These addresses are not VBA semantic identity.
- Fixed String keys now include the evaluated width. Array keys include rank only; actual array bounds and metadata are validated by the existing Host array metadata preflight.
- Added positive matching-width coverage alongside the prior different-width rejection test.
- Commits: `867aa1aa`, `bf9d67e6`.
- Go test execution remains unconfirmed until a functioning CI runner returns logs.

Next:
1. Extend the alias matrix to two independently parsed array parameters with matching rank but equivalent metadata, and verify differing actual bounds are rejected by metadata validation.
2. Add Host UDT aliases with same declaration identity versus distinct private declaration identities.
3. Continue object/interface declaration identity coverage and verify class-scope resolution.
4. Run focused and full Go 1.23 tests on a functioning runner.

- Follow-up commit `5ffee33e`: added `TestHostProcedureUDTAliasesRequireMatchingDeclarationIdentity`; distinct UDT declarations mapped to one Host storage identity must reject before Read/Write.

- Added `TestHostProcedureEquivalentArrayAliasesUseSemanticRank` (`73ef0135`): two independently parsed one-dimensional array parameter declarations with separate bound AST nodes but matching Host metadata must be accepted, with only the canonical first Host snapshot read.

- Added `TestHostProcedureUDTAliasesAcceptSameDeclarationIdentity` (`7d452e0c`): two ByRef parameters referring to the same module-local UDT declaration may share one Host storage identity, with the canonical wrapper sampled once. This complements the distinct-UDT rejection regression.

- Added `TestHostProcedureEnumAliasesAcceptMatchingDeclarationIdentity` (`c55df7e3`): two ByRef parameters resolving to the same module-local Enum declaration may alias one Host storage location; the canonical wrapper is read once. The distinct-Enum rejection test remains the negative counterpart.

- Added `TestHostProcedureClassAliasesRequireMatchingDeclarationIdentity` (`35640c53`): ByRef Host aliases declared with the same registered Class identity are accepted; aliases declared with different Class identities are rejected before Host reads or writes.

- Added `TestHostProcedureObjectAndConcreteClassAliasesAreRejectedBeforeRead` (`dd8db793`): an `As Object` view and a concrete Class declaration cannot alias one Host ByRef storage slot; the mismatch is rejected before either Host wrapper is read or written.

- Fixed Host ByRef type-key normalization for interface declarations: `declaredObjectIdentity` now resolves class-module identities even when the `TypeReference` is marked `IsObject`, and the Host type-key path performs that resolution for object declarations. Added `TestHostProcedureInterfaceAliasesRequireMatchingDeclarationIdentity` (`1c650b2b`): aliases of one interface declaration are accepted; two distinct interfaces implemented by the same object are rejected before Host reads/writes.

- Added `TestHostByRefInterfaceTypeKeyIsProjectQualified` (`bbe0f005`): identical interface names in separate VBA projects produce distinct Host ByRef declaration keys, while repeated declarations within the same project produce equal keys. This locks down project-boundary isolation for interface aliases.

### Resolver follow-up correction

- Corrected the external registry clone assignment in `resolveRegisteredTypeReference` to copy the returned `*typelib.Type` into the value snapshot. This is a compile-time type correction discovered during source review after the initial CI run.
- Follow-up commit: `f964f4fb`. No workflow run was returned for this follow-up commit at the time of inspection; the earlier resolver batch run `47589629709` failed in both jobs with no step summaries or logs, so validation remains pending.

## Cross-library interface base resolution

- Migrated external interface relationship resolution to the shared `resolveRegisteredTypeReference` helper. Batch registration builds a temporary canonical type-definition view across already-registered and incoming libraries, allowing forward references within a registration batch while retaining exact library identity.
- Cross-library references must still be explicitly declared in the referring library's `References`; unresolved, ambiguous and inconsistent identities fail closed.
- Interface/dispatch `BaseType` now honors `BaseTypeLibrary`, resolves cross-library bases through the same helper, and stores both the readable base name and canonical base identity.
- Added `TestRegisteredExternalMemberResolvesQualifiedCrossLibraryBaseType` to verify the identity-keyed and legacy inheritance edges.
- Commits: `86641829`, `d3a2704d`, `459ab17e`.

### CI observation for cross-library base resolution

- Workflow run `47589957144` (run 9307) completed with failures in both Windows native Automation and Go test jobs.
- GitHub returned neither step summaries nor downloadable job logs. The cause cannot be determined from available diagnostics; this batch remains unverified.

## Qualified member type-reference validation

- Registration now validates explicitly qualified member return types (`ReturnTypeLibrary`) and parameter types (`Parameter.TypeLibrary`) against the exact referenced Type Library identity using the shared type-reference resolver.
- Added a dedicated identity-indexed metadata registry for every registered Type Library type, not only callable object interfaces. This preserves record/enum/alias targets for later registration batches without polluting the object-interface lookup indexes.
- Added tests for successful parameter and return type references when the referenced library was registered in an earlier batch, and for rejection of a missing qualified parameter type.
- Commits: `f6cfd9b8`, `69253546`, `6a73fa9c`, `b4741fca`, `b08f332b`.

### CI observation for qualified member type references

- Workflow run `47590368422` (run 9318) failed in both Go Test and Windows native Automation jobs.
- GitHub again returned no job logs or step details. The implementation is committed, but automated validation remains unverified; no claim of passing tests is made.


## 2026-12-06 continuation — TypeIdentity-scoped same-name external interface registration

- Fixed external member registration so pending duplicate detection uses the canonical TypeIdentity rather than the VBA-visible interface name when identity is available.
- Identity-scoped member tables retain both same-named declarations. The legacy name-only member table remains deterministic and first-wins, and no longer rejects or overwrites the identity-aware entries during sequential registration.
- Added TestRegisterSameNamedInterfacesAcrossLibrariesKeepsIdentityScopedMembers; it covers both same-batch and separate-batch registration of two ISharedAutomation.Ping declarations and checks the corresponding library bindings.
- Commits: ff084073 (implementation), e28d5161 (final test correction; includes the test).
- Latest commit: e28d51613d81d0c7ccb8a507ecb1cfb8aaf71b30.
- Verification remains pending: Actions Run 47590718662 (run 9324) for the latest test commit failed in both Go 1.23 and Windows native Automation jobs. Both attempts returned no steps or downloadable logs, so the cause is unknown. A rerun was requested and did not produce usable diagnostics. Do not claim compile or test success.
- Next:
  1. Run go test ./internal/interpreter -run TestRegisterSameNamedInterfacesAcrossLibrariesKeepsIdentityScopedMembers and then go test ./..., go test -race ./..., and go vet ./... on Go 1.23.
  2. Add identity-aware resolution tests for same-named interface member dispatch through host objects that implement both interfaces.
  3. Audit all remaining name-only external type/member consumers; keep name lookup only as an explicitly ambiguity-checked compatibility fallback.
  4. Continue cross-library CoClass identity support only after interface dispatch is verified end to end.


## 2026-12-06 continuation — runtime lookup regression

- Extended the same-name Type Library regression so two hosts with the same VBA type name and different canonical type identities resolve the same member name to their own registered library binding through registeredExternalMember.
- Commit: bbd386f42e2647d511c23a2d486e0c60ccff181b.
- CI: no workflow run returned immediately after this commit. The prior run 47590718662 failed both jobs without actionable steps/logs. No test pass is claimed.
- Next: add full DispatchMemberInvoker invocation coverage for this dual-interface scenario; validate arguments and returned Variant; then run Go 1.23 focused/full tests, race, and vet.


## 2026-12-06 continuation — identity-aware external dispatch execution

- Added full registered-member invocation coverage for the same-name interface scenario. Two host instances with distinct TypeIdentity values invoke Ping through invokeRegisteredExternalMember; the test checks the outgoing DispatchRequest LibraryName and per-library DISPID and validates the returned Variant.
- Commit: 17a5848e57806ed05c46cf4c8b6e6300edb3a345.
- Actions run 47591120253 completed with both jobs failed. The jobs response contained no steps/logs; fetch_workflow_job_logs for the Go job returned BlobNotFound. Cause remains unknown; do not claim test success. Next inspect workflow configuration/runner diagnostics or restore a working CI log path before adding more test scope.
- Next: if CI passes, expand to argument binding and ByRef/Optional semantics for same-name interfaces; if it fails, diagnose and fix the exact failure first.


## 2026-12-06 continuation — qualified dispatch metadata

- Test commit `47b1363ee2ea3935c2e170e4b84b4922f3d3f291` strengthens same-name cross-library dispatch coverage: selected library and DISPID, return value, canonical TypeIdentity, TypeName, MemberName, and InvokeKind are asserted on the actual DispatchRequest.
- CI diagnosis: inspected `.github/workflows/ci.yml` and run `47591120253`. Both jobs failed almost immediately with `runner_id=0`, empty step lists, and no artifacts. The logs endpoint returned BlobNotFound. This suggests a pre-runner/Actions execution failure, not evidence of a source-level test failure; root cause is still unconfirmed.
- New run `47591367699` was queued for the latest code commit. Poll it. If the same runner_id=0/empty-step signature repeats, stop treating CI as a code signal and continue source-level review while documenting the infrastructure blocker.
- Next implementation: test actual argument-slot marshalling through identity-selected members (including named and ByRef cases) once this request-metadata regression is validated. Avoid speculative production changes to CI configuration without evidence.


- Follow-up run `47591367699` also failed both jobs immediately and returned no step metadata/logs, reproducing the prior run signature. This strengthens the pre-runner infrastructure diagnosis; exact cause remains unknown. Do not infer a test failure or test pass from these runs.


## 2026-12-06 continuation — named ByRef across same-name libraries

- Added end-to-end `TestSameNamedExternalInterfacesPreserveNamedByRefArguments`. Both Type Libraries are registered in the same EvaluationContext; each host identity is invoked with reversed named source order and two aliased ByRef references.
- Assertions cover declaration-order dispatch slots, `Named` metadata, selected Type Library, canonical TypeIdentity, DISPID, shared reference identity, and final caller variable value after host writes.
- Relevant commits: `df126ba1`, `13de7a9e`, `c1ce5e19`.
- Run `47591644036` failed both jobs with no step/log metadata, repeating the runner-side failure signature. Do not treat this as evidence that the new Go test itself failed or passed. CI remains unverified.
- Next: validate this test in a working Go 1.23 environment; then add Optional/Missing and `[out]` parameter coverage to the same cross-library execution path. Review `Named` metadata and ByRef writeback against the existing dispatch contract before changing production code.


## 2026-12-06 continuation — Optional [out] call semantics

- Added `TestOptionalOutExternalParameterEndToEnd` (commit `b3f1b45b`). It executes an omitted Optional [out] call and a supplied Optional [out] call through the registered external dispatch path.
- Assertions cover Missing/no-reference semantics for omission, output-only value/no stale input for the supplied argument, and caller-variable writeback from the host.
- CI workflow lookup for this commit had not yet returned a run at handoff time; no local execution was performed. Validate under Go 1.23 before marking this test verified.
- Next: test Optional [in] defaults and explicit Missing in end-to-end calls, then test multiple [out]/[in,out] slots and host errors after partial writes.


## 2026-12-06 continuation — Optional [in] default

- Added `TestOptionalInDefaultExternalParameterEndToEnd` (commit `24f63608`). A registered external method has an Optional `[in] Long` parameter with default 7; executing `host.Echo()` must produce a Missing slot retaining Optional/HasDefault flags and the converted default value.
- This deliberately verifies that the host adapter receives the default metadata while the omitted argument remains Missing; it does not incorrectly substitute the default at the interpreter boundary.
- Workflow lookup had not returned a run and no local test execution was performed. Keep this test marked unverified until Go 1.23 execution.
- Next: exercise explicit Missing for a non-trailing Optional parameter and verify later positional arguments retain declaration-order slots; then test named arguments mixed with omitted optionals.


## 2026-12-06 continuation — Optional argument holes

- Added `TestExternalOptionalArgumentHolesPreserveFollowingArguments` (commit `a306186e`). It exercises an omitted first Optional `[in]` argument followed by `second=12`, once using a positional empty slot (`host.Combine(, 12)`) and once using a named argument (`host.Combine second:=12`).
- The dispatch boundary is expected to retain both declaration-order slots, preserve Missing on the first, and preserve the supplied value and Named metadata on the second.
- No local Go test execution was performed. Check CI, but distinguish runner/orchestration failures with no step logs from actual test results.
- Next: broaden to mixed Optional/default/named calls and test argument-binding diagnostics for duplicate, unknown, and positional-after-named arguments.


## 2026-12-06 continuation — External argument preflight

- Corrected the Optional hole integration fixture: explicit omitted placeholders are accepted by the shared planner only for Optional Variant parameters, so `first` is Variant and `second` remains Long. Commit `b2c91282`.
- Added `TestExternalInvalidArgumentShapesFailBeforeEvaluationOrDispatch` (commit `f2b9e3e3`) for unknown named parameters, duplicate case-insensitive names, and positional-after-named. It asserts preflight rejects each shape before `NextValue()` side effects or host dispatch.
- Do not report these tests as passing until actually executed. The existing CI history has failures without steps/logs, so distinguish unavailable runner diagnostics from source-level test outcomes.
- Next: add coverage for valid mixed named/positional calls with Optional defaults, then inspect and extend host argument binder parity with source procedure calls. Consider parser syntax edge cases independently from binder behavior.


## 2026-12-06 continuation — Mixed external arguments and Optional defaults

- Added TestBindExternalArgumentsSupportsPositionalThenNamedWithOptionalDefault in internal/semantic/external_binding_test.go. It covers legal positional-then-named binding, source-index mapping, named-origin metadata, and preservation of omitted Optional default metadata.
- Added TestExternalMixedArgumentsPreserveOptionalDefaultAtDispatchBoundary in internal/interpreter/external_dispatch_test.go. It verifies the required positional value and omitted Optional/Missing slot, including the marshaled default Variant, survive request construction.
- Commits: b7fce023 (semantic binding), 35395680 (interpreter regression), 6d787848 (test field correction).
- These tests have not been executed locally. Existing Actions failures often occurred before runner allocation and exposed no job steps/logs; do not claim a pass or infer a source failure without usable diagnostics.
- Next: inspect the source-expression argument planner and ensure it uses the same signature-binding result without evaluating any expressions until the complete shape is validated. Add end-to-end parsed-call coverage for positional-then-named arguments and omitted defaults. Then compare Host procedure argument binding with the shared external binder, especially duplicate names, case folding, omitted Optional slots, and ByRef alias/writeback behavior.


## 2026-12-06 continuation — Mixed source procedure calls

- Added TestProcedureArgumentBindingSupportsPositionalThenNamedAndOmittedOptional in internal/interpreter/argument_binding_integration_test.go (commit 79a96224). It executes a legal positional-then-named call and a call omitting an Optional parameter with a default; it checks source-order side effects and returned values.
- Recorded details in docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- CI run 47593129670 (run 9375) failed both Go 1.23 jobs. Jobs reported runner_id=0, no steps, and no downloadable logs. This does not establish that compilation or tests ran; keep the new test unverified.
- Next: expand end-to-end Type Library calls with explicit Missing holes and multiple Optional defaults, then validate named argument ordering and ByRef forwarding at the dispatch boundary. Once Actions allocates a runner, execute gofmt, go test ./..., and go vet ./....


## 2026-12-06 continuation — External mixed argument evaluation

- Added TestExternalMixedPositionalNamedArgumentsPreserveOptionalHoleAndSourceOrder in internal/interpreter/external_registry_test.go (commit 2992c66f). It exercises the actual external argument evaluator with positional + named arguments around an omitted middle Optional Variant slot, checking Missing, Named, source indices, parameter-order placement, and source-order side effects.
- Detailed note appended to docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- Workflow lookup for 2992c66f had not returned a run yet; no local execution was performed. Keep this test unverified.
- Next: exercise the same shape through a registered dispatch host and assert final DispatchRequest ordering/flags. Then cover multiple Optional holes and ByRef arguments in mixed calls. Track CI runner allocation separately from source validation.


## 2026-12-06 continuation — Full Automation dispatch for mixed arguments

- Added TestExternalMixedPositionalNamedCallReachesDispatchInParameterOrder in internal/interpreter/external_registry_test.go (commit e30a5fce). It invokes a registered Automation member through `ctx.Execute`, then inspects the actual DispatchRequest for declaration-order slots, middle Optional/Missing preservation, Named metadata, values, and exactly-once source-order evaluation.
- Detailed record: docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- CI run 47593329375 (run 9382) failed both Go 1.23 jobs. GitHub returned no steps or downloadable logs. The cause is not established; this is not evidence that source tests failed. Keep the batch unverified.
- Next: add mixed-call ByRef alias/writeback coverage, including a named ByRef parameter after an omitted Optional slot. Then cover multiple Optional holes and explicit Missing forms at the public Automation call boundary. Keep CI infrastructure diagnosis separate from source correctness.


## 2026-12-06 continuation — Mixed named ByRef writeback

- Added TestExternalMixedNamedByRefArgumentsWriteBackAcrossOptionalHole in internal/interpreter/external_registry_test.go (commit 3fd20234). It exercises a registered Automation call with positional ByRef, omitted middle Optional Variant, and later named ByRef. The host writes through both references; the test checks declaration-order slots, Missing/Named metadata, and caller-variable writeback.
- Detailed record: docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- Workflow lookup had not returned a run at handoff time; no local execution was performed. Keep the regression unverified.
- Next: broaden to multiple optional holes and explicit Missing syntax with ByRef/ByVal combinations; then verify alias identity when the same caller location is passed through two differently named parameters. Continue checking the Windows native Automation adapter once CI runners become available.


## 2026-12-06 continuation — Mixed positional/named ByRef alias identity

- Added TestExternalMixedPositionalNamedByRefAliasesShareIdentityAcrossOptionalHole in internal/interpreter/external_registry_test.go (commit ffd2e245). One caller variable is passed positionally and again by a later named ByRef parameter around an omitted Optional middle slot.
- The host asserts DispatchReferenceIdentity equality, writes through the first reference, reads the write through the second, then performs a second write. The test checks declaration-order Missing metadata and final caller storage value.
- Detailed record: docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- Workflow lookup had not returned a run; no local Go test was executed. Keep this regression unverified.
- Next: exercise multiple Optional holes with both positional omission and named trailing parameters, including explicit Missing where supported by the parser. Then test mixed ByVal snapshots alongside the aliased ByRef references to ensure snapshot isolation.


## 2026-12-06 continuation — Multiple Optional argument holes

- Added TestExternalMultipleOptionalHolesPreserveNamedTrailingArgument in internal/interpreter/external_registry_test.go (commit f8a39019). It executes `host.Combine(, , last:=NextValue())`, preserving two omitted leading Optional Variant slots and a required trailing named argument.
- The regression asserts declaration-order Missing slots, absence of references on omitted arguments, named trailing value, and exactly-once source evaluation.
- Detailed record: docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- Workflow lookup returned no run and no local Go test was executed. Keep the test unverified.
- Next: combine ByVal snapshot parameters with repeated ByRef aliases in a single mixed call, then investigate explicit Missing syntax and host writeback error behavior.


## 2026-12-06 continuation — ByVal snapshot isolation with ByRef aliases

- Added TestExternalMixedByValSnapshotIsolatedFromRepeatedByRefAliases in internal/interpreter/external_registry_test.go (commit b7e79e61). One caller variable is passed twice ByRef and once as a named ByVal snapshot; an Optional slot is omitted between the ByVal and final ByRef parameters.
- The host verifies ByVal has no reference and remains at its entry value after writing through the first ByRef alias. The second ByRef alias shares identity, observes the first write, and writes the final caller value.
- Detailed record: docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- Workflow lookup returned no run at record time; no local Go test was executed. Keep this regression unverified.
- Next: test explicit Missing forms against omitted placeholders and distinguish their dispatch metadata, then investigate error propagation when a host mutates one ByRef argument and subsequently fails.


## 2026-12-06 continuation — ByRef mutation followed by host failure

- Added TestExternalByRefWriteRemainsVisibleWhenHostReturnsError in internal/interpreter/external_registry_test.go (commit 15cea1e5). The host mutates the caller's ByRef Long value, then returns a sentinel error.
- The test requires the interpreter to surface the host error while retaining the already successful immediate write. This matches the documented DispatchReference contract in internal/runtime/dispatch.go: ByRef writes are not transactional and are not rolled back after a later host error/panic.
- Detailed record: docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md.
- Workflow lookup returned no run at record time; no local Go test was executed. Keep this regression unverified.
- Next: add a conversion-failure case proving a failed ByRef write does not publish a partially converted value, and inspect whether explicit Missing has a source-level expression distinct from an omitted argument in the current parser/runtime.


## 2026-12-06 continuation — failed ByRef conversion and Missing syntax

- Added `TestExternalByRefWriteConversionFailurePreservesCallerValue` (commit `9074fcf3`). It sends a non-numeric String through a ByRef reference to a Long caller variable, requires `ErrDispatchReferenceWrite`, and asserts the original value remains unchanged. Unlike a mock, it exercises the interpreter's real `externalVariableReference.Write` path.
- Removed a redundant test for host-error-after-write behavior: an existing broader `TestExternalDispatchByRefWritesRemainVisibleAfterHostFailure` already covers both returned errors and panics, including `On Error Resume Next`, caller write visibility, and Err state. Avoid duplicate coverage.
- Explicit omitted-argument syntax is already covered by `TestExternalDefaultPropertyExplicitMissingOptionalIndex` using `items(9, ) = 11`. It maps to the same `runtime.MissingKind` sentinel as other omitted Optional slots; there is no separate runtime value kind for a syntactically explicit placeholder. Keep this distinction documented rather than inventing a new semantic value.
- No local Go test was executed. CI must be checked for commit `9074fcf3`; no pass claim is made.
- Next: inspect native Automation writeback failure handling (`AutomationDispatchReferenceSet.WriteBack` and compensation) against the host-neutral immediate-write contract, then add tests for multi-ByRef partial writeback failure and compensation failure where distinct behavior is observable.
- Detailed record: `docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md`.


## 2026-12-06 continuation — native Automation compensation failure

- Added `TestAutomationDispatchReferenceSetReportsCompensationFailure` to `internal/runtime/automation_dispatch_reference_test.go` (commits `428618a6` and import fix `3e4da3df`). It simulates a successful first caller write, a failing second write, and a failing compensation of the first write.
- The test checks the combined error includes compensation failure, the first caller location remains partially updated when restoration fails, and the second location retains its original value. The contract is best-effort compensation, not guaranteed atomicity.
- No local Go test was executed. Check CI for `3e4da3df` and report missing job logs as inconclusive, not as a source failure diagnosis.
- Prior iteration also added ByRef conversion failure coverage and confirmed explicit omitted-placeholder syntax maps to the existing Missing sentinel; details are in `docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md`.
- Next: inspect Windows native Automation call sequencing to determine precisely when `SyncByReferences` and `WriteBack` run on Invoke failure/success, then add a platform-independent contract test or Windows-specific regression only where a distinct path is missing.


## 2026-12-06 continuation — native ByRef sync after per-argument write failure

- Added `TestNativeDISPPARAMSByRefSyncContinuesAfterCallerWriteFailure` in `internal/runtime/automation_dispatch_windows_test.go` (commit `bd2d3ce9`). Two native VARIANT ByRef cells are changed; first caller writeback rejects, second succeeds. The test requires the aggregate sync error while verifying the second caller reference is still updated.
- Confirmed `InvokeNativeAutomationDispatch` always calls `parameters.SyncByReferences()` immediately after `IDispatch::Invoke`, before checking HRESULT. Existing native fixture tests cover BSTR, VARIANT, SAFEARRAY, and IDispatch output publication even when Invoke returns E_FAIL. This is intentional: a COM server may write output storage before returning failure.
- No local Windows Go test was executed. Check CI for commit `bd2d3ce9`; if jobs fail without logs, report that limitation rather than attributing it to the code.
- Next: inspect the behavior of failed `Sync()` for native IDispatch output and resource ownership, then decide whether an explicit regression is missing for writeback error combined with failed HRESULT (both errors must remain observable).
- Detailed record: `docs/DEVLOG_2026-12-06_MIXED_SOURCE_ARGUMENTS.md`.


## 2026-12-06 continuation — HRESULT plus ByRef writeback failure

- Added `TestNativeIDispatchInvokeFixtureJoinsHRESULTAndByRefWritebackErrors` in `internal/runtime/automation_dispatch_fixture_windows_test.go` (commit `5b3d4688`). A simulated COM server changes a BSTR ByRef output then returns `E_FAIL`; the caller reference rejects its write. The test asserts the returned error contains both `0x80004005` and the caller writeback error, that the writer is called once, and that the fixture IDispatch refcount returns to baseline after cleanup.
- This exercises the real native `Invoke` path and its `errors.Join(invokeErr, byRefErr, ...)` aggregation. It complements existing failed-HRESULT output publication tests and the earlier per-argument sync-continuation test.
- No local Windows Go test was executed; inspect CI for commit `5b3d4688` and report only observable evidence.
- Next: review cleanup behavior when `Sync()` itself fails while converting native output (before caller writeback), especially BSTR/SAFEARRAY/IDispatch ownership. Avoid assuming cleanup is complete from the refcount-only assertion.


### CI follow-up — 2026-12-06

- Workflow run `47595428353` for commit `daf72a014d01f5367d45e729584ee380e9cc4dd9` has completed with failure in both `Windows native Automation (Go 1.23)` and `Test (Go 1.23)` jobs. The GitHub job response exposes `steps=null` and no logs URL, so the failure remains unclassified (runner/setup/infrastructure versus code); it does not establish that tests executed. Both recent code commits remain unverified pending a runner with usable logs or a local Windows amd64 execution.


## 2026-12-06 continuation — Temporary SAFEARRAY VARIANT cleanup ownership

- Fixed a cleanup-ownership gap for stack-local VARIANT values used by native SAFEARRAY insertion and element retrieval.
- SAFEARRAY insertion registers temporary VARIANT cleanup with the enclosing Automation resource scope. SAFEARRAY element retrieval creates a dedicated cleanup scope and retains it on the SAFEARRAY when immediate VariantClear fails; Close retries pending temporary cleanup before destroying the array.
- Added a Windows/amd64 regression that injects one failed element-read cleanup and verifies a later Close retries the same native VARIANT address and then destroys the SAFEARRAY.
- Commits: b94e04b1 (implementation), b41b2d7b (regression), plus the dedicated devlog.
- No local Windows Go test was run. CI status for the latest commit: [{"id":47596699603,"status":"completed","conclusion":"failure","run_number":9481}]. Treat as unverified until a usable Windows runner completes the test suite.
- Next: add SAFEARRAY insertion-path retry coverage through the enclosing resource scope, then audit other stack-local native VARIANT creation/clear paths for durable cleanup ownership.


## 2026-12-06 continuation — SAFEARRAY insertion cleanup regression

- Added an integration test using a real one-element SAFEARRAY(VARIANT), injecting one failed clear of the temporary insertion VARIANT and verifying AutomationResourceScope retries cleanup before SafeArrayDestroy.
- Test commit: 747dbe6a; details appended to docs/DEVLOG_2026-12-06_TEMP_VARIANT_CLEANUP_OWNERSHIP.md.
- CI workflow state for this test commit: [{"id":47596738292,"status":"queued","conclusion":null,"run_number":9484}]. The prior run 47596699603 failed both Go 1.23 jobs with steps=null and logs_url=null; no test execution is established. Do not mark these Windows regressions verified.
- Next: audit remaining native VARIANT creation/clear sites, particularly native Invoke result decoding and ByRef result conversion, and give each temporary native allocation a retry-capable owner.


- CI follow-up: run 47596738292 (run 9484) completed with both jobs failed and returned steps=null/logs_url=null. The source tests remain unverified; no conclusion about code correctness can be drawn from this run.


## 2026-12-06 continuation — Invoke-scoped nested SAFEARRAY element cleanup

- `NativeAutomationSafeArray.ElementWithScope` now lets `SafeArrayGetElement` temporary VARIANT cleanup join the caller's resource scope. Native Invoke result decoding propagates that same scope through SAFEARRAY elements, so element temporaries are cleared before the result VARIANT destroys its original SAFEARRAY.
- The malformed two-element SAFEARRAY fixture now injects a failed cleanup for the second element's temporary IDispatch VARIANT. It verifies first Close reports the failed cleanup but still clears the other element and destroys the original SAFEARRAY; second Close retries the retained temporary VARIANT and balances the COM reference. Commits: `c20233d3`, `840cb989`, `a24b2298`, `a4dbfe9e`, `2b8fd14f`.
- CI run `47596981553` (run 9493) completed with both Go 1.23 jobs failed and no steps/log URLs. The test remains unverified; no local Windows execution or gofmt was run.
- Next: audit EXCEPINFO deferred BSTR ownership and NativeAutomationVariantArgBuffer cleanup registration order, then add retryable cleanup coverage for scalar Invoke results.


- Follow-up review found and fixed a late-registration double-clear hazard: `AutomationResourceScope.Own` already attempts cleanup immediately for a closed scope, so ElementWithScope must not issue a second VariantClear after Own returns its closed-scope error. Added a Windows regression asserting exactly one clear call. Commits `0fcbcfcc`, `e156a91d`.
- CI for this regression commit: [{"id":47597081446,"status":"completed","conclusion":"failure","run_number":9497}].


## 2026-12-06 continuation — EXCEPINFO deferred-fill callback contract

- `InvokeNativeAutomationDispatch` now calls `EXCEPINFO.pfnDeferredFillIn` only for `DISP_E_EXCEPTION` (`0x80020009`), not for successful Invoke or unrelated HRESULTs. The callback pointer is cleared before invocation because it is one-shot.
- Added an injectable callback seam and Windows tests: one verifies HRESULT gating; another injects a failing callback that populates Source/Description/HelpFile BSTRs, then verifies callback non-reentry, successful exception-info copying, and release of all BSTRs by the pre-registered resource scope.
- Commits: `5cfefe77`, `3cb9b327`, `1804642d`, `31369bb8`. Latest test commit had no workflow run visible at inspection; no local Windows test or gofmt was run. Treat as unverified.
- Next: inject scalar Invoke result VariantClear failure and verify scope retry; audit BSTR copy-failure cleanup and NativeAutomationVariantArgBuffer ownership/transfer ordering during partial SAFEARRAY marshalling.


## 2026-12-06 continuation — Invoke result VariantClear retry and BSTR decode failure

- Added `nativeBSTRLenCall` injection and two Windows/amd64 regressions. One injects a first-attempt `VariantClear` failure for a scalar BSTR Invoke result, verifies the resource scope retains and retries the result VARIANT, and checks subsequent Close does not clear twice. The other injects an overflowing BSTR length so decode fails, then verifies the scope still clears the owning result VARIANT.
- Commits: `a06d65e0`, `1b0f13c8`.
- CI run `47597464748` (run 9507) failed both Go 1.23 jobs with `steps=null`; direct job-log retrieval returned BlobNotFound. No local Windows test or gofmt was run; treat tests as unverified.
- Next: exercise the same scalar result cleanup retry through the full native IDispatch fixture, then cover VARIANTARG buffer partial-build ownership and SAFEARRAY transfer ordering for mixed BSTR/array arguments.


## 2026-12-06 continuation — end-to-end scalar BSTR Invoke result cleanup

- Extended the native IDispatch fixture to populate a scalar `pVarResult` VARIANT and added an end-to-end test for a BSTR result. The test executes `dispatch.Invoke`, injects one `VariantClear` failure after result decoding, and verifies the first scope Close reports it while the second retries and releases the result exactly once.
- Commits: `802713a8`, `914e50f5`.
- CI run `47597597841` (run 9511) again failed both Go 1.23 jobs with no steps/log URLs. Failed jobs were re-run, but no rerun result was confirmed at handoff. No local Windows test or gofmt was run; keep this regression unverified.
- Next: audit `NativeAutomationVariantArgBuffer` build/transfer/close ordering for mixed BSTR and SAFEARRAY arguments, especially a later marshal failure after an earlier array has transferred into the contiguous rgvarg buffer.


## 2026-12-06 continuation — partial VARIANTARG SAFEARRAY ownership retry

- Added `TestNativeAutomationVariantArgBufferPartialBuildRetriesTransferredSafeArray`. It builds a contiguous argument buffer with a SAFEARRAY(VARIANT) containing a BSTR, a scalar BSTR, and then an unsupported trailing IDispatch argument. This forces partial-build cleanup after the earlier SAFEARRAY and scalar BSTR have already been marshalled.
- Injected one `VariantClear` failure specifically at the transferred SAFEARRAY slot. The test checks reverse-order cleanup of later slots, retry of the same array-bearing VARIANTARG through the caller resource scope, no duplicate scalar BSTR clear, and idempotent subsequent Close.
- Commits: `7e0314d0`, `98ae2190`.
- CI run `47597796019` (run 9515) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; test remains unverified.
- Next: cover SAFEARRAY construction failure after partial insertion where temporary element VARIANT cleanup fails, ensuring array destruction waits until temporary cleanup obligations are discharged; then cover multiple failed rgvarg slots in one cleanup pass.


## 2026-12-06 continuation — SAFEARRAY insertion failure and deferred temporary cleanup

- Added a `safeArrayPutElementCall` injection seam and a regression where the first BSTR SAFEARRAY element inserts successfully, the second insertion fails, and clearing its temporary VARIANT also fails once.
- The test verifies both errors are surfaced, SAFEARRAY destruction is deferred while the temporary VARIANT remains owned, scope cleanup retries the temporary VARIANT before destroying the array, and repeated Close is idempotent.
- Commits: `71b074a2`, `dfb3739b`.
- CI run `47597915587` (run 9519) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; keep the regression unverified.
- Next: cover multiple independently failed rgvarg slots in one cleanup pass, then exercise mixed BSTR/SAFEARRAY arguments through the native IDispatch fixture.


## 2026-12-06 continuation — multiple failed VARIANTARG slots

- Added `TestNativeAutomationVariantArgBufferRetriesMultipleFailedSlotsOnly`. It injects independent first-attempt VariantClear failures for two slots in a four-element `rgvarg` buffer, verifies cleanup continues across all slots, and confirms the retry pass touches only the two failed slots in reverse order.
- Test commit: `eff959cc`.
- CI run `47597998671` (run 9522) failed both Go 1.23 jobs with no steps/log URLs. No local Windows test or gofmt was run; test remains unverified.
- The ownership suite now covers partial argument-buffer construction after SAFEARRAY transfer, insertion failure with pending temporary VARIANT cleanup, delayed SAFEARRAY destruction, and multiple independent rgvarg cleanup failures.
- Next: exercise mixed BSTR/SAFEARRAY arguments end-to-end through the native IDispatch fixture, checking DISPPARAMS order and cleanup on both Invoke success and failure.


## 2026-12-06 continuation — mixed BSTR/SAFEARRAY native Invoke arguments

- Extended the native IDispatch fixture to decode and compare complete expected argument values, including SAFEARRAY(VARIANT) contents, instead of checking only VARTYPEs.
- Added `TestNativeIDispatchInvokeFixtureReceivesMixedBSTRAndSafeArrayArguments`. The caller passes BSTR, SAFEARRAY(VARIANT) with BSTR/I4/BOOL elements, and another BSTR; the fixture verifies reverse COM `rgvarg` order, array lower bound, and each payload.
- Commits: `82483159`, `7b8e9971`, `3b1f861a`.
- CI run `47598248505` (run 9527) failed both Go 1.23 jobs with no steps/log URLs. No local Windows test or gofmt was run; keep this test unverified.
- Next: test failed HRESULT cleanup for mixed BSTR/SAFEARRAY inputs and verify every caller-owned argument is released exactly once.


## 2026-12-06 continuation — mixed argument cleanup after failed Invoke

- Added `TestNativeIDispatchInvokeFixtureFailedHRESULTRetriesMixedArgumentCleanup`. The fixture checks reversed COM argument order and complete BSTR/SAFEARRAY payloads, then returns E_FAIL. Caller-scope cleanup injects one failure for the SAFEARRAY slot and verifies other slots are still cleared, the exact failed slot is retried, and repeated Close is idempotent.
- Test commit: `b5a4212f`.
- CI run `47598349608` (run 9530) failed both Go 1.23 jobs with no steps/log URLs. No local Windows test or gofmt was run; keep this test unverified.
- The native fixture now covers mixed BSTR/SAFEARRAY argument values through Invoke success and failure, including argument reversal and cleanup retry.
- Next: harden fixture-side SAFEARRAY decode-failure behavior without masking caller ownership cleanup; then advance VT_DISPATCH / VT_UNKNOWN return support and explicit reference-count ownership tests.


## 2026-12-06 continuation — VT_DISPATCH Invoke result ownership

- Added VT_DISPATCH decoding by acquiring an independent `NativeAutomationDispatchReference` with AddRef. The Invoke result VARIANT retains its original reference and remains scope-owned; VariantClear can release that reference without invalidating the returned VBA Object.
- Replaced the former unsupported-result regression with `TestNativeIDispatchInvokeFixtureReturnsOwnedDispatchReference`, checking returned object type, pointer identity, reference counts, and validity after scope closure.
- Commits: `5ef89a02`, `f9edffcc`.
- CI run `47598500214` (run 9534) failed both Go 1.23 jobs with no steps/log URLs. No local Windows test or gofmt was run; implementation remains unverified.
- Next: close the acquired dispatch reference if VBA Variant conversion fails; cover NULL VT_DISPATCH and failed AddRef; then implement the corresponding VT_UNKNOWN ownership path without weakening scope/result ownership separation.


## 2026-12-06 continuation — VT_DISPATCH null result and conversion cleanup

- Added cleanup of the newly acquired dispatch AddRef if VBA Variant conversion fails before the returned Variant can own it.
- Extended the native fixture to produce a NULL VT_DISPATCH and added `TestNativeIDispatchInvokeFixtureReturnsNullDispatchAsNothing`; NULL maps to VBA `Nothing` without an extra COM reference.
- Commits: `9c68b3a2`, `e086ee0d`.
- Workflow lookup for `e086ee0d` returned no runs yet. No local Windows test or gofmt was run; pending CI verification.
- Next: test failed AddRef and then implement VT_UNKNOWN using an IUnknown-specific ownership wrapper/shared interface abstraction, never dispatching through an IUnknown vtable.


## 2026-12-06 continuation — AddRef failure and VT_UNKNOWN

- Added `nativeCOMAddRefCall` seam and a regression for zero-return AddRef in both reference construction and AddRefPointer; failures must not alter existing ownership.
- Added platform-neutral VT_UNKNOWN validation/conversion and a Windows/amd64 `NativeAutomationUnknownReference` that owns one IUnknown reference but intentionally exposes no Invoke operation.
- Native result decoding acquires an independent IUnknown reference; conversion failure releases it. `TestNativeIDispatchInvokeFixtureReturnsOwnedUnknownReference` verifies pointer identity, reference counts, and lifetime beyond result VARIANT cleanup.
- Commits: `6cf4f712`, `474132c3`, `fbbbd75d`, `9d4f99a7`, `14fdd1a5`, `e7d66650`, `f1faf201`, `6a6430d2`, `bb2015b4`, `78f947b3`.
- CI run `47598908029` (run 9550) failed both Go 1.23 jobs with `steps=null`, `logs_url=null`, and no runner IDs. No local Windows test or gofmt was run; all new native behavior remains unverified.
- Next: test NULL VT_UNKNOWN, AddRef failure during result decode with result VARIANT still scope-cleared, and retryable IUnknown Release. Then evaluate a shared COM interface reference abstraction without merging IUnknown and IDispatch invocation contracts.


## 2026-12-06 continuation — NULL VT_UNKNOWN and failed decode AddRef

- Added fixture support and `TestNativeIDispatchInvokeFixtureReturnsNullUnknownAsNothing`; NULL VT_UNKNOWN maps to VBA Nothing without acquiring an interface reference.
- Added `TestNativeIDispatchInvokeUnknownAddRefFailureStillClearsResultVariant`; a forced zero AddRef during decode returns an error while the result VARIANT remains scope-owned and its original IUnknown reference is still released by VariantClear.
- Commits: `6eb10d30`, `3a6499a7`.
- CI run `47599020070` (run 9554) failed both Go 1.23 jobs with no steps/log URLs/runner IDs. No local Windows test or gofmt was run; keep tests unverified.
- Next: verify retryable IUnknown Release failure, then consider a shared IUnknown lifetime primitive without giving IUnknown an Invoke capability.


## 2026-12-06 continuation — retryable IUnknown Release lookup

- Added `TestNativeAutomationUnknownReferenceReleaseLookupFailureCanRetry`: temporarily removes the Release vtable slot in a private fixture vtable, verifies Close retains its pointer and ownership on lookup failure, then restores the slot and retries successfully. Repeated Close is idempotent.
- COM Release returns a reference count rather than HRESULT; zero is valid and is not a detectable failure.
- Test commit: `92f7a59d`.
- CI run `47599098034` (run 9557) failed both Go 1.23 jobs with no steps/log URLs/runner IDs. No local Windows test or gofmt was run; test remains unverified.
- Next: consolidate common IUnknown AddRef/Release mechanics without adding Invoke to IUnknown; then cover wrapper concurrency and scope Register/Close behavior.


## 2026-12-06 continuation — shared COM interface lifetime

- Added interface-neutral AddRef/Release helpers in `automation_interface_reference_windows.go`, based only on IUnknown's first three vtable slots. IDispatch delegates reference lifetime to this primitive; `Invoke` remains dispatch-only. IUnknown now uses the same primitive and supports scope registration.
- Added tests for concurrent IUnknown Close, scope-managed ownership, and independent AddRefPointer lifetime.
- Commits: `2419fecc`, `0a7c1593`, `c93b1d2a`, `c8289e8a`, `c76a54fd`.
- CI run `47599294742` (run 9563) failed both Go 1.23 jobs; job metadata had no steps/log URL/runner ID and log retrieval returned 404 BlobNotFound. No run was visible yet for final commit `c76a54fd`. No local Windows test or gofmt was run; do not mark tests passed.
- Next: inspect Actions workflow trigger/matrix, add a blocking-fixture IDispatch Invoke-vs-Close concurrency test, then model QueryInterface as an explicit typed capability.


- Follow-up: Dispatch reference construction now also delegates to the shared `addRefNativeAutomationInterface` primitive (`62b0324c`), removing the last duplicated AddRef vtable lookup.
- CI run `47599459997` (run 9567) again failed both Go 1.23 jobs immediately with no steps/log URL/runner ID. This is not enough evidence to attribute the failure to code or infrastructure.


## 2026-12-06 continuation — typed QueryInterface and Invoke/Close synchronization

- Added a blocking native fixture regression proving Dispatch.Close waits until an in-flight Invoke returns, then releases the interface reference exactly once.
- Added native GUID definitions and shared QueryInterface dispatch through IUnknown vtable slot 0. Both IDispatch and IUnknown wrappers now expose explicit `QueryInterfaceUnknown` and `QueryInterfaceDispatch` methods, returning typed wrappers with independent ownership. HRESULT failure and unexpected non-NULL failure output are handled; successful NULL output is rejected.
- Fixture supports IID_IUnknown and IID_IDispatch with AddRef accounting. Tests cover all four typed conversion directions, unsupported IID, and cleanup of a non-NULL pointer returned alongside failure.
- Commits: `212d4c85`, `3d702aa5`, `fed9c3f4`, `7f071c7f`, `8d247643`, `af2da0b2`, `32cb6c21`, `568549bc`, `3e505e04`.
- CI run `47599814383` (run 9578) failed both jobs after about two seconds. Raw Jobs API shows empty steps, runner ID 0, and no runner name; no logs/artifacts were produced. This resembles a runner startup/dispatch failure, but is not definitive proof of the cause. No local Windows tests or gofmt were run; keep changes unverified.
- Next: address runner-start diagnostics, add a true IUnknown-only fixture vtable, and test unsupported IDispatch QueryInterface from that interface plus malformed successful output handling.


## 2026-12-06 continuation — IUnknown-only QueryInterface boundary

- Added a genuine three-slot IUnknown-only fixture vtable. It supports IID_IUnknown but not IID_IDispatch.
- Added tests proving QueryInterfaceDispatch returns E_NOINTERFACE without mutating source ownership, QueryInterfaceUnknown succeeds with an independent reference, and S_OK with a NULL output is rejected.
- Commit: `7dd62da8`.
- CI run `47599924007` (run 9581) again failed both jobs without exposed steps or logs. The raw job API previously showed runner ID 0 and empty steps; no local Windows test or gofmt was run. Treat native code as unverified.
- Next: design typed capability wrappers for other COM interfaces and integrate typed QueryInterface results into AutomationValue without treating arbitrary IUnknown as IDispatch.


## 2026-12-06 continuation — generic COM interface references

- Added `NativeAutomationInterfaceID` and generic `NativeAutomationInterfaceReference` for arbitrary queried IIDs. It owns one reference, exposes IID/pointer/AddRef/scope registration/retry-safe Close, and deliberately has no Invoke method.
- Both IUnknown and IDispatch wrappers now offer `QueryInterface(NativeAutomationInterfaceID)` returning the generic owner. A custom-IID fixture regression checks IID retention, independent AddRef, resource-scope cleanup, idempotent Close, and final reference balance.
- Commits: `9bb8c826`, `12fa90a3`, `d21834c4`.
- CI run `47600117770` (run 9586) failed both jobs with null steps/log URLs; no actionable test output exists. No local Windows tests or gofmt were run. Treat the batch as unverified.
- Next: implement explicit promotion helpers only for canonical IUnknown/IDispatch IIDs, then inject generic AddRef/Release failures and tighten QueryInterface failure-output cleanup. Generic interface references must not gain Invoke or be treated as dispatch by inference.


## 2026-12-06 continuation — late NativeAutomationVariantArg registration cleanup

- A follow-up ownership audit found the same late-registration double-clear pattern previously fixed in SAFEARRAY element construction: BuildNativeAutomationVariantArg called scope.Own(result.Clear), then called result.Clear again when Own returned an error. AutomationResourceScope.Own already attempts cleanup immediately for a closed scope and retains a failed cleanup callback for retry.
- Removed the second Clear call. Added TestBuildNativeAutomationVariantArgClosedScopeRetriesLateBSTRCleanup using a real BSTR payload and an injected transient VariantClear failure. The test asserts one attempt during late registration, one retry on the next scope.Close, and no third attempt after success.
- Commits: 031d3dac (fix), 0d32c28c (regression test).
- No Windows/amd64 local execution was available. Workflow lookup for the test commit returned no run at handoff time. Do not claim gofmt, compilation, or tests passed; this regression remains unverified until a functioning Windows runner executes it.
- Next: search all scope.Own call sites for the same "Own error then explicit cleanup" anti-pattern, especially BSTR, IDispatch/IUnknown, SAFEARRAY, and ByRef owners. For every late-registration path, preserve exactly one immediate cleanup attempt and retain failed cleanup obligations for retry.


## 2026-12-06 continuation — audit of late resource registration cleanup

- Extended the late-registration audit beyond SAFEARRAYs. Found the same redundant immediate retry in BuildNativeAutomationVariantArg: after scope.Own(result.Clear) failed on a closed scope, the builder called Clear a second time even though Own had already attempted cleanup and retained failures. Removed that second call.
- Added TestBuildNativeAutomationVariantArgClosedScopeRetriesLateBSTRCleanup. It uses a real BSTR payload, injects a transient first VariantClear failure, checks exactly one attempt during registration, then checks one successful retry on scope.Close and idempotence afterward.
- Found the same pattern in buildNativeAutomationByRefArgument after scope.Own(result.Close). Removed the explicit second Close so the scope remains the single retry coordinator for failed late registration.
- Commits: 031d3dac (VARIANT fix), 0d32c28c (VARIANT regression), 2b5fb0c0 (ByRef audit fix).
- CI: run 47600518298 (run 9599) for the VARIANT regression and run 47600594125 (run 9600) for the ByRef fix both report failure in both Go 1.23 jobs. The jobs API returned steps=null/logs_url=null; direct log retrieval returned BlobNotFound. These runs provide no evidence that tests executed and do not establish a source failure. No local Windows/amd64 test or gofmt was run; both changes remain unverified.
- Next: continue auditing every late-registration path and add focused tests where failure can be injected deterministically. Then restore actionable Windows CI before claiming native compatibility or test success.

## 2026-12-06 continuation — preserve native ByRef output ownership on cleanup failure

- Found a retry-safety bug in NativeAutomationByRefArgument.InitializeOutput: for BSTR*, IDispatch**, and SAFEARRAY(VARIANT)** it zeroed the caller-visible pointer cell before the release operation had succeeded. If SysFreeString lookup, IUnknown::Release, or SafeArrayDestroy failed, the cleanup callback returned an error but the pointer had already been discarded; AutomationResourceScope could retry only an empty cell, leaking the original resource.
- Changed the order to release first and clear the pointer cell only after successful cleanup. SAFEARRAY destruction now uses the existing safeArrayDestroyCall seam. Added narrow BSTR-free and dispatch-release seams for deterministic failure injection.
- Added Windows/amd64 regression tests for all three pointer-bearing [out] types. Each test injects one cleanup failure, asserts the original pointer remains in the native cell, retries initialization, and verifies the cell becomes NULL only after success.
- Commits: 40b5cc81 (fix), c1bc49f1 (regression tests).
- Verification: no local Windows/amd64 execution was available at commit time. Do not claim gofmt, compilation, or tests passed until the Windows runner executes these tests. CI status must be checked against the test commit before treating this as verified.
- Next: audit Close and Sync for the same clear/transfer pointer before fallible release pattern, especially VARIANT cell cleanup, BSTR replacement, SAFEARRAY replacement, and IDispatch ownership handoff. Preserve the user's project boundary: VBA runtime first; Office integration remains a later adapter to the existing Go Office kernel.
- CI check for regression-test commit c1bc49f1: workflow run 47600770443 (run 9603) completed with both Go 1.23 jobs marked failure. The Jobs API again returned steps=null and logs_url=null, so the result is non-diagnostic; it does not establish a source/test failure or a passing run. The new Windows-only regressions remain unverified.
## 2026-12-06 continuation — ByRef dispatch rejection rollback

- Corrected a malformed import sequence in the prior ByRef regression test file. The test commit had contained literal escape characters in the import block; this was a source-generation defect and the test file must not be considered compile-verified. Correction commit: d0e01144.
- Continued the ownership audit in NativeAutomationByRefArgument.readNative. When a COM callee supplied a non-NULL IDispatch pointer that failed adapter validation, the old code discarded the pointer before the compensating Release. If Release failed, the native cell no longer retained the cleanup obligation.
- The rejection path now attempts Release first and clears the pointer cell only after successful Release. If Release fails, the pointer remains in the cell so a subsequent Sync can retry the compensating release. Added a Windows/amd64 test using a safely rejected NULL-vtable object pointer and an injected Release failure/success sequence.
- Commits: c3f85cb9 (fix), 97774eab (regression test).
- Verification: no Windows/amd64 execution was available. The prior workflow run 47600770443 returned failure for both jobs but exposed no steps/logs; this cannot establish whether the malformed test source was compiled. The import correction and new dispatch retry test remain unverified until a diagnosable Windows run succeeds.
- Next: audit the remaining ownership handoffs in ByRef writeNative and Sync, especially replacement of an existing BSTR/SAFEARRAY value, caller writeback failure, and COM output pointer adoption. Run gofmt and cross-compilation/tests on a Windows runner before marking this batch complete.
- Re-ran the failed jobs for workflow run 47600924177 after confirming the import correction was present on main. The retry again completed with both jobs marked failure and `steps=null` / `logs_url=null`; this remains non-diagnostic and the Windows tests are still unverified.

## 2026-12-06 continuation — ByRef close and dispatch Sync retry

- Fixed another ownership-loss path in NativeAutomationByRefArgument.Close for BSTR*: the pointer cell was cleared before SysFreeString lookup/invocation. Close now uses the injectable freeNativeAutomationBSTRCall seam and clears the cell only after that operation returns success. Commit: e18f2efa.
- Added a Windows/amd64 regression test that injects one SysFreeString failure, verifies the BSTR pointer remains in the native cell, retries Close, and verifies the native allocation is released and the ByRef storage is freed. Commit: be127ad0.
- Found a dispatch Sync retry bug: readNative transfers the returned IDispatch reference out of native storage, but Sync previously had no durable pending state if AutomationReferenceCell.Write or the original-storage writeback failed. A later Sync could reread NULL and lose the returned interface. Sync now retains a pending dispatch value, tracks whether the shared cell has accepted it, retries only the incomplete stage, and lets Close dispose of a pending value if the call scope is abandoned. Commit: 9ad811ce.
- Added a Windows/amd64 regression test for a caller writeback failure after dispatch adoption. It verifies the native cell is NULL only after ownership has moved into the pending Go value, the shared reference cell retains the adopted interface, and a subsequent Sync retries writeback without rereading or losing the interface. Commit: 8821fec4.
- Verification: these Windows/amd64 changes have not been compiled or executed in a Windows environment. Previous CI runs still returned failures with no job steps or logs; do not mark these tests as passing until a diagnosable Windows run succeeds.
- Next: audit ByRef Close cleanup for all resource kinds, and inspect BSTR/SAFEARRAY/VARIANT Sync conversion failures for ownership leaks. Preserve retry state until caller writeback and resource adoption are both complete.
- CI check for test commit 8821fec4: workflow run 47601180517 (run 9614) reports both Go 1.23 jobs as failure, but the Jobs API again exposes `steps=null` and `logs_url=null`. This is non-diagnostic; neither source failure nor test success can be inferred. No Windows test pass is claimed.

## 2026-12-06 continuation — pending Dispatch cleanup on abandoned Sync

- Extended the ByRef Dispatch retry audit through the abandonment path. When Sync has adopted an IDispatch pointer and written it into the shared reference cell but caller writeback fails, closing the ByRef argument must dispose of the pending owned interface and clear the shared cell. The existing Close implementation already performs this cleanup; added a focused regression test to lock down the release count, wrapper closure, and cell reset.
- Test: `TestNativeAutomationByRefCloseDisposesPendingDispatchAfterWritebackFailure`. Commit: 04f206c0.
- Verification remains pending on Windows/amd64. The latest source changes are platform-gated; previous workflow failures exposed no job steps or logs, so no pass is claimed.
- Next: continue reviewing native VARIANT/SAFEARRAY/ByRef cleanup paths and improve diagnosability of Windows CI before treating native Automation regressions as verified.
- CI for commit 04f206c0: workflow run 47601353868 (run 9617) again reports both Go 1.23 jobs as failure with `steps=null` and `logs_url=null`. The failure remains non-diagnostic; Windows tests have not been verified.

## 2026-12-06 continuation — SAFEARRAY late cleanup and ByRef close retry

- Audited SAFEARRAY construction when its resource scope has already closed. `AutomationResourceScope.Own` immediately invokes cleanup and retains a failed late cleanup for a later scope.Close retry. `BuildNativeAutomationSafeArray` then made an unnecessary second direct `result.Close()` attempt after Own returned an error. Removed that eager retry so one construction attempt produces one SafeArrayDestroy attempt and the scope remains the sole retry owner. Commit: ece63a07.
- Added `TestBuildNativeAutomationSafeArrayClosedScopeDoesNotRetryFailedDestroyImmediately`: injects one SafeArrayDestroy failure during late registration, verifies only one attempt occurs in the builder, then verifies scope.Close retries successfully and does not repeat cleanup. Commit: 4f6a5329.
- Added `TestNativeAutomationByRefCloseRetainsSafeArrayWhenDestroyFails`: verifies ByRef.Close preserves both the SAFEARRAY pointer and backing storage after a failed destroy, then retries and frees storage only after successful destruction. Commit: 06462260.
- Verification: Windows/amd64 tests are not executed in this environment. CI must be checked after the latest test commit; prior GitHub job metadata was non-diagnostic (no steps/log URLs).
- Next: continue the resource ownership audit for VARIANT ByRef and SAFEARRAY element conversion; ensure every failed native cleanup has one durable retry owner and no eager duplicate cleanup path.
- CI for test commit 06462260: workflow run 47601571535 (run 9622) reports both Go 1.23 jobs as failure, but each job again has `steps=null` and `logs_url=null`. The failure is non-diagnostic; no test pass is claimed.

## 2026-12-06 continuation — decoded COM reference graph cleanup

- Audited `automationValueFromNativeVariantWithScope` and `automationValueFromNativeSafeArray`. Decoding VT_DISPATCH / VT_UNKNOWN acquires independent AddRef-owned wrappers. When a later SAFEARRAY element failed to decode, earlier decoded object wrappers were not released; likewise, a failed final value validation or conversion could strand references nested inside a Variant array.
- Added `closeAutomationValueReferences`, which walks nested Automation SAFEARRAY values in reverse order and closes decoded `NativeAutomationDispatchReference` / `NativeAutomationUnknownReference` wrappers.
- Native VARIANT decode now releases the acquired object wrapper if final validation fails. SAFEARRAY decode now releases all previously decoded elements if a later element fails, and releases the complete decoded graph if final validation fails. Invoke result conversion failure now releases the complete nested graph instead of only checking a top-level object.
- Added `TestCloseAutomationValueReferencesReleasesNestedDispatchAndUnknown`, verifying nested dispatch/unknown references are released in reverse traversal order and cleanup is idempotent.
- Commits: implementation `20c9cd86`; regression test `6dc5fb67`; removed an invalid test fixture that implied Release could report errors although the current Release seam is void (`6d5deef2`).
- Verification: Windows/amd64 tests not run locally. CI status must be checked after the regression-test commit; no claim of test success.
- CI for regression-test commit 6dc5fb67: workflow run 47601765042 (run 9626) reports both Go 1.23 jobs as failure, but both job records again expose `steps=null` and `logs_url=null`. This is non-diagnostic; neither native Windows tests nor the portable suite can be claimed as passing from this result.

## 2026-12-06 continuation — preserve failed decoded COM cleanup

- Follow-up audit found that recursive decoded-reference cleanup errors were ignored on the Invoke result conversion-failure path. A failed `IUnknown::Release` could leave the wrapper alive but lose the only reachable retry owner when the local decoded value was discarded.
- Added `cleanupDecodedAutomationValue(value, scope)`: it attempts reverse-order graph cleanup; if any Release fails, it registers a retry callback with the invocation resource scope. The retry remains owned by the scope and can run on a later `scope.Close()`.
- Applied the helper to Invoke result conversion failure, final VARIANT validation failure, partial SAFEARRAY element decode failure, and final SAFEARRAY validation failure.
- Added `TestCleanupDecodedAutomationValueRetainsFailedReleaseInScope`, which makes the synthetic IUnknown::Release vtable slot unavailable, verifies the pointer remains intact and the cleanup obligation is retained, restores the slot, then verifies scope.Close retries exactly once.
- Commits: implementation `522bf61e`; regression test `76d4d9d0`.
- Verification: Windows/amd64 tests not executed locally; inspect GitHub CI after the test commit. Do not claim test success without a successful run.
- CI for regression-test commit 76d4d9d0: workflow run 47601905541 (run 9631) reports both Windows native Automation and portable Go 1.23 jobs as failure; both job records again return `steps=null` and `logs_url=null`. The result remains non-diagnostic and cannot establish whether source tests failed or runner infrastructure failed.

## 2026-12-06 continuation — late Invoke result registration retry

- Audited the native Invoke result VARIANT registration path and found the same late-registration double-cleanup pattern previously removed from SAFEARRAY construction: when `scope.Own(result.Clear)` ran against an already-closed scope, `Own` attempted cleanup and retained a failed obligation, but the caller immediately called `result.Clear()` again.
- Removed the redundant inline retry and isolated registration in `ownNativeInvokeResult`, documenting that the scope owns retry scheduling.
- Added `TestOwnNativeInvokeResultClosedScopeDoesNotRetryFailedClear`: a closed scope triggers exactly one immediate failing `VariantClear`, retains the obligation, retries once on a later `scope.Close`, and remains idempotent after success.
- Commits: `75c84883` (remove duplicate immediate cleanup), `e73e4da6` (isolate ownership registration), `68c55118` (regression test).
- Verification: Windows/amd64 tests have not been executed locally. CI result is recorded below after the workflow run is inspected.
- CI for regression-test commit `68c55118`: run 47602048129 (run 9636) reports both Go 1.23 and Windows native Automation jobs as failure. The jobs endpoint again returns `steps=null` and `logs_url=null`; direct log retrieval for both job IDs returns `BlobNotFound`. This is not enough evidence to attribute the failure to the patch or to runner infrastructure. No tests are claimed as passed.


## 2026-12-06 continuation — Invoke-result SAFEARRAY descriptor validation

- Refactored `automationValueFromNativeSafeArray` to call the shared `readNativeSafeArrayBounds` helper rather than bypassing it with direct Windows API calls.
- Invoke-result SAFEARRAY decoding now shares the direct SAFEARRAY path's dimension-order normalization, HRESULT checks, rank validation, and inverted-bound rejection. It also uses the injectable bounds seams.
- Added `internal/runtime/automation_invoke_safearray_bounds_windows_test.go` covering failed LBound, failed UBound, and inverted bounds; each case verifies element reads do not begin after descriptor validation fails.
- Commits: `55d22af6` (implementation), `387d3df6` (regression tests), `856ed02b` (devlog).
- CI run `47602184266` (run 9640) completed with both Go 1.23 jobs marked failed. The Jobs API returned `steps=null` and `logs_url=null` for both jobs. This is not actionable test output and does not establish whether compilation or tests ran. No local Windows amd64 test was run; this batch remains unverified.
- Next: execute the Windows/amd64 Automation suite and full Go tests on a functioning runner; continue validating zero-element SAFEARRAY semantics against the Windows API/VBA contract before changing portable array behavior.
- Architecture remains unchanged: GoVBA owns the interpreted VBA runtime; Office object-model integration is a later Host Adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — unallocated SAFEARRAY representation

- Confirmed and pinned the existing distinction between an unallocated dynamic array and an allocated SAFEARRAY: the portable Automation form uses `VT_ARRAY|VT_VARIANT` with an empty payload and no bounds; native construction returns an explicit owner with a NULL SAFEARRAY pointer; transfer preserves NULL and closes the wrapper.
- Added a portable round-trip regression proving `AutomationValueToVariant` returns an unallocated Array Variant rather than an allocated array.
- Added Windows/amd64 tests for NULL-pointer construction/transfer/cleanup and for rejecting a zero-element native dimension. The latter follows [MS-OAUT] SAFEARRAYBOUND, which requires nonzero `cElements`; do not encode an empty dimension as `Upper = Lower - 1`.
- Commits: `a57a5b52` (portable round-trip), `a5b51a57` (native ownership and zero-count tests), `04bc8d63` (devlog).
- CI run `47602320732` (run 9645) completed with both Go 1.23 jobs marked failed, but the Jobs API returned `steps=null` and `logs_url=null` for both. This is not actionable test output and does not establish whether tests executed. No local Windows amd64 run was performed; this batch remains unverified.
- Next: verify NULL SAFEARRAY VARIANT behavior and zero-count creation behavior on a functioning Windows OLE Automation runner; audit Invoke input/output and ByRef paths to preserve NULL/unallocated state; then continue multidimensional bounds and ownership coverage.
- Architecture remains unchanged: GoVBA implements the VBA language/runtime; Office object-model integration is a future Host Adapter to the user's existing Go Office kernel.


### Additional Invoke NULL-array coverage

- Audited `automationValueFromNativeSafeArray`: a NULL SAFEARRAY pointer already decodes to the no-bounds Automation array representation. Added a Windows/amd64 regression test that validates the decoded AutomationValue and confirms conversion produces an unallocated VBA Array Variant.
- Commit: `377eac6f`.
- No workflow run was associated with this test commit at the time of this handoff. The latest observed run for the preceding docs commit `d25b506d` is run `47602351199`; the prior Go 1.23 runs still report failed jobs with no usable job steps/logs. The new test is unverified.


## 2026-12-06 continuation — ByRef nested Automation cleanup scope

- Fixed `NativeAutomationByRefArgument.readNative` to pass its owning Invoke-call `AutomationResourceScope` into SAFEARRAY and VARIANT decoding.
- This matters because SAFEARRAY element access creates temporary native VARIANT values. Their `VariantClear` obligations now belong to the call scope and are released in reverse order before the ByRef argument closes and destroys its SAFEARRAY storage.
- Nested SAFEARRAYs decoded from a ByRef VARIANT now use the same scope rather than creating detached local cleanup scopes.
- Added a Windows/amd64 regression test that synchronizes a ByRef SAFEARRAY and asserts the element's temporary VARIANT cleanup is registered in the same call scope.
- Commits: `9e798c7c` (scope propagation), `6ff6461b` (regression test).
- CI: no run was associated with test commit `6ff6461b`. The workflow run for implementation commit `9e798c7c` is `47602512212`; both Go 1.23 jobs are marked failed, but the Jobs API again returns `steps=null` and `logs_url=null`. No actionable test output is available. This batch remains unverified.
- Next: cover ByRef VARIANT containing nested SAFEARRAYs and interface references; verify failure/retry behavior when caller writeback fails after a decoded object graph has been published to the reference cell; add real Windows COM fixture coverage.
- Architecture remains unchanged: GoVBA owns the VBA runtime; Office object-model integration remains a future Host Adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — retry-safe ByRef decoded value ownership

- Extended NativeAutomationByRefArgument.Sync to retain decoded non-VT_DISPATCH values across caller writeback failures. This includes VT_VARIANT values and SAFEARRAY graphs containing independently AddRef'd IDispatch / IUnknown references. A retry reuses the decoded graph instead of decoding native storage again and acquiring duplicate references.
- Close now abandons a still-pending decoded graph safely: if it was published to the shared reference cell, the cell is reset to the appropriate neutral value first; then nested COM references are released. A failed release leaves the pending graph available for the resource scope's retry semantics.
- Added zeroAutomationByRefValue and the unallocated-array neutral state for abandoned SAFEARRAY ByRef values.
- Added Windows/amd64 regressions for a ByRef VARIANT containing VT_DISPATCH: failed writeback followed by successful retry must AddRef exactly once and preserve the object; abandoning a failed publication must clear the reference cell and release the decoded interface reference.
- Code commits: 8113c932 (pending decoded graph retention), a7b95965 (retry/abandonment tests), d9c6c185 (neutral array state), 1055f816 (synthetic fixture ownership isolation).
- No local Windows amd64 test or gofmt/build has been run. CI status must be checked for the latest commit; do not claim these tests passed until a Windows runner provides actionable step logs.
- Next: add equivalent nested COM-reference coverage for SAFEARRAY(VARIANT) ByRef outputs, including partial Release failure/retry; then audit aliasing when multiple ByRef parameters share the same AutomationReferenceCell and one writeback fails.
- Architecture remains unchanged: GoVBA owns the VBA language/runtime; Office integration remains a future Host Adapter to the user's existing Go Office kernel.


- CI follow-up for commit 1055f816: workflow run 47602815800 reports both Go 1.23 jobs as failed. The jobs endpoint has steps=null and logs_url=null; fetching either job log returns GitHub BlobNotFound (404). This is runner/log infrastructure evidence only and does not establish whether compilation or tests ran. This code batch remains unverified.


## 2026-12-06 continuation — nested COM references in ByRef SAFEARRAY(VARIANT)

- Added a Windows/amd64 regression test that decodes a native SAFEARRAY(VARIANT) whose element is VT_DISPATCH, injects a caller-storage writeback failure, then retries Sync.
- The test asserts that the decoded array graph remains pending after the first failure, contains the retained NativeAutomationDispatchReference, and the retry does not perform a second AddRef. After successful writeback, the published reference remains valid until the caller closes it.
- The test uses injectable SAFEARRAY bounds/element and VARIANT cleanup seams plus a synthetic interface pointer; it does not require invoking a real COM vtable.
- Commits: eb042c2f (initial regression), 201fcda2 (explicitly release the published test reference after the resource scope is closed).
- Existing alias handling was re-audited: repeated dispatch reference identities share one AutomationReferenceCell and one NativeAutomationByRefArgument; SyncByReferences deduplicates the shared native argument. Existing test covers the shared native cell and [out]/[in,out] input preservation. A dedicated writeback-count assertion remains a useful follow-up.
- CI and local Windows amd64 execution have not yet validated this test. Do not report it as passing without actionable runner logs.
- Next: exercise a multi-element SAFEARRAY containing both IDispatch and IUnknown references, then inject partial cleanup failures and verify the pending graph remains retryable without double Release.
- Architecture remains unchanged: GoVBA owns the VBA language/runtime; Office integration remains a future Host Adapter to the user's existing Go Office kernel.


- CI follow-up for the SAFEARRAY regression commit 201fcda2: workflow run 47603028718 marks both Go 1.23 jobs failed, but the jobs endpoint again returns steps=null and logs_url=null. This run provides no actionable compiler or test output; the SAFEARRAY regression remains unverified.


## 2026-12-06 continuation — mixed IDispatch/IUnknown array cleanup retry

- Added `TestNativeAutomationByRefCloseRetriesMixedArrayInterfaceCleanup` in `internal/runtime/automation_byref_windows_test.go`.
- The fixture models one SAFEARRAY(VARIANT) object graph containing two independently owned IDispatch references to the same COM identity plus one IUnknown reference. The test temporarily removes only the IUnknown Release vtable entry to force a deterministic partial-cleanup failure.
- First `Close` must reset the shared reference cell to an unallocated array, release both IDispatch ownership units exactly once, preserve the failed IUnknown wrapper and retain the pending graph. After restoring the Release entry, `scope.Close` must release only IUnknown, discard the pending graph, and free native ByRef storage.
- This is fault-injection coverage of wrapper ownership/retry semantics; it does not invoke real COM objects or prove Windows OLE Automation behavior.
- Commit: `5da6451ff4fdaf2b314a67e3fece32b8d4d39dc5` (test implementation and distinct ownership wrappers).
- Validation is pending. CI jobs in the recent repository history have been marked failed while returning `steps=null` and `logs_url=null`; no claim of test success is made.
- Next: validate native VARIANT/SAFEARRAY ownership transfer when SAFEARRAY(VARIANT) elements contain both VT_DISPATCH and VT_UNKNOWN, including SafeArrayPutElement's copy/AddRef semantics and failed temporary VariantClear cleanup.


## 2026-12-06 continuation — native VT_DISPATCH / VT_UNKNOWN VARIANT marshalling

- Implemented native VARIANTARG marshalling for `VT_DISPATCH` and `VT_UNKNOWN` in `populateNativeAutomationVariantArg`.
- Non-null values must be the matching native owned wrapper (`*NativeAutomationDispatchReference` or `*NativeAutomationUnknownReference`). Marshalling obtains a separate AddRef'd interface pointer for the temporary VARIANT; VariantClear remains responsible for releasing that temporary ownership. A nil `VT_DISPATCH` value is emitted as a NULL interface pointer (VBA `Nothing`). Other generic host objects are rejected rather than treated as native pointers.
- Added an injectable `safeArrayCreateCall` seam and `TestBuildNativeAutomationSafeArrayCopiesDispatchAndUnknownReferences`. The regression models SafeArrayPutElement's copy/AddRef and SafeArrayDestroy's release behavior, asserting the temporary VARIANT reference is cleared independently while the array's copy remains owned until destruction. This is a deterministic ownership-contract test, not a substitute for testing real oleaut32 behavior on Windows.
- Added `TestBuildNativeAutomationVariantArgRetainsDispatchAndUnknownReferences` and `TestBuildNativeAutomationVariantArgMarshalsNothingAsNullDispatch` for both VARTYPEs and null dispatch.
- Commits: `62af50c2` (native VARIANT marshalling), `18bb2299` (VARIANT ownership tests), `e9c1dc91` (SAFEARRAY create seam), `f231c5a5` (mixed-interface SAFEARRAY ownership test), `006b8f67` (marshaller documentation).
- Validation is pending; no local Windows execution has been performed. CI outcomes must be checked before claiming tests pass.
- Next: exercise the same mixed-interface values through actual Invoke result decoding and ByRef replacement, and validate SafeArrayPutElement / SafeArrayDestroy reference-count behavior on a real Windows OLE Automation runtime.


## 2026-12-06 continuation — SAFEARRAY input in ByRef VARIANT

- Fixed `NativeAutomationByRefArgument.writeNative` for `VT_VARIANT|VT_BYREF`: when the initial VARIANT payload is `VT_ARRAY|VT_VARIANT`, it now builds a native SAFEARRAY, transfers the array pointer into the native VARIANT cell, and leaves `VariantClear` on the cell responsible for destroying it. Previously this path delegated to the scalar-only VARIANTARG marshaller and rejected arrays, even though the portable Automation value model and decoder supported them.
- Added `TestNativeAutomationByRefVariantMarshalsInitialSafeArray`, covering a one-dimensional SAFEARRAY with a negative lower bound and mixed scalar/BSTR elements. The test inspects the native VARIANT tag and bounds, reads both elements through SAFEARRAY APIs, then closes the ByRef scope.
- Commit: `d7b4d4ea` (runtime fix), `7583302b` (regression test).
- Validation pending; Windows CI has historically returned failed jobs with no steps/log URLs, so the code has not yet been confirmed by an executable Windows test run.
- Next: add coverage for `VT_UNKNOWN`/`VT_DISPATCH` values nested in a ByRef VARIANT array, then verify replacement and cleanup behavior under native Windows OLE Automation.


## 2026-12-06 continuation — mixed COM references in ByRef VARIANT arrays

- Routed `NativeAutomationByRefArgument.clearVariantCell` through the shared `variantClearCall` seam (while retaining the oleaut32 procedure availability check). This makes ByRef VARIANT cleanup use the same injectable VariantClear boundary as temporary VARIANT cleanup and enables deterministic testing of array ownership at the VARIANT-cell boundary.
- Added `TestNativeAutomationByRefVariantMarshalsMixedCOMArray`: initializes a `VT_VARIANT|VT_BYREF` cell with a SAFEARRAY(VARIANT) containing one `VT_DISPATCH` and one `VT_UNKNOWN`, verifies both interface references receive independent temporary and SAFEARRAY-owned AddRefs, verifies temporary VariantClear releases only temporary ownership, and verifies closing the ByRef scope clears the VARIANT and destroys the array before the original wrappers are closed.
- Commits: `33a25e2d` (unify ByRef VariantClear seam), `bac434d1` (mixed COM array regression test).
- Validation pending; no successful Windows runner output is available yet. The new test models oleaut32 array-copy/destruction semantics through injected seams and does not replace a real Windows OLE Automation integration test.
- Next: cover ByRef VARIANT output replacement from an old mixed-COM SAFEARRAY to a new mixed-COM SAFEARRAY, including failure/retry paths where VariantClear fails after a replacement has been published.


## 2026-12-06 continuation — transactional ByRef VARIANT array replacement

- Changed `NativeAutomationByRefArgument.writeNative` for `VT_VARIANT` array values to build the replacement SAFEARRAY before clearing the existing VARIANT. A construction error now leaves the original cell untouched. If clearing the old value fails, the old cell remains available for retry and the newly built array remains registered with the call scope for later cleanup. Only after successful clear is the replacement array ownership transferred into the VARIANT cell.
- Added `TestNativeAutomationByRefVariantArrayReplacementIsTransactional`. It injects SAFEARRAY construction failure and VariantClear failure, verifies the original pointer/VARTYPE remain unchanged in both cases, and verifies scope cleanup reclaims the uninstalled replacement and retries cleanup of the original array.
- Commits: `5c847285` (transactional replacement implementation), `c8792725` (regression test).
- Validation: no local Windows execution is available in this workflow. CI status must be inspected; injected tests are not evidence of a real OLE Automation runtime run.
- Next: inspect `VT_VARIANT|VT_BYREF` output publication/Sync semantics for a successful replacement returned by a COM callee, including preserving the replacement if caller-cell writeback fails. Do not assume the callee and caller share the same SAFEARRAY destruction responsibility; the native VARIANT cell remains the authoritative owner until VariantClear succeeds.


## 2026-12-06 — GoSub procedure activation isolation

- [x] Add a source-to-interpreter regression proving that a child procedure's `Return` without its own `GoSub` raises runtime error 3 and cannot consume the caller's active GoSub return address.
- [x] Verify in the test assertions that caller `On Error Resume Next` continues inside the GoSub target, the caller's subsequent `Return` resumes after its GoSub, and `Err.Number` remains 3.
- [ ] Execute the focused regression and full Go 1.23 suite on an allocated runner; do not infer a pass from a workflow failure with missing steps/logs.
- [ ] Add the complementary nested caller/callee GoSub stack case and audit recovery inside nested control-flow blocks.

Devlog: `docs/DEVLOG_2026-12-06_GOSUB_PROCEDURE_SCOPE.md` (test commit `44fd170e`; devlog commit `8d12da58`).


## 2026-12-06 — Nested GoSub across procedure calls

- [x] Add the complementary normal-flow test: caller and callee each execute their own GoSub/Return pair; each Return must resume only its own activation.
- [x] Record the paired normal-flow and error-3 regressions in `docs/DEVLOG_2026-12-06_GOSUB_PROCEDURE_SCOPE.md`.
- [ ] Run both focused tests and the full Go 1.23 suite on an available runner. Current Actions failures expose no job steps/logs; treat execution as unverified.
- [ ] Continue with GoSub/Resume interaction and label-resolution edge cases after validating this batch.

Implementation/test commit: `6c1a09a8`; devlog commit: `4384ea71`.


## 2026-12-06 — GoSub and Resume Next interaction

- [x] Add regression coverage for a trappable error raised inside a GoSub target: Resume Next advances to the next statement, and Return still resumes after the original GoSub.
- [x] Assert that the error number remains observable after normal control flow reaches the completion label.
- [ ] Execute the GoSub scope and Resume Next focused tests, then the full Go 1.23 suite on an allocated runner. Latest workflow results remain infrastructure-unverified (job steps/logs absent).
- [ ] Next inspect Resume / Resume label interactions while a GoSub return address is pending, including handler re-entry and nested statement blocks.

Test commit: `cae2e509`; devlog commit: `5af721ce`.


## 2026-12-06 — Resume label with pending GoSub

- [x] Add a regression where an error handler uses `Resume Recovery` from an error inside a GoSub target; the recovery label's `Return` must consume the original GoSub continuation.
- [ ] Execute all GoSub/Resume regressions on a runner and inspect real job logs before marking compatibility verified.
- [ ] Follow with handler re-entry and nested-loop recovery while a GoSub continuation is pending.
- Test commit: `fc0df093`; devlog commit: `e34942b1`.


## Handler re-entry while a GoSub continuation is pending

- Added `TestHandlerReentryInsideGoSubPreservesReturnAddress` in commit `2b2187df`.
- The GoSub target raises two independent errors. Each error enters the same procedure-level handler, which uses `Resume Next`.
- The regression asserts both continuation segments execute, the handler is entered twice, and the eventual `Return` resumes after the original GoSub.
- This is test coverage only; no successful CI execution has yet verified it.


## GoSub recovery nested inside For

- Added `TestResumeNextInsideGoSubNestedInForPreservesBothContinuations` in commit `7dcb8b37`.
- The test places a GoSub/Return pair inside a two-iteration For body. Each GoSub target raises a trappable error; the procedure-level handler uses Resume Next.
- Assertions require the resumed GoSub target to finish, Return to continue the same loop iteration, and the For loop to advance normally. Handler and worker counts must both equal two.
- This is a high-value interaction regression. It has not been executed successfully in CI; inspect the runner logs before treating it as verified.


## GoSub recovery nested inside For Each

- Added `TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator` in commit `af7f03d0`.
- The test places a GoSub target in a For Each loop over a three-element Variant array. Each target raises a trappable error; the handler uses Resume Next.
- Assertions require all three enumerated items to be processed exactly once, each GoSub target to resume and return to the same iteration, and the final sum to equal 10.
- This covers the enumerator continuation in addition to the GoSub return address. It remains unverified until a successful CI run executes it.


## Do While body-local GoSub coverage and continuation review

- Added `TestGoSubInsideDoWhileUsesBodyLocalReturnAddress` in commit `a705f717`. It exercises three Do While iterations, with GoSub/Return labels scoped to the loop body, and checks that each Return resumes the correct iteration.
- Reviewed `EvaluationContext.Execute` and the loop executors in `internal/interpreter/context.go`. Each Execute invocation currently owns a local GoSub return-address stack, while Resume recovery can re-execute nested statement tails in a new Execute invocation. This makes the interaction between a pending GoSub Return and a fault-handler round trip a separate lifecycle problem; the existing tests should not be treated as proof that this case is correct.
- No runtime change was made in this pass: moving the stack to shared context state without preserving label-frame identity and return continuations could cause cross-procedure or cross-block Return leakage. The next implementation step is to model GoSub frames with an owning execution frame and a resumable return continuation, then test nested loop and handler re-entry cases.
- CI for the preceding For Each test commit reported failure, but the GitHub Jobs endpoint returned no steps or logs. The actual failing stage remains unknown; do not mark the regression matrix as passing.


## GoSub return-frame loss across nested Resume recovery (confirmed by control-flow inspection)

- A concrete gap is now identified in the current design: `Execute` owns `goSubReturnStack` as a local `[]int`. When a nested loop-body `Execute` returns `resumeContinuationError`, that local stack is not included in the error payload.
- The loop recovery closure later replays the saved statement tail through a fresh `Execute(continuation)`. A `Return` in that replay therefore has no matching GoSub return address, even though it belongs to a GoSub started by the suspended body frame.
- This is stronger than a general lifecycle concern: the For Each regression added in commit `af7f03d0` exercises precisely this sequence (fault in GoSub target, Resume Next, then worker tail and Return). It must be executed before being considered valid; the current Actions endpoint still provides no step logs.
- Do not paper over this by making the integer stack global. Its entries are PCs relative to a particular statement slice and label table, so sharing it across Execute calls would create invalid return targets and possible cross-block leakage.
- Required design: represent a GoSub return as an owning execution-frame continuation (the remaining statement stream plus label/loop context needed to resume), and carry that frame through `resumeContinuationError` and loop continuation replay. Add nested GoSub and repeated-handler tests before migrating the execution loop.
- No runtime implementation change in this pass; the next code change should address this return-frame model as a cohesive refactor, not an unsafe local patch.


## GoSub return-frame preservation implementation

- Runtime change committed as `c7b02ee4` in `internal/interpreter/context.go`.
- Replaced the local integer-only GoSub return stack entries with `goSubReturnFrame`, which retains the owning statement stream, a snapshot of its label namespace, and the return PC. A Return restores that exact stream and label map, so the PC is not interpreted against a replayed continuation slice.
- Extended `resumeContinuationError` and `resumeExecutionState` to carry suspended GoSub frames. Resume Next/Resume Label restore them, and loop continuation replay passes them into the next Execute invocation through a one-shot pending-frame handoff.
- The existing For Each + GoSub + Resume Next regression is the primary scenario for this change. This is an initial implementation and has not been locally compiled or tested in this environment.
- GitHub Actions run `47614302435` reports Failure for both Test (Go 1.23) and Windows native Automation (Go 1.23), but the Jobs API returned no steps or log URLs. The cause is unknown; do not claim the change passes CI.
- Follow-up review must verify pending-frame cleanup on all early exits, nested loop continuation composition, procedure activation isolation, and repeated Resume/handler re-entry. In particular, ensure the one-shot pending frame handoff cannot be consumed by an unrelated nested Execute.


## Nested GoSub frame regression coverage

- Added `TestResumeNextInsideNestedGoSubFramesInForEach` in `internal/interpreter/gosub_procedure_scope_test.go`.
- The scenario nests two GoSub calls inside a For Each body, raises a trappable error in the innermost target, resumes with Resume Next, and checks that both Return statements restore their respective continuation points without restarting enumeration.
- Commit: `e510d8ef`.
- GitHub Actions run `47614458707` reports Failure for both Go 1.23 jobs; the Jobs API again exposes neither step details nor logs. The test has not been independently executed here.
- The remaining implementation risk is the temporary context-level `pendingGoSubFrames` handoff used while replaying loop continuations. Review whether it can be consumed by an unexpected nested Execute before the intended continuation starts; a future refactor should make the handoff explicit in the continuation invocation rather than ambient context state.

---

## 2026-12-06 continuation — indexed Property Let/Set parenthesized ByRef error unwind

- Added `TestIndexedPropertyLetParenthesizedByRefIndexTemporaryIsolatedOnRecursiveError` and `TestIndexedPropertySetParenthesizedByRefIndexTemporaryIsolatedOnRecursiveError` in commit `b260c0c7`.
- Both tests pass a parenthesized index actual into a ByRef indexed setter parameter, forward it through three recursive helper activations, mutate it, then raise an explicit VBA error at the deepest activation. Caller `On Error Resume Next` must continue without changing the original caller index.
- Assertions cover caller index isolation, post-error continuation, Err.Number/Source/Description, and procedure/error-handler frame cleanup.
- Added `docs/DEVLOG_2026-12-06_INDEXED_SETTER_PARENTHESIZED_BYREF_ERROR.md` in commit `ce7a3131`.
- Validation pending: no local Go test execution. Do not claim these tests pass until a Go 1.23 runner executes the relevant steps and provides actionable output.
- Next: cover named-plus-positional index binding and compare parenthesized temporary behavior with an unparenthesized true ByRef alias for both Property Let and Property Set.

---

## 2026-12-06 continuation — mixed positional/named indexed setter binding

- Added `TestIndexedPropertyLetMixedPositionalNamedArgumentsPreserveByRefAlias` and `TestIndexedPropertySetMixedPositionalNamedArgumentsPreserveByRefAlias` in commit `62310e2a`.
- Both calls supply the first index positionally and the second index by name. The first index is ByRef and is mutated by the accessor; the caller's storage must receive the writeback.
- Property Let checks scalar storage; Property Set checks stored index and object identity.
- Added `docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md` in commit `d4df7ecc`.
- Validation pending: no local Go test execution. Do not claim success until a Go 1.23 job actually executes test steps and exposes output.
- Next: named-first reordering, omitted optional index placeholders, duplicate ByRef aliases across named/positional slots, then mixed-binding error unwind.

---

## 2026-12-06 continuation — duplicate ByRef aliases across mixed indexed setter slots

- Added `TestIndexedPropertyLetMixedArgumentsPreserveDuplicateByRefAlias` and `TestIndexedPropertySetMixedArgumentsPreserveDuplicateByRefAlias` in commit `eb275f5f` (follow-up normalization commit `193dde8f`).
- Each call supplies one ByRef index positionally and another ByRef index by name, both from the same caller variable. The setter mutates the first formal, then the second; the second must observe the first mutation because both formals alias the same storage.
- Property Let checks final caller value 16 and stored scalar result 23. Property Set checks final caller value 16, stored index 32, and object identity.
- Added the duplicate-alias scope note to `docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md` (commit `6c6ef628`) and README index (commit `7934eb75`).
- Validation pending; no local Go execution. Obtain actionable CI step output before treating the new regression tests as passing.
- Next: verify named-first slot order with aliases, omitted Optional index placeholders in mixed calls, and alias behavior when one argument is parenthesized (temporary) while the other is a true ByRef alias.

---

## 2026-12-06 continuation — parenthesized actual isolation beside true indexed ByRef alias

- Added `TestIndexedPropertyLetParenthesizedAndTrueByRefSlotsRemainDistinct` and `TestIndexedPropertySetParenthesizedAndTrueByRefSlotsRemainDistinct` in commit `f8e1503e`.
- The same caller variable is supplied twice: the first actual is parenthesized (temporary), while the second is a true ByRef actual. Both formals start with equal values but must not share storage.
- Assertions distinguish the two cells: the parenthesized formal mutates only its temporary; the true ByRef formal updates caller storage to 15. Property Let checks stored value 22; Property Set checks stored index 21 and object identity.
- Recorded in `docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md` (commit `39283069`).
- Validation pending; prior Actions jobs fail before reporting steps. Do not infer source-level failure or success from empty job metadata.
- Next: run a local Go 1.23 focused test if an execution environment is available; otherwise keep tests unverified and continue with the next edge-case matrix.

---

## 2026-12-06 continuation — named-first reordered indexed setter arguments

- Added `TestIndexedPropertyLetNamedFirstReorderedArgumentsPreserveByRefAlias` and `TestIndexedPropertySetNamedFirstReorderedArgumentsPreserveByRefAlias` in commit `c0ac53e6`.
- Both calls provide all index arguments by name, in reverse declaration order: `column:=...` precedes `row:=rowIndex`. This is valid named-first reordering, not positional-after-named syntax.
- Property Let checks ByRef writeback to 13 and stored scalar value 20. Property Set checks ByRef writeback/stored index 24 and object identity.
- Recorded in `docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md` (commit `1dcb2870`).
- No local Go test execution; validation remains pending until an actual Go 1.23 runner executes the tests.
- Next: inspect the property setter binding call path for differences from procedure argument planning, then add focused coverage for Optional index omission and error preflight without evaluating side-effecting actual arguments.

---

## 2026-12-06 continuation — omitted trailing Optional indexed setter slots

- Added `TestIndexedPropertyLetOmittedTrailingOptionalIndexKeepsValueSlot` and `TestIndexedPropertySetOmittedTrailingOptionalIndexKeepsObjectValueSlot` in commits `6ba6b1c6` and `2b960c72`.
- Coverage targets signatures with a required first index, an Optional second index with a declaration default, and the implicit final Let/Set value parameter. Calls omit the optional slot but supply the final value.
- Assertions verify default application, correct final value binding, and Property Set object identity.
- Devlog updated in commit `302a2a26`.
- No Go test runner output is available from this session; these additions remain unverified until CI produces actionable logs or tests run locally.
- Binding planner inspection confirms source calls use a shared structural slot planner, and explicit ByRef argument binding preserves a resolved storage cell; parenthesized ByRef expressions become isolated temporaries. No runtime implementation change was justified by this inspection.
- Next: add side-effect preflight tests for indexed Property Let/Set with unknown, duplicate, and invalid named index arguments; verify no index/value expressions execute before structural binding errors are reported.

---

## 2026-12-06 continuation — invalid named indexed setter arguments are preflighted

- Added `TestPropertyLetUnknownNamedIndexDoesNotEvaluateAnyIndexExpression` and `TestPropertySetUnknownNamedIndexDoesNotEvaluateIndexOrValueExpressions` in commit `84777606`.
- Both tests supply a side-effecting positional index expression followed by an unknown named index. Property Set also supplies a side-effecting object-valued final assignment expression.
- Expected behavior: the shared argument planner returns `ErrNamedArgumentNotFound` before any index or assignment-value expression runs; the sequence counter remains zero.
- Devlog updated in commit `1ef63401`.
- No local Go tests were run. CI must provide usable runner steps/logs before this batch can be called verified.
- Next: cover duplicate named arguments and positional-after-named syntax through Property Let/Set integration, then test that invalid ByRef argument types are rejected before setter body execution and without caller writeback.

---

## 2026-12-06 continuation — indexed setter argument ordering

- Added `TestIndexedPropertySetterInvalidArgumentOrderingDoesNotEvaluateExpressions` in commit `f1621722`.
- Covers duplicate named index slots and positional-after-named syntax for both Property Let and Property Set.
- Side-effect counter includes each index function and the Property Set final object expression; every invalid call must fail with `ErrWrongNumberOfArguments` while the counter stays zero.
- Devlog updated in this batch.
- Test status is pending CI; do not report it as passing until runner output is available.
- Next: investigate ByRef conversion/writeback semantics when an indexed setter fails during argument binding or execution, and verify cleanup/error-state restoration.

---

## 2026-12-06 continuation — Property Let ByRef runtime-error semantics

- Added `TestPropertyLetByRefChangesRemainVisibleWhenSetterReturnsError` in commit `73494061`.
- The indexed Property Let mutates its ByRef index and value, then errors. The test expects both completed caller-side mutations to remain visible and checks procedure-frame restoration.
- This pairs with the existing Property Set runtime-error semantics test. It preserves the distinction between argument-binding failure (callee must not run) and a later runtime error (already-performed ByRef writes are not rolled back).
- Devlog updated in this batch; CI status pending.
- Next: inspect the actual cleanup/unwind paths for indexed Let/Set errors and add tests for caller On Error Resume Next / Err metadata restoration rather than assuming frame cleanup from value assertions alone.

---

## 2026-12-06 continuation — indexed setter error-handler propagation

- Added `internal/interpreter/property_setter_error_handler_test.go` in commit `6f9863ff`.
- Property Let and Property Set each mutate ByRef caller storage, raise a distinct `Err.Raise`, and are invoked under caller `On Error Resume Next`.
- Assertions cover continuation after the failed assignment, preserved ByRef writes, `Err.Number/Description/Source`, and procedure-frame restoration.
- Devlog updated; CI status pending.
- Next: inspect nested setter-to-procedure error propagation and verify `On Error GoTo` handler transfer (not only Resume Next), including whether the handler resumes at the correct statement boundary.

- CI for commit `6f9863ff`: workflow `47627823487` (run 10274), both Go 1.23 jobs failed; job summaries had no steps/log URL, and direct log retrieval returned GitHub BlobNotFound (404). Treat tests as unverified pending a usable runner log.


## 2026-12-06 continuation — indexed Property Let caller named handler

- Added `TestIndexedPropertyLetByRefErrorUsesCallerNamedHandler` in commit `6d4eb5f`.
- The indexed Property Let accessor updates both ByRef index and value arguments, then raises error 731. The caller catches it with `On Error GoTo Failed`, captures `Err.Number`, executes `Resume Next`, and continues after the failed setter statement.
- Assertions cover preserved ByRef writes, caller continuation, Err metadata, and procedure-frame cleanup.
- Validation is pending: no local Go test execution was performed; do not describe this regression as passing until a runner exposes actual test steps and results.


## 2026-12-06 continuation — indexed Property Get/Set caller named handlers

- Added `TestIndexedPropertyGetByRefErrorUsesCallerNamedHandler` and `TestIndexedPropertySetByRefErrorUsesCallerNamedHandler` in commit `998c7ca`.
- Property Get mutates its ByRef index and raises error 741; the caller's named handler captures Err.Number, executes `Resume Next`, and verifies the failed assignment target remains unchanged while execution continues.
- Property Set mutates its ByRef index and replaces its ByRef object argument with Nothing before raising error 742; the caller's named handler captures the error and resumes after the failed assignment. Completed ByRef changes remain visible.
- Both regressions assert Err metadata and procedure-frame cleanup.
- Validation pending: no local Go test execution was performed. Do not claim passing tests until GitHub Actions exposes actual runner steps and results.


## 2026-12-06 continuation — indexed Property Let named Resume retry

- Added `TestIndexedPropertyLetNamedResumeRetriesFailedSetterStatement` in commits `957e511` and `46edaf3` (the latter corrects the fault trigger so the first setter activation fails and the retry succeeds).
- The first setter activation increments the ByRef index and assigned value, then raises error 751. The caller's named handler records Err.Number and executes bare `Resume`, retrying the exact indexed assignment. The second activation sees the already-mutated ByRef values and completes.
- Assertions cover two index increments, two value increments, captured Err metadata, committed stored value, caller continuation, and handler/procedure-frame cleanup.
- Validation pending: test has not been executed in this workflow. Require actual Go test/CI runner steps before claiming success.


## 2026-12-06 continuation — indexed Property Set named Resume retry

- Added `TestIndexedPropertySetNamedResumeRetriesFailedSetterStatement` in commit `693f949d`.
- The indexed Property Set increments a class-local attempt counter and both ByRef arguments, replaces the caller's object variable with `Nothing`, then raises error 752 on the first activation. The caller captures Err.Number and executes bare `Resume`; the retried assignment invokes the setter again and completes.
- Assertions cover two setter activations, two index increments, persistent ByRef object replacement, caller continuation, Err metadata, and procedure/handler cleanup.
- This complements the indexed Property Let retry regression and checks the object-valued setter path independently.
- Validation pending: this regression has not been executed in this workflow. Do not claim a pass without actual runner/test-step output.


## 2026-12-06 continuation — nested Property Get failure blocks outer setter dispatch

- Added `TestNestedPropertyGetFailurePreventsOuterIndexedSetterDispatch` in commit `93c73124`.
- The caller uses a failing indexed Property Get as the index expression for both an outer indexed Property Let and an outer indexed Property Set. The getter mutates its ByRef index and raises error 753. Caller `On Error Resume Next` advances past each failed assignment.
- Assertions require both getter-side ByRef mutations to remain visible, both outer setters to remain unentered (zero call counts), caller continuation after both failures, preserved Err metadata, and restored procedure frames.
- This checks evaluation ordering across nested property access: the target setter must not dispatch when evaluation of its index expression fails.
- Validation pending: no local test execution or Actions runner result has been obtained; do not claim the regression passes.


## 2026-12-06 continuation — three-frame nested Property accessor handler isolation

- Added `TestNestedPropertyAccessorHandlersRemainIsolatedAcrossThreeFrames` in commit `04f116ed`, with follow-up control-flow corrections in `f404c438`, `13994bd1`, and `6f6017ed`.
- The inner Property Get raises error 754 and handles it in its own `On Error GoTo` handler, then resumes to return a value. The outer Property Let continues, raises error 755, handles it in its own handler, resumes, and then raises error 756. The caller's independent handler catches 756.
- Assertions verify all three handlers capture only their own error numbers, the getter result is consumed, both accessor continuations execute, the caller continues after handling the third error, final Err metadata is 756, and procedure/handler state is restored.
- This is a regression for nested property-accessor error-handler isolation; it does not yet establish all VBA Err object lifetime semantics (for example, whether Err is per-project, per-thread, or per activation).
- Validation pending: no Go test execution or actionable CI log was obtained in this workflow. Do not claim the test passes.


## 2026-12-06 continuation — Err.Clear across nested Property accessor handlers

- Extended `TestNestedPropertyAccessorHandlersRemainIsolatedAcrossThreeFrames` in commits `37703029` and `cad12aac`.
- The inner Property Get captures error 754, executes `Err.Clear`, and resumes. The outer Property Let then observes `Err.Number = 0`, continues, and independently handles its own error 755. Its handler also executes `Err.Clear` and resumes; a subsequent error 756 must still reach the caller's preconfigured handler.
- Assertions retain the three distinct handler captures (754/755/756), explicitly check that the inner clear reset the public Err.Number before the outer error, and preserve the existing final Err metadata/frame cleanup checks.
- This is focused coverage that clearing shared Err metadata does not disable independently configured handlers in enclosing activations. It does not establish every VBA Err/Error() lifetime detail.
- Validation pending: no local Go test execution or actionable CI runner output is available; do not claim a pass.


## 2026-12-06 continuation — nested Property Get re-evaluation on bare Resume

- Added `TestNestedPropertyGetReevaluatesWhenOuterPropertyLetIsResumed` in commit `ce36f661`.
- The failed outer indexed Property Let statement uses an inner indexed Property Get to calculate its index. The inner getter increments a ByRef index and its own call counter. The outer setter fails on its first activation; the caller's bare `Resume` retries the complete assignment statement.
- Assertions expect the getter and setter each to run twice, the ByRef index mutation to accumulate across both evaluations, the second computed index to be stored by the successful setter, and the assigned value/caller continuation/Err metadata/frame cleanup to remain correct.
- This records the intended statement-level retry behavior as a regression target. The test has not been executed here, so the exact runtime behavior remains unverified; if the test fails, inspect resume-state capture and expression evaluation replay before changing semantics.
- Validation pending: no local Go test runner output. Check CI for actual test steps before claiming success.


## 2026-12-06 continuation — object-valued Property Get recreation on Property Set Resume

- Added `TestPropertySetResumeRecreatesObjectReturnedByNestedPropertyGet` in commit `d4e8b18d`.
- The caller assigns `Set sink.Child = factory.Value`. The object-valued Property Get creates a new child object on every activation and stamps it with its getter attempt number. The outer Property Set fails on its first activation; the caller captures error 758 and executes bare `Resume`.
- Assertions expect both the getter and setter to execute twice, and the object ultimately stored by the successful setter to expose `Value = 2`. This distinguishes the second getter result from the first temporary object (`Value = 1`) and guards against reusing a stale object result across statement retry.
- The regression is committed but not executed in this workflow. It specifies expected statement re-evaluation and object identity behavior; it does not establish COM reference-counting or deterministic temporary-object destruction.
- Validation pending: no local Go test execution or actionable Actions runner output is available.


## 2026-12-06 CI availability note — nested Property Get Resume regressions

- The push workflow for commit `109936d90331f10609d249ec46d20676c084a746` was created (`Go`, run `47629591621`) but both Linux and Windows jobs ended as `failure` before runner allocation: `runner_id = 0`, empty `steps`, and no downloadable job logs.
- Retried the failed jobs (run attempt 2); both again completed as `failure` with no runner allocation and no steps. This is an infrastructure/runner availability failure, not evidence that Go tests failed or passed.
- Consequently, the two Resume re-evaluation regressions from commits `ce36f661` and `d4e8b18d` remain unverified. Do not report `gofmt`, `go test ./...`, or `go vet ./...` as executed.


## 2026-12-06 continuation — retain and inspect the first failed object result

- Strengthened `TestPropertySetResumeRecreatesObjectReturnedByNestedPropertyGet` in commit `584c4c62`.
- The factory now deliberately retains the object produced by the first getter activation in `firstCreated`. After the failed setter and bare Resume retry, the test inspects both references: `factory.FirstCreated.Value` must remain 1, while `sink.Child.Value` must be 2.
- This makes the two object instances independently observable and checks that the successful setter stores the second getter result without overwriting or confusing the first retained object. It still does not assert deterministic destruction of unreferenced temporaries or COM AddRef/Release behavior.
- CI runner allocation has previously failed before job steps; check the latest workflow run before treating any validation as complete.


## 2026-12-06 CI follow-up — runner allocation still unavailable

- Workflow run `47629952680` for the latest documentation commit completed with both Linux and Windows jobs marked failed before runner allocation (`runner_id = 0`, no steps).
- Earlier runs for the object-identity regression commits show the same pre-runner failure. No compiler, formatter, test, or vet output is available; these failures must not be interpreted as code/test failures or successes.

## 2026-12-06 continuation — class-instance COM reference cleanup

- Fixed an ownership gap in explicit GoVBA class-instance disposal: `finishDispose` now closes the instance field Environment and every retained Static-local Environment, rather than dropping those environments and their owned COM wrappers.
- Cleanup is retryable. If a COM `Release` fails, the failed Environment remains attached to the instance and `disposed` remains false; a later `ReleaseObject` retries cleanup. Successfully closed Static environments are removed immediately and are not closed twice.
- `Class_Terminate` remains at-most-once: termination runs before cleanup, and a cleanup retry does not re-enter the terminator. Termination and cleanup errors are joined so neither failure is hidden.
- Added `TestClassInstanceDisposeReleasesFieldAndStaticCOMReferences` and `TestClassInstanceDisposeRetriesFailedCOMReleaseWithoutRepeatingTermination`.
- Commits: `a841a8fc` (runtime fix), `bd15d719` (regression tests).
- Validation is pending. Do not claim `go test ./...` or Windows COM tests passed until CI exposes actual runner steps and logs.
- Next: wire the same ownership discipline into procedure activation teardown and function/property return-value handoff; then audit EvaluationContext/module reset and disposal. Preserve borrowed ByRef aliases and never close a returned COM object before ownership has transferred to the caller.

## 2026-12-06 continuation — procedure activation ownership

- `invokeProcedureDeclaration` now closes its activation Environment on every return path, including argument-binding failures and VBA runtime errors. Cleanup errors are joined with the procedure result error instead of being discarded.
- The Environment owner check means ByRef aliases remain borrowed: the activation does not release caller-owned cells.
- Function and Property Get results now pass through `runtime.CloneOwnedObjectReferences` before activation cleanup. This creates a distinct owner for returned COM references, including references nested in Variant/array values. Interface projection is applied before the ownership clone.
- Added regression coverage for object-returning Function ownership transfer and ByRef object borrowing.
- Commits: `928c263e` (activation cleanup + return handoff), `ccdcae94` (tests), `b05076c2` (correct ownership accounting assertions).
- GitHub Actions run `47635956215` completed as failure, but the connector returned no job steps/logs (log endpoint reported BlobNotFound). Therefore no test result is claimed. Re-run `gofmt` and `go test ./...` locally or in a functioning CI runner.
- Follow-up: inspect all call paths that consume returned Variants and ensure the receiving storage adopts/clones ownership exactly once; audit `EvaluationContext` shutdown/reset and module variable environments. In particular, callers of `Evaluate` that retain COM-containing results need an explicit release/ownership contract.

## 2026-12-06 continuation — module Static reset cleanup

- Fixed `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals`: they now close each persistent Static Environment before removing it, releasing owned COM references instead of dropping the map.
- Cleanup continues across other Static environments after an individual Release failure. Successfully closed environments are removed; failed environments remain reachable for a later retry.
- Added `TestResetModuleStaticLocalsReleasesCOMReferences`, `TestResetModuleStaticLocalsRetainsFailedEnvironmentForRetry`, and `TestResetAllModuleStaticLocalsContinuesAfterReleaseFailure`.
- Commits: `eb1939e3` (implementation), `1893d5ab` / `56a23c8b` (tests).
- CI run `47636206184` failed for both Linux and Windows jobs, but the connector did not expose job steps or logs. The latest run for `56a23c8b` was queued at handoff time; verify its final result before claiming validation.
- Next: define and implement `EvaluationContext.Close` as an idempotent, retryable project teardown. It must close module variable environments, module Static environments, context/root variables without double-closing shared parent/child environments, and open file resources; then audit project-reference ownership so closing one context does not close borrowed references owned by another.

## 2026-12-06 continuation — EvaluationContext teardown

- Added `EvaluationContext.Close()` with retryable, idempotent teardown. It refuses to close while the context or its shared project execution coordinator has active procedure/statement execution.
- Teardown closes open VBA file streams, module Static environments, module variable environments, context-level procedure Static environments, the project/root environment, and the current variable environment. Distinct Environment pointers are closed once; a failed shared Environment remains reachable for retry.
- Cleanup proceeds across independent resources after an error. The context stays sealed (`closing`) after partial failure; `Close` may be called again to retry, while key evaluation/registration/project-procedure entry points reject new work with `ErrEvaluationContextClosed`.
- Added regression coverage for successful teardown, repeat Close, failed COM Release retry, a shared current/module Environment, and rejection during active execution.
- Important ownership boundary: `Close` only tears down resources owned directly by this context. Referenced `EvaluationContext` instances remain independently owned and are not closed transitively. GoVBA class instances retained by host code still use explicit `ReleaseObject`; automatic enumeration/disposal of every class instance has not yet been added, so this is not yet a complete object-graph shutdown.
- Commits: `6ecb4dc9`, `008d36e8`, `65b5b192`, `064e3898`, `35f30bb0`, `42507b89`, `905115e8`, `c701a146`, `f842d54a`, `f4a52041`, `e8df46f4`.
- CI run `47636770951` reports both Linux and Windows jobs failed, but job step summaries and logs are unavailable (`steps: null`, no `logs_url`). Do not infer a source-level failure or claim tests pass until a usable local/CI test result is available.
- Next: finish formatting/static inspection and test the new lifecycle code in an environment with Go 1.23. Then design context-owned class-instance tracking and safe `Class_Terminate` execution during teardown without reopening public APIs; keep cross-project contexts independently disposable.

- Follow-up hardening: direct `Resolve`, `DeclareVariable`, `DeclareConstant`, `ExecuteModule`, class registration, variable-reference acquisition, and cross-project public procedure invocation now reject a context once teardown starts. A failed shared current/module Environment is retained rather than accidentally detached when the same pointer is encountered twice.
- Additional commits: `c701a146`, `f4a52041`, `e8df46f4`, `f6cd9b11`, `96561753`, `9c624ce8`, `f4e2c8ec`, `093af3b7`, `a603f747`.

- Detailed design/implementation record: `docs/DEVLOG_2026-12-06_EVALUATION_CONTEXT_TEARDOWN.md` (commit `e720d401`).

## 2026-12-06 continuation — context-owned class instance teardown

- `EvaluationContext` now tracks class instances created through `newClassInstanceDefinition`. Failed construction uses the same registration/unregistration path, so a failed COM cleanup remains reachable for context shutdown retry.
- `EvaluationContext.Close` disposes tracked instances in reverse construction order before closing file handles, module Static storage, module variables, and project variables. This keeps dependencies available while `Class_Terminate` executes.
- Added a narrow teardown execution depth: while an owned instance's `Class_Terminate` is running during context shutdown, internal interpreter entry points can execute despite the context being sealed. Outside that callback window, new work remains rejected.
- Added `terminationDone` to class instances. `Class_Terminate` is marked consumed before invocation, so an error or later COM Release failure cannot cause the callback to execute again on retry. Failed environments remain attached and the instance remains in the context registry until cleanup succeeds.
- Added integration tests proving `Class_Terminate` executes once during `Close`, is allowed to run while teardown is sealed, and is not repeated after an injected COM Release failure.
- Commits: `dd0356c0`, `d1a98ab5`, `2cb3c935`, `80efcdba`, `59d9fb7f`, `a35f3bf4`.
- Validation is still pending. GitHub Actions history has repeatedly reported failed Linux/Windows jobs without exposing step logs. Do not claim the new tests pass until Go 1.23 test output is available.
- Remaining lifecycle work: decide how to dispose class instances held only by externally owned host Variants and how to report/retain `Class_Terminate` errors when resource cleanup itself succeeds. Current context ownership intentionally covers only instances created by this context.

- Teardown hardening: new class construction is explicitly rejected once context shutdown starts, even inside the temporary `Class_Terminate` execution window. The window exists to run termination code against existing objects, not to expand the set of owned instances during shutdown. Added a regression assertion for this case.
- Additional commits: `d0e9b830`, `7322e657`, `d4ca6381`, `f6798930`, `e31e4cb8`.

## 2026-12-06 follow-up — class instance release ownership

- `ReleaseObject` now rejects a GoVBA class instance owned by a different `EvaluationContext`. This prevents a caller context from disposing an object belonging to an independently managed referenced project.
- Explicit release still unregisters the instance from its owner context once all instance environments are successfully released. If cleanup fails, the owner registry retains it for `Close` retry.
- Added `TestExplicitReleaseUnregistersClassInstanceFromOwnerContext` and `TestContextCloseDoesNotDisposeAnotherContextsClassInstances`. The latter also asserts that foreign-context `ReleaseObject` is rejected.
- Commits: `b6b4638f`, `2e9cd711`, `b4e32f67`.
- CI remains unverified: the latest run for this commit is queued; prior jobs fail without accessible step logs.

- Teardown iteration is now based on a snapshot of the class-instance registry. `Class_Terminate` can release a peer instance and mutate the live registry; iterating the snapshot prevents skipped instances or index invalidation. Added `TestContextCloseUsesStableSnapshotWhenTerminationReleasesPeer`.
- Commits: `5cd04cb1`, `a41ddd3b`.

## 2026-12-06 continuation — VBA class object reference leases

- Runtime `Variant` now has a hidden per-value `ObjectReferenceLease`. `CloneOwnedObjectReferences` asks `ObjectReferenceOwner` for a distinct lease; ordinary `Variant.Clone` intentionally strips ownership and remains a borrowed copy. `CloseOwnedObjectReferences` releases the exact lease.
- `classInstance` implements `RetainObjectReference` with a per-instance reference count. Each owned variable/array/UDT copy gets an independent lease. Releasing a non-final lease preserves the object; releasing the final lease invokes `Class_Terminate` and disposes the instance.
- A lease commits its decrement once. If final disposal fails, retrying the same lease retries disposal without decrementing again. Reentrant disposal is guarded so self-references released while closing instance fields cannot recursively enter `dispose`.
- Recursive owned-reference cleanup now walks array and UDT storage directly. Public `Elements`/`Fields` return borrowed clones and would otherwise discard the hidden lease metadata.
- Added tests: `TestClassInstanceObjectReferencesDisposeAfterLastOwnedLease`, `TestClassInstanceReferenceLeaseRetriesFailedFinalDisposal`, and `TestNestedArrayObjectLeaseReleasesClassInstanceReference`.
- Commits: `601623cf`, `9b682011`, `56fcbfa5`, `5ede4dfc`, `f405239c`, `2e81d06f`, `00b1278a`.
- Validation remains pending. GitHub Actions jobs still report failure without accessible step logs; do not claim test success.

- Reentrancy hardening: lease locks are released before running `Class_Terminate` or closing instance fields. This avoids deadlock when a field holds a reference to the instance itself. Added `TestContextCloseReleasesSelfReferenceWithoutReentrantDeadlock`. Commits: `4ab7d687`, `2c1e84fe`.

- Array-default ownership hardening: the independently retained default Variant is now stored without a borrowed `Clone`, and cleanup traverses it directly. Regression test now covers both an allocated array element and an unallocated array's object-valued default. `Class_Terminate` may also create temporary object leases inside its scoped teardown execution window; ordinary final-reference termination still cannot resurrect the object. Commits: `63cbb061`, `0b2c78e1`, `94837bd2`.

## Array element ownership follow-up

- `Variant.SetArrayAt` now obtains an owned reference for the incoming element before committing the replacement, then releases the replaced element only when it carried an ownership marker. This preserves self-assignment safety and avoids closing borrowed accessor values.
- Added `objectOwned` metadata for cloned COM wrappers alongside the existing object lease. `Variant.Clone` clears both ownership markers; `CloneOwnedObjectReferences` restores them when it actually creates an independent wrapper/lease.
- Added `TestArrayElementReplacementTransfersClassObjectLeases`, covering replacement with another GoVBA class object while the array's declared default retains the old object.
- Commits: `53ab41c9`, `1354fb8d`. Validation pending; Actions status must be checked before claiming success.

## 2026-12-06 continuation — ReDim object ownership

- `Variant.ReDim` now creates an owned destination: its declared element default and every initialized slot receive independent object-reference leases. This applies to both ordinary ReDim and Preserve.
- Preserve copies directly from source storage, applies declared-element coercion, retains each copied object before replacing the destination default slot, and releases the displaced destination slot. Any failure closes the partially built result and joins cleanup errors.
- `executeReDim` now releases both the temporary ReDim result and staging-cell ownership after making a borrowed pending snapshot. The existing cell remains the owner until transaction commit, so object references remain alive while the multi-target ReDim transaction is staged.
- Added `TestReDimPreserveRetainsClassObjectReferencesIndependently`, covering Preserve growth, shrink, source release, and final destination release.
- Commits: `290d47bb`, `2a7f382b`, `2a239b6c`, `130d0dd1`.
- GitHub Actions runs for this branch continue to report failure, but the GitHub job API provides no steps/log URLs and the log endpoint returns 404. Local tests have not been run in this environment; do not claim validation passed.

- Additional ownership correction: `CloseOwnedObjectReferences` no longer calls `Close` on an arbitrary borrowed host object. Only a Variant carrying an explicit object lease or `objectOwned` marker may release a wrapper. Added `TestCloseOwnedObjectReferencesDoesNotCloseBorrowedHostObject`. Commits: `06c664da`, `cfdef22b`.

## 2026-12-06 continuation — temporary ByRef property argument ownership

- Host-bound ByRef class-member arguments now mark detached temporary variable cells explicitly. Caller-backed ByRef cells are not marked and remain borrowed aliases.
- `classInstance.invokeBound` cleans temporary argument cells after the procedure activation has completed, including when the procedure returns an error or panics during unwinding. If a setter assigns an object into a temporary ByRef cell, its owned lease is released at call exit.
- Failed cleanup is retained in `classInstance.pendingArgumentCells`; `finishDispose` retries those cells and does not mark the instance disposed while any remain.
- Added `TestTemporaryByRefPropertyArgumentReleasesAssignedObject`.
- Commits: `49f359da`, `a3138c6f`, `7edebc84`.
- CI/local validation must be checked separately; no test-pass claim without execution evidence.

- Added retry regression `TestTemporaryByRefArgumentCleanupRetriesFailedFinalRelease`: a failing one-shot Class_Terminate leaves the temporary cell reachable on the owning instance; the next cleanup retry completes the lease without rerunning Class_Terminate. Commit: `962af0cb`.


## 2026-12-06 continuation — Property Get Variant array ownership

- Added `TestPropertyGetVariantArrayReturnTransfersNestedOwnedReferences` in commit `70a977cc`.
- The regression stores a Variant array containing an owned object reference in a class field through Property Let, returns it through Property Get, releases the caller's first result, verifies a subsequent getter still works, then closes the context and checks balanced AddRef/Release counts.
- Added `docs/DEVLOG_2026-12-06_PROPERTY_GET_VARIANT_ARRAY_NESTED_OWNERSHIP.md`.
- Actions run `47661835658` completed before runner allocation: both Linux and Windows jobs report `runner_id=0` and `steps=[]`. No test execution is evidenced; do not claim a pass.
- Next: cover nested UDT object fields in Property Get results, getter-error cleanup after local object acquisition, chained getter temporaries, and ByRef ownership transfer at direct-call boundaries.


## 2026-12-06 continuation — Property Get error-path ownership

- Added `TestPropertyGetErrorReleasesLocallyAcquiredObjectReference` in commit `3240476e` (small cleanup follow-up: `a27a769f`).
- The getter acquires the backing object into a local Object variable, raises a VBA runtime error before returning, and the caller resumes with `On Error Resume Next`. The test asserts error metadata, restored procedure state, local-reference release before caller continuation, preservation of source/field owners, and balanced references after context close.
- Audited existing coverage: UDT nested object and Variant-array nested object successful Property Get return tests already exist. Removed the newly added duplicate array test and its superseded development log.
- Added `docs/DEVLOG_2026-12-06_PROPERTY_GET_ERROR_OWNERSHIP.md`.
- Actions run `47662119441` ended before runner allocation; both jobs have `runner_id=0`, `steps=[]`. No Go tests ran. Do not report a pass or a test failure.
- Next: cover chained getters where an inner getter returns an owned temporary and the outer getter fails; then direct ByRef/indexed-assignment consumption of getter results. Re-run focused/full/race/vet when CI runner allocation works.


## 2026-12-06 continuation — chained Property Get error-path ownership

- Added `TestOuterPropertyGetErrorReleasesInnerGetterTemporary` in commit `72981ab0`.
- The inner class Property Get returns a host object; the outer class Property Get stores that result in a local Object variable and then raises a VBA runtime error. The caller resumes with `On Error Resume Next`.
- Assertions cover caller continuation, Err metadata, restored procedure frame, release of the inner getter's temporary lease during outer-frame unwind, preservation of the source/inner-field owners, and balanced final AddRef/Release.
- Added `docs/DEVLOG_2026-12-06_CHAINED_PROPERTY_GET_ERROR_OWNERSHIP.md`.
- Actions run `47662356438` ended before runner allocation: both jobs report `runner_id=0` and `steps=[]`; no Go tests ran.
- Next: test successful getter temporaries passed directly to ByRef procedure parameters, then indexed assignment consumption on success and error paths. Validate with focused/full/race/vet when CI runner allocation works.


## 2026-12-06 continuation — Property Get ByVal-to-ByRef error ownership

- Added `TestPropertyGetObjectByValNestedByRefErrorReleasesTemporaries` in commit `dad78138`.
- A Property Get result is passed directly to a ByVal procedure, forwarded to a nested ByRef procedure, cleared there, and followed by a VBA runtime error.
- Assertions cover caller Resume Next, Err metadata, restored procedure frames, cleanup of the Property Get result and both argument slots, preservation of source/property-field ownership, and balanced final AddRef/Release.
- Added `docs/DEVLOG_2026-12-06_PROPERTY_GET_BYVAL_BYREF_ERROR.md`.
- Actions run `47662526073` ended before runner allocation; Linux and Windows jobs both report `runner_id=0` and `steps=[]`. No Go tests ran.
- Next: cover indexed assignment consuming an object-valued Property Get result, including setter failure/unwind. Run focused/full/race/vet when CI runner allocation works.


## 2026-12-06 continuation — indexed Property Set getter-result ownership

- Added `TestIndexedPropertySetFailureReleasesPropertyGetObjectTemporary` in commit `f9877c82`.
- The test passes `factory.Value` as the object value to an indexed Property Set. The setter raises before retaining it.
- Assertions cover caller Resume Next, Err metadata, restored procedure frame, release of the Getter result and setter ByVal parameter, preservation of source/property-field owners, and balanced AddRef/Release after context teardown.
- Added `docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_SET_GETTER_OWNERSHIP.md`.
- Actions run `47662684034` ended before runner allocation; Linux and Windows jobs report `runner_id=0` and `steps=[]`. No Go tests ran.
- Next: cover successful indexed Property Set retention of a getter result, then Property Let/Set dispatch distinctions and failed binding cleanup. Run focused/full/race/vet when runner allocation works.


## 2026-12-06 continuation — successful indexed Property Set ownership

- Added `TestIndexedPropertySetRetainsPropertyGetObjectAfterTemporaryRelease` in commit `ce582757`.
- An object-valued Property Get is passed directly to an indexed Property Set, which stores it. The test verifies that getter and ByVal argument temporaries are released while source, factory field, and sink field retain three independent references.
- It reads the object back through indexed Property Get, releases that readback temporary, verifies durable owners remain, and checks final AddRef/Release balance after context teardown.
- Added `docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_SET_SUCCESS_OWNERSHIP.md`.
- Actions run `47662837838` completed before runner allocation; Linux and Windows both report `runner_id=0` and `steps=[]`. No Go tests ran.
- Next: test replacement of an existing indexed object value and verify displaced reference release; then cover Property Set/Let dispatch distinction and failed argument-binding atomicity.

## 2026-12-06 continuation — indexed object replacement

- Added `TestIndexedPropertySetReplacementReleasesDisplacedObject` in commit `f5d4ec53`.
- The test replaces the sink's existing object with a second object obtained from a Property Get. It verifies the displaced object's reference is released so only its source variable remains, and the replacement has source + factory + sink ownership.
- Both objects are checked for balanced AddRef/Release after context teardown.
- Actions run `47663006876` failed before runner allocation on Linux and Windows (`runner_id=0`, `steps=[]`); no Go tests ran.
- Next: strengthen dispatch coverage for Property Set versus Property Let with object and scalar values, and add an ownership case for setter argument-binding failure.

## 2026-12-06 continuation — indexed Let/Set dispatch

- Added `TestIndexedPropertyAssignmentDispatchesLetAndSetByValueForm` in commit `3404bae0`.
- A class exposes same-name indexed Property Let and Property Set accessors. Scalar assignment and object Set assignment are each checked against independent call counters, proving the assignment form selects the intended accessor.
- Actions run `47663114393` failed before runner allocation on both Linux and Windows (`runner_id=0`, `steps=[]`); no Go tests ran.
- Next: test that invalid indexed Property Set value binding leaves index ByRef aliases and object ownership untouched, then cover retry/error-unwind with replacement.

## 2026-12-06 continuation — Property Set binding failure cleanup

- Added `TestPropertySetByRefObjectBindingFailurePreservesIndexAndReleasesObject` in commit `3ead324f`.
- An indexed setter has a ByRef index and an incompatible ByRef object value. The test verifies binding fails before setter execution, the caller index is unchanged, the evaluated object temporary is released, and references balance after context close.
- Actions run `47663255125` failed before runner allocation on both platforms (`runner_id=0`, `steps=[]`); no Go tests ran.
- Next: exercise the same failure through `On Error Resume Next`, then retry with a valid object and assert no stale argument slots or reference leaks.

## 2026-12-06 continuation — Resume Next after binding failure

- Added `TestPropertySetByRefBindingFailureResumeNextAllowsValidRetry` in commit `80eb42c5`: an incompatible ByRef object assignment is skipped under Resume Next, then a valid object assignment succeeds. The ByRef index and setter call counter prove only the valid invocation ran; rejected object temporary is released.
- Commit `2542f8cb` removed an over-specific Err metadata assertion; observable behavior and ownership checks remain.
- Actions run `47663379804` failed before runner allocation on Linux and Windows (`runner_id=0`, `steps=[]`); no Go tests ran.
- Next: inspect and cover nested setter invocation/error unwinding where a Property Get temporary is forwarded into the ByRef value slot, then confirm retry does not retain stale frame or argument state.

## 2026-12-06 continuation — nested ByRef indexed setter unwind

- Added `TestIndexedPropertySetGetterTemporaryNestedByRefErrorUnwinds` (commit `97ad3659`; continuation marker fix `bc144598`). An object-valued Property Get is supplied as an indexed Property Set's ByRef value, forwarded into a nested ByRef helper, cleared, then the helper raises error 761.
- Test checks Resume Next continuation, Err metadata, frame restoration, backing field survival, getter readback after recovery, and AddRef/Release balance.
- Actions run `47663532989` failed before runner allocation on both Linux and Windows (`runner_id=0`, `steps=[]`); no Go tests ran. The scenario is not execution-verified.
- Next: when CI runner service is available, run focused interpreter tests; then add a parallel case where the nested helper returns normally after clearing the ByRef temporary, distinguishing normal write-back from exceptional unwind.

## 2026-12-06 continuation — normal nested ByRef setter return

- Added `TestIndexedPropertySetGetterTemporaryNestedByRefNormalReturn` in commit `7993c132`. This pairs with the exceptional-unwind test: nested ByRef clears the Property Get temporary and returns normally. The backing field remains object-valued; temporary references are released; final AddRef/Release counts balance.
- CI execution remains unverified until Actions runners are allocated; previous jobs failed before any steps ran.
- Next: check whether the two paired tests compile and run when runner service recovers; then extend coverage to nested helper mutation/replacement of the ByRef slot rather than only assigning Nothing.

## 2026-12-06 continuation — nested ByRef replacement on normal return

- Added `TestIndexedPropertySetGetterTemporaryNestedByRefReplacementNormalReturn` in commit `c3f7f673`.
- The indexed Property Set receives an object-valued Property Get temporary by ByRef and forwards it to a nested helper that replaces the slot with a different object before returning normally.
- Assertions verify the original factory backing field remains unchanged, the replacement does not escape the temporary ByRef argument lifetime, both object reference graphs balance after context close, and the caller can still read the original object.
- No local Go test/gofmt/race/vet execution was available. The latest Actions run must be checked for actual runner allocation and execution; no pass is claimed.
- Next: cover the same nested ByRef replacement followed by a VBA error, including Resume Next, cleanup of the replacement temporary, preservation of the original field, and a valid retry without stale argument/frame state.

## 2026-12-06 continuation — nested ByRef replacement error unwind

- Added `TestIndexedPropertySetGetterTemporaryNestedByRefReplacementErrorUnwinds` in commit `c8304b84`.
- The nested helper replaces an object-valued Property Get temporary through a ByRef indexed Property Set argument, then raises a VBA error. The caller handles it with Resume Next.
- Assertions cover caller continuation, restored procedure state, release of the replacement temporary, preservation of the original factory backing object, and balanced reference graphs after context close.
- The paired normal-return replacement test is in commit `c3f7f673`.
- CI runs for the recent commits continue to terminate before runner allocation (`runner_id=0`, `steps=[]`); no tests have been executed by those runs. Local Go tooling is unavailable in this session, so neither test is claimed as passing.
- Next: add direct assignment/consumption cases for Property Get temporaries (including nested UDT/array/object graphs), then re-run focused/full/race/vet when CI runners are allocated.

## 2026-12-06 continuation — direct assignment of aggregate Property Get results

- Added `TestPropertyGetVariantArrayAssignmentRetainsNestedObjectOwnership` in commit `7dd6d325`: an array-valued Property Get is assigned directly into a local Variant. The test checks that source, class field, and destination variable own independent object references after the getter temporary has been consumed.
- Added `TestPropertyGetUDTAssignmentRetainsNestedObjectOwnership` in commit `35287134`, with a nested UDT and object-valued fields. It verifies that direct and nested object leaves survive getter-temporary cleanup and remain independently owned by the destination Variant.
- Corrected the UDT assertion description in a follow-up commit; the test contains two object leaves, each with source/property/destination ownership.
- These tests are committed but not yet execution-verified. Confirm actual CI runner allocation and run focused interpreter tests, full tests, race, gofmt, and vet before treating them as passing.
- Next: cover assignment replacement (destination already owns an aggregate containing objects), including displaced-reference cleanup and failed assignment rollback. Then cover aggregate assignment followed by error unwind and retry.

## 2026-12-06 continuation — replacing aggregate Variant values

- Added `TestPropertyGetVariantArrayAssignmentReleasesDisplacedObjectOwnership` in commit `98f0e250`. It replaces a local Variant array containing an owned object with an array returned by Property Get, then checks the displaced object is released and the new array remains independently owned.
- Added `TestPropertyGetUDTAssignmentReleasesDisplacedNestedObjectOwnership` in commit `3988f935`. It replaces a local Variant containing a UDT with nested and direct object leaves, verifies both displaced leaves are released, and checks the new UDT's two object leaves remain accessible and independently owned.
- These are regression tests only; no interpreter/runtime behavior was changed in this batch. They are not execution-verified until a CI runner actually executes them.
- Next: cover failed aggregate assignment atomicity (destination remains intact when assignment fails), then test error unwind and retry. If a CI runner becomes available, first run the two focused tests and the full interpreter suite.

## 2026-12-06 continuation — aggregate assignment across handled errors

- Added `TestPropertyGetVariantArrayAssignmentSurvivesSubsequentResumeNextError` in commit `f3db7e1f`. The array Property Get result is assigned to a local Variant, then a subsequent `Err.Raise` is handled by Resume Next. The test checks the assigned array and nested object remain valid, with source/property/destination ownership intact.
- Added `TestPropertyGetUDTAssignmentSurvivesSubsequentResumeNextError` in commit `1f86a0a2`. It performs the same recovery check for a UDT with direct and nested object leaves.
- These tests cover preservation after a later handled error; they do not yet simulate an error occurring during the assignment operation itself. They are not execution-verified.
- Next: identify a deterministic VBA-level assignment failure that can exercise aggregate destination rollback without relying on an unsupported or artificial runtime fault. Then add error-unwind/retry coverage and verify with actual CI execution.

## 2026-12-06 continuation — rejected Property Get assignment preserves interface destination

- Added `TestInterfaceAssignmentFromPropertyGetFailurePreservesDestination` in commit `fdd12ca6`.
- The test initializes an interface-typed destination with a valid implementation, then attempts `Set target = factory.Candidate`, where the Property Get returns an unrelated object.
- It verifies the incompatible assignment is rejected without replacing the destination, then evaluates the Property Get again to exercise the post-failure path.
- This is a deterministic language-level assignment failure and covers object-reference rollback adjacent to aggregate ownership. It does not yet prove aggregate-array/UDT rollback for a failure occurring mid-copy.
- Not execution-verified; no test pass is claimed.
- Next: extend the same failed-assignment scenario with explicit ownership counters if the fixture can expose them, and investigate a supported typed-array/UDT mismatch that can fail during assignment rather than during expression evaluation. Then run focused tests when CI allocates runners.

## 2026-12-06 continuation — typed UDT assignment failure preserves destination

- Added `TestTypedUDTVariableRejectsForeignIdentityWithoutMutation` in commit `2376d866`.
- This exercises a real language-level assignment across two project identities: a typed UDT variable is initialized with a local value, then assigned a same-named UDT value originating in another project.
- The assignment must return `ErrUDTTypeMismatch`; the test then reads the original field value and UDT declaration identity to ensure the failed assignment did not mutate either.
- This complements the existing lower-level environment identity guard and UDT array element/bulk validation tests by covering the interpreter execution path.
- The test is committed but not execution-verified. Do not infer success from commit creation.
- Next: inspect assignment validation ordering for arrays and nested UDT graphs; add a language-level Property Get or variable assignment test for rejected foreign UDT arrays if a deterministic fixture is available. Then run focused UDT tests and full suite when CI runners are available.

## 2026-12-06 continuation — preserve existing nested UDT array on rejected assignment

- Added `TestUDTArrayFieldAssignmentRejectsForeignNestedIdentityWithoutReplacingExistingArray` in commit `319f05e8`.
- The test starts with an allocated destination array using non-zero bounds and a populated nested UDT value. It then injects a legacy/host-side source array containing a foreign nested UDT identity and performs a normal VBA whole-array field assignment.
- The assignment must return `ErrUDTTypeMismatch`; the test checks that destination bounds and the existing nested value remain unchanged. This complements the existing test that only checked an initially unallocated destination.
- The source-cell injection intentionally models a value crossing an unsafe host/legacy boundary; it is not presented as ordinary VBA code constructing an invalid typed array.
- Not execution-verified. Next: inspect whether whole-array Property Get assignment can reach the same validation path and whether object-bearing UDT arrays preserve reference ownership on rejection. Run focused tests once CI runners are available.

## 2026-12-06 continuation — reject foreign nested UDT array returned by Property Get

- Added `TestUDTArrayFieldPropertyGetRejectsForeignNestedIdentityWithoutMutation` in commit `f05dedc1`.
- A class stores a Variant array and exposes it through `Property Get Values`. The returned array contains an `ItemRecord` whose nested `LeafRecord` carries a foreign declaration identity.
- The test assigns `target.Items = holder.Values` through normal VBA execution and expects `ErrUDTTypeMismatch`. It verifies the previously allocated destination array bounds and nested value remain unchanged.
- This extends the direct variable-source rejection cases to a Property Get expression boundary. The malformed nested identity is deliberately injected as a host/legacy value; normal typed VBA assignment should prevent creating it.
- Not execution-verified. Next: add ownership assertions for object-bearing elements in a rejected Property Get array assignment, then inspect/retest CI execution when runners are available.

## 2026-12-06 continuation — object ownership cleanup on rejected UDT Property Get assignment

- Added `TestUDTArrayFieldPropertyGetRejectedAssignmentBalancesNestedObjectOwnership` in commit `22430eeb`.
- The test returns a Variant array through `Property Get`; an element contains a nested UDT with a foreign declaration identity and an owned object field. Assignment into a typed UDT array field must fail with `ErrUDTTypeMismatch`.
- It snapshots the owned-object AddRef/Release counters around the failed statement and requires the getter/assignment temporary graph to leave no net reference imbalance. It then reads the original Property Get again, verifies the nested object is still the original live object, releases that returned value, closes the context, and checks total ownership balance.
- The malformed nested UDT identity is injected at the host/legacy boundary; this is defensive runtime coverage, not a claim that normal typed VBA can manufacture the invalid value.
- Test committed but not execution-verified. Next: verify the test actually compiles/runs on CI; if CI is still runner-starved, inspect workflow configuration and continue with a smaller deterministic ownership case rather than broadening unverified fixtures.

## 2026-12-06 continuation — Resume Next after rejected Property Get UDT array assignment

- Commit `35ba86a0` extends `TestUDTArrayFieldPropertyGetRejectedAssignmentBalancesNestedObjectOwnership`: execute the invalid nested-identity assignment under `On Error Resume Next`, assert the following statement executes, assert `Err.Number` is nonzero, then compare AddRef/Release deltas and re-read the original Property Get value.
- This specifically exercises cleanup when a runtime assignment error is handled by VBA error-resume semantics, not only when the Go-level execution call propagates the error.
- Test remains unverified locally. CI currently fails before job steps start (`runner_id=0`, empty steps); do not interpret that as a test failure or success.


## 2026-12-07 continuation — ByRef 代理刷新顺序回归

- 代码提交：`a83fde62d959a9f82f4120a8af4d8333f9f3540e`。
- 新增 `internal/interpreter/byref_proxy_refresh_order_test.go`，覆盖两个代理类别：数组元素和 UDT 标量字段。两个测试均让后续实参通过函数调用修改已绑定的 ByRef 目标，再验证被调过程观察到的是修改后的值（7），而不是第一次绑定时的快照（1）。
- 仅增加测试，没有修改运行时；已有 `refreshByRefValue` 仍只允许对无外部副作用的本地代理进行激活入口刷新。
- 开发记录提交：`6cfa117d78ef7d811a010bdba59ea2726f2bf849`，文件为 `docs/DEVLOG_2026-12-07_BYREF_PROXY_REFRESH_ORDER.md`。
- Actions run `47675113965` 的 Linux/Windows Job 均为 `runner_id=0` 且 `steps=[]`。尚无实际 gofmt、编译、测试、Race Detector 或 Vet 结果；不可报告为通过。
- 下一步验证顺序：两个新增测试和 `byref_argument_refresh_test.go` / `byref_udt_array_field_refresh_test.go` / `byref_nested_udt_array_element_field_refresh_test.go`；随后全量测试、race、vet。验证前不扩展外部属性代理的自动重读。


## 2026-12-07 continuation — Nested UDT scalar ByRef refresh ordering

- Test commit: `8e9ea1f75d777182171af947c46359f9bf8f8c3a`.
- Added `internal/interpreter/byref_nested_udt_scalar_refresh_order_test.go`. The first argument binds `source.Payload.Value` ByRef; a later ByVal argument mutates that leaf field to 7 and returns 6; the callee increments the ByRef target by 6. Both the call result and caller's root UDT field must be 13.
- This is test-only; no runtime behavior was changed. It exercises the composed UDT field proxy chain.
- Devlog commit: `8008af7b04eabc3ef6821b29d99d3e5e6149c206`.
- Validation remains pending an actual runner. Previous Actions jobs reported `runner_id=0` and empty step arrays.
- Next: validate this and the two prior argument-order regressions, then existing nested UDT/ByRef tests. If execution exposes a failure, fix the runtime narrowly; otherwise extend to replacement of an intermediate parent UDT and mixed ByVal/ByRef alias semantics.


## 2026-12-07 continuation — Nested UDT ByRef across parent replacement

- Test commit: `8c1dab3304e13cc0fed3b4055f3b8e6d685a3e4d`.
- Added `internal/interpreter/byref_nested_udt_parent_replacement_test.go`: bind `source.Payload.Value` ByRef, replace the whole intermediate `source.Payload` from a later argument expression, then mutate the ByRef target. The asserted result and caller field are both 13.
- Test-only change; no runtime modification. Expected path-following behavior is an implementation hypothesis and must be checked against Microsoft VBA / Office Automation before claiming compatibility.
- Devlog commit: `22814a4682e15bd24c76ab7835cb2ff805dab617`.
- Validation is pending an actual runner; prior Actions jobs have failed before runner allocation.
- Next: run this with nested UDT refresh, duplicate-alias, and mixed ByVal/ByRef suites. If it fails, fix the proxy chain narrowly. Independently verify the language semantics with native VBA.


## 2026-12-07 continuation — Parent replacement plus duplicate ByRef aliases

- Updated test commit: `b3a56538c194b5d5838ab58615cedc55658074d8`.
- The parent-replacement regression now passes the same nested l-value twice as ByRef. A later argument replaces the intermediate UDT; the callee increments through the first alias (7 to 8), then adds 6 through the second alias. Both result and caller storage must be 14.
- This tests alias identity and parent-path refresh together. It remains an implementation-model regression until verified against native Microsoft VBA.
- Test has not run because Actions jobs still fail before runner allocation.


## 2026-12-07 continuation — Three-level nested UDT ByRef alias forwarding

- Test commit: `2235be7180c732f31f3b27b2410e834e572c3334`.
- Added `internal/interpreter/byref_three_level_nested_udt_alias_forwarding_test.go`: pass the same `source.Payload.Value` as two ByRef arguments, forward both aliases through first- and second-level procedures, then mutate through each alias in the third-level procedure. Caller storage must end at 11.
- Test-only change; no runtime modification. It combines nested UDT field proxies, duplicate alias identity, and multi-frame forwarding.
- Devlog commit: `6ed547be620f1cb00bfa064377d0f8235223ea76`.
- Validation is pending a real Actions runner. Next, execute this with three-level object/interface forwarding and recursive duplicate-alias error-unwind suites.


## 2026-12-07 continuation — ByRef LValue snapshot ownership and borrower activation

- Inspected `Environment.BindReference`, `Environment.Close`, `retainLValueVariantSnapshots`, and the procedure activation cleanup path.
- ByRef formals borrow the original cell. Indexed-member LValue object-argument snapshots are registered with the environment active when the caller resolves the argument; the borrower activation must not release them.
- Added `TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots`: a child borrower closes without releasing the caller's snapshots; owner cleanup releases in reverse order, retains only a failed Release, and retries only that item on the next Close.
- Test commits: `d2e7342d842c4a822e58075d07377030af0b6207`, corrected to bind an actual caller-owned cell in `faa182625c7d03e6be74ac81f1ec75a594ca96b3`.
- Devlog commit: `2c1229708834843051eb390b3270be2f01046b53`.
- Test has not executed on a real runner. No runtime code changed.
- Next: run this test with indexed property ByRef, recursive forwarding/error unwind, and environment cleanup suites once Actions assigns a runner; only make runtime changes if execution demonstrates a defect.


## 2026-12-07 continuation — LValue snapshot registration path

- Strengthened `TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots` to call production method `retainLValueVariantSnapshots` rather than manually appending snapshots to `lvalueCleanup`.
- Clarified in `host_member_ownership.go` that the environment active during LValue resolution owns snapshots; a callee borrowing the proxy must not release them.
- Commits: test `7c0fcd01645537ba89eaa386a8cb647a2a039e4e`; comment `233fc21624476305dcda9e5424e072adab47829c`.
- Tests remain unexecuted on a real runner.
- Devlog: `02a3b83d20b4021fd41f49dbc285bf12e458effb`.
- Next: add integration coverage where the caller procedure frame itself closes and releases its snapshots, then run cleanup/ByRef/indexed-property suites.


## 2026-12-07 continuation — Indexed Property ByRef frame unwind integration

- Added `TestIndexedPropertyByRefSnapshotReleasedWhenCallerFrameUnwinds`: object-valued indexed Property Get/Let ByRef argument, callee write followed by Host panic, caller activation cleanup, source-slot preservation, and interpreter frame restoration.
- Test commit: `9999e9302826c5b74cdfcfb45b76241793fb38fd`; devlog: `a643373da5f3352a2697aa0c7931bba460ed1635`.
- No runtime change. Not executed on a real runner.
- Next: execute the test on a working Go runner, then combine transient Release failure and Context.Close retry.


## 2026-12-07 continuation — Indexed Property ByRef Release retry

- Extended indexed Property ByRef panic-unwind test with one transient object-reference Release failure.
- Checks original panic propagation, first Context.Close retry/reporting, second Close completion, and no duplicate successful Release.
- Test commit: `bdd89056041bca2c38e5c9da373a675f10d1d36e`; devlog: `9f283181f5dd6b85ec42b347ec76abc4d03a40d9`.
- Not executed: no gofmt/go test/race/vet or real Runner result.
- Next: distinguish source, indexed snapshot, and temporary argument reference identities in the fake, so failure ownership is asserted precisely.


## 2026-12-07 continuation — Indexed ByRef Release identity

- Extended the indexed ByRef panic test fake with Clone IDs; injects one Release failure for the last acquired reference at the panic boundary and asserts the failed ID.
- This is an implementation-path assumption, not an Office/VBA conformance claim; verify clone ordering on a real runner or replace with an explicit test seam.
- Commit: `f8b44da9420cc48029ac8142766bad99cd9ec748`; devlog: `d02ad6f570868e6b77e34c5faeab799a4125593e`.
- Not executed (no allocated Actions runner).


## 2026-12-07 continuation — LValue cleanup retry ordering

- 修复 `Environment.Close` 对 `lvalueCleanup` 的反向遍历：原实现把失败项 append 到原切片的前部，可能覆盖尚未访问的快照，造成漏释放和同轮重复 Release。
- 改为独立 pending slice；逆序释放行为不变，只有失败项留给后续 Close。
- 新增 `TestEnvironmentCloseDoesNotOverwriteUnvisitedLValueSnapshots`，覆盖两个独立对象快照、后一个 Release 瞬时失败、前一个仍成功释放、第二次 Close 仅重试失败项。
- Commits: runtime `878345b3dbef922fd7bfd526bea7782788c43ce1`; test `495f433eb0b1145b682f56ba7aecb4a0783d7857`; devlog `bab1d8df357e385c1000405297203936185c1f52`; status `97fd8fd729fec7d8019235464a20642d8117d71c`.
- Not execution-verified. No gofmt / go test / race / vet pass is claimed; recent Actions runner-allocation failures remain the blocker.
- Next: execute the focused cleanup regression together with Environment cleanup, indexed Property ByRef, and panic-unwind suites on a real Go runner; then run the full suite, race detector, and vet.


- 本轮新增代码对应 Actions run `47678125801`：Go 1.23 与 Windows native Automation 两个 Job 均显示 failure，但 Jobs API 返回 `steps: null` 且无日志 URL；无法确认是否分配 Runner 或执行测试。当前修复仍标记为未验证。


## 2026-12-07 continuation — LValue 多失败项 Release 重试顺序

- 修复多个 LValue 快照同时 Release 失败时的重试顺序：Close 逆序收集失败项后，先恢复原获取顺序再保存；下一次 Close 逆序遍历，仍按逆获取顺序重试。
- 新增 `TestEnvironmentClosePreservesReverseOrderAcrossMultipleLValueRetries`，用三个对象快照验证首次释放 third/second/first，第二次只重试 third/second；成功释放计数均恰好一次。
- 提交：runtime `b32ff3d98f544a3b769c86b1ac0bb08a1013673e`；test `51f6d718c38cb0c25283663303a474b87c800526`；devlog `bc1d603280f6b8470ed441bdf3a907e98092b99e`；status `21c6ec8b3ff35b5015e5ac2cf53508fbd31db0bf`。
- 尚未执行 gofmt / go test / race / vet；不要宣称已通过。
- 下一步：真实 Go Runner 执行两个 LValue 清理回归、indexed Property ByRef panic-unwind 回归，再跑全量测试、Race Detector 和 Vet。

- 对应 Actions run `47678378274`：Go 1.23 与 Windows native Automation Job 均显示 failure，但 Jobs API 没有 steps 或日志 URL；无法确认是否执行测试。仍不得将其归类为代码测试失败或通过。


## 2026-12-07 continuation — COM clone rollback 多次重试顺序

- 继续追查到 runtime 的 `PendingObjectReferenceCleanup`：事务 rollback 逆序释放并收集失败项后，失败子集仍按逆序保存；Retry 再逆序遍历会反转释放顺序，连续失败时顺序交替。
- 修复：rollback 与每次 Retry 都把失败子集恢复为原获取顺序存储；所有释放尝试始终逆获取顺序。
- 新增 `TestPendingCloneCleanupRetryPreservesReverseAcquisitionOrder`：两个对象在 rollback 与第一次 Retry 均瞬时失败，第二次 Retry 成功；每一轮断言顺序均为 2、1。
- 提交：runtime `2bdf0995377ccf97e5fbfc3c2723d1131aaffe7b`；测试 `118676a843dcf2c2d666bc0e07c34dedf81eece3`；devlog `c6cc7155148c871310c3e60fb5b93729cf2bc6ce`；status `7fa781a92c25b9ad8aab90204de97144addfe417`。
- 尚未执行 gofmt / go test / race / vet；需要真实 Runner 验证。
- 下一步：先执行 runtime ownership 聚焦测试，再执行 interpreter LValue cleanup / indexed Property ByRef panic-unwind，最后全量测试、Race Detector、Vet。

- 对应测试提交 Actions run `47678766004`：Go 1.23 与 Windows native Automation 两个 Job 显示 failure，但 Jobs API 返回 `steps: null` 且无日志 URL，不能确认测试命令是否执行；当前修复仍未验证。


## 2026-12-07 continuation — 部分 ObjectReferenceLease 纳入事务重试

- `RetainObjectReference()` 允许返回 `(non-nil lease, error)`。旧实现直接调用 lease.Close；Close 失败会丢失 lease，无法重试。
- 现已将非空部分 lease 注册到 `objectReferenceTransaction`，统一 rollback；失败的 lease 进入 `PendingObjectReferenceCleanup`。
- 回归测试 `TestCloneOwnedObjectReferencesRetriesLeaseReturnedWithRetainError` 验证初次 Release 失败、pending error 可提取、Retry 成功、成功后不重复释放。
- 提交：runtime `f2105080e096353f5e7058fa8da8fd96ad34656f`；test `1af762da619039e4e3d63fec1f06b8b88252e7d4`；devlog `db09b539e73d4d576458fafc58cbfc76f46147ea`；status `cae7abcd7c2b8cc4284c1dcfdd06e6780e89df9d`。
- 仍未执行 gofmt / go test / race / vet；本轮 Actions 结果需进一步确认。
- 下一步：审查 retain panic、rollback panic 与 pending cleanup 接管边界；重点确认每条失败路径都不会丢失已获取的 Lease。

- 对应 Actions run `47679054815` 已重跑，两个 Job 仍 failure、`steps: null`、无 logs URL；直接拉取 Job logs 返回 404 `BlobNotFound`。这不构成 Go 测试已执行的证据，仍待可用 Runner。


## 2026-12-07 continuation — Clone 返回部分 Object 时纳入回滚

- CloneAutomationObjectReference() 可以返回非空 Object 和 error；旧代码忽略非空 Object，可能丢失部分 native wrapper。
- 已在返回错误前把非空 Object 登记到 objectReferenceTransaction；统一 rollback 负责 Release，失败的对象留在 PendingObjectReferenceCleanup 供 Retry。
- 新增 TestCloneOwnedObjectReferencesRetriesPartialCloneReturnedWithError：首次 Release 失败、pending cleanup 可提取、Retry 成功、成功后无重复 Release。
- 提交：runtime 887e312af57df700fbeb3bedcdef19ff5dd9b6a0；test 976d752ddc5fa027d865218c1cbe345b4afa9d7e；devlog 70acf7c582f4e7dbb2390b521c2cfe740fd9deeb。
- 未执行 gofmt / go test / race / vet；本轮未验证。
- 下一步：检查 PendingObjectReferenceCleanup.Retry 的并发与错误合并语义，尤其是 Retry 运行期间新待清理项是否会被覆盖。

- 对应 Actions run `47679330910`：Linux 与 Windows 两个 Job 均 failure，但 steps 为 null、无日志 URL、无 artifacts；无法确认 Go 命令是否执行，本轮修复仍待真实 Runner 验证。


## 2026-12-07 continuation — Pending Clone Cleanup 所有权交接

- 关键缺陷：runtime 返回 PendingObjectReferenceCleanup 后，若调用点只把 error 返回而不保存句柄，失败的部分 COM 引用无法在后续 teardown 中重试。
- Environment.Declare、Environment.GetOwned 将失败 clone 的 pending 句柄保存在 Environment；变量赋值失败将句柄保存在变量 cell，由 retryObjectCleanup 与 Environment.Close 重试。
- Host member 参数克隆、过程返回值克隆失败时，通过 EvaluationContext.retainPendingCloneCleanup 交给 Context.Close 管理。
- 新增 internal/interpreter/environment_pending_clone_cleanup_test.go，覆盖声明、赋值、Context.Close 三条路径。
- 提交：24df957a、4eee39af、885e5273、694d89c7、4e60a53f、7612155c、3faf71fa；开发记录 6a83bdbc。
- Actions run 47679909296 两个 jobs failure，但 steps=null、无日志 URL、无 artifacts；无法确认 Go 命令是否运行，尚无有效测试结论。
- 下一步：继续查找其余 CloneOwnedObjectReferences 调用点，并核对 Environment 与 EvaluationContext 资源释放顺序及 Host Adapter panic/reentrancy 行为。


### 追加审计结果

- 补齐 Environment.GetOwned 的 pending clone cleanup 接管；新增测试覆盖失败 snapshot rollback 后由 Environment.Close 重试。
- Host member 参数与过程返回值统一调用 EvaluationContext.cloneOwnedObjectReferences，复用其 panic 保护及 pending cleanup 接管逻辑。
- Context 测试直接经过该 helper；测试文件为 internal/interpreter/environment_pending_clone_cleanup_test.go。
- 追加提交：15979e59、45536df5、ba4e8a3a、07c46926、7636a399。
- 最新 Actions run 47680382517 两个 job 均 failure，steps=null、无日志 URL；无法判断 Go 测试是否实际执行。


- 实现细节更正：EvaluationContext 不再新增独立 retainPendingCloneCleanup 方法；Host 参数与过程返回值统一走已有 cloneOwnedObjectReferences helper，该 helper 负责安全捕获 Clone panic 并接管 pending cleanup，避免重复登记。
- GetOwned 的 pending 接管已补齐并有专门测试；最新修正 bd5ef6f8，devlog c6300cab。
- 最新 Actions run 47680522487：两个 Job failure，但 steps=null、无日志 URL，无法判断 Go 命令是否实际执行。


### Panic unwind 补充

- Environment 的 CloneOwnedObjectReferences 调用改用 cloneOwnedObjectReferencesSafely，防止 Clone hook panic 后 runtime rollback Release 再失败时，pending cleanup 句柄随 panic 丢失。
- 新增 TestEnvironmentDeclareRetainsRollbackCleanupAfterClonePanic，验证嵌套对象部分成功后 panic、rollback Release 失败、Environment.Close 重试。
- 提交 d8ea6ab3、ee0b8992；开发记录 5bdcc626。
- Actions run 47680710018 两个 job failure，steps=null 且无日志 URL；测试仍未得到可核验结果。


CI follow-up: Actions run `47687950206` for main head `772a8ed8` completed with the Go 1.23 test job and Windows native Automation job both unassigned (`runner_id=0`, empty steps). No test process ran; this is runner allocation infrastructure failure, not a passing or failing code test result.

## 2026-12-07 continuation — Decimal SAFEARRAY through VARIANTARG buffer

- Added an end-to-end native Automation regression for Decimal elements inside a two-dimensional SAFEARRAY passed through BuildNativeAutomationVariantArgBuffer and decoded through automationValueFromNativeVariantWithScope.
- Assertions cover transferred SAFEARRAY pointer, VARTYPE, negative lower bound, dimension order, exact Decimal values, and idempotent resource-scope cleanup.
- Test: TestNativeAutomationVariantArgBufferDecimalSafeArrayRoundTrip; devlog: docs/DEVLOG_2026-12-07_VARIANTARG_DECIMAL_SAFEARRAY.md.
- Windows/amd64 execution remains pending a runner with actual test steps/logs; no pass is claimed.
- Next: exercise the same ownership path when decoding fails after one or more SAFEARRAY elements have already been copied, including a transient COM Release failure during rollback.

## 2026-12-07 continuation — SAFEARRAY partial-decode COM Release retry

- Added TestAutomationValueFromNativeSafeArrayPartialDecodeRetriesCOMReleaseFailure in internal/runtime/automation_invoke_safearray_bounds_windows_test.go.
- Scenario: first SAFEARRAY element decodes to VT_DISPATCH and acquires an interface reference; second element has an unsupported VARTYPE; rollback's first Release panics; caller-scope cleanup retries Release and clears the temporary element VARIANT once.
- Assertions cover AddRef count, failed + successful Release attempts, one-time VariantClear for both fetched elements, and idempotent scope Close.
- Latest inspected jobs still have runner_id=0 and no steps; inspect actual Windows CI logs once a runner is allocated; then extend rollback coverage to a failed VariantClear and nested SAFEARRAY elements containing acquired COM references.

## 2026-12-07 continuation — nested SAFEARRAY partial-decode rollback

- Added TestAutomationValueFromNativeSafeArrayNestedPartialDecodeRollsBackReferences.
- Nested failure shape: outer SAFEARRAY element 0 contains an inner SAFEARRAY(VARIANT) with a VT_DISPATCH object; outer element 1 has unsupported VARTYPE. Recursive rollback must release the inner COM reference.
- Shared scope must clear exactly three fetched temporary VARIANTs (outer nested-array element, inner dispatch element, failing outer element), once each; repeated Close is idempotent.
- Next: add nested failure coverage where the COM Release itself fails during recursive rollback and verify the retained retry obligation is not lost alongside temporary VARIANT cleanup.

## 2026-12-07 continuation — nested SAFEARRAY Release retry

- The nested partial-decode regression now injects a transient panic in the first Release of the inner VT_DISPATCH reference.
- Expected lifecycle: decode failure triggers Release attempt 1; shared scope.Close retries Release (attempt 2), then clears all three temporary VARIANTs; another Close changes no counters.
- Next investigate the nil-scope ownership path in Invoke-result SAFEARRAY decoding. In particular, verify that a failed temporary VariantClear or COM Release always has a durable retry owner when automationValueFromNativeSafeArray is called with scope == nil. Avoid a global cleanup queue unless a clear lifecycle contract justifies it.

## 2026-12-07 continuation — durable scope requirement and VariantClear retry

- automationValueFromNativeSafeArray now requires a non-nil caller-owned AutomationResourceScope after it validates the native SAFEARRAY descriptor. Nil scope is rejected before SafeArrayGetElement, because a local scope would be lost on return if nested COM Release or VariantClear failed.
- NULL SAFEARRAY remains supported as an unallocated empty array; descriptor/bounds errors still take precedence and are returned before the nil-scope check.
- Tests added/updated:
  - TestAutomationValueFromNativeSafeArrayRequiresScopeBeforeReadingElements: nil scope performs no element reads.
  - TestAutomationValueFromNativeSafeArrayRetriesTemporaryVariantClearFailure: first VariantClear returns failure HRESULT, second scope.Close retries successfully, subsequent Close is idempotent.
  - Partial-decode test now uses a shared scope and explicitly closes it.
- Next: audit every call to automationValueFromNativeVariant (nil-scope convenience wrapper) and decide whether VT_ARRAY should be rejected there by the new lower-level guard; add explicit contract tests. Then cover simultaneous COM Release and VariantClear failures under nested decode.

## 2026-12-07 continuation — combined cleanup-failure regression

- Renamed/expanded the nested rollback test to TestAutomationValueFromNativeSafeArrayNestedPartialDecodeRetriesCOMReleaseAndVariantClearFailures.
- Injects a panic in the first nested COM Release and E_FAIL from the first VariantClear in the same cleanup sequence.
- First scope.Close retries Release, visits all three temporary VARIANT resources, and reports the failed clear. Second Close retries only that one clear. Third Close is idempotent.
- Expected counters: AddRef=1, Release=2, VariantClear=4. Successful cleanup actions must not be repeated during the retry.
- Existing SAFEARRAY Element-vs-Transfer concurrency coverage remains relevant and verifies transfer waits for an active element read before disowning the descriptor.
- Next: inspect decoded-array success ownership and transfer rollback when a later VARIANTARG slot fails to marshal; in particular prove that already-transferred SAFEARRAY pointers are reclaimed exactly once by buffer cleanup.

## 2026-12-07 continuation — VARIANTARG partial-build rollback

- Added a regression where slot 0 is a valid VT_ARRAY|VT_VARIANT and slot 1 is an invalid Decimal payload ("1/2"). The first SAFEARRAY has already transferred its destruction responsibility to the VARIANTARG buffer when slot 1 fails.
- The buffer rollback's first VariantClear is injected to return E_FAIL. The buffer cleanup callback must remain registered in the caller-owned scope; scope.Close then retries VariantClear and destroys the transferred SAFEARRAY exactly once.
- Test: TestBuildNativeAutomationVariantArgBufferReclaimsTransferredSafeArrayAfterLaterMarshalFailure.
- Expected counters: SafeArrayCreate=1, SafeArrayPutElement=1, VariantClear attempts=2 (one failure plus retry), SafeArrayDestroy=1; later scope.Close must not repeat cleanup.
- Next: audit failure while building SAFEARRAY elements themselves (SafeArrayPutElement failure plus temporary element VariantClear failure), ensuring the partially populated SAFEARRAY remains scope-owned and retries destroy without clearing the temporary VARIANT twice. Then test multiple transferred SAFEARRAY slots and reverse-order buffer cleanup.

## 2026-12-07 continuation — multiple transferred SAFEARRAYs

- Added TestBuildNativeAutomationVariantArgBufferClearsTransferredSafeArraysInReverseOrderAndRetriesOnlyFailure.
- Two SAFEARRAY slots transfer successfully, then a third Decimal payload fails. Buffer cleanup must process slot 1 before slot 0, continue after slot 1's injected E_FAIL, and keep only the failed slot pending.
- The next scope.Close retries slot 1 alone; slot 0 is not cleared or destroyed again. Expected VariantClear order for array slots is [slot1, slot0, slot1 retry], and SafeArrayDestroy order is [slot0, slot1].
- The partially populated SAFEARRAY / SafeArrayPutElement + temporary VariantClear dual-failure path already has regression coverage in automation_safearray_windows_test.go; it retries temporary VariantClear before destroying the descriptor.
- Next audit scope.Close racing with buffer.Clear/TransferToVariant, then inspect native Invoke call teardown to ensure the buffer stays alive through COM invocation and is cleared after the call returns.

## 2026-12-07 continuation — buffer cleanup concurrency and Invoke lifetime

- Added TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose. A blocked VariantClear is overlapped with scope.Close; the buffer mutex must ensure only one native clear occurs and the scope-owned cleanup sees the completed state.
- Source review of InvokeNativeAutomationDispatch confirms runtime.KeepAlive coverage for parameters, result, EXCEPINFO, argumentError, IID, dispatch, and scope immediately after the synchronous COM syscall; ByRef write-back and EXCEPINFO completion precede result decoding.
- Note: this is a synchronous call contract. Callers must not concurrently close the call scope while InvokeNativeAutomationDispatch is still executing; the scope is the lifetime owner for call arguments and result storage.
- Next: make this lifecycle precondition explicit in API docs and add a guard/test if feasible. Also audit EXCEPINFO cleanup's explicit fast-path clear versus registered scope cleanup to ensure all cleanup errors remain observable/retryable rather than silently discarded.

## 2026-12-07 continuation — buffer concurrency and Invoke call lifetime

- TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose blocks VariantClear during direct buffer.Clear and overlaps scope.Close. The buffer mutex prevents duplicate native clearing; the test asserts exactly one VariantClear and idempotent later Close.
- InvokeNativeAutomationDispatch is synchronous and keeps all syscall arguments and their owners alive through SyscallN. ByRef synchronization and EXCEPINFO completion occur before result decoding.
- Callers must not concurrently close the supplied AutomationResourceScope while InvokeNativeAutomationDispatch is executing. The scope owns the argument/result storage referenced by COM. Consider a scope-use lease in a later hardening pass if internal enforcement is required.
- EXCEPINFO cleanup is registered with the scope before entering COM. Error-path cleanup failures are returned where possible and remain retryable through the registered callback.
- Next: add a scope-use lease (BeginUse/EndUse or equivalent) so Close waits for in-flight Invoke calls, then test close-vs-invoke with a blocking Invoke seam. Also audit SysFreeString error reporting assumptions and ensure the caller-facing contract is explicit.


## 2026-12-07 continuation — atomic prerequisite validation during OwnAfter

- AutomationResourceScope.OwnAfter now locks prerequisite resources in stable pointer order before locking the scope, matching the resource-to-scope order used by ownership transfer/disown paths.
- Registration now rejects prerequisites that are no longer owned by the scope, are absent from its registry, or are already done/closing/disowned. Rejection is atomic and never runs the dependent cleanup callback.
- Added TestAutomationResourceScopeOwnAfterRejectsPrerequisiteDuringDirectClose, using channels to hold a direct prerequisite cleanup in progress while registration is attempted.
- Commits: implementation 0f60884435d6ad370b11a0fe0ce32f83dce869fe; regression 7574585e947aac150a222936de6edba88a63c494; devlog 202ee84c9b0ee81aa2d72e5fd5b526b74d650f40.
- Verification has not been executed locally. Do not claim gofmt, full tests, race, or vet passed; CI must expose actual runner steps and logs.
- Next: deterministic Disown/Transfer versus OwnAfter race coverage, then three-level dependency failure/retry and WaitForClose pass-identity tests.

- Lock-order follow-up: OwnAfter also serializes against multi-resource transfers via the shared transfer mutex, preventing deadlock with group transfers that lock selected resources in caller order. Commit `36a905952fd9aeb6c006c20681587f32430d7d9c`.


### Verification follow-up — Actions runner allocation

- Latest workflow run observed for this continuation: `47706390229` (head `57f53719`). Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` completed as failure with `runner_id=0` and empty `steps`; no Go command ran. This is infrastructure allocation failure evidence, not a code test result.
- No local checkout is available in this execution environment, so gofmt, `go test ./...`, `go test -race ./...`, and `go vet ./...` remain unexecuted. Keep verification status explicitly pending.


## 2026-12-07 continuation — prerequisite ownership races

- Added `internal/runtime/automation_resources_dependency_ownership_race_test.go` with 256 synchronized iterations each for `OwnAfter` versus prerequisite `Disown`, and `OwnAfter` versus prerequisite `TransferTo`.
- The tests assert exactly one operation wins and verify cleanup is executed exactly once by the final owner, or not at all for a successfully disowned prerequisite. Rejected dependent registrations must never execute their callback.
- Commit: `60d0a317aa54603f8aacd2ee8f81f754192bd763`.
- Devlog: `docs/DEVLOG_2026-12-07_DEPENDENCY_OWNERSHIP_RACES.md` (commit `da7091a6c0c74b5aba51e070131ac29734459fb9`).
- Verification remains pending: no local Go execution; recent Actions jobs failed at runner allocation (`runner_id=0`, no steps), not in Go tests.
- Next: race complete dependency-group transfer against OwnAfter, then add a post-operation dependency ownership invariant test.

### CI observation for ownership-race test commit

- Workflow run `47706565468` for test commit `60d0a317` failed before execution: both Go 1.23 jobs report `runner_id=0` and empty step lists. No test result was produced.
- The current main HEAD `fdc0cb266bac76ff49b603a69904b9b8c6f91cc4` has a queued workflow run `47706623398`; check this run before treating the branch as verified.


## 2026-12-07 continuation — complete dependency-group transfer race

- Added `internal/runtime/automation_resources_dependency_group_transfer_race_test.go` with 256 synchronized races between `OwnAfter` on an existing prerequisite and `TransferResourcesTo` moving that prerequisite together with its existing dependent.
- Verifies the only legal outcomes: registration wins and makes the proposed group incomplete, or transfer wins and makes the prerequisite no longer owned by the source. Cleanup callbacks execute exactly once, rejected dependent cleanup never runs, and both scopes end empty.
- Test commit: `0c8255aeedd90bf84a0c5c9e4d7ce9b9ccd79af6`.
- Devlog: `docs/DEVLOG_2026-12-07_DEPENDENCY_GROUP_TRANSFER_RACE.md` (commit `516d341bd41a14fddff0a4a20d36b50342a7015f`).
- Verification remains pending; no local Go execution is available, and recent Actions jobs have failed before steps because no runner was allocated.
- Next: add a reusable dependency-graph ownership invariant assertion, then exercise group transfer against Close/BeginUse boundaries and audit native Adapter lease enforcement.


## 2026-12-07 continuation — group transfer versus source Close

- Added `internal/runtime/automation_resources_group_transfer_close_race_test.go` with 256 synchronized races between `TransferResourcesTo` moving a complete prerequisite/dependent group and `source.Close`.
- Verifies either transfer commits and target owns both cleanup obligations, or source Close wins and transfer is rejected. In both cases both callbacks run exactly once and both registries end empty.
- Test commit: `883aa77bab18afab996054aa1da21ea98ec9c323`.
- Devlog: `docs/DEVLOG_2026-12-07_GROUP_TRANSFER_CLOSE_RACE.md` (commit `9e4fc34c80c018bcf21659990d0b0320e9279f57`).
- Verification remains pending; no local Go test execution and no successful runner-backed CI result has been observed.


## 2026-12-07 continuation — dependency ownership invariants

- Added `internal/runtime/automation_resources_ownership_invariant_test.go` with reusable `assertAutomationResourceOwnershipInvariant` checks for registry uniqueness, owner back-references, live cleanup obligations, and same-scope ownership of every unfinished dependency edge.
- Added a lifecycle regression that checks invariants before transfer, after rejected partial transfer, after successful complete-group transfer, during prerequisite cleanup failure/retry, and after final cleanup.
- Test commit: `d7456e2bc10fe3763df19335405fc870c322f544`.
- Devlog: `docs/DEVLOG_2026-12-07_RESOURCE_OWNERSHIP_INVARIANTS.md` (commit `a3733a9736f3fd146cc2f66d5acc67b622ecb02d`).
- Verification remains pending; no local Go execution or successful runner-backed CI result has been observed.
- Next: extend invariant checks over more ownership transitions and audit native Automation invocation for internally enforced scope leases.


## 2026-12-07 continuation — native Invoke scope lease regression

- Audited `InvokeNativeAutomationDispatch`: it already acquires `scope.BeginUse()` before native argument preparation and holds the lease through synchronous `SyscallN`, ByRef write-back, EXCEPINFO handling, and result decoding. Earlier handoff text suggesting this was still future work was stale.
- Added `nativeAutomationInvokeSyscallN` as a narrow Windows/amd64 test seam and `TestInvokeNativeAutomationDispatchHoldsScopeLeaseUntilSyscallReturns`, which blocks the fake native call and verifies concurrent `scope.Close` cannot finish until Invoke releases its lease.
- Implementation commit: `8afe1fc21a96a91e14f8e82507c2aa44d5a5816a`; regression test commit: `ba15404807331381503b5aec8a0fa9b241da9243`.
- Devlog: `docs/DEVLOG_2026-12-07_NATIVE_INVOKE_SCOPE_LEASE.md` (commit `9d9ee9894da8250321adc53948097e235f5b557a`).
- Windows/amd64 execution remains pending an allocated runner; no pass is claimed.


## 2026-12-07 continuation — Native Invoke lease failure paths

- Added `TestInvokeNativeAutomationDispatchReleasesScopeLeaseOnFailure` for missing Invoke vtable entry and native `E_FAIL` return. Both assert the error path releases the `BeginUse` lease, `scope.Close` completes promptly, and all temporary resources are cleared.
- Test commit: `b9b6feafc01c35a6c03ecca98e091791c5342205`.
- Devlog: `docs/DEVLOG_2026-12-07_NATIVE_INVOKE_LEASE_FAILURES.md` (commit `c575cc3d9d2ce50ad9f92eb252cbdea0fc212cbe`).
- Windows/amd64 execution remains pending; no test pass is claimed.


## 2026-12-07 continuation — ByRef IDispatch cleanup retry

- Added `TestNativeAutomationByRefCloseRetriesDispatchRelease`: a failed IDispatch `Release` during scope cleanup must retain the pointer and native cell; a later `scope.Close()` retries and frees them exactly once after success.
- Test commit: `a4df185af48f4999a2757d50f6350a6f1d092566`.
- Devlog: `docs/DEVLOG_2026-12-07_BYREF_DISPATCH_RELEASE_RETRY.md` (commit `46cd1f27f1344c04e4d21ecd84a5228e1c0d6d51`).
- Windows/amd64 execution is pending; no test pass is claimed.


## 2026-12-07 continuation — recursive SAFEARRAY(VARIANT)

- `BuildNativeAutomationSafeArray` now recursively marshals nested `VT_ARRAY | VT_VARIANT` elements into temporary VARIANTs. `SafeArrayPutElement` copies the nested array value; clearing the temporary releases the source descriptor while the outer array retains its own copy.
- Added success-path and rollback/retry tests, including a failed temporary `VariantClear` that must be retried before the outer SAFEARRAY is destroyed.
- Implementation: `b281416f`; tests: `08638fb8`, `15d663de`.
- Devlog: `docs/DEVLOG_2026-12-07_NESTED_SAFEARRAY_VARIANT.md` (commit `d8f853811e5e0086cf7e4fcd01358bcabd6ab89f`).
- Windows/amd64 execution remains pending; no test pass is claimed.


## 2026-12-07 continuation — recursive SAFEARRAY decoding coverage

- Added a Windows/amd64 regression test that decodes a native outer SAFEARRAY whose VARIANT element contains a second SAFEARRAY. It verifies nested bounds (including a negative lower bound), VARTYPE and scalar value, and both temporary VARIANT cleanup callbacks.
- Decoder implementation was already recursive; this commit establishes a focused regression contract at the native boundary.
- Test commits: `d5494415`, `85e02918`; devlog commit: `c7d9f999a8a9acac5f1c5c885e26cac2a40ca448`.
- Windows/amd64 execution remains pending; no test pass is claimed.


## 2026-12-07 continuation — SAFEARRAY COM-reference rollback

- Added a Windows/amd64 test for a `SAFEARRAY(VARIANT)` whose first element decodes to `VT_DISPATCH` and whose second element intentionally fails decoding.
- Injected a first-call Release panic to verify the acquired interface reference remains owned by the call scope and is retried on `scope.Close()`. The test also checks both temporary VARIANTs are cleared exactly once and Close remains idempotent.
- Test commit: `702d239b`; devlog commit: `22bd6e0456ce2000f74dd01dfcc1c4f63ac9eb3e`.
- This is regression coverage of existing rollback behavior, not a production-code change. Windows/amd64 execution remains pending.

## 2026-12-07 continuation — nested mixed COM-reference rollback

- Added a Windows/amd64 regression test for an outer SAFEARRAY containing a `VT_DISPATCH`, a nested SAFEARRAY containing a `VT_UNKNOWN`, and a final unsupported element that forces partial-decode rollback.
- Injected independent first-Release failures for both objects. The test asserts both obligations are retried by the scope, all three temporary VARIANTs are cleared once, and repeated Close is idempotent.
- Test commit: `84ee1a10`; devlog: `docs/DEVLOG_2026-12-07_NESTED_MIXED_COM_ROLLBACK.md` (commit `ae1dfd232482fee1bcb66e1e52a6755a50bd7354`).
- This is regression coverage only; no production-code change. Windows/amd64 execution remains pending, and no test pass is claimed.



## 2026-12-07 continuation — Host transaction nil Begin handle conformance

- Added adapter regression coverage for three malformed coordinator outcomes: nil transaction without an error, nil transaction with an original Begin error, and a typed-nil transaction stored in the interface.
- The tests lock down the boundary contract: nil handles are never exposed as usable transactions; a supplied Begin error remains discoverable with `errors.Is`; typed nil is rejected as `ErrInvalidHostArgumentTransaction`.
- This is regression coverage of the existing `publicHostArgumentTransactionCoordinatorAdapter.Begin` guard, not a production-code change.
- Test commits: `083566f857d64c02bb2a949673db86fd8f0a496b`, `186e07511fafe0c7e1ad2035453a5f594e6afd55`.
- Devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_NIL_BEGIN_HANDLE.md` (commit `3eff64107ca6c1f0eb5db739ca6847699c62f862`).
- Verification is pending. No test pass is claimed until runner-backed formatting, Linux tests, race detector, vet, and Windows native Automation results are available.


## 2026-12-07 continuation — typed-nil Host transaction coordinator

- Added a public adapter regression test for a typed-nil `HostArgumentTransactionCoordinator` stored in an interface. Repeated descriptor access must return the cached `ErrInvalidHostArgumentTransaction` without invoking a nil receiver.
- Corrected stale API documentation: eligible interpreter Host ByRef invocations already negotiate Host transactions automatically; `DescribeHostArgumentTransactionReference` exposes the same preflight validation for adapter-side checks.
- Test commit: `6351a3a3bf0dd110c945e6af40dee3870428e990`; documentation correction: `aae9a243b75e76e53af7a549a94ba0be7fefc8d5`.
- Devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_TYPED_NIL_COORDINATOR.md` (commit `4312cb1d7ec86d83a48d1e5401637dcbfb006e28`).
- Verification remains pending because hosted runners have not reached test steps; no test pass is claimed.


## 2026-12-07 continuation — concurrent independent Host transaction lifecycles

- Added a race-safe test adapter and a 48-worker stress test covering concurrent Begin, Read, Stage, Commit, and Close on independent, disjoint transactions.
- The test verifies every value is committed once, each location version advances once, and lifecycle counters match all workers. The fixture synchronizes all shared coordinator state and does not hold a coordinator lock across the transaction's execution window.
- Regression-test commit: `357e5819d877b6142885318ce83c10df23dd3840`.
- Devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_CONCURRENT_LIFECYCLES.md` (commit `571fa9298f8b8605b15f93b079f384c094997ee7`).
- Regression coverage only; no production behavior changed. Runner-backed verification remains pending; do not claim test or race-detector success.

- Follow-up fixture correction: use `runtime.Long(int32)` consistently with the runtime constructor; commit `30149f1f29271390fb9ae1a1e34c5fe5c52aff17`. Devlog correction: `add590ee03d76e013047cd3dd95d0657e7370eec`.


## 2026-12-07 continuation — Host transaction snapshot isolation

- Added `TestHostTransactionSnapshotRemainsStableAcrossExternalWrite` to the race-safe concurrent contract fixture.
- The test proves repeatable reads from the Begin snapshot after a competing Host write, typed stale-Commit conflict detection, preservation of the competing value/version, and exactly-once Close.
- Test commit: `9c4cfd3f8ff76d0ddb1b0b9d804ba25385e1ac62`.
- Devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_SNAPSHOT_ISOLATION.md` (commit `34cb0a3acb560b00a9c4f12b6bdeff355aea6317`).
- Regression coverage only; no production code changed. Test execution remains unverified until CI runs actual steps.


## 2026-12-07 continuation — Host transaction write-skew prevention

- Added `TestHostTransactionReadSetValidationPreventsWriteSkew`: two transactions read the same two-location snapshot and stage disjoint writes that would jointly violate an invariant.
- The test requires full declared read/write-set validation: after the first commit changes one read location, the second commit must return the typed transaction-conflict sentinel, leaving the invariant intact.
- Test commit: `01912bc81b6c1566f17f06b60a1262ca09abe889`.
- Devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_WRITE_SKEW.md` (commit `5852ced2e264565fc254e2f237ad757c0bbc9aeb`).
- Test-fixture/conformance coverage only; no production code changed. Verification remains pending.


## 2026-12-07 continuation — Host transaction read-skew prevention

- Added `TestHostTransactionSnapshotPreventsReadSkewAcrossLocations`: a two-location transaction begins from `(1,1)`, a competing atomic Host update publishes `(2,2)`, and both later transaction reads must still return `(1,1)`.
- Read-only Commit must detect the stale declared snapshot; the competing values and versions remain intact.
- Test commit: `57ca58be8dd549b4382054544b41b08843287890`.
- Devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_READ_SKEW.md` (commit `52a924bf6bc45c11d073e521dbd894d4f8c91cdf`).
- Adapter conformance test only; no production code changed. Runner-backed verification remains pending.


## 2026-12-07 continuation — mixed scalar/array conflict atomicity

- Added `TestHostProcedureMixedScalarArrayConflictPublishesNeitherStagedWrite` through `InvokePublicProcedureWithHostArguments`.
- Two variants force a competing version change after VBA stages both an array replacement and scalar increment: scalar conflict and array conflict.
- In either case Commit must conflict, the competing location must remain untouched by the failed transaction, and the non-conflicting staged location must also remain unchanged. Array value and metadata are checked together.
- Test commit: `5733931fefa145db329955ae44d165804a92e9a6`; devlog: `docs/DEVLOG_2026-12-07_MIXED_TRANSACTION_CONFLICT_ATOMICITY.md` (commit `534abd1460d835bc4d1b10116dcf1031ceec211c`).
- Matrix update: `5ad86cd4678485fac1f8785e4d7e3c998d64540f`.
- Adapter test-double coverage only; no production code changed. Test execution remains unverified.


## 2026-12-07 continuation — concurrent overlapping transaction commits

- Added `TestHostTransactionConcurrentOverlappingCommitsHaveSingleWinner` using the mutex-protected conformance coordinator.
- Two transactions begin at the same version and stage different values; concurrent Commit calls must produce exactly one success and one `ErrHostArgumentTransactionConflict`.
- Verifies final value is one complete winner, version advances once, and both transaction handles close once.
- Test commit: `f64e0949d62aa5ccf2db1c571396ba2bf9b48710`; devlog: `docs/DEVLOG_2026-12-07_HOST_TRANSACTION_CONCURRENT_OVERLAP.md` (commit `78729153dd945681f6de76bb0bc1dd76244d0cf6`); adapter matrix commit: `fefc1a5b736bef87c38198f76bb21c810ed49a26`.
- Test-only conformance coverage. Runner-backed verification remains pending.


## 2026-12-07 continuation — terminal and closed-state contract

- Extended the synchronized conformance transaction with a closed state; Read/Stage/Commit/Rollback reject use after Commit, Rollback, conflict, or Close, and duplicate Close is rejected.
- Added `TestHostTransactionRejectsOperationsAfterTerminalStateAndClose` for successful Commit, Rollback, and typed conflict terminal paths.
- Test commits: `1f43707253b3951217fa95b94ce7ef616973cdb8` and `94f2bf05e7eefe13bfc0ce6de33b01957f77d92e`; devlog: `90c97080ded6fa57b892f828bd2b20fb584c0451`.
- This is adapter conformance test-double coverage, not a production state-machine change. Validation remains pending.


## 2026-12-07 continuation — Commit returns context.Canceled

- Added `TestHostProcedureDoesNotRollbackWhenCommitReturnsContextCanceled`.
- The adapter reports `context.Canceled` from Commit while the invocation context remains live. The regression asserts Commit is terminal: Begin/Commit/Close each run once, Rollback is never called, the definite failed commit leaves Host storage unchanged, and `errors.Is(err, context.Canceled)` remains true.
- Test commit: `fac5681baf5f43176276ded0cc55316005c76ac0`; devlog: `docs/DEVLOG_2026-12-07_CANCELED_COMMIT_TERMINAL.md` (commit `404ee0d1bdac965e8774e3154e1221ca8c2a5e75`).
- Verification is pending an actually assigned runner. Do not report this test as executed or passing until job steps/logs are available.


## 2026-12-07 continuation — canceled transport with unknown Commit outcome

- Added `TestHostProcedurePreservesCanceledAndUnknownCommitOutcomeTogether`.
- The adapter error joins `context.Canceled` and `ErrHostArgumentCommitOutcomeUnknown`; the test requires both causes to remain discoverable and the transaction outcome to remain explicitly unknown.
- Verifies Commit is terminal, Rollback is not attempted, and Close occurs exactly once. This guards against treating transport cancellation as proof that Host publication did not occur and blindly retrying a potentially applied operation.
- Test commit: `b6b3bee7e72fc535c7294058fc5762fc84f20f3b`; devlog commit: `3a7d417edddf90021e255d80e821ce204606cf04`.
- Runner-backed verification remains pending; no test pass is claimed.


## 2026-12-07 continuation — durable Commit outcome recovery protocol

- Added `docs/HOST_TRANSACTION_RECOVERY.md` (commit `adf2d23cde6998031a961b9f50df801eb632fd8e`) specifying caller-stable OperationID, request fingerprint binding, durable Prepared/CommitDecided/Committed/Aborted/Unknown states, read-only resolution, idempotent coordinator behavior, crash-point requirements, retention, and conformance cases.
- Updated `docs/HOST_TRANSACTION_API.md` (commit `8c7f29c7f2c7c4a70420c8ac03f0c425d694d38a`) to make the boundary explicit: current GoVBA does not yet expose OperationID or a resolver. This is design-only, not an implemented recovery API.
- Important safety rule: never rerun arbitrary VBA after an unknown Commit; VBA may already have produced non-transactional COM/file/network side effects. Recovery queries the durable coordinator record only.
- No production Go code changed in this step. Implementation is blocked on the public API decision for caller-supplied operation identity and on defining durable semantics the adapter backend can actually guarantee.
- No test execution is claimed; the existing Go 1.23 CI runner has not provided usable job logs.


## 2026-12-07 continuation — canonical transaction request fingerprint

- Added public `HostArgumentTransactionFingerprintInput` and `ComputeHostArgumentTransactionFingerprint` in `host_argument_transaction_fingerprint.go` (commit `4d00888cb83c081d69d6336cb7dd1b19a8a57c11`).
- Fingerprints use a versioned SHA-256 domain separator and length-prefixed fields. Coordinator, domain, operation kind, sorted/deduplicated stable location identities, and adapter-canonical metadata are covered. Opaque handles, mutable Host values, and OperationID are excluded.
- Added tests for argument-order and alias invariance, identity/metadata sensitivity, and invalid input rejection (commit `1b050fd3e1cd8b0dcdd033712e70840994474df0`).
- This is a reusable foundation only: it does not yet add an invocation OperationID option, durable registry, idempotent Begin/Commit, or a resolver. Adapters must bind a stable caller-supplied OperationID to the fingerprint in durable storage.
- Validation remains pending a functioning Go 1.23 runner; do not report tests as passed.


## 2026-12-07 continuation — public recovery capability contract

- Added `HostArgumentTransactionOperationID`, constructor/validation, typed recovery states and result, and optional `HostArgumentTransactionRecovery` interface in `host_argument_transaction_recovery.go` (commit `7585d8c51bd0690901316525cb5fdb2dffd694a3`).
- Added tests for whitespace normalization, empty IDs, required domain, and lowercase SHA-256 fingerprint syntax (commit `99c32c7934892dece619e12c0d6d5368c15bb128`).
- Existing `HostArgumentTransactionCoordinator` remains unchanged; recovery is an optional capability and does not break current adapters.
- The recovery interface is not yet wired into Session invocation and no durable registry/idempotent Begin/Commit exists. The adapter must bind OperationID to the fingerprint and return `ErrHostArgumentTransactionFingerprintMismatch` on key reuse with a different request.
- The previous fingerprint helper's validation sentinel was corrected to the existing public `ErrInvalidHostArgumentLocation` sentinel; its regression test now uses `errors.Is` rather than string matching (fix commit `f411c0e9b4c7348f3c5ff0f6bec931cfd83ce891`, test commit `4f93f7c7f5403b82fb6e15370687adf6d33b7547`).
- No Go tests are claimed as executed; CI runner allocation has not yielded usable job steps/logs.


## 2026-12-07 continuation — operation registry and concurrent reservation

- Added `HostArgumentTransactionOperationRegistry` with atomic `Reserve`, exact-binding `Get`, and compare-and-transition `CompareAndTransition` operations.
- Added `MemoryHostArgumentTransactionOperationRegistry` as a mutex-protected process-local reference implementation. Same domain/ID/fingerprint reservations converge on one Prepared record; a different fingerprint is rejected. This implementation is explicitly non-durable and must not be used to claim crash recovery.
- Implemented a restrictive state graph: Prepared -> CommitDecided/Aborted/Unknown; CommitDecided -> Committed/Unknown; Unknown -> proven Committed/Aborted. Committed and Aborted are terminal. CAS prevents concurrent stale transitions from both succeeding.
- Added tests for idempotent reservation, fingerprint key-reuse rejection, state transition rules, Unknown reconciliation, 128-way concurrent reservation, and 64-way competing CAS transitions.
- Commits: registry implementation `868ca70e`; type-name correction `6e817369`; registry tests `e9673e93`; recovery protocol documentation `b5b0a1116ae1bdd8b7935a22f8132964943f2037`.
- No local Go compilation, gofmt, unit, race, or vet result is available. CI must be checked for actual runner execution; no test pass is claimed.
- Remaining: durable adapter implementation, operation registry + Host publication atomicity, invocation API wiring, idempotent Begin/Commit, and crash-injection conformance tests.


## 2026-12-07 continuation — registry hardening

- Hardened recovery request validation: direct conversions to `HostArgumentTransactionOperationID` must already be canonical (no leading/trailing whitespace); the constructor remains the normalization entry point. Added regression coverage for untrimmed IDs.
- Hardened the memory registry zero value so its first Reserve safely initializes storage without requiring the constructor.
- Result tokens are now accepted only when transitioning to Committed; once recorded, a different token cannot overwrite the original committed result. Added tests for zero-value use and token stability.
- Commits: canonical ID validation `996650d1`; validation test `eb4553b4`; registry hardening `860f95e6`; zero-value/token test `849ca9a6`.
- Registry core commits: implementation `868ca70e`, type-name correction `6e817369`, concurrency/state tests `e9673e93`, protocol docs `b5b0a111`.
- No local Go test or race-detector result is claimed. Durable persistence and invocation integration remain unimplemented.


## 2026-12-07 continuation — registry-backed recovery resolver

- Added `HostArgumentTransactionRegistryResolver`, which adapts any `HostArgumentTransactionOperationRegistry` to the read-only `HostArgumentTransactionRecovery` interface.
- Resolver checks nil dependencies, respects context cancellation, and performs exact domain/OperationID/Fingerprint lookup. It cannot execute VBA, begin transactions, stage, commit, or replay Host writes.
- Added tests for exact state resolution, missing records, canceled contexts, and nil registry construction.
- Updated recovery protocol status to distinguish implemented API primitives from still-unimplemented durable recovery; corrected the resolution example to use the typed OperationID.
- Commits: resolver `abdca794`; resolver tests `154115c8`; recovery docs `627e9e40081f6f0a2cfc1ffe3a6459e265eab02c`.
- Not yet wired into Session or automatically installed on coordinators. No durable registry, idempotent Begin/Commit, or crash-safe publication exists.
- No local Go test/race/vet execution is claimed; CI result must be checked separately.


## 2026-12-07 continuation — validated transaction operation request

- Added `HostArgumentTransactionOperationRequest` to bind a caller-supplied OperationID to coordinator/domain/operation kind, declared locations, canonical metadata, and a computed fingerprint.
- Added constructor, `Validate` (recomputes the fingerprint to detect post-construction mutation), `Reserve` (delegates exact ID/fingerprint reservation), and `Resolve` (uses read-only recovery capability).
- Added tests covering first reservation, duplicate reservation, resolver round-trip, and request mutation detection.
- Commits: request envelope `6949e5bc`; constructor validation correction `e32a29aa`; tests `c178c14c`; protocol docs `a051c4f5e1be04be330db6887a44a0632f389dc5`.
- This is still a preflight/reservation API, not invocation integration. It does not make Coordinator.Begin idempotent, does not execute VBA, and does not guarantee durable recovery when backed by the memory registry.
- No local Go test/gofmt/race/vet result is claimed.


## 2026-12-07 continuation — operation request validation hardening

- `HostArgumentTransactionOperationRequest.Resolve` now normalizes a nil context to `context.Background()`, matching the resolver's nil-context behavior.
- Added regression coverage that the request builder rejects an empty OperationID.
- Commits: nil-context handling `7ef41e73`; invalid-ID test `f365f496`.
- Latest observed workflow run `47713284495` completed with failure for both Go 1.23 jobs, but GitHub returned `steps: null` and no job log URLs. The failure cause is therefore unknown; no test pass is claimed.


## 2026-12-07 continuation — optional idempotent coordinator Begin

- Added `HostArgumentTransactionIdempotentCoordinator`, an opt-in extension that leaves the legacy `HostArgumentTransactionCoordinator` source-compatible while receiving the stable OperationID and request fingerprint on Begin.
- Added `HostArgumentTransactionBeginResult` with explicit state/handle rules: Prepared and CommitDecided carry an attached transaction; Committed, Aborted, and Unknown carry no handle.
- Added `HostArgumentTransactionOperationRequest.Begin`. It validates the request, checks coordinator identity, normalizes nil context, never falls back to legacy Begin, and rejects malformed coordinator responses.
- Added tests for forwarding the exact idempotency key, accepting an already-Committed response, rejecting missing transaction handles and coordinator identity mismatch, and containing identity callback panics.
- Commits: interface/helper `f4d908bd`; tests `34a5182f`; panic containment `ed5bd0b0`; identity canonicalization `9805f7a1`; panic regression `0a14c3e8`; protocol docs `a3a32a1a96531bbb891baaf8904f9da3ccf9e2b6`.
- This interface is not yet wired into Session/interpreter invocation. No automatic VBA replay is allowed. A production adapter must implement durable atomic reservation and publication; Memory registry is not durable.
- No local Go compilation, gofmt, unit, or race test is claimed.


## 2026-12-07 continuation — rejected transaction cleanup ownership transfer

- Reused the existing EvaluationContext teardown lifecycle rather than introducing a separate resource manager.
- Added `pendingTransactionCleanup` and `RetainHostArgumentTransactionCleanup`. Close retries rejected idempotent Begin handles after Host lease release and before class/object/environment teardown. Failed callbacks remain registered; successful callbacks are detached.
- Added `HostArgumentTransactionCleanupOwner` and `HostArgumentTransactionRejectedCleanupError.TransferCleanupTo`. A successful transfer disables caller-side RetryCleanup and routes retries through context Close; failed transfer leaves caller ownership unchanged.
- Added tests for successful transfer, repeated callback idempotency, manual retry rejection after transfer, failed transfer, context Close retry, late transfer after Close, and adoption during retryable teardown.
- Commits: context registry `d034aa4`, context field `aa3487a`, error transfer API `fbdaf02`, transfer tests `4624bf8`, context tests `a78a021`, panic guard `4184e9e` / `9445d40`, devlog `4f6c86f`, README `0f86214`.
- No local gofmt, unit tests, race detector, or vet run is claimed. Check the latest Actions job's runner assignment and executed steps before treating this as verified.
- Next: add direct integration coverage using a real EvaluationContext as the cleanup owner, then inspect API export surface and ensure close-time callbacks cannot be registered after teardown's transaction-cleanup pass has already completed.

- Follow-up integration regression `fb1b488` now exercises the public transaction request/error API against a real `internal/interpreter.EvaluationContext`: failed initial Close is adopted, context Close retries it, and repeated context Close does not re-close the handle. Devlog updated in `6bceffb`.
- CI follow-up for run `47724888970`: both Go 1.23 and Windows native Automation jobs report failure, but job steps are null and log downloads return `BlobNotFound` (404). No code-test result can be inferred; local Go commands were not run. Devlog records this limitation in `a33808f`.
- Lifecycle refinement: registration during active Close now returns `ErrEvaluationContextCloseReentrant` (distinct from a fully closed context), with a dedicated regression. EvaluationContext lifecycle methods are explicitly documented as serialized/non-goroutine-safe. Commits `5bef9f0` and `d6b5670`; devlog CI update `8c7ac15`.
- Latest Actions run `47725013983` still has both Go and Windows jobs failed with `steps: null`; no logs are available. Do not infer test failure or success; run the suite in a working Go runner.
- Added cleanup-callback panic retry coverage `TestEvaluationContextRetriesTransactionCleanupAfterCallbackPanic` (`eaf853d`); devlog update `22eb7a8`. Callback panics are converted to errors and the cleanup remains attached for the next context Close.
- Real EvaluationContext integration test strengthened in `9c8e9d4`: rejected transaction Close now fails during Begin and during the first context Close, succeeds on the second context Close, and is not closed again by a third idempotent Close. Devlog updated in `ae35fac`.
- Re-ran failed jobs for workflow `47725288360` on the integration-test commit; both jobs again failed with `steps: null` and logs unavailable (BlobNotFound). Devlog records this in `ddb3688`. Validation remains unresolved, not passed.
- Added root-package regression `TestHostArgumentTransactionRejectedCleanupCannotTransferToTwoOwners` in `fbe3c64`: once the first owner adopts a rejected transaction cleanup callback, a second owner is rejected and receives no callback. Documented in `b69f431`.
- Single-owner cleanup transfer regression added in `fbe3c64`; plan follow-up added in `2462d98`; status updated in `8af9dc9` and checklist denominator corrected in `91a2ea6`. Current registered task checklist: 1204/1965 (61.27%). CI run `47725554140` still failed both jobs with no step logs; failed jobs were re-run, but no successful execution evidence exists.

- Important production-path correction: interpreter Host ByRef transactions use internal/runtime.HostArgumentTransactionCoordinator. Failed/panicking Close handles are now retained by the owning EvaluationContext and retried during Close; partial Begin handles receive the same treatment without Rollback. Regressions: repeated Close failure/retry, Close panic retry, and partial Begin Close retry. Main commits: 22e2689d, c0bac36c, 415e4821, 950e4a24, e268c01a, 0378a972; docs: 2d478186, 7d0ab01d, c79715d6, 2d93de17.
- CI run 47726170412 still shows both Go 1.23 and Windows jobs failed with steps null; no local Go commands or successful test evidence. Checklist progress 1208/1970 = 61.32%.
- Follow-up test commit b11ed6a asserts terminal semantics are not replayed by cleanup: after the initial successful Commit, Close retries leave Commit=1 and Rollback=0. Devlog update ce5ad02. The test commit has no Actions run returned yet.
- Durable recovery boundary strengthened: HostArgumentTransactionOperationRequest.Resolve now checks cancellation before adapter entry, contains resolver panics, and validates the returned resolution's OperationID/fingerprint and state invariants. Prepared has no commit decision; CommitDecided/Committed require it; Aborted requires authoritative evidence and no decision; Unknown preserves the monotonic decision bit. Idempotent Begin shares the same validator. Tests cover valid/invalid states, mismatches, cancellation, and panic. Commits d6f47a9a, 8573b2ea, ca8d56cf, bc352dc1, 9c04c6b3, d1fca1c3; docs 0e8e5f59, 78c335dc, 9fc1e8f9, 0e68f6f4. CI run 47726899032 has both jobs failed with steps:null/logs unavailable; no local Go verification. Checklist 1211/1974 = 61.35%.

- Recoverable invocation identity now reaches the real interpreter Host ByRef path. New Session/EvaluationContext APIs require caller-supplied stable OperationID; metadata variants bind caller-provided canonical business-input metadata. Optional HostArgumentOperationCoordinator.BeginOperation receives the operation envelope; explicit API rejects unsupported underlying coordinators rather than falling back to legacy Begin. Fingerprint binds coordinator/domain/procedure/unique sorted Host locations/metadata; public ComputeHostArgumentInvocationFingerprint reconstructs the same fingerprint for restart recovery. Duplicate ID with different fingerprint returns ErrHostArgumentTransactionFingerprintMismatch; duplicate reservation returns ErrHostArgumentTransactionOperationAlreadyReserved and must resolve, not re-execute. Main code commits a7233401, 3ad81adc, 6b0d0f20, ebc2b863, d383a4a1, 89c7c73b, 9e75f9b3, e3b099dd, ef1e55e7, 40141486, f1e2dd64, f31fb71f, 4110f322, 9b80d2f5, 43fb5706; docs 00047a06, b835a32a, 18aae192, 9f453147.
- CI run 47727904048 (commit 4110f322) reports both Go 1.23 and Windows native Automation jobs failed. Steps are null; log downloads return BlobNotFound. No local Go commands; do not claim compile/test success. Checklist progress 1217/1981 = 61.43%.
- Follow-up commits: 3cc55d67 aligns procedure-name normalization between runtime and public fingerprint helper; d3b61dba tests that legacy-only coordinators are rejected by the recoverable invocation API without invoking legacy Begin. Latest CI run 47728261163 still reports both jobs failed with steps:null/logs unavailable; rerun requested. Status update 998f098c.- Recoverability contract tightened further: public HostArgumentOperationCoordinator now embeds HostArgumentTransactionRecovery, requiring BeginOperation and restart-time Resolve on the same coordinator capability. Public fixture updated (28376e9f, 3060095c); contract/devlog commits 3bb6150e, e4444171; status 01e739d3. CI run 47728431070 still reports both jobs failed with steps:null/logs unavailable.

- Recovery operation ID input hardening: `NewHostArgumentTransactionOperationID` now rejects values longer than 256 bytes and Unicode control characters after trimming, while preserving opaque caller-supplied IDs and the existing high-entropy responsibility. Regression coverage includes embedded newline, NUL, and over-limit values. Code/test commits: d4ef7ce4, 648df0b4, 7e091452. No local Go commands were run; the latest push has no Actions run returned yet, so formatting/compile/test status is unverified. Next: verify this change in Go 1.23 and Windows jobs, then audit recovery resolver idempotency and panic/cancellation behavior at the actual Session/EvaluationContext entry points.

- Recovery request/evidence validation follow-up: domain identities are now required to be trimmed, non-empty, control-character-free, and <=256 bytes. Aborted resolutions additionally require a bounded, trimmed, control-character-free evidence authority (<=256 bytes) and reference (<=1024 bytes), alongside the existing no-commit-decision invariant. Added domain/evidence text validation regressions; commits 6110dcba, 7fa2766e, 60b33c36. CI run 47729033797 for the preceding test commit failed both Go 1.23 and Windows jobs; GitHub exposed no step summaries/logs (steps:null). The newest correction commit has no Actions run returned yet. No local Go commands were executed; compilation and tests remain unverified.

## 2026-12-07 continuation — validate abort evidence at registry mutation boundary

- Closed a validation gap: the public resolution validator already rejected malformed abort evidence, but the Memory and WAL registry mutation methods previously trimmed evidence and persisted any remaining non-empty string. Both mutation paths now reject leading/trailing whitespace, Unicode control characters, empty values, and values beyond the authority/reference byte limits before changing state or appending a WAL record. File-backed registry inherits the Memory validation before its atomic snapshot write.
- Added Memory and WAL regressions for embedded newline, NUL, overlong authority/reference, and whitespace; tests assert invalid evidence leaves the operation in Unknown and does not mutate the registry.
- Preserved existing domain identity normalization: recovery validation now validates the trimmed domain rather than rejecting surrounding whitespace, matching registry key normalization and existing WAL API behavior (including Reserve with workbook padded by whitespace).
- Commits: domain compatibility 9a693c62; WAL mutation validation 1e82d943; WAL tests 3be3c706, 8141c89f, 620cf84b, 527d39c4; Memory mutation validation 8f66e78b; Memory tests 7c35f6aa, ab1a4c5f, 012af80f.
- No local Go formatting/compile/test/race/vet commands were run. The latest queried Actions run list has not returned a run for the newest commits. Earlier CI runs in this workstream reported both Go 1.23 and Windows jobs failed with steps:null; those records do not identify whether a runner executed tests. Validation remains pending.
- Next: audit file-backed snapshot decode/replay validation for the same evidence constraints, then add shared conformance cases across Memory, File, and WAL implementations and check CI job logs/runner assignment before claiming verification.


## 2026-12-07 continuation — persisted registry evidence validation

- Extended `ValidateHostArgumentTransactionRegistryRecord` so file snapshots and storage-neutral records reject abort evidence containing control characters or exceeding the 256-byte authority / 1024-byte reference bounds. Existing normalization and complete-pair rules remain intact; the existing Unknown-with-complete-evidence representation remains supported.
- Added persisted-record regression cases for newline injection and oversized references. Together with the preceding Memory/WAL mutation tests, invalid evidence is now rejected at public resolution validation, in-memory mutation, WAL append, and durable record decode/replay boundaries.
- Commits: `382fd4e3` persistence validator; `06f02241` persistence regressions.
- CI run `47729505539` completed with both Go 1.23 and Windows Native Automation jobs marked failure, but GitHub returned `steps:null` and no job logs. This does not establish that Go commands executed. No local Go formatting, compile, test, race, or vet result is claimed.
- Next: retrieve workflow job logs/runner metadata if available; add equivalent malformed-snapshot fixtures to File registry tests and a shared registry conformance suite. Continue treating crash-safe Host publication as unimplemented until an adapter proves atomic coupling of staged payload, publication, and durable Committed state.


## 2026-12-07 continuation — registry conformance and file snapshot corruption cases

- Added `TestFileHostArgumentTransactionRegistryRejectsMalformedAbortEvidenceSnapshots`: file-backed registry open/replay now has explicit regression coverage for newline-bearing abort authority and oversized abort reference. The tests serialize intentionally invalid records into a snapshot and assert startup rejects them as `ErrHostArgumentTransactionRecordCorrupt`.
- Added `TestHostArgumentTransactionRegistryConformance`, a shared contract suite run against Memory, File, and WAL implementations. It checks normalized domain identity, initial and repeated Reserve semantics, fingerprint binding, valid compare-and-swap conflict behavior, Prepared -> Unknown, evidence-backed Unknown -> Aborted, duplicate abort rejection, and read-after-transition consistency. Implementation-specific durability/restart/corruption cases remain separate.
- Commits: File snapshot regression `ca63c349`; conformance suite `c3e753f6`; import normalization `23f85ae9`; corrected CAS conflict assertion `b5dafbc5`.
- Latest queried Actions run `47729789816` completed as failure for both Go 1.23 test and Windows native Automation jobs. GitHub returned `steps:null` and null log URLs; attempts to fetch job logs returned an expired/missing blob. Thus no evidence that test steps executed, and no local Go toolchain test result is available. Do not label these failures as code regressions or claim tests passed.
- Next: inspect workflow configuration and runner availability; where feasible run `gofmt`, `go test ./...`, and `go test -race ./...` in a real checkout. Then extend conformance to monotonic CommitDecided/Unknown behavior and add crash/reopen tests for each durable backend. Do not claim cross-process safety for File/WAL registries; both currently document process-local coordination only.


## 2026-12-07 continuation — shared conformance suite finalization

- Finalized and gofmt-normalized the new shared `TestHostArgumentTransactionRegistryConformance` source. It runs the same Reserve/fingerprint/CAS/Unknown/Aborted/idempotency/read-back contract against Memory, File, and WAL registries.
- Corrected the stale compare-and-swap test to use a valid CommitDecided -> Committed transition with an expected state that does not match the current Prepared record. This ensures the test specifically exercises CAS conflict without accidentally advancing the state.
- Formatted the File snapshot regression test and normalized imports. Commits: `a5439ba3` (conformance formatting), `e5ce9d01` (snapshot test formatting), `d38e1f96` (CAS assertion correction).
- CI workflow `.github/workflows/ci.yml` confirms the Linux job runs gofmt, `go test -cover`, `go test -race`, and `go vet`; Windows runs gofmt, tests, and vet. The latest run inspected before these final commits (`47729789816`) exposed no step summaries/logs or artifacts; job log download returned a missing/expired blob. No local repository checkout was available for running Go commands, so formatting/compile/test status remains unverified despite formatting the newly added suite source.


## 2026-12-07 continuation — irreversible commit decision conformance and restart recovery

- Extended the shared Memory/File/WAL registry conformance suite with a second operation path: Prepared -> CommitDecided -> Unknown, assert `CommitDecisionRecorded` remains true, reject evidence-backed Unknown -> Aborted, verify the rejected attempt does not mutate the record, then allow Unknown -> Committed with a result token and reject replacement of that token.
- Added durable restart regressions for both File and WAL registries. Each test persists CommitDecided -> Unknown, closes/reopens (File by opening a second instance against the same snapshot; WAL by closing and reopening the journal), verifies the irreversible marker survived, rejects abort after restart, and successfully completes the operation as Committed.
- Commits: shared conformance `278c3151`; WAL restart test `b01b6f00`; File restart test `2bb0f0b8`; formatting commits `28fbd822`, `ffd7b686`.
- Latest Actions run `47730351434` for the WAL restart test commit reports both Go 1.23 and Windows Automation jobs as failure, but GitHub exposes `steps:null` and no job log URLs. No local Go toolchain test was run. Treat formatting/compile/test/race/vet as unverified, not passed; the available CI response does not establish that test commands executed.
- Next: inspect WAL compact-checkpoint baseline validation for equivalent monotonic commit-decision restart guarantees, add fault injection around File write-sync-rename and parent-directory sync, and obtain a functioning Actions runner before treating any test result as verified. Cross-process locking and atomic coupling with external Host publication remain explicitly unsupported.


## 2026-12-07 continuation — compact checkpoint commit-decision recovery

- Added `TestHostArgumentTransactionRegistryWALCompactCheckpointPreservesCommitDecisionAcrossRestart` in `host_argument_transaction_registry_wal_compact_checkpoint_test.go`.
- The regression drives the actual WAL-backed operation registry through Prepared -> CommitDecided -> Unknown, enables the existing gated compact-checkpoint path, compacts the journal, closes/reopens, verifies the compact baseline retains `CommitDecisionRecorded`, rejects evidence-backed Unknown -> Aborted, completes Unknown -> Committed, closes/reopens again, and verifies the committed result is replayed from the compact snapshot plus WAL tail.
- Also normalized the compact-checkpoint test import block. Commits: `dca6e1c2` (test), `09eb2fe8` (imports).
- CI run `47730624854` for the test commit reports failure, but job logs/steps remain unavailable in the GitHub tool response. The later import-only commit has no associated run returned by the commit workflow lookup. No local full checkout is available; no compile/test/race/vet pass is claimed.
- This adds coverage for Snapshot v2 compact baseline -> restart -> appended tail. Compact checkpoint remains explicitly gated by `compactCheckpointEnabled`; this test exercises the gated path internally and does not change the public default gate. Next work: audit compact snapshot metadata validation and fault-inject publication/rename/directory-sync/truncation boundaries, then resolve the unavailable CI runner diagnostics.


- Follow-up fault-injection coverage added for Snapshot v2 `CompactCheckpoint`: publication failure must leave the full WAL history readable and permit retry; truncation failure must poison the current instance, then reopening must recover the already-published compact snapshot and expose current records while correctly reporting that complete history is unavailable. Commit: `cf5a62dc`. The commit workflow lookup returned no run, so these new tests remain unexecuted/unverified.


## 2026-12-07 continuation — atomic snapshot publication failure boundaries

- Refactored `writeAtomicWALSnapshot` through an internal `hostArgumentTransactionWALSnapshotFileOps` seam. The production defaults preserve the original sequence: create temp -> chmod -> write -> file Sync -> close -> rename -> directory Sync. The seam is private and exists for deterministic fault injection; public APIs are unchanged.
- Hardened temp cleanup so failures before rename attempt to close and remove the temp file. A directory-sync error occurs after rename, so the new snapshot may already be visible; the helper reports the error and deliberately does not roll back. Checkpoint therefore must not truncate WAL after this error.
- Added `TestWriteAtomicWALSnapshotFailureBoundaries` for chmod, write, file-sync, close, rename, and directory-sync failures. It verifies the prior snapshot remains intact before rename, the new snapshot is visible after a directory-sync failure, and no temp file is leaked.
- Added `TestWALCheckpointDirectorySyncFailureDoesNotTruncateJournal`: inject directory-sync failure after rename, assert WAL remains nonempty, then reopen the snapshot/WAL overlap and verify the original record is recovered exactly once.
- Commits: `ff41d0d0` (injectable stages), `cdee3b83` (cleanup hardening), `029f6e8a` (fault-boundary tests).
- Workflow lookup for `029f6e8a` returned no run. No local full checkout or Go test execution is available; gofmt/compile/test/race/vet remain unverified. The helper now has explicit failure boundaries, but platform-specific directory durability still depends on the existing Unix implementation and documented non-Unix no-op fallback.


## 2026-12-07 continuation — compact snapshot same-boundary metadata integrity

- Tightened `ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload`: when `PreviousSequence == Baseline.LastSequence`, the checkpoint represents an empty extension. In addition to requiring identical prefix digests, it now requires `PreviousBaseline` to be structurally identical to `Baseline`. Previously two independently valid but different baselines could claim the same sequence and digest boundary.
- Added `TestValidateHostArgumentTransactionRegistryWALSnapshotV2RejectsChangedBaselineAtSameBoundary`, which substitutes a different but valid operation record in `PreviousBaseline` and expects `ErrHostArgumentTransactionWALCorrupt`.
- Commits: `08d1a810` (same-boundary metadata validation), `b27df270` (regression test).
- This is a structural consistency check, not cryptographic authentication: the snapshot checksum and prefix digest detect accidental corruption and overlap inconsistency, not a malicious party able to rewrite the snapshot and recompute checksums.
- No local full checkout is available; compile, gofmt, unit tests, race, and vet remain unverified.


## 2026-12-07 continuation — reject WAL tail sequence wraparound

- Found an integer-boundary gap in `ValidateHostArgumentTransactionRegistryWALTail`: after accepting a tail entry at sequence `math.MaxUint64`, the expected sequence increment could wrap to zero, allowing a following sequence-zero entry to match. This is not reachable in ordinary files but must be rejected as corrupt input.
- Added a pre-increment exhaustion guard: if the maximum sequence appears before the final tail entry, validation returns `ErrHostArgumentTransactionWALCorrupt`.
- Added `TestValidateHostArgumentTransactionRegistryWALTailRejectsSequenceWraparound`, using a baseline at `MaxUint64-1` and tail entries at `MaxUint64` and zero.
- Commits: `a3f70bd5` (guard), `2c176634` (regression test).
- No full local checkout; compile, gofmt, unit tests, race, and vet remain unverified.


## 2026-12-07 continuation — canonical WAL digest encoding

- Audited Snapshot V2 digest validation and found an encoding inconsistency: hex.DecodeString accepts uppercase and lowercase hex, but digest equality and emitted digest values use the canonical lowercase form produced by hex.EncodeToString. This allowed multiple textual encodings of the same digest to pass some validation paths while failing later boundary comparisons.
- Updated all six prior/prefix digest decode sites in host_argument_transaction_registry_wal_digest.go to require round-trip canonical lowercase encoding (hex.EncodeToString(decoded) == input).
- Added TestHostArgumentTransactionWALPrefixDigestRejectsNonCanonicalHex to cover both incremental digest extension and Snapshot V2 payload validation.
- Commits: d2eb09da (canonical validation), 774d5f17 (regression test).
- No full local checkout; compile, gofmt, unit tests, race, and vet remain unverified.


## 2026-12-07 continuation — WAL recovery boundary audit

- Re-read the current WAL append/replay path and Snapshot V2 compact-checkpoint publication path against the latest handoff, rather than repeating the already-landed digest/sequence guards.
- Confirmed the key crash ordering: Snapshot V2 publication (including parent-directory sync) must complete before WAL truncation; any publication error must leave the old WAL history intact because a post-rename directory-sync failure can mean the new snapshot is visible but not durably named. A truncation or WAL-sync failure after publication must poison the live instance and require reopen, where snapshot/WAL overlap recovery decides the authoritative state.
- Confirmed that the public compact-checkpoint gate remains intentionally closed pending supported-platform execution; tests exercising the internal enabled path are not evidence that the feature is ready for general use.
- Verification limitation remains unchanged: latest commit `59ba4a7` has no trustworthy local test run in this environment, and earlier Actions responses frequently had unassigned runners/empty steps. Do not report compile, gofmt, unit, race, or vet as passed without executed logs.
- Next implementation batch: inspect and harden Snapshot V2 load/replay against malformed-but-checksummed snapshot JSON, duplicate/unknown fields, trailing JSON values, baseline record ordering/duplication, and snapshot/WAL overlap corruption. Add table-driven corruption tests at the decode, validation, overlap, and restart boundaries; preserve the distinction between recoverable incomplete WAL tail and complete corrupt frames.

## 2026-12-07 continuation — canonical WAL baseline ordering

- Hardened `ValidateHostArgumentTransactionRegistryWALTail` so compact baselines must preserve the canonical ordering emitted by `BuildHostArgumentTransactionRegistryWALBaseline`: ascending `DomainIdentity`, then ascending `OperationID`. Duplicate operation keys remain rejected, and ordering validation is linear in the number of baseline records.
- Added `TestValidateHostArgumentTransactionRegistryWALBaselineRejectsNonCanonicalRecordOrder`, which accepts the builder-produced baseline and rejects a reordered equivalent baseline as WAL corruption.
- Commits: validator `f6bf069f`; regression test `32076b0e` (initial implementation was immediately optimized from a map scan to a linear previous-key check in `f6bf069f`).
- This prevents multiple serialized representations of the same compact state from being accepted, improving deterministic snapshot validation and reviewability. It is structural canonicalization, not cryptographic authentication.
- No local checkout or Go test execution is available; gofmt, compile, unit tests, race, and vet remain unverified. The public compact-checkpoint gate remains closed pending supported-platform execution.

## 2026-12-07 continuation — reject duplicate snapshot JSON keys

- Audited the existing Snapshot V1/V2 decode path and confirmed it already rejects unknown fields and trailing JSON values; compact WAL overlap recovery and baseline consistency also already have dedicated tests.
- Closed a remaining parser ambiguity: Go's standard `encoding/json` decoder accepts duplicate object keys and silently keeps the later value. A valid CRC therefore did not guarantee a unique JSON interpretation.
- Added a recursive token-level duplicate-key scan to `decodeSingleWALSnapshotJSON`. It checks every object at every nesting depth, including objects inside arrays, before the existing typed decoder applies `DisallowUnknownFields` and single-value checks.
- Added regression coverage for duplicate envelope fields, nested payload fields, duplicate keys inside array elements, and a valid nested object.
- Commits: implementation `d3d5be5a`; tests `d135c77c`.
- Verification: no local Go toolchain execution was performed. GitHub Actions runner step logs have been unavailable in prior runs; compile, gofmt, unit, race, and vet are not claimed as passing. Compact checkpoint remains fail-closed by default.


## 2026-12-07 continuation — strict JSON parity for compact WAL replay

- Follow-up audit found Snapshot V2 compact WAL overlap replay still used a separate `json.Decoder` path. It rejected unknown fields and trailing values, but did not reject duplicate object keys, bypassing the strict duplicate-key scanner added to snapshot decoding.
- Replaced that decoder with `decodeSingleWALSnapshotJSON`, so compact WAL replay now applies the same recursive duplicate-key, unknown-field, and single-value rules as snapshot envelopes and payloads.
- Added a regression test that constructs a complete WAL frame with a valid CRC32 but a duplicated `version` key, then verifies compact replay rejects it as WAL corruption.
- Commits: replay hardening `3a37ea61`; regression test `483c69d6`; assertion strengthening `4fc8b956`.
- Verification remains outstanding: no local Go compile/test run. Do not infer CI success without runner step logs. Compact checkpoint remains disabled by default.


## 2026-12-07 continuation — strict JSON parity for ordinary WAL replay

- Extended the strict single-value JSON decoder to the ordinary (non-Snapshot-V2) WAL replay path. The previous hardening covered snapshot payloads and compact WAL overlap replay, but the legacy/full-history replay branch still used a direct `json.Decoder` and therefore accepted duplicate object keys.
- Added a regression that writes a complete, CRC32-valid ordinary WAL frame containing duplicate `version` keys and asserts opening/replay rejects it.
- Commits: normal replay decoder hardening `21a429b9`; regression test `7cd5eacc`.
- All three persisted JSON entry points now share the same strict rules: Snapshot decode, ordinary WAL replay, and Snapshot-V2 compact WAL replay.
- No local Go compile/test/gofmt/race/vet execution is available in this environment. Do not treat the source changes as verified until a runner produces usable logs. Compact checkpoint remains disabled by default.


## 2026-12-07 continuation — require object roots in persisted WAL JSON

- A further strict-decoder audit found that Go's `encoding/json` accepts JSON `null` when decoding into a struct and leaves the destination at its zero value. In the Snapshot V2 payload path, a checksummed literal `null` could therefore decode as an empty zero-value baseline and pass structural validation, despite the persisted schema being an object.
- Updated the shared token scanner to require a top-level JSON object before recursively checking duplicate keys. This applies consistently to snapshot envelopes/payloads and both ordinary and compact WAL events.
- Added regression cases for `null`, arrays, numbers, and strings as root values. Also corrected the duplicate-key test literals to contain actual JSON quotes (not escaped quote characters inside raw Go strings).
- Commits: object-root guard `a93fe75a`; non-object root tests `33bca26c`; duplicate-key test literal corrections `c6941016` and `4b1ad111`.
- Verification remains outstanding: no local Go toolchain execution. GitHub Actions responses still lack step logs; compile, gofmt, unit, race, and vet are not claimed as passing. Compact checkpoint remains disabled by default.


## 2026-12-07 continuation — bound persisted WAL JSON nesting

- The recursive duplicate-key scanner had no explicit depth bound. Although the standard JSON decoder has its own nesting checks, the custom recursive walk should enforce a smaller, intentional resource bound before descending further.
- Added `hostArgumentTransactionRegistryWALJSONMaxDepth = 256`; the scanner rejects deeper object/array nesting before recursive descent. This applies uniformly to snapshot envelopes, snapshot payloads, ordinary WAL events, and compact WAL events through the shared decoder.
- Added boundary regression coverage: a root object with 255 nested arrays (depth 256) is accepted by the structural scanner; 256 nested arrays (depth 257) is rejected.
- Commits: depth guard `0b519be5`; boundary test `ffaacef5`.
- No local Go toolchain verification is available in this session. Do not claim gofmt, compilation, unit, race, or vet success until CI has assigned runners and exposed executed steps.


## 2026-12-07 continuation — WAL JSON scanner recursion and replaced-path guard

- Fixed a compile error introduced by the JSON nesting-depth hardening: the array branch still called `scanWALSnapshotJSONValue` with the old two-argument signature. Both object and array recursion now pass `depth+1`. A source-wide call-site inspection confirms all invocations use the three-argument signature. This compile issue is a likely explanation for recent Go CI failures, but cannot be confirmed without job logs.
- Hardened refresh against an open-file/path split-brain condition. `refreshFromDiskIfChanged` now compares the opened WAL descriptor's FileInfo with `os.Stat(w.path)` using `os.SameFile`. If the pathname has been atomically replaced while this handle still references the old inode, refresh returns `ErrHostArgumentTransactionWALPathReplaced`; normal Entries/Append callers poison the stale handle rather than silently reading or writing an unlinked file.
- Added lifecycle regression coverage: replace the pathname while the WAL handle remains open, require Entries to report the replacement sentinel, and require subsequent Append to reject the poisoned handle.
- Commits: recursion compile fix `eee8a343`; path replacement guard `1a39fa3b`; lifecycle test `6d965972`.
- Verification is still pending: no local Go toolchain. Recent CI jobs expose no step logs; re-run CI after this fix and inspect executed steps before claiming tests pass. Cross-process concurrent writers remain unsupported.


- Follow-up boundary review: the depth guard now checks depth only for container delimiters, not scalar leaf tokens. This makes the documented limit mean exactly 256 nested object/array containers; a scalar value immediately inside the deepest allowed container remains valid. Commit `a668e6a8`.


- Platform review of the path-replacement regression: renaming an open file is not supported by Windows' usual file-sharing semantics, so the test now skips on Windows while remaining active on Unix-like systems. Commit `c71f43d5`.
- Attempted to retrieve the failed Go 1.23 workflow job logs for run `47732915464`; GitHub returned BlobNotFound for the temporary log artifact. The run's job metadata still reports failure but provides no step details. No local Go toolchain is available in this session, so formatting/compile/test/race/vet remain unverified.


## 2026-12-07 continuation — validate WAL history before repairing torn tails

- Found a recovery-ordering defect in ordinary WAL replay: when a short header or incomplete final frame was encountered, replay immediately truncated the file and returned, bypassing the final full-history semantic validation. A WAL containing a checksum-valid but illegal complete transition before a torn tail could therefore be accepted after tail repair.
- Ordinary replay now records the candidate repair offset, stops parsing, validates the entire recovered history, and only then truncates/syncs the incomplete tail. A semantic corruption leaves the original WAL bytes untouched.
- Applied the same deferred-repair discipline to Compact Snapshot V2 replay. It now validates overlap, digest/baseline transitions, and the post-baseline tail before performing any tail truncation; in-memory projection is assigned only after validation and repair succeed.
- Added regression tests for both ordinary and compact replay: a valid-CRC illegal Prepared -> Committed transition followed by a two-byte torn tail must fail as WAL corruption and leave the WAL byte-for-byte unchanged.
- Commits: ordinary replay fix `d9555370`; compact replay fix `ece7d2b6`; ordinary regression test `52ab0187`; compact regression test `b8a8367d`.
- CI run `47733283199` reports Linux Go 1.23 and Windows native Automation jobs as failures, but both job records have no steps/log URLs; fetching job logs returns BlobNotFound. No local Go toolchain is available, so gofmt, compile, tests, race, and vet remain unverified. Do not interpret this CI result as a test assertion failure without logs.


- Additional failed-refresh isolation fix: `refreshFromDiskIfChanged` now clears `loaded` before resetting/loading snapshot and replaying. If replay fails after applying one or more valid frames to in-memory projections, the old disk fingerprint can no longer cause the next read to skip reload and expose that partial projection.
- Added a regression test that starts from a one-entry WAL, externally changes it to contain a valid sequence-2 frame followed by a bad-CRC sequence-3 frame, triggers a failed refresh, restores the exact original bytes and cached modification time, and verifies the next read reloads only the original sequence-1 state.
- Commits: failed-refresh cache invalidation `39f93e56`; regression test `2758ce9f`.
- CI run `47733283199` for the earlier tail-repair regression commits reports both Linux and Windows jobs failed, but the job records have no steps and downloading logs returns BlobNotFound. The later cache-invalidation commits have not produced a visible workflow run yet. No local Go toolchain is available; no compile or test pass is claimed.


## 2026-12-07 continuation — staged WAL recovery

- Refactored `refreshFromDiskIfChanged` to build a temporary recovery receiver sharing only the WAL path/file and path lock. Snapshot loading, ordinary replay, compact replay, current-record projection construction, and disk fingerprint capture now happen on the staged receiver.
- The live WAL receiver's entries, current-record map, sequence, snapshot mode/payload, history-availability flag, and loaded disk fingerprint are copied only after the entire staged recovery succeeds. A failed snapshot decode or replay therefore cannot partially mutate the live in-memory state.
- Tail repair remains a disk-side operation and occurs only after complete history validation. If tail truncation or its sync fails, staged state is discarded and the public operation continues to poison the live handle.
- Updated the failed-refresh regression to call the internal refresh under the normal lock order. This deliberately bypasses the public API's poison-on-error wrapper so the test can restore the prior disk generation and prove a subsequent successful staged refresh installs only the original state.
- Commits: staged recovery implementation `12712dfb`; regression adjustment `44f8ffcf`.
- Validation remains pending: no local Go toolchain is available. The earlier CI run's job logs were unavailable (BlobNotFound); the staged-recovery commits do not yet have a visible workflow run.


- Follow-up review found ordinary `Checkpoint` ignored `rememberDiskState` errors after publishing the snapshot and truncating/syncing the WAL. It now poisons the live handle and returns a wrapped error instead of reporting checkpoint success with an unknown cached disk fingerprint.
- Commits: deep-equality test portability correction `b2876fc3`; checkpoint disk-state error propagation `3a03ec2a`.
- Compact checkpoint already propagated this error and poisoned the handle; no change was needed there.


## 2026-12-07 continuation — poison WAL after append disk-state capture failure

- Follow-up audit found Append still discarded rememberDiskState errors after writing and syncing a frame. The durable record could be present while the handle retained an unknown cached file fingerprint, allowing a later refresh to make incorrect assumptions.
- Append now returns a wrapped disk-state recording error and poisons the live handle when post-sync fingerprint capture fails. The frame may already be durable, so callers must reopen and inspect recovery rather than retrying on the same handle.
- Added an injectable disk-state capture seam and a regression test proving: the first append reports the injected error, subsequent appends are rejected as poisoned, and reopening recovers exactly the durable record.
- Validation remains pending: no local Go toolchain is available; do not claim formatting, compilation, unit, race, or vet success until CI exposes executed steps.


- Extended the Append failure regression to continue appending after reopen, asserting sequence continuity and a legal Prepared → CommitDecided transition rather than only checking that the first durable frame can be read.


## 2026-12-07 continuation — WAL registry compare-and-transition race

- Added a two-instance concurrency regression in which two independent registry handles race to advance the same Prepared operation to different legal next states (CommitDecided versus Unknown).
- The test requires exactly one successful transition, requires the losing writer to receive ErrHostArgumentTransactionStateConflict, and verifies both already-open registry instances converge on the single persisted winner.
- This exercises the registry-level shared-path read/modify/write lock and the WAL append refresh together, rather than only testing unique sequence allocation.
- CI and local Go validation are pending; no formatting, compilation, race, or test pass is claimed.


- Added a two-registry compare-and-transition race test: two handles concurrently attempt Prepared → CommitDecided and Prepared → Unknown for the same operation. It asserts exactly one winner, a state-conflict error for the loser, and convergence of both open instances on the persisted winner.
- Commits: race regression b061cabd; import correction a0275701.
- CI run 47734293705 reports Linux and Windows jobs failed, but GitHub returned no step records and no job log URLs. Treat this as unclassified infrastructure/runner failure, not evidence of a source test failure. Local Go execution is not available in this session; formatting, compilation, tests, race, and vet remain unverified.


## 2026-12-07 continuation — checkpoint post-publication failure window

- Added a fault-injection regression for the important boundary where an atomic snapshot rename has succeeded but the publication callback reports a subsequent directory-sync failure.
- The test verifies Checkpoint returns the injected error without truncating the WAL, the still-open handle refreshes and validates the newly published snapshot against the complete overlapping WAL, and a newly opened handle recovers the same record.
- This specifically exercises the snapshot-visible/WAL-not-yet-truncated crash window; it does not claim to emulate actual power-loss durability semantics on every filesystem.
- Commit: `9ed461cf`.
- CI/local Go validation remains pending; no test or formatting pass is claimed.


## 2026-12-07 continuation — Compact Snapshot V2 post-publication failure

- Added a fault-injection regression for CompactCheckpoint where Snapshot V2 is atomically renamed into place but the subsequent directory sync reports an error.
- The test asserts the original WAL bytes remain unchanged (no premature truncation), the still-open handle retains readable full history through snapshot/WAL overlap, and a fresh handle reconstructs the compact baseline correctly.
- The reopened handle correctly reports historical enumeration unavailable after loading Snapshot V2, while CurrentRecords returns the recovered operation state.
- Commit: 97789d8d.
- CI/local Go validation is pending; no gofmt, compilation, unit-test, race, or vet success is claimed.

## 2026-12-07 continuation — mixed concurrent append and compact checkpoint

- Added a mixed-concurrency regression using two independently opened WAL handles. Two writers append 12 unique Prepared operations each while a third goroutine repeatedly runs eight CompactCheckpoint cycles through one of the handles.
- The test verifies both open handles converge on all 24 operations, a fresh handle recovers all 24 after the concurrent compactions, and the next append receives sequence 25.
- Test records are constructed before launching goroutines so test-helper failures do not occur inside worker goroutines; the start barrier aligns the append and compaction workloads.
- Commits: initial test `541793a6`; deterministic setup refinement `9a4e1bcc`.
- Validation remains pending. No local gofmt, compilation, unit, race, or vet result is claimed. This regression is especially intended for later `go test -race`; in-process path locking is covered, while cross-process writers remain explicitly unsupported.

## 2026-12-07 continuation — poison the handle after partial compact truncation

- Strengthened `TestHostArgumentTransactionRegistryWALCompactCheckpointPartialTruncateFailureRecovers`: after the injected truncate callback shortens the WAL and returns an error, the same live handle must reject a subsequent Append with `ErrHostArgumentTransactionWALPoisoned`.
- This verifies the uncertain on-disk state cannot be followed by a write from a stale in-memory projection; recovery remains an explicit close/reopen operation, and the existing test continues to verify restart recovery.
- Commit: `73f563d6`.
- Validation remains unverified pending usable CI logs or a local Go test run.


## 2026-12-07 continuation — ordinary checkpoint partial-truncate fault

- Added `TestHostArgumentTransactionRegistryWALCheckpointPartialTruncateFailurePoisonsHandleAndRecovers`, mirroring the compact-checkpoint failure boundary for the history-preserving checkpoint path.
- The injected truncate callback removes one complete WAL frame and then returns an error after the full-history snapshot has been published. The test requires the live handle to reject further Append calls with `ErrHostArgumentTransactionWALPoisoned`.
- After closing and reopening, the test verifies the snapshot plus overlapping WAL prefix reconstruct both original history entries and that the next append resumes at sequence 3.
- Commit: `7d43a6a8`.
- Validation remains unverified: no local Go execution and no usable GitHub Actions job logs are available in this session.


## 2026-12-07 continuation — ordinary checkpoint publication and sync fault matrix

- Added `TestHostArgumentTransactionRegistryWALCheckpointPublishFailureIsRetryable`: a pre-publication failure must leave WAL bytes and readable history unchanged, and the same handle must be able to retry successfully once the injected publisher is removed.
- Added `TestHostArgumentTransactionRegistryWALCheckpointSyncFailurePoisonsHandleAndRecovers`: after the snapshot is published and WAL truncation has occurred, an injected WAL sync failure poisons the live handle; reopening must recover both snapshot entries and continue at sequence 3.
- These cases complement the existing ordinary-checkpoint partial-truncate and post-rename directory-sync tests, distinguishing retryable pre-publication failures from uncertain post-publication/truncation failures.
- Commits: sync failure regression `e2727942`; publication retry regression `41290e04`.
- Validation remains pending. The repository's Actions jobs have repeatedly returned failure without readable step summaries or downloadable logs; no local Go toolchain is available here. Do not claim tests pass until independently executed.


## 2026-12-07 continuation — Select Case Else clause validation

- Returned to VBA language compatibility work and tightened parser validation for `Select Case`.
- The parser now reports `PAR137` when a Select block contains more than one `Case Else`, and `PAR138` when any Case clause follows a `Case Else`. The parser still constructs the Select AST to preserve recovery and editor diagnostics.
- Added table-driven parser regressions for duplicate Else and ordinary Case after Else.
- Commits: parser validation `45140cd8`; regression tests `927f2e42`.
- Validation pending; no local Go test run is available. Check CI job logs before attributing any failure to the source.

- Latest continuation correction: after a yielded element assignment succeeds on `Resume`, explicitly call `runRemaining` so enumeration continues. Commit `ca7d05d7`.


## 2026-12-07 continuation — Reentrant clone cleanup and panic-safe retry

- Follow-up inspection of the Environment teardown queues found that pending clone rollback handles still used an in-place `[:0]` drain. A Host Release callback could register another handle while the old batch was being processed, allowing the new obligation to be overwritten or discarded.
- Environment and variable pending-clone drains now detach their batches and prepend failed older entries ahead of reentrant registrations. Interpreter retries also contain Host panics as retryable errors.
- Runtime `PendingObjectReferenceCleanup.Retry` now restores its entire detached batch and clears `retrying` before re-propagating a Release panic; closed leaf states make replay of completed releases idempotent.
- Regression coverage: `TestEnvironmentClosePreservesReentrantPendingCloneCleanup` and `TestPendingObjectReferenceCleanupRetryRestoresBatchAfterPanic`.
- Commits: `bbc2a6e0`, `fa260949`, `4b072f6a`, `91cf4712`; status/plan commits `ba37bc67` and `c92f71eb`.
- Validation remains pending; no local `gofmt`, `go test`, race, or vet success is claimed.


## 2026-12-07 continuation — Variable object cleanup queue reentrancy

- A further pass found the same reentrancy hazard in `variable.pendingObjectCleanup` and `Environment.lvalueCleanup`: their live slices could be appended from a Host Release callback while the old batch was draining, then overwritten at commit.
- Both queues now detach their active batch and prepend failed old entries ahead of new registrations. Environment-owned variable release and variable pending-object retry also use the existing panic-safe close wrapper.
- Added `TestVariableRetryObjectCleanupPreservesReentrantRegistration` covering a failed outer release that registers a second owned Variant; both obligations survive and are released on the next pass.
- Commits: `8ea2eb40` (implementation), `88b2284f` (regression).
- CI run 13068 has failed Linux and Windows jobs, but its log artifacts return BlobNotFound. Treat validation as unknown; do not claim tests passed or infer the failure cause.


## 2026-12-07 continuation — Nested Variant cleanup panic recovery

- Inspection of `internal/runtime/variant.go` found another detached-batch hazard: `objectReferenceCleanupState.drainPending` set `draining=true` and detached `pending`, but a panic during nested Release skipped queue restoration and left `draining` stuck.
- Added panic recovery that restores the complete original batch before re-panicking, clears `draining`, and preserves obligations registered reentrantly during the callback. Successfully closed leaves are safe to revisit due to their per-leaf close state.
- Added `TestVariantCleanupStateRestoresDetachedBatchAfterReleasePanic` covering propagation, restoration, retry, and idempotency.
- Commits: `fc3903c1` (runtime fix), `2e0ecd56` (test).
- Workflow lookup returned no run for the test commit yet. Do not claim validation has passed; run focused runtime tests and the complete CI matrix next.


## 2026-12-07 continuation — Deterministic UDT ownership acquisition

- `cloneOwnedObjectReferences` previously ranged over `value.Fields()` (a Go map) and acquired nested UDT object references in randomized order. Cleanup already sorted field names descending, so it could not reliably be the reverse of actual acquisition.
- Changed UDT clone to sort field names ascending before recursively retaining each field. The existing descending-name cleanup is now the strict reverse order. This also makes transaction rollback deterministic after a later field fails to clone.
- Extended `TestCloseOwnedObjectReferencesUsesDeterministicReverseUDTFieldOrder` to assert `Alpha, Bravo, Charlie` acquisition followed by `Charlie, Bravo, Alpha` release.
- Commits: `ea245aca` (runtime fix), `3a8b3f41` (regression).
- CI run 13078 completed with both jobs marked failed, but the API exposes no steps or logs. Treat verification as unknown and do not claim tests passed.


## 2026-12-07 continuation — Nested UDT panic retry regression

- Added `internal/runtime/udt_object_cleanup_panic_retry_test.go` with `TestCloseOwnedObjectReferencesRetriesNestedUDTAfterFieldReleasePanic`.
- The test makes the first release of the highest-sorted UDT field panic. It checks that the panic propagates, lower-sorted siblings have not yet been released, retry completes all releases, successful leaves are not double-released, and another close is idempotent.
- Commit: `62501b82`.
- GitHub Actions query for this commit returned no runs. No test execution is confirmed. Next, add equivalent coverage for nested arrays and array defaults, then revisit CI run 13078 if logs are available.


## 2026-12-07 continuation — Array cleanup panic retry tests

- Added `internal/runtime/array_object_cleanup_panic_retry_test.go`.
- `TestCloseOwnedObjectReferencesRetriesArrayElementsAfterReleasePanic` injects a panic from the last array element visited during reverse-order cleanup. It verifies the panic propagates, lower-index siblings remain untouched, retry completes in expected order, and repeated close is idempotent.
- `TestCloseOwnedObjectReferencesRetriesUnallocatedArrayDefaultAfterReleasePanic` covers the owned element default of an unallocated dynamic array and verifies retry/idempotence.
- Commit: `393e355e`.
- CI run 13086 completed with both Go 1.23 and Windows native Automation jobs marked failed. Job metadata contains no steps or log URL, so the failure is undiagnosed and test execution outcome cannot be established.
- Next: mixed nested Array/UDT panic recovery tests, then inspect CI configuration and workflow diagnostics rather than assuming source tests are the cause.


## 2026-12-07 continuation — Mixed nested Array/UDT cleanup

- Added `internal/runtime/mixed_nested_object_cleanup_panic_retry_test.go`.
- Test `TestCloseOwnedObjectReferencesRetriesMixedNestedArrayUDTAfterPanic` builds Outer UDT → Array → Inner UDT → Object. The first cleanup panics at the nested inner UDT leaf and confirms no later sibling has been released. Retry must release the failed leaf successfully, then the remaining inner UDT field and outer UDT field in deterministic order. Repeated close must not add releases.
- Commit: `5e1fde9f`.
- The GitHub Actions query returned no run for this commit. Local execution is unavailable, so the test is added but not verified.
- The CI workflow `.github/workflows/ci.yml` runs gofmt, Go 1.23 tests, Linux race tests, vet, and Windows native Automation tests; it also uploads diagnostic artifacts. Prior run metadata showed both jobs failed but returned no steps/log URLs. Next investigation should retrieve run artifacts or inspect a fresh run rather than guessing the failure cause.


## 2026-12-07 continuation — Partial clone rollback Release Panic

- Added `internal/runtime/object_reference_transaction_partial_rollback_panic_test.go`.
- Test: `TestCloneOwnedObjectReferencesPreservesPartialRollbackAfterReleasePanic`.
- Scenario: UDT field order acquires Alpha successfully; Beta returns both a non-nil lease and a retain error. Rollback attempts Beta first; its first Release panics. `closeOwnedObjectReferencesForRollback` recovers this as an error, rollback continues and successfully releases Alpha, then returns a `PendingObjectReferenceCleanup` for Beta. Retry releases Beta successfully; repeated Retry is idempotent.
- This confirms the existing rollback implementation already handles this returned-error + partial-lease + Release-Panic path, so this pass adds regression coverage rather than changing runtime code.
- Commit: `515e3b25`.
- CI has not yet been observed for this commit; local execution is unavailable. Do not report the test as passing until CI confirms it.
- Next: cover a panic thrown directly by Retain after earlier acquisitions, inspect panic-value preservation and pending cleanup exposure, then retrieve CI diagnostics from failed runs/artifacts.


## 2026-12-07 continuation — Retain panic during clone transaction

- Added `internal/runtime/object_reference_transaction_retain_panic_test.go`.
- Test: `TestCloneOwnedObjectReferencesPreservesRetainPanicAndRollbackCleanup`.
- Scenario: Alpha is retained successfully; Beta's `RetainObjectReference` panics. Deferred clone rollback then releases Alpha, whose Release also panics. The propagated panic is an `errors.Join` value preserving the original Retain panic and a `PendingObjectReferenceCleanup`; the test uses `errors.Is` and `errors.As` to verify both causes are inspectable. The pending lease can be retried successfully and idempotently.
- Commit: `afbcd37a`. This adds regression coverage without a production-code change.
- CI/local test execution remains unverified. The latest workflow runs queried around prior docs commits have both Linux and Windows jobs failing with no step/log metadata and no uploaded artifacts; investigate runner/workflow failure independently rather than treating it as a code-test failure.
- Next: inspect other acquisition panic boundaries (clone fallback and nested array/UDT acquisition), and obtain usable CI diagnostics before claiming test success.


## 2026-12-08 continuation — Multi-level nested Array rollback

- Added `internal/runtime/object_reference_transaction_nested_arrays_rollback_test.go`.
- Test: `TestCloneOwnedObjectReferencesRollsBackAcrossNestedArraysWithPartialLeaseErrorAndPanic`.
- Scenario: an outer UDT owns Alpha; an outer Array contains a nested Array whose UDT returns Beta's non-nil lease together with an error, followed by Gamma's Retain panic; a later nested Array branch must not be visited.
- The regression asserts the panic remains discoverable, cleanup is exposed as `PendingObjectReferenceCleanup`, rollback follows reverse acquisition order (Beta → Alpha), failed releases can be retried, and a second retry is idempotent.
- Commits: test `c9b7d3a9`, assertion refinement `5b36e350`, plan update `caa89748`.
- No local Go toolchain was run and no successful workflow execution is established. Treat compilation and test status as unverified.
- Next: cover mixed returned-error and panic failures in separate sibling branches, then obtain an Actions run with actual job steps/logs and execute focused runtime tests, full Go 1.23 suite, race detector, vet, and Windows native Automation tests.


## 2026-12-08 continuation — Mixed cleanup failures across sibling branches

- Added `internal/runtime/object_reference_transaction_sibling_mixed_failure_test.go`.
- Test: `TestCloneOwnedObjectReferencesRollsBackSiblingBranchesWithMixedReleaseFailures`.
- Scenario: outer UDT Alpha and first Array sibling Beta are retained; second sibling retains Gamma then panics while retaining Omega. During rollback, Gamma panics on Release, Beta and Alpha return ordinary Release errors.
- Assertions cover preservation of the original Retain panic and Release panic, exposure of pending cleanup, reverse acquisition order across siblings, retry of all failed obligations, and idempotent retry.
- Test commit: `81b579a0`; plan update: `73bb325c`.
- No local Go toolchain was run. CI verification remains pending; do not treat this regression as passing until a runner executes the test.
- Next: inspect the workflow job steps/logs and diagnostics artifacts for the recent failing run; then address the actual CI failure rather than inferring it from empty job metadata.


## 2026-12-08 continuation — Actions runner allocation diagnosis

- Inspected workflow run `47895182614` through the direct Jobs API rather than relying only on the summary wrapper.
- Both Linux and Windows jobs completed in about one second with empty `steps`, `runner_id: 0`, and no runner name; the run has no artifacts.
- Re-ran failed jobs. Attempt 2 reproduced the same no-runner condition.
- This indicates the jobs did not reach an execution runner. It does not establish a source-code failure or test failure.
- Diagnostic record commit: `20345d06`.
- Next: keep verification explicitly open; investigate repository Actions/runner availability separately, and do not make code changes based solely on this infrastructure-level failure.


## 2026-12-08 continuation — Multi-cell Begin snapshot Clone panic rollback

- Added `internal/runtime/automation_owned_reference_begin_multicell_clone_panic_test.go`.
- Test: `TestAutomationOwnedReferenceBeginMultiCellClonePanicReleasesEarlierSnapshotsInReverseOrder`.
- Begin is called with cells in reverse identity order. Stable ordering clones A before B; A's snapshot succeeds, B's provider clone panics. The regression asserts A's partial snapshot is released, the original error-valued panic remains discoverable, and both source cell owners remain intact and closable after failed Begin.
- Commits: test `e753a646`, plan `1d837340`.
- No local Go toolchain execution. CI verification is pending; the repository's recent Actions runs have not allocated runners (empty steps and runner_id 0), so no test result is claimed.
- Next: continue auditing Begin rollback when partial snapshot cleanup itself fails, including a Release panic on an earlier snapshot and preservation of source-cell retry ownership.


## 2026-12-08 continuation — Begin snapshot Release panic retry

- Added `internal/runtime/automation_owned_reference_begin_snapshot_release_panic_retry_test.go`.
- Test: `TestAutomationOwnedReferenceBeginClonePanicRetainsEarlierSnapshotReleasePanicForRetry`.
- Cell A's snapshot clone succeeds. Cell B's later snapshot clone panics. During Begin rollback, Cell A's snapshot Release also panics. The test verifies both panic causes remain discoverable, the failed snapshot owner is retained in Cell A's pending queue, RetryCleanup succeeds exactly once, and both original source owners remain independently closable.
- Commits: test `87f13e1b`, plan `95e66811`.
- No local Go toolchain execution. CI outcome must be checked; prior runs failed before allocating a runner (empty steps, runner_id 0).
- Next: cover multiple partial snapshots where more than one Release panics during Begin rollback, and ensure all failed snapshot obligations remain independently retryable in reverse acquisition order.


## 2026-12-08 continuation — Multiple Begin snapshot Release panics

- Added `internal/runtime/automation_owned_reference_begin_multiple_snapshot_release_panics_test.go`.
- Test: `TestAutomationOwnedReferenceBeginRetainsMultipleSnapshotReleasePanicsIndependently`.
- Three cells are supplied in reverse identity order. A and B snapshots are acquired; C's Clone panics. During rollback, B and A snapshot Release each panic independently. The test checks reverse rollback order, preservation of all three panic causes, one pending owner in each source cell, independent RetryCleanup success, and later exactly-once source-owner close.
- Commits: test `d0d39e4f`, fixture isolation `4dbf013d`, counter clarity `5fc21137`, plan `6fa760de`.
- Local test execution unavailable: this environment has Go 1.23.2 but cannot resolve github.com to clone the repository. No test result is claimed.
- CI must be inspected after the latest test commit. Previous Actions jobs have failed before runner allocation (empty steps, runner_id 0).
- Next: add deterministic concurrency coverage for Cell.Close racing with RetryCleanup on two independently retained snapshot owners; verify no owner is released twice or stranded after Close returns.


## 2026-12-08 continuation — Cell.Close during active cleanup retry

- Added `internal/runtime/automation_owned_reference_cell_close_during_retry_test.go`.
- Test: `TestAutomationOwnedReferenceCellCloseDuringRetryDrainsNewOwner`.
- A cell has two pending owners A then B; retry starts and blocks inside B's Release. Concurrent `Cell.Close` detaches/registers the active source owner and returns without waiting for the external callback. Once B is unblocked, the active retry completes the detached batch and loops to drain the newly registered source owner.
- The test asserts callbacks occur exactly once in reverse acquisition order B → A → source, final `RetryCleanupStatus` is complete, and repeated Close adds no callback.
- Commits: test `c6589ffd`, ordering assertion `bcf8c5f3`, plan `5c2f76f5`.
- No local Go execution. Next inspect Actions run and keep test status unverified unless actual steps execute.
## CI follow-up — latest continuation

- Push workflows for commits `7de4faaf` and `35737a99` ended in failure. Both Linux and Windows jobs returned no step summaries or downloadable logs (job-log endpoint returned 404 BlobNotFound). No Go command execution can be confirmed; do not infer a source failure or a pass.

---

## CI observation — transaction retry regressions

- Push workflow `47906894836` for `4493c53f` failed in both Go 1.23 jobs. Both jobs expose no steps and no log URLs; source command execution cannot be confirmed. Tests remain unverified.

---

## CI observation — StageBatch regressions

- Workflow `47907397712` for `648e6802` failed in both Go 1.23 jobs; both have no steps and no log URLs. No source-level test result is available.

---

## CI observation — StageBatch re-entry and retry

- Workflow `47907916067` for `dd87f145` failed in both Go 1.23 jobs, with no step records or job log URLs. No actionable source-level test output is available.

---

## CI observation — mixed cleanup regression

- Workflow `47908715619` for `f22f326c` failed in both Go 1.23 jobs, but the jobs expose no steps or log URLs. No source-level diagnosis is available.

---

## CI observation — clone rollback panic regression

- Workflow `47909870878` for `4b2f6f77` failed in both Go 1.23 jobs. The job API returns no steps or log URLs, so there is still no actionable compiler/test output.

---

