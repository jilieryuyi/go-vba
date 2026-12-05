# Development Log — Automation LCID Resolution

## Implemented

Added `runtime.AutomationLCIDProvider` and `runtime.ResolveAutomationLCID`.

The resolver detects whether imported member metadata contains exactly one `[lcid]` parameter and obtains the locale identifier from the embedding host. It returns the LCID separately from the argument array because the native `IDispatch::Invoke` ABI carries LCID as its own parameter; it is not an `rgvarg` entry.

The resolver rejects duplicate LCID metadata and refuses to silently use LCID zero when the signature requires a locale provider. Calls whose signatures do not declare LCID do not require a provider.

## Tests

Added tests for locale propagation, signatures without LCID, missing provider rejection, and duplicate LCID rejection.

## Existing error mapping

The runtime already preserves HRESULT values through `HRESULTError` and maps known Automation HRESULTs to VBA error numbers in `MapError`. That existing path should be exercised by adapter contract tests rather than duplicated in a second mapping layer.

## Remaining

The native Windows adapter must pass the resolved LCID as the separate `IDispatch::Invoke` argument, translate EXCEPINFO into host error metadata, normalize `[out, retval]`, and preserve returned COM object identity/reference lifetime.
