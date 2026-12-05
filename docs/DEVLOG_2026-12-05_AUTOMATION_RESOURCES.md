# Development Log — Automation Resource Ownership

## Implemented

Added `AutomationResourceScope` and `AutomationResource` in the runtime package as a platform-neutral lifetime primitive for future native Automation adapters.

The scope provides:

- reverse-order cleanup, matching nested native allocation patterns;
- idempotent resource and scope close operations;
- explicit `Disown` for transferring ownership to a returned COM value or another owner;
- continued cleanup after an individual callback reports an error;
- joined errors that preserve `errors.Is` / `errors.As` inspection;
- immediate cleanup and an error when a resource is registered after its scope has closed.

The scope does not allocate native memory itself and does not replace COM AddRef/Release rules. It centralizes cleanup obligations once the Windows adapter creates native resources.

## Tests

Added coverage for reverse-order cleanup, repeated close, early release, ownership transfer, error aggregation, late registration, and nil cleanup callbacks.

## Next

Use the scope in Windows-only BSTR, SAFEARRAY, VARIANT, and interface-pointer conversion code. Native code must still define precisely which calls transfer ownership and which require VariantClear / SafeArrayDestroy / SysFreeString / IUnknown::Release.
