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

The latest GitHub Actions run observed for this work is `47660000407` on commit `399da02f1fd5b71baace95fcd47d0d5dd576c543`; at the time of inspection it was queued. The preceding run `47659987883` reports failure, but GitHub returned no job steps or logs (`steps: null`). Earlier, the path walker was corrected to lazily construct nested resolver snapshots before resolving the terminal project. The available Actions metadata does not establish whether compilation or tests executed. No local test pass is claimed.

## Follow-up: discover classes used only by New expressions

A bootstrap gap was found while tracing source-level object construction: dependency discovery previously collected declared type references, but did not collect `New` expressions from executable statements. As a result, a class used only as `New BridgeAlias.OwnerAlias.Widget` could be semantically resolvable yet absent from the runtime class dependency graph.

The interpreter now walks expression trees in expression statements, assignments, and Randomize seeds, converts dotted `New` class paths into project-qualified type references, and feeds them through the same reference-aware dependency loader. A regression test builds a consumer → bridge → owner project graph, uses the foreign class only in a `Set ... = New ...` statement, bootstraps without manually supplied runtime contexts, executes the statement, and checks that the instance and method dispatch retain the owner project's identity/context.

This closes discovery and bootstrap for the New-only class dependency case. It does not claim full typed assignment compatibility or cross-project interface-variable declaration support.

## Follow-up: qualified object declaration identity checks

The interpreter now resolves a Class-typed `TypeReference` carrying `ProjectAliases` against the referenced runtime context instead of looking up its final name in the consumer's local class-name index. The exact class definition supplies both the declared VBA type name and its stable `project::class` identity. References with a non-empty `ModuleName` remain module-qualified type declarations and are not misclassified as Class declarations.

A regression test registers two different projects that both declare `Widget`, exposes the first through a two-hop `FirstAlias.OwnerAlias` runtime reference path, declares a variable using that qualified path, accepts an instance from the first project, rejects an instance from the second project with `ErrObjectTypeMismatch`, and verifies that the failed assignment leaves the original object stored. This exercises the existing object-assignment identity guard with project-qualified declaration metadata.

This change covers qualified Class declaration metadata and assignment identity validation. It does not yet implement a general semantic-bound type binding for every source expression, nor multi-hop class type syntax beyond the AST's explicit alias-path representation.
