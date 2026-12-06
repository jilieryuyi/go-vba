Date: 2026-12-06

# Temporary SAFEARRAY VARIANT cleanup ownership

## Problem

The Windows SAFEARRAY adapter creates stack-local VARIANTARG values when inserting an element with SafeArrayPutElement and retrieving an element with SafeArrayGetElement. A failed VariantClear previously returned an error but left no durable owner responsible for retrying the native resource release.

## Changes

- Added a temporary VARIANT cleanup helper that routes through the injectable variantClearCall seam and keeps the native value alive through the call.
- SAFEARRAY insertion now registers each temporary VARIANT cleanup with the caller's AutomationResourceScope before attempting cleanup. A failed clear remains pending in that scope and is retried when the enclosing Automation call closes its resources.
- SAFEARRAY element reads now create a dedicated cleanup scope for the returned VARIANT. If immediate cleanup fails, the SAFEARRAY retains that scope and retries it from Close.
- SAFEARRAY close attempts pending temporary VARIANT cleanup before destroying the SAFEARRAY, and preserves failed cleanup scopes for another Close attempt.
- Added a Windows/amd64 regression that injects one failed temporary clear, then verifies Close retries the same VARIANT address exactly once before destroying the array.

## Verification

- Commits: b94e04b1 (implementation), b41b2d7b (regression test).
- GitHub Actions status must be checked for the latest commit. No local Windows execution is available in this session.
- A successful CI run is required before this change can be marked verified.

## Remaining work

- Add insertion-path coverage proving a failed temporary clear remains owned by the enclosing scope and is retried on scope close.
- Review all native VARIANT creation paths for stack-local values whose cleanup can fail without a durable owner.
- Keep Windows Automation ownership separate from the portable VBA Variant model and from the existing Go Office kernel.


## Insertion-path regression

- Added a Windows/amd64 integration regression that uses a real one-element SAFEARRAY(VARIANT), injects one failed VariantClear for the stack-local insertion value, and verifies the enclosing AutomationResourceScope retries the same cleanup before destroying the SAFEARRAY.
- Test commit: 747dbe6a. This complements the element-read retry test.
- CI status: [{"id":47596738292,"status":"queued","conclusion":null,"run_number":9484}]. Jobs with null steps/log URLs remain unverified; no local Windows run was performed.


## CI result for insertion-path regression

- Workflow run 47596738292 (run 9484) completed with failure in both Go 1.23 jobs. The Jobs API returned steps=null and logs_url=null for both jobs. The failure is unclassified: available evidence does not show whether a runner started or whether formatting/tests executed.
- The insertion-path regression and the preceding Windows temporary-cleanup tests remain unverified. No source failure or pass should be inferred from this run.


## 2026-12-06 — Invoke-scoped nested SAFEARRAY element cleanup

- Added `NativeAutomationSafeArray.ElementWithScope`, allowing a caller to register each `SafeArrayGetElement` temporary VARIANT cleanup directly in an existing Automation resource scope.
- Added scoped native VARIANT decoding and propagated the `IDispatch::Invoke` result scope through SAFEARRAY decoding. Element temporary VARIANTs are now released before the enclosing result VARIANT destroys the original SAFEARRAY, and failed clears remain retryable even if decoding returns early or fails midway.
- Strengthened `TestNativeIDispatchInvokeClearsMalformedSafeArrayResultAfterElementDecodeFailure`: the second element is an owned IDispatch reference; the first temporary element clear is injected to fail. The first scope close must report the failure while continuing to clear the first element and destroy the original result SAFEARRAY. A second close retries the retained temporary VARIANT and releases the final outstanding IDispatch reference.
- Commits: `c20233d3` (ElementWithScope), `840cb989` (scope propagation), `a24b2298` (decoder declaration correction), `a4dbfe9e` and `2b8fd14f` (integration regression and call-count assertion).
- Workflow run `47596981553` (run 9493) completed with both Go 1.23 jobs failed. GitHub returned `steps=null` and no logs URLs, so execution/compilation is unverified and the failure cause is unknown. No local Windows test or gofmt was run.
- Next: audit EXCEPINFO deferred BSTR ownership and NativeAutomationVariantArgBuffer cleanup registration order; then add nested SAFEARRAY-of-SAFEARRAY rejection/cleanup tests and retryable VariantClear failure coverage for scalar Invoke results.


