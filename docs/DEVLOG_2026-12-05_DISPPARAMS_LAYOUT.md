# Development Log — DISPPARAMS Argument Layout

## Implemented

Added `runtime.BuildAutomationDispatchParameters`, a platform-neutral layout step for the argument-related fields passed to `IDispatch::Invoke`.

- Named arguments are emitted before positional arguments, with their resolved DISPIDs kept in a parallel slice.
- Positional arguments are emitted in reverse parameter order, matching COM's `rgvarg` convention.
- The PropertyPut/PropertyPutRef assigned value is emitted as the first named argument and paired with `DISPID_PROPERTYPUT` (-3).
- LCID and [out, retval] slots are omitted from caller argument arrays; LCID injection remains an adapter responsibility.
- Missing named DISPIDs and malformed setter layouts are rejected before a native call is attempted.

## Coverage

Added runtime tests for positional reversal, named argument alignment, property-value ordering, hidden-slot omission, unresolved names, and missing setter values.

## Remaining

This helper prepares argument layout but does not itself resolve names through `IDispatch::GetIDsOfNames`, inject LCID, call `IDispatch::Invoke`, or normalize HRESULT/EXCEPINFO and retval results. Those remain host-adapter work.
