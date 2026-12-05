# CoClass interface resolution

## API

Added `CoClassInterfaceSet` and `Library.ResolveCoClassInterfacesWithProvider(ctx, provider, name)`.

The result exposes:
- the resolved default interface, if declared;
- all implemented interfaces;
- source/event interfaces.

All entries use `TypeIdentity`, retaining the declaring Type Library identity.

## Resolution behavior

The resolver supports local and explicitly qualified external references, including Alias chains. Every external hop must be listed in the owning library's References and load through the provider with the exact identity and valid metadata. Alias traversal tracks the actual terminal library, preventing an external target from being accidentally qualified with the CoClass library's identity.

The resolver reconciles the explicit default-interface field with the default implemented-interface flag. Conflicting identities are rejected. Legacy source-interface names, qualified source references, and source flags on implemented-interface records are merged and deduplicated by canonical type identity.

## Tests

- External aliases resolve to the correct declaring library.
- Default and source interface projections are returned.
- Repeated source projections are deduplicated.
- Conflicting default interface identities are rejected.
- Non-CoClass input is rejected.

## Commits

- Initial resolver: `c4a0ddae`
- Preserve terminal library identity: `127bce5f`
- Deduplicate projections: `fcc09b6a`
- Tests: `92ff8036`, `2f79f01a`
- Development status updated separately.

## Verification

Pending CI. No local Go test execution is claimed.