## Follow-up — closed-scope late registration must not double-clear

- Review of ElementWithScope found a subtle late-registration case: AutomationResourceScope.Own attempts cleanup immediately when the scope is already closed. Calling VariantClear again after Own returned its closed-scope error could double-clear the same native VARIANT.
- Removed the second cleanup attempt and added `TestNativeAutomationSafeArrayElementWithClosedScopeDoesNotDoubleClear`, which verifies a successful immediate cleanup is called exactly once.
- Commits: `0fcbcfcc` (fix), `e156a91d` (regression test).
- CI for test commit: [{"id":47597081446,"status":"completed","conclusion":"failure","run_number":9497}].


## 2026-12-06 — EXCEPINFO deferred-fill callback contract and failure cleanup

- Added an injectable `deferredEXCEPInfoFillCall` seam so the deferred callback contract can be tested without executing an arbitrary native function pointer.
- Corrected Invoke handling to execute `pfnDeferredFillIn` only when `IDispatch::Invoke` returns `DISP_E_EXCEPTION` (`0x80020009`). A callback pointer supplied with success or an unrelated HRESULT is not invoked.
- The callback pointer is cleared before the one-shot callback is invoked, preventing duplicate execution after callback failure. BSTR fields populated by a failing callback remain under the already-registered EXCEPINFO resource cleanup obligation.
- Added Windows/amd64 regressions for callback HRESULT gating and for a callback that populates all three BSTR fields and then fails. The latter verifies the callback is not repeated, copied exception data remains readable, and the owning scope releases all BSTRs.
- Commits: `5cfefe77` (callback seam and one-shot behavior), `3cb9b327` (failure cleanup regression), `1804642d` (DISP_E_EXCEPTION gating), `31369bb8` (gating regression).
- No workflow run was returned for the latest test commit at inspection time. No local Windows test or gofmt was run; this batch is unverified.
- Next: test scalar Invoke result VariantClear failure/retry, audit result decoding when `VT_BSTR` copy fails, and verify NativeAutomationVariantArgBuffer cleanup registration/transfer ordering on partial array marshalling.


## 2026-12-06 continuation — scalar Invoke result cleanup retry and BSTR decode failure

- Added an injectable `nativeBSTRLenCall` seam so oversized native BSTR length handling can be tested without dereferencing an invalid buffer.
- Added `TestNativeInvokeScalarResultVariantClearFailureCanRetry`: a scalar Invoke-result VARIANT owns a BSTR; the first VariantClear returns an injected failure, the first scope Close reports it and retains ownership, and the second Close retries the same VARIANT successfully. A subsequent Close is a no-op.
- Added `TestNativeInvokeResultBSTRCopyFailureStillClearsResultVariant`: BSTR copying fails at the length validation boundary, then the already scope-owned result VARIANT still releases its BSTR during scope cleanup.
- Commits: `a06d65e0` (BSTR length seam), `1b0f13c8` (retry and decode-failure regressions).
- CI run `47597464748` (run 9507) failed both Go 1.23 jobs; GitHub returned `steps=null` and no logs URL. Direct job-log retrieval returned BlobNotFound. No local Windows test or gofmt was run; the tests remain unverified.
- Next: add a native IDispatch fixture returning a scalar BSTR whose result VariantClear fails once, proving the complete Invoke path keeps the result cleanup retryable; then test VARIANTARG buffer partial-build ownership and SAFEARRAY transfer order with mixed BSTR/array arguments.


## 2026-12-06 continuation — end-to-end scalar BSTR Invoke result cleanup retry

- Extended the native IDispatch test fixture with an optional scalar `AutomationValue` result. When configured, the fixture populates the actual `pVarResult` VARIANT during `IDispatch::Invoke`.
- Added `TestNativeIDispatchInvokeScalarBSTRResultVariantClearFailureCanRetry`. It invokes the production native dispatch path, verifies the returned BSTR value, injects one failed `VariantClear` for the result VARIANT, then verifies the first resource-scope Close reports failure and the second Close retries and releases it exactly once.
- Commits: `802713a8` (fixture result path and end-to-end regression), `914e50f5` (use the correct Variant text accessor).
- CI run `47597597841` (run 9511) failed both Go 1.23 jobs with no steps/log URLs. Failed jobs were re-run successfully requested, but the rerun result is not yet confirmed. No local Windows test or gofmt was run; keep the regression unverified.
- Next: audit the complete `NativeAutomationVariantArgBuffer` build/transfer/close ordering with mixed BSTR and SAFEARRAY arguments; add a regression that fails a later argument after an earlier SAFEARRAY has transferred into the contiguous rgvarg buffer and confirms every native allocation is released once.


