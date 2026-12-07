# 2026-12-07 — Native FUNCDESC and parameter metadata

## Delivered

Extended the Windows/amd64 ITypeInfo reader to enumerate function descriptors:

- Calls ITypeInfo.GetFuncDesc for each function index and always pairs successful acquisition with ReleaseFuncDesc.
- Copies MEMBERID, FUNCKIND, INVOKEKIND, CALLCONV, function flags, optional-parameter count, vtable offset and return VARTYPE.
- Reads the member name and parameter names through GetNames, and the member help string through GetDocumentation.
- Walks the borrowed ELEMDESC parameter array while FUNCDESC remains alive.
- Preserves raw PARAMFLAG bits, parameter VARTYPEs and optional/default metadata.
- Reads PARAMDESCEX's embedded VARIANT without attempting to clear or free descriptor-owned memory.
- Converts common scalar defaults (integer, floating point, Boolean, DATE, BSTR, CY, Empty, Null and Error/Missing) into the existing portable typelib.AutomationValue representation.
- Explicitly rejects BYREF/SAFEARRAY defaults and unsupported scalar VARTYPEs rather than silently corrupting or coercing them.
- Adds FunctionMembers to adapt copied function metadata to the existing portable typelib.Member/Parameter model.

## ABI checks

Added Windows/amd64 layout assertions for TYPEATTR, TYPEDESC, PARAMDESC, ELEMDESC, FUNCDESC, VARIANT and PARAMDESCEX. The expected x64 sizes are 96, 16, 16, 32, 88, 24 and 32 bytes respectively.

## Current limitations

This is a first member-level slice, not a complete TypeLib importer:

- TYPEDESC pointer and VT_USERDEFINED resolution are not yet recursively decoded; currently the raw VARTYPE is retained and unknown forms receive an explicit VARTYPE label in the portable adapter.
- Native VARTYPE DECIMAL, SAFEARRAY, BYREF and nested VARIANT defaults need dedicated safe-copy paths.
- VARDESC, implemented/source interfaces, aliases and coclass relationships are not yet imported by this reader.
- A native COM fixture test on Windows is still required to validate the vtable calls against a real registered TypeLib.

## Verification

Windows/amd64 ABI and scalar conversion tests were added. CI execution is required; do not treat source-level assertions as proof that native COM calls have passed.

## Portable model bridge follow-up

The initial reader now also exposes `FunctionMembers()`, which adapts copied native function metadata into the repository's existing `typelib.Member` and `typelib.Parameter` types. The mapping preserves DISPID, invocation form, calling-convention code, function flags, optional-parameter count, vtable offset where applicable, parameter directions/flags, by-reference status, LCID/retval markers and copied default values.

The mapping was extracted into a pure helper and covered by a focused test for method/property-get, hidden flags, stdcall metadata, optional defaults and retval/out parameters. This makes the model conversion testable without constructing a live COM object.

## Implemented-interface relationships

The native reader now also enumerates implemented-type relationships through ITypeInfo.GetRefTypeOfImplType, GetImplTypeFlags and GetRefTypeInfo. Each referenced ITypeInfo is independently released after its metadata has been copied. A portable adapter maps FDEFAULT, FSOURCE, FRESTRICTED and FDEFAULTVTABLE into the existing typelib.ImplementedInterface model, allowing a later CoClass import pass to feed the existing event-source interface resolver.

The flag mapping is covered by a platform-independent helper test. Live COM reference resolution still requires Windows integration coverage.
