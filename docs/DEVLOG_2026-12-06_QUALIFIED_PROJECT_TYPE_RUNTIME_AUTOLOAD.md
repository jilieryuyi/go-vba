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

The latest GitHub Actions run observed for this work is `47659534399` on commit `f925af3c6017f59a67f9316effa1e7f6de3a754d`; both Go 1.23 jobs report failure, but GitHub returned no job steps or logs (`steps: null`). Earlier, the path walker was corrected to lazily construct nested resolver snapshots before resolving the terminal project. The available Actions metadata does not establish whether compilation or tests executed. No local test pass is claimed.

## Follow-up: discover classes used only by New expressions

A bootstrap gap was found while tracing source-level object construction: dependency discovery previously collected declared type references, but did not collect `New` expressions from executable statements. As a result, a class used only as `New BridgeAlias.OwnerAlias.Widget` could be semantically resolvable yet absent from the runtime class dependency graph.

The interpreter now walks expression trees in expression statements, assignments, and Randomize seeds, converts dotted `New` class paths into project-qualified type references, and feeds them through the same reference-aware dependency loader. A regression test builds a consumer → bridge → owner project graph, uses the foreign class only in a `Set ... = New ...` statement, bootstraps without manually supplied runtime contexts, executes the statement, and checks that the instance and method dispatch retain the owner project's identity/context.

This closes discovery and bootstrap for the New-only class dependency case. It does not claim full typed assignment compatibility or cross-project interface-variable declaration support.
