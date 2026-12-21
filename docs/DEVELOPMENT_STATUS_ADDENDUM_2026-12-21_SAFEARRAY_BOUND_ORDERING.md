# 2026-12-21 — SAFEARRAY bound-ordering fix checkpoint

- Branch: `main`
- Inspected HEAD: `ad412a519d99a92e7979ae9765670b543558044a`
- [x] SAFEARRAY native bounds reject reversed lower/upper endpoints before unsigned element-count subtraction.
- [x] Regression covers the extreme reversed Windows LONG endpoints in the existing SAFEARRAY Windows test module.
- [x] Existing test-file grouping preserved; no new test file was introduced.
- [ ] Windows native Automation and Linux Go tests are not yet validated.
- [ ] Current push Actions run #26677 / ID `50707350419` is queued. Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` have no steps/results. Queued is not passing.
- [ ] Continue SAFEARRAY A2 lifecycle/count/index/cleanup audit, then reconcile remaining BYREF/VARIANT/Dispatch/Event Sink unsafe.Pointer findings.
- Audit progress remains A1 complete (1/5 work packages, 20%); this isolated SAFEARRAY correction does not justify increasing the package percentage.
- No local test execution is claimed.

- [x] Corrected 11 stale `safeArrayDestroyCall` fake callback signatures to the production opaque-`uintptr` handle ABI in the existing SAFEARRAY test file.
- [ ] Windows native test compilation/execution remains unverified; Actions has not returned a run for the callback-alignment commit yet.
- Callback fix commit: `1328610621fe4b73c654cd3f3ba34ad634f9401a`.

- [x] Unified portable/native SAFEARRAY rank validation at 60 dimensions; native descriptors above the limit are rejected before bounds allocation and before LBound/UBound calls.
- [x] Added regression coverage to the existing SAFEARRAY Windows test file, including an assertion that no bound APIs execute for a 61-dimension descriptor.
- [ ] CI run #26686 / ID `50707695482`: Linux Go tests and Windows native Automation are both queued; no pass/fail result or local execution is claimed.
- Latest code HEAD: `86f331ef9e0e66f7d7cb7f1454494c0c26e8588a`.

- [x] Hardened `nativeSafeArrayBounds` so rank and aggregate element limits are checked at the native construction boundary, not only by its current callers.
- [x] Added grouped regression cases for rank 61 and aggregate element count above `maxArrayElements`.
- [x] Preserved the existing zero-dimension diagnostic contract while keeping oversized rank diagnostics explicit.
- [ ] CI run #26691 / ID `50707832158` is queued. Linux Go and Windows native Automation jobs have not produced results. No test pass is claimed.
- Latest code commit: `c0df1c4af7e18eca2cbf68edc862e85d6de63bc2`.
- Next: SAFEARRAY coordinate mapping audit for asymmetric dimensions and non-zero lower bounds, then nested ownership retry paths.

- [x] Fixed COM index vector ordering: native index slot 0 now receives the right-most portable dimension, matching the documented SafeArrayGetElement/PutElement contract.
- [x] Updated 2-D expected index order and added a 3-D asymmetric regression in the existing SAFEARRAY Windows test module.
- [ ] Latest CI validation pending; latest observed earlier run #26693 jobs were queued, and new commits have triggered additional runs. No test pass is claimed.
- Latest code/test commits: `1b6a4593ffbdfebfc3eaa1c33f70eedee98c40d5`, `4e4e9423a3b7144790069602f1838abc5c6b3add`.
- [ ] Next: native Get/Put integration round-trip coverage and nested ownership cleanup audit.

- [x] Added an Element-level native callback regression that verifies the actual index vector passed to SafeArrayGetElement for an asymmetric 3-D descriptor and confirms the decoded value.
- Additional test commit: `94ff12adc2d762f037222c8081d964f322f41bf5`.

- [x] Added `TestBuildNativeAutomationSafeArrayPutElementUsesCOMDimensionOrder`: verifies native bound descriptor reversal and the actual index vectors passed to all 12 writes of an asymmetric 3-D array.
- [x] Complements `TestNativeAutomationSafeArrayElementUsesCOMDimensionOrder`, which verifies the native read index vector.
- [ ] CI pending for latest test commit `9ed4f502782ad164876e4fce4a58051aa38b1c73`; no test pass is claimed.

