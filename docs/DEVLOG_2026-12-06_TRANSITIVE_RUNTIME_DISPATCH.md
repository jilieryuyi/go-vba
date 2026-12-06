# 2026-12-06 Transitive Project Reference Runtime Dispatch

## Objective

Extend source-level VBA project-reference procedure calls from one alias hop to an arbitrary finite alias chain, while keeping every project in its own EvaluationContext.

Supported call forms:

```vb
Lib.Api.Answer()
SecondAlias.ThirdAlias.MathModule.Add(10, 20)
```

## Implementation

### Runtime path resolution

Added `EvaluationContext.resolveReferencedProjectPath` in `internal/interpreter/project_execution.go`.

- Resolves aliases in source order.
- Follows the registered runtime project graph one context at a time.
- Rejects missing aliases.
- Detects repeated EvaluationContext nodes and reports `semantic.ErrCyclicProjectReference`.
- Returns the terminal context without merging module state or variables.

Added `projectQualifiedCallPath` to recognize only identifier-rooted project/module/procedure paths. It returns the ordered alias chain, terminal module name, and procedure name. Arbitrary object/member chains remain on the existing object dispatch path.

### Interpreter integration

Updated `evaluateCallAt` in `internal/interpreter/context.go`:

- Recognizes direct and transitive project-qualified calls.
- Resolves the terminal runtime project context.
- Checks module visibility and procedure Public/Global access in the terminal project.
- Reuses the existing procedure argument planner and binder.
- Executes the procedure in the terminal context while preserving caller-owned ByRef cells and the shared project execution coordinator.
- Bootstrapped contexts retain their `ProjectAnalysis.Bindings`; when a qualified call has a semantic binding, runtime dispatch verifies both the terminal project identity and the exact procedure declaration pointer before execution.

## Regression coverage

Added tests to `internal/interpreter/project_execution_test.go`:

- `TestSourceLevelTransitiveProjectQualifiedCallPreservesByRefAndProjectScope`: verifies a four-part source call through two reference aliases, ByRef write-through to the caller, terminal project module state, and shared execution coordination.
- `TestResolveReferencedProjectPathRejectsRuntimeReferenceCycle`: verifies runtime alias traversal rejects a repeated context.
- `TestBootstrappedTransitiveProjectCallUsesSemanticBindingAndTerminalContext`: bootstraps three project models, verifies the transitive AST binding targets the terminal declaration, and executes the source-level call against the terminal runtime context.

## Scope

This implements runtime procedure dispatch for standard-module public procedures reached through direct or transitive project references, and validates the AST binding when one is available. The interpreter still uses source-shape recognition to locate the qualified call; broader binding-table-driven dispatch, project-qualified class factory creation, and class-instance member dispatch across projects remain future work.

## Validation

GitHub Actions runs were created for the commits, but the jobs reported failure with empty step summaries, null log URLs, and unavailable log blobs. This does not reveal whether the Go toolchain reached formatting or compilation. A rerun was requested; the run again produced no step summaries. Therefore the implementation is committed but not verified as passing. No local Go test execution is available through the GitHub file API alone.
