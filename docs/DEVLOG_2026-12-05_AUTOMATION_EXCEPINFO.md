# Development Log — Automation EXCEPINFO Mapping

## Implemented

Added the portable `AutomationExceptionInfo` structure and `NewAutomationExceptionError`.

The helper converts native Invoke failure details into the existing runtime error chain:

- EXCEPINFO SCODE is retained as an `HRESULTError` and classified by the existing HRESULT-to-VBA mapping.
- When SCODE is absent, nonzero EXCEPINFO Code is used as the host/VBA error number.
- Source, Description, HelpFile, and HelpContext are preserved in HostError.
- When EXCEPINFO is absent, the original Invoke HRESULT is retained directly.

SCODE takes precedence over Code, matching the COM EXCEPINFO distinction between an HRESULT and an application-specific code.

## Tests

Added tests for SCODE mapping and HRESULT preservation, wCode fallback, Invoke HRESULT fallback, and missing EXCEPINFO.

## Boundary

This helper does not own native BSTR memory or call EXCEPINFO::pfnDeferredFillIn. A Windows adapter must copy the BSTR fields into this portable value before calling `SysFreeString` / clearing native EXCEPINFO, and must run deferred fill-in when required by the native contract.

## Next

Implement native Windows IDispatch invocation and VARIANT conversion, then normalize `[out, retval]` and returned COM object identity.
