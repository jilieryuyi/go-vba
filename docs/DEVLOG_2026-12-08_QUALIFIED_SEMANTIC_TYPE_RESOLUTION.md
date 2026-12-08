# Development log — qualified semantic type resolution

Date: 2026-12-08

## Change

Added `(*ProjectAnalysis).ResolveTypeReference` as the analysis-aware type resolution entry point.

- Unqualified references continue through `ProjectScopes.ResolveTypeReference`, preserving local/import/project scope precedence.
- References carrying `ProjectAliases` or `ModuleName` are resolved through the immutable `ProjectReferenceResolver` graph.
- Qualified resolution validates the returned semantic descriptor before returning it.
- A qualified reference can no longer be accidentally interpreted by a caller as a same-named local declaration merely because only its short name was passed to the scope resolver.

This preserves the separation between semantic metadata and runtime/Office integration. It does not add an Office object model or duplicate the user's existing Office kernel.

## Regression test

Added `TestProjectAnalysisResolvesQualifiedTypeInsteadOfSameNamedLocalType`:
- Consumer project has a private local UDT named `Point`.
- Referenced project exports a public `API.Point`.
- Unqualified `Point` resolves to the consumer declaration.
- `LibAlias.Point` resolves to the referenced project's exact declaration identity.

## Validation

Changes are committed but not executed in a Go toolchain in this session. No formatting, compile, test, race, or vet success is claimed.

## Commits

- Analysis-aware resolver: `107d35d72e9ddb7ad955cdb260068680cf9c555a`
- Regression test: `b88f2971cb1fb951d5350db34b7cf8c5d0a5edb0`
