# 2026-12-05 — Native IDispatch::Invoke wrapper

## Implemented

Added a Windows/amd64-only synchronous IDispatch invocation entry point:

InvokeNativeAutomationDispatch(dispatch uintptr, call AutomationInvokeCall, scope *AutomationResourceScope)

It reads the IDispatch vtable pointer and invokes slot 6 with this, DISPID, IID_NULL, LCID, DISPATCH flags, native DISPPARAMS, result VARIANT, EXCEPINFO, and puArgErr.

The caller retains ownership of the COM interface reference and is responsible for COM apartment initialization/thread affinity. The wrapper does not call AddRef/Release or CoInitialize/CoUninitialize.

## Result and exception handling

Supported scalar/BSTR result VARIANTs are copied into the portable AutomationValue model and converted to VBA Variant before returning. The result VARIANT remains registered with the supplied resource scope for VariantClear.

EXCEPINFO uses an explicit Windows/amd64 ABI layout. BSTR source/description/help-file fields are copied with SysStringLen (embedded NUL is preserved) and then freed with SysFreeString. Deferred fill-in callbacks are invoked before reading EXCEPINFO. puArgErr is reported as a zero-based index for DISP_E_TYPEMISMATCH and DISP_E_PARAMNOTFOUND.

OLE DATE results before the epoch and object/SAFEARRAY/ByRef result types remain unsupported.

## Tests added

Windows/amd64 tests cover EXCEPINFO size/offsets, scalar result decoding, counted BSTR result copying, EXCEPINFO text copying/cleanup, and positive OLE DATE round trips.

## Explicit boundaries

This is a native call primitive, not yet the complete interpreter-facing COM adapter. It does not own the IDispatch pointer, initialize COM apartments, marshal across threads, support VT_BYREF pointer cells, SAFEARRAY, VT_DISPATCH result wrappers, or guarantee interpreter-level transactional ByRef writeback. The caller must keep the supplied AutomationResourceScope open through the call and close it on all paths.

## Validation

Windows compilation/tests have not run successfully in this environment. GitHub Actions reports failed jobs without step/log metadata, so no passing build/test result is claimed.

## Next

Implement native ByRef storage cells and SAFEARRAY ownership, add an explicit COM interface wrapper/AddRef/Release policy, and integrate this primitive with the interpreter external-dispatch contract using panic-safe resource-scope cleanup.