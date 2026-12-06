# 2026-12-06 Transitive project procedure path regression coverage

## Changes

- Added regression coverage for multi-hop procedure invocation through a consumer → bridge → owner chain.
- Added explicit rejection tests for empty paths and cyclic paths that revisit a previously traversed EvaluationContext.
- Documented the runtime/host API boundary in `docs/PROJECT_REFERENCES.md`.
- Kept the one-hop invocation API as a compatibility wrapper.

## Behavioral contract

A transitive invocation resolves aliases sequentially and dispatches only in the terminal project's context. It does not flatten modules or declarations into the consumer. Missing aliases and cyclic paths are rejected before procedure execution.

## Validation status

GitHub Actions run `47658125341` completed with failure for both Go 1.23 jobs, but the job endpoints returned `steps: null` and no logs. This does not establish that formatting, compilation, or tests executed. No passing-test claim is made.

Required verification when a runner is available:

```sh
gofmt -w internal/interpreter/project_execution.go internal/interpreter/project_execution_test.go
go test ./internal/interpreter -run 'TestInvokeReferencedPublicProcedurePath'
go test ./...
go test -race ./...
go vet ./...
```

## Next implementation boundary

The next substantial task is source-level binding of project-qualified calls and declared project-qualified types. The runtime path API is only an enabling layer; source AST binding and semantic diagnostics must be implemented and tested separately.
