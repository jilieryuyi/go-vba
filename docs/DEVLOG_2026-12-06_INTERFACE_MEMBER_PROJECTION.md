# Inherited interface member projection

## API

Added:

- `InterfaceMember`: one member plus the `TypeIdentity` of the interface that declares it.
- `Library.ResolveInterfaceMembersWithProvider(ctx, provider, reference)`: resolves the inheritance chain and returns every member in root-first depth-first order.
- `FindInterfaceMembers(members, name, invokeKind)`: performs case-insensitive name matching and optional exact invocation-kind filtering.

## Semantics

The projection intentionally does not collapse same-named members. A derived declaration and a base declaration with the same VBA name can have different DISPIDs and invocation metadata; dropping either one would hide information needed by later binding and dispatch stages. Property Get/Put/PutRef accessors are likewise retained as separate declarations.

Each returned member carries its declaring interface identity. Member records and nested parameter metadata are cloned so callers do not receive mutable slices owned by the provider snapshot.

## Alias-aware inheritance

Interface traversal now follows local aliases and aliases whose targets are in explicitly referenced external Type Libraries. Each external hop uses the owning library's References declaration and the shared validated provider-loading path. Alias cycles are detected by library-qualified type identity.

The root external-library load now propagates the actual loading/validation error instead of replacing it with a generic nil-library message.

## Tests

- Root-first member projection and declaring interface identity.
- Same-named members with different DISPIDs remain independently queryable.
- Property Get and Put accessors remain separate.
- Name lookup is case-insensitive and can filter by invocation kind.
- Local alias and cross-library alias inheritance.
- Alias cycle rejection.

## Commits

- `1593a77d`: member projection API.
- `24c397b0`: Alias-aware interface inheritance.
- `acb9bedb`: member projection tests.
- `85f3f049`: Alias inheritance tests.
- Development status updated separately.

## Verification

Pending GitHub Actions. No local Go test execution is claimed.
