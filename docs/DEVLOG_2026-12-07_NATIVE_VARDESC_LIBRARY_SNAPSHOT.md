# 2026-12-07 — Native VARDESC and complete library snapshot

## Delivered

The Windows/amd64 native TypeLib reader now includes a VARDESC pass:

- Calls ITypeInfo.GetVarDesc / ReleaseVarDesc for every exported variable descriptor.
- Copies the variable MEMBERID's name and documentation.
- Preserves the declared VARTYPE, VARKIND and raw VARFLAGS.
- For TKIND_ENUM and other constant VARDESC entries, copies supported scalar/string VARIANT payloads from the descriptor-owned VARIANT pointer.
- Does not independently VariantClear descriptor-owned constant VARIANT memory.
- Maps VARKIND to the existing portable VariableKind model.

The reader now composes type-level metadata, FUNCDESC methods/parameters, VARDESC variables/constants, and implemented-interface relationships into a portable typelib.Type via SnapshotType().

At the outer level, ITypeLib.GetLibAttr and GetDocumentation are copied into portable identity metadata. NativeAutomationTypeLibrary.Snapshot() enumerates and releases every child ITypeInfo, assembles a typelib.Library and runs Library.Validate before returning it.

## ABI checks and tests

Added x64 layout assertions for TLIBATTR (32 bytes) and VARDESC (64 bytes), plus tests for VARKIND mapping, portable library identity and combined type snapshot assembly.

## Remaining limitations

- Recursive TYPEDESC resolution and VT_USERDEFINED references are not implemented. Alias target types, typed pointers/arrays and external type-library references therefore remain incomplete.
- External referenced libraries are not yet enumerated into Library.References; implemented-interface references currently preserve names only.
- DECIMAL, SAFEARRAY, BYREF and nested VARIANT constants/defaults are not supported by the scalar decoder.
- TypeLib custom data, module-level global variables, coclass activation metadata, and native fixture integration tests remain outstanding.
- The native COM path is Windows/amd64 only.

## Verification

The source includes ABI and pure mapping tests, but they still require a successful Windows/amd64 CI run. No native runtime success is claimed until that run is green.

## Module-level globals

VARDESC entries owned by TKIND_MODULE are promoted into `typelib.Library.Variables` during library snapshot assembly. Record/interface-owned VARDESC entries remain attached to their declaring `typelib.Type`. External identities referenced by promoted globals are included in the top-level `References` list.
