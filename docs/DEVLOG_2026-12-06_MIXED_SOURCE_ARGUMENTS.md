# Mixed positional/named source calls — 2026-12-06

## Change

Added `TestProcedureArgumentBindingSupportsPositionalThenNamedAndOmittedOptional` to `internal/interpreter/argument_binding_integration_test.go`.

The regression executes two parsed VBA calls against the same procedure:

- `Combine(NextValue(), second:=NextValue())` verifies the legal positional-then-named form, source-order evaluation, and parameter-order binding.
- `Combine(NextValue())` verifies an omitted Optional parameter is initialized from its declared default in the callee scope.

The test checks the returned values and the exact number of side-effecting argument evaluations. This complements the semantic Type Library binder and Dispatch request tests added in commits `b7fce023`, `35395680`, and `6d787848`.

## Commit

- `79a96224` — end-to-end mixed positional/named procedure-call coverage.

## CI evidence

Push workflow run `47593129670` (run 9375) completed with failure for both Go 1.23 jobs. The jobs endpoint returned `runner_id=0`, no step summaries, and no downloadable job logs. This is consistent with the previously documented runner-allocation/startup blocker; it does not establish that Go compilation or tests ran. The new regression remains unverified.

## Next

- When a runner is available, run `gofmt -l .`, `go test ./...`, and `go vet ./...`.
- Continue end-to-end Type Library invocation tests for positional-then-named calls, explicit Missing holes, and multiple Optional defaults.
- Compare external dispatch argument ordering with the shared source/Host planner, especially named-origin metadata and ByRef references.


## External-call follow-up

- Added `TestExternalMixedPositionalNamedArgumentsPreserveOptionalHoleAndSourceOrder` in `internal/interpreter/external_registry_test.go` (commit `2992c66f`). It exercises the actual external argument expression evaluator with a positional first argument, an omitted middle Optional Variant slot, and a later named argument. It asserts source-order expression evaluation, final parameter-slot placement, Missing preservation, Named origin, and source-index mapping.
- Workflow lookup for this commit had not returned a run at the time of this note. No local test execution was performed; keep this regression unverified until CI or a local Go run completes.


## Full external dispatch follow-up

- Added `TestExternalMixedPositionalNamedCallReachesDispatchInParameterOrder` in `internal/interpreter/external_registry_test.go` (commit `e30a5fce`). Unlike the previous evaluator-only test, this executes a registered Automation member through the public interpreter call path and inspects the actual `DispatchRequest`.
- The fixture calls `host.Combine(NextValue(), last:=NextValue())` against a three-parameter signature with an omitted middle Optional Variant. Assertions cover declaration-order dispatch slots, Missing metadata, Named origin, values, and exactly-once source-order evaluation.
- Push workflow run `47593329375` (run 9382) failed both Go 1.23 jobs. The jobs endpoint again returned no steps and no downloadable logs; runner allocation is not observable. This does not establish whether source compilation or tests ran. The new regression remains unverified.


## Mixed named ByRef writeback follow-up

- Added `TestExternalMixedNamedByRefArgumentsWriteBackAcrossOptionalHole` in `internal/interpreter/external_registry_test.go` (commit `3fd20234`). It calls a registered Automation member with a positional ByRef argument, an omitted middle Optional Variant, and a later named ByRef argument. The host writes through both references; assertions verify the Missing slot remains in declaration order, Named metadata is retained, and both caller variables receive their writes.
- Workflow lookup for this commit had not returned a run when recorded. No local Go execution was performed; this regression remains unverified.


## Positional/named ByRef alias identity follow-up

- Added `TestExternalMixedPositionalNamedByRefAliasesShareIdentityAcrossOptionalHole` in `internal/interpreter/external_registry_test.go` (commit `ffd2e245`). It passes one caller variable through a positional ByRef parameter and a later named ByRef parameter, with an omitted Optional middle slot.
- The dispatch host asserts both references expose the same `DispatchReferenceIdentity`, writes through the first reference, reads the updated value through the second, then writes again. The test verifies the Missing slot remains in declaration order and the caller variable receives the final aliased write.
- Workflow lookup for this commit had not returned a run at record time; no local Go test was executed. Keep this test unverified until a runner or local Go toolchain provides results.


