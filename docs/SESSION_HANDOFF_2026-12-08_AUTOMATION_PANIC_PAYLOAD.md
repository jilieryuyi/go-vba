# Session handoff — Automation panic payload preservation (2026-12-08)

## Completed

- Added AutomationPanicError with the original panic payload in Value.
- Error-valued payloads are exposed by Unwrap, retaining errors.Is/errors.As behavior.
- CloneOwnedAutomationValue now preserves non-error panic payload types instead of reducing them to formatted text.
- Added a combined regression: structured non-error panic in a later clone, earlier acquired reference Release panic, retryable cleanup, and idempotent retry.
- Documented the implementation and current CI limitation.

## Validation state

Not verified. The workflow for production commit 48e493d9f5eab1389b5758eead01e297da4c58d9 failed before runner allocation on both Linux and Windows (runner_id=0, steps=[]). No Go command executed.

## Next work

1. Re-run or diagnose GitHub Actions runner allocation before claiming any test result.
2. Audit all recover boundaries around provider-supplied Clone, Retain, Close, and event callbacks for consistent typed panic preservation and retryable ownership cleanup.
3. Add focused tests for panic(nil), non-error panic payloads in nested SAFEARRAY/UDT branches, and concurrent RetryCleanup observation where a release callback panics.
4. Once the ownership boundary is stable, return to VBA language compatibility work; do not expand Office document-engine functionality in the language runtime.

## Follow-up completed after this handoff was written

- Replaced the clone panic detector with an explicit completion flag, so a panic is detected even when recover returns nil under GODEBUG=panicnil=1.
- Extended the test double to panic with arbitrary payloads.
- Added a subprocess test that explicitly runs with GODEBUG=panicnil=1 and verifies the original nil payload is exposed.
- Added a structured non-error payload rollback regression and retained the reflect import required by its DeepEqual assertion.
- Commits: 597fb99e6ae8229698d5275d596cfae846075c76, 4acd7a062d7e6728286f263d96f6c9f87b2c1e19, 1fe7b64d15906af13a974c68efd0da2c50bf51e4, 68c653a3c58ceecc863ca531165c10f851755f44.

## Next

- Confirm Go test and race test execution once GitHub Actions can allocate runners.
- Continue auditing panic boundaries in native Retain/Close and UDT/SAFEARRAY cleanup paths.

## Follow-up — cleanup callback panic(nil) preservation

- Extended the nil-panic audit from Automation value cloning to the shared resource cleanup boundary.
- Added AutomationResourceCleanupPanicError with multi-error unwrapping: errors.Is continues to match ErrAutomationResourceCleanupPanicked and error-valued panic payloads.
- runAutomationResourceCleanup now uses an explicit completion flag and preserves nil panic payloads under GODEBUG=panicnil=1.
- Added structured non-error payload coverage and a dedicated subprocess regression for legacy panicnil behavior.
- Commits: 6aa04ab3b6f248e45ef6d6a90b58028f7aee019b, c2a16ddfa65c275fc7986f0684d3f32909311ef8.

## Next

- Audit all cleanup wrappers and direct native callback boundaries for the same recover(nil) pitfall.
- Run focused tests, full suite, race detector, vet, and Windows Automation checks once Actions can allocate runners.

## Follow-up — DispatchReference callback panic preservation

- Added DispatchReferenceCallbackPanicError, retaining operation name and original panic payload.
- Identity and lifecycle callbacks now use an explicit completion flag, so panic(nil) cannot be mistaken for a normal return even under legacy panicnil behavior.
- Added nil-identity-panic regression coverage.
- Commits: 3403672397df0f3e0ab7cdb943fe78890617253d, 9a9123b760cf94d2d24341fd521757938a74ca73.

## Latest CI retry

- Run 47870002778 attempt 2 was requested after the first attempt failed before runner allocation.
- At handoff time, both Linux and Windows jobs are queued with no runner assigned; no test result exists yet.

## Follow-up — Windows native callback panic boundary

