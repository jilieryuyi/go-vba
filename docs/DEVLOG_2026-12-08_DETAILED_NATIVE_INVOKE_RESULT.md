# 2026-12-08 — Detailed native Invoke result

## Change

Added `InvokeNativeAutomationDispatchDetailed`, returning `NativeAutomationInvokeResult` with three independent fields:

- `Value`: the converted Invoke result (meaningful when the returned error is nil)
- `Invoke`: whether native Invoke returned and its exact HRESULT/success bit
- `ByRef`: the synchronization outcome after the native call

The detailed entry point returns its status snapshot even when the COM server returns a failing HRESULT or ByRef publication fails. The existing `InvokeNativeAutomationDispatch` API delegates to the same implementation and preserves its original `(Variant, error)` signature.

This makes the distinction observable to callers: `Invoke.Succeeded` and `ByRef.Complete` are not interchangeable. In particular, the invocation layer continues its existing behavior of synchronizing ByRef outputs after a failing HRESULT.

## Tests

- Updated `TestInvokeNativeAutomationDispatchMapsEXCEPINFOAndRawArgumentIndex` to use the detailed entry point and assert that a failing `DISP_E_TYPEMISMATCH` HRESULT is reported independently from completed ByRef synchronization.
- `TestNativeAutomationInvokeStatusSeparatesHRESULTFromByRefSync` covers the status snapshot model directly.

## Validation

Committed to `main`. The tests are Windows/amd64-specific and were not executed in this session. CI has not yet reported a successful run for these changes.
