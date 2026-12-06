# Canonical TypeIdentity indexes for external Automation metadata

## Scope

This is the first compatibility-preserving step toward making the external Automation object graph identity-keyed. Existing VBA-visible name indexes remain in place for legacy hosts and APIs.

## Changes

- Added `externalMembersByIdentity`, keyed by canonical `typelib.TypeIdentity.Key()`, alongside the existing name-based member registry.
- Both direct member-binding registration and atomic Type Library registration populate the identity index.
- `registeredExternalMember` now checks an exact host-provided identity before consulting the legacy name graph.
- Added `externalTypeDefinitionsByIdentity` and `ExternalTypeDefinitionByIdentity`, which returns a defensive type snapshot selected by canonical identity.
- Existing name-based lookup and duplicate-name constraints are unchanged in this incremental step.

## Regression coverage

- A host with an exact TypeIdentity resolves its external member through the identity index.
- Type definitions can be retrieved by canonical identity.
- Returned type definitions are defensive copies.

## Commits

- Identity-indexed context registries: `e5d2cbfe`
- Atomic Type Library member/type indexing: `272daf35`
- Exact identity-first member lookup and accessor: `4ea6228d`
- Regression test: `ee761826`
- Fixture metadata correction: `b8a7d502`

## Remaining work

- Migrate base/interface/source-interface graph edges from names to TypeIdentity keys.
- Add a name-to-identities multimap and make ambiguous name-only lookup fail closed.
- Remove the global duplicate object-type-name restriction only after all name-based consumers have explicit ambiguity handling.

## Verification

No local Go test/gofmt/vet result or completed CI run is confirmed for this change.