- Shared NativeAutomationCallbackPanicError and runNativeAutomationCallback now preserve callback operation, panic payload, and error unwrapping.
- MTA/STA resource scopes and apartment tasks use completion-state panic detection; resource scope cleanup still runs after a callback panic.
- Connection Point FindConnectionPoint, Advise, and Unadvise use the shared helper. An Advise cookie written before panic remains attached to a retryable NativeAutomationEventSubscription.
- Added Windows regressions for legacy panicnil detection, Advise cookie retention, Unadvise retry, and STA cleanup after callback panic.
- Commits: 258bdda094a630354a6586bcbfae852f72045c59, 9310faf337b01a3c8c207acc9f9550afd83214f5, 0e78fb2696511576450f66da155ea6713d36fcab, 22540907087ccc147d899f8536ef4bbb8c414f2e, 4064b938a91f2ce133f0b9afcfbe00316a5a2f53, 631ebedddb0175d162865fbe62e2dd7d8c3bd0c1.

## Next

- Validate formatting and Windows build/test execution.
- Audit event sink COM entrypoints and EXCEPINFO conversion for panic(nil), preserving HRESULT failure mapping.
- Continue to SAFEARRAY and event sink ownership/retry semantics after this callback boundary is validated.

## Follow-up — Windows event sink and EXCEPINFO panic containment

- Native IDispatch::Invoke now runs through runNativeAutomationCallback; panic(nil) maps to E_FAIL rather than accidentally returning success.
- The Invoke core remains responsible for callback-scoped ByRef cleanup and temporary sink reference release.
- EXCEPINFO conversion now uses the same panic boundary. Panics from error formatting/metadata mapping return E_FAIL.
- Added an event handler panic(nil) HRESULT regression.
- Commits: bd85453994e142e309bd16e9cd7bbc265971f103, d8f3a9da76f3f3c535071126dd57ce91ec749920.

## Next

- Review remaining native IDispatch entrypoints (QueryInterface, AddRef, Release, GetTypeInfo, GetIDsOfNames) for panic containment and HRESULT guarantees.
- Then inspect SAFEARRAY and event ByRef cleanup ownership paths.

- Compatibility follow-up: the IDispatch::Invoke wrapper retains the pre-existing EXCEPINFO panic description format while keeping the typed internal panic boundary (commit d84eda3cd0e34e0046980be052986cc18c1d5594).
- Latest CI run 47871368836 targets this follow-up and is queued; no job has executed yet.

## Next work

- Audit remaining native IDispatch entrypoints (QueryInterface, AddRef, Release, GetTypeInfo, GetIDsOfNames) for panic containment and HRESULT guarantees.
- Inspect SAFEARRAY and event ByRef cleanup ownership paths.
- Validate gofmt, Linux tests/race/vet, and Windows native tests when a runner is available.

## Follow-up — COM interface reference and IDispatch ABI panic containment

- IUnknown AddRef/Release/QueryInterface use the shared callback panic converter.
- QueryInterface cleans up a partially written output pointer on panic; a failed compensating Release is retained for explicit RetryCleanup.
- The event sink's six IDispatch/IUnknown ABI callbacks (QueryInterface, AddRef, Release, GetTypeInfoCount, GetTypeInfo, GetIDsOfNames) now have panic containment and failure return values.
- Event sink QueryInterface/AddRef use deferred registry unlock; Release updates the registry under lock and frees the final allocation after leaving the critical section.
- Added regressions for AddRef panic and QueryInterface panic after writing a pointer, including retry after compensating Release panic.
- Commits: f3c71d8d591235450815ea3d1a16373ccab87cd5, 37b8dfcaa6310607f2a0c6d7be316b2b9e8ba394, 27742466f3972231f85b2a0aa709571af11c8d2a, 4355278c0c18537f17bf66ed7d52df79ec212bc1, 578ff29bb65261c075c2d86f2c8aec58814fde7d, 5160f6d458454a6781a52777e563f1b9aef68b4c.
- CI run 47872237828: Linux and Windows jobs failed before runner allocation (runner_id=0, zero steps); validation remains pending.

## Next work

- Audit native SAFEARRAY access/creation/destruction for partial allocation rollback and panic-safe cleanup.
- Audit event ByRef output writeback, including partial multi-argument commit and retryable cleanup.
- Revisit IDispatch Invoke HRESULT/EXCEPINFO edge cases after native callback tests execute.
- Run gofmt, Linux full/race/vet, and Windows native tests when runners are available.

