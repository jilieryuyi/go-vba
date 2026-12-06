# UDT dependency graph

## Change

- Added UDT dependency nodes keyed by project identity, module, and type name.
- Indexed UDTs across all transitively loaded project references.
- Added field-type edges for locally resolved and directly imported UDTs.
- Added cycle extraction for local and cross-project UDT dependencies.
- Added opt-in SEM019 diagnostics. The analysis is not automatically wired into project validation while recursive UDT compatibility rules are still being specified.
- Added local-cycle, cross-project-cycle, and intrinsic-field tests.

## Validation

GitHub Actions runner allocation has repeatedly failed before any job steps start (runner_id=0); this is infrastructure failure, not a passing test result. Go tests still need execution in a functioning runner or local Go environment.


## Integration follow-up

- Exposed the UDT dependency snapshot on `ProjectAnalysis.UDTDependencies`.
- `AnalyzeProjectSemantics` now constructs the graph alongside project scopes and reference exports, so downstream consumers can inspect cross-project type dependencies without rebuilding the graph.
- Cycle diagnostics remain opt-in; the analysis pass does not yet reject recursive UDTs.
- Added a project-analysis integration test for an acyclic UDT dependency.


## Graph integrity validation follow-up

- Added `(*UDTDependencyGraph).Validate()` to check complete and unique node identities, edge endpoint membership, non-empty field names, and closed cycle paths with matching field counts.
- The builder now validates its own output before returning it. This makes malformed graph state fail at the semantic boundary rather than leaking to consumers.
- Added tests for valid built graphs, dangling edge targets, and malformed cycle metadata.
- Validation checks structural integrity only; it does not decide whether a particular recursive UDT declaration is legal under every VBA dialect/host.


## UDT storage-aware layout analysis

- Added `UDTFieldStorageKind` to classify dependency edges as inline scalar storage, fixed arrays, dynamic arrays, or unknown (for array declarations whose descriptor cannot be resolved).
- Kept `Cycles` as the full type-reference dependency cycles for navigation and diagnostics.
- Added `LayoutCycles` / `HasLayoutCycles()`, calculated only from inline and fixed-array edges. Dynamic arrays remain in the full dependency graph but are excluded from inline layout-cycle detection because their elements are not embedded as a fixed inline field in the containing UDT.
- Added `DiagnoseUDTLayoutCycles` as a separate opt-in diagnostic surface; the existing generic dependency diagnostic remains unchanged.
- Added regression tests for a self-referential dynamic array (dependency cycle, no inline layout cycle) and a scalar self-reference (inline layout cycle).
- The graph validator now rejects unknown storage-kind values and validates both cycle collections.
- This classification is intentionally conservative: unresolved array descriptors are marked unknown and excluded from layout-cycle claims rather than guessed.
- CI has not yet run any test steps; recent workflow jobs fail before runner allocation. The new tests are added but remain unverified by Go execution.


## Fixed-array layout regression

- Added a regression case for a UDT containing a fixed array of its own type.
- The test verifies that the field is classified as `UDTFieldStorageFixedArray` and that the edge participates in inline layout cycle detection.
- Together with the dynamic-array and scalar-field cases, the tests now distinguish the three storage forms that are currently inferable from the AST.
- Go execution remains unverified because the repository's latest Actions jobs have been failing before runner allocation; do not interpret the test source as a passing run.


## Canonical semantic type identity

- Added semantic `TypeIdentity`, distinct from the lower-level Type Library identity model.
- Project-declared types are keyed by kind, project identity, module, and normalized type name. This prevents same-named UDTs/enums/classes in separate projects from colliding.
- External Automation types use the declaring Type Library's `TypeIdentity.Key()`, preserving library GUID/version/LCID and type identity.
- Added `ResolvedType.Identity()`, `IdentityKey()`, and `Validate()` for stable comparisons and descriptor integrity checks.
- Added tests for project-qualified UDT identity, case-normalized intrinsic identity, and rejection of incomplete project identities.
- This is semantic metadata only; it does not create runtime values or bind an Office object.
- CI status must be checked separately; no local Go test execution has been performed in this change.


## Shared identity integration

- `UDTDependencyNode.Identity()` now produces the same canonical `TypeIdentity` used by `ResolvedType`.
- UDT graph indexing and cycle traversal therefore share the project/module/type identity format with the semantic type system instead of maintaining a separate key encoding.
- Added a regression assertion that the UDT node identity key and graph index key are identical.
- The identity descriptor remains metadata-only; it does not introduce Office-specific runtime dependencies.