## 2026-12-06 continuation — partial VARIANTARG build with transferred SAFEARRAY cleanup retry

- Added `TestNativeAutomationVariantArgBufferPartialBuildRetriesTransferredSafeArray` in `internal/runtime/automation_variant_windows_test.go`.
- The test builds a three-slot contiguous `rgvarg`: first a SAFEARRAY(VARIANT) containing both scalar and BSTR elements, then a scalar BSTR, then a deliberately unsupported IDispatch argument. The first two slots are therefore fully marshalled before the trailing argument fails.
- Injected `VariantClear` failure specifically for slot zero (the transferred SAFEARRAY). The immediate partial-build cleanup still clears later slots in reverse order, retains the failed array slot in the registered buffer cleanup callback, and `scope.Close()` retries that exact slot. Assertions verify the same native slot address is retried, the scalar BSTR is not cleared twice, reverse-order cleanup is preserved, and later scope Close is idempotent.
- Commits: `7e0314d0` (regression), `98ae2190` (correct contiguous offset tracking in the test).
- CI run `47597796019` (run 9515) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; keep this regression unverified.
- Next: add the complementary case where SAFEARRAY construction itself fails after one or more elements were inserted and temporary element cleanup also fails; verify array destruction is deferred until all temporary element VARIANT obligations are discharged. Then test multiple failed rgvarg slots in a single cleanup pass and retry.


## 2026-12-06 continuation — SAFEARRAY insertion failure with deferred temporary VARIANT cleanup

- Added an injectable `safeArrayPutElementCall` seam and routed the native SAFEARRAY insertion path through it.
- Added `TestNativeAutomationSafeArrayPutFailureDefersDestroyUntilTemporaryVariantRetry`. The first BSTR element is inserted successfully; the second `SafeArrayPutElement` is injected to fail, and cleanup of its stack-local temporary BSTR VARIANT is independently injected to fail once.
- The regression verifies `BuildNativeAutomationSafeArray` returns both insertion and temporary cleanup errors, does not destroy the SAFEARRAY while the temporary VARIANT cleanup obligation is outstanding, and the caller scope retries that same obligation before `SafeArrayDestroy`. It asserts the exact event order and idempotent repeated scope Close.
- Commits: `71b074a2` (insertion call seam), `dfb3739b` (failure-order regression).
- CI run `47597915587` (run 9519) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; keep this regression unverified.
- Next: cover a cleanup pass with multiple independently failing rgvarg slots and verify each failed slot is retained and retried while successful slots are not repeated; then exercise mixed BSTR/SAFEARRAY arguments through the full IDispatch fixture rather than only the buffer builder.


## 2026-12-06 continuation — multiple failed VARIANTARG slots

- Added `TestNativeAutomationVariantArgBufferRetriesMultipleFailedSlotsOnly`.
- The test injects independent first-attempt failures for two different slots in a four-element contiguous `rgvarg` buffer. The first cleanup pass must continue through all slots in reverse order, clearing the other two successfully; the second pass retries only the two failed slots, again in reverse order.
- Assertions verify the exact `VariantClear` address sequence, retained per-slot initialized flags, buffer-level initialized state, and idempotent cleanup after success.
- Test commit: `eff959cc`.
- CI run `47597998671` (run 9522) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; keep the test unverified.
- Current ownership coverage now includes: partial rgvarg build after a transferred SAFEARRAY, later argument marshal failure, multiple failed buffer slots, SAFEARRAY insertion failure plus temporary VARIANT cleanup failure, and deferred array destruction until temporary cleanup succeeds.
- Next: exercise mixed BSTR/SAFEARRAY arguments through the complete native IDispatch fixture, checking the native DISPPARAMS argument ordering and cleanup after Invoke success and failure.


## 2026-12-06 continuation — mixed BSTR and SAFEARRAY through native IDispatch::Invoke

