# 2026-12-06 Referenced Project Class Construction

## Objective

Provide a runtime construction path for Class Modules owned by referenced VBA projects without copying their definitions into the consumer project or constructing them in the consumer's execution context.

## Implementation

Added `EvaluationContext.NewReferencedClassInstance(aliases, className)` in `internal/interpreter/project_execution.go`.

The method:

- Traverses one or more project-reference aliases using the same cycle-safe runtime path resolver as cross-project procedure dispatch.
- Requires both caller and target contexts to remain open.
- Looks up the class only in the terminal project's local class registry.
- Rejects missing classes and `Option Private Module` classes.
- Verifies the class definition's project identity against the terminal runtime context when both identities are present.
- Constructs the instance through the terminal context's `newClassInstanceDefinition`.

The returned object therefore retains the declaring project's EvaluationContext. Class fields, instance state, Static locals, lifecycle procedures, and member execution remain owned by that project.

## Regression coverage

Added:

- `TestNewReferencedClassInstanceUsesOwningProjectContext`: creates a class in a third project behind two reference aliases, verifies the returned class instance belongs to the terminal context and project identity, then exercises Property Let/Get through the consumer context, invokes the public method twice to verify persistent instance state, and creates a second instance to verify state isolation.
- `TestNewReferencedClassInstanceRejectsMissingAliasAndPrivateModule`: verifies missing aliases, `Option Private Module`, and unexposed classes are rejected.
- The runtime test now evaluates `New SecondAlias.ThirdAlias.Widget` from source.
- `TestAnalyzeProjectSemanticsBindsTransitiveQualifiedNewClassExpression`: verifies the `NewExpression` binds to the terminal project's exposed Class symbol.

## Scope

The runtime API is now reachable from VBA source expressions such as `New Lib.Widget` and transitive paths such as `New FirstAlias.SecondAlias.Widget`. The parser preserves the dotted class path, the interpreter routes it through the project-reference chain, and semantic analysis records a `QualifiedMemberBinding` on the `NewExpression` pointing to the declaring Class symbol. Referenced construction also requires the class module to be explicitly exposed with `VB_Exposed = True`, in addition to rejecting `Option Private Module`.

## Validation

The GitHub Actions jobs for recent commits have continued to return failed jobs without step summaries or log URLs. The repository file API does not provide a local Go execution environment, so this change must not be considered test-verified until CI or a local Go toolchain reports actual test results.
