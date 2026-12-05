# 2026-12-05 — VARDESC variable import

## Change

- Added a first-class `Variable` model for VARDESC metadata, including name, type, optional declaring Type Library identity, VARKIND, raw VARFLAGS, value presence/value, and help string.
- Added portable `VariableKind` values for per-instance, static, constant, and dispatch variables.
- Added `VariableDescriptor` to the host-neutral importer. `LibraryDescriptor.Variables` imports module-level variables; `TypeDescriptor.Variables` imports type-level variables.
- Kept the previous `Constants []FunctionDescriptor` input and `Library.Constants []Member` output for compatibility. New VARDESC constants should use `Variables` with `VariableConstant` and `HasValue=true`.
- Exposed the standard VARFLAGS bit constants while retaining the complete raw flags field.
- Added case-insensitive `Library.FindVariable` and `Type.FindVariable` lookup methods.
- Structural validation rejects empty names/types, invalid VARKIND values, duplicate variable names, constants without values, and undeclared external type-library qualifiers.
- Provider-aware validation resolves explicitly qualified module/type variable types through the same declared-reference resolver used by method signatures.
- Deep clone now copies type-level/module-level variable slices and their optional external identity pointers. Also corrected Type.Clone to copy the existing qualified alias BaseTypeLibrary identity.

## Tests

- Module-level static and constant variables.
- Type-level per-instance variable with external type-library qualification.
- VARFLAGS preservation, value presence, and case-insensitive lookup.
- Import and clone pointer isolation for external variable and alias identities.
- Invalid VARKIND rejection.
- Provider-aware resolution of external variable types and missing-type rejection.
- Qualified alias import/validation regression.

## Commits

- VARDESC model: `933a9cdb`
- VARDESC deep clone: `20f8ccb2`, `8bda08e8`
- Importer descriptor/mapping: `7aa58a98`, `0818f73a`
- Import tests: `82588b61`, `7244a897`
- Provider-aware variable resolution: `d099a14b`
- VARFLAGS constants: `5dcbbf96`
- Validation and lookup: `30627908`, `2ab259df`, `870ede09`, `e82cbf5c`
- Alias target clone/import coverage: `d6046e60`, `7c5b160f`
- Formatting/cleanup: `a2486a8d`, `6e2992b5`, `d96f39d9`

## Verification

- Latest observed Actions run before the final docs update: `47510065416`, queued for commit `7c5b160f`.
- Recent completed runs return a failed job with `steps=null` and `logs_url=null`; this does not establish whether gofmt, tests, or vet ran. No passing test claim is made.
- Local Go execution is available in principle, but the repository checkout could not be downloaded in this environment because outbound GitHub DNS/network access is unavailable.

## Next

Add richer VARDESC semantics for typed constants and enum members, preserve variable attributes/flags through export, and build fixture-based FUNCDESC/VARDESC round-trip tests. Keep COM acquisition in a separate Windows adapter.