- Extended the Windows/amd64 native dispatch fixture state with expected decoded Automation argument values. When configured, the fixture now decodes each incoming `rgvarg` using the production native VARIANT decoder and checks the complete value, not only the VARTYPE. Temporary VARIANTs created while decoding SAFEARRAY elements are closed before the fixture returns.
- Added `TestNativeIDispatchInvokeFixtureReceivesMixedBSTRAndSafeArrayArguments`. The caller submits arguments in source order `tail BSTR`, `SAFEARRAY(VARIANT)` containing BSTR/I4/BOOL, `head BSTR`; the fixture asserts COM `rgvarg` order is reversed (`head`, array, `tail`) and checks the SAFEARRAY's lower bound and all element payloads.
- Commits: `82483159` (fixture value inspection), `7b8e9971` (end-to-end mixed argument test), `3b1f861a` (correct expected SAFEARRAY lower bound to match VBA `Array()` zero-based construction).
- CI run `47598248505` (run 9527) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; this test remains unverified.
- Next: add the corresponding Invoke-failure case for mixed BSTR/SAFEARRAY inputs and verify the caller scope still releases every argument exactly once after a failed HRESULT. Then add targeted fault injection for array-element decode cleanup in the fixture, without allowing fixture-side verification to mask caller ownership bugs.


## 2026-12-06 continuation — mixed argument cleanup after failed Invoke HRESULT

- Added `TestNativeIDispatchInvokeFixtureFailedHRESULTRetriesMixedArgumentCleanup`. The native fixture fully validates reversed `rgvarg` ordering and the payloads of BSTR / SAFEARRAY(VARIANT) / BSTR arguments, then returns `E_FAIL`.
- After Invoke returns the failure, the test injects a single `VariantClear` failure for the SAFEARRAY argument slot during caller-scope cleanup. It verifies cleanup continues to the following argument, the next scope Close retries the exact same SAFEARRAY slot address, and the result VARIANT plus successful BSTR slots are not redundantly cleared. A third Close is idempotent.
- Test commit: `b5a4212f`.
- CI run `47598349608` (run 9530) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; this regression remains unverified.
- Current native fixture coverage now exercises mixed BSTR/SAFEARRAY payloads on both successful Invoke and failed HRESULT, including COM argument reversal and retryable caller-owned cleanup.
- Next: harden the fixture's decode-failure path so an error while decoding a SAFEARRAY argument cannot obscure or leak caller-owned argument cleanup; then add `VT_DISPATCH` / `VT_UNKNOWN` return support with explicit AddRef/Release ownership tests.


## 2026-12-06 continuation — VT_DISPATCH Invoke result ownership

- Added `AutomationVTDispatch` decoding in `automationValueFromNativeVariantWithScope`. A non-NULL `VT_DISPATCH` result is wrapped with `NewNativeAutomationDispatchReference`, which acquires an independent AddRef. This is intentional: the native result VARIANT remains owned by the Invoke resource scope and its later VariantClear must not invalidate the VBA Object returned to the caller. NULL `VT_DISPATCH` maps to a nil object value.
- Replaced the former unsupported-dispatch-result regression with `TestNativeIDispatchInvokeFixtureReturnsOwnedDispatchReference`. It verifies the returned Variant contains a live `*NativeAutomationDispatchReference`, checks AddRef/Release counts before and after scope closure, and confirms the returned object remains valid after the result VARIANT has been cleared.
- Commits: `5ef89a02` (decoder), `f9edffcc` (ownership regression).
- CI run `47598500214` (run 9534) failed both Go 1.23 jobs with `steps=null` and no logs URL. No local Windows test or gofmt was run; implementation and regression remain unverified.
- Next: add cleanup for the newly acquired dispatch reference if conversion to a VBA Variant fails; then cover NULL `VT_DISPATCH`, failed AddRef, and the parallel `VT_UNKNOWN` result ownership model. Preserve the rule that returned object references outlive the Invoke scope while the result VARIANT's own reference is released by VariantClear.


## 2026-12-06 continuation — VT_DISPATCH conversion failure and NULL result

