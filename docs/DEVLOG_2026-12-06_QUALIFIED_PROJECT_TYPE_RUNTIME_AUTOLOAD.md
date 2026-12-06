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

GitHub Actions run `47659065292` for commit `56849f36b735e224f1d2d730292a4d4aa1e73b2b` completed with failure for both Go 1.23 jobs, but GitHub returned no job steps or logs (`steps: null`). The path walker was also corrected to lazily construct nested resolver snapshots before resolving the terminal project. This does not establish whether compilation or tests executed. No local test pass is claimed.