## Multiple Optional holes in a parsed Automation call

- Added `TestExternalMultipleOptionalHolesPreserveNamedTrailingArgument` in `internal/interpreter/external_registry_test.go` (commit `f8a39019`). The parsed call `host.Combine(, , last:=NextValue())` omits two leading Optional Variant parameters and supplies the required trailing parameter by name.
- Assertions cover three declaration-order dispatch slots, both Missing/Optional flags with no references, the named trailing Long value, and exactly-once evaluation of the supplied expression.
- No local Go test was executed. Workflow lookup for this commit returned no run at record time; keep this regression unverified.


## ByVal snapshot isolation alongside repeated ByRef aliases

- Added `TestExternalMixedByValSnapshotIsolatedFromRepeatedByRefAliases` in `internal/interpreter/external_registry_test.go` (commit `b7e79e61`). The call passes the same caller variable to two ByRef parameters, also passes it to an intervening named ByVal parameter, and leaves another Optional parameter omitted.
- The host verifies the ByVal argument has no reference and retains its original value after writing through the first ByRef reference; the second ByRef reference observes the shared identity and can write the final value back to the caller.
- Assertions also cover declaration-order slots, named-origin metadata, Optional Missing, and final caller storage. No local Go test was executed; keep the test unverified pending usable CI or local Go 1.23 results.


## Host error after successful ByRef mutation

- Added `TestExternalByRefWriteRemainsVisibleWhenHostReturnsError` in `internal/interpreter/external_registry_test.go` (commit `15cea1e5`). The Automation host writes `99` through a caller-owned ByRef reference and then returns a sentinel error.
- The regression asserts that the interpreter propagates the host failure and that the successful immediate caller-storage write remains visible as `99`. This documents the current non-transactional ByRef contract: a later host error does not roll back earlier successful writes.
- No local Go test was executed. Keep the regression unverified until CI logs or a local Go 1.23 run are available.


## ByRef conversion failure preserves caller storage

- Added `TestExternalByRefWriteConversionFailurePreservesCallerValue` in `internal/interpreter/external_registry_test.go` (commit `9074fcf3`). A host attempts to write the non-numeric String `"not a number"` through a ByRef reference to a caller variable declared as Long.
- The test asserts `runtime.ErrDispatchReferenceWrite` is surfaced and the caller retains its original Long value `5`. This exercises the actual `externalVariableReference.Write` assignment boundary rather than a mock reference.
- Inspection also confirmed the parser already supports an explicit omitted argument placeholder in a member/property argument list: `items(9, ) = 11` is covered by `TestExternalDefaultPropertyExplicitMissingOptionalIndex`. It is represented as the same `runtime.Missing()` sentinel used for omitted Optional slots; it is not a distinct runtime value. The syntactic source form is explicit, but no separate explicit-Missing value category is currently represented at dispatch.
- No local Go test was executed. CI evidence is pending; do not mark this regression as passing until an actual test run is available.


## Native Automation ByRef compensation failure

- Added `TestAutomationDispatchReferenceSetReportsCompensationFailure` in `internal/runtime/automation_dispatch_reference_test.go` (commits `428618a6`, `3e4da3df`). The first caller reference accepts its forward write but rejects its compensation write; the second reference rejects its initial write.
- The test requires `WriteBack` to report both the primary write failure and compensation failure, confirms the first caller location remains partially updated when compensation cannot restore it, and confirms the second location remains unchanged. This makes the best-effort—not guaranteed—nature of multi-reference compensation explicit.
- No local Go test was executed. CI results for the latest test commit must be checked separately.


## Native ByRef synchronization continues after an individual caller write fails

- Added `TestNativeDISPPARAMSByRefSyncContinuesAfterCallerWriteFailure` to `internal/runtime/automation_dispatch_windows_test.go` (commit `bd2d3ce9`). Two native VARIANT ByRef cells are changed by the simulated COM side; the first caller reference rejects its writeback while the second accepts it.
- The test asserts `SyncByReferences` reports the first failure but still attempts and completes the second writeback. This locks in the implementation's aggregate-error/continue-through-all-arguments behavior rather than silently stopping at the first failed caller assignment.
- Existing fixture coverage also confirms failed HRESULT calls still synchronize ByRef outputs before returning the COM exception; this is deliberate because a server can populate output storage before returning failure.
- This is a Windows/amd64-specific test. No local Windows Go test was executed; CI result must be checked before treating it as verified.


