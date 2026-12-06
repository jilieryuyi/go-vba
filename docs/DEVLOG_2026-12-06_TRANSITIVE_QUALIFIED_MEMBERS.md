# 2026-12-06 Transitive qualified project members

## Change

Added `ProjectReferenceResolver.ResolveQualifiedMemberPath` for member lookup through an explicit chain of loaded project aliases. For a consumer that references B as `SecondAlias`, where B references C as `ThirdAlias`, the resolver can now resolve:

```vb
SecondAlias.ThirdAlias.PublicAPI.ExternalFunc
```

The implementation:

- Traverses intermediate aliases using the graph-wide cached resolver snapshots.
- Resolves the final module/member only in the final referenced project's export view.
- Preserves the final symbol's declaring project identity.
- Rejects unknown aliases and repeated project identities in a path, avoiding cyclic traversal.
- Does not flatten transitive exports into the consumer's unqualified namespace.

Updated `DiagnoseProjectReferenceStatements` to recognize qualified member paths with one or more reference hops. Existing two-level syntax `Alias.Module.Member` uses the same path API, while deeper paths such as `Alias1.Alias2.Module.Member` now receive the same export-boundary checks.

## Tests added

- Direct resolver test for a two-hop alias path.
- Declaring project identity preservation.
- Unknown second-hop alias rejection.
- Project semantic analysis test accepting a transitive qualified member expression.

## Validation

Changes are committed to `main`. No successful Go test run has yet been observed. Run:

```sh
gofmt -w internal/semantic/project_references.go internal/semantic/project_reference_diagnostics.go internal/semantic/project_references_test.go
go test ./internal/semantic -run 'TestProjectReferenceResolverResolvesTransitiveQualifiedMemberPath|TestAnalyzeProjectSemanticsAcceptsTransitiveQualifiedMemberExpression|TestAnalyzeProjectSemanticsRecognizesImportedNamesAndReferenceAliases|TestAnalyzeProjectSemanticsDiagnosesUnknownQualifiedReferenceMember'
go test ./...
go test -race ./...
go vet ./...
```

## Scope note

This change resolves and diagnoses qualified project-reference member expressions in the semantic pass. It does not yet add a general-purpose AST binding table or runtime dispatch for cross-project procedure calls; those remain separate integration work.
