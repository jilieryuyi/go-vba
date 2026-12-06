# 2026-12-06 AST semantic binding table

## Objective

Move cross-project member resolution from an on-demand Resolver API into the project analysis result. Consumers such as the interpreter should be able to ask for the semantic result attached to the exact AST node, rather than re-resolving source text and potentially selecting a different declaration.

## Implementation

Added `internal/semantic/bindings.go`:

- `BindingTable` indexes bindings by AST node identity.
- `SymbolBinding` retains the resolved `*Symbol`, including the declaring project's identity and module.
- `BindingKind` distinguishes lexical identifier bindings from qualified project-member bindings.
- `Bind` rejects attempts to associate one AST node with a different symbol.
- `Lookup` and `Len` expose read-only lookup/count operations.
- `BindProjectReferenceStatements` binds a fully-qualified project member to its outermost `MemberExpression`; ordinary object member access is intentionally left for receiver-type-aware binding.

Integrated the table into `ProjectAnalysis` and `AnalyzeProjectSemantics`:

- Lexical bindings from module/procedure declaration expressions and statement bodies are recorded.
- Qualified project-reference member expressions are bound after the reference resolver has been built, including declaration initializers, parameter defaults, enum values, array bounds, and local declarations.
- The final symbol is retained by pointer, preserving the declaration project's identity.

## Regression coverage

Added `TestAnalyzeProjectSemanticsBindsTransitiveQualifiedMemberToAST`, which builds a three-project reference chain and verifies that the outermost AST member expression is bound to the actual exported procedure in the terminal project. It also verifies that the root reference alias identifier has a lexical binding.

## Scope and follow-up

This is the first binding-table layer, not yet a complete compiler-wide binding pass. It currently records lexical symbols and qualified project-reference members. General object member binding, overload/property selection, call signature binding, argument conversion plans, and runtime dispatch remain subsequent stages.

The table is scoped to a single `ProjectAnalysis` snapshot. Rebuild analysis after changing the project or reference graph; do not reuse bindings against a mutated AST or project model.

## Validation

GitHub Actions created jobs for the latest commit, but the jobs returned no step summaries and their log downloads were unavailable. Therefore formatting, tests, race detection, and vet have not been confirmed. Run locally:

```sh
gofmt -w internal/semantic/bindings.go internal/semantic/project_analysis.go internal/semantic/project_references_test.go
go test ./internal/semantic -run 'TestAnalyzeProjectSemanticsBindsTransitiveQualifiedMemberToAST'
go test ./...
go test -race ./...
go vet ./...
```