## Failed Invoke preserves both HRESULT and caller ByRef writeback errors

- Added Windows/amd64 integration test `TestNativeIDispatchInvokeFixtureJoinsHRESULTAndByRefWritebackErrors` in `internal/runtime/automation_dispatch_fixture_windows_test.go` (commit `5b3d4688`). The in-process IDispatch fixture replaces a BSTR ByRef output and returns `E_FAIL`; the caller's reference deliberately rejects writeback.
- The test requires the returned error to retain both the COM HRESULT (`0x80004005`) and the independent caller writeback error, verifies the caller writer was attempted exactly once, and checks the fixture IDispatch reference count returns to its baseline after scope and wrapper cleanup.
- This confirms the `errors.Join` path in `InvokeNativeAutomationDispatch` does not hide either failure. It does not claim that failed caller writeback can be rolled back; the reference implementation controls that policy.
- No local Windows Go test was executed. CI is the remaining verification source.


## Native Invoke preserves joined writeback error identity

- Strengthened `TestNativeIDispatchInvokeFixtureJoinsHRESULTAndByRefWritebackErrors` (commit `17c30246`) to assert both the HRESULT text and `errors.Is` identity for the caller-side ByRef writeback sentinel.
- The fixture now returns a stable sentinel error rather than creating an anonymous formatted error. This verifies that `errors.Join` preserves the independent caller writeback error for programmatic inspection, not merely its rendered message.
- Also corrected the Windows fixture test import ordering. No local Windows Go test was run; the commit has no Actions run at the time of this note. Treat the regression as unverified.
- Next: inspect native VARIANT output conversion and cleanup paths when `Sync()` fails before caller writeback; add ownership-focused regressions for BSTR, SAFEARRAY, and IDispatch outputs without assuming the current refcount assertion covers all resource classes.


## Native IDispatch output cleanup when caller ByRef writeback fails

- Added `TestNativeIDispatchInvokeFixtureReleasesDispatchOutputWhenCallerWritebackFails` (commit `d5566b11`). A real native `IDispatch::Invoke` fixture replaces an `IDispatch**` value; the caller's ByRef writer then rejects publication with a stable sentinel error.
- The regression checks `errors.Is` preserves the caller error and, critically, checks COM reference counts: the newly adopted output reference must be released on the failed writeback path, while the original caller-owned reference, source wrapper, and fixture references remain balanced through scope cleanup.
- This directly covers the previously identified ownership gap in test coverage. It does not establish BSTR/SAFEARRAY cleanup behavior, which remains the next audit target.
- No local Windows Go test was run. Workflow lookup for this commit returned no run; keep the regression unverified.
- Next: add failure-path ownership tests for SAFEARRAY and BSTR output cells, then audit VARIANT output conversion for partial ownership if decoding fails midway.


## 2026-12-06 continuation — BSTR and SAFEARRAY ByRef writeback-failure cleanup

- Added two Windows/amd64 native IDispatch fixture regressions in `internal/runtime/automation_dispatch_fixture_windows_test.go` (commit `70893874`): `TestNativeIDispatchInvokeFixtureReleasesBSTRWhenCallerWritebackFails` and `TestNativeIDispatchInvokeFixtureReleasesSafeArrayWhenCallerWritebackFails`.
- Both exercise the production `InvokeNativeAutomationDispatch` path with a COM fixture that replaces the native output pointer. Caller storage rejects publication with the stable writeback sentinel. The tests assert the caller error remains discoverable with `errors.Is`, the fixture executed without an internal error, exactly one caller write was attempted, and the Automation scope closes without cleanup errors. The BSTR case includes embedded NUL and non-ASCII text; the SAFEARRAY case includes non-zero lower bounds and mixed scalar/BSTR elements.
- These tests cover scope-owned BSTR/SAFEARRAY output cells after failed caller publication. They do not independently prove allocator-level absence of leaks; that still requires Windows execution or deeper instrumentation.
- CI run `47594848161` failed both Go 1.23 jobs. GitHub returned `steps=null` and no job logs, so this is inconclusive and does not establish whether compilation/tests ran. No local Windows test was run. Keep the batch unverified.
- Next: inspect VARIANT* result conversion failure and ensure a successfully populated native VARIANT is always cleared by the scope, including unsupported VARTYPE and malformed SAFEARRAY element cases. Add a fixture where the Invoke result is deliberately unsupported and assert scope cleanup; then audit SAFEARRAY element decode/VariantClear ordering.

