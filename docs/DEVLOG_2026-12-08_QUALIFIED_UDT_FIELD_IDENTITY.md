# Development log — qualified UDT field identity

Date: 2026-12-08

## Problem

The semantic type registry and UDT dependency graph still resolved UDT fields through the declaring project's local `ProjectScopes`. This discarded explicit project aliases on fields. Imported UDT descriptors had an additional namespace hazard: their fields must be resolved using the resolver belonging to the imported UDT's owning project, not the consuming project's aliases.

## Changes

- `buildUDTFieldDescriptors` now accepts the owning project's reference resolver.
- `resolverForProjectScopes` selects the resolver snapshot by the `ProjectIdentity` of the scopes being indexed, including transitive project resolvers.
- Scalar qualified fields resolve through `ResolveQualifiedTypeReference`.
- Qualified array fields resolve their element identity through the reference graph and validate array shape/bounds separately before attaching the real element type.
- Reference-graph finalization now binds each project's declaration metadata with that project's resolver instead of calling the scope-only binder.
- `BuildUDTDependencyGraph` resolves qualified field edges using the declaring project's resolver and classifies array storage independently of the qualified element name.

## Regression coverage

Added `TestQualifiedUDTFieldsRetainReferencedTypeIdentity`:
- Consumer UDT scalar and dynamic-array fields refer to a type in a referenced project.
- Registry field descriptors and array element descriptors must retain the external project identity.
- The dependency graph must contain the correct edge to the referenced type.
- A referenced project's exported UDT uses its own alias to a second project; when imported into the consumer, its descriptor must still resolve through the owning project's alias namespace.

## Validation

Changes committed, but no local Go toolchain/test execution is available in this session. CI status is recorded in the session handoff. No formatting, build, unit-test, race, or vet success is claimed.

## Commits

- UDT field resolution: `73ceed8aef620be9a8fef979004629bb81f6e2fe`
- Referenced-project declaration binding: `a68452ddfc4d1d390bf4e035fbe04138c8accf15`
- Dependency graph resolution: `6dc348ca63e0dfb0e7ed405a95fd8092552c2be1`
- Direct and nested-owner regression coverage: `06033e32a42c4c723c8536d34c654eef2c3b097f`, `3551f603608381654ea5360b86318626a40a9788`
