# TypeIdentity-keyed external interface graph

## Scope

This increment extends the compatibility-preserving TypeIdentity migration from member/type indexes to the external object graph. Legacy name-keyed maps remain available to existing callers.

## Changes

- Added identity-keyed maps for default/base interface edges, ordinary implemented-interface edges, and source-interface associations.
- Type Library registration computes each edge key from the declaring library identity plus the target type GUID/name/kind.
- Identity-aware member dispatch now performs breadth-first traversal exclusively through the canonical identity graph. If an identity-aware host cannot resolve a member, lookup fails closed instead of falling back to a same-named type from another library.
- Source interfaces remain separate from ordinary inherited-member traversal.
- Source and implemented-interface deduplication now uses canonical identities, preserving distinct same-named interfaces from different libraries.
- Added `ExternalSourceInterfaceIdentities`, returning a defensive copy of the CoClass's source interface identities.
- Extended cross-library inheritance regression coverage to assert the exact identity edge and added source-interface isolation/copy tests.

## Commits

- Context identity graph maps: `a2f99051`
- Stage identity-keyed graph edges: `98f10856`
- Identity-only BFS dispatch: `68bf5b81`
- Source identity accessor and legacy base identity capture: `c7186b3e`
- Regression tests: `91254e37`
- Identity-based edge deduplication: `8b4e8f69`

## Remaining work

- Remove the cross-library duplicate object-type-name restriction only after name-based consumers have explicit ambiguity handling.
- Migrate default-member lookup, object type discovery, and other name-only graph consumers to identity-aware APIs.
- Review alias and BaseType resolution for qualified cross-library references.
- Add tests for same-named implemented interfaces from different libraries on one CoClass.

## Verification

No local Go test, gofmt, or vet result is confirmed. GitHub Actions status must be checked after the documentation/status commit; no passing result is claimed here.
