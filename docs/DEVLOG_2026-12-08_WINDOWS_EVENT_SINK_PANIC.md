# 2026-12-08 — Event sink panic containment

- Wrapped native IDispatch::Invoke with the shared NativeAutomationCallbackPanicError boundary. This prevents panic(nil) from escaping the callback or being mistaken for S_OK under legacy runtime behavior.
- Split nativeEventInvokeCore from the ABI-facing wrapper. The core retains its temporary sink reference and callback-scoped ByRef cleanup defers; panic unwinding executes them before the wrapper maps the panic to E_FAIL and best-effort EXCEPINFO.
- Wrapped EXCEPINFO conversion as well. A panic while formatting or mapping a VBA-facing error is now mapped to E_FAIL.
- Added a handler panic(nil) regression to the existing HRESULT behavior test.

Validation remains pending: Actions continues to fail before runner allocation (runner_id=0, no steps), so no Windows test result is claimed.