## Follow-up — SAFEARRAY close ordering and element-call panic safety

- Close now requires all retained temporary VARIANT cleanup scopes to complete before SafeArrayDestroy. If cleanup fails, the SAFEARRAY descriptor remains owned and Close can be retried.
- SafeArrayDestroy, SafeArrayPutElement, SafeArrayGetElement, and temporary VariantClear are wrapped in the shared native callback panic converter.
- GetElement releases the active-read pin even when the native callback panics; partially written output is cleared best-effort.
- Added regressions for cleanup-before-destroy ordering and read-pin release after panic.
- Commits: bbb724be6ef0909480bd6d51d657ddac3e9b504b, cf7c8c9c71167abbb5def7cf95050904e7fcbd39, 15694bc775df6e7eabd2f0d38144f0554b169675, 014bd3f71eb7ecf3988c40df40adbccffb99e7af, 5dc65593e2d5abf9960ed9918b6d9e1c5388d618.
- Validation pending: Actions run 47873090300 has runner_id=0 and zero steps.

## Next work

- Extend panic-safe HRESULT handling to SafeArrayCreate, SafeArrayGetDim, SafeArrayGetLBound, and SafeArrayGetUBound.
- Review SafeArrayPutElement's ambiguous ownership if it panics after partially copying an element.
- Continue event ByRef multi-argument writeback: stage, commit, rollback, and retryable cleanup.
- Run gofmt, Linux full/race/vet, and Windows native tests when runners are available.

## Follow-up — native ByRef cleanup panic containment

- `clearVariantCell` now contains VariantClear panics and returns the typed callback error.
- Native ByRef Close and pure [out] initialization wrap BSTR, IDispatch/IUnknown, and SAFEARRAY release operations in the common panic boundary. Ownership pointers remain unchanged on failure, making retry safe.
- Added regression tests for VariantClear panic in Close and SafeArrayDestroy panic in pure [out] initialization.
- Commits: 67918928bb65b8d50b328085496a686847977e88, bf2549b67fc286e9fc849d8a4e769ae80dfd377f, f1777259ac7c63cb99e47ced8c8f92866c7ffbb8.
- Validation is pending an actual Windows runner; no gofmt or test pass is claimed.

## Next work

- Audit native ByRef scalar/VARIANT write replacement for failure atomicity and old-value retention.
- Reconcile the owned-cell and ordinary-cell result transactions so one transaction cannot commit while the other later fails.
- Inspect event ByRef SAFEARRAY replacement and multi-argument publication for retryable staged ownership.
- Run gofmt, Linux full/race/vet, and Windows native tests when runners are available.

## Follow-up — COM event ByRef replacement panic safety

- Interface ByRef replacement now catches panic during previous IDispatch/IUnknown Release; the caller pointer is not replaced on failure and the newly AddRef'd pointer follows retry-aware cleanup.
- SAFEARRAY ByRef replacement catches panic during previous SafeArrayDestroy and closes the staged replacement scope without overwriting caller storage.
- VARIANT ByRef replacement catches panic during VariantClear; the original caller VARIANT remains intact and the staged replacement is cleared.
- Added regression: VariantClear panic preserves the original caller VARIANT and a subsequent Write retry succeeds.
- Commits: 71a02725672b0c769571226c43adce62d5aa8ccf, 284518e158be12e14e82c3d0da9d0f8dea478d82.
- Validation pending Windows native runner; no test pass is claimed.

## Next work

- Extend panic-injection tests to event interface and SAFEARRAY replacement paths.
- Inspect SyncByReferences cross-family transaction ordering: owned cells and ordinary cells currently use separate commit objects, so a failure between commits can expose partial publication. Design a unified prepare/validate/publish boundary before changing semantics.
- Review caller-storage writeback callbacks and event multi-argument writeback for explicit staging and compensation.
- Run gofmt, Linux full/race/vet, and Windows native tests when runners are available.

## Follow-up — ByRef transaction conflict terminality