- Hardened `InvokeNativeAutomationDispatch`: if conversion of the decoded result to a VBA `Variant` fails after a `VT_DISPATCH` AddRef was acquired, the newly acquired `NativeAutomationDispatchReference` is closed before returning the conversion error. The native result VARIANT remains independently owned by the Invoke scope.
- Extended the native fixture with a NULL `VT_DISPATCH` result mode and added `TestNativeIDispatchInvokeFixtureReturnsNullDispatchAsNothing`, verifying a NULL interface result maps to VBA `Nothing` without creating an owned COM wrapper or leaking references.
- Commits: `9c68b3a2` (conversion-failure cleanup), `e086ee0d` (NULL dispatch regression).
- Workflow lookup for `e086ee0d` returned no runs at the time of this update. No local Windows test or gofmt was run; keep both changes unverified pending CI.
- Next: add explicit failed-AddRef coverage, then implement VT_UNKNOWN with a separate IUnknown wrapper or a shared interface-reference abstraction; do not treat IUnknown as IDispatch or call the wrong vtable Invoke slot.


## 2026-12-06 continuation — COM AddRef failure and VT_UNKNOWN ownership

- Added `nativeCOMAddRefCall` as a narrow injection seam and `TestNativeAutomationDispatchReferenceAddRefFailureDoesNotTransferOwnership`. It covers both constructor AddRef and `AddRefPointer`: a zero return must produce an error, leave the original interface reference count unchanged, and preserve the existing wrapper pointer/ownership.
- Added platform-neutral `AutomationVTUnknown` (VT_UNKNOWN = 13) validation and Variant conversion support. Object round-tripping preserves the distinction between native IUnknown wrappers and IDispatch wrappers through a small marker interface, without leaking a Windows-only concrete type into platform-neutral runtime code.
- Added `NativeAutomationUnknownReference` in a Windows/amd64-only file. It owns exactly one IUnknown reference, supports AddRef duplication, adopt-vs-acquire construction, and idempotent Close. It deliberately has no Invoke method; no IDispatch vtable slot is called through an IUnknown wrapper.
- Added native VT_UNKNOWN result decoding and conversion-failure cleanup, plus `TestNativeIDispatchInvokeFixtureReturnsOwnedUnknownReference` to verify independent AddRef ownership and that the returned IUnknown remains alive after the Invoke result VARIANT is cleared.
- Commits: `6cf4f712` (AddRef seam), `474132c3` (failed AddRef test), `fbbbd75d` (VT_UNKNOWN value type), `9d4f99a7` (IUnknown wrapper), `14fdd1a5` / `e7d66650` / `f1faf201` (round-trip marker), `6a6430d2` (native decoder), `bb2015b4` (conversion cleanup), `78f947b3` (reference ownership regression).
- CI run `47598908029` (run 9550) failed both Go 1.23 jobs; the Jobs API returned `steps=null`, `logs_url=null`, and no runner IDs. No local Windows test or gofmt was run. Treat this batch as unverified; do not infer a code or infrastructure root cause from the missing logs.
- Next: add a NULL VT_UNKNOWN regression, test AddRef failure during VT_UNKNOWN result decode (the result VARIANT must still be cleared by scope), then add cleanup retry coverage for IUnknown Release and audit whether public APIs need a common interface-reference abstraction.


## 2026-12-06 continuation — NULL VT_UNKNOWN and failed result AddRef

- Extended the native IDispatch fixture to emit NULL VT_UNKNOWN and a raw VT_UNKNOWN result whose VARIANT-owned reference is independent of the decoder's AddRef attempt.
- Added `TestNativeIDispatchInvokeFixtureReturnsNullUnknownAsNothing`: NULL VT_UNKNOWN maps to VBA Nothing without creating a wrapper or changing the fixture reference count.
- Added `TestNativeIDispatchInvokeUnknownAddRefFailureStillClearsResultVariant`: forces AddRef to return zero during VT_UNKNOWN decoding after Invoke has populated a valid result VARIANT. Invoke reports the retain failure, and the caller's resource scope still VariantClears the result's original interface reference. The test checks reference counts before and after scope cleanup and final wrapper release.
- Commits: `6eb10d30` (NULL + failed AddRef cases), `3a6499a7` (fixture raw ownership correction).
- CI run `47599020070` (run 9554) failed both Go 1.23 jobs with `steps=null`, `logs_url=null`, and no runner IDs. No local Windows test or gofmt was run; this batch remains unverified.
- Next: add retryable IUnknown Release failure (preserving the wrapper until Release can be retried), then consider extracting the shared three-slot IUnknown lifetime primitive while keeping IDispatch::Invoke as a dispatch-only capability.


## 2026-12-06 continuation — retryable IUnknown Release lookup failure

