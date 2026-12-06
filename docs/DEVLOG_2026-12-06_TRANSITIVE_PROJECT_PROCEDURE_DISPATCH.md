# 2026-12-06 Transitive Referenced Procedure Dispatch

## Objective

Expose the runtime's existing cycle-safe project-reference path resolver to host/runtime callers that need to invoke a public procedure through more than one loaded project reference.

## Implementation

Added `EvaluationContext.InvokeReferencedPublicProcedurePath(aliases, moduleName, procedureName, supplied)`.

- Resolves each alias in traversal order through `resolveReferencedProjectPath`.
- Requires both the caller and terminal project contexts to remain open.
- Invokes the procedure through the terminal project's `InvokePublicProcedure`, preserving its module state, visibility checks, argument binding, Static storage, and execution context.
- Returns an error that includes the complete reference path when terminal procedure invocation fails.
- Preserves the existing one-hop `InvokeReferencedPublicProcedure` API as a compatibility wrapper over the new path API.

## Regression coverage

Added `TestInvokeReferencedPublicProcedurePathUsesTerminalProjectContext`:

- Creates a consumer → bridge → owner reference chain.
- Invokes a Public Function in the terminal owner project through both aliases.
- Verifies the returned VBA Long value.
- Verifies a missing intermediate/terminal alias is rejected.

## Scope and limitations

This is an explicit runtime/host API. It does not claim that source-level `Alias1.Alias2.Module.Procedure` calls are fully supported by the parser, semantic binder, or evaluator. Those layers remain a separate integration task. Project definitions are not copied or merged into the consumer context.

The VBA runtime remains independent of the user's existing Go Office kernel; Office object-model integration remains a later Host Adapter responsibility.

## Validation

The change was committed, but no Go test execution is claimed. Recent GitHub Actions runs have failed without exposing usable job steps or logs. Verify with a real Go 1.23 runner using the focused regression, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
