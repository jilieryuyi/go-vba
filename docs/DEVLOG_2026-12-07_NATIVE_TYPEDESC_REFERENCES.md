# 2026-12-07 — Recursive native TYPEDESC and qualified references

## Delivered

The native Windows TypeLib reader now resolves recursive TYPEDESC forms instead of reducing every descriptor to its top-level VARTYPE:

- VT_PTR recursively resolves its target and preserves pointer shape.
- VT_SAFEARRAY recursively resolves its element type and records array shape.
- VT_CARRAY reads ARRAYDESC, validates its dimension count, and preserves the element type and rank.
- VT_USERDEFINED calls ITypeInfo.GetRefTypeInfo, copies the referenced type name, calls GetContainingTypeLib, and captures the referenced TypeLib GUID/version/LCID.
- A depth limit prevents malformed descriptor trees from causing unbounded recursion.

The resolved type names and library identities now flow into FUNCDESC return values, parameters, VARDESC variables, and TYPEATTR alias targets. Implemented-interface relationships also carry their containing TypeLib identity.

NativeAutomationTypeLibrary.Snapshot now collects all external identities used by aliases, members, parameters, variables and implemented interfaces, de-duplicates them by portable identity key, sorts them deterministically, and declares them in typelib.Library.References before validation.

The portable model now distinguishes TKIND_UNION from TKIND_RECORD using the new KindUnion type kind.

## Tests

Added pure descriptor tests for nested pointer, SAFEARRAY and multidimensional CARRAY descriptors, malformed/null descriptors, recursion depth, external-reference propagation and alias mapping. Added ARRAYDESC ABI size assertion (32 bytes on Windows/amd64).

## Limitations

- CARRAY bounds are structurally validated and rank is preserved, but individual bound lengths/lower bounds are not yet exposed in the portable model.
- User-defined references are qualified by TypeLib identity and type name; recursive expansion of referenced alias definitions is intentionally deferred to a graph-level resolver to avoid cycles.
- VT_SAFEARRAY and VT_PTR preserve a readable type shape in the existing string-based member model; richer structured type nodes would be needed for exact round-tripping of every nested combination.
- DECIMAL, BYREF/ARRAY default VARIANT payloads and live Windows TypeLib fixture coverage remain outstanding.
- CI remains required to validate Windows ABI calls and the complete package build.

## Verification

Pure mapping and descriptor tests have been added but have not been executed in this environment. No Windows native test pass is claimed.

## Follow-up safety corrections

- Corrected ARRAYDESC's flexible-bound offset and asserted the x64 size.
- HREFTYPE is treated as an opaque token; zero is not assumed to mean null.
- Avoided unnecessary reads from the flexible SAFEARRAYBOUND tail and release a partial ITypeLib output if GetContainingTypeLib fails.
- The latest GitHub check-run metadata shows empty steps, runner_id=0 and a roughly three-second lifetime for both jobs. This is a runner-allocation/dispatch failure before the workflow steps, not a diagnostic Go test result.
