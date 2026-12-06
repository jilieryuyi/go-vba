# Same-named external interfaces across Type Libraries

## Scope

Allow separate Type Libraries to declare interfaces with the same VBA-visible name while retaining exact dispatch, query, and returned-interface identity. CoClass names remain globally unambiguous.

## Implementation

- Registration now distinguishes duplicate interface names from duplicate canonical identities. A repeated identity is still rejected; different interface identities may share a name.
- Identity-keyed type definitions, member bindings, and inheritance/source-interface graphs remain authoritative.
- Legacy name indexes retain the first declaration and are treated only as compatibility conveniences; later same-named declarations do not overwrite the first name graph.
- Added `QueryExternalInterfaceByIdentity`, which creates a typed interface view carrying its canonical identity.
- Added `ExternalInterfaceIdentityMembershipProvider` with `ImplementsVBAInterfaceIdentity(identityKey)`. This is the unambiguous host capability for objects implementing same-named interfaces from multiple libraries.
- Identity-qualified interface views forward their own identity into dispatch lookup.
- Cross-library return projection now prefers exact identity membership and falls back to the existing per-interface identity provider only when it can prove the requested identity.

## Regression coverage

- Register two Type Libraries that each declare `IShared`, with different library identities and interface GUIDs.
- Query both views by canonical identity and invoke `Run`; each dispatch resolves to its own binding.
- Reject identity-qualified lookup when the host can only claim the ambiguous name and cannot prove exact interface membership.

## Commits

- `2f811a4a` — permit identity-distinct same-named interfaces
- `e3ecf8ed` — track duplicate declarations by canonical identity
- `c4e87ccc` / `d8f5b113` — identity-qualified interface views and compatibility
- `47433df5` / `78133903` — identity-preserving return projection and stable name graphs
- `b0dbdfa6` / `572ad714` / `46f53ffb` — duplicate-name regression and exact membership contract
- `10e851ac` — cross-library return validation by exact membership
- `7062225c` / `d0a2a36d` — end-to-end dispatch regression
- `9841328d` / `176bddfd` — reject ambiguous name-only queries

## Verification

No local `go test`, `gofmt`, or `go vet` execution was available during this session. CI status must be checked before treating the changes as verified.

## Identity-keyed inheritance validation follow-up

- Added cycle validation over `externalObjectBasesByIdentity`, independent of the legacy name graph.
- The name graph now preserves its first edge for duplicate interface names instead of allowing later libraries to overwrite it.
- Added a regression that detects an inheritance cycle between two same-named interfaces from different Type Libraries.
- Commits: `ccce9d34` (identity graph validation), `891b4542` (cycle regression).

## Identity-aware default-member resolution

- `registeredExternalDefaultMember` now starts from the object's canonical TypeIdentity and reads the matching type definition from the identity index.
- Default-member search traverses the identity-keyed base and implemented-interface edges in deterministic breadth-first order.
- An object that exposes an explicit type identity no longer falls back to a same-named type's default member when no identity-graph match exists.
- The same-named interface regression now marks `Run` as a default member and checks both explicit `sharedX.Run()` dispatch and implicit `sharedX()` dispatch.
- Commits: `283418ef` (identity-aware default lookup), `daffbc91` (regression), `4461651a` (identity graph traversal).

## Default-member identity follow-up

- Default-member discovery now starts from the receiver's canonical identity and traverses the identity-keyed base/interface graph, in the same deterministic order as ordinary member lookup.
- Explicit host identities no longer fall back to a same-named type's default member.
- Regression coverage invokes the default member through both same-named interface views.
- Commits: `283418ef`, `daffbc91`, `4461651a`.

## Identity member-index key correction

- Corrected the identity-keyed member index to use `InvokeKind` as its inner key, matching the lookup contract in `registeredExternalMember`.
- The name compatibility index intentionally retains the composite registration key so same-named declarations from separate libraries can coexist.
- Updated registration, transactional preflight, and commit paths consistently.
- This correction is necessary for identity-qualified dispatch to find the binding after the TypeIdentity graph has selected the correct declaration.
- Commit: `7fad6d5b`.

## CoClass multi-interface metadata and ambiguity-aware lookup

- Added `ExternalDefaultInterfaceIdentity` and `ExternalImplementedInterfaceIdentities` so adapters can retrieve a CoClass's canonical default interface and all additional non-source interfaces without relying on names.
- The implemented-interface result puts the default interface first, then preserves Type Library declaration order for additional interfaces. Source interfaces remain separately queryable through `ExternalSourceInterfaceIdentities`.
- Added `ExternalTypeDefinitionIdentitiesByName`, `ExternalTypeDefinitionsByName`, and strict `ExternalTypeDefinitionByName`. The strict singular API fails closed when multiple declarations share a VBA-visible name; the legacy accessor remains for compatibility.
- Registration now rejects duplicate canonical TypeIdentity values even when declarations use different names, and preflight rejects identities already present in the target project context before mutating any registry.
- Added regressions for CoClass default/additional/source interfaces, ambiguous name lookup, defensive snapshots, and duplicate canonical identity atomicity.
- Commits: `9a2b5377`, `7ce4d94d`, `1d3f8cbb`, `b40b20c2`, `2116f304`, `c4e63ab7`.

## CoClass activation identity propagation

- Extended `CoClassActivation` with canonical CoClass and default-interface identities, plus ordered non-source and source interface metadata.
- Added `CoClassInterfaceIdentity` to preserve interface name, canonical identity, default/source flags, restricted status, and default-vtable status for the host adapter.
- Factory registration now resolves qualified interface references from the declaring library or an already registered referenced Type Library. It no longer assumes the default interface must be a local name-only type.
- Activation validates the returned object's default interface by exact identity membership when available. A name-only host is rejected if that interface name is ambiguous across registered Type Libraries.
- Added tests for activation metadata, additional/source interface flags, ambiguous default-interface rejection, exact identity acceptance, and a qualified cross-library default interface.
- Commits: `e92dcd3c`, `ed048b67`, `7dbee888`, `4bf0ffd9`, `9af49bd1`.

