# Development Log — Invoke Exception Preservation on Deferred-Fill Failure

Date: 2026-12-08

## Change

Added Windows/amd64 integration test `TestInvokeNativeAutomationDispatchPreservesDISPExceptionWhenDeferredFillFails`.

The test executes the full native Invoke error path:
- Native Invoke returns `DISP_E_EXCEPTION` with a deferred-fill callback.
- The callback populates WCode, SCODE, Source, and Description, then returns a failing HRESULT.
- The test verifies the original Invoke HRESULT remains represented by `AutomationExceptionError`.
- Readable partial EXCEPINFO fields remain available even though deferred fill failed.
- The deferred-fill failure remains discoverable in the joined error.
- The callback is invoked exactly once and the resource scope closes.

This covers the precedence and partial-diagnostic behavior at the integration boundary, complementing the existing lower-level partial-fill cleanup test.

## Validation

The Windows/amd64 test is committed but not executed in this environment. No gofmt, focused/full tests, race, vet, or CI pass is claimed.
