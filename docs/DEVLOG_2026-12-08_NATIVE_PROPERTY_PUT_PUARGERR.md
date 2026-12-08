# Development Log — Native Property Put puArgErr Mapping

Date: 2026-12-08

## Change

Added Windows/amd64 integration coverage for native property assignment through `InvokeNativeAutomationDispatch`.

The fixture builds a Property Put call with positional Row, named Column, and the assigned Value. At the syscall seam it inspects the actual native DISPPARAMS:
- `cArgs == 3`, `cNamedArgs == 2`.
- First named DISPID is `DISPID_PROPERTYPUT (-3)`; the next is the named Column DISPID.
- `rgvarg[0]` is the BSTR assigned value.
- Injected `DISP_E_TYPEMISMATCH` with `puArgErr=0` resolves to the property-value slot and formats as a property-value diagnostic.

## Validation

The Windows-only fixture is committed but not executed locally. No gofmt, Windows test, full suite, race, or vet pass is claimed.