## CoClass activation validates the complete implemented-interface set

- Activation now validates every ordinary implemented interface, not only the default interface.
- Exact identity membership is preferred. Per-interface identity reporting is accepted when it matches; ambiguous names fail closed if the host cannot disambiguate them. Legacy name membership remains supported for unambiguous declarations.
- Source interfaces are carried as activation metadata but are not treated as ordinary object interfaces; event connection-point setup remains the adapter's responsibility.
- Added coverage for multiple ordinary interfaces and source-interface flags in activation metadata.
- Commits: `04e72791` (complete membership validation), `0cefbb2f` (multi-interface host fixture).

## Activation metadata isolation and cross-library interface coverage

- Added `CoClassActivation.clone()` and pass a detached metadata snapshot to each host factory invocation. The runtime retains its own immutable validation view, so a factory cannot rewrite interface names/identities or append fake interfaces to weaken post-activation checks.
- Added a regression where the factory deliberately mutates the activation slice and returns an object missing the required secondary interface; activation must still reject it.
- Added cross-library coverage for a CoClass whose default, additional, and source interfaces all come from a referenced Type Library. Exact identities and interface flags are verified, while source interfaces remain separate from ordinary membership checks.
- Commits: `6b2cf750` (metadata isolation), `39e28046` (mutation regression), `6ee15209` (cross-library interface regression).
- CI for `6ee15209` was queued as run `47589091430` at the time of this update; results are not yet known.

## CoClass factory registration lifecycle and interface-role validation

- `RegisterTypeLibraryCoClassFactory` now uses the project execution coordinator, matching external Type Library/member registration: it rejects registration after the project graph is frozen or while execution is active, and checks call/execute depth before publishing aliases.
- Alias publication remains at the end of registration, after Type Library and interface metadata validation, so a rejected registration cannot partially install name/CLSID/ProgID factories.
- Added a regression asserting a frozen project graph rejects CoClass factory registration and receives no partial aliases.
- Tightened interface-role checks so a canonical interface identity cannot be accepted in both ordinary and source-interface collections.
- Commits: `eaff39c6`, `1f8e19b2`, `07c53570`.
- CI run `47589415399` failed in both Windows and Go test jobs; GitHub again returned no step summaries or downloadable logs. Cause remains unknown and this batch is not verified.

## Shared identity-aware Type Library reference resolver

- Added `resolveRegisteredTypeReference` in `internal/interpreter/external_type_resolver.go` and switched CoClass interface resolution to use it.
- Local references resolve only within the declaring library. Qualified external references must match an entry in the declaring library's `References` list and an exact registered library identity.
- The resolver rejects missing libraries/types, ambiguous same-name declarations within one library, and registry entries whose map key disagrees with the canonical identity recomputed from the type definition.
- No global name-only fallback is permitted; the returned type is cloned so callers cannot mutate the registered definition.
- Added tests for local and qualified resolution, unreferenced libraries, missing types, ambiguity, and inconsistent identity keys.
- Commits: `a9588676`, `6510108f`, `737e90d6`.

### Resolver follow-up correction

- Corrected the external registry clone assignment in `resolveRegisteredTypeReference` to copy the returned `*typelib.Type` into the value snapshot. This is a compile-time type correction discovered during source review after the initial CI run.
- Follow-up commit: `f964f4fb`. No workflow run was returned for this follow-up commit at the time of inspection; the earlier resolver batch run `47589629709` failed in both jobs with no step summaries or logs, so validation remains pending.

## Cross-library interface base resolution

- Migrated external interface relationship resolution to the shared `resolveRegisteredTypeReference` helper. Batch registration builds a temporary canonical type-definition view across already-registered and incoming libraries, allowing forward references within a registration batch while retaining exact library identity.
- Cross-library references must still be explicitly declared in the referring library's `References`; unresolved, ambiguous and inconsistent identities fail closed.
- Interface/dispatch `BaseType` now honors `BaseTypeLibrary`, resolves cross-library bases through the same helper, and stores both the readable base name and canonical base identity.
- Added `TestRegisteredExternalMemberResolvesQualifiedCrossLibraryBaseType` to verify the identity-keyed and legacy inheritance edges.
- Commits: `86641829`, `d3a2704d`, `459ab17e`.

### CI observation for cross-library base resolution

- Workflow run `47589957144` (run 9307) completed with failures in both Windows native Automation and Go test jobs.
- GitHub returned neither step summaries nor downloadable job logs. The cause cannot be determined from available diagnostics; this batch remains unverified.

## Qualified member type-reference validation

- Registration now validates explicitly qualified member return types (`ReturnTypeLibrary`) and parameter types (`Parameter.TypeLibrary`) against the exact referenced Type Library identity using the shared type-reference resolver.
- Added a dedicated identity-indexed metadata registry for every registered Type Library type, not only callable object interfaces. This preserves record/enum/alias targets for later registration batches without polluting the object-interface lookup indexes.
- Added tests for successful parameter and return type references when the referenced library was registered in an earlier batch, and for rejection of a missing qualified parameter type.
- Commits: `f6cfd9b8`, `69253546`, `6a73fa9c`, `b4741fca`, `b08f332b`.

### CI observation for qualified member type references

- Workflow run `47590368422` (run 9318) failed in both Go Test and Windows native Automation jobs.
- GitHub again returned no job logs or step details. The implementation is committed, but automated validation remains unverified; no claim of passing tests is made.
