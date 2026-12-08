# Development Log — Deferred EXCEPINFO Through Native Invoke

Date: 2026-12-08

## Change

Added a Windows/amd64 integration test that drives `InvokeNativeAutomationDispatch` through the native syscall seam and returns `DISP_E_EXCEPTION` with a deferred-fill callback.

The callback populates all three EXCEPINFO BSTR fields plus WCode, SCODE, and HelpContext. The test asserts:
- Deferred fill is invoked exactly once for `DISP_E_EXCEPTION`.
- The returned `AutomationExceptionError` preserves the Invoke HRESULT and every deferred EXCEPINFO field.
- The resource scope can close successfully after the failure path has copied and cleared the EXCEPINFO BSTRs.

This complements the lower-level one-shot callback and partial-population cleanup tests by exercising the complete native Invoke error path.

## Validation

The Windows-only integration test is committed but not executed locally. No gofmt, Windows test, full suite, race, or vet pass is claimed.
