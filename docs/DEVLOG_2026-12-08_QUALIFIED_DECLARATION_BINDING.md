# Development log — qualified declaration metadata binding

Date: 2026-12-08

## Problem

The analysis-aware `ProjectAnalysis.ResolveTypeReference` entry point correctly resolved an explicit project-qualified type, but declaration symbol binding still used `ProjectScopes.ResolveTypeReference` directly. Since that scope resolver intentionally operates on local/imported short names, a qualified declaration such as `As LibAlias.Point` could be bound to a same-named local `Point` during the initial scope build.

## Change

- Added `ProjectScopes.bindDeclaredTypesWithReferences`.
- The legacy scope-only binding path now deliberately leaves project-qualified references unbound; it no longer collapses them to a short name.
- The integrated `AnalyzeProjectSemantics` path rebinds declaration metadata through `ProjectReferenceResolver.ResolveQualifiedTypeReference`.
- Each binding clears stale metadata before attempting resolution, so a failed or unavailable qualified resolution cannot leave an incorrect earlier binding behind.
- Unqualified declarations retain the existing scope resolution path.

## Regression coverage

Extended `TestProjectAnalysisResolvesQualifiedTypeInsteadOfSameNamedLocalType` with a real module variable declaration, `RemotePoint As LibAlias.Point`. The test now checks both direct resolver output and the bound `Symbol.DeclaredType` metadata, including the referenced project's identity and module.

## Validation

Committed but not executed locally. CI status is tracked in the session handoff. No gofmt, build, unit-test, race, or vet success is claimed.

## Commits

- Scope binding behavior: `042f0e09c233c249277aea6c3f4bccaa1efa6028`
- Integrated analysis rebinding: `64c7753fbf040f870dc1bb4d02addca512441a62`
- Regression test: `33ccc2033e6e15914d0c416c50966e3b03448f75`