- [x] Added `TestNativeAutomationSafeArrayThreeDimensionalPutGetRoundTrip`: verifies all 12 values across native PutElement/GetElement callbacks for an asymmetric 3-D array with non-zero lower bounds.
- [x] Round-trip checks use the actual COM coordinate vectors, so a consistent but incorrectly ordered encoder/decoder cannot silently pass by comparing flat indices alone.
- [ ] CI pending for the latest round-trip test commit; no pass is claimed.

- [x] Strengthened the 3-D Put/Get round-trip test to independently verify every expected COM coordinate vector for the 2×3×2 asymmetric shape.
- [ ] CI pending for latest test commit `6030942a7ed57b0aa7f5ea4cb819dbd7ced50484`; no pass/failure result has been reported.

- [x] Added `TestBuildNativeAutomationSafeArrayCleansUpWhenNestedPutFails`: nested population failure leaves no child descriptor inserted into the parent; temporary scalar VARIANT is cleared once; scope cleanup destroys nested then outer descriptor; repeated Close does not repeat successful cleanup.
- [ ] CI pending for latest test commit; no test pass is claimed.

- [x] Fixed ownership race: `AutomationResource.Disown` now rejects while the owning scope is closed/closing or has active uses, matching transfer safety rules.
- [x] Added `TestNativeAutomationSafeArrayTransferRejectedAfterScopeCloseStarts`; it verifies a transfer cannot steal the SAFEARRAY after scope teardown begins and that the scope destroys the descriptor exactly once.
- [ ] CI pending for latest commits; no local or CI pass is claimed.

- [x] Added `TestAutomationResourceDisownRejectsActiveScopeUse` in the existing `automation_resources_test.go`.
- [x] Confirmed active lease rejection preserves one registered owner; after release, Disown detaches it and subsequent scope Close does not invoke cleanup.
- [x] Reviewed nested SAFEARRAY recursive ownership and VariantClear retry ordering; existing regression `TestBuildNativeAutomationSafeArrayRetriesNestedArrayVariantClearBeforeOuterDestroy` covers the dependency-safe retry sequence.
- [ ] CI pending; no test pass is claimed.

- [x] Added `TestBuildNativeAutomationSafeArrayCleansUpThreeNestedLevelsInOwnershipOrder` to the existing SAFEARRAY Windows test file.
- [x] Verified the root -> child -> grandchild insertion chain and expected clear/destroy sequence (grandchild, child, root).
- [x] Verified repeated scope Close does not repeat cleanup.
- [ ] CI pending for this test; no pass is claimed.


## 2026-12-21 — VARIANT accessor/clear-retry checkpoint

- [x] Guard `NativeAutomationVariantArg.VARTYPE()` while `VariantClear` is executing; the accessor returns unavailable (0) rather than exposing a native layout being mutated outside the mutex.
- [x] Extend the existing `TestNativeAutomationVariantArgClearCanRetryFailure` to assert the accessor is hidden during both clear attempts, the original VARTYPE remains visible after a failed clear, and VT_EMPTY is visible after successful clear.
- [x] Keep implementation and regression in the existing Windows VARIANT source/test modules; no new test file.
- [ ] Validate Windows native Automation plus Linux full/race/Vet on Actions; no result is inferred from queued jobs.
- Source commit: `4c1925545aedaacf288d118095c184b1e8995cf5`; regression commit: `3f7de8029a0b77bce9900f60e4fd2c07ea71504f`.
- Latest documentation HEAD: `d52c099f6400f6104c03c4f505fd6fd5483732ac`; Actions run #27437 (ID `50776624300`) is queued with Linux Go 1.23 and Windows native Automation jobs queued and no execution steps. Runs #27430–#27436 are also queued at last inspection; none is a pass or a failure.
- Progress: accessor guard and retry-state regression committed; runtime/CI validation pending.


## 2026-12-21 — Host nested UDT/array cleanup audit checkpoint

- Reviewed `internal/interpreter/host_array_transaction_outcome_test.go` and the ReDim/Erase transaction paths in `internal/interpreter/arrays.go`.
- Existing tests cover array-of-UDT and UDT-with-array-field ownership graphs, independent failed object leaves, retention of the old Host value on failed replacement, retry on subsequent replacement, and exactly-once successful releases.
- No missing ownership path was established in this audit; no speculative change was made.
- Focused interpreter tests and Linux full/race/Vet remain pending runner execution. This is source/test coverage review, not an execution pass.
