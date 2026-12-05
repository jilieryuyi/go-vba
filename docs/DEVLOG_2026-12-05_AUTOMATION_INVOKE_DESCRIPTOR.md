# Development Log — Automation Invoke Descriptor

## Implemented

Added `AutomationInvokeFlags`, the four standard `DISPATCH_*` flag values, `AutomationInvokeCall`, and `BuildAutomationInvokeCall`.

The descriptor combines:

- Resolved member DISPID
- Correct method / property-get / property-put / property-putref invocation flag
- Optional LCID as a separate Invoke argument
- Ordered DISPPARAMS arguments and named DISPIDs

The builder rejects unresolved member DISPIDs and unknown invocation kinds. It composes the previously added LCID resolver and DISPPARAMS layout helper, so native adapters have one validated, platform-neutral call description to translate to the Windows ABI.

## Tests

Added coverage for all four invocation kinds, property-put DISPID placement, separate LCID propagation, unresolved DISPID rejection, and unknown invocation kind rejection.

## Boundary

This is the portable contract and call assembler, not a native COM implementation. It does not call GetIDsOfNames/Invoke, allocate VARIANTARG memory, manage BSTR/SAFEARRAY/COM references, or translate EXCEPINFO. Those responsibilities belong in a Windows-specific adapter package.

## Next

Implement the Windows adapter against this descriptor, then test HRESULT/EXCEPINFO conversion and [out, retval] result normalization at the adapter boundary.
