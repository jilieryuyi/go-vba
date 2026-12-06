# 2026-12-06 Runtime autoload for qualified project types

## Implemented

- Added `ProjectReferenceResolver.ReferencedProjectPath` to resolve the terminal loaded project for a multi-hop alias path, with missing-alias and cycle detection.
- Added `EvaluationContext.ImportReferencedUserTypeGraphPathFromResolver`; the existing one-hop UDT import API remains as a compatibility wrapper.
- Updated project bootstrap dependency discovery to resolve explicitly qualified `TypeReference` nodes through `ResolveQualifiedTypeReference`, retain the terminal project's identity, and auto-import referenced Enum, UDT, and Class dependencies.
- Qualified UDT declarations now use the path-aware graph importer rather than assuming the declaring project is a direct reference.
- Added a project-bootstrap regression test for a consumer → bridge → owner path and verified the expected foreign UDT declaration identity in the runtime variable.

## Scope boundary

This closes the bootstrap/autoload gap for explicitly qualified project type declarations. It does not yet complete source-level object construction, assignment compatibility, interface projection, or cross-project ByRef/ByVal/Function-return marshalling. Those remain separate runtime integration tasks.

## Validation

The latest GitHub Actions run observed for this work is `47661632585` on commit `046d44acbac0633bfb6e4db4417a9b45c83dec34`; at inspection it was queued. The preceding run `47661619943` reports failure, but GitHub returned no job steps or logs (`steps: null`). The metadata does not establish whether compilation or tests executed. No local test pass is claimed.

## Follow-up: discover classes used only by New expressions

A bootstrap gap was found while tracing source-level object construction: dependency discovery previously collected declared type references, but did not collect `New` expressions from executable statements. As a result, a class used only as `New BridgeAlias.OwnerAlias.Widget` could be semantically resolvable yet absent from the runtime class dependency graph.

The interpreter now walks expression trees in expression statements, assignments, and Randomize seeds, converts dotted `New` class paths into project-qualified type references, and feeds them through the same reference-aware dependency loader. A regression test builds a consumer → bridge → owner project graph, uses the foreign class only in a `Set ... = New ...` statement, bootstraps without manually supplied runtime contexts, executes the statement, and checks that the instance and method dispatch retain the owner project's identity/context.

This closes discovery and bootstrap for the New-only class dependency case. It does not claim full typed assignment compatibility or cross-project interface-variable declaration support.

## Follow-up: qualified object declaration identity checks

The interpreter now resolves a Class-typed `TypeReference` carrying `ProjectAliases` against the referenced runtime context instead of looking up its final name in the consumer's local class-name index. The exact class definition supplies both the declared VBA type name and its stable `project::class` identity. References with a non-empty `ModuleName` remain module-qualified type declarations and are not misclassified as Class declarations.

A regression test registers two different projects that both declare `Widget`, exposes the first through a two-hop `FirstAlias.OwnerAlias` runtime reference path, declares a variable using that qualified path, accepts an instance from the first project, rejects an instance from the second project with `ErrObjectTypeMismatch`, and verifies that the failed assignment leaves the original object stored. This exercises the existing object-assignment identity guard with project-qualified declaration metadata.

This change covers qualified Class declaration metadata and assignment identity validation. It does not yet implement a general semantic-bound type binding for every source expression, nor multi-hop class type syntax beyond the AST's explicit alias-path representation.

## Follow-up: canonical semantic bindings for qualified object types

The semantic binding table now has a dedicated type-reference channel (`BindType` / `LookupType`) alongside expression symbol bindings. `BindQualifiedTypeReferences` resolves explicitly project-qualified module declarations, parameters, return types, constants, UDT fields, events, and external declarations through the project reference resolver, storing the full `ResolvedType` identity. `BindQualifiedLocalTypeReferences` also walks nested procedure statement blocks and binds local Dim/Static declarations.

The interpreter's declared-Class lookup now prefers this semantic result. It locates the runtime project context by the bound `ProjectIdentity`, then resolves the Class declaration there. Alias-path traversal remains as a compatibility fallback when no semantic binding exists. Class-module references where `ModuleName` equals the Class name are treated as Class declarations; references to a separate module's UDT remain outside this Class lookup.

The qualified New-Class bootstrap regression now declares both a module-level and a procedure-local variable with a two-hop project-qualified Class type, asserts both semantic bindings point to the owner project's identity, and executes New assignments. This closes the semantic-to-runtime identity handoff for these qualified Class declarations.

Unresolved or invalid qualified references are left unbound for the existing declaration-type diagnostic pass; they do not turn semantic analysis into an early construction error. The binding pass is intentionally scoped to explicit project-qualified type references. It is not yet a complete type checker for every VBA expression, inferred variable, or unqualified imported type.

## Follow-up: procedure signature binding regression coverage

The qualified New-Class bootstrap regression now also includes a Function whose parameter and return type both reference the owner project's Class through the same two-hop project alias path. The test asserts that the semantic binding table contains the exact owner Project Identity for the module variable, procedure-local variable, Function parameter, and Function return type. This verifies that the signature binding path is not merely implemented but exercised in the integrated project bootstrap flow.

## Follow-up: project-scoped implemented-interface identity

Class runtime metadata now records both the legacy project-local interface names and canonical interface identity keys (`ProjectIdentity::InterfaceName`). `classInstance.ImplementsVBATypeIdentity` checks the canonical list, so two referenced projects that each declare `ISharedContract` are not interchangeable merely because their VBA names match.

A projected `classInterfaceView` now retains the static interface identity separately from the concrete object's `VBATypeIdentity`. The regression test registers same-named contracts and implementations in two distinct project identities, verifies each implementation accepts only its own contract identity, and verifies interface projection preserves both identities.

This is an identity foundation, not yet full source-level cross-project `Implements` syntax support: the AST's current `Module.Implements` entries are still resolved against the registering context's local class table. Qualified interface declarations in source and end-to-end assignment through referenced interface types remain follow-up work.

## Follow-up: source syntax and runtime registration for qualified Implements

The module parser now accepts dotted project-reference paths in `Implements`, preserving the path as a dotted string in the existing AST field. Runtime class registration splits that path into reference aliases plus the terminal interface Class name, traverses the registered `EvaluationContext` reference chain, and validates the implementation against the actual referenced interface definition. The implementation records the referenced interface's canonical project identity. This keeps existing unqualified `Implements IReader` source compatible.

Regression coverage was added at both boundaries: parser coverage for `Implements BridgeAlias.OwnerAlias.IReader`, and runtime registration coverage for `Implements LibraryAlias.IReader` against a separately registered project context. Full source-level end-to-end project bootstrap and static interface dispatch through referenced interface contracts remain follow-up work; this change establishes syntax and registration, not that entire workflow.
The runtime registration regression exercises a two-hop chain (`BridgeAlias.OwnerAlias.IReader`), not only a direct alias, so each intermediate `EvaluationContext` hop is traversed before the terminal interface Class is selected.
