# 2026-12-07 — Native ITypeInfo TYPEATTR metadata

## Delivered

Extended the Windows/amd64 native TypeLib layer with an owned-memory metadata snapshot:

- Declared the 64-bit TYPEATTR ABI layout (96 bytes) used by ITypeInfo.
- Added ITypeInfo.GetTypeAttr and paired it with ITypeInfo.ReleaseTypeAttr on every successful acquisition path.
- Copied the type GUID, TYPEKIND, function/variable/implemented-type counts, vtable size, alignment, type flags and version fields before releasing TYPEATTR.
- Added ITypeInfo.GetDocumentation using MEMBERID_NIL to obtain the type name, documentation, help context and help-file BSTRs.
- Copied BSTR contents into Go strings and released all returned BSTRs on both success and failed HRESULT paths.
- Serialized metadata access with ITypeInfo.Close so the interface cannot be released during the native calls.

## ABI and ownership notes

This implementation is Windows/amd64 build-tagged. TYPEATTR is treated as a borrowed descriptor: it is released only through ReleaseTypeAttr, not freed directly. The BSTRs returned by GetDocumentation are separately owned outputs and are released with SysFreeString after copying.

The metadata snapshot is independent of COM memory. The caller still must invoke Metadata and Close on the apartment owning the ITypeInfo pointer.

## Verification boundary

Added a size assertion test for the 96-byte TYPEATTR layout and guards for nil/closed handles. No Windows runner was available in this session, so compilation and execution on Windows/amd64 remain unverified.

## Next

Decode FUNCDESC/ELEMDESC and parameter flags/default values, then map the copied metadata and members into the existing portable `internal/typelib` model.