- Follow-up fixture correction (commit `460cedd7`): the SAFEARRAY ByRef writeback-failure case now starts from a correctly typed, allocated Variant array instead of Empty, so the regression reaches the intended native replacement/writeback path rather than failing during input marshalling. No workflow run was returned for this correction commit.


## 2026-12-06 continuation — unsupported VT_DISPATCH Invoke result cleanup

- Added `TestNativeIDispatchInvokeFixtureClearsUnsupportedDispatchResult` in `internal/runtime/automation_dispatch_fixture_windows_test.go` (commit `3ee65626`). The native fixture returns a real AddRef'd `VT_DISPATCH` result while the current result decoder intentionally rejects that VARTYPE.
- The regression verifies the conversion error is surfaced, the result object's reference count includes the VARIANT-owned reference before scope close, and closing the Invoke resource scope releases exactly that reference. It then closes the fixture/source wrappers and checks both COM objects return to their baseline fixture reference count.
- This exercises the production result VARIANT's registered `Clear` cleanup on a post-Invoke decode failure. It does not expand supported result VARTYPEs; VT_DISPATCH result decoding remains a separate compatibility task.
- Workflow lookup for commit `3ee65626fdd719d5b50574da96b05aae63207a5c` returned no run. No local Windows test was run. Keep this regression unverified until Windows CI executes with actionable logs.
- Next: add a malformed SAFEARRAY(VARIANT) result fixture that fails during element decoding after at least one element has been copied, and verify the containing result VARIANT still destroys the original SAFEARRAY. Then audit SAFEARRAY.Element so VariantClear is attempted even when decoding fails, while preserving both errors.


## 2026-12-06 continuation — SAFEARRAY element decode and cleanup

- Updated `NativeAutomationSafeArray.Element` in `internal/runtime/automation_safearray_windows.go` (commit `aaeff174`) to retain both the element conversion error and a subsequent `VariantClear` HRESULT failure using `errors.Join`. The function already attempted VariantClear after conversion; the previous branch order could hide a decode error whenever cleanup also failed. It now reports either or both errors without changing the cleanup attempt.
- Added a native IDispatch result fixture path for returning an owned `SAFEARRAY(VARIANT)` and regression `TestNativeIDispatchInvokeClearsMalformedSafeArrayResultAfterElementDecodeFailure` (commit `64095736`). The array contains a VARIANT holding a real IDispatch reference, which the current element decoder rejects. The test checks that Element clears its temporary copy and that closing the Invoke result scope destroys the original SAFEARRAY and releases its contained COM reference.
- The test is specifically a mid-array decode failure at the first element; additional coverage should add a valid first element followed by an unsupported element to prove partial Go-side copy does not affect native container cleanup.
- Workflow lookup for commit `6409573646c62ed5f239182f7f2002e3822e5213` returned no run. No local Windows test or gofmt/build was run. Keep this batch unverified.
- Next: inspect and test SAFEARRAY dimension/bounds failures, partial element-copy failures, and errors.Join identity for simultaneous decode/VariantClear failures. Then run gofmt and Windows amd64 tests when a Windows runner is available.


## 2026-12-06 continuation — partial SAFEARRAY decoding and insertion cleanup