- Native dispatch ByRef sync now retains failed owned transactions for cleanup retry, even when Commit reports a version conflict.
- An owned commit cleanup error is distinguished from a conflict: the former means publication already occurred; the latter means no owned-cell publication occurred.
- Both owned and ordinary version conflicts are terminal for the current Invoke. Repeated SyncByReferences returns the original conflict rather than refreshing the snapshot and overwriting a concurrent runtime write with stale native storage.
- Added a regression for repeated ordinary-cell conflict handling.
- Commits: bc6a757eb2d6c3c371fd7964b0d8752d578beca2, 203346748611fc4a54a31cce4225326f1d0ee47e, 851cb3ce6d8c678c67905ab45ec7a8a773817b70.
- Validation not executed; Windows runner availability remains the blocker.

## Next work

1. Design and implement a true cross-family prepare/validate/publish transaction. Owned and ordinary cell families still have independent commit boundaries; a later-family failure can still expose partial publication.
2. Keep external AutomationReference.Write and original caller-storage callbacks outside internal cell locks; specify their compensation/idempotency contract rather than claiming atomicity across arbitrary external code.
3. Add mixed-family tests for owned-first success followed by ordinary conflict, and ordinary-first success followed by owned conflict, to define and then eliminate partial publication.
4. Add interface and SAFEARRAY panic-injection tests for the event ByRef replacement paths.
5. Run gofmt, Linux full/race/vet, and Windows native tests when runners are available.

## Follow-up — mixed owned/ordinary ByRef atomic publication

- Added `commitAutomationByRefTransactions`: both internal cell families are locked and validated before either is published. The coordinator uses a fixed global-lock order and stable cell ordering.
- Cleanup/Release callbacks run after internal locks are released. Post-publication cleanup failure preserves the committed outcome and retryable owned transaction.
- DISPPARAMS sync stages both families before commit; failures while beginning/staging ordinary cells roll back already staged owned values.
- Three regressions cover mixed success and both conflict directions, proving neither family publishes when the other conflicts.
- Boundary: custom `AutomationReference` implementations and caller-storage writeback callbacks remain external side effects after internal publication; no atomicity is claimed across arbitrary external code.
- Commits: 1c8c544efe0023c411cb335b18012a4298d5661c, dba41869edf301bb068dfdf72ea9f5aef80badeb, b4c74d3428a89ed03f6b0c45fe3c3234932b1444, fa7e28c02f30096cb81ca2bb5e90202d486686ee, 50e5b39131c4e6682689aca364f46c73c6dece40, da7d4c5250158c8c4315e349ef7b93cea4b9db10.
- Validation not executed; runner allocation remains unavailable.

## Next work

1. Audit coordinator lock ordering against every Begin/Read/Write/Close path; add concurrency stress/race tests.
2. Inject owned cleanup failure after successful mixed publication and verify both cell families are marked written exactly once while cleanup retries.
3. Add cross-family duplicate identity/alias tests and decide whether identity namespace must be global.
4. Consider an optional staged-write protocol for custom AutomationReference adapters without breaking existing implementations.
5. Run gofmt, Windows native tests, Linux full/race/vet when runners are available.

## Follow-up — mixed transaction cleanup retry and lock-order stress

- Added a mixed-family cleanup-failure test: after both families publish, failure releasing the superseded owned value is reported as `AutomationOwnedReferenceCommitCleanupError`; both values remain visible at version 1.
- Cleanup retry completes the retained owned transaction without republishing either family.
- Added a 12-worker × 16-iteration concurrent coordinator contention test with an eight-second liveness bound. Conflicts are expected under contention; transaction setup/staging failures are not.
- Commits: 53501c9d835d409117fabaae24eb7844c378cd52, ffba591db9768e36d8a635baf73a4dbccc09fe0e, 19a522db8cc579128686e00e1b24444b890d14e1.
- Validation is pending actual runner allocation; do not report these tests as passing until executed.

## Next work

1. Audit native dispatch alias grouping when two different concrete cell families expose the same identity token; verify aliases are grouped by true reference identity, not merely string identity.
2. Add a deterministic test for callback re-entry during mixed commit cleanup and ensure the coordinator holds no transaction/cell/commit lock during Release callbacks.
3. Inspect conflict cleanup retry and CloseTransactions lifecycle for repeated invocation after mixed coordinator failure.
4. Run gofmt, focused tests, race, Windows native tests, and Linux full/vet suites when runners are available.
