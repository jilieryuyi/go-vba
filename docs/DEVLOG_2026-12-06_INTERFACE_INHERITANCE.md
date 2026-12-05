# Provider-aware interface inheritance resolution

## Scope

The typelib model already stores implemented-interface declarations for interface, dispatch, and CoClass types. This change adds an explicit resolver for interface inheritance without coupling the metadata package to Windows COM or the user's Office kernel.

## API

`Library.ResolveInterfaceInheritanceWithProvider(ctx, provider, TypeReference)` returns a root-first depth-first sequence of library-qualified `TypeIdentity` values.

For each interface/dispatch node, the resolver traverses its `ImplementedInterfaces` entries. Explicit external references are loaded through the existing `Provider` contract. The resolver checks declaration in the owning library's `References`, exact identity match, non-nil result, and structural validity.

Repeated nodes in a diamond-shaped graph are emitted once. A repeated node on the active traversal path is reported as an inheritance cycle. A referenced record or coclass is rejected as an invalid interface base.

## Tests

- Cross-library base-interface traversal.
- Same-named interfaces in two libraries remain distinct by identity.
- Local inheritance cycles are rejected.
- Non-interface base types are rejected.

## Commits

- Implementation: `bf4eaa2f`
- Tests: `5b2f6b68`
- Development status: updated separately.

## Verification

CI is pending. No local Go test execution is claimed.