- Strengthened `TestNativeIDispatchInvokeClearsMalformedSafeArrayResultAfterElementDecodeFailure` (commit `8b8c20f4`). The native SAFEARRAY now has two elements: a valid VT_I4 first element and a VT_DISPATCH second element that the current decoder rejects. The assertion requires the failure to identify element index 1, proving the decoder has already copied an earlier element before failing. It also checks the nested IDispatch reference count before and after closing the Invoke result scope.
- Updated `BuildNativeAutomationSafeArray` (commit `daf72a01`) to preserve both `SafeArrayPutElement` and temporary-element `VariantClear` errors via `errors.Join`. The native temporary VARIANT is still cleared after every insertion attempt; a failure in either operation no longer masks the other.
- CI for test commit `8b8c20f49a7315e2f15c5897b61c06cda26a5a27` created run `47595404907`, but both Go 1.23 jobs failed with `steps=null` and no job logs. This is insufficient evidence to determine whether compilation or tests ran; do not treat it as a code failure or a passing test. CI for `daf72a014d01f5367d45e729584ee380e9cc4dd9` was queued at the time of inspection (run `47595428353`). No local Windows amd64 test run was available.
- Next: inspect the queued run; add targeted tests around SAFEARRAY bounds/get-element failures and resource-scope retry behavior after `SafeArrayDestroy` failure. When Windows execution is available, run gofmt and the complete Windows amd64 runtime suite before treating this batch as verified.


### CI follow-up — 2026-12-06

- Workflow run `47595428353` for commit `daf72a014d01f5367d45e729584ee380e9cc4dd9` has completed with failure in both `Windows native Automation (Go 1.23)` and `Test (Go 1.23)` jobs. The GitHub job response exposes `steps=null` and no logs URL, so the failure remains unclassified (runner/setup/infrastructure versus code); it does not establish that tests executed. Both recent code commits remain unverified pending a runner with usable logs or a local Windows amd64 execution.


## 2026-12-06 continuation — retryable Automation cleanup obligations

- Changed `AutomationResource.Close` so a failed cleanup no longer marks the resource completed or discards its callback. Successful cleanup is still exactly-once; failed cleanup remains retryable. The callback is serialized under the resource mutex to prevent concurrent duplicate release.
- Changed `AutomationResourceScope.Close` to retain resources whose cleanup failed and retry them on a later Close call, while continuing to release the other resources in reverse registration order. Concurrent callers still wait for an in-progress close. Failed cleanup for a resource registered after the scope is closed is also retained for a subsequent retry, including when a Close is concurrently finishing.
- Added portable tests for resource-level retry, scope-level retry, successful resources not being released twice, continued release of other resources, and failed late-registration cleanup remaining reachable.
- Code commits: `886c2692` (retry semantics), `07d90244` (retry tests), `330082d4` (contract comments), `7df4ca69` (late-resource retention), `13a7885b` (late-resource retry test).
- Workflow run `47595599636` for the first resource retry commit failed both Go 1.23 jobs with `steps=null` and no logs URL, matching the earlier runner diagnostics. No local test run was performed. The follow-up late-registration test commit has no run visible yet. Treat this batch as unverified pending executable CI/local test results.
- Next: inspect for lock/reentrancy risks in cleanup callbacks and test concurrent failed-close/retry behavior. Then continue native SAFEARRAY bounds and SafeArrayDestroy retry coverage. Keep GoVBA focused on the VBA runtime; Office integration remains an adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — concurrent cleanup and SAFEARRAY destroy retry

- Refined `AutomationResource.Close`: cleanup callbacks now run outside the resource mutex, while an in-flight marker/channel serializes concurrent callers. This avoids holding the resource lock across OS cleanup calls; concurrent Close callers wait for the active attempt. `Disown` rejects resources currently closing.
- Corrected retry ordering in `AutomationResourceScope.Close`: retained failed resources are restored to registration order so the next reverse-order pass preserves LIFO release semantics.
- Added portable regression tests for concurrent resource Close, callback re-entry into read-only resource state, Disown during in-flight cleanup, and LIFO order across retry passes.
- Added a narrow SAFEARRAY destroy call seam and Windows/amd64 test proving failed `SafeArrayDestroy` retains pointer ownership and a later `Close` retries; successful retry clears ownership exactly once.
- Code commits: `1066c6ad` (serialized callback execution), `3a0d6063` (concurrency/order tests), `407761bf` (SAFEARRAY destroy seam), `e9c6723c` (destroy retry test).
- Workflow run `47595805704` for the resource concurrency commit failed both Go 1.23 jobs with `steps=null` and no job logs. This remains an unclassified CI/runner failure; it does not establish that tests executed. The SAFEARRAY test commit has no run visible yet. No local test run was performed; this batch is unverified.
- Next: add injectable SAFEARRAY bounds/read calls only where they materially improve deterministic HRESULT failure tests; audit zero-element and multidimensional bounds semantics against Windows SAFEARRAY contracts; then exercise VariantClear failure handling and native integration on a functioning Windows runner. Keep Office object-model integration in a future adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — SAFEARRAY bounds and element-read failure handling

