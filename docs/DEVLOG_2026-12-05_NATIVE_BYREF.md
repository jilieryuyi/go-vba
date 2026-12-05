# 2026-12-05 — Native scalar VT_BYREF arguments

## Implemented

- Added a Windows/amd64 native scalar ByRef storage owner using CoTaskMemAlloc/CoTaskMemFree.
- Supported native ByRef payloads: VT_I2, VT_I4, VT_I8, VT_UI1, VT_BOOL, VT_R4, VT_R8, VT_DATE, and VT_CY.
- Connected DISPPARAMS argument construction to the interpreter's DispatchReference contract:
  - Reads the caller's value before Invoke.
  - Uses DispatchReferenceIdentity when it is non-nil and comparable.
  - Shares one native pointer for repeated aliases within the same call.
  - Encodes the corresponding VARIANTARG as VT_* | VT_BYREF.
  - Synchronizes the native value after Invoke and writes it through the original DispatchReference.
- Added tests for scalar writeback, unsupported BSTR replacement semantics, and nil guards.

## Ownership and semantics

- Each distinct caller storage identity owns one native allocation for the duration of the call.
- The native cell is registered with AutomationResourceScope and freed during scope cleanup.
- Alias arguments point to the same native allocation, preserving COM's pointer-alias behavior.
- The first wrapper encountered for an alias group performs the caller writeback; wrappers sharing an identity must obey the existing DispatchReferenceIdentity contract and expose interchangeable storage semantics.
- The adapter synchronizes ByRef values after Invoke even when Invoke returns a failing HRESULT, because a COM server may have modified [in,out] storage before reporting failure.

## Deliberate limitations

- BSTR ByRef is not supported yet because COM may replace the BSTR pointer and its allocation ownership must be handled correctly.
- VT_VARIANT | VT_BYREF, VT_DISPATCH | VT_BYREF, SAFEARRAY ByRef, records, and typed SAFEARRAYs remain unsupported.
- This is the native Windows/amd64 layer only; COM apartment and threading rules remain the caller's responsibility.

## Validation

Windows-only tests were added but require a Windows/amd64 runner. Recent Actions runs have failed and the GitHub API did not expose job steps or downloadable log blobs. No successful CI result is claimed.

## Next

1. Add native VT_VARIANT | VT_BYREF support with safe VARIANT initialization, copy, and VariantClear rules.
2. Add BSTR ByRef pointer replacement and ownership transfer.
3. Add a local IDispatch test server to verify actual COM-side mutation and aliasing.
4. Diagnose the Windows and cross-platform workflow failures from an accessible log before expanding the supported VARTYPE set.
