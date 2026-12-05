# 2026-12-05 — Native SAFEARRAY(VARIANT) pointer ByRef

## Implemented

- Added Windows/amd64 `VT_ARRAY | VT_VARIANT | VT_BYREF` support using a native `SAFEARRAY**` cell allocated with `CoTaskMemAlloc`.
- Initial VBA array contents and bounds are marshalled through the existing `BuildNativeAutomationSafeArray` implementation. The SAFEARRAY pointer is transferred into the ByRef cell, and the temporary array resource is disowned from its original scope entry.
- After Invoke, the adapter copies the final SAFEARRAY(VARIANT) contents and bounds back into the platform-neutral `AutomationValue`; the original pointer remains owned by the ByRef cell until scope cleanup.
- Scope cleanup calls `SafeArrayDestroy` on the final non-null pointer, then frees the pointer cell. If destruction fails, the pointer is retained in the cell so cleanup can be retried.
- A null SAFEARRAY pointer is represented as an empty, unallocated Automation array and can round-trip without attempting to destroy a null pointer.
- Added tests for non-zero lower bounds, replacement of the SAFEARRAY pointer, value and bounds writeback, repeated Sync, null/empty pointer handling, and DISPPARAMS integration.

## Ownership contract

For an [in,out] SAFEARRAY** call, the callee may replace the pointer. When it replaces the input array, the callee is responsible for disposing of the old array according to the COM method contract; the caller-side adapter owns and destroys the final pointer left in the cell. The adapter deliberately does not destroy the array during readback because the cell continues to own it until the Automation resource scope closes.

The implementation supports only `SAFEARRAY(VARIANT)`. Typed SAFEARRAY element VARTYPEs, SAFEARRAYs nested in other typed containers, and arbitrary custom SAFEARRAY ownership conventions remain outside this change.

## Commits

- `da4ffc81` — SAFEARRAY** pointer cell implementation
- `2b15c9d2` — correct readback/destruction separation
- `0f1195a5` — native pointer replacement and null tests
- `d06242a7` — use the Variant array accessor in writeback test
- `f5f9ddfd` — DISPPARAMS integration test
- `33af82a3` — retain final SAFEARRAY pointer until scope cleanup

## Validation

Windows-only tests were added but not executed locally. GitHub Actions run `47524353746` reports both jobs with `runner_id=0`, no runner name, and `steps=[]`; the failure occurs before a runner starts, so this is not a Go test result. No test-pass claim is made.

## Next

1. Add a local in-process COM fixture that replaces SAFEARRAY** during a real IDispatch::Invoke.
2. Audit partial Invoke failures and ensure the caller synchronizes ByRef values only under the documented HRESULT/error policy.
3. Add typed SAFEARRAY support only after the element VARTYPE conversion and destruction rules are explicitly modeled.


## In-process IDispatch ABI fixture

- Added `automation_dispatch_fixture_windows_test.go`, a Windows/amd64 in-process IDispatch vtable fixture built with `syscall.NewCallback`. The test calls the production `NativeAutomationDispatchReference.Invoke` path, so the fixture receives the real native `DISPPARAMS` layout and the real `IDispatch::Invoke` ABI.
- The fixture validates the `VT_ARRAY | VT_VARIANT | VT_BYREF` argument, destroys the incoming SAFEARRAY as the [in,out] callee, creates a replacement SAFEARRAY(VARIANT), and writes the new pointer through SAFEARRAY**.
- The test verifies the replacement lower bound, scalar and BSTR elements, exactly one Invoke callback, and the wrapper's AddRef/Release reference-count transitions.
- This is an in-process ABI fixture, not a COM-activated server and not an Office integration test. Apartment initialization, marshaling across apartments, and actual Office server behavior remain untested.
- Commit: `9bc7452f`.

- Follow-up fixture assertions now verify DISPID 77, `DISPATCH_METHOD`, and the user-default LCID at the actual Invoke callback boundary. Commit: `14ccab4a`.
- Latest Actions run `47524909457` still has both jobs at `runner_id=0`, empty runner name, and zero steps; this confirms the runner-allocation failure persists after adding the fixture.


## Native IDispatch** ByRef replacement fixture

- Extended the in-process IDispatch vtable fixture to handle `VT_DISPATCH | VT_BYREF` in addition to SAFEARRAY(VARIANT) ByRef.
- The fixture simulates the callee's [in,out] ownership contract: it releases the old IDispatch reference, obtains an owned reference to the replacement object with AddRef, and stores the replacement pointer through the `IDispatch**` cell.
- The new production-path test invokes `NativeAutomationDispatchReference.Invoke`, then verifies the old object's temporary argument reference is released, the replacement pointer is adopted without an extra AddRef, and all three fixture objects return to their original reference counts after cleanup.
- Commits: `64983852` (fixture and test), `fd282141` (use public Variant object constructor).
- This remains an in-process ABI fixture; Windows execution is pending CI runner availability.

- The dispatch-replacement fixture now deliberately returns `E_FAIL` after replacing the interface pointer. The test expects Invoke to report failure while still verifying that ByRef writeback published the replacement and that reference counts balance. This locks down the adapter's current policy of synchronizing [in,out] arguments even when Invoke returns a failing HRESULT. Commit: `24f95795`.