- Centralized native SAFEARRAY descriptor inspection in `readNativeSafeArrayBounds`. It checks null pointers, zero dimensions, each `SafeArrayGetLBound` / `SafeArrayGetUBound` HRESULT, inverted bounds, and restores the portable model's dimension order. `Len` and `Element` now share this path; `Element` reports descriptor errors rather than collapsing them into a generic out-of-range result.
- Added narrow injectable call seams for dimension, lower/upper-bound, and element reads. A failed `SafeArrayGetElement` returns its HRESULT without calling `VariantClear` on an output VARIANT that was never successfully initialized.
- Added `nativeSafeArrayBounds` to validate both lower and upper bounds against Windows LONG and element counts against ULONG before calling `SafeArrayCreate`. This closes a prior gap where an in-range lower bound plus an out-of-range upper bound could overflow the Windows representation.
- Added Windows/amd64 tests for dimension reversal, count calculation, lower/upper-bound HRESULT failures, inverted bounds, zero-rank descriptors, failed element reads, and native LONG conversion.
- Code commits: `523c686f` (shared bounds/read path), `bfb7608d` (array count type alignment), `5441a352` (bounds and read failure tests), `cd77312a` and `0f118881` (syscall seam result arity fixes), `d48eaa27` (LONG/ULONG validation), `faabab8a` (native bounds tests), `c6558265` (upper-bound/rank tests).
- Workflow run `47596133809` for the earlier bounds/read refactor failed both Go 1.23 jobs with `steps=null` and no job logs. Later commits currently have no workflow run visible. No local Windows test run was performed; this batch remains unverified.
- Open issue retained for the next pass: establish the exact Windows SAFEARRAY representation and VBA semantics for allocated zero-element arrays before changing the portable array model. Do not infer that an inverted native upper/lower pair is necessarily a corrupt descriptor without confirming the API contract. Next also test VariantClear failure and native read cleanup on a functioning Windows runner.
- Architecture constraint unchanged: GoVBA implements the VBA language/runtime; Office object-model integration will be an adapter to the user's existing Go Office kernel.


## 2026-12-06 continuation — retry-safe VARIANT cleanup

- Fixed a partial-cleanup retry bug in `NativeAutomationVariantArgBuffer.Clear`: it now tracks initialization/ownership per slot, marks each slot cleared only after a successful `VariantClear`, and retries only slots whose clear call failed. This prevents a later retry from clearing already-released BSTR/SAFEARRAY/COM payloads a second time.
- Added the `variantClearCall` seam and routed scalar `NativeAutomationVariantArg.Clear` through it. Added Windows/amd64 tests for a failed scalar clear followed by success, and for a three-slot buffer where the middle clear fails once; the second pass must call VariantClear only for that middle slot.
- Code commits: `ca22cec0` (per-slot retry state), `6e7c59e6` (clear-call seam), `4543c41a` (buffer retry regression test), `f1a51bb4` (scalar retry test).
- Workflow runs `47596424818`, `47596446556`, `47596464211`, and `47596503951` all report failure in both Go 1.23 jobs. Although the run metadata exposes a logs URL, the jobs endpoint still returns `steps=null` and `logs_url=null`; no actionable test output is available. No local Windows amd64 test was run. Treat this batch as unverified, not as a code-test failure or a pass.
- Remaining lifecycle concern: a failed `VariantClear` for a stack-local VARIANT produced by SAFEARRAY element retrieval or temporary SAFEARRAY insertion currently has no durable owner to retry cleanup. Next work should give those temporary VARIANTs explicit resource-scope ownership or another durable cleanup owner, then test clear-failure retry without double-clearing successful slots.
- Also still open: confirm zero-element SAFEARRAY representation against Windows API/VBA semantics before changing portable array semantics. GoVBA remains a VBA runtime; Office integration stays in an adapter to the user's existing Go Office kernel.
