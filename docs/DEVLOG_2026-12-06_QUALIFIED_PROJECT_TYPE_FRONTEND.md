# 2026-12-06 Qualified project type front-end slice

## Implemented

- Extended `ast.TypeReference` with an ordered `ProjectAliases` path and an optional declaration `ModuleName`.
- Extended `parseTypeReference` to parse dotted type names and preserve the full source span.
- Defined the syntax mapping:
  - `Library.Widget` → class shorthand (alias + class name).
  - `Library.Types.Customer` → alias + module + declared type.
  - `BridgeAlias.OwnerAlias.Types.Customer` → multi-hop aliases + module + declared type.
- Added `ProjectReferenceResolver.ResolveQualifiedTypeReference`, which delegates to the existing cycle-aware qualified type path resolver.
- Integrated qualified type resolution into declaration type diagnostics.
- Added parser coverage for one-hop class shorthand, multi-hop module-qualified types, malformed dotted names, and semantic coverage for a multi-hop Public UDT declaration.

## Scope boundary

This is a parser + project-semantic-analysis slice. It does not yet enable runtime local storage allocation, cross-project object construction, interface assignment, or ByRef/ByVal/Function-return conversion for these source declarations. Those require runtime declarations to consume the resolved type identity and are not claimed as complete.

## Validation

GitHub Actions status must be checked for the latest push. The connector did not yet return a workflow run for the final semantic test commit at the time this log was written. No local Go test execution is available through the GitHub file-editing connection.