- Added `TestNativeAutomationUnknownReferenceReleaseLookupFailureCanRetry`. The test gives the wrapper an independently owned reference and a private copy of the fixture vtable, temporarily clears the IUnknown::Release slot, and verifies Close reports the lookup failure while preserving the pointer and reference count. After restoring the slot, Close succeeds exactly once and repeated Close is idempotent.
- This deliberately tests a detectable pre-call failure. COM `IUnknown::Release` returns a reference count, not an HRESULT; a returned zero is a valid final-release result and must not be treated as an error.
- Test commit: `92f7a59d`.
- CI run `47599098034` (run 9557) failed both Go 1.23 jobs with `steps=null`, `logs_url=null`, and no runner IDs. No local Windows test or gofmt was run; keep this regression unverified.
- Next: consolidate duplicated IUnknown vtable AddRef/Release helpers under a small shared interface-reference primitive, then add tests for closed-wrapper concurrency and Register/Close scope ownership. Keep Invoke available only on the IDispatch wrapper.


## 2026-12-06 continuation — shared COM interface lifetime primitive

- Added `internal/runtime/automation_interface_reference_windows.go` with interface-neutral `addRefNativeAutomationInterface` and `releaseNativeAutomationInterface`. The helper relies only on the three IUnknown vtable slots and does not expose dispatch-specific behavior.
- Refactored IDispatch AddRef/Release to delegate to the shared primitive while retaining `Invoke` only on `NativeAutomationDispatchReference`. Refactored IUnknown to use the same primitive and added `NativeAutomationUnknownReference.Register` for AutomationResourceScope ownership.
- Added `TestNativeAutomationUnknownReferenceConcurrentCloseReleasesOnce`, `TestNativeAutomationUnknownReferenceRegisterTransfersCleanupToScope`, and `TestNativeAutomationUnknownReferenceAddRefPointerHasIndependentLifetime`. These cover serialized concurrent Close, scope-managed release, and the independent lifetime of a duplicated AddRef pointer.
- Commits: `2419fecc` (shared primitive), `0a7c1593` (IDispatch delegation), `c93b1d2a` (IUnknown delegation + Register), `c8289e8a` (concurrency/scope tests), `c76a54fd` (independent AddRef ownership test).
- CI run `47599294742` (run 9563), associated with the earlier portion of this batch, failed both Go 1.23 jobs. The Jobs API returned no steps, logs URL, or runner IDs; direct log retrieval returned 404 BlobNotFound. The final test commit `c76a54fd` had no workflow run visible at query time. No local Windows test or gofmt was run; this work remains unverified.
- Next: inspect the Actions workflow trigger and Go 1.23 matrix to understand why runs expose no diagnostics; add IDispatch concurrent Invoke/Close coverage using a blocking fixture callback; then add QueryInterface support as an explicit capability that returns a correctly typed IUnknown/IDispatch wrapper rather than guessing interface type.


- Follow-up cleanup: `NewNativeAutomationDispatchReference` now delegates its constructor AddRef to `addRefNativeAutomationInterface`, removing the remaining duplicated vtable lookup path (`62b0324c`).
- CI recheck for `62b0324c`: run `47599459997` (run 9567) again failed both Go 1.23 jobs immediately; Jobs API returned `steps=null`, `logs_url=null`, and no runner IDs. This repeats the diagnostics gap and does not establish a source-level failure.


## 2026-12-06 continuation — IDispatch concurrency and typed QueryInterface

