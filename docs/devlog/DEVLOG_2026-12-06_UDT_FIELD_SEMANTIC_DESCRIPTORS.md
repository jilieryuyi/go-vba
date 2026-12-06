# UDT field semantic descriptors

## Scope

This increment extends the project type registry with ordered, resolved UDT field metadata. It is a semantic representation only: it does not calculate native ABI offsets, allocate runtime records, or depend on an Office host.

## Implemented

- Added `UDTFieldDescriptor` with source name, declaration index, resolved element type, storage kind, optional array shape, and fixed-length string metadata.
- UDT fields are resolved in their declaring module's scope.
- Scalar fields use inline storage metadata.
- Fixed and dynamic arrays retain their `ArrayTypeDescriptor`, including element identity and bounds/rank where statically known.
- Implicitly typed fields are represented as Variant.
- Unresolved field types and invalid array declarations are retained with `TypeResolved=false`, `StorageKind=Unknown` where appropriate, and a resolution error string. This is deliberate: building a scope index must not prevent the semantic diagnostic phase from reporting malformed source.
- Added descriptor validation plus case-insensitive `LookupField` and declaration-index `FieldAt` accessors.

## Tests added

- Scalar and dynamic-array field metadata.
- Array element identity consistency.
- Case-insensitive field lookup and declaration-index lookup.
- Descriptor validation.
- Invalid array storage metadata rejection.
- Retention of unresolved UDT field declarations without aborting scope construction.

## Files

- `internal/semantic/type_registry.go`
- `internal/semantic/types_test.go`

## Verification

No local Go test execution or gofmt run was performed in this workflow. GitHub Actions runs observed during this batch failed before runner allocation (`runner_id=0`, zero steps), so the changes remain unverified by CI.

## Next

- Add a normalized field storage/shape model suitable for layout planning without conflating semantic resolution with ABI.
- Connect UDT field descriptors to the existing interpreter-side UDT declaration identity and layout metadata through a host-neutral adapter contract.
- Ensure project-reference types and Type Library aliases resolve to canonical descriptor identities without name-only collisions.
