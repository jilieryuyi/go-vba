# Canonical semantic type descriptor registry

## Scope

This increment turns the canonical `TypeIdentity` work into a project-level declaration index. It remains a semantic metadata layer: it does not allocate runtime values, load COM objects, or implement an Office object model.

## Changes

- Added `TypeDescriptor`, carrying canonical identity, resolved type metadata, and its declaration symbol.
- Added `TypeRegistry`, indexed by exact canonical identity with a deterministic secondary name index.
- Registry construction includes project Enum, UDT, and Class declarations plus external Automation type declarations already represented in the project scopes.
- `ProjectScopes.TypeRegistry`, `LookupType`, and `LookupTypesByName` expose exact-identity and ambiguity-aware lookup.
- Name lookup deliberately returns all declarations; it does not silently choose one or bypass VBA visibility rules.
- Duplicate registration of the same symbol identity is idempotent; conflicting descriptors for one identity are rejected.

## Regression coverage

- Project scope construction registers Enum, UDT, and Class descriptors.
- Exact identity lookup returns the corresponding descriptor.
- Same-named UDT declarations in different modules remain distinct registry entries.
- Existing local type resolution continues to honor scope and visibility rules despite name-index multiplicity.

## Files

- `internal/semantic/type_registry.go`
- `internal/semantic/project_scopes.go`
- `internal/semantic/types_test.go`

## Verification

No local Go test or formatting run is available in this workflow. GitHub Actions must be checked for actual runner allocation and executed test steps; a workflow result without steps is not evidence of test execution.

## Next

- Preserve all same-named external Type Library declarations in the identity registry, even where legacy name lookup remains first-match/ambiguity constrained.
- Add field-level descriptors for UDT members, including resolved element type and array storage shape.
- Feed validated descriptors into a host-neutral runtime type registration contract.