- Added blocking behavior to the native IDispatch fixture and `TestNativeAutomationDispatchCloseWaitsForInFlightInvoke`. The test holds the native Invoke callback open, starts Close on another goroutine, verifies Close cannot complete while Invoke owns the wrapper mutex, then releases Invoke and confirms Close releases the COM reference exactly once.
- Added a shared `nativeCOMGUID` layout, canonical IID_IUnknown / IID_IDispatch values, and `queryNativeAutomationInterface`. QueryInterface uses the IUnknown vtable's first slot, checks HRESULT, rejects successful NULL output, and releases an unexpected non-NULL output if a broken implementation returns failure with an owned pointer.
- Added typed methods on both wrappers: `QueryInterfaceUnknown` and `QueryInterfaceDispatch`. Each method serializes against Close and returns a separately owned, correctly typed wrapper. Unsupported interfaces remain HRESULT errors; IUnknown never gains Invoke.
- Updated the native fixture to implement QueryInterface for IID_IUnknown and IID_IDispatch with AddRef ownership. Added tests for all typed conversion directions, unsupported IID, and cleanup of an unexpected pointer on failed QueryInterface.
- Added `TestNativeAutomationDispatchCloseWaitsForInFlightInvoke`; its blocking fixture uses channels and a bounded wait to assert Close is blocked while Invoke is in flight.
- Commits: `212d4c85` (Invoke/Close concurrency test), `3d702aa5` (shared QueryInterface primitive), `fed9c3f4` (typed QI from Dispatch), `7f071c7f` (typed QI from Unknown), `8d247643` (fixture and QI tests), `af2da0b2` (IUnknown AddRef helper cleanup), `32cb6c21` (deterministic concurrency assertion), `568549bc` (failed QI output cleanup), `3e505e04` (all typed QI directions).
- CI run `47599814383` (run 9578) again failed both Linux and Windows jobs after approximately two seconds. Raw Jobs API shows `steps: []`, `runner_id: 0`, and empty runner names; no job steps ran and no logs/artifacts were produced. This points to a runner/dispatch-level failure pattern, but there is insufficient evidence to assign a definitive root cause. No local Windows test or gofmt was run; native changes remain unverified.
- Next: make CI diagnostics available even for runner-start failures if possible; add a fixture that exposes a non-dispatch IUnknown-only vtable and verify QueryInterfaceDispatch returns E_NOINTERFACE; add typed QueryInterface tests for a successful IUnknown-only source and validate pointer cleanup on malformed success output.


## 2026-12-06 continuation — true IUnknown-only fixture

- Added a separate three-slot IUnknown-only vtable fixture. Its QueryInterface implementation supports IID_IUnknown only and cannot service IDispatch calls.
- Added `TestNativeAutomationUnknownOnlyInterfaceRejectsQueryInterfaceDispatch`: confirms IID_IDispatch returns E_NOINTERFACE without changing the source wrapper or its reference count, while QueryInterface(IID_IUnknown) succeeds and returns a separately owned wrapper.
- Added `TestNativeAutomationQueryInterfaceRejectsSuccessWithNullOutput`: a malformed server returning S_OK with a NULL output pointer is rejected, and the source reference remains intact.
- Commit: `7dd62da8`.
- CI run `47599924007` (run 9581) again failed both jobs with no exposed steps/log URLs. Previous raw job payloads showed runner ID 0 and empty steps; this run's wrapped Jobs response also has null steps/logs. No local Windows tests or gofmt were run; the native changes remain unverified.
- Next: add a typed interface capability object for future non-IUnknown/non-IDispatch interfaces, then connect the new typed QueryInterface wrappers to AutomationValue conversion without allowing unsupported interface types to masquerade as dispatch objects.


## 2026-12-06 continuation — generic COM interface references

- Added exported `NativeAutomationInterfaceID` and `NativeAutomationInterfaceReference` on Windows/amd64. The generic wrapper owns one arbitrary COM interface reference, remembers the requested IID, and provides `Pointer`, `IID`, `AddRefPointer`, `Register`, and retry-safe `Close`. It intentionally does not expose Invoke or any interface-specific vtable operation.
- Added `QueryInterface(NativeAutomationInterfaceID)` methods to both `NativeAutomationDispatchReference` and `NativeAutomationUnknownReference`. These serialize with Close and return the generic owner; callers must still explicitly request/construct a known typed wrapper before using interface-specific methods.
- Extended the dispatch fixture to expose a test custom IID and added `TestNativeAutomationGenericInterfaceReferenceOwnsCustomIID`, covering IID preservation, independent AddRef ownership, scope registration, idempotent Close, and balanced final Release.
- Commits: `9bb8c826` (initial generic reference addition), `12fa90a3` (integrate generic type into shared Windows file), `d21834c4` (custom IID ownership test).
- CI run `47600117770` (run 9586) failed both Go 1.23 jobs. Jobs metadata again contains null steps and null log URLs; no actionable compiler/test output is available. No local Windows test or gofmt was run, so this batch remains unverified.
- Next: add explicit safe promotion helpers from the generic wrapper to IUnknown/IDispatch only when the caller requests those canonical IIDs; add failure-injection coverage for generic AddRef/Release and QueryInterface output cleanup. Do not add generic Invoke or infer capabilities from a pointer.
