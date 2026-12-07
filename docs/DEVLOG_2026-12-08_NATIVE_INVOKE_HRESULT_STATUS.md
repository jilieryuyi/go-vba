# 2026-12-08 — Native Invoke HRESULT status

## Change

`NativeAutomationDispatchParameters` now retains the result of the native `IDispatch::Invoke` call and exposes it through `InvokeStatus()`:

- `Attempted` is false until the native call returns
- `HRESULT` preserves the exact signed 32-bit HRESULT
- `Succeeded` is derived from the HRESULT success bit (non-negative signed HRESULT)

This status is intentionally separate from `ByRefStatus()`. A failing HRESULT can coexist with modified `[in,out]` arguments, and a successful HRESULT can coexist with failed caller-storage publication. The native invocation path records the HRESULT immediately after the syscall returns and continues to synchronize ByRef outputs as before.

The existing `InvokeNativeAutomationDispatch` signature and error behavior remain unchanged for compatibility.

## Tests

- `TestNativeAutomationInvokeStatusSeparatesHRESULTFromByRefSync` covers unattempted, failing HRESULT, successful HRESULT, and an independently retry-pending ByRef publication state.

## Validation

The changes were committed to `main`. This Windows/amd64-specific code and test have not been executed in this session; no passing CI result is claimed.
