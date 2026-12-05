# 2026-12-05 — Native DISPPARAMS assembly

## Implemented

Added a Windows/amd64 native DISPPARAMS structure with the expected 24-byte layout:

- rgvarg pointer at offset 0
- rgdispidNamedArgs pointer at offset 8
- cArgs at offset 16
- cNamedArgs at offset 20

`BuildNativeAutomationDispatchParameters` converts the already COM-ordered portable argument list into a contiguous native VARIANTARG buffer, copies named DISPIDs into retained backing storage, and fills the native counts.

Missing arguments become VT_ERROR / DISP_E_PARAMNOTFOUND. ByRef arguments are rejected explicitly until native pointer-cell storage exists; they are never silently passed by value.

The wrapper exposes `KeepAlive` to retain the descriptor, VARIANTARG backing array, and named-DISPID slice through a synchronous COM call.

## Tests

Windows/amd64 tests cover DISPPARAMS size and offsets, rgvarg buffer pointer, named DISPID pointer/count, Missing encoding, and explicit ByRef rejection.

## Boundary

This does not yet call IDispatch::Invoke. The COM interface pointer lifetime, vtable call, native EXCEPINFO, VT_BYREF storage, SAFEARRAY, and interface AddRef/Release remain unimplemented.

## Validation

No Windows build or test success is claimed. Current GitHub Actions jobs report failure but provide no step/log metadata, and the local environment cannot checkout the repository for Go validation.

## Next

Implement the synchronous IDispatch::Invoke vtable wrapper, HRESULT/EXCEPINFO translation, and result VARIANT ownership. Then add native ByRef cells and SAFEARRAY support.
