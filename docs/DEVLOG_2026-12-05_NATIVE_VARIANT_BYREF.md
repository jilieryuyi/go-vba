# 2026-12-05 — VT_VARIANT ByRef replacement

## Implemented

- Extended the Windows/amd64 native ByRef cell to support `VT_VARIANT | VT_BYREF`.
- Allocates a full 24-byte native VARIANT cell on Windows/amd64; scalar ByRef cells retain their eight-byte allocation.
- Initializes the pointed-to VARIANT from the caller's current Automation value.
- Reads the complete native VARIANT after Invoke, including replacement with BSTR or SAFEARRAY(VARIANT), then publishes the decoded value to the reference cell and caller writer.
- Clears the pointed-to VARIANT with VariantClear before releasing its native storage, so replacement BSTR/SAFEARRAY resources are not abandoned.
- Added `DispatchArgument.AutomationType` as optional declared COM VARTYPE metadata. Zero preserves inference from the current Variant; `VT_VARIANT` explicitly requests replaceable Variant ByRef semantics.
- Updated Windows DISPPARAMS marshalling to honor the declared base VARTYPE.
- Added Windows tests for native VARIANT replacement with BSTR and for the dispatch argument path.

## Semantics

- `VT_VARIANT | VT_BYREF` points to a full VARIANT structure, not to the payload union.
- The COM server may replace the entire VARIANT and change its contained VARTYPE.
- The reference cell is declared as VT_VARIANT, so its final payload may be a different supported Automation type than the initial payload.
- VariantClear owns cleanup of the final contained BSTR/SAFEARRAY value.

## Limitations

- This does not yet implement `VT_BSTR | VT_BYREF` or `VT_DISPATCH | VT_BYREF` pointer replacement.
- The existing scalar ByRef path still supports only its enumerated fixed-width types.
- Native behavior requires Windows/amd64 execution; no local Windows runtime is available in this development session.

## Validation

Windows-only tests were added for the new paths. The latest GitHub Actions runs in this repository have reported failures, but the GitHub job API has not exposed step-level details or downloadable logs. This change is committed to main; no successful CI result is claimed.

## Next

1. Add BSTR** ByRef support, including SysAllocString/SysFreeString replacement ownership.
2. Add IDispatch** ByRef support with AddRef/Release and the existing owned dispatch-reference wrapper.
3. Add a small in-process IDispatch test server or native test fixture to validate actual COM writes, aliasing, and failure HRESULT behavior.
4. Revisit ByRef writeback policy against VBA's variable coercion and [in,out] semantics.


## Follow-up safety correction

- Explicitly zero-initialize the 24-byte native VARIANT cell immediately after CoTaskMemAlloc. CoTaskMemAlloc does not guarantee zeroed storage; calling VariantClear on an uninitialized header could interpret arbitrary bytes as owned pointers. The cell now starts as VT_EMPTY before its initial value is marshalled.
